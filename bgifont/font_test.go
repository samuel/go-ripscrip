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
