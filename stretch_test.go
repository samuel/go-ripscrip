package ripscrip

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"strconv"
	"testing"
)

func TestStretchSize(t *testing.T) {
	want := color.RGBA{0xaa, 0x55, 0xff, 0xff}
	for _, tt := range []struct{ srcW, srcH, w, h int }{
		{EGAWidth, EGAHeight, 640, 453},
		{EGAWidth, EGAHeight, 1280, 906},
		{EGAWidth, EGAHeight, 320, 226},
		{EGAWidth, EGAHeight, 500, 354},
		{EGAWidth, EGAHeight, 333, 236},
		{EGAWidth, EGAHeight, 1, 1},
		{64, 35, 64, 45}, // a part of a drawing
		{35, 35, 35, 45},
		{640, 1, 10, 1},  // the height would round to 0
		{1, 350, 2, 906}, // a single column
		{EGAWidth, 0, 640, 0},
	} {
		t.Run(fmt.Sprintf("%dx%d to %d", tt.srcW, tt.srcH, tt.w), func(t *testing.T) {
			got := Stretch(image.NewPaletted(image.Rect(0, 0, tt.srcW, tt.srcH), color.Palette{want}), tt.w)
			if tt.h == 0 {
				if !got.Rect.Empty() {
					t.Fatalf("bounds = %v, want an empty image", got.Rect)
				}
				return
			}
			if got.Rect != image.Rect(0, 0, tt.w, tt.h) {
				t.Fatalf("bounds = %v, want %dx%d", got.Rect, tt.w, tt.h)
			}
			for y := range tt.h {
				for x := range tt.w {
					if c := got.RGBAAt(x, y); c != want {
						t.Fatalf("pixel (%d, %d) = %v, want %v", x, y, c, want)
					}
				}
			}
		})
	}
}

// TestStretchCircle checks that circles are round, to within the rows that the renderer
// can draw.
func TestStretchCircle(t *testing.T) {
	const scale = 2
	for _, radius := range []int{20, 40, 75, 100, 150} {
		r := NewRenderer()
		for _, cmd := range []Command{&Color{Color: 15}, &Circle{XCenter: 320, YCenter: 175, Radius: radius}} {
			if err := r.ExecuteCommand(cmd); err != nil {
				t.Fatal(err)
			}
		}
		m := Stretch(r.Image(), scale*EGAWidth)
		var circle image.Rectangle
		for y := range m.Rect.Dy() {
			for x := range m.Rect.Dx() {
				if m.RGBAAt(x, y).R >= 0x80 {
					circle = circle.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if want := scale * (2*radius + 1); circle.Dx() != want {
			t.Errorf("radius %d: width = %d, want %d", radius, circle.Dx(), want)
		}
		// The radius is rounded down to a whole row at the top and the bottom.
		if diff := circle.Dx() - circle.Dy(); diff < -3 || diff > 2*scale+3 {
			t.Errorf("radius %d: circle is %dx%d", radius, circle.Dx(), circle.Dy())
		}
	}
}

// TestStretchBlend checks the color of pixels that cover parts of several others.
func TestStretchBlend(t *testing.T) {
	gray := color.Palette{color.Black, color.White}
	for _, tt := range []struct {
		name  string
		src   image.Rectangle
		pix   []uint8
		width int
		want  [][]uint8
	}{
		// The height of 1.29 rounds down to 1 row, which covers both pixels of each column.
		{"rows down", image.Rect(0, 0, 2, 2), []uint8{0, 1, 1, 1}, 1, [][]uint8{{191}}},
		// 2 rows become 3, so the middle one is half of each.
		{"rows up", image.Rect(0, 0, 2, 2), []uint8{0, 0, 1, 1}, 2, [][]uint8{{0, 0}, {128, 128}, {255, 255}}},
		// 3 columns become 2, so each covers one and a half.
		{"columns down", image.Rect(0, 0, 3, 1), []uint8{1, 0, 0}, 2, [][]uint8{{170, 0}}},
		// 2 columns become 3.
		{"columns up", image.Rect(0, 0, 2, 1), []uint8{0, 1}, 3, [][]uint8{{0, 128, 255}, {0, 128, 255}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := image.NewPaletted(tt.src, gray)
			copy(m.Pix, tt.pix)
			got := Stretch(m, tt.width)
			if got.Rect != image.Rect(0, 0, tt.width, len(tt.want)) {
				t.Fatalf("bounds = %v, want %dx%d", got.Rect, tt.width, len(tt.want))
			}
			for y, row := range tt.want {
				for x, v := range row {
					if c, want := got.RGBAAt(x, y), (color.RGBA{v, v, v, 0xff}); c != want {
						t.Errorf("pixel (%d, %d) = %v, want %v", x, y, c, want)
					}
				}
			}
		})
	}
}

// TestStretchSubImage checks that a part of an image, with bounds that don't start at
// 0,0 and a stride larger than its width, gives the same result as a copy of it.
func TestStretchSubImage(t *testing.T) {
	m := renderFixture(t, "basic_bar.rip")
	r := image.Rect(101, 53, 420, 301)
	sub, ok := m.SubImage(r).(*image.Paletted)
	if !ok {
		t.Fatal("SubImage didn't return an *image.Paletted")
	}
	tight := image.NewPaletted(image.Rect(0, 0, r.Dx(), r.Dy()), m.Palette)
	for y := range r.Dy() {
		for x := range r.Dx() {
			tight.SetColorIndex(x, y, m.ColorIndexAt(r.Min.X+x, r.Min.Y+y))
		}
	}
	for _, width := range []int{100, 319, 700} {
		got, want := Stretch(sub, width), Stretch(tight, width)
		if got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("width %d: a subimage and a copy of it differ", width)
		}
	}
}

func TestStretchIndexOutsidePalette(t *testing.T) {
	m := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.White})
	m.Pix[1] = 200
	got := Stretch(m, 2)
	if c := got.RGBAAt(0, 0); c != (color.RGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Errorf("pixel in the palette = %v, want white", c)
	}
	if c := got.RGBAAt(1, 0); c != (color.RGBA{}) {
		t.Errorf("pixel outside the palette = %v, want transparent", c)
	}
}

func TestStretchBadWidth(t *testing.T) {
	for _, width := range []int{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Stretch didn't panic for width %d", width)
				}
			}()
			Stretch(image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black}), width)
		}()
	}
}

func BenchmarkStretch(b *testing.B) {
	m := renderFixture(b, "basic_bar.rip")
	for _, width := range []int{320, 640, 1280} {
		b.Run(strconv.Itoa(width), func(b *testing.B) {
			for b.Loop() {
				Stretch(m, width)
			}
		})
	}
}

func renderFixture(tb testing.TB, name string) *image.Paletted {
	tb.Helper()
	f, err := os.Open(fixturePath(tb, "testdata", name))
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	m, err := Render(tb.Context(), f)
	if err != nil {
		tb.Fatal(err)
	}
	return m
}
