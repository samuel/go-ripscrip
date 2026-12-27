// This test is in the external test package on purpose. stockfonts must not
// import bgifont, but if a convenience accessor is ever added there that does,
// an internal test importing it would become an import cycle.
package bgifont_test

import (
	"bytes"
	"io/fs"
	"testing"

	"github.com/samuel/ripscrip/bgifont"
	"github.com/samuel/ripscrip/bgifont/stockfonts"
)

func TestLoad(t *testing.T) {
	files, err := fs.Glob(stockfonts.FS(), "*.chr")
	if err != nil {
		t.Fatal(err)
	}
	// Exact count, not just non-empty: a font renamed so it no longer matches
	// *.chr would leave the other nine matching and the package still building.
	if len(files) != 10 {
		t.Fatalf("found %d stock fonts, expected 10: %v", len(files), files)
	}
	for _, path := range files {
		b, err := fs.ReadFile(stockfonts.FS(), path)
		if err != nil {
			t.Fatal(err)
		}
		fnt, err := bgifont.Load(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %s", path, err)
		}
		t.Logf("%s: %q %q %q %d.%d", path, fnt.Name, fnt.Description, fnt.InternalName, fnt.MajorVersion, fnt.MinorVersion)
		t.Logf("\torigTopOfCap=%d oriBtmDesc=%d", fnt.OriginTopOfCapital, fnt.OriginToBottomDescender)
	}
}

// TestSizeOutOfRange checks that a size outside 0 to 10 is drawn as the nearest one.
func TestSizeOutOfRange(t *testing.T) {
	b, err := fs.ReadFile(stockfonts.FS(), "trip.chr")
	if err != nil {
		t.Fatal(err)
	}
	fnt, err := bgifont.Load(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for size, nearest := range map[int]int{-1: 0, 11: 10, 1000: 10} {
		w, h := fnt.TextSize("Ab", size, false)
		wantW, wantH := fnt.TextSize("Ab", nearest, false)
		if w != wantW || h != wantH {
			t.Errorf("size %d is %dx%d, expected %dx%d", size, w, h, wantW, wantH)
		}
		got := fnt.DrawCharacter(nopDrawer{}, 'A', 0, 0, size, false)
		if want := fnt.DrawCharacter(nopDrawer{}, 'A', 0, 0, nearest, false); got != want {
			t.Errorf("size %d is %d wide, expected %d", size, got, want)
		}
	}
}
