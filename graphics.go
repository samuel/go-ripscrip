package ripscrip

import (
	"image"
	"image/color"
)

const (
	EGAWidth  = 640
	EGAHeight = 350
)

const (
	// A circle is aspectHeight high for a width of aspectWidth. This is 6% higher than
	// what is round on a 4:3 screen, to match PabloDraw.
	aspectWidth, aspectHeight = 480, 371
	defaultAspectRatio        = float64(aspectHeight) / aspectWidth
	defaultFont               = 2
	defaultFontSize           = 4
)

type TextDirection int

const (
	TextDirectionHorizontal TextDirection = 0
	TextDirectionVertical   TextDirection = 1
)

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
	DrawOvalPieSlice(x, y, startAngle, endAngle, rx, ry int)
	DrawPolygon(points []Point, closed bool)
	DrawRectangle(x0, y0, x1, y1 int)
	DrawText(s string)
	DrawTextXY(x, y int, s string)
	MoveTo(x, y int)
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
