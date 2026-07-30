package ripscrip

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FuzzRender checks that no input makes the renderer panic or hang. Every item in
// phase 1 of the improvement plan was this class of bug: a truncated or corrupt
// file that ran off the end of a slice, indexed a palette out of range, or looped
// forever. Malformed input must come back as an error.
func FuzzRender(f *testing.F) {
	// Seed with the corpus, so the fuzzer starts from input that reaches deep
	// into the renderer rather than having to discover the syntax.
	for _, dir := range []string{"../testdata", "../testdata/bad", "../testdata/largetests"} {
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
	// The phase 1 reproducers, so a regression is caught even without fuzzing.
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
			_, _ = Render(bytes.NewReader(data))
			_, _ = Render(bytes.NewReader(data), WithViewport(true))
		}()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatalf("render did not finish: %q", data)
		}
	})
}
