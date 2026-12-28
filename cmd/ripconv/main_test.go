package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"samuelks.com/gifopt"
	"samuelks.com/ripscrip"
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
	img, err := ripscrip.Render(t.Context(), f)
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
	if err := run(in, &options{}); err != nil {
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

// animate converts a file to a GIF and returns the GIF and its length, without the
// preview frame.
func animate(t *testing.T, in string, opts *options) (*gif.GIF, time.Duration) {
	t.Helper()
	opts.out = filepath.Join(t.TempDir(), "out.gif")
	if err := run(in, opts); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(opts.out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	var total int
	for i, d := range g.Delay {
		if d < minFrameDelay {
			t.Errorf("frame %d has a delay of %d, expected at least %d", i, d, minFrameDelay)
		}
		total += d
	}
	return g, time.Duration(total-minFrameDelay) * 10 * time.Millisecond
}

// play calls fn with what the screen shows during each frame.
func play(g *gif.GIF, fn func(frame int, screen *image.RGBA)) {
	screen := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	for i, frame := range g.Image {
		before := slices.Clone(screen.Pix)
		draw.Draw(screen, frame.Rect, frame, frame.Rect.Min, draw.Over)
		fn(i, screen)
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(screen, frame.Rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(screen.Pix, before)
		}
	}
}

// TestAnimation checks that a GIF starts and ends on the finished drawing, with a
// blank screen after the first one.
func TestAnimation(t *testing.T) {
	in := copyFixture(t, "basic_bar.rip")
	opts := animOptions()
	g, _ := animate(t, in, &opts)
	if len(g.Image) < 3 {
		t.Fatalf("animation has %d frames, expected several", len(g.Image))
	}
	want := renderFile(t, in)
	play(g, func(frame int, screen *image.RGBA) {
		switch frame {
		case 0, len(g.Image) - 1:
			compareImages(t, screen, want)
		case 1:
			compareImages(t, screen, ripscrip.NewRenderer().Image())
		}
	})
}

// TestAnimationPalette checks that a palette change shows up when it happens, not
// from the start.
func TestAnimationPalette(t *testing.T) {
	// A bar in color 1, then color 1 changed from blue to white. The text makes
	// time pass in between.
	in := writeRIP(t, "in.rip", "!|S0101|B00000A0A\n"+strings.Repeat("text\n", 100)+"!|a011R\n")
	opts := animOptions()
	g, _ := animate(t, in, &opts)
	colors := make([]color.Color, 0, len(g.Image))
	play(g, func(_ int, screen *image.RGBA) {
		colors = append(colors, screen.At(5, 5))
	})
	want := []color.Color{
		color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255},
		color.RGBA{0, 0, 170, 255}, color.RGBA{255, 255, 255, 255},
	}
	if !slices.Equal(colors, want) {
		t.Errorf("the bar goes through %v, expected %v", colors, want)
	}
}

// TestAnimationLength checks the speed of the animation against the baud rate and
// the requested length.
func TestAnimationLength(t *testing.T) {
	// 6000 bytes, ending in a command that draws.
	const last = "!|L00000505"
	in := writeRIP(t, "in.rip", strings.Repeat("!|X0101\n", (6000-len(last))/8)+strings.Repeat(" ", (6000-len(last))%8-1)+"\n"+last)
	tests := []struct {
		name string
		opts func(*options)
		want time.Duration
	}{
		{"300 baud", func(o *options) { o.baud = 300 }, 160 * time.Second},
		{"2400 baud", func(o *options) { o.baud = 2400 }, 20 * time.Second},
		{"9600 baud", func(o *options) { o.baud = 9600 }, 5 * time.Second},
		{"7 fps", func(o *options) { o.fps = 7 }, 5 * time.Second},
		{"50 fps", func(o *options) { o.fps = 50 }, 5 * time.Second},
		{"time", func(o *options) { o.total = 7 * time.Second }, 7 * time.Second},
		{"time longer than a frame can last", func(o *options) { o.total = 30 * time.Minute }, 30 * time.Minute},
		// The nearest to 6857 baud is 4800, not the 7000 from the -baud flag.
		{"closest", func(o *options) { o.total, o.closest, o.baud = 7*time.Second, true, 7000 }, 10 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := animOptions()
			tc.opts(&opts)
			_, got := animate(t, in, &opts)
			// A command shows up in the frame after it arrives, which then lasts
			// for one frame.
			slack := 2*time.Second/time.Duration(opts.fps) + 10*time.Millisecond
			if got < tc.want || got > tc.want+slack {
				t.Errorf("animation lasts %s, expected %s", got, tc.want)
			}
		})
	}
}

// TestLenient checks that both formats reject a malformed command, and skip it
// with -lenient.
func TestLenient(t *testing.T) {
	const good, bad = "!|c0F|L00000505", "|L0000050"
	in := writeRIP(t, "in.rip", good+bad)
	want := renderFile(t, writeRIP(t, "good.rip", good))
	for _, anim := range []bool{false, true} {
		t.Run(fmt.Sprintf("anim %t", anim), func(t *testing.T) {
			opts := animOptions()
			opts.anim = anim
			opts.out = filepath.Join(t.TempDir(), "out")
			if err := run(in, &opts); err == nil {
				t.Error("expected an error without -lenient")
			}
			opts.lenient = true
			if err := run(in, &opts); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(opts.out)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			// For a GIF this is the first frame, which shows the finished drawing.
			got, _, err := image.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			compareImages(t, got, want)
		})
	}
}

// TestGIFOptions checks that the gifopt settings are used.
func TestAspect(t *testing.T) {
	in := copyFixture(t, "basic_bar.rip")
	if err := run(in, &options{aspect: true}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(strings.TrimSuffix(in, ".rip") + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if want := image.Rect(0, 0, 1280, 906); got.Bounds() != want {
		t.Fatalf("bounds are %v, expected %v", got.Bounds(), want)
	}
	compareImages(t, got, ripscrip.Stretch(renderFile(t, in), 1280))
}

func TestAspectAnimation(t *testing.T) {
	in := copyFixture(t, "basic_bar.rip")
	opts := animOptions()
	opts.aspect = true
	if err := run(in, &opts); err == nil || !strings.Contains(err.Error(), "-aspect") {
		t.Errorf("error is %v, expected one about -aspect", err)
	}
	if _, err := os.Stat(strings.TrimSuffix(in, ".rip") + ".gif"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a GIF was written, or Stat failed: %v", err)
	}
}

// TestWarnings checks that the problems in a file are logged, and only once.
func TestWarnings(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	anim := animOptions()
	for name, opts := range map[string]*options{"png": {}, "gif": &anim} {
		buf.Reset()
		if err := run(writeRIP(t, "warn.rip", "!|cZZ|L00000A0A\n"), opts); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(buf.String(), "drawing color"); n != 1 {
			t.Errorf("%s: logged %d warnings, want 1:\n%s", name, n, buf.String())
		}
	}
}

func TestGIFOptions(t *testing.T) {
	opts := animOptions()
	opts.gif.LossyMaxWidth = 320
	g, _ := animate(t, copyFixture(t, "basic_bar.rip"), &opts)
	if g.Config.Width != 320 || g.Config.Height != 175 {
		t.Errorf("got %dx%d, expected 320x175", g.Config.Width, g.Config.Height)
	}

	// No file is written if it can't be made small enough.
	opts = animOptions()
	opts.gif.LossyTargetSize = 20
	opts.out = filepath.Join(t.TempDir(), "out.gif")
	if err := run(copyFixture(t, "basic_bar.rip"), &opts); !errors.Is(err, gifopt.ErrTargetSize) {
		t.Errorf("got error %v, expected ErrTargetSize", err)
	}
	if _, err := os.Stat(opts.out); err == nil {
		t.Error("an output file was written")
	}
}

func TestIcons(t *testing.T) {
	dir := t.TempDir()
	// One white pixel: the width and height less one, then a byte per bit plane.
	if err := os.WriteFile(filepath.Join(dir, "DOT.ICN"), []byte{0, 0, 0, 0, 0x80, 0x80, 0x80, 0x80, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	in := writeRIP(t, "in.rip", "!|1I050500000dot")
	out := filepath.Join(t.TempDir(), "out.png")
	if err := run(in, &options{out: out, icons: dir}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if !sameColor(img.At(5, 5), color.White) {
		t.Errorf("pixel under the icon is %v, expected white", img.At(5, 5))
	}
	for _, icons := range []string{filepath.Join(dir, "missing"), in} {
		if err := run(in, &options{out: out, force: true, icons: icons}); err == nil {
			t.Errorf("-icons %s: expected an error", icons)
		}
	}
}

// TestEncodeFailure checks that a failure to encode leaves no file behind and keeps
// an existing one.
func TestEncodeFailure(t *testing.T) {
	fail := func(w io.Writer) error {
		if _, err := w.Write([]byte("partial")); err != nil {
			return err
		}
		return errors.New("failed")
	}
	path := filepath.Join(t.TempDir(), "out")
	if err := encode(path, fail); err == nil {
		t.Error("expected an error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a partial file was left behind")
	}
	if err := os.WriteFile(path, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := encode(path, fail); err == nil {
		t.Error("expected an error")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "existing" {
		t.Errorf("the existing file is now %q, %v", b, err)
	}
}

func TestOverwrite(t *testing.T) {
	in := copyFixture(t, "basic_rect.rip")
	out := filepath.Join(filepath.Dir(in), "out.png")
	const existing = "existing"
	if err := os.WriteFile(out, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run(in, &options{out: out}); err == nil {
		t.Error("run replaced an existing file without -f")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != existing {
		t.Error("existing file was modified without -f")
	}

	if err := run(in, &options{out: out, force: true}); err != nil {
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
		{name: "too many fps", input: scene, opts: with(func(o *options) { o.fps = maxFPS + 1 })},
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
			if err := run(in, &tc.opts); err == nil {
				t.Error("run succeeded, expected an error")
			}
			if _, err := os.Stat(tc.opts.out); err == nil {
				t.Error("an output file was written")
			}
		})
	}
	if err := run(filepath.Join(t.TempDir(), "missing.rip"), &options{}); err == nil {
		t.Error("run succeeded on a missing file")
	}
}
