# Go Library for Remote Image Protocol Script "RIPscrip"

[![Go Reference](https://pkg.go.dev/badge/samuelks.com/ripscrip.svg)](https://pkg.go.dev/samuelks.com/ripscrip)
[![CI](https://github.com/samuel/go-ripscrip/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/samuel/go-ripscrip/actions/workflows/ci.yml)

A Go library and tools for parsing and rendering RIPscrip, the vector graphics
protocol used by BBSes in the early 1990s. RIPscrip files are text files that
encode drawing commands such as lines, circles, bars, fills, and text.

Rendering targets the original EGA display: 640×350 pixels with a 16-color
palette.

## Install

```bash
go get samuelks.com/ripscrip
```

## Library

Render a RIP file to an image:

```go
f, err := os.Open("example.rip")
if err != nil {
	log.Fatal(err)
}
defer f.Close()

img, err := ripscrip.Render(context.Background(), f) // *image.Paletted
if err != nil {
	log.Fatal(err)
}
```

`Render` stops with the context's error once the context is done. It checks between
commands, so set a time limit for files you don't trust. That doesn't interrupt a read:
to stop waiting for a connection, close it or set a deadline. Input without any known
RIPscrip commands, such as a plain text file, gives `ErrNoCommands`.

The image is 640×350 pixels. On an EGA screen those were taller than wide, so the image
looks flattened on a screen with square pixels, and circles aren't round. `Stretch`
corrects that by scaling it to a width of your choice:

```go
screen := ripscrip.Stretch(img, 1280) // 1280×906 *image.RGBA
```

For more control, read commands one at a time and execute them yourself. This
is how you draw a file incrementally, for example to animate it:

```go
p := ripscrip.NewParser(f)
r := ripscrip.NewRenderer()
for p.Next() {
	cmd, err := p.Command()
	if err != nil {
		log.Fatal(err)
	}
	if err := r.ExecuteCommand(cmd); errors.Is(err, ripscrip.ErrNoMore) {
		break // end of the drawing
	} else if err != nil {
		log.Fatal(err)
	}
}
img := r.Image()
```

`ripscrip.Writer` does the reverse, turning command structs back into RIPscrip
text. It returns an error for a command that wouldn't read back the same, such as
one with a negative coordinate. Call `EndLine` after the last command to end the
file with a newline.

### Options

`Render` and `NewRenderer` take options:

- `WithViewport(true)` — honor `RIP_VIEWPORT`, which restricts drawing to a
  sub-rectangle of the screen. Off by default. The graphics window clips: a shape
  crossing the border is truncated, never moved, so unlike Borland BGI's
  `setviewport()` it does not shift the coordinate origin. Few files use the
  command and the reference implementations ignore it, so enabling it changes the
  output of files that would otherwise render as they always have.
- `WithIconFS(fsys)` — supply the `.ICN` files that `RIP_LOAD_ICON` draws. Icons
  live outside the scene, on the terminal's own disk, so without this the command
  is parsed and draws nothing. Names resolve in the root of `fsys`,
  case-insensitively and with `.icn` appended when absent, because a file written
  on DOS says `button.icn` while the icon that shipped with it is `BUTTON.ICN`.
- `WithLenient(true)` — skip malformed commands and draw the rest of the file,
  instead of stopping at the first one with an error.
- `WithLogger(logger)` — send warnings to a `*slog.Logger`, such as unknown or
  skipped commands, values out of range, and missing icons. Only the first 10 of each
  kind are logged. Without this nothing is logged.

A command that isn't in the 1.54 table is skipped with a warning rather than failing
the render — RIPscrip 2.0 defines many more, and a file using one still draws the
rest of itself. It comes back from the parser as an `UnknownCommand` so a caller
reading commands itself can see what was skipped. Input that can't be parsed at
all, such as a known command with malformed arguments, is a `SyntaxError`. The
image returned with it holds what was drawn up to that point. After a `SyntaxError`
the parser continues at the next command, so a caller reading commands itself can
ignore it.

## Tools

`ripconv` renders a RIP file to an image. By default it writes a PNG of the
finished drawing; with `-anim` it writes an animated GIF that replays the drawing
at modem speed, the way these files were originally watched arriving over a
dialup connection.

```bash
go run ./cmd/ripconv input.rip                      # input.png
go run ./cmd/ripconv -anim -baud 9600 input.rip     # input.gif
```

Output goes next to the input with the extension replaced. An existing file is
never overwritten unless you pass `-f`, since a reference image of the same name
often sits beside the input.

Flags:

- `-anim` — write an animated GIF instead of a PNG
- `-aspect` — write a 1280×906 PNG in which circles are round, instead of the exact
  640×350 pixels. It can't be used with `-anim`
- `-o` — output path (default: the input with a `.png`/`.gif` extension)
- `-f` — overwrite the output if it exists
- `-viewport` — honor `RIP_VIEWPORT` (see Options above)
- `-lenient` — skip malformed commands instead of failing
- `-icons` — directory with the `.ICN` files that `RIP_LOAD_ICON` draws
- `-v` — verbose output

Animation only:

- `-baud` — simulated modem speed (default 9600)
- `-fps` — frames per second, up to 50 (default 30)
- `-time` — total animation length; overrides `-baud`
- `-closest` — with `-time`, snap to the nearest real baud rate
- `-O`, `-concurrency`, `-lossy-*` — control the size of the GIF. They are the same
  as those of the [`gifopt`](https://github.com/samuel/go-gifopt) command, such as
  `-lossy-max-width 320` or `-lossy-target-size 500K`. The GIF is lossless unless you
  use a `-lossy-*` flag. Run `ripconv -h` for the full list.

## Packages

- `ripscrip` (the top level) — parser, renderer, writer, fonts, palettes, and fill patterns
- `bgifont` — reader for Borland `.chr` stroke fonts, used for RIPscrip's
  vector text
- `bgifont/stockfonts` — the ten stock Borland stroke fonts as embedded data

## Development

```bash
go build ./...
go test ./...
golangci-lint run

# Save rendered/diff images from the tests to testout/
go test . -save
```

Most of the RIP files used as test input are third-party art and are not
distributed with the repository. Tests that need them are skipped when the files
are missing.

## Credits and license

The renderer is a port of the BGI canvas in
[PabloDraw](https://github.com/cwensley/pablodraw) by Curtis Wensley.
[DIVERGENCES.md](DIVERGENCES.md) lists where the two differ.

This package is under the MIT license, see [LICENSE](LICENSE). [NOTICE](NOTICE) has
PabloDraw's license. The Borland stroke fonts in `bgifont/stockfonts` are copyright
Borland International and are not covered by the MIT license.
