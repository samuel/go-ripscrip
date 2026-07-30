package ripscrip

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// saveOutput enables writing rendered images to the testout directory. Off by
// default so tests don't leave files behind. Enable with "go test -save".
var saveOutput = flag.Bool("save", false, "save rendered output images to the testout directory")

const testOutDir = "testout"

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
			f, err := os.Open("../testfiles/" + p + ".rip")
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, "../testfiles/"+p+".png")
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
			f, err := os.Open("../testfiles/" + p + ".rip")
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, "../testfiles/"+p+".png")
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

func TestRenderLargeImages(t *testing.T) {
	primitives := []string{
		"k!ACIDU",
		"KRL-SLS1",
		"SI-XFLE",
	}
	for _, p := range primitives {
		t.Run(p, func(t *testing.T) {
			f, err := os.Open("../largetests/" + p + ".rip")
			if err != nil {
				t.Fatalf("Failed to open %s: %s", p, err)
			}
			img, err := Render(f)
			f.Close()
			if err != nil {
				t.Fatalf("Failed to render %s: %s", p, err)
			}

			diffImg, expImg, err := compareImageToFile(img, "../largetests/"+p+".png")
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
