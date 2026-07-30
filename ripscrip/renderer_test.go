package ripscrip

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The golden images were produced by another RIPscrip renderer, not by this one:
// they use the EGA palette scaled by 4 (0, 84, 168, 252) where this package uses
// 255/3 (0, 85, 170, 255). compareImageToFile allows 10 per channel, which covers
// that. Keeping them externally sourced is the point — they check this renderer
// against an independent implementation rather than against itself.
//
// One documented exception: two pixels of testfiles/garfield.png were corrected
// by hand. This is due to rounding differences. This library matches PabloDraw.

// saveOutput enables writing rendered images to the testout directory. Off by
// default so tests don't leave files behind. Enable with "go test -save".
var saveOutput = flag.Bool("save", false, "save rendered output images to the testout directory")

const testOutDir = "testout"

// fixturePath joins dir and name, failing the test if the directory doesn't hold
// a file with exactly that name.
func fixturePath(t *testing.T, dir, name string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("Failed to read %s: %s", dir, err)
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name }) {
		t.Fatalf("Fixture %s not found in %s, check the exact name and case", name, dir)
	}
	return filepath.Join(dir, name)
}

func TestRenderPrimitives(t *testing.T) {
	primitives := []string{
		"basic_rect",
		"basic_bar",
		"basic_bezier_100",
		"basic_ellipse",
		"basic_filled_polygon",
		"basic_lines",
		"basic_pie",
		"basic_polygon",
		"basic_text",
	}
	for _, p := range primitives {
		t.Run(p, func(t *testing.T) {
			f, err := os.Open(fixturePath(t, "../testfiles", p+".rip"))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, fixturePath(t, "../testfiles", p+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if diffImg != nil {
				encodeTestOutputPNG(t, diffImg, p+"_failed.png")
				encodeTestOutputPNG(t, img, p+"_gen.png")
				encodeTestOutputPNG(t, expImg, p+"_exp.png")
				t.Errorf("%s differed", p)
			}
		})
	}
}

func TestRenderImages(t *testing.T) {
	primitives := []string{
		"bear",
		"city",
		"felix",
		"finishln",
		"fractmtn",
		"garfield",
		"gfield2",
		"hound",
		"lthouse",
		"pisanki",
		"plane",
		"sbbs2",
		"sh",
	}
	for _, p := range primitives {
		t.Run(p, func(t *testing.T) {
			f, err := os.Open(fixturePath(t, "../testfiles", p+".rip"))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, fixturePath(t, "../testfiles", p+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if diffImg != nil {
				encodeTestOutputPNG(t, diffImg, p+"_failed.png")
				encodeTestOutputPNG(t, img, p+"_gen.png")
				encodeTestOutputPNG(t, expImg, p+"_exp.png")
				t.Errorf("%s differed", p)
			}
		})
	}
}

// viewportImages are the corpus files that use RIP_VIEWPORT, with the rectangle
// each one declares (inclusive corners, as they appear in the file).
var viewportImages = []struct {
	name           string
	x0, y0, x1, y1 int
}{
	{name: "lthouse", x1: 639, y1: 287},
	{name: "hound", x1: 639, y1: 348},
	{name: "ripdelic", x1: 639, y1: 348},
}

// TestRenderViewportImages pins the rendering of the viewport-using files with
// WithViewport enabled. The goldens next to the normal ones stay as the
// viewport-off behaviour, so both are covered.
func TestRenderViewportImages(t *testing.T) {
	for _, p := range viewportImages {
		t.Run(p.name, func(t *testing.T) {
			f, err := os.Open(fixturePath(t, "../testfiles", p.name+".rip"))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p.name, err)
			}
			img, err := Render(f, WithViewport(true))
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p.name, err)
			}

			diffImg, expImg, err := compareImageToFile(img, fixturePath(t, "../testfiles/viewport", p.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if diffImg != nil {
				encodeTestOutputPNG(t, diffImg, p.name+"_viewport_failed.png")
				encodeTestOutputPNG(t, img, p.name+"_viewport_gen.png")
				encodeTestOutputPNG(t, expImg, p.name+"_viewport_exp.png")
				t.Errorf("%s differed", p.name)
			}
		})
	}
}

// TestViewportOnlyRemovesOutsidePixels checks that honoring the viewport is a pure
// truncation: every pixel that changes must lie outside the declared rectangle.
// A pixel changing inside it would mean the geometry moved, not just got clipped.
func TestViewportOnlyRemovesOutsidePixels(t *testing.T) {
	for _, p := range viewportImages {
		t.Run(p.name, func(t *testing.T) {
			render := func(viewport bool) *image.Paletted {
				f, err := os.Open(fixturePath(t, "../testfiles", p.name+".rip"))
				if err != nil {
					t.Fatalf("Failed to open %s: %s", p.name, err)
				}
				defer f.Close()
				img, err := Render(f, WithViewport(viewport))
				if err != nil {
					t.Fatalf("Failed to render %s: %s", p.name, err)
				}
				return img
			}
			off, on := render(false), render(true)
			rect := viewportRect(p.x0, p.y0, p.x1, p.y1)
			var changed int
			for y := range EGAHeight {
				for x := range EGAWidth {
					i := y*off.Stride + x
					if off.Pix[i] == on.Pix[i] {
						continue
					}
					if image.Pt(x, y).In(rect) {
						t.Fatalf("pixel %d,%d changed inside the viewport %v: %d became %d",
							x, y, rect, off.Pix[i], on.Pix[i])
					}
					changed++
				}
			}
			if changed == 0 {
				t.Errorf("%s renders identically with and without the viewport", p.name)
			}
		})
	}
}

func TestRenderLargeImages(t *testing.T) {
	primitives := []string{
		"k!acidu.rip",
		"krl-sls1.rip",
		"si-xfle.rip",
	}
	for _, file := range primitives {
		p := strings.TrimSuffix(file, ".rip")
		t.Run(p, func(t *testing.T) {
			f, err := os.Open(fixturePath(t, "../largetests", file))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", file, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", file, err)
			}

			diffImg, expImg, err := compareImageToFile(img, fixturePath(t, "../largetests", p+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if diffImg != nil {
				encodeTestOutputPNG(t, diffImg, p+"_failed.png")
				encodeTestOutputPNG(t, img, p+"_gen.png")
				encodeTestOutputPNG(t, expImg, p+"_exp.png")
				t.Errorf("%s differed", p)
			}
		})
	}
}

// encodeTestOutputPNG writes img to path if the -save flag is set, otherwise it does
// nothing. Any parent directories are created as needed.
func encodeTestOutputPNG(t *testing.T, img image.Image, name string) {
	t.Helper()
	if !*saveOutput {
		return
	}
	path := filepath.Join(testOutDir, name)
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("Failed to create output directory %s: %s", dir, err)
		}
	}
	fo, err := os.Create(path)
	if err != nil {
		t.Fatalf("Failed to created failed png: %s", err)
	}
	defer fo.Close()
	if err := png.Encode(fo, img); err != nil {
		t.Fatalf("Failed to encode failed png: %s", err)
	}
}

func compareImageToFile(img image.Image, filename string) (dfImg, flImg image.Image, err error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	img2, _, err := image.Decode(f)
	if err != nil {
		return nil, nil, err
	}
	if img.Bounds() != img2.Bounds() {
		return nil, nil, fmt.Errorf("bounds mismatch: %v != %v", img.Bounds(), img2.Bounds())
	}
	diffImg := image.NewRGBA(img.Bounds())
	diff := false
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c1 := img.At(x, y)
			c2 := img2.At(x, y)
			if cmpColor(c1, c2) {
				diffImg.Set(x, y, color.Black)
			} else {
				//nolint:gocritic
				// fmt.Printf("color mismatch at %d,%d: %v != %v\n", x, y, c1, c2)
				c := color.RGBA{R: 0, G: 255, B: 0, A: 255}
				if colorIsZero(c1) {
					c = color.RGBA{R: 255, G: 0, B: 0, A: 255}
				}
				diffImg.Set(x, y, c)
				diff = true
			}
		}
	}
	if !diff {
		return nil, nil, nil
	}
	return diffImg, img2, nil
}

func colorIsZero(c color.Color) bool {
	r, g, b, a := c.RGBA()
	return a == 0 || (r == 0 && g == 0 && b == 0)
}

func cmpColor(c1, c2 color.Color) bool {
	r1, g1, b1, a1 := c1.RGBA()
	r2, g2, b2, a2 := c2.RGBA()
	const e = 10 << 8
	return diffUint32(r1, r2) < e && diffUint32(g1, g2) < e && diffUint32(b1, b2) < e && a1 == a2
}

func diffUint32(a, b uint32) uint32 {
	if b > a {
		return b - a
	}
	return a - b
}
