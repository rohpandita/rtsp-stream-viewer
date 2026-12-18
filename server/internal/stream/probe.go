package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ProbeResult describes a source's video track.
type ProbeResult struct {
	Codec     string  `json:"codec"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	FPS       float64 `json:"fps"`
	LatencyMs int64   `json:"latencyMs"`
}

// ProbeError is a probe failure caused by the source rather than the server.
type ProbeError struct{ Msg string }

func (e *ProbeError) Error() string { return e.Msg }

// Probe connects to rawURL with ffprobe and reports its video track, so users
// can test a URL before adding it.
func Probe(ctx context.Context, opts Options, rawURL string) (ProbeResult, error) {
	opts = opts.withDefaults()
	u, err := ValidateURL(rawURL)
	if err != nil {
		return ProbeResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	args := []string{"-v", "error", "-probesize", "1000000", "-analyzeduration", "2000000"}
	args = append(args, inputArgs(opts.RTSPTransport, 8*time.Second)...)
	args = append(args,
		"-select_streams", "v:0",
		"-show_entries", "stream=codec_name,width,height,avg_frame_rate,r_frame_rate",
		"-of", "json",
		u,
	)
	cmd := exec.CommandContext(ctx, opts.FFprobePath, args...)
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	start := time.Now()
	runErr := cmd.Run()
	latency := time.Since(start).Milliseconds()

	if errors.Is(runErr, exec.ErrNotFound) {
		return ProbeResult{}, errors.New("ffprobe is not installed on the server")
	}
	if ctx.Err() == context.DeadlineExceeded {
		return ProbeResult{}, &ProbeError{Msg: "Timed out while connecting to the stream."}
	}
	if runErr != nil {
		return ProbeResult{}, &ProbeError{Msg: ClassifyError(strings.Split(stderr.String(), "\n"), runErr)}
	}

	var parsed struct {
		Streams []struct {
			CodecName    string `json:"codec_name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			AvgFrameRate string `json:"avg_frame_rate"`
			RFrameRate   string `json:"r_frame_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil || len(parsed.Streams) == 0 {
		return ProbeResult{}, &ProbeError{Msg: "Connected, but the source has no video track."}
	}
	v := parsed.Streams[0]
	fps := parseRate(v.AvgFrameRate)
	if fps == 0 {
		fps = parseRate(v.RFrameRate)
	}
	return ProbeResult{
		Codec:     v.CodecName,
		Width:     v.Width,
		Height:    v.Height,
		FPS:       round1(fps),
		LatencyMs: latency,
	}, nil
}

// parseRate turns FFmpeg rationals like "30000/1001" into a number.
func parseRate(r string) float64 {
	num, den, ok := strings.Cut(r, "/")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	if !ok {
		return n
	}
	d, err := strconv.ParseFloat(den, 64)
	if err != nil || d == 0 {
		return 0
	}
	if v := n / d; v < 1000 {
		return v
	}
	return 0
}
