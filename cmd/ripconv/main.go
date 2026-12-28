// Command ripconv converts a RIPscrip file to an image.
//
// By default it renders the finished drawing to a PNG. With -anim it instead
// writes an animated GIF that replays the drawing at modem speed, which is how
// these files were originally watched arriving over a dialup connection.
//
// The -O, -concurrency and -lossy-* flags control the size of the GIF and are the same
// as those of the gifopt command. The GIF is lossless without -lossy-* flags.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"samuelks.com/gifopt"
	"samuelks.com/gifopt/gifoptflag"
	"samuelks.com/ripscrip"
)

// baudRates are the speeds a modem of the era would actually run at, used by
// -closest to round a requested duration to a plausible one.
var baudRates = []int{50, 75, 110, 300, 1200, 2400, 4800, 9600, 14400, 28800, 33600, 56000}

// aspectWidth is the width of the image that -aspect writes. It is a multiple of
// ripscrip.EGAWidth, which keeps vertical edges sharp.
const aspectWidth = 2 * ripscrip.EGAWidth

type options struct {
	anim     bool
	aspect   bool
	out      string
	force    bool
	viewport bool
	verbose  bool
	lenient  bool
	icons    string

	baud    int
	closest bool
	fps     int
	total   time.Duration
	gif     gifopt.Options
}

func main() {
	log.SetFlags(0)
	var opts options
	flag.BoolVar(&opts.anim, "anim", false, "write an animated GIF replaying the drawing instead of a PNG of the result")
	flag.BoolVar(&opts.aspect, "aspect", false, "write a 1280x960 PNG, in the 4:3 shape of an EGA screen, instead of 640x350")
	flag.StringVar(&opts.out, "o", "", "output file (default: the input with a .png or .gif extension)")
	flag.BoolVar(&opts.force, "f", false, "overwrite the output file if it already exists")
	flag.BoolVar(&opts.viewport, "viewport", false, "honor the RIP_VIEWPORT command (clip drawing to the graphics window)")
	flag.BoolVar(&opts.lenient, "lenient", false, "skip malformed commands instead of failing")
	flag.StringVar(&opts.icons, "icons", "", "directory with the .ICN files used by the RIP_LOAD_ICON command")
	flag.BoolVar(&opts.verbose, "v", false, "verbose output")
	flag.IntVar(&opts.baud, "baud", 9600, "simulated modem speed for -anim")
	flag.BoolVar(&opts.closest, "closest", false, "with -time, snap to the nearest real baud rate")
	flag.IntVar(&opts.fps, "fps", 30, fmt.Sprintf("frames per second for -anim, up to %d", maxFPS))
	flag.DurationVar(&opts.total, "time", 0, "total animation length for -anim; overrides -baud")
	gifFlags := gifoptflag.Register(flag.CommandLine)
	flag.Usage = usage
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if opts.gif, err = gifFlags.Options(); err != nil {
		log.Printf("ripconv: %s", err)
		os.Exit(2)
	}
	if err := run(flag.Arg(0), &opts); err != nil {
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

func run(ripPath string, opts *options) error {
	if opts.aspect && opts.anim {
		return errors.New("-aspect can't be used with -anim")
	}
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
			return fmt.Errorf("%s already exists; pass -f to overwrite or -o to write elsewhere", out)
		}
	}

	if opts.anim {
		if opts.fps < 1 || opts.fps > maxFPS {
			return fmt.Errorf("-fps must be from 1 to %d", maxFPS)
		}
		if opts.baud < 1 {
			return errors.New("-baud must be at least 1")
		}
		if opts.total < 0 {
			return errors.New("-time must not be negative")
		}
	}

	ro, err := renderOptions(opts)
	if err != nil {
		return err
	}
	commands, err := readCommands(ripPath, opts.lenient)
	if err != nil {
		return err
	}
	if opts.anim {
		return writeAnimation(out, commands, ro, opts)
	}
	return writeImage(out, commands, ro, opts)
}

// renderOptions returns the renderer options for opts.
func renderOptions(opts *options) ([]ripscrip.Option, error) {
	ro := []ripscrip.Option{ripscrip.WithViewport(opts.viewport)}
	if opts.icons != "" {
		fi, err := os.Stat(opts.icons)
		if err != nil {
			return nil, fmt.Errorf("-icons: %w", err)
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("-icons: %s is not a directory", opts.icons)
		}
		ro = append(ro, ripscrip.WithIconFS(os.DirFS(opts.icons)))
	}
	return ro, nil
}

// command is a parsed command and the number of bytes of the file up to its end.
type command struct {
	cmd ripscrip.Command
	end int
}

// readCommands parses a file up to its end or the first "no more" command. With
// lenient set it logs and skips malformed commands.
func readCommands(path string, lenient bool) ([]command, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var commands []command
	p := ripscrip.NewParser(f)
	for p.Next() {
		cmd, err := p.Command()
		if err != nil {
			if !lenient {
				return nil, fmt.Errorf("%w (pass -lenient to skip malformed commands)", err)
			}
			slog.Warn("skipping malformed command", "error", err)
			continue
		}
		switch cmd.(type) {
		case *ripscrip.NoMore:
			return commands, nil
		case *ripscrip.Sauce:
			continue // metadata, not part of the drawing
		}
		commands = append(commands, command{cmd: cmd, end: p.Offset()})
	}
	return commands, p.Err()
}

func drawCommands(r *ripscrip.Renderer, commands []command) error {
	for _, c := range commands {
		if err := r.ExecuteCommand(c.cmd); err != nil {
			return err
		}
	}
	return nil
}

// writeImage writes the finished drawing as a PNG.
func writeImage(out string, commands []command, ro []ripscrip.Option, opts *options) error {
	r := ripscrip.NewRenderer(append(ro, ripscrip.WithLogger(slog.Default()))...)
	if err := drawCommands(r, commands); err != nil {
		return err
	}
	var img image.Image = r.Image()
	if opts.aspect {
		img = ripscrip.Stretch(r.Image(), aspectWidth)
	}
	if opts.verbose {
		fmt.Printf("Size: %dx%d\n", img.Bounds().Dx(), img.Bounds().Dy())
	}
	return encode(out, func(w io.Writer) error { return png.Encode(w, img) })
}

// writeAnimation writes a GIF that replays the drawing as if the file were arriving
// over a modem.
func writeAnimation(out string, commands []command, ro []ripscrip.Option, opts *options) error {
	if len(commands) == 0 {
		return errors.New("no RIPscrip commands in the input")
	}
	size := commands[len(commands)-1].end
	baud, err := animationBaud(size, opts)
	if err != nil {
		return err
	}

	// Show the finished drawing for an instant first, so that a still preview of
	// the GIF isn't a blank screen. Only this pass logs, so that warnings don't show
	// twice.
	r := ripscrip.NewRenderer(append(ro, ripscrip.WithLogger(slog.Default()))...)
	if err := drawCommands(r, commands); err != nil {
		return err
	}
	var a animation
	a.show(r.Image(), 0)

	r = ripscrip.NewRenderer(ro...)
	a.show(r.Image(), minFrameDelay)
	// arrival returns the number of the frame a command first appears in.
	arrival := func(c command) int {
		return int(math.Ceil(float64(c.end) * 8 / baud * float64(opts.fps)))
	}
	// frameTime returns when a frame starts. Rounding the start instead of the
	// length keeps the errors from adding up.
	frameTime := func(frame int) int {
		return minFrameDelay + int(math.Round(float64(frame)*100/float64(opts.fps)))
	}
	for i, c := range commands {
		if err := drawCommands(r, commands[i:i+1]); err != nil {
			return err
		}
		frame := arrival(c)
		if i == len(commands)-1 || arrival(commands[i+1]) != frame {
			a.show(r.Image(), frameTime(frame))
		}
	}
	end := frameTime(arrival(commands[len(commands)-1]) + 1)
	g := a.finish(end)

	if opts.verbose {
		fmt.Printf("Drawing size: %d bytes\n", size)
		fmt.Printf("Commands: %d\n", len(commands))
		fmt.Printf("Baud rate: %.0f\n", baud)
		fmt.Printf("Frames: %d\n", len(g.Image))
		fmt.Printf("Duration: %s\n", time.Duration(end)*10*time.Millisecond)
	}
	return encode(out, func(w io.Writer) error { return gifopt.OptimizeGIF(context.Background(), w, g, &opts.gif) })
}

// animationBaud returns the speed at which to replay size bytes.
func animationBaud(size int, opts *options) (float64, error) {
	if opts.total == 0 {
		return float64(opts.baud), nil
	}
	exact := float64(size) * 8 / opts.total.Seconds()
	if exact < 1 {
		return 0, fmt.Errorf("-time %s is under 1 baud for a %d byte drawing; use a shorter duration", opts.total, size)
	}
	if !opts.closest {
		return exact, nil
	}
	closest := float64(baudRates[0])
	for _, b := range baudRates[1:] {
		if math.Abs(float64(b)-exact) < math.Abs(closest-exact) {
			closest = float64(b)
		}
	}
	return closest, nil
}

// encode writes a file. It encodes in memory first, so that a failure to encode
// doesn't touch the file, and removes a file it couldn't finish writing.
func encode(path string, fn func(io.Writer) error) error {
	var buf bytes.Buffer
	if err := fn(&buf); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = f.Write(buf.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		// Don't remove a device or a pipe.
		if fi, serr := os.Lstat(path); serr == nil && fi.Mode().IsRegular() {
			_ = os.Remove(path) // the write error is the one to report
		}
	}
	return err
}
