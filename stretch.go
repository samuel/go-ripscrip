package ripscrip

import (
	"fmt"
	"image"
)

// The pixels of an EGA screen are taller than wide: 640x350 of them fill a 4:3 screen.
const (
	pixelAspectWidth  = 3 * EGAWidth
	pixelAspectHeight = 4 * EGAHeight
)

// Stretch scales an image to a width in pixels, and to the height that gives it the
// shape it has on an EGA screen, where pixels are taller than wide. A whole drawing
// becomes 4:3, such as 640x480 or 1280x960. A part of one keeps its proportions.
//
// Each pixel of the result is the average of the area it covers, so lines have an even
// thickness. A multiple of the original width keeps vertical edges sharp.
//
// The height is at least 1, unless m is empty, which gives an empty image. Pixels with
// an index outside the palette are transparent. Stretch panics if width is less than 1.
func Stretch(m *image.Paletted, width int) *image.RGBA {
	if width < 1 {
		panic(fmt.Sprintf("ripscrip: Stretch width %d is less than 1", width))
	}
	b := m.Bounds()
	if b.Empty() {
		return image.NewRGBA(image.Rectangle{})
	}
	srcW, srcH := b.Dx(), b.Dy()
	div := int64(srcW) * pixelAspectHeight
	height := max(1, int((int64(width)*int64(srcH)*pixelAspectWidth+div/2)/div))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))

	var palette [256][4]uint64
	for i, c := range m.Palette[:min(len(m.Palette), len(palette))] {
		r, g, b, a := c.RGBA()
		palette[i] = [4]uint64{uint64(r >> 8), uint64(g >> 8), uint64(b >> 8), uint64(a >> 8)}
	}

	// Areas are whole numbers in units where a source pixel is width by height, and a
	// pixel of the result is srcW by srcH.
	area := uint64(srcW) * uint64(srcH)
	row := make([][4]uint64, width) // a source row scaled to width
	sum := make([][4]uint64, width) // the part of the result's row that is done
	y, need := 0, srcH              // the result's row, and how much of it is missing
	for sy := range srcH {
		start := m.PixOffset(b.Min.X, b.Min.Y+sy)
		scaleRow(row, m.Pix[start:start+srcW], &palette)
		for left := height; left > 0; {
			n := min(left, need)
			for x := range sum {
				s, r := &sum[x], &row[x]
				s[0] += r[0] * uint64(n)
				s[1] += r[1] * uint64(n)
				s[2] += r[2] * uint64(n)
				s[3] += r[3] * uint64(n)
			}
			left -= n
			need -= n
			if need > 0 {
				continue
			}
			out := dst.Pix[y*dst.Stride:][:4*width]
			for x := range sum {
				for i, v := range sum[x] {
					out[4*x+i] = uint8((v + area/2) / area)
				}
			}
			clear(sum)
			y++
			need = srcH
		}
	}
	return dst
}

// scaleRow scales a row of pixels to the length of dst. The colors in dst are sums that
// are len(src) times too large.
func scaleRow(dst [][4]uint64, src []uint8, palette *[256][4]uint64) {
	clear(dst)
	x, need := 0, len(src)
	for _, p := range src {
		c := &palette[p]
		for left := len(dst); left > 0; {
			n := min(left, need)
			d := &dst[x]
			d[0] += c[0] * uint64(n)
			d[1] += c[1] * uint64(n)
			d[2] += c[2] * uint64(n)
			d[3] += c[3] * uint64(n)
			left -= n
			need -= n
			if need == 0 {
				x++
				need = len(src)
			}
		}
	}
}
