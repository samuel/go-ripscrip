package ripscrip

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
)

// warningScene causes every kind of warning that a file can, except those about icons
// and malformed commands. Each line is one kind.
var warningScene = []string{
	"!|cZZ",                   // drawing color
	"!|aZZ00",                 // palette index
	"!|a00ZZ",                 // master palette color
	"!|SZZ00",                 // fill pattern
	"!|S01ZZ",                 // fill color
	"!|=ZZ000001",             // line style
	"!|=00000000",             // line width
	"!|YZZ000100",             // font
	"!|WZZ",                   // write mode
	"!|1P00000000",            // empty clipboard
	"!|~",                     // unknown command
	"!|vZZZZZZZZ",             // viewport
	"!|1C000005050|1P0000ZZ0", // write mode for an image
}

// TestDefaultLogger checks that nothing is logged unless the caller asks for it. It
// changes the default logger, so it must not run in parallel with other tests.
func TestDefaultLogger(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	in := strings.Join(append(warningScene, "!|1I000000000x.icn", "!|cz"), "\n")
	for _, opts := range [][]Option{nil, {WithLogger(nil)}} {
		if _, err := Render(t.Context(), strings.NewReader(in), append(opts, WithLenient(true), WithViewport(true))...); err != nil {
			t.Fatal(err)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("logged without WithLogger:\n%s", buf.String())
	}
}

func TestWarningLimit(t *testing.T) {
	scenes := map[string]string{
		"malformed": "!|c!",
		"icon":      "!|1I000000000x.icn",
		"palette":   "!|Q" + strings.Repeat("ZZ", 16),
	}
	for _, line := range warningScene {
		scenes[line] = line
	}
	for name, line := range scenes {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			_, err := Render(t.Context(), strings.NewReader(strings.Repeat(line+"\n", 2000)),
				WithLenient(true), WithViewport(true), WithIconFS(fstest.MapFS{}),
				WithLogger(slog.New(slog.NewTextHandler(&buf, nil))))
			// Some scenes have only unknown or malformed commands.
			if err != nil && !errors.Is(err, ErrNoCommands) {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			if len(lines) != maxWarnings {
				t.Fatalf("logged %d warnings, want %d:\n%.500s", len(lines), maxWarnings, buf.String())
			}
			for i, l := range lines {
				if got, want := strings.Contains(l, "left out"), i == maxWarnings-1; got != want {
					t.Errorf("warning %d says that others are left out: %t, want %t", i+1, got, want)
				}
			}
			t.Log(lines[0])
		})
	}
}

// TestWarningKinds checks that one kind of warning doesn't use up the limit of another.
func TestWarningKinds(t *testing.T) {
	var buf bytes.Buffer
	in := strings.Repeat("!|cZZ\n", 100) + "!|S01ZZ\n"
	if _, err := Render(t.Context(), strings.NewReader(in), WithLogger(slog.New(slog.NewTextHandler(&buf, nil)))); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), `what="drawing color"`); n != maxWarnings {
		t.Errorf("logged %d warnings about the drawing color, want %d", n, maxWarnings)
	}
	if n := strings.Count(buf.String(), `what="fill color"`); n != 1 {
		t.Errorf("logged %d warnings about the fill color, want 1", n)
	}
}
