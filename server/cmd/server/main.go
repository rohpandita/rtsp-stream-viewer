// Command server runs the RTSP Stream Viewer backend.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"rtsp-viewer/server/internal/api"
	"rtsp-viewer/server/internal/config"
	"rtsp-viewer/server/internal/store"
	"rtsp-viewer/server/internal/stream"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := config.Load()
	if _, err := exec.LookPath(cfg.FFmpegPath); err != nil {
		log.Warn("ffmpeg not found: streams will fail until it is installed", "path", cfg.FFmpegPath)
	}

	st, err := store.New(cfg.DataDir)
	if err != nil {
		return err
	}
	mgr, err := stream.NewManager(stream.Options{
		FFmpegPath:    cfg.FFmpegPath,
		FFprobePath:   cfg.FFprobePath,
		FPS:           cfg.FPS,
		MaxHeight:     cfg.MaxHeight,
		JPEGQuality:   cfg.JPEGQuality,
		RTSPTransport: cfg.RTSPTransport,
		IdleTimeout:   cfg.IdleTimeout,
	}, st, cfg.MaxStreams, log)
	if err != nil {
		return err
	}
	if cfg.SeedDemo && len(mgr.List()) == 0 {
		for _, d := range cfg.DemoStreams {
			if _, err := mgr.Add(d.Name, d.URL); err != nil {
				log.Warn("could not seed demo stream", "url", d.URL, "err", err)
			}
		}
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(mgr, cfg, log),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "streams", len(mgr.List()), "fps", cfg.FPS, "max_height", cfg.MaxHeight)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	mgr.Shutdown() // stops FFmpeg and closes viewer sockets
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
