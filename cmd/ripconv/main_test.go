package main

import (
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/samuel/ripscrip/ripscrip"
)

func animOptions() options {
	return options{anim: true, baud: 9600, fps: 30}
}

// copyFixture copies a file from testdata to a temporary directory, so the
// default output path doesn't land in testdata.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return writeRIP(t, name, string(b))
}

func writeRIP(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func renderFile(t *testing.T, path string) *image.Paletted {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := ripscrip.Render(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func sameColor(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func compareImages(t *testing.T, got, want image.Image) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds are %v, expected %v", got.Bounds(), want.Bounds())
	}
	b := want.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !sameColor(got.At(x, y), want.At(x, y)) {
				t.Fatalf("pixel %d,%d is %v, expected %v", x, y, got.At(x, y), want.At(x, y))
			}
		}
	}
}

func TestPNG(t *testing.T) {
	in := copyFixture(t, "basic_bar.rip")
	if err := run(in, options{}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(filepath.Dir(in), "basic_bar.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	compareImages(t, got, renderFile(t, in))
}

// TestAnimation plays the GIF back and checks that it ends on the finished
// drawing.
func TestAnimation(t *testing.T) {
	in := copyFixture(t, "basic_bar.rip")
	if err := run(in, animOptions()); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(filepath.Dir(in), "basic_bar.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) < 3 {
		t.Fatalf("animation has %d frames, expected several", len(g.Image))
	}

	screen := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	for _, frame := range g.Image {
		b := frame.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if c := frame.At(x, y); !sameColor(c, color.Transparent) {
					screen.Set(x, y, c)
				}
			}
		}
	}
	compareImages(t, screen, renderFile(t, in))
}

func TestOverwrite(t *testing.T) {
	in := copyFixture(t, "basic_rect.rip")
	out := filepath.Join(filepath.Dir(in), "out.png")
	const existing = "existing"
	if err := os.WriteFile(out, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run(in, options{out: out}); err == nil {
		t.Error("run replaced an existing file without -f")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != existing {
		t.Error("existing file was modified without -f")
	}

	if err := run(in, options{out: out, force: true}); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) == existing {
		t.Error("existing file was not replaced with -f")
	}
}

func TestInvalid(t *testing.T) {
	with := func(fn func(*options)) options {
		o := animOptions()
		fn(&o)
		return o
	}
	const scene = "!|c0F|L00000505\n"
	tests := []struct {
		name  string
		input string
		opts  options
	}{
		{name: "zero fps", input: scene, opts: with(func(o *options) { o.fps = 0 })},
		{name: "zero baud", input: scene, opts: with(func(o *options) { o.baud = 0 })},
		{name: "negative time", input: scene, opts: with(func(o *options) { o.total = -time.Second })},
		{name: "time too long", input: scene, opts: with(func(o *options) { o.total = 24 * time.Hour })},
		{name: "empty animation", opts: animOptions()},
		{name: "truncated command", input: "!|c0F|L0000050"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := writeRIP(t, "in.rip", tc.input)
			tc.opts.out = filepath.Join(filepath.Dir(in), "out")
			if err := run(in, tc.opts); err == nil {
				t.Error("run succeeded, expected an error")
			}
			if _, err := os.Stat(tc.opts.out); err == nil {
				t.Error("an output file was written")
			}
		})
	}
	if err := run(filepath.Join(t.TempDir(), "missing.rip"), options{}); err == nil {
		t.Error("run succeeded on a missing file")
	}
}
