package stream

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr string
	}{
		{in: "rtsp://192.168.1.20:554/stream1", want: "rtsp://192.168.1.20:554/stream1"},
		{in: "  RTSP://cam.local/live  ", want: "rtsp://cam.local/live"},
		{in: "rtsps://user:p%40ss@cam.example.com/ch1", want: "rtsps://user:p%40ss@cam.example.com/ch1"},
		{in: "", wantErr: "required"},
		{in: "http://example.com/video", wantErr: "rtsp://"},
		{in: "file:///etc/passwd", wantErr: "rtsp://"},
		{in: "concat:rtsp://a|rtsp://b", wantErr: "rtsp://"},
		{in: "rtsp:///no-host", wantErr: "host"},
		{in: "rtsp://cam:99999/x", wantErr: "Port"},
		{in: "rtsp://cam/with space", wantErr: "spaces"},
		{in: "rtsp://" + strings.Repeat("a", 3000), wantErr: "too long"},
	}
	for _, tt := range tests {
		got, err := ValidateURL(tt.in)
		if tt.wantErr != "" {
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.Contains(ve.Msg, tt.wantErr) {
				t.Errorf("ValidateURL(%q) err = %v, want message containing %q", tt.in, err, tt.wantErr)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ValidateURL(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestRedactURLHidesPassword(t *testing.T) {
	got := RedactURL("rtsp://admin:hunter2@10.0.0.5/live")
	if strings.Contains(got, "hunter2") || !strings.Contains(got, "admin") {
		t.Fatalf("RedactURL leaked or dropped credentials: %q", got)
	}
}

func TestNameFromURL(t *testing.T) {
	cases := map[string]string{
		"rtsp://localhost:8554/front-door":      "Front Door",
		"rtsp://cam.local/streams/parking_lot/": "Parking Lot",
		"rtsp://192.168.1.9:554":                "192.168.1.9",
		"rtsp://user:pw@garage.example.com/":    "Garage.example.com",
	}
	for in, want := range cases {
		if got := NameFromURL(in); got != want {
			t.Errorf("NameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyError(t *testing.T) {
	cases := []struct {
		log  string
		want string
	}{
		{"[rtsp @ 0x1] method DESCRIBE failed: 401 Unauthorized", "Authentication failed"},
		{"[rtsp @ 0x1] method DESCRIBE failed: 404 Not Found", "not found"},
		{"[tcp @ 0x1] Connection to tcp://h:554?timeout=8000000 failed: Connection refused", "Connection refused"},
		{"[tcp @ 0x1] Connection to tcp://h:554?timeout=8000000 failed: Error number -138 occurred", "Timed out"},
		{"[tcp @ 0x1] Failed to resolve hostname nope.invalid: No such host is known.", "could not be resolved"},
	}
	for _, c := range cases {
		if got := ClassifyError([]string{c.log}, errors.New("exit status 1")); !strings.Contains(got, c.want) {
			t.Errorf("ClassifyError(%q) = %q, want it to mention %q", c.log, got, c.want)
		}
	}
	// "?timeout=" in an unrelated error must not be reported as a timeout.
	got := ClassifyError([]string{"[tcp @ 0x1] Connection to tcp://h?timeout=1 failed: weird thing"}, errors.New("exit status 1"))
	if strings.Contains(got, "Timed out") {
		t.Errorf("false timeout classification: %q", got)
	}
}

func TestClassifyErrorRedactsCredentials(t *testing.T) {
	line := "[in#0 @ 0x1] Error opening input rtsp://admin:s3cret@cam.local/live: Weird failure"
	got := ClassifyError([]string{line}, errors.New("exit status 1"))
	if strings.Contains(got, "s3cret") {
		t.Fatalf("password leaked: %q", got)
	}
	if !strings.Contains(got, "rtsp://admin:xxxxx@cam.local/live") {
		t.Fatalf("expected redacted URL, got %q", got)
	}
}
