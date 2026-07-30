package ripscrip

import (
	"bytes"
	"embed"
	"fmt"
	"io"
	"io/fs"

	"github.com/samuel/ripscrip/bgifont"
	"github.com/samuel/ripscrip/bgifont/stockfonts"
)

// The stroke fonts come from stockfonts, which owns the only copy. This embed is
// just for the bitmap font, which is RIPscrip's own: naming the file rather than
// globbing the directory keeps a stray file from being picked up as a font.
//
//go:embed fonts/cp737.f08
var bitmapFS embed.FS

type fontDrawer interface {
	bgifont.Drawer
	SetPixel(x, y int)
}

type font interface {
	DrawCharacter(drawer fontDrawer, character byte, x, y, size int, vertical bool) int
	TextSize(s string, size int, vertical bool) (width, height int)
}

type bitmapFont struct {
	px   []byte
	w, h int
}

func (bf *bitmapFont) DrawCharacter(drawer fontDrawer, character byte, x, y, size int, vertical bool) int {
	// TODO: dimensions other than 8x8
	char := bf.px[int(character)*8:]
	if !vertical {
		if size == 1 {
			for yi := 0; yi < bf.h; yi++ {
				for xi := 0; xi < bf.w; xi++ {
					if char[yi]&(1<<(7-xi&7)) != 0 {
						drawer.SetPixel(x+xi, y+yi)
					}
				}
			}
		} else {
			for yi := 0; yi < bf.h*size; yi++ {
				for xi := 0; xi < bf.w*size; xi++ {
					if char[yi/size]&(1<<(7-(xi/size)&7)) != 0 {
						drawer.SetPixel(x+xi, y+yi)
					}
				}
			}
		}
	} else {
		if size == 1 {
			for yi := 0; yi < bf.h; yi++ {
				for xi := 0; xi < bf.w; xi++ {
					if char[yi]&(1<<(7-xi&7)) != 0 {
						drawer.SetPixel(x+yi, y-xi)
					}
				}
			}
		} else {
			for yi := 0; yi < bf.h*size; yi++ {
				for xi := 0; xi < bf.w*size; xi++ {
					if char[yi/size]&(1<<(7-(xi/size)&7)) != 0 {
						drawer.SetPixel(x+yi, y-xi)
					}
				}
			}
		}
	}
	return bf.w * size
}

func (bf *bitmapFont) TextSize(s string, size int, vertical bool) (width, height int) {
	if s == "" {
		return 0, 0
	}

	width, height = len(s)*bf.w*size, bf.h*size
	if vertical {
		return height, width
	}
	return width, height
}

// fontTable is the RIPscrip font numbering: index 0 is the CP737 8x8 bitmap font
// and 1-10 are the Borland stroke fonts. Do not reorder or insert — the index is
// wire visible, chosen by the RIP_FONT_STYLE command.
var fontTable = []struct {
	name string
	load func() (font, error)
}{
	{name: "cp737.f08", load: loadBitmapFont},
	{name: "trip.chr", load: loadStockFont("trip.chr")},
	{name: "litt.chr", load: loadStockFont("litt.chr")},
	{name: "sans.chr", load: loadStockFont("sans.chr")},
	{name: "goth.chr", load: loadStockFont("goth.chr")},
	{name: "scri.chr", load: loadStockFont("scri.chr")},
	{name: "simp.chr", load: loadStockFont("simp.chr")},
	{name: "tscr.chr", load: loadStockFont("tscr.chr")},
	{name: "lcom.chr", load: loadStockFont("lcom.chr")},
	{name: "euro.chr", load: loadStockFont("euro.chr")},
	{name: "bold.chr", load: loadStockFont("bold.chr")},
}

var fonts []font

func init() {
	fonts = make([]font, len(fontTable))
	for i, e := range fontTable {
		fnt, err := e.load()
		if err != nil {
			panic(fmt.Sprintf("ripscrip: loading font %d (%s): %s", i, e.name, err))
		}
		fonts[i] = fnt
	}
}

// loadStockFont returns a loader for one of the Borland stroke fonts.
func loadStockFont(name string) func() (font, error) {
	return func() (font, error) {
		b, err := fs.ReadFile(stockfonts.FS(), name)
		if err != nil {
			return nil, fmt.Errorf("failed to load font %s: %w", name, err)
		}
		fnt, err := bgifont.Load(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("failed to parse font %s: %w", name, err)
		}
		return bgiFont{fnt}, nil
	}
}

// loadBitmapFont loads the CP737 bitmap font. The 8x8 cell size is a RIPscrip
// convention: the file is a raw glyph dump with no header to describe it.
func loadBitmapFont() (font, error) {
	f, err := bitmapFS.Open("fonts/cp737.f08")
	if err != nil {
		return nil, fmt.Errorf("failed to load font cp737.f08: %w", err)
	}
	defer f.Close()
	return loadBitmapFontReader(f, 8, 8)
}

type bgiFont struct {
	*bgifont.Font
}

func (f bgiFont) DrawCharacter(drawer fontDrawer, character byte, x, y, size int, vertical bool) int {
	return f.Font.DrawCharacter(drawer, character, x, y, size, vertical)
}

// func loadBitmapFontFile(filename string, w, h int) (*bitmapFont, error) {
// 	b, err := os.ReadFile(filename)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return &bitmapFont{px: b, w: w, h: h}, err
// }

func loadBitmapFontReader(r io.Reader, w, h int) (*bitmapFont, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return &bitmapFont{px: b, w: w, h: h}, err
}
