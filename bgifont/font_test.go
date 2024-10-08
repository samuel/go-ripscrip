package bgifont

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	files, err := filepath.Glob("fonts/*.CHR")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fnt, err := Load(f)
		if err != nil {
			t.Fatalf("%s: %s", path, err)
		}
		t.Logf("%s: %q %q %q %d.%d", path, fnt.Name, fnt.Description, fnt.InternalName, fnt.MajorVersion, fnt.MinorVersion)
		t.Logf("\torigTopOfCap=%d oriBtmDesc=%d", fnt.OriginTopOfCapital, fnt.OriginToBottomDescender)
	}
}
