package stream

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"rtsp-viewer/server/internal/store"
)

var (
	ErrNotFound  = errors.New("stream not found")
	ErrDuplicate = errors.New("this stream URL has already been added")
	ErrLimit     = errors.New("stream limit reached")
)

// Snapshot is the public view of a stream returned by the API. The URL is
// redacted so camera passwords never leave the server.
type Snapshot struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"createdAt"`
	Status    Status    `json:"status"`
}

// Manager owns every registered stream.
type Manager struct {
	opts  Options
	store *store.Store
	log   *slog.Logger
	max   int

	mu      sync.RWMutex
	streams map[string]*Stream
	order   []string
}

// NewManager loads saved streams from st. Streams stay idle until someone
// watches them.
func NewManager(opts Options, st *store.Store, maxStreams int, log *slog.Logger) (*Manager, error) {
	m := &Manager{
		opts:    opts.withDefaults(),
		store:   st,
		log:     log,
		max:     maxStreams,
		streams: make(map[string]*Stream),
	}
	recs, err := st.Load()
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		if _, err := ValidateURL(r.URL); err != nil {
			log.Warn("skipping invalid saved stream", "id", r.ID, "err", err)
			continue
		}
		m.streams[r.ID] = newStream(Info(r), m.opts, log)
		m.order = append(m.order, r.ID)
	}
	return m, nil
}

// Options returns the effective stream options.
func (m *Manager) Options() Options { return m.opts }

// Max returns the stream limit.
func (m *Manager) Max() int { return m.max }

// List returns every stream in display order.
func (m *Manager) List() []Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Snapshot, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, snapshotOf(m.streams[id]))
	}
	return out
}

// Get looks up a stream by ID.
func (m *Manager) Get(id string) (*Stream, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.streams[id]
	return s, ok
}

// Add registers a new stream. An empty name is derived from the URL.
func (m *Manager) Add(name, rawURL string) (Snapshot, error) {
	u, err := ValidateURL(rawURL)
	if err != nil {
		return Snapshot{}, err
	}
	name = CleanName(name)
	if name == "" {
		name = NameFromURL(u)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.streams) >= m.max {
		return Snapshot{}, fmt.Errorf("%w: at most %d streams", ErrLimit, m.max)
	}
	for _, s := range m.streams {
		if s.Info().URL == u {
			return Snapshot{}, fmt.Errorf("%w (%q)", ErrDuplicate, s.Info().Name)
		}
	}
	id, err := newID()
	if err != nil {
		return Snapshot{}, err
	}
	s := newStream(Info{ID: id, Name: name, URL: u, CreatedAt: time.Now().UTC()}, m.opts, m.log)
	m.streams[id] = s
	m.order = append(m.order, id)
	m.persistLocked()
	m.log.Info("stream added", "id", id, "name", name, "url", RedactURL(u))
	return snapshotOf(s), nil
}

// Rename changes the display name of a stream.
func (m *Manager) Rename(id, name string) (Snapshot, error) {
	name = CleanName(name)
	if name == "" {
		return Snapshot{}, invalid("Name cannot be empty")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.streams[id]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	s.setName(name)
	m.persistLocked()
	return snapshotOf(s), nil
}

// Remove stops a stream and forgets it.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	s, ok := m.streams[id]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	delete(m.streams, id)
	for i, v := range m.order {
		if v == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	m.persistLocked()
	m.mu.Unlock()

	s.Close()
	m.log.Info("stream removed", "id", id)
	return nil
}

// Reorder sets the display order. Unknown IDs are ignored and streams left
// out keep their relative order at the end.
func (m *Manager) Reorder(ids []string) []Snapshot {
	m.mu.Lock()
	seen := make(map[string]bool, len(ids))
	next := make([]string, 0, len(m.order))
	for _, id := range ids {
		if _, ok := m.streams[id]; ok && !seen[id] {
			seen[id] = true
			next = append(next, id)
		}
	}
	for _, id := range m.order {
		if !seen[id] {
			next = append(next, id)
		}
	}
	m.order = next
	m.persistLocked()
	m.mu.Unlock()
	return m.List()
}

// Stats summarizes the manager for the health endpoint.
func (m *Manager) Stats() (total, live, viewers int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.streams {
		st := s.Status()
		total++
		viewers += st.Viewers
		if st.State == StateLive {
			live++
		}
	}
	return
}

// Shutdown stops every FFmpeg process.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	all := make([]*Stream, 0, len(m.streams))
	for _, s := range m.streams {
		all = append(all, s)
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, s := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Close()
		}()
	}
	wg.Wait()
}

func (m *Manager) persistLocked() {
	recs := make([]store.Record, 0, len(m.order))
	for _, id := range m.order {
		recs = append(recs, store.Record(m.streams[id].Info()))
	}
	if err := m.store.Save(recs); err != nil {
		m.log.Error("failed to save streams", "err", err)
	}
}

func snapshotOf(s *Stream) Snapshot {
	info := s.Info()
	return Snapshot{
		ID:        info.ID,
		Name:      info.Name,
		URL:       RedactURL(info.URL),
		CreatedAt: info.CreatedAt,
		Status:    s.Status(),
	}
}

func newID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "st_" + hex.EncodeToString(b), nil
}
