// Package stream manages RTSP sources: one FFmpeg process per stream turns
// the camera feed into JPEG frames, which are fanned out to every connected
// viewer.
package stream

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// State is the lifecycle state of a stream's ingest pipeline.
type State string

const (
	StateIdle         State = "idle"         // nobody is watching, FFmpeg is stopped
	StateConnecting   State = "connecting"   // FFmpeg is opening the source
	StateLive         State = "live"         // frames are flowing
	StateReconnecting State = "reconnecting" // a live stream dropped; retrying
	StateError        State = "error"        // the source could not be opened; retrying with backoff
)

// ErrStreamClosed is returned when subscribing to a removed stream.
var ErrStreamClosed = errors.New("stream has been removed")

// Info is the static description of a stream.
type Info struct {
	ID        string
	Name      string
	URL       string
	CreatedAt time.Time
}

// Status is the live state of a stream, pushed to viewers as it changes.
type Status struct {
	State     State      `json:"state"`
	Message   string     `json:"message,omitempty"`
	Attempt   int        `json:"attempt,omitempty"`
	RetryAt   *time.Time `json:"retryAt,omitempty"`
	Viewers   int        `json:"viewers"`
	FPS       float64    `json:"fps"`
	Kbps      float64    `json:"kbps"`
	Width     int        `json:"width,omitempty"`
	Height    int        `json:"height,omitempty"`
	Codec     string     `json:"codec,omitempty"`
	LiveSince *time.Time `json:"liveSince,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Subscriber is one viewer's connection to a stream.
type Subscriber struct {
	frames    chan []byte
	status    chan Status
	done      chan struct{}
	paused    atomic.Bool
	closeOnce sync.Once
}

func newSubscriber() *Subscriber {
	return &Subscriber{
		frames: make(chan []byte, 1),
		status: make(chan Status, 4),
		done:   make(chan struct{}),
	}
}

// Frames delivers JPEG frames. Slow viewers skip frames instead of slowing
// the stream down for everyone else.
func (s *Subscriber) Frames() <-chan []byte { return s.frames }

// Status delivers status updates.
func (s *Subscriber) Status() <-chan Status { return s.status }

// Done is closed when the stream is removed or the server shuts down.
func (s *Subscriber) Done() <-chan struct{} { return s.done }

// SetPaused stops (or resumes) frame delivery for this viewer only. Status
// updates keep flowing while paused.
func (s *Subscriber) SetPaused(p bool) { s.paused.Store(p) }

// Paused reports whether frame delivery is paused.
func (s *Subscriber) Paused() bool { return s.paused.Load() }

func (s *Subscriber) close() { s.closeOnce.Do(func() { close(s.done) }) }

// offerFrame hands over the newest frame, replacing an undelivered older one.
func (s *Subscriber) offerFrame(f []byte) {
	select {
	case s.frames <- f:
		return
	default:
	}
	select {
	case <-s.frames:
	default:
	}
	select {
	case s.frames <- f:
	default:
	}
}

// offerStatus queues a status update, dropping the oldest when full.
func (s *Subscriber) offerStatus(st Status) {
	for range 2 {
		select {
		case s.status <- st:
			return
		default:
			select {
			case <-s.status:
			default:
			}
		}
	}
}

// Stream is a single RTSP source and its viewers.
type Stream struct {
	opts Options
	log  *slog.Logger

	mu        sync.Mutex
	info      Info
	subs      map[*Subscriber]struct{}
	status    Status
	lastFrame []byte
	gen       uint64 // incremented for every worker start; stale workers are ignored
	cancel    context.CancelFunc
	done      chan struct{}
	idleTimer *time.Timer
	closed    bool

	retry      chan struct{}
	frameCount atomic.Int64
	byteCount  atomic.Int64
}

func newStream(info Info, opts Options, log *slog.Logger) *Stream {
	return &Stream{
		opts:   opts,
		log:    log,
		info:   info,
		subs:   make(map[*Subscriber]struct{}),
		status: Status{State: StateIdle, UpdatedAt: time.Now()},
		retry:  make(chan struct{}, 1),
	}
}

// ID returns the stream identifier.
func (s *Stream) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info.ID
}

// Info returns a copy of the stream description.
func (s *Stream) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info
}

func (s *Stream) setName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info.Name = name
}

// Status returns the current status, including the viewer count.
func (s *Stream) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	st.Viewers = len(s.subs)
	return st
}

// Subscribe adds a viewer. The first viewer starts FFmpeg.
func (s *Stream) Subscribe() (*Subscriber, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrStreamClosed
	}
	sub := newSubscriber()
	s.subs[sub] = struct{}{}
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
	if s.cancel == nil {
		s.startLocked()
	}
	// A new viewer sees the latest frame at once instead of a blank tile.
	if s.status.State == StateLive && s.lastFrame != nil {
		sub.offerFrame(s.lastFrame)
	}
	s.broadcastStatusLocked()
	return sub, nil
}

// Unsubscribe removes a viewer. When the last viewer leaves, FFmpeg is
// stopped after the idle timeout (a quick page refresh keeps it running).
func (s *Stream) Unsubscribe(sub *Subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[sub]; !ok {
		return
	}
	delete(s.subs, sub)
	sub.close()
	if len(s.subs) == 0 && s.cancel != nil && !s.closed {
		s.idleTimer = time.AfterFunc(s.opts.IdleTimeout, s.stopIfIdle)
	}
	s.broadcastStatusLocked()
}

// ResendLatest sends the most recent frame to sub, used when a viewer resumes.
func (s *Stream) ResendLatest(sub *Subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State == StateLive && s.lastFrame != nil {
		sub.offerFrame(s.lastFrame)
	}
}

// RetryNow skips the current backoff delay.
func (s *Stream) RetryNow() {
	select {
	case s.retry <- struct{}{}:
	default:
	}
}

// Close stops the stream for good and disconnects every viewer.
func (s *Stream) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
	cancel, done := s.cancel, s.done
	s.cancel = nil
	subs := s.subs
	s.subs = make(map[*Subscriber]struct{})
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	for sub := range subs {
		sub.close()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			s.log.Warn("ffmpeg did not stop in time", "stream", s.info.ID)
		}
	}
}

func (s *Stream) stopIfIdle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idleTimer = nil
	if len(s.subs) > 0 || s.cancel == nil {
		return
	}
	s.log.Info("stopping idle stream", "stream", s.info.ID)
	s.cancel()
	s.cancel = nil
	s.gen++ // ignore any late updates from the stopped worker
	s.lastFrame = nil
	s.status = Status{State: StateIdle, UpdatedAt: time.Now()}
}

func (s *Stream) startLocked() {
	s.gen++
	gen := s.gen
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	s.status = Status{State: StateConnecting, Message: "Connecting to source…", UpdatedAt: time.Now()}
	go func() {
		defer close(done)
		s.run(ctx, gen)
	}()
}

// update changes the status if gen is still the active worker, then notifies
// viewers.
func (s *Stream) update(gen uint64, fn func(*Status)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen || s.closed {
		return
	}
	fn(&s.status)
	s.status.UpdatedAt = time.Now()
	s.broadcastStatusLocked()
}

func (s *Stream) broadcastStatusLocked() {
	st := s.status
	st.Viewers = len(s.subs)
	for sub := range s.subs {
		sub.offerStatus(st)
	}
}

func (s *Stream) publishFrame(gen uint64, frame []byte) {
	s.frameCount.Add(1)
	s.byteCount.Add(int64(len(frame)))

	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen || s.closed {
		return
	}
	s.lastFrame = frame
	if s.status.State != StateLive {
		now := time.Now()
		s.status.State = StateLive
		s.status.Message = ""
		s.status.Attempt = 0
		s.status.RetryAt = nil
		s.status.LiveSince = &now
		s.status.UpdatedAt = now
		s.broadcastStatusLocked()
	}
	for sub := range s.subs {
		if !sub.paused.Load() {
			sub.offerFrame(frame)
		}
	}
}

// run keeps FFmpeg running until ctx is cancelled, reconnecting with
// exponential backoff when the source fails.
func (s *Stream) run(ctx context.Context, gen uint64) {
	statsCtx, stopStats := context.WithCancel(ctx)
	defer stopStats()
	go s.statsLoop(statsCtx, gen)

	failures := 0
	for {
		err := s.runFFmpeg(ctx, gen)
		if ctx.Err() != nil {
			return
		}

		var re *runError
		msg := "Stream stopped unexpectedly."
		hadFrames := false
		if errors.As(err, &re) {
			msg, hadFrames = re.msg, re.hadFrames
		}
		if hadFrames {
			failures = 0 // it worked for a while: retry quickly
		}
		failures++
		delay := backoff(failures)
		retryAt := time.Now().Add(delay)
		s.log.Warn("stream interrupted", "stream", s.Info().ID, "reason", msg, "retry_in", delay)

		s.update(gen, func(st *Status) {
			if hadFrames {
				st.State = StateReconnecting
			} else {
				st.State = StateError
			}
			st.Message = msg
			st.Attempt = failures
			st.RetryAt = &retryAt
			st.LiveSince = nil
			st.FPS, st.Kbps = 0, 0
		})

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.retry:
			timer.Stop()
		case <-timer.C:
		}
		s.update(gen, func(st *Status) {
			st.RetryAt = nil
			// In the error state keep the last failure reason visible while the
			// next attempt runs; the client shows its own "retrying" hint.
			if st.State != StateError {
				st.Message = "Reconnecting…"
			}
		})
	}
}

// statsLoop publishes frame rate and bitrate every two seconds.
func (s *Stream) statsLoop(ctx context.Context, gen uint64) {
	const interval = 2 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	last := time.Now()
	s.frameCount.Store(0)
	s.byteCount.Store(0)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			secs := now.Sub(last).Seconds()
			last = now
			frames := s.frameCount.Swap(0)
			bytes := s.byteCount.Swap(0)
			s.update(gen, func(st *Status) {
				if st.State != StateLive {
					return
				}
				st.FPS = round1(float64(frames) / secs)
				st.Kbps = round1(float64(bytes) * 8 / 1000 / secs)
			})
		}
	}
}

func backoff(failures int) time.Duration {
	d := time.Second << min(failures-1, 5) // 1s, 2s, 4s, ... capped at 30s
	return min(d, 30*time.Second)
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}
