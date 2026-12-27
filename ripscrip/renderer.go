package ripscrip

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"io/fs"
	"log/slog"
	"math/bits"
	"path/filepath"
	"strings"
)

// ErrNoMore is returned when executing a "No More" command.
var ErrNoMore = errors.New("ripscrip: no more")

// paletteSize is the number of colors in the drawing palette.
const paletteSize = len(defaultPalette)

// noBorder is a flood fill border color that no pixel has.
const noBorder = 0xff

// clampIndex limits v to [0, n) for use as an index into drawing state.
//
// Out-of-range drawing state is logged and clamped rather than returned as an
// error: a bad color index says nothing about whether the rest of the file can
// be drawn, so it shouldn't abandon the scene. Errors are reserved for input
// that can't be parsed at all.
func clampIndex(what string, v, n int) int {
	switch {
	case v < 0:
		slog.Warn("ripscrip: value out of range, clamping", "what", what, "value", v, "min", 0)
		return 0
	case v >= n:
		slog.Warn("ripscrip: value out of range, clamping", "what", what, "value", v, "max", n-1)
		return n - 1
	}
	return v
}

// options holds the renderer settings set by Option values.
type options struct {
	viewport bool
	iconFS   fs.FS
	lenient  bool
}

// An Option configures a Renderer.
type Option func(*options)

// WithViewport enables the RIP_VIEWPORT command, which restricts drawing to a
// sub-rectangle of the screen. It is off by default: few files use it, and the
// reference implementations this package follows leave it unimplemented, so
// honoring it changes the output of files that would otherwise render as they
// always have.
func WithViewport(enabled bool) Option {
	return func(o *options) {
		o.viewport = enabled
	}
}

// WithIconFS supplies the .ICN files that RIP_LOAD_ICON draws. RIPscrip icons
// live outside the scene, on the terminal's own disk, so there is nothing for the
// renderer to read them from unless the caller says where.
//
// Without this option RIP_LOAD_ICON is parsed and draws nothing, which is what
// PabloDraw does, so the default output is unchanged. Names are resolved in the
// root of fsys, case-insensitively, and a name with a path separator in it is
// rejected: the spec allows neither sub-directories nor paths.
func WithIconFS(fsys fs.FS) Option {
	return func(o *options) {
		o.iconFS = fsys
	}
}

// WithLenient makes RenderAll and Render log a malformed command and continue with
// the next one. By default the first malformed command ends the render with a
// SyntaxError.
func WithLenient(enabled bool) Option {
	return func(o *options) {
		o.lenient = enabled
	}
}

type Renderer struct {
	// p    *Parser
	gc GraphicsContext
	// done bool
	clipboard *image.Paletted
	opts      options
}

func NewRenderer(opts ...Option) *Renderer {
	ren := &Renderer{}
	for _, o := range opts {
		o(&ren.opts)
	}
	ren.reset()
	return ren
}

// Render draws a whole RIPscrip file. See Renderer.RenderAll for the image returned
// with an error.
func Render(r io.Reader, opts ...Option) (*image.Paletted, error) {
	return NewRenderer(opts...).RenderAll(NewParser(r))
}

func (r *Renderer) Image() *image.Paletted {
	return r.gc.Image()
}

// RenderAll draws every command from p. If it returns an error, the image holds what
// was drawn before it.
func (r *Renderer) RenderAll(p *Parser) (*image.Paletted, error) {
	for {
		if !p.Next() {
			// Next() reports false for a read failure as well as for EOF.
			if err := p.Err(); err != nil {
				return r.gc.Image(), err
			}
			return r.gc.Image(), nil
		}
		cmd, err := p.Command()
		var syntaxErr SyntaxError
		if r.opts.lenient && errors.As(err, &syntaxErr) {
			slog.Warn("ripscrip: skipping malformed command", "row", syntaxErr.Row, "error", syntaxErr.Err)
			continue
		}
		if err != nil {
			return r.gc.Image(), err
		}
		if err := r.ExecuteCommand(cmd); errors.Is(err, ErrNoMore) {
			return r.gc.Image(), nil
		} else if err != nil {
			return r.gc.Image(), err
		}
	}
}

func (r *Renderer) reset() {
	// TODO: noop if no drawing since last reset
	r.clipboard = nil
	r.gc = newRasterContext(EGAWidth, EGAHeight, 0, append([]color.Color(nil), defaultPalette[:]...))
}

// resetWindows implements RIP_RESET_WINDOWS. It restores the default palette,
// clears the screen and the clipboard, and returns the graphics window to full
// screen.
//
// Most of the drawing state survives — line thickness, fill style, font, write
// mode. The spec describes this command in terms of the windows, the palette and
// the clipboard only, and PabloDraw keeps that state too: a line drawn after
// "!|=00000003|*" is still three pixels thick there. Rebuilding the whole context
// here instead loses that, which is what made testdata/prelog.rip draw a thin
// border where the reference draws a thick one.
//
// The line pattern is the exception: PabloDraw does reset it to solid, measured
// by drawing the same dashed line either side of the command. It keeps the
// thickness while dropping the pattern, which is incoherent as a reading of the
// spec but is what testdata/prelog.rip depends on — it sets a dashed style,
// resets, and then draws a frame whose outlines are solid in the reference.
// See DIVERGENCES.md.
//
// The current position also returns to the origin, as in PabloDraw.
func (r *Renderer) resetWindows() {
	r.clipboard = nil
	for i, c := range defaultPalette {
		r.gc.SetPaletteColor(byte(i), c)
	}
	r.gc.SetViewport(image.Rect(0, 0, EGAWidth, EGAHeight))
	r.gc.Clear(r.gc.BGColor())
	r.gc.SetLinePattern(linePatterns[0])
	r.gc.MoveTo(0, 0)
}

func (r *Renderer) ExecuteCommand(cmd Command) error {
	switch cmd := cmd.(type) {
	case *NoMore:
		return ErrNoMore
	case *UnknownCommand:
		slog.Warn("ripscrip: skipping unknown command", "level", cmd.Level, "cmd", string(cmd.Cmd), "raw", cmd.Raw)
	case *RawText:
	case *Sauce:
	case *TextVariable:
	case *ResetWindows:
		// This command will set the Text Window to a full 80x43 EGA hi-res text
		// mode, place the cursor in the upper left corner, clear the screen,
		// and zoom the Graphics Window to full 640x350 EGA screen.  Both
		// windows are filled with the current graphics background color.  Also, > v1.54
		// all Mouse Regions and Mouse Buttons are deleted and the Clipboard is  > v1.54
		// erased.  A system One might use this function before entering a text  > v1.54
		// only mode that does not support RIP commands.  This command will also
		// restore the default 16-color RIP palette (see RIP_SET_PALETTE below).
		r.resetWindows()
	case *Viewport:
		if r.opts.viewport {
			if cmd.X0 == 0 && cmd.Y0 == 0 && cmd.X1 == 0 && cmd.Y1 == 0 {
				// All zero means the graphics window is disabled. An empty
				// clipping rectangle drops the drawing commands that would have
				// gone into it, while leaving state commands working.
				r.gc.SetViewport(image.Rectangle{})
			} else {
				r.gc.SetViewport(viewportRect(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1))
			}
		}
	case *SetPalette:
		for i, p := range cmd.Palette {
			r.gc.SetPaletteColor(byte(i), ega64ColorPalette[clampIndex("master palette color", p, len(ega64ColorPalette))])
		}
	case *OnePalette:
		col := clampIndex("palette index", cmd.Color, paletteSize)
		val := clampIndex("master palette color", cmd.Value, len(ega64ColorPalette))
		r.gc.SetPaletteColor(byte(col), ega64ColorPalette[val])
	case *SetWriteMode:
		r.gc.SetWriteMode(cmd.Mode)
	case *Color:
		r.gc.SetFGColor(byte(clampIndex("drawing color", cmd.Color, paletteSize)))
	case *FillStyle:
		if cmd.Pattern >= 0 && cmd.Pattern < len(fillPatterns) {
			r.gc.SetFillPattern(fillPatterns[cmd.Pattern])
		} else {
			slog.Warn("ripscrip: unsupported fill pattern, using solid", "pattern", cmd.Pattern)
			r.gc.SetFillPattern(fillPatterns[1])
		}
		r.gc.SetFillColor(byte(clampIndex("fill color", cmd.Color, paletteSize)))
	case *FillPattern:
		r.gc.SetFillPattern(cmd.Pattern)
		r.gc.SetFillColor(byte(clampIndex("fill color", cmd.Color, paletteSize)))
	case *LineStyle:
		// TODO: cmd.OffDraw -- though it's not supported by PabloDraw so maybe should be optional
		switch {
		case cmd.Style >= 0 && cmd.Style < len(linePatterns):
			r.gc.SetLinePattern(linePatterns[cmd.Style])
		case cmd.Style == len(linePatterns):
			// TODO: PabloDraw reverses the bits and swap the bytes so we do here as well. Make this configurable since this seems to be against spec.
			r.gc.SetLinePattern(bits.ReverseBytes16(bits.Reverse16(uint16(cmd.UserPat))))
		default:
			slog.Warn("ripscrip: unsupported line style, using solid", "style", cmd.Style)
			r.gc.SetLinePattern(linePatterns[0])
		}
		r.gc.SetLineWidth(cmd.Thick)

	// Text

	case *FontStyle:
		if cmd.Size < 1 {
			cmd.Size = 1
		} else if cmd.Size > 10 {
			cmd.Size = 10
		}
		r.gc.SetTextStyle(cmd.Font, cmd.Direction, cmd.Size)
	case *TextXY:
		r.gc.DrawTextXY(cmd.X, cmd.Y, cmd.Text)
	case *Text:
		r.gc.DrawText(cmd.Text)
	case *BeginText:
		// TODO: support this?
	case *EndText:
		// TODO: support this?
	case *RegionText:
		// TODO: support this?

	// Drawing

	case *EraseView:
		// Erases the graphics viewport, not the whole screen. With the viewport
		// disabled the clipping rectangle is empty and this erases nothing,
		// which is what the spec asks for.
		r.gc.ClearViewport(r.gc.BGColor())
	case *Bar:
		r.gc.DrawFilledRectangle(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1)
	case *Bezier:
		r.gc.DrawBezier([]Point{
			{X: cmd.X0, Y: cmd.Y0},
			{X: cmd.X1, Y: cmd.Y1},
			{X: cmd.X2, Y: cmd.Y2},
			{X: cmd.X3, Y: cmd.Y3},
		}, cmd.Cnt)
	case *Circle:
		r.gc.DrawCircle(cmd.XCenter, cmd.YCenter, cmd.Radius)
	case *Fill:
		// A border outside the palette matches no pixel, so the fill covers the
		// whole viewport. Don't let it wrap to a valid color.
		border := byte(noBorder)
		if cmd.Border >= 0 && cmd.Border < paletteSize {
			border = byte(cmd.Border)
		}
		r.gc.Flood(cmd.X, cmd.Y, border)
	case *FilledOval:
		r.gc.DrawFilledEllipse(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius)
	case *FilledPolygon:
		r.gc.DrawFilledPolygon(cmd.Points)
	case *Move:
		r.gc.MoveTo(cmd.X, cmd.Y)
	case *Line:
		r.gc.DrawLine(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1)
	case *Arc:
		// An arc is a section of a circle, so the y radius gets the same aspect
		// ratio correction DrawCircle applies.
		r.gc.DrawArc(cmd.XCenter, cmd.YCenter, cmd.Radius, cmd.StartAngle, cmd.EndAngle)
	case *Oval:
		// DrawEllipticalArc covers both the full 0-360 ellipse and the
		// start == end "draw nothing" case.
		r.gc.DrawEllipticalArc(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius, cmd.StartAngle, cmd.EndAngle)
	case *OvalArc:
		r.gc.DrawEllipticalArc(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius, cmd.StartAngle, cmd.EndAngle)
	case *PieSlice:
		r.gc.DrawPieSlice(cmd.X, cmd.Y, cmd.StartAngle, cmd.EndAngle, cmd.Radius)
	case *OvalPieSlice:
		r.gc.DrawOvalPieSlice(cmd.X, cmd.Y, cmd.StartAngle, cmd.EndAngle, cmd.XRadius, cmd.YRadius)
	case *Pixel:
		r.gc.SetPixel(cmd.X, cmd.Y)
	case *Polygon:
		r.gc.DrawPolygon(cmd.Points, true)
	case *PolyLine:
		r.gc.DrawPolygon(cmd.Points, false)
	case *Rectangle:
		r.gc.DrawRectangle(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1)

	// Blit

	case *GetImage:
		r.clipboard = r.gc.GetImage(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1)
	case *PutImage:
		if r.clipboard == nil {
			slog.Warn("ripscrip: PutImage with empty clipboard")
		} else {
			r.gc.DrawImage(cmd.X, cmd.Y, r.clipboard, cmd.Mode)
		}
	case *LoadIcon:
		r.loadIcon(cmd)

	// Buttons

	case *ButtonStyle:
	case *Button:

	// Ignored

	case *KillMouseFields:
	case *Mouse:
	case *TextWindow:
	case *EraseWindow:
	case *Query:
	// Text window commands. This renderer draws graphics only: there is no text
	// cursor for these to move, and no text window contents for them to scroll
	// or erase.
	case *GotoXY:
	case *Home:
	case *EraseEOL:
	case *CopyRegion:
	// Commands that need something outside the file, which a renderer handed a
	// single io.Reader does not have. Registered so they parse and are skipped
	// rather than aborting the scene; see the doc comments in spec.go.
	case *WriteIcon:
	case *Define:
	case *FileQuery:
	case *ReadScene:
	default:
		return fmt.Errorf("unhandled command %#+v", cmd)
	}
	return nil
}

// loadIcon draws the icon named by a RIP_LOAD_ICON command, and captures it to
// the clipboard when the command asks for that.
//
// A missing or unreadable icon is logged and draws nothing. The spec says the
// terminal should put a box on screen saying the icon could not be loaded, but
// that box is a terminal's way of telling its user something is wrong, and this
// package has a log for that. Drawing nothing also keeps a scene that references
// icons we don't have identical to PabloDraw's rendering of it.
func (r *Renderer) loadIcon(cmd *LoadIcon) {
	if r.opts.iconFS == nil {
		slog.Warn("ripscrip: LoadIcon without an icon FS, drawing nothing",
			"filename", cmd.Filename, "hint", "pass WithIconFS to draw icons")
		return
	}
	name, err := resolveIcon(r.opts.iconFS, cmd.Filename)
	if err != nil {
		slog.Warn("ripscrip: LoadIcon could not find the icon", "filename", cmd.Filename, "error", err)
		return
	}
	data, err := fs.ReadFile(r.opts.iconFS, name)
	if err != nil {
		slog.Warn("ripscrip: LoadIcon could not read the icon", "filename", name, "error", err)
		return
	}
	icon, err := decodeIcon(data)
	if err != nil {
		slog.Warn("ripscrip: LoadIcon could not decode the icon", "filename", name, "error", err)
		return
	}
	r.gc.DrawImage(cmd.X, cmd.Y, icon, cmd.Mode)
	if cmd.Clipboard == 1 {
		r.clipboard = icon
	}
}

// resolveIcon maps an icon name from a RIP file to a name in fsys.
//
// Two things make this more than an fs.Open. The spec says the .ICN extension is
// appended when the name has none, so "button" and "button.icn" are the same
// icon. And the case in the file rarely matches the case on disk — RIP files were
// written on DOS, where it didn't matter, so a scene says "button.icn" while the
// icon that shipped with it is BUTTON.ICN. Opening by exact name would work on a
// case-insensitive filesystem and fail on Linux, which is the trap the fixture
// loading in the tests already guards against.
func resolveIcon(fsys fs.FS, name string) (string, error) {
	if name == "" {
		return "", errors.New("empty icon name")
	}
	// The spec: "must not contain any sub-directory or path information".
	if strings.ContainsAny(name, `/\:`) {
		return "", fmt.Errorf("icon name %q contains path information", name)
	}
	if filepath.Ext(name) == "" {
		name += ".icn"
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), name) {
			return e.Name(), nil
		}
	}
	return "", fs.ErrNotExist
}
