package ripscrip

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// writeCommands writes cmds and parses the result back.
func writeCommands(t *testing.T, cmds ...Command) (string, []Command) {
	t.Helper()
	var buf bytes.Buffer
	w := NewWriter(&buf)
	for _, cmd := range cmds {
		if err := w.Command(cmd); err != nil {
			t.Fatalf("Command(%T): %s", cmd, err)
		}
	}
	out := buf.String()

	p := NewParser(strings.NewReader(out))
	var got []Command
	for p.Next() {
		cmd, err := p.Command()
		if err != nil {
			t.Fatalf("parsing %q: %s", out, err)
		}
		got = append(got, cmd)
	}
	if err := p.Err(); err != nil {
		t.Fatalf("parsing %q: %s", out, err)
	}
	return out, got
}

// TestWriterRoundTrip covers every field kind decodeValue accepts, so anything
// the parser can read the writer can write back unchanged.
func TestWriterRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		cmd  Command
	}{
		{"ints", &Line{X0: 1, Y0: 2, X1: 300, Y1: 349}},
		{"text", &TextXY{X: 5, Y: 6, Text: "hello world"}},
		{"empty text", &TextXY{X: 5, Y: 6, Text: ""}},
		{"array of ints", &SetPalette{Palette: [16]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 63}}},
		{"array of uint8", &FillPattern{Pattern: [8]uint8{0xff, 0x00, 0xaa, 0x55, 1, 2, 3, 4}, Color: 9}},
		{"uint field", &SetWriteMode{Mode: WriteModeXOR}},
		{"slice of structs", &Polygon{Points: []Point{{X: 1, Y: 2}, {X: 3, Y: 4}, {X: 5, Y: 6}}}},
		{"polyline", &PolyLine{Points: []Point{{X: 10, Y: 20}, {X: 30, Y: 40}}}},
		{"filled polygon", &FilledPolygon{Points: []Point{{X: 1, Y: 1}, {X: 2, Y: 2}, {X: 3, Y: 3}}}},
		{"empty slice", &PolyLine{Points: []Point{}}},
		{"no fields", &NoMore{}},
		{"mixed", &LineStyle{OffDraw: 0, Style: 4, UserPat: 0xF0F0, Thick: 3}},
		{"trailing string", &LoadIcon{X: 10, Y: 20, Mode: WriteModeXOR, Clipboard: 1, Res: 36, Filename: "button.icn"}},
		{"font style", &FontStyle{Font: 2, Direction: TextDirectionVertical, Size: 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, got := writeCommands(t, tc.cmd)
			if len(got) != 1 {
				t.Fatalf("wrote %q, parsed back %d commands, expected 1: %+v", out, len(got), got)
			}
			if !reflect.DeepEqual(got[0], tc.cmd) {
				t.Errorf("wrote %q\n got %#v\nwant %#v", out, got[0], tc.cmd)
			}
		})
	}
}

// TestWriterUntaggedFields checks that a command whose fields have no ripscrip
// tag can be written. These used to panic in infoForStruct.
func TestWriterUntaggedFields(t *testing.T) {
	t.Run("raw text", func(t *testing.T) {
		out, got := writeCommands(t, &RawText{Text: "hello"})
		if len(got) != 1 {
			t.Fatalf("wrote %q, parsed %d commands", out, len(got))
		}
		txt, ok := got[0].(*RawText)
		if !ok || txt.Text != "hello" {
			t.Errorf("wrote %q, parsed back %#v", out, got[0])
		}
		if strings.HasPrefix(out, "!|") {
			t.Errorf("raw text was written as a command: %q", out)
		}
	})

	t.Run("raw text keeps its own line", func(t *testing.T) {
		out, got := writeCommands(t, &Color{Color: 7}, &RawText{Text: "hello"}, &Color{Color: 8})
		if len(got) != 3 {
			t.Fatalf("wrote %q, parsed %d commands: %+v", out, len(got), got)
		}
		if _, ok := got[1].(*RawText); !ok {
			t.Errorf("wrote %q, expected the middle command to be raw text, got %#v", out, got[1])
		}
	})

	t.Run("text variable", func(t *testing.T) {
		out, got := writeCommands(t, &TextVariable{Name: "DATE"})
		if len(got) != 1 {
			t.Fatalf("wrote %q, parsed %d commands", out, len(got))
		}
		v, ok := got[0].(*TextVariable)
		if !ok || v.Name != "DATE" {
			t.Errorf("wrote %q, parsed back %#v", out, got[0])
		}
	})
}

// TestWriterUnregisteredCommand checks that a command with no entry in the
// command table is an error rather than a NUL command byte.
func TestWriterUnregisteredCommand(t *testing.T) {
	var buf bytes.Buffer
	err := NewWriter(&buf).Command(&Sauce{})
	if err == nil {
		t.Fatalf("writing an unregistered command succeeded, emitting %q", buf.String())
	}
	if buf.Len() != 0 {
		t.Errorf("wrote %q despite failing", buf.String())
	}
}

// TestWriterEscapesText checks that text containing the characters the parser
// treats specially still round trips.
func TestWriterEscapesText(t *testing.T) {
	tests := []string{
		"a|b",
		`a\b`,
		"a!b",
		`ends with a backslash\`,
		`|`,
		`\\`,
		`a|b\c!d`,
		"!|not a command",
	}
	for _, text := range tests {
		t.Run(text, func(t *testing.T) {
			out, got := writeCommands(t, &TextXY{X: 1, Y: 1, Text: text})
			if len(got) != 1 {
				t.Fatalf("wrote %q, parsed %d commands: %+v", out, len(got), got)
			}
			txt, ok := got[0].(*TextXY)
			if !ok {
				t.Fatalf("wrote %q, parsed back %#v", out, got[0])
			}
			if txt.Text != text {
				t.Errorf("wrote %q, text came back as %q, expected %q", out, txt.Text, text)
			}
		})
	}
}

// TestWriterLineLength checks that no line overruns the limit, including a single
// command too long for a line of its own, which is split with continuations.
func TestWriterLineLength(t *testing.T) {
	check := func(t *testing.T, out string) {
		t.Helper()
		for i, line := range strings.Split(out, "\n") {
			if len(line) > maxLineLen {
				t.Errorf("line %d is %d chars, over the %d limit: %q", i+1, len(line), maxLineLen, line)
			}
		}
	}

	t.Run("many short commands", func(t *testing.T) {
		cmds := make([]Command, 0, 40)
		for i := range 40 {
			cmds = append(cmds, &Line{X0: i, Y0: i, X1: 639, Y1: 349})
		}
		out, got := writeCommands(t, cmds...)
		check(t, out)
		if len(got) != len(cmds) {
			t.Errorf("wrote %d commands, parsed back %d", len(cmds), len(got))
		}
	})

	t.Run("one long command wraps", func(t *testing.T) {
		poly := &Polygon{}
		for i := range 30 {
			poly.Points = append(poly.Points, Point{X: i * 7, Y: i * 11})
		}
		out, got := writeCommands(t, poly)
		check(t, out)
		if !strings.Contains(out, "\\\n") {
			t.Errorf("expected a continuation, got %q", out)
		}
		if len(got) != 1 || !reflect.DeepEqual(got[0], poly) {
			t.Errorf("wrote %q, parsed back %+v", out, got)
		}
	})

	t.Run("long text wraps without breaking escapes", func(t *testing.T) {
		// Backslashes at the split point must not be mistaken for continuations.
		text := strings.Repeat(`ab\`, 40)
		out, got := writeCommands(t, &TextXY{X: 1, Y: 1, Text: text})
		check(t, out)
		if len(got) != 1 {
			t.Fatalf("wrote %q, parsed %d commands", out, len(got))
		}
		if txt, ok := got[0].(*TextXY); !ok || txt.Text != text {
			t.Errorf("wrote %q, text came back as %#v", out, got[0])
		}
	})
}
