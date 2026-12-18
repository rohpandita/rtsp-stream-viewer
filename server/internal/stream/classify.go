package stream

import (
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

// credentialsInURL matches "scheme://user:password@" so passwords that FFmpeg
// echoes in its log lines never reach API clients.
var credentialsInURL = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^/\s:@]*):[^@\s/]*@`)

// redactLogLine hides passwords in URLs that appear in free-form log text.
func redactLogLine(s string) string {
	return credentialsInURL.ReplaceAllString(s, "${1}:xxxxx@")
}

// errorRule maps a fragment of FFmpeg output to a message a user can act on.
type errorRule struct {
	needles []string
	message string
}

var errorRules = []errorRule{
	{[]string{"401 unauthorized", "authorization failed", "unauthorized"},
		"Authentication failed. Check the username and password in the URL."},
	{[]string{"403 forbidden"},
		"Access denied by the camera (403 Forbidden)."},
	{[]string{"404 not found", "server returned 404"},
		"Stream path not found on the server (404). Check the path after the host."},
	{[]string{"connection refused"},
		"Connection refused. Is the RTSP server running on that host and port?"},
	{[]string{"failed to resolve hostname", "name or service not known", "no such host", "getaddrinfo", "nodename nor servname"},
		"Host could not be resolved. Check the hostname."},
	{[]string{"no route to host", "network is unreachable", "host is unreachable"},
		"Host is unreachable from the server."},
	// Note: no bare "timeout" needle; FFmpeg prints "tcp://host?timeout=..."
	// in unrelated errors. -138 is ETIMEDOUT as reported on Windows.
	{[]string{"connection timed out", "timed out", "error number -138"},
		"Timed out while connecting to the stream."},
	{[]string{"connection reset", "broken pipe", "end of file"},
		"The camera closed the connection."},
	{[]string{"invalid data found", "could not find codec parameters", "no video stream"},
		"The source did not send a usable video track."},
	{[]string{"protocol not on whitelist", "protocol not found"},
		"Unsupported protocol. Only rtsp:// and rtsps:// sources are allowed."},
	{[]string{"tls handshake", "certificate", "gnutls", "openssl", "schannel"},
		"Secure (rtsps) handshake failed. Check the certificate or try rtsp://."},
}

// ClassifyError turns the tail of FFmpeg's log plus its exit error into a
// short, human readable explanation.
func ClassifyError(logLines []string, runErr error) string {
	if runErr != nil && errors.Is(runErr, exec.ErrNotFound) {
		return "FFmpeg is not installed on the server."
	}
	text := strings.ToLower(strings.Join(logLines, "\n"))
	for _, rule := range errorRules {
		for _, needle := range rule.needles {
			if strings.Contains(text, needle) {
				return rule.message
			}
		}
	}
	if runErr == nil {
		return "The source ended the stream."
	}
	if last := lastMeaningfulLine(logLines); last != "" {
		return truncate(redactLogLine(last), 180)
	}
	return "Stream stopped unexpectedly."
}

func lastMeaningfulLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.HasPrefix(l, "Press [q]") {
			continue
		}
		// Drop FFmpeg's "[rtsp @ 0x...]" component prefix.
		if strings.HasPrefix(l, "[") {
			if _, rest, ok := strings.Cut(l, "] "); ok {
				l = rest
			}
		}
		return l
	}
	return ""
}
