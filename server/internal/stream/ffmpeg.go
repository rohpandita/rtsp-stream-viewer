package stream

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Options configures how streams are pulled and transcoded.
type Options struct {
	FFmpegPath     string
	FFprobePath    string
	FPS            int
	MaxHeight      int
	JPEGQuality    int
	RTSPTransport  string        // "tcp", "udp" or "auto"
	IdleTimeout    time.Duration // stop FFmpeg this long after the last viewer leaves
	ConnectTimeout time.Duration // give up if no frame arrives this long after start
	StallTimeout   time.Duration // restart if a live stream stops sending frames
}

func (o Options) withDefaults() Options {
	if o.FFmpegPath == "" {
		o.FFmpegPath = "ffmpeg"
	}
	if o.FFprobePath == "" {
		o.FFprobePath = "ffprobe"
	}
	if o.FPS <= 0 {
		o.FPS = 15
	}
	if o.MaxHeight <= 0 {
		o.MaxHeight = 720
	}
	if o.JPEGQuality <= 0 {
		o.JPEGQuality = 5
	}
	if o.RTSPTransport == "" {
		o.RTSPTransport = "tcp"
	}
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = 15 * time.Second
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = 20 * time.Second
	}
	if o.StallTimeout <= 0 {
		o.StallTimeout = 10 * time.Second
	}
	return o
}

// allowedProtocols limits what FFmpeg may open for an input, so a crafted URL
// can never read local files or reach other protocols.
const allowedProtocols = "rtsp,rtsps,tcp,udp,tls,rtp,srtp,crypto"

// inputArgs are the RTSP input options shared by ffmpeg and ffprobe.
func inputArgs(transport string, timeout time.Duration) []string {
	args := []string{"-protocol_whitelist", allowedProtocols}
	if transport == "tcp" || transport == "udp" {
		args = append(args, "-rtsp_transport", transport)
	}
	// -timeout is the socket I/O timeout for RTSP, in microseconds.
	return append(args, "-timeout", strconv.FormatInt(timeout.Microseconds(), 10))
}

// ffmpegArgs builds the command that pulls an RTSP stream and re-encodes it as
// a low-latency MJPEG byte stream on stdout.
func ffmpegArgs(o Options, url string) []string {
	args := []string{
		"-hide_banner", "-nostats", "-loglevel", "info",
		"-fflags", "nobuffer", "-flags", "low_delay",
		// Analyse less of the input before starting: the first frame shows
		// up seconds sooner on typical H.264/H.265 cameras.
		"-probesize", "1000000", "-analyzeduration", "1000000",
	}
	args = append(args, inputArgs(o.RTSPTransport, 10*time.Second)...)
	return append(args,
		"-i", url,
		"-an", "-sn", "-dn", // video only
		"-vf", fmt.Sprintf("fps=%d,scale=-2:min(%d\\,ih)", o.FPS, o.MaxHeight),
		"-pix_fmt", "yuvj420p",
		"-c:v", "mjpeg",
		"-q:v", strconv.Itoa(o.JPEGQuality),
		"-f", "mjpeg",
		"pipe:1",
	)
}

// inputVideoRe matches FFmpeg's description of the source video track, e.g.
// "Stream #0:0: Video: h264 (High), yuv420p(progressive), 1280x720, 25 fps".
var inputVideoRe = regexp.MustCompile(`Stream #\d+:\d+.*?: Video: ([A-Za-z0-9_]+).*?, (\d{2,5})x(\d{2,5})`)

// runError describes why one FFmpeg run ended.
type runError struct {
	msg       string
	hadFrames bool
}

func (e *runError) Error() string { return e.msg }

// logTail keeps the last n lines of FFmpeg's log for error reporting.
type logTail struct {
	mu    sync.Mutex
	lines []string
	n     int
}

func (t *logTail) add(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines, line)
	if len(t.lines) > t.n {
		t.lines = t.lines[len(t.lines)-t.n:]
	}
}

func (t *logTail) snapshot() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.lines...)
}

// runFFmpeg runs one FFmpeg process for the stream and blocks until it exits.
// Every decoded frame is published to the stream's subscribers.
func (s *Stream) runFFmpeg(ctx context.Context, gen uint64) error {
	url := s.Info().URL
	cmd := exec.CommandContext(ctx, s.opts.FFmpegPath, ffmpegArgs(s.opts, url)...)
	cmd.WaitDelay = 3 * time.Second
	hideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return &runError{msg: "Could not start FFmpeg."}
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return &runError{msg: "Could not start FFmpeg."}
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return &runError{msg: "FFmpeg is not installed on the server."}
		}
		return &runError{msg: "Could not start FFmpeg: " + err.Error()}
	}

	tail := &logTail{n: 30}
	var logDone sync.WaitGroup
	logDone.Add(1)
	go func() {
		defer logDone.Done()
		s.readLog(stderr, tail, gen)
	}()

	// Watchdog: kill FFmpeg if nothing arrives for too long. RTSP sources can
	// hang without closing the socket, and FFmpeg would wait forever.
	started := time.Now()
	var lastFrame atomic.Int64
	var stalled atomic.Bool
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				last := lastFrame.Load()
				silentFor := time.Since(started)
				limit := s.opts.ConnectTimeout
				if last != 0 {
					silentFor = time.Since(time.Unix(0, last))
					limit = s.opts.StallTimeout
				}
				if silentFor > limit {
					stalled.Store(true)
					_ = cmd.Process.Kill()
					return
				}
			}
		}
	}()

	scanner := NewFrameScanner(stdout, 8<<20)
	hadFrames := false
	for {
		frame, err := scanner.Next()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				// Garbage on stdout or a broken pipe: stop this run.
				s.log.Warn("stopping ffmpeg after read error", "stream", s.ID(), "err", err)
				_ = cmd.Process.Kill()
			}
			break
		}
		hadFrames = true
		lastFrame.Store(time.Now().UnixNano())
		s.publishFrame(gen, frame)
	}
	_, _ = io.Copy(io.Discard, stdout)
	logDone.Wait()
	waitErr := cmd.Wait()

	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case stalled.Load() && hadFrames:
		return &runError{msg: "Video stopped arriving from the source.", hadFrames: true}
	case stalled.Load():
		return &runError{msg: "Timed out waiting for video from the source."}
	}
	return &runError{msg: ClassifyError(tail.snapshot(), waitErr), hadFrames: hadFrames}
}

// readLog consumes FFmpeg's stderr, remembering the tail for error messages
// and picking up the source codec and resolution.
func (s *Stream) readLog(r io.Reader, tail *logTail, gen uint64) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 16<<10), 256<<10)
	inInput := true
	foundVideo := false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		tail.add(line)
		if strings.HasPrefix(line, "Output #") {
			inInput = false
		}
		if inInput && !foundVideo {
			if m := inputVideoRe.FindStringSubmatch(line); m != nil {
				foundVideo = true
				w, _ := strconv.Atoi(m[2])
				h, _ := strconv.Atoi(m[3])
				codec := m[1]
				s.update(gen, func(st *Status) {
					st.Codec, st.Width, st.Height = codec, w, h
				})
			}
		}
	}
}
