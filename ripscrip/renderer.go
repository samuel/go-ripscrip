package ripscrip

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"math/bits"
)

// ErrNoMore is returned when executing a "No More" command.
var ErrNoMore = errors.New("ripscrip: no more")

type Renderer struct {
	// p    *Parser
	gc GraphicsContext
	// done bool
	clipboard *image.Paletted
}

func NewRenderer() *Renderer {
	ren := &Renderer{}
	ren.reset()
	return ren
}

func Render(r io.Reader) (*image.Paletted, error) {
	return NewRenderer().RenderAll(NewParser(r))
}

func (r *Renderer) Image() *image.Paletted {
	return r.gc.Image()
}

func (r *Renderer) RenderAll(p *Parser) (*image.Paletted, error) {
	for {
		if !p.Next() {
			return r.gc.Image(), nil
		}
		cmd, err := p.Command()
		if err != nil {
			return nil, err
		}
		if err := r.ExecuteCommand(cmd); errors.Is(err, ErrNoMore) {
			return r.gc.Image(), nil
		} else if err != nil {
			return nil, err
		}
	}
}

func (r *Renderer) reset() {
	// TODO: noop if no drawing since last reset
	r.clipboard = nil
	r.gc = newRasterContext(EGAWidth, EGAHeight, 0, append([]color.Color(nil), defaultPalette[:]...))
}

func (r *Renderer) ExecuteCommand(cmd Command) error {
	switch cmd := cmd.(type) {
	case *NoMore:
		return ErrNoMore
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
		r.reset()
	case *Viewport:
		// TODO: validate viewport handling. Though really it's not used much for normal vector graphics use.
		// r.gc.SetViewport(image.Rect(cmd.X0, cmd.Y0, cmd.X1+1, cmd.Y1+1))
	case *SetPalette:
		for i, p := range cmd.Palette {
			if p < 0 || p >= len(ega64ColorPalette) {
				return fmt.Errorf("palette entry %d color %d out of range of EGA palette %d", i, p, len(ega64ColorPalette))
			}
			r.gc.SetPaletteColor(byte(i), ega64ColorPalette[p])
		}
	case *OnePalette:
		if cmd.Color < 0 || cmd.Color >= 16 {
			return fmt.Errorf("color %d out of range of palette %d", cmd.Color, 16)
		}
		if cmd.Value < 0 || cmd.Value >= len(ega64ColorPalette) {
			return fmt.Errorf("palette color %d out of range of EGA palette %d", cmd.Value, len(ega64ColorPalette))
		}
		r.gc.SetPaletteColor(byte(cmd.Color), ega64ColorPalette[cmd.Value])
	case *SetWriteMode:
		r.gc.SetWriteMode(cmd.Mode)
	case *Color:
		if cmd.Color >= 16 {
			return fmt.Errorf("color %d out of range of palette %d", cmd.Color, 16)
		}
		r.gc.SetFGColor(byte(cmd.Color))
	case *FillStyle:
		if cmd.Pattern < len(fillPatterns) {
			r.gc.SetFillPattern(fillPatterns[cmd.Pattern])
		} else {
			log.Printf("Unsupported fill pattern %d", cmd.Pattern)
			r.gc.SetFillPattern(fillPatterns[1])
		}
		r.gc.SetFillColor(byte(cmd.Color))
	case *FillPattern:
		r.gc.SetFillPattern(cmd.Pattern)
		r.gc.SetFillColor(byte(cmd.Color))
	case *LineStyle:
		// TODO: cmd.OffDraw -- though it's not supported by PabloDraw so maybe should be optional
		switch {
		case cmd.Style < 4:
			r.gc.SetLinePattern(linePatterns[cmd.Style])
		case cmd.Style == 4:
			// TODO: PabloDraw reverses the bits and swap the bytes so we do here as well. Make this configurable since this seems to be against spec.
			r.gc.SetLinePattern(bits.ReverseBytes16(bits.Reverse16(uint16(cmd.UserPat))))
		default:
			log.Printf("Unsupported line style %d", cmd.Style)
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
		r.gc.Clear(r.gc.BGColor())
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
		r.gc.Flood(cmd.X, cmd.Y, byte(cmd.Border))
	case *FilledOval:
		r.gc.DrawFilledEllipse(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius)
	case *FilledPolygon:
		r.gc.DrawFilledPolygon(cmd.Points)
	case *Move:
		r.gc.MoveTo(cmd.X, cmd.Y)
	case *Line:
		r.gc.DrawLine(cmd.X0, cmd.Y0, cmd.X1, cmd.Y1)
	case *Arc:
		r.gc.DrawEllipticalArc(cmd.XCenter, cmd.YCenter, cmd.Radius, cmd.Radius /* TODO *aspect */, cmd.StartAngle, cmd.EndAngle)
	case *Oval:
		switch {
		case cmd.StartAngle == cmd.EndAngle:
			// Draw nothing
		case cmd.XRadius == cmd.YRadius%360:
			r.gc.DrawEllipse(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius)
		default:
			r.gc.DrawEllipticalArc(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius, cmd.StartAngle, cmd.EndAngle)
		}
	case *OvalArc:
		switch {
		case cmd.StartAngle == cmd.EndAngle:
			// Draw nothing
		case cmd.XRadius == cmd.YRadius%360:
			r.gc.DrawEllipse(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius)
		default:
			r.gc.DrawEllipticalArc(cmd.XCenter, cmd.YCenter, cmd.XRadius, cmd.YRadius, cmd.StartAngle, cmd.EndAngle)
		}
	case *PieSlice:
		r.gc.DrawPieSlice(cmd.X, cmd.Y, cmd.StartAngle, cmd.EndAngle, cmd.Radius)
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
			log.Printf("PutImage with empty clipboard")
		} else {
			r.gc.DrawImage(cmd.X, cmd.Y, r.clipboard, cmd.Mode)
		}

	// Buttons

	case *ButtonStyle:
	case *Button:

	// Ignored

	case *KillMouseFields:
	case *Mouse:
	case *TextWindow:
	case *EraseWindow:
	case *Query:
	default:
		return fmt.Errorf("unhandled command %#+v", cmd)
	}
	return nil
}
