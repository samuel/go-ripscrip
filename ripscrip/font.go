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
// just for the bitmap font, which is a raw 256x8 dump of the IBM PC ROM font.
//
//go:embed fonts/cp437.f08
var bitmapFS embed.FS

type fontDrawer interface {
	bgifont.Drawer
	SetPixel(x, y int)
}

type font interface {
	DrawCharacter(drawer fontDrawer, character byte, x, y, size int, vertical bool) int
	TextSize(s string, size int, vertical bool) (width, height int)
}

// bitmapFont is a font of 256 characters, each h bytes with a row of up to 8 pixels
// per byte.
type bitmapFont struct {
	px   []byte
	w, h int
}

func (bf *bitmapFont) DrawCharacter(drawer fontDrawer, character byte, x, y, size int, vertical bool) int {
	char := bf.px[int(character)*bf.h:]
	if !vertical {
		if size == 1 {
			for yi := range bf.h {
				for xi := range bf.w {
					if char[yi]&(1<<(7-xi&7)) != 0 {
						drawer.SetPixel(x+xi, y+yi)
					}
				}
			}
		} else {
			for yi := range bf.h * size {
				for xi := range bf.w * size {
					if char[yi/size]&(1<<(7-(xi/size)&7)) != 0 {
						drawer.SetPixel(x+xi, y+yi)
					}
				}
			}
		}
	} else {
		if size == 1 {
			for yi := range bf.h {
				for xi := range bf.w {
					if char[yi]&(1<<(7-xi&7)) != 0 {
						drawer.SetPixel(x+yi, y-xi)
					}
				}
			}
		} else {
			for yi := range bf.h * size {
				for xi := range bf.w * size {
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

// fontTable is the RIPscrip font numbering: index 0 is the CP437 8x8 bitmap font
// and 1-10 are the Borland stroke fonts. Do not reorder or insert — the index is
// wire visible, chosen by the RIP_FONT_STYLE command.
var fontTable = []struct {
	name string
	load func() (font, error)
}{
	{name: "cp437.f08", load: loadBitmapFont},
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

// loadBitmapFont loads the CP437 bitmap font. The 8x8 cell size is a RIPscrip
// convention: the file is a raw glyph dump with no header to describe it.
func loadBitmapFont() (font, error) {
	f, err := bitmapFS.Open("fonts/cp437.f08")
	if err != nil {
		return nil, fmt.Errorf("failed to load font cp437.f08: %w", err)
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

func loadBitmapFontReader(r io.Reader, w, h int) (*bitmapFont, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if w > 8 || len(b) != 256*h {
		return nil, fmt.Errorf("%d bytes is not a font of 256 characters of %dx%d, up to 8 wide", len(b), w, h)
	}
	return &bitmapFont{px: b, w: w, h: h}, nil
}
