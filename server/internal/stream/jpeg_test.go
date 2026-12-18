package stream

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

func fakeJPEG(payload ...byte) []byte {
	out := append([]byte{0xFF, 0xD8}, payload...)
	return append(out, 0xFF, 0xD9)
}

func readAll(t *testing.T, s *FrameScanner) [][]byte {
	t.Helper()
	var frames [][]byte
	for {
		f, err := s.Next()
		if errors.Is(err, io.EOF) {
			return frames
		}
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		frames = append(frames, f)
	}
}

func TestFrameScannerSplitsConcatenatedFrames(t *testing.T) {
	a := fakeJPEG(1, 2, 3)
	b := fakeJPEG(0xFF, 0x00, 4) // stuffed 0xFF inside entropy data
	c := fakeJPEG()
	stream := bytes.Join([][]byte{a, b, c}, nil)

	got := readAll(t, NewFrameScanner(bytes.NewReader(stream), 1<<20))
	want := [][]byte{a, b, c}
	if len(got) != len(want) {
		t.Fatalf("got %d frames, want %d", len(got), len(want))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("frame %d = %x, want %x", i, got[i], want[i])
		}
	}
}

func TestFrameScannerHandlesMarkersSplitAcrossReads(t *testing.T) {
	a := fakeJPEG(9, 9, 9, 9)
	b := fakeJPEG(7, 7)
	// OneByteReader returns a single byte per Read, so every marker is split.
	r := iotest.OneByteReader(bytes.NewReader(append(append([]byte{}, a...), b...)))
	got := readAll(t, NewFrameScanner(r, 1<<20))
	if len(got) != 2 || !bytes.Equal(got[0], a) || !bytes.Equal(got[1], b) {
		t.Fatalf("got %x, want [%x %x]", got, a, b)
	}
}

func TestFrameScannerSkipsGarbageBetweenFrames(t *testing.T) {
	a := fakeJPEG(1)
	b := fakeJPEG(2)
	stream := append([]byte{0x00, 0x11, 0xFF}, a...)
	stream = append(stream, 0x42, 0x42)
	stream = append(stream, b...)

	got := readAll(t, NewFrameScanner(bytes.NewReader(stream), 1<<20))
	if len(got) != 2 || !bytes.Equal(got[0], a) || !bytes.Equal(got[1], b) {
		t.Fatalf("got %x, want [%x %x]", got, a, b)
	}
}

func TestFrameScannerRejectsOversizedFrames(t *testing.T) {
	huge := append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{0x01}, 4096)...)
	s := NewFrameScanner(bytes.NewReader(huge), 1024)
	if _, err := s.Next(); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("err = %v, want ErrFrameTooLarge", err)
	}
}
