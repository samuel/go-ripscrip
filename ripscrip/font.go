package ripscrip

import (
	"embed"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/samuel/ripscrip/bgifont"
)

//go:embed fonts/*
var fontsFS embed.FS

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
	if len(s) == 0 {
		return 0, 0
	}

	width, height = len(s)*bf.w*size, bf.h*size
	if vertical {
		return height, width
	}
	return width, height
}

var fonts []font

func init() {
	entries, err := fontsFS.ReadDir("fonts")
	if err != nil {
		panic(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	fontOrder := []string{
		"CP737.F08",
		"TRIP.CHR",
		"LITT.CHR",
		"SANS.CHR",
		"GOTH.CHR",
		"SCRI.CHR",
		"SIMP.CHR",
		"TSCR.CHR",
		"LCOM.CHR",
		"EURO.CHR",
		"BOLD.CHR",
	}
	sort.Slice(names, func(i, j int) bool {
		ii := slices.Index(fontOrder, names[i])
		ji := slices.Index(fontOrder, names[j])
		if ii < 0 {
			return ji < 0
		}
		if ji < 0 {
			return true
		}
		return ii < ji
	})
	for _, name := range names {
		fnt, err := loadFontFromFontsFS(name)
		if err != nil {
			panic(err)
		}
		fonts = append(fonts, fnt)
	}
}

func loadFontFromFontsFS(name string) (font, error) {
	ext := strings.ToUpper(filepath.Ext(name))
	switch ext {
	case ".F08":
		return loadBitmapFontFromFontsFS(name, 8, 8)
	case ".CHR":
		return loadBGIFontFromFontsFS(name)
	}
	return nil, fmt.Errorf("unknown find extension %q", ext)
}

func loadBitmapFontFromFontsFS(name string, w, h int) (font, error) {
	f, err := fontsFS.Open("fonts/" + name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return loadBitmapFontReader(f, w, h)
}

func loadBGIFontFromFontsFS(name string) (font, error) {
	f, err := fontsFS.Open("fonts/" + name)
	if err != nil {
		return nil, fmt.Errorf("failed to load font %s: %w", name, err)
	}
	defer f.Close()
	fnt, err := bgifont.Load(f)
	if err != nil {
		return nil, fmt.Errorf("failed to parse font %s: %w", name, err)
	}
	return bgiFont{fnt}, nil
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
