// Package api exposes the REST and WebSocket endpoints used by the web app.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"rtsp-viewer/server/internal/config"
	"rtsp-viewer/server/internal/stream"
)

// Version is reported by the health endpoint.
const Version = "1.0.0"

const maxBodyBytes = 16 << 10

// Server wires HTTP handlers to the stream manager.
type Server struct {
	mgr       *stream.Manager
	cfg       config.Config
	log       *slog.Logger
	upgrader  websocket.Upgrader
	startedAt time.Time
	hasFFmpeg bool
}

// New returns the fully wrapped HTTP handler.
func New(mgr *stream.Manager, cfg config.Config, log *slog.Logger) http.Handler {
	s := &Server{
		mgr:       mgr,
		cfg:       cfg,
		log:       log,
		startedAt: time.Now(),
	}
	_, err := exec.LookPath(cfg.FFmpegPath)
	s.hasFFmpeg = err == nil
	s.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 64 << 10,
		CheckOrigin:     func(r *http.Request) bool { return originAllowed(cfg.AllowedOrigins, r) },
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("GET /api/streams", s.listStreams)
	mux.HandleFunc("POST /api/streams", s.createStream)
	mux.HandleFunc("PUT /api/streams/order", s.reorderStreams)
	mux.HandleFunc("PATCH /api/streams/{id}", s.updateStream)
	mux.HandleFunc("DELETE /api/streams/{id}", s.deleteStream)
	mux.HandleFunc("GET /api/streams/{id}/ws", s.streamSocket)
	mux.HandleFunc("POST /api/probe", s.probe)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Not found")
	})
	if cfg.StaticDir != "" {
		mux.Handle("/", spaHandler(cfg.StaticDir))
	}

	return chain(mux,
		recoverer(log),
		requestLogger(log),
		cors(cfg.AllowedOrigins),
	)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	total, live, viewers := s.mgr.Stats()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"version":   Version,
		"uptimeSec": int(time.Since(s.startedAt).Seconds()),
		"streams":   total,
		"live":      live,
		"viewers":   viewers,
		"ffmpeg":    s.hasFFmpeg,
	})
}

func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	opts := s.mgr.Options()
	demos := s.cfg.DemoStreams
	if demos == nil {
		demos = []config.DemoStream{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"maxStreams":  s.mgr.Max(),
		"fps":         opts.FPS,
		"maxHeight":   opts.MaxHeight,
		"demoStreams": demos,
	})
}

func (s *Server) listStreams(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"streams": s.mgr.List()})
}

type streamRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (s *Server) createStream(w http.ResponseWriter, r *http.Request) {
	var req streamRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.mgr.Add(req.Name, req.URL)
	if err != nil {
		writeStreamError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) updateStream(w http.ResponseWriter, r *http.Request) {
	var req streamRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.mgr.Rename(r.PathValue("id"), req.Name)
	if err != nil {
		writeStreamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) deleteStream(w http.ResponseWriter, r *http.Request) {
	if err := s.mgr.Remove(r.PathValue("id")); err != nil {
		writeStreamError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) reorderStreams(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &req) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"streams": s.mgr.Reorder(req.IDs)})
}

func (s *Server) probe(w http.ResponseWriter, r *http.Request) {
	var req streamRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := stream.Probe(r.Context(), s.mgr.Options(), req.URL)
	if err != nil {
		var pe *stream.ProbeError
		var ve *stream.ValidationError
		switch {
		case errors.As(err, &ve):
			writeError(w, http.StatusBadRequest, ve.Msg)
		case errors.As(err, &pe):
			writeError(w, http.StatusUnprocessableEntity, pe.Msg)
		default:
			s.log.Error("probe failed", "err", err)
			writeError(w, http.StatusInternalServerError, "Could not test the stream: "+err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeStreamError(w http.ResponseWriter, err error) {
	var ve *stream.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, stream.ErrNotFound):
		writeError(w, http.StatusNotFound, "Stream not found")
	case errors.Is(err, stream.ErrDuplicate):
		writeError(w, http.StatusConflict, capitalize(err.Error()))
	case errors.Is(err, stream.ErrLimit):
		writeError(w, http.StatusConflict, capitalize(err.Error()))
	default:
		writeError(w, http.StatusInternalServerError, "Something went wrong")
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "Request body must be valid JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
