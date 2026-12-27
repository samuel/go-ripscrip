package bgifont_test

import (
	"bytes"
	"io/fs"
	"testing"

	"github.com/samuel/ripscrip/bgifont"
	"github.com/samuel/ripscrip/bgifont/stockfonts"
)

type nopDrawer struct{}

func (nopDrawer) MoveTo(_, _ int) {}
func (nopDrawer) LineTo(_, _ int) {}

// FuzzLoad checks that Load rejects bad input without panicking, and that any
// font it accepts can be measured and drawn at every size.
func FuzzLoad(f *testing.F) {
	files, err := fs.Glob(stockfonts.FS(), "*.chr")
	if err != nil {
		f.Fatal(err)
	}
	for _, path := range files {
		b, err := fs.ReadFile(stockfonts.FS(), path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}

	text := make([]byte, 256)
	for i := range text {
		text[i] = byte(i)
	}
	f.Fuzz(func(_ *testing.T, data []byte) {
		fnt, err := bgifont.Load(bytes.NewReader(data))
		if err != nil {
			return
		}
		for size := 1; size <= 10; size++ {
			for _, vertical := range []bool{false, true} {
				fnt.TextSize(string(text), size, vertical)
				for _, c := range text {
					fnt.DrawCharacter(nopDrawer{}, c, 0, 0, size, vertical)
				}
			}
		}
	})
}
