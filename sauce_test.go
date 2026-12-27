package ripscrip

import (
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

// sauceRecord builds a SAUCE record with a file size of 0x0A0A, so that it
// contains newlines.
func sauceRecord(comments int) string {
	b := make([]byte, sauceSize)
	copy(b, "SAUCE00")
	copy(b[7:82], strings.Repeat(" ", 75))
	copy(b[7:], "Title")
	copy(b[42:], "Author")
	copy(b[82:], "19951231")
	b[90], b[91] = '\n', '\n'
	b[sauceCommentsOffset] = byte(comments)
	return string(b)
}

func sauceComments(n int) string {
	return "COMNT" + strings.Repeat("a comment"+strings.Repeat(" ", 55), n)
}

func TestParseSauce(t *testing.T) {
	const drawing = "!|c0F|@0505ok"
	want := []Command{&Color{Color: 15}, &TextXY{X: 5, Y: 5, Text: "ok"}}
	tests := []struct {
		name     string
		metadata string
		comments int
		after    []Command
	}{
		{name: "new line", metadata: "\r\n\x1a" + sauceRecord(0)},
		{name: "same line", metadata: "\x1a" + sauceRecord(0)},
		{name: "new line without an EOF character", metadata: "\r\n" + sauceRecord(0)},
		{name: "same line without an EOF character", metadata: sauceRecord(0)},
		{name: "one comment", metadata: "\x1a" + sauceComments(1) + sauceRecord(1), comments: 1},
		{name: "most comments", metadata: "\r\n\x1a" + sauceComments(255) + sauceRecord(255), comments: 255},
		{name: "text after it", metadata: "\x1a" + sauceRecord(0) + "end", after: []Command{&RawText{Text: "end"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			check := func(p *Parser) {
				t.Helper()
				var got []Command
				for p.Next() {
					cmd, err := p.Command()
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, cmd)
				}
				if len(got) != len(want)+1+len(tc.after) {
					t.Fatalf("got %d commands: %+v", len(got), got)
				}
				if !reflect.DeepEqual(got[:2], want) || !reflect.DeepEqual(got[3:], tc.after) && len(tc.after) != 0 {
					t.Errorf("got %+v around the record", got)
				}
				s, ok := got[2].(*Sauce)
				if !ok {
					t.Fatalf("got %T, expected *Sauce", got[2])
				}
				if s.Title != "Title" || s.Author != "Author" || s.FileSize != 0x0a0a || int(s.Comments) != tc.comments {
					t.Errorf("got %+v", s)
				}
			}
			check(NewParser(strings.NewReader(drawing + tc.metadata)))
			// The result must not depend on how the input is split into reads.
			check(NewParser(iotest.OneByteReader(strings.NewReader(drawing + tc.metadata))))
		})
	}
}

// TestParseNotSauce checks that text which only looks like the start of a record
// is kept.
func TestParseNotSauce(t *testing.T) {
	for _, text := range []string{
		"SAUCE00", "\x1aSAUCE00 is short", "COMNT", "\x1aCOMNT with no record",
		"SAUCE00 starts this line" + strings.Repeat(".", 200),
		"the word SAUCE00 in a line of text" + strings.Repeat(".", 200),
	} {
		if got, want := parseAll(t, text), []Command{&RawText{Text: text}}; !reflect.DeepEqual(got, want) {
			t.Errorf("%q parsed as %+v", text, got)
		}
	}
}

// TestSauceAfterContinuation checks that a record isn't joined to a command line
// that ends in a continuation.
func TestSauceAfterContinuation(t *testing.T) {
	p := NewParser(strings.NewReader("!|c0F\\\n\x1a" + sauceRecord(0)))
	if !p.Next() {
		t.Fatal("no commands")
	}
	if _, err := p.Command(); err == nil {
		t.Error("expected an error for the unfinished line")
	}
	if !p.Next() {
		t.Fatal("the record is missing")
	}
	if cmd, err := p.Command(); err != nil {
		t.Error(err)
	} else if _, ok := cmd.(*Sauce); !ok {
		t.Errorf("got %T, expected *Sauce", cmd)
	}
}
