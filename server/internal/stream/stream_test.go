package stream

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"rtsp-viewer/server/internal/store"
)

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// A stream whose FFmpeg binary does not exist, so the worker fails fast and
// the tests stay hermetic.
func newTestStream() *Stream {
	opts := Options{FFmpegPath: "ffmpeg-does-not-exist", IdleTimeout: 50 * time.Millisecond}.withDefaults()
	return newStream(Info{ID: "st_test", Name: "Test", URL: "rtsp://localhost/x"}, opts, testLogger())
}

func TestFanOutDropsFramesForSlowViewersAndRespectsPause(t *testing.T) {
	s := newTestStream()
	s.gen = 1
	fast, slow, paused := newSubscriber(), newSubscriber(), newSubscriber()
	paused.SetPaused(true)
	for _, sub := range []*Subscriber{fast, slow, paused} {
		s.subs[sub] = struct{}{}
	}

	s.publishFrame(1, []byte("f1"))
	if got := string(<-fast.Frames()); got != "f1" {
		t.Fatalf("fast viewer got %q, want f1", got)
	}
	s.publishFrame(1, []byte("f2"))
	s.publishFrame(1, []byte("f3"))

	// The slow viewer never read: it must hold only the newest frame.
	if got := string(<-slow.Frames()); got != "f3" {
		t.Fatalf("slow viewer got %q, want newest frame f3", got)
	}
	select {
	case f := <-paused.Frames():
		t.Fatalf("paused viewer received %q", f)
	default:
	}
	if st := s.Status(); st.State != StateLive || st.Viewers != 3 {
		t.Fatalf("status = %+v, want live with 3 viewers", st)
	}
}

func TestStaleWorkerUpdatesAreIgnored(t *testing.T) {
	s := newTestStream()
	s.gen = 2
	s.publishFrame(1, []byte("old"))
	s.update(1, func(st *Status) { st.Message = "stale" })
	if st := s.Status(); st.State == StateLive || st.Message == "stale" {
		t.Fatalf("stale generation changed status: %+v", st)
	}
}

func TestSubscribeStartsWorkerAndReportsMissingFFmpeg(t *testing.T) {
	s := newTestStream()
	sub, err := s.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(3 * time.Second)
	for {
		select {
		case st := <-sub.Status():
			if st.State == StateError {
				if st.Message != "FFmpeg is not installed on the server." {
					t.Fatalf("message = %q", st.Message)
				}
				s.Close()
				select {
				case <-sub.Done():
				case <-time.After(time.Second):
					t.Fatal("subscriber not closed after Close")
				}
				return
			}
		case <-deadline:
			t.Fatal("never reported the missing FFmpeg")
		}
	}
}

func TestIdleStreamStopsAfterLastViewerLeaves(t *testing.T) {
	s := newTestStream()
	sub, _ := s.Subscribe()
	s.Unsubscribe(sub)
	time.Sleep(200 * time.Millisecond)
	s.mu.Lock()
	running := s.cancel != nil
	s.mu.Unlock()
	if running {
		t.Fatal("worker still running after idle timeout")
	}
	if st := s.Status(); st.State != StateIdle {
		t.Fatalf("state = %s, want idle", st.State)
	}
}

func TestManagerCRUDPersists(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.New(dir)
	m, err := NewManager(Options{FFmpegPath: "ffmpeg-does-not-exist"}, st, 2, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	a, err := m.Add("", "rtsp://admin:pw@localhost:8554/front-door")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Front Door" || a.URL != "rtsp://admin:xxxxx@localhost:8554/front-door" {
		t.Fatalf("unexpected snapshot %+v", a)
	}
	if _, err := m.Add("Dup", "rtsp://admin:pw@localhost:8554/front-door"); err == nil {
		t.Fatal("duplicate URL accepted")
	}
	b, _ := m.Add("Back", "rtsp://localhost:8554/back")
	if _, err := m.Add("Third", "rtsp://localhost:8554/third"); err == nil {
		t.Fatal("stream limit not enforced")
	}
	m.Reorder([]string{b.ID, a.ID})
	if _, err := m.Rename(a.ID, "  Main   entrance "); err != nil {
		t.Fatal(err)
	}

	// A fresh manager must load the same streams, in the same order.
	m2, err := NewManager(Options{FFmpegPath: "ffmpeg-does-not-exist"}, st, 2, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	list := m2.List()
	if len(list) != 2 || list[0].ID != b.ID || list[1].Name != "Main entrance" {
		t.Fatalf("reloaded list = %+v", list)
	}
	if err := m2.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := m2.Get(a.ID); ok {
		t.Fatal("stream still present after Remove")
	}
	m.Shutdown()
	m2.Shutdown()
}
