package nmhost

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func frame(n uint32, body string) []byte {
	b := binary.NativeEndian.AppendUint32(nil, n)
	return append(b, body...)
}

func TestRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	for _, m := range []string{`{"id":1}`, ``, `{"x":"ñ"}`} {
		if err := WriteMessage(&buf, []byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	// Prefijo de 4 bytes en el orden nativo (little endian en arm64 y amd64).
	if got := buf.Bytes()[:4]; !bytes.Equal(got, []byte{8, 0, 0, 0}) {
		t.Errorf("prefix = %v", got)
	}
	for _, want := range []string{`{"id":1}`, ``, `{"x":"ñ"}`} {
		got, err := ReadMessage(&buf, 100)
		if err != nil || string(got) != want {
			t.Fatalf("read = %q, %v; want %q", got, err, want)
		}
	}
	if _, err := ReadMessage(&buf, 100); err != io.EOF {
		t.Errorf("at end: %v, want io.EOF", err)
	}
}

func TestTruncated(t *testing.T) {
	for name, in := range map[string][]byte{
		"header": {5, 0},
		"body":   frame(10, "abc"),
	} {
		if _, err := ReadMessage(bytes.NewReader(in), 100); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s: %v, want ErrUnexpectedEOF", name, err)
		}
	}
	// Un mensaje demasiado grande que se corta también es un corte.
	if _, err := ReadMessage(bytes.NewReader(frame(200, "abc")), 100); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("large truncated: %v", err)
	}
}

func TestTooLargeIsSkipped(t *testing.T) {
	in := append(frame(200, strings.Repeat("x", 200)), frame(2, "ok")...)
	r := bytes.NewReader(in)
	_, err := ReadMessage(r, 100)
	var tl *TooLargeError
	if !errors.As(err, &tl) || tl.Size != 200 || tl.Limit != 100 {
		t.Fatalf("err = %v", err)
	}
	if got, err := ReadMessage(r, 100); err != nil || string(got) != "ok" {
		t.Errorf("next = %q, %v", got, err)
	}
}

func TestCorruptLength(t *testing.T) {
	if _, err := ReadMessage(bytes.NewReader(frame(MaxFromChrome+1, "")), 100); !errors.Is(err, ErrCorrupt) {
		t.Errorf("err = %v", err)
	}
}

func TestWriteRefusesOverChromeLimit(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteMessage(&buf, make([]byte, MaxToChrome)); err != nil {
		t.Errorf("exactly the limit: %v", err)
	}
	buf.Reset()
	var tl *TooLargeError
	if err := WriteMessage(&buf, make([]byte, MaxToChrome+1)); !errors.As(err, &tl) || buf.Len() != 0 {
		t.Errorf("over the limit: %v, wrote %d", err, buf.Len())
	}
}
