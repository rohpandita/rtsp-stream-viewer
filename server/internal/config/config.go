// Package config loads runtime settings from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// DemoStream is a suggested stream the UI offers as a one-click quick add.
type DemoStream struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Config holds every tunable setting of the server.
type Config struct {
	Addr           string
	FFmpegPath     string
	FFprobePath    string
	DataDir        string
	StaticDir      string
	AllowedOrigins []string
	MaxStreams     int
	IdleTimeout    time.Duration
	FPS            int
	MaxHeight      int
	JPEGQuality    int
	RTSPTransport  string
	DemoStreams    []DemoStream
	SeedDemo       bool
}

// Load reads the configuration from the environment, applying sane defaults.
func Load() Config {
	return Config{
		Addr:           env("ADDR", ":"+env("PORT", "8080")),
		FFmpegPath:     env("FFMPEG_PATH", "ffmpeg"),
		FFprobePath:    env("FFPROBE_PATH", "ffprobe"),
		DataDir:        env("DATA_DIR", "data"),
		StaticDir:      env("STATIC_DIR", ""),
		AllowedOrigins: splitList(env("ALLOWED_ORIGINS", "*")),
		MaxStreams:     clamp(envInt("MAX_STREAMS", 16), 1, 64),
		IdleTimeout:    envDuration("IDLE_TIMEOUT", 15*time.Second),
		FPS:            clamp(envInt("STREAM_FPS", 15), 1, 30),
		MaxHeight:      clamp(envInt("STREAM_MAX_HEIGHT", 720), 144, 2160),
		JPEGQuality:    clamp(envInt("STREAM_JPEG_QUALITY", 5), 2, 31),
		RTSPTransport:  strings.ToLower(env("RTSP_TRANSPORT", "tcp")),
		DemoStreams:    parseDemoStreams(env("DEMO_STREAMS", "")),
		SeedDemo:       envBool("SEED_DEMO_STREAMS", false),
	}
}

// parseDemoStreams parses "Name|rtsp://host/path;Other|rtsp://..." entries.
func parseDemoStreams(raw string) []DemoStream {
	var out []DemoStream
	for _, entry := range strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '\n' }) {
		name, url, ok := strings.Cut(strings.TrimSpace(entry), "|")
		if !ok {
			name, url = "", name
		}
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}
		out = append(out, DemoStream{Name: strings.TrimSpace(name), URL: url})
	}
	return out
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(env(key, "")); err == nil {
		return n
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if b, err := strconv.ParseBool(env(key, "")); err == nil {
		return b
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(env(key, "")); err == nil && d > 0 {
		return d
	}
	return fallback
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, strings.TrimRight(p, "/"))
		}
	}
	return out
}

func clamp(v, lo, hi int) int {
	return max(lo, min(hi, v))
}
