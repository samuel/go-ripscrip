package ripscrip

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FuzzRender checks that no input makes the renderer panic or hang.
// Malformed input must come back as an error.
func FuzzRender(f *testing.F) {
	// Seed with the corpus, so the fuzzer starts from input that reaches deep
	// into the renderer rather than having to discover the syntax.
	for _, dir := range []string{"testdata", "testdata/bad", "testdata/largetests"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".rip") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			// Whole files are slow to mutate usefully; the first few hundred
			// bytes still cover the command syntax.
			if len(b) > 512 {
				b = b[:512]
			}
			f.Add(b)
		}
	}
	// Reproducers so a regression is caught even without fuzzing.
	for _, s := range []string{
		"!|", "!|L01", "!|C0", "!|P0", "!|P02000", "!|aZZZZ", "!|YZZ0004000",
		"!|Z0000BBBBCCCC444400", "!|Q" + strings.Repeat("ZZ", 16), "!|v00000000",
		"!|@0101a\\|b", "!|=00000000|R05052S2S",
	} {
		f.Add([]byte(s))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			// Errors are fine, panics are not. Render both ways: the viewport
			// path has its own clipping arithmetic.
			_, _ = Render(t.Context(), bytes.NewReader(data))
			_, _ = Render(t.Context(), bytes.NewReader(data), WithViewport(true), WithLenient(true))
		}()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatalf("render did not finish: %q", data)
		}
	})
}

// FuzzDecodeIcon checks the .ICN decoder against arbitrary bytes.
//
// It needs its own entry point because FuzzRender can't reach it: icons arrive
// through the caller's fs.FS rather than through the .rip stream, so no mutation
// of a RIP file will ever produce icon data. The header is four bytes and declares
// the dimensions, which makes a bad length or a huge allocation the obvious risk.
func FuzzDecodeIcon(f *testing.F) {
	f.Add(specIcon)
	f.Add(specIcon[:4])
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF}) // the largest size the header can claim
	f.Add([]byte{0x00, 0x00, 0x00, 0x00, 0x80, 0x40, 0x20, 0x10})
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		im, err := decodeIcon(data)
		if err != nil {
			return
		}
		// A decoded icon has to be usable: DrawImage indexes it directly, and
		// every pixel has to be a valid palette index.
		b := im.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			t.Fatalf("decoded an empty %v icon from %d bytes", b, len(data))
		}
		for i, px := range im.Pix {
			if int(px) >= len(im.Palette) {
				t.Fatalf("pixel %d is index %d, outside the %d color palette", i, px, len(im.Palette))
			}
		}
		newRasterContext(EGAWidth, EGAHeight, 0, nil).DrawImage(0, 0, im, WriteModeNormal)
	})
}
