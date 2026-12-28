package ripscrip

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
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
	if _, err := Render(t.Context(), errReader{}); !errors.Is(err, errReadFailed) {
		t.Errorf("Render on a failing reader = %v, expected the read error", err)
	}
}

// TestRenderLongLine checks that a line past bufio.Scanner's default 64 KiB
// limit still parses instead of silently rendering nothing.
func TestRenderLongLine(t *testing.T) {
	img, err := Render(t.Context(), strings.NewReader("!|@0101"+strings.Repeat("A", 180*1024)))
	if err != nil {
		t.Fatalf("Render of a 180 KB line: %s", err)
	}
	var n int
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
	_, err := Render(t.Context(), strings.NewReader("!|L01"))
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

// parseAll reads every command from in, failing on the first error.
func parseAll(t *testing.T, in string) []Command {
	t.Helper()
	p := NewParser(strings.NewReader(in))
	var cmds []Command
	for p.Next() {
		cmd, err := p.Command()
		if err != nil {
			t.Fatalf("parsing %q: %s", in, err)
		}
		cmds = append(cmds, cmd)
	}
	if err := p.Err(); err != nil {
		t.Fatalf("parsing %q: %s", in, err)
	}
	return cmds
}

// TestUnknownCommandSkipped checks that a command outside the table is reported
// and skipped rather than aborting the render. RIPscrip 2.0 defines commands this
// package doesn't implement, and a file using one should still draw the rest of
// itself, which is also what PabloDraw does.
func TestUnknownCommandSkipped(t *testing.T) {
	// Level 1 'Q' is not in the table. The text command after it must survive.
	cmds := parseAll(t, "!|1Q0000|@0505ok")
	if len(cmds) != 2 {
		t.Fatalf("got %d commands, expected 2: %+v", len(cmds), cmds)
	}
	unk, ok := cmds[0].(*UnknownCommand)
	if !ok {
		t.Fatalf("first command is %T, expected *UnknownCommand", cmds[0])
	}
	if unk.Level != 1 || unk.Cmd != 'Q' || unk.Raw != "1Q0000" {
		t.Errorf("got %+v, expected level 1 cmd Q raw \"1Q0000\"", unk)
	}
	if txt, ok := cmds[1].(*TextXY); !ok || txt.Text != "ok" {
		t.Errorf("second command is %+v, expected the text \"ok\"", cmds[1])
	}

	// End to end: the scene renders, and the text after the unknown command is
	// drawn rather than lost.
	withUnknown := renderPixelCount(t, "!|1Q0000|@0505ok")
	if plain := renderPixelCount(t, "!|@0505ok"); withUnknown != plain {
		t.Errorf("with an unknown command %d px were drawn, without it %d", withUnknown, plain)
	}
}

// TestUnknownCommandEscapedPipe checks where the skip stops. Commands are
// separated by '|', but a text argument holds a literal one as "\|", so scanning
// for a raw '|' would end the skip inside the unknown command and try to parse the
// rest of its arguments as a command of their own.
func TestUnknownCommandEscapedPipe(t *testing.T) {
	cmds := parseAll(t, `!|1Q00\|00|@0505ok`)
	if len(cmds) != 2 {
		t.Fatalf("got %d commands, expected 2: %+v", len(cmds), cmds)
	}
	if unk, ok := cmds[0].(*UnknownCommand); !ok {
		t.Fatalf("first command is %T, expected *UnknownCommand", cmds[0])
	} else if unk.Raw != `1Q00\|00` {
		t.Errorf("skipped %q, expected the whole command %q", unk.Raw, `1Q00\|00`)
	}
	if txt, ok := cmds[1].(*TextXY); !ok || txt.Text != "ok" {
		t.Errorf("second command is %+v, expected the text \"ok\"", cmds[1])
	}
}

// TestUnknownCommandAtEndOfLine checks the skip when there is no next command to
// resync to, on the line or in the file.
func TestUnknownCommandAtEndOfLine(t *testing.T) {
	cmds := parseAll(t, "!|@0505ok|1Q0000")
	if len(cmds) != 2 {
		t.Fatalf("got %d commands, expected 2: %+v", len(cmds), cmds)
	}
	if _, ok := cmds[1].(*UnknownCommand); !ok {
		t.Errorf("last command is %T, expected *UnknownCommand", cmds[1])
	}
}

// TestMalformedKnownCommandStillErrors checks that skipping unknown commands did
// not soften the contract for a known one: bad arguments are still an error, which
// is what testdata/bad/motion.rip and testdata/bad/stpats95.rip rely on.
func TestMalformedKnownCommandStillErrors(t *testing.T) {
	if _, err := Render(t.Context(), strings.NewReader("!|L01")); err == nil {
		t.Error("a truncated known command rendered successfully, expected an error")
	}
	if _, err := Render(t.Context(), strings.NewReader("!|c6|")); err == nil {
		t.Error("a known command with a bad MegaNum rendered successfully, expected an error")
	}
}

// TestOutOfRangeDrawingStateClamps checks that out-of-range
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
			if _, err := Render(t.Context(), strings.NewReader(tc.input)); err != nil {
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

// TestRenderLenient checks that WithLenient skips only the malformed command, and
// that without it the drawing up to the error is returned.
func TestRenderLenient(t *testing.T) {
	const before, bad, after = "!|@0505ok", "|c6", "|L0A0A2S2S"
	img, err := Render(t.Context(), strings.NewReader(before+bad+after))
	if _, ok := errors.AsType[SyntaxError](err); !ok {
		t.Fatalf("got error %v, expected a SyntaxError", err)
	}
	if img == nil || !bytes.Equal(img.Pix, renderPix(t, before)) {
		t.Error("the image doesn't hold what was drawn before the error")
	}

	img, err = Render(t.Context(), strings.NewReader(before+bad+after), WithLenient(true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Pix, renderPix(t, before+after)) {
		t.Error("the image differs from one without the malformed command")
	}

	if _, err := Render(t.Context(), errReader{}, WithLenient(true)); !errors.Is(err, errReadFailed) {
		t.Errorf("got %v for a failing reader, expected the read error", err)
	}
}

// TestRenderLenientFiles renders the files that fail to parse.
func TestRenderLenientFiles(t *testing.T) {
	for _, name := range []string{"motion.rip", "stpats95.rip"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(artFixturePath(t, "testdata/bad", name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := Render(t.Context(), f, WithLenient(true)); err != nil {
				t.Error(err)
			}
		})
	}
}

// cancelReader cancels a context when it is read for the second time, which is after
// the commands from the first read were drawn.
type cancelReader struct {
	lines  []string
	cancel context.CancelFunc
	reads  int
}

func (r *cancelReader) Read(b []byte) (int, error) {
	if r.reads == len(r.lines) {
		return 0, io.EOF
	}
	if r.reads == 1 {
		r.cancel()
	}
	n := copy(b, r.lines[r.reads])
	r.reads++
	return n, nil
}

// TestRenderCanceled checks that a render stops between commands when its context is
// canceled, and returns what was drawn until then.
func TestRenderCanceled(t *testing.T) {
	const first, second, third = "!|@0505ok\n", "!|L0A0A2S2S\n", "!|R05052S2S\n"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// The parser needs the second read to know that the first line doesn't continue, or
	// to look for the next one, so at most one more command is drawn after canceling.
	img, err := Render(ctx, &cancelReader{lines: []string{first, second, third}, cancel: cancel})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v, expected context.Canceled", err)
	}
	if !bytes.Equal(img.Pix, renderPix(t, first)) && !bytes.Equal(img.Pix, renderPix(t, first+second)) {
		t.Error("the image doesn't hold what was drawn before canceling")
	}

	img, err = Render(ctx, strings.NewReader(first))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v for a context that was already canceled, expected context.Canceled", err)
	}
	if slices.ContainsFunc(img.Pix, func(b byte) bool { return b != 0 }) {
		t.Error("drew with a context that was already canceled")
	}
}

// TestRenderNoCommands checks which input counts as having no RIPscrip commands.
func TestRenderNoCommands(t *testing.T) {
	tests := []struct {
		name  string
		input string
		opts  []Option
		want  error
	}{
		{name: "empty", want: ErrNoCommands},
		{name: "text", input: "hello\nworld\n", want: ErrNoCommands},
		{name: "unknown command", input: "!|1Q0000", want: ErrNoCommands},
		{name: "SAUCE", input: "hello\x1aSAUCE00" + strings.Repeat(" ", 121), want: ErrNoCommands},
		{name: "skipped malformed command", input: "!|L01", opts: []Option{WithLenient(true)}, want: ErrNoCommands},
		{name: "text and a command", input: "hello\n!|c0F"},
		{name: "no more", input: "!|#"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			img, err := Render(t.Context(), strings.NewReader(tc.input), tc.opts...)
			if !errors.Is(err, tc.want) {
				t.Errorf("got error %v, expected %v", err, tc.want)
			}
			if img == nil {
				t.Error("got no image")
			}
		})
	}
}
