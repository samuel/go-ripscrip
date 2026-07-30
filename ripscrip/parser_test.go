package ripscrip

import (
	"strings"
	"testing"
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
