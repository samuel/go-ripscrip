package ripscrip

import (
	"fmt"
	"image"
	"image/color"
	_ "image/gif"  // register GIF image decoder
	_ "image/jpeg" // register JPEG image decoder
	_ "image/png"  // register PNG image decoder

	_ "golang.org/x/image/bmp" // register BMP image decoder
)

const (
	EGAWidth  = 640
	EGAHeight = 350
)

const (
	defaultAspectRatio = 350.0 / 480.0 * 1.06 // 0.772; //7.0/9.0; //350.0 / 480.0 * 1.066666;
	defaultFont        = 2
	defaultFontSize    = 4
)

type TextDirection int

const (
	TextDirectionHorizontal TextDirection = 0
	TextDirectionVertical   TextDirection = 1
)

// FontNotFoundError is returned when a font family is not found.
type FontNotFoundError struct {
	Family string
}

func (e FontNotFoundError) Error() string {
	return fmt.Sprintf("font family %q not found", e.Family)
}

type GraphicsContext interface {
	BGColor() byte
	Clear(color byte)
	ClearViewport(color byte)
	DrawArc(x, y, r, angle1, angle2 int)
	DrawBezier(points []Point, cnt int)
	DrawCircle(x, y, r int)
	DrawEllipse(xCenter, yCenter, xRadius, yRadius int)
	DrawEllipticalArc(x, y, rx, ry, angle1, angle2 int)
	DrawFilledEllipse(xCenter, yCenter, xRadius, yRadius int)
	DrawFilledPolygon(points []Point)
	DrawFilledRectangle(x0, y0, x1, y1 int)
	DrawImage(x, y int, im *image.Paletted, writeMode WriteMode)
	DrawLine(x1, y1, x2, y2 int)
	DrawPieSlice(x, y, startAngle, endAngle, radius int)
	DrawPolygon(points []Point, closed bool)
	DrawRectangle(x0, y0, x1, y1 int)
	DrawRoundedRectangle(x, y, width, height, r float64)
	DrawText(s string)
	DrawTextXY(x, y int, s string)
	MoveTo(x, y int)
	LineTo(x, y int)
	Flood(x, y int, border byte)
	GetImage(x0, y0, x1, y1 int) *image.Paletted
	Image() *image.Paletted
	SetFGColor(c byte)
	SetBGColor(c byte)
	SetFillColor(c byte)
	SetFillPattern(pattern [8]uint8)
	SetLinePattern(pattern uint16)
	SetLineWidth(w int)
	SetPaletteColor(idx byte, col color.Color)
	SetPixel(x, y int)
	SetTextStyle(font int, direction TextDirection, size int)
	SetViewport(viewport image.Rectangle)
	SetWriteMode(mode WriteMode)
	Viewport() image.Rectangle
}
