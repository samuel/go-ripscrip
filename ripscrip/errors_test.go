package ripscrip

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// errReader fails every read.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errReadFailed }

var errReadFailed = errors.New("read failed")

// TestRenderReadError checks that a read failure is reported rather than
// returning a partially drawn image with a nil error.
func TestRenderReadError(t *testing.T) {
	if _, err := Render(errReader{}); !errors.Is(err, errReadFailed) {
		t.Errorf("Render on a failing reader = %v, expected the read error", err)
	}
}

// TestRenderLongLine checks that a line past bufio.Scanner's default 64 KiB
// limit still parses instead of silently rendering nothing.
func TestRenderLongLine(t *testing.T) {
	img, err := Render(strings.NewReader("!|@0101" + strings.Repeat("A", 180*1024)))
	if err != nil {
		t.Fatalf("Render of a 180 KB line: %s", err)
	}
	n := 0
	for _, b := range img.Pix {
		if b != 0 {
			n++
		}
	}
	if n == 0 {
		t.Error("Render of a 180 KB line drew nothing")
	}
}

// TestSyntaxErrorUnwrap checks that the cause of a syntax error is reachable
// with errors.Is.
func TestSyntaxErrorUnwrap(t *testing.T) {
	_, err := Render(strings.NewReader("!|L01"))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Render of a truncated command = %v, expected it to wrap io.ErrUnexpectedEOF", err)
	}
}

// TestParserProgressAfterError checks that a caller that logs a decode error and
// keeps going moves on to the next line instead of retrying the same bytes.
func TestParserProgressAfterError(t *testing.T) {
	p := NewParser(strings.NewReader("!|L01\n!|@0505ok"))
	var errs int
	var texts []string
	for i := 0; p.Next(); i++ {
		if i > 10 {
			t.Fatal("parser did not make progress after a decode error")
		}
		cmd, err := p.Command()
		if err != nil {
			errs++
			continue
		}
		if txt, ok := cmd.(*TextXY); ok {
			texts = append(texts, txt.Text)
		}
	}
	if errs != 1 {
		t.Errorf("got %d errors, expected 1", errs)
	}
	if len(texts) != 1 || texts[0] != "ok" {
		t.Errorf("got text %q, expected [ok]", texts)
	}
}

// TestOutOfRangeDrawingStateClamps checks the phase 3.5 policy: out-of-range
// drawing state is clamped, and only unparseable input is an error.
func TestOutOfRangeDrawingStateClamps(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "set palette", input: "!|Q" + strings.Repeat("ZZ", 16)},
		{name: "one palette", input: "!|aZZZZ"},
		{name: "drawing color", input: "!|cZZ"},
		{name: "fill style", input: "!|SZZZZ"},
		{name: "line style", input: "!|=Z90000ZZ"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Render(strings.NewReader(tc.input)); err != nil {
				t.Errorf("Render(%q) = %v, expected it to clamp and continue", tc.input, err)
			}
		})
	}
}

// TestLineWidthZero checks that a thickness of 0, which the spec doesn't define,
// draws as thickness 1 rather than drawing nothing.
func TestLineWidthZero(t *testing.T) {
	const rect = "|R05052S2S"
	zero := renderPixelCount(t, "!|=00000000"+rect)
	one := renderPixelCount(t, "!|=00000001"+rect)
	if zero != one {
		t.Errorf("thickness 0 drew %d px, thickness 1 drew %d px; they should match", zero, one)
	}
}
