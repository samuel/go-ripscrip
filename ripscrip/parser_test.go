package ripscrip

import (
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// TestParseTextEscapes checks where an escaped separator ends a text field and
// that the escapes are removed from the decoded text.
func TestParseTextEscapes(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		rest string
	}{
		{name: "plain", in: `|@0101ABC`, want: "ABC"},
		{name: "separator ends field", in: `|@0101ABC|D`, want: "ABC", rest: "|D"},
		{name: "escaped separator", in: `|@0101A\|BB|C`, want: "A|BB", rest: "|C"},
		{name: "escaped bang", in: `|@0101A\!B`, want: "A!B"},
		{name: "escaped backslash", in: `|@0101A\\B`, want: `A\B`},
		{name: "escaped backslash then separator", in: `|@0101A\\|B`, want: `A\`, rest: "|B"},
		{name: "trailing backslash", in: `|@0101AB\`, want: `AB\`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd, n, err := decodeCommand(tc.in)
			if err != nil {
				t.Fatalf("decodeCommand(%q): %s", tc.in, err)
			}
			txt, ok := cmd.(*TextXY)
			if !ok {
				t.Fatalf("decodeCommand(%q) = %T, expected *TextXY", tc.in, cmd)
			}
			if txt.Text != tc.want {
				t.Errorf("decodeCommand(%q) text = %q, expected %q", tc.in, txt.Text, tc.want)
			}
			if rest := tc.in[n:]; rest != tc.rest {
				t.Errorf("decodeCommand(%q) left %q, expected %q", tc.in, rest, tc.rest)
			}
		})
	}
}

// TestParseLineContinuation checks that a trailing backslash continues the line
// but an escaped one, written as a pair, does not.
func TestParseLineContinuation(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "no continuation", in: "!|@0101AB\n!|@0202CD", want: "AB"},
		{name: "continuation", in: "!|@0101AB\\\nCD", want: "ABCD"},
		{name: "escaped backslash at end of line", in: "!|@0101AB\\\\\n!|@0202CD", want: `AB\`},
		{name: "literal backslash then continuation", in: "!|@0101AB\\\\\\\nCD", want: `AB\CD`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(strings.NewReader(tc.in))
			if !p.Next() {
				t.Fatal("no command")
			}
			cmd, err := p.Command()
			if err != nil {
				t.Fatalf("Command(): %s", err)
			}
			txt, ok := cmd.(*TextXY)
			if !ok {
				t.Fatalf("got %T, expected *TextXY", cmd)
			}
			if txt.Text != tc.want {
				t.Errorf("text = %q, expected %q", txt.Text, tc.want)
			}
		})
	}
}

// TestParseEmptyCommand checks that an empty command is skipped without taking the
// command after it along.
func TestParseEmptyCommand(t *testing.T) {
	for _, in := range []string{"!|c0F|", "!|c0F|\n!|", "!||c0F", "!|||c0F||", "!|\n!|c0F"} {
		if got, want := parseAll(t, in), []Command{&Color{Color: 15}}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q parsed as %+v, expected only the color", in, got)
		}
	}
	if got := parseAll(t, "!|"); len(got) != 0 {
		t.Errorf("an empty command parsed as %+v, expected nothing", got)
	}
}

// TestParseControlPrefix checks the alternate starting characters, which unlike
// "!" also work in the middle of a line.
func TestParseControlPrefix(t *testing.T) {
	col := &Color{Color: 15}
	tests := []struct {
		in   string
		want []Command
	}{
		{"\x01|c0F", []Command{col}},
		{"\x02|c0F", []Command{col}},
		{"hello\x01|c0F|c0F", []Command{&RawText{Text: "hello"}, col, col}},
		{"hello!\x02|c0F\\\n|c0F", []Command{&RawText{Text: "hello!"}, col, col}},
		{"a\x01b\x02|c0F", []Command{&RawText{Text: "a\x01b"}, col}},
		{"hello !|c0F", []Command{&RawText{Text: "hello !|c0F"}}},
		{" !|c0F", []Command{&RawText{Text: " !|c0F"}}},
		{"\x01", []Command{&RawText{Text: "\x01"}}},
	}
	for _, tc := range tests {
		if got := parseAll(t, tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q parsed as %+v, expected %+v", tc.in, got, tc.want)
		}
	}
}

// TestParseResync checks that the rest of a line survives a malformed command.
func TestParseResync(t *testing.T) {
	p := NewParser(strings.NewReader(`!|c6|c0F|@01g1a\|b|c0E` + "\n!|c0D"))
	var colors []int
	var errs int
	for p.Next() {
		cmd, err := p.Command()
		if err != nil {
			errs++
			continue
		}
		c, ok := cmd.(*Color)
		if !ok {
			t.Fatalf("got %+v, expected only colors", cmd)
		}
		colors = append(colors, c.Color)
	}
	if errs != 2 || !slices.Equal(colors, []int{15, 14, 13}) {
		t.Errorf("got %d errors and colors %v, expected 2 and [15 14 13]", errs, colors)
	}
}

// TestParserLive checks that a complete line is parsed without waiting for more
// input, as a program connected to a BBS needs.
func TestParserLive(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan Command, 1)
	go func() {
		p := NewParser(r)
		p.Next()
		cmd, _ := p.Command()
		done <- cmd
	}()
	if _, err := io.WriteString(w, "!|c0F\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case cmd := <-done:
		if _, ok := cmd.(*Color); !ok {
			t.Errorf("got %+v, expected a color", cmd)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the parser is waiting for more input")
	}
}

// TestParserOffset checks the position after each command, up to the end of its
// line but not including the line break.
func TestParserOffset(t *testing.T) {
	const in = "!|c0F|c0E\r\ntext\n!|c0F\\\n|c0E\n\x01|#|#|#"
	// The first command of the continued line ends at 21, but the "\\\n" after it is
	// counted too.
	want := []int{5, 9, 15, 23, 27, 31, 33, 35}
	p := NewParser(iotest.OneByteReader(strings.NewReader(in)))
	var got []int
	for p.Next() {
		if _, err := p.Command(); err != nil {
			t.Fatal(err)
		}
		got = append(got, p.Offset())
	}
	if !slices.Equal(got, want) {
		t.Errorf("got offsets %v, expected %v", got, want)
	}
}
