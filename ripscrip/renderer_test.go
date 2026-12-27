package ripscrip

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The golden images are PabloDraw output, not this renderer's: they use the EGA
// palette scaled by 4 (0, 84, 168, 252) where this package uses 255/3
// (0, 85, 170, 255), which is exactly what `PabloDraw --convert` emits.
// compareImageToFile allows 10 per channel, which covers that. Keeping them
// externally sourced is the point — they check this renderer against the
// implementation it is a port of rather than against itself.
//
// TestPabloDrawParity compares against PabloDraw live for the whole corpus when
// the binary is installed; DIVERGENCES.md records where the two disagree.
//
// One documented exception: two pixels of testdata/garfield.png were corrected
// by hand, because the Bezier vertex there lands on exactly .5 and the last bit
// of .NET's Math.Exp decides it. See DIVERGENCES.md.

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

// artFixturePath is fixturePath for third-party art, which is not distributed
// with the repository. It skips the test if the file is absent. A file present
// under a different case is still a failure.
func artFixturePath(t *testing.T, dir, name string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Failed to read %s: %s", dir, err)
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), name) }) {
		t.Skipf("%s is not in %s; third-party art is not distributed with the repository", name, dir)
	}
	return fixturePath(t, dir, name)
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
			f, err := os.Open(fixturePath(t, "../testdata", p+".rip"))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, fixturePath(t, "../testdata", p+".png"))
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
			f, err := os.Open(artFixturePath(t, "../testdata", p+".rip"))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, artFixturePath(t, "../testdata", p+".png"))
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
//
// There are no golden images for these: PabloDraw doesn't implement the viewport,
// so a golden could only ever be this renderer's own output. TestCorpus pins them
// instead, via its "[viewport]" manifest entries.
var viewportImages = []struct {
	name           string
	x0, y0, x1, y1 int
}{
	{name: "lthouse", x1: 639, y1: 287},
	{name: "hound", x1: 639, y1: 348},
	{name: "ripdelic", x1: 639, y1: 348},
}

// TestViewportOnlyRemovesOutsidePixels checks that honoring the viewport is a pure
// truncation: every pixel that changes must lie outside the declared rectangle.
// A pixel changing inside it would mean the geometry moved, not just got clipped.
func TestViewportOnlyRemovesOutsidePixels(t *testing.T) {
	for _, p := range viewportImages {
		t.Run(p.name, func(t *testing.T) {
			render := func(viewport bool) *image.Paletted {
				f, err := os.Open(artFixturePath(t, "../testdata", p.name+".rip"))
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
			f, err := os.Open(artFixturePath(t, "../testdata/largetests", file))
			if err != nil {
				t.Fatalf("Failed to open %s: %s", file, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", file, err)
			}

			diffImg, expImg, err := compareImageToFile(img, artFixturePath(t, "../testdata/largetests", p+".png"))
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
