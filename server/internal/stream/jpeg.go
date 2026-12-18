package stream

import (
	"bytes"
	"errors"
	"io"
)

var (
	jpegSOI = []byte{0xFF, 0xD8} // start of image
	jpegEOI = []byte{0xFF, 0xD9} // end of image
)

// ErrFrameTooLarge is returned when no end-of-image marker shows up within
// the size budget, which means the input is not an MJPEG stream.
var ErrFrameTooLarge = errors.New("mjpeg frame exceeds size limit")

// FrameScanner splits a raw MJPEG byte stream (concatenated JPEG images, as
// produced by `ffmpeg -f mjpeg pipe:1`) into individual frames.
//
// Inside JPEG entropy-coded data every 0xFF byte is followed by a stuffed
// 0x00, so 0xFFD9 can only appear as the real end-of-image marker. FFmpeg's
// encoder writes no embedded thumbnails, so scanning for it is safe.
type FrameScanner struct {
	r        io.Reader
	buf      []byte
	chunk    []byte
	scanFrom int
	maxFrame int
	err      error
}

// NewFrameScanner returns a scanner that rejects frames larger than maxFrame.
func NewFrameScanner(r io.Reader, maxFrame int) *FrameScanner {
	return &FrameScanner{
		r:        r,
		buf:      make([]byte, 0, 256<<10),
		chunk:    make([]byte, 64<<10),
		maxFrame: maxFrame,
	}
}

// Next blocks until a complete JPEG frame is available. The returned slice
// is owned by the caller.
func (s *FrameScanner) Next() ([]byte, error) {
	for {
		if frame, ok := s.extract(); ok {
			return frame, nil
		}
		if s.err != nil {
			return nil, s.err
		}
		if len(s.buf) > s.maxFrame {
			s.buf = s.buf[:0]
			s.scanFrom = 0
			return nil, ErrFrameTooLarge
		}
		n, err := s.r.Read(s.chunk)
		s.buf = append(s.buf, s.chunk[:n]...)
		if err != nil {
			s.err = err
		}
	}
}

func (s *FrameScanner) extract() ([]byte, bool) {
	start := bytes.Index(s.buf, jpegSOI)
	if start < 0 {
		// Keep a trailing 0xFF: it may be the first half of a marker.
		if n := len(s.buf); n > 0 && s.buf[n-1] == 0xFF {
			s.buf = append(s.buf[:0], 0xFF)
		} else {
			s.buf = s.buf[:0]
		}
		s.scanFrom = 0
		return nil, false
	}
	if start > 0 {
		s.buf = append(s.buf[:0], s.buf[start:]...)
		s.scanFrom = 0
	}

	from := max(len(jpegSOI), s.scanFrom)
	idx := bytes.Index(s.buf[from:], jpegEOI)
	if idx < 0 {
		// Resume the search one byte back next time, so a marker split
		// across two reads is still found.
		s.scanFrom = max(len(jpegSOI), len(s.buf)-1)
		return nil, false
	}
	end := from + idx + len(jpegEOI)
	frame := make([]byte, end)
	copy(frame, s.buf[:end])
	s.buf = append(s.buf[:0], s.buf[end:]...)
	s.scanFrom = 0
	return frame, true
}
