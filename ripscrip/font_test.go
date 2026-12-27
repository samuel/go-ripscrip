package ripscrip

import (
	"bytes"
	"testing"
)

// TestFontOrder pins the RIPscrip font numbering. The order comes from sorting
// the embedded file names against fontOrder in init, so a font file that is
// renamed without updating that list sorts to the end rather than failing, which
// would renumber every font after it. The identity checked here is the name
// inside the font file, not its filename, so this catches that.
func TestFontOrder(t *testing.T) {
	want := []string{"TRIP", "LITT", "SANS", "GOTH", "SCRI", "SIMP", "TSCR", "LCOM", "EURO", "BOLD"}
	if len(fonts) != len(want)+1 {
		t.Fatalf("loaded %d fonts, expected %d", len(fonts), len(want)+1)
	}
	if _, ok := fonts[0].(*bitmapFont); !ok {
		t.Errorf("font 0 is %T, expected the CP437 bitmap font", fonts[0])
	}
	for i, name := range want {
		f, ok := fonts[i+1].(bgiFont)
		if !ok {
			t.Errorf("font %d is %T, expected a BGI stroke font", i+1, fonts[i+1])
			continue
		}
		if f.InternalName != name {
			t.Errorf("font %d is %q, expected %q", i+1, f.InternalName, name)
		}
	}
}

func TestLoadBitmapFontInvalid(t *testing.T) {
	for _, tc := range []struct{ size, w, h int }{{2047, 8, 8}, {2049, 8, 8}, {0, 8, 8}, {2048, 9, 8}} {
		if _, err := loadBitmapFontReader(bytes.NewReader(make([]byte, tc.size)), tc.w, tc.h); err == nil {
			t.Errorf("%d bytes loaded as a %dx%d font, expected an error", tc.size, tc.w, tc.h)
		}
	}
}

// TestFontStyleUnchanged checks that executing a command doesn't modify it.
func TestFontStyleUnchanged(t *testing.T) {
	cmd := &FontStyle{Size: 99}
	if err := NewRenderer().ExecuteCommand(cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.Size != 99 {
		t.Errorf("size changed to %d", cmd.Size)
	}
}
