// Command ripconv converts a RIPscrip file to an image.
//
// By default it renders the finished drawing to a PNG. With -anim it instead
// writes an animated GIF that replays the drawing at modem speed, which is how
// these files were originally watched arriving over a dialup connection.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/samuel/ripscrip/ripscrip"
)

// baudRates are the speeds a modem of the era would actually run at, used by
// -closest to round a requested duration to a plausible one.
var baudRates = []int{50, 75, 110, 300, 1200, 2400, 4800, 9600, 14400, 28800, 33600, 56000}

type options struct {
	anim     bool
	out      string
	force    bool
	viewport bool
	verbose  bool

	baud    int
	closest bool
	fps     int
	total   time.Duration
}

func main() {
	log.SetFlags(0)
	var opts options
	flag.BoolVar(&opts.anim, "anim", false, "write an animated GIF replaying the drawing instead of a PNG of the result")
	flag.StringVar(&opts.out, "out", "", "output file (default: the input with a .png or .gif extension)")
	flag.BoolVar(&opts.force, "f", false, "overwrite the output file if it already exists")
	flag.BoolVar(&opts.viewport, "viewport", false, "honor the RIP_VIEWPORT command (clip drawing to the graphics window)")
	flag.BoolVar(&opts.verbose, "v", false, "verbose output")
	flag.IntVar(&opts.baud, "baud", 9600, "simulated modem speed for -anim")
	flag.BoolVar(&opts.closest, "closest", false, "with -time, snap to the nearest real baud rate")
	flag.IntVar(&opts.fps, "fps", 30, "frames per second for -anim")
	flag.DurationVar(&opts.total, "time", 0, "total animation length for -anim; overrides -baud")
	flag.Usage = usage
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), opts); err != nil {
		log.Fatalf("ripconv: %s", err)
	}
}

func usage() {
	fmt.Fprint(flag.CommandLine.Output(), `usage: ripconv [flags] input.rip

Renders a RIPscrip file to a PNG, or to an animated GIF with -anim.

flags:
`)
	flag.PrintDefaults()
}

func run(ripPath string, opts options) error {
	out := opts.out
	if out == "" {
		ext := ".png"
		if opts.anim {
			ext = ".gif"
		}
		out = strings.TrimSuffix(ripPath, filepath.Ext(ripPath)) + ext
	}
	// The default output sits next to the input, where a reference image of the
	// same name may already live, so overwriting is opt in.
	if !opts.force {
		if _, err := os.Stat(out); err == nil {
			return fmt.Errorf("%s already exists; pass -f to overwrite or -out to write elsewhere", out)
		}
	}

	if opts.anim {
		return writeAnimation(ripPath, out, opts)
	}
	return writeImage(ripPath, out, opts)
}

// writeImage renders the whole file and writes the result as a PNG.
func writeImage(ripPath, out string, opts options) error {
	f, err := os.Open(ripPath)
	if err != nil {
		return err
	}
	defer f.Close()

	img, err := ripscrip.Render(f, ripscrip.WithViewport(opts.viewport))
	if err != nil {
		return err
	}
	if opts.verbose {
		fmt.Printf("Size: %dx%d\n", img.Bounds().Dx(), img.Bounds().Dy())
	}
	return encode(out, func(w io.Writer) error { return png.Encode(w, img) })
}

// writeAnimation replays the drawing one frame at a time, pacing the frames as if
// the commands were arriving over a modem at the given baud rate.
func writeAnimation(ripPath, out string, opts options) error {
	if opts.fps < 1 {
		return errors.New("-fps must be at least 1")
	}
	if opts.baud < 1 {
		return errors.New("-baud must be at least 1")
	}
	if opts.total < 0 {
		return errors.New("-time must not be negative")
	}

	f, err := os.Open(ripPath)
	if err != nil {
		return err
	}
	defer f.Close()

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}

	baud := opts.baud
	if opts.total != 0 {
		exact := int(float64(size) / opts.total.Seconds() * 8)
		if opts.closest {
			for _, b := range baudRates {
				if absInt(b-exact) < absInt(baud-exact) {
					baud = b
				}
			}
		} else {
			baud = exact
		}
		if baud < 1 {
			return fmt.Errorf("-time %s gives a baud rate of %d for a %d byte file; use a shorter duration", opts.total, baud, size)
		}
	}

	commands, err := readCommands(f)
	if err != nil {
		return err
	}
	if len(commands) == 0 {
		return fmt.Errorf("no RIPscrip commands in %s", ripPath)
	}

	frameDelay := max(time.Second/time.Duration(opts.fps), 1)
	bytesPerCmd := float64(size) / float64(len(commands))
	cmdPerFrame := max(int(float64(baud/8)/bytesPerCmd*frameDelay.Seconds()), 1)

	if opts.verbose {
		fmt.Printf("File size: %d\n", size)
		fmt.Printf("Bytes per command: %f\n", bytesPerCmd)
		fmt.Printf("Commands per frame: %d\n", cmdPerFrame)
		fmt.Printf("Baud rate: %d\n", baud)
		fmt.Printf("Frame delay: %s\n", frameDelay)
		fmt.Printf("Duration: %s\n", frameDelay*time.Duration(len(commands))/time.Duration(cmdPerFrame))
	}

	g := &gif.GIF{LoopCount: -1}
	r := ripscrip.NewRenderer(ripscrip.WithViewport(opts.viewport))
	addFrame := func(delay int) {
		im := r.Image()
		frame := image.NewPaletted(im.Rect, im.Palette)
		copy(frame.Pix, im.Pix)
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, delay)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}

	for i, cmd := range commands {
		if err := r.ExecuteCommand(cmd); errors.Is(err, ripscrip.ErrNoMore) {
			break
		} else if err != nil {
			return err
		}
		if (i+1)%cmdPerFrame == 0 {
			addFrame(int(frameDelay.Milliseconds() / 10))
		}
	}
	addFrame(1)

	// Repeat the finished drawing as the first frame, so a still preview of the
	// GIF shows the completed image rather than a blank screen.
	last := g.Image[len(g.Image)-1]
	first := image.NewPaletted(last.Rect, last.Palette)
	copy(first.Pix, last.Pix)
	g.Image = append([]*image.Paletted{first}, g.Image...)
	g.Delay = append([]int{int(frameDelay.Milliseconds() / 10)}, g.Delay...)
	g.Disposal = append([]byte{gif.DisposalNone}, g.Disposal...)

	optimizeGIF(g)
	if opts.verbose {
		fmt.Printf("Frames: %d\n", len(g.Image))
	}
	return encode(out, func(w io.Writer) error { return gif.EncodeAll(w, g) })
}

// readCommands parses the whole file up front, so the animation can be paced
// against the total command count.
func readCommands(r io.Reader) ([]ripscrip.Command, error) {
	var commands []ripscrip.Command
	p := ripscrip.NewParser(r)
	for p.Next() {
		cmd, err := p.Command()
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if _, end := cmd.(*ripscrip.NoMore); end {
			break
		}
		commands = append(commands, cmd)
	}
	return commands, p.Err()
}

// encode writes to path, reporting a close error when the encode itself
// succeeded — a truncated image otherwise looks like success.
func encode(path string, fn func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = fn(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func optimizeGIF(g *gif.GIF) {
	if g == nil || len(g.Image) == 0 {
		return
	}
	g.Config.Width = g.Image[0].Bounds().Dx()
	g.Config.Height = g.Image[0].Bounds().Dy()
	g.Config.ColorModel = g.Image[0].Palette
	// Make sure all images are the same size
	var maxWidth, maxHeight int
	for _, im := range g.Image {
		if w := im.Bounds().Dx(); w > maxWidth {
			maxWidth = w
		}
		if h := im.Bounds().Dy(); h > maxHeight {
			maxHeight = h
		}
	}
	for i, im := range g.Image {
		if im.Bounds().Dx() != maxWidth || im.Bounds().Dy() != maxHeight {
			newIm := image.NewPaletted(image.Rect(0, 0, maxWidth, maxHeight), im.Palette)
			for y := 0; y < im.Bounds().Dy(); y++ {
				for x := 0; x < im.Bounds().Dx(); x++ {
					newIm.Pix[y*newIm.Stride+x] = im.Pix[y*im.Stride+x]
				}
			}
			g.Image[i] = newIm
		}
	}
	// If all images don't share the same palette then clear the global one.
	// The label matters: an unlabelled break would only leave the inner loop and
	// keep re-checking every remaining frame after the answer is known.
comparePalettes:
	for _, im := range g.Image[1:] {
		for i, c := range g.Image[0].Palette {
			if c != im.Palette[i] {
				g.Config.ColorModel = nil
				break comparePalettes
			}
		}
	}
	// Check for existing transparent colors shared by all palettes.
	// TODO: it's fine for each palette to have a transparency color but at a different index, but for simplicity assume a fixed number.
	var tc []int
	for i, c := range g.Image[0].Palette {
		_, _, _, a := c.RGBA()
		if a == 0 {
			tc = append(tc, i)
		}
	}
	for _, im := range g.Image[1:] {
		if len(tc) == 0 {
			break
		}
		ntc := tc[:0]
		for _, i := range tc {
			_, _, _, a := im.Palette[i].RGBA()
			if a == 0 {
				ntc = append(ntc, i)
			}
		}
		tc = ntc
	}
	transparentColor := -1
	if len(tc) != 0 {
		// Use first existing transparent color shared in all palettes.
		transparentColor = tc[0]
	} else {
		// Find first unused color and make it transparent, or add a color if we aren't at
		// if possible. First, see which colors are used.
		var paletteUsed [256]bool
		for _, im := range g.Image {
			for _, b := range im.Pix {
				paletteUsed[b] = true
			}
		}
		for i, used := range paletteUsed {
			if !used {
				transparentColor = i
				break
			}
		}
		if transparentColor >= 0 {
			if transparentColor >= len(g.Image[0].Palette) {
				for _, im := range g.Image {
					im.Palette = append(im.Palette, color.Transparent)
				}
				if g.Config.ColorModel != nil {
					g.Config.ColorModel = g.Image[0].Palette
				}
			} else {
				for _, im := range g.Image {
					im.Palette[transparentColor] = color.Transparent
				}
			}
		}
	}
	if transparentColor >= 0 {
		// Make overlapping colors transparent.
		for i := len(g.Image) - 1; i >= 1; i-- {
			im := g.Image[i]
			for j, b := range im.Pix {
				if b == g.Image[i-1].Pix[j] {
					im.Pix[j] = byte(transparentColor)
				}
			}
		}
	}
}
