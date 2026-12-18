package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rtsp-viewer/server/internal/config"
	"rtsp-viewer/server/internal/store"
	"rtsp-viewer/server/internal/stream"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := stream.NewManager(stream.Options{FFmpegPath: "ffmpeg-does-not-exist"}, st, 4, log)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AllowedOrigins: []string{"https://viewer.example.com"}}
	srv := httptest.NewServer(New(mgr, cfg, log))
	t.Cleanup(func() { srv.Close(); mgr.Shutdown() })
	return srv
}

func call(t *testing.T, method, url, body string, headers ...string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func TestStreamLifecycle(t *testing.T) {
	srv := newTestServer(t)

	res, body := call(t, "POST", srv.URL+"/api/streams", `{"url":"http://not-rtsp"}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body["error"].(string), "rtsp://") {
		t.Fatalf("invalid URL: %d %v", res.StatusCode, body)
	}

	res, body = call(t, "POST", srv.URL+"/api/streams", `{"name":"Gate","url":"rtsp://u:secret@cam.local/gate"}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %v", res.StatusCode, body)
	}
	id := body["id"].(string)
	if strings.Contains(body["url"].(string), "secret") {
		t.Fatalf("password leaked in API response: %v", body["url"])
	}

	res, _ = call(t, "POST", srv.URL+"/api/streams", `{"url":"rtsp://u:secret@cam.local/gate"}`)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate: got %d, want 409", res.StatusCode)
	}

	res, body = call(t, "PATCH", srv.URL+"/api/streams/"+id, `{"name":"North gate"}`)
	if res.StatusCode != http.StatusOK || body["name"] != "North gate" {
		t.Fatalf("rename: %d %v", res.StatusCode, body)
	}

	res, body = call(t, "GET", srv.URL+"/api/streams", "")
	if streams := body["streams"].([]any); res.StatusCode != http.StatusOK || len(streams) != 1 {
		t.Fatalf("list: %d %v", res.StatusCode, body)
	}

	res, _ = call(t, "DELETE", srv.URL+"/api/streams/"+id, "")
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: got %d", res.StatusCode)
	}
	res, _ = call(t, "DELETE", srv.URL+"/api/streams/"+id, "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete: got %d, want 404", res.StatusCode)
	}
}

func TestCORSAndSocketOrigins(t *testing.T) {
	srv := newTestServer(t)

	res, _ := call(t, "GET", srv.URL+"/api/health", "", "Origin", "https://viewer.example.com")
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "https://viewer.example.com" {
		t.Fatalf("allowed origin header = %q", got)
	}
	res, _ = call(t, "GET", srv.URL+"/api/health", "", "Origin", "https://evil.example.com")
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected CORS header for foreign origin: %q", got)
	}

	res, _ = call(t, "GET", srv.URL+"/api/streams/st_missing/ws", "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("socket for missing stream: got %d, want 404", res.StatusCode)
	}
}

func TestUnknownAPIRouteReturnsJSON404(t *testing.T) {
	srv := newTestServer(t)
	res, body := call(t, "GET", srv.URL+"/api/nope", "")
	if res.StatusCode != http.StatusNotFound || body["error"] == nil {
		t.Fatalf("got %d %v", res.StatusCode, body)
	}
}
