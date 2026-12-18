package stream

import (
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
)

const maxURLLength = 2048

// ValidationError reports user input that cannot be accepted.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(msg string) error { return &ValidationError{Msg: msg} }

// ValidateURL checks that raw is a well-formed RTSP(S) URL and returns it in
// normalized form. Only rtsp:// and rtsps:// are accepted: the URL is handed
// to FFmpeg, so other schemes (file://, http://, concat:, ...) must never get
// through.
func ValidateURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", invalid("Stream URL is required")
	}
	if len(s) > maxURLLength {
		return "", invalid("Stream URL is too long")
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", invalid("Stream URL must not contain spaces")
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", invalid("That doesn't look like a valid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "rtsp" && scheme != "rtsps" {
		return "", invalid("URL must start with rtsp:// or rtsps://")
	}
	if u.Hostname() == "" {
		return "", invalid("URL must include a host, e.g. rtsp://192.168.1.20:554/stream")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", invalid("Port must be between 1 and 65535")
		}
	}
	u.Scheme = scheme
	return u.String(), nil
}

// RedactURL hides the password of a URL so it is safe to show in the UI.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Redacted()
}

// NameFromURL derives a friendly display name from the URL's last path
// segment, falling back to the host name.
func NameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "Camera"
	}
	base := strings.Trim(path.Base(strings.TrimRight(u.Path, "/")), "/. ")
	if base == "" {
		base = u.Hostname()
	}
	base = strings.NewReplacer("-", " ", "_", " ").Replace(base)
	words := strings.Fields(base)
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	if len(words) == 0 {
		return "Camera"
	}
	return truncate(strings.Join(words, " "), maxNameLength)
}

const maxNameLength = 60

// CleanName trims a user supplied name and caps its length.
func CleanName(name string) string {
	return truncate(strings.Join(strings.Fields(name), " "), maxNameLength)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n]))
}
