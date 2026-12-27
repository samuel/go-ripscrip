package ripscrip

import (
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"math"
	"slices"
	"sort"
)

type rasterContext struct {
	im            *image.Paletted
	w, h          int
	viewport      image.Rectangle
	curX, curY    int
	bgColor       byte
	fgColor       byte
	fillColor     byte
	lineWidth     int
	linePattern   uint16
	fillPattern   [8]uint8
	aspect        float64
	font          int
	textDirection TextDirection
	charSize      int
	writeMode     WriteMode
}

func newRasterContext(width, height int, aspect float64, palette color.Palette) *rasterContext {
	if aspect == 0 {
		aspect = defaultAspectRatio
	}
	if palette == nil {
		palette = append([]color.Color(nil), defaultPalette[:]...)
	}
	im := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	return &rasterContext{
		im:          im,
		w:           width,
		h:           height,
		viewport:    image.Rect(0, 0, width, height),
		fgColor:     7,
		bgColor:     0,
		fillColor:   15,
		lineWidth:   1,
		linePattern: linePatterns[0],
		// fillPatterns[0] fills with the background color, so a fill before any
		// RIP_FILL_STYLE draws nothing visible. That is deliberate, and not what
		// BGI does — PabloDraw's canvas defaults to solid. It is what the renderer
		// that produced the golden images does: switching this to solid changes
		// testdata/basic_pie.png, which draws a pie slice before setting a fill
		// style, and makes it stop matching. Three corpus files depend on it
		// (basic_pie, hello2, ukiyoe).
		fillPattern:   fillPatterns[0],
		aspect:        aspect,
		font:          defaultFont,
		textDirection: TextDirectionHorizontal,
		charSize:      defaultFontSize,
		writeMode:     WriteModeNormal,
	}
}

func (rc *rasterContext) BGColor() byte {
	return rc.bgColor
}

// Clear fills the whole canvas, ignoring the clipping rectangle. RIP_RESET_WINDOWS
// is defined as not using the viewport; RIP_ERASE_VIEW is, and uses ClearViewport.
func (rc *rasterContext) Clear(clr byte) {
	rc.clearRect(rc.bounds(), clr)
}

// ClearViewport fills the clipping rectangle only.
func (rc *rasterContext) ClearViewport(clr byte) {
	rc.clearRect(rc.clipRect(), clr)
}

// clearRect stores clr over r. It writes the pixel buffer directly rather than
// going through setPixel, so an erase isn't combined with the current write mode.
func (rc *rasterContext) clearRect(r image.Rectangle, clr byte) {
	r = r.Intersect(rc.bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := rc.im.Pix[y*rc.im.Stride+r.Min.X : y*rc.im.Stride+r.Max.X]
		for i := range row {
			row[i] = clr
		}
	}
}

// SetViewport sets the clipping rectangle, normalizing it and clamping it to the
// canvas. An empty rectangle disables drawing entirely, which is how RIPscrip's
// "viewport disabled" state is represented.
//
// The rectangle clips; it does not move the origin. See clipRect.
func (rc *rasterContext) SetViewport(viewport image.Rectangle) {
	v := viewport.Canon().Intersect(rc.bounds())
	if v.Empty() {
		if !viewport.Empty() {
			slog.Warn("ripscrip: viewport is outside the canvas, drawing disabled", "viewport", viewport)
		}
		v = image.Rectangle{}
	}
	rc.viewport = v
}

// viewportRect converts the inclusive corners of a RIP_VIEWPORT command to a
// half-open rectangle. Corners are normalized before the conversion: image.Rect
// canonicalizes after, which would shift an inverted rectangle by a pixel.
//
// The "all parameters zero means disabled" case must be handled by the caller;
// here it would produce a 1x1 rectangle at the origin.
func viewportRect(x0, y0, x1, y1 int) image.Rectangle {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	return image.Rect(x0, y0, x1+1, y1+1)
}

func (rc *rasterContext) Viewport() image.Rectangle {
	return rc.viewport
}

func (rc *rasterContext) SetPaletteColor(idx byte, col color.Color) {
	rc.im.Palette[idx] = col
}

func (rc *rasterContext) DrawBezier(points []Point, segments int) {
	// A cubic bezier needs all four control points, and at least one segment to
	// step through. Anything less would divide by zero below.
	if len(points) < 4 || segments < 1 {
		return
	}
	x1 := points[0].X
	y1 := points[0].Y
	v := 1
	for {
		x3 := 0.0
		y3 := 0.0
		br := float64(v) / float64(segments)
		for i := range 4 {
			ar := bezier(br, i)
			x3 += float64(points[i].X) * ar
			y3 += float64(points[i].Y) * ar
		}
		x2 := roundToInt(x3)
		y2 := roundToInt(y3)
		rc.DrawLine(x1, y1, x2, y2)
		x1 = x2
		y1 = y2
		v++
		if v >= segments {
			break
		}
	}
	rc.DrawLine(x1, y1, points[len(points)-1].X, points[len(points)-1].Y)
}

func bezier(v float64, n int) float64 {
	switch n {
	case 0:
		return math.Exp(3 * math.Log(1.0-v))
	case 1:
		return 3 * v * math.Exp(2*math.Log(1.0-v))
	case 2:
		return 3 * v * v * math.Exp(math.Log(1.0-v))
	case 3:
		return v * v * v
	}
	panic(fmt.Sprintf("invalid value to bezier n=%d", n))
}

// DrawPieSlice draws a circular pie slice, for RIP_PIE_SLICE. Circular means
// circular on screen, so the y radius carries the aspect correction, the same way
// DrawCircle relates to DrawEllipse.
func (rc *rasterContext) DrawPieSlice(cx, cy, startAngle, endAngle, radius int) {
	rc.pieSlice(cx, cy, startAngle, endAngle, radius, int(float64(radius)*rc.aspect))
}

// DrawOvalPieSlice draws an elliptical pie slice, for RIP_OVAL_PIE_SLICE. Both
// radii come from the command, with no aspect correction. The reference splits
// these the same way: PabloDraw's PieSlice calls BGI.PieSlice with one radius and
// its OvalPieSlice calls BGI.Sector with two.
func (rc *rasterContext) DrawOvalPieSlice(cx, cy, startAngle, endAngle, rx, ry int) {
	rc.pieSlice(cx, cy, startAngle, endAngle, rx, ry)
}

func (rc *rasterContext) pieSlice(cx, cy, startAngle, endAngle, rx, ry int) {
	center := Point{cx, cy}
	startPoint := center.Add(angleSize(startAngle, rx, ry))
	endPoint := center.Add(angleSize(endAngle, rx, ry))

	oldLineWidth := rc.lineWidth
	if rc.linePattern != linePatterns[0] {
		rc.lineWidth = 1
	}

	rows := rc.newScanRows()
	rc.scanEllipse(cx, cy, startAngle, endAngle, rx, ry, rows)
	scanLine(center, startPoint, rows, true)
	scanLine(center, endPoint, rows, true)

	if rc.fillPattern != fillPatterns[0] {
		rc.fillScan(rows)
	}
	if rc.linePattern == linePatterns[0] {
		rows = rc.newScanRows() // scan again to avoid the starting lines
		rc.scanEllipse(cx, cy, startAngle, endAngle, rx, ry, rows)
		rc.drawScan(rows)
	}
	rc.lineWidth = oldLineWidth

	rc.DrawLine(cx, cy, startPoint.X, startPoint.Y)
	rc.DrawLine(cx, cy, endPoint.X, endPoint.Y)
}

func (rc *rasterContext) DrawCircle(xc, yc, r int) {
	rc.DrawEllipse(xc, yc, r, int(float64(r)*rc.aspect))
}

// DrawArc draws a section of the circle DrawCircle would draw, so it applies
// the same aspect ratio correction to the y radius.
func (rc *rasterContext) DrawArc(xc, yc, r, startAngle, endAngle int) {
	rc.DrawEllipticalArc(xc, yc, r, int(float64(r)*rc.aspect), startAngle, endAngle)
}

func (rc *rasterContext) DrawEllipse(xc, yc, rx, ry int) {
	rc.DrawEllipticalArc(xc, yc, rx, ry, 0, 360)
}

// DrawEllipticalArc draws the section of an ellipse between two angles. A zero
// length arc, where the two angles are equal, plots the single point at that
// angle rather than nothing: the angle test in symmetryScan is inclusive at both
// ends, which is what BGI does and what real RIP files rely on.
func (rc *rasterContext) DrawEllipticalArc(x, y, rx, ry, startAngle, endAngle int) {
	rows := rc.newScanRows()
	if startAngle > endAngle {
		rc.scanEllipse(x, y, 0, endAngle, rx, ry, rows)
		rc.scanEllipse(x, y, startAngle, 360, rx, ry, rows)
	} else {
		rc.scanEllipse(x, y, startAngle, endAngle, rx, ry, rows)
	}
	rc.drawScan(rows)
}

func (rc *rasterContext) DrawFilledEllipse(xc, yc, rx, ry int) {
	rows := rc.newScanRows()
	rc.scanEllipse(xc, yc, 0, 360, rx, ry, rows)
	rc.fillScan(rows)
	rc.drawScan(rows)
}

func (rc *rasterContext) DrawImage(x0, y0 int, im *image.Paletted, mode WriteMode) {
	// Clip once, in absolute coordinates, then blit row by row. This doesn't go
	// through setPixel: the pre-clipped rectangle gives the same result and the
	// per-row loops are what make a blit cheap.
	src := im.Bounds()
	dst := image.Rect(x0, y0, x0+src.Dx(), y0+src.Dy()).Intersect(rc.clipRect())
	if dst.Empty() {
		return
	}
	// Source pixel that lands on dst.Min.
	sx := src.Min.X + dst.Min.X - x0
	sy := src.Min.Y + dst.Min.Y - y0

	if mode != WriteModeNormal && mode != WriteModeAND && mode != WriteModeNOT &&
		mode != WriteModeOR && mode != WriteModeXOR {
		slog.Warn("ripscrip: unsupported write mode for image, using normal", "mode", mode)
		mode = WriteModeNormal
	}
	for dy := range dst.Dy() {
		d := rc.im.Pix[(dst.Min.Y+dy)*rc.im.Stride+dst.Min.X:][:dst.Dx()]
		s := im.Pix[(sy+dy)*im.Stride+sx:][:dst.Dx()]
		switch mode {
		case WriteModeAND:
			for i := range d {
				d[i] &= s[i]
			}
		case WriteModeNOT:
			for i := range d {
				d[i] &= ^s[i]
			}
		case WriteModeOR:
			for i := range d {
				d[i] |= s[i]
			}
		case WriteModeXOR:
			for i := range d {
				d[i] ^= s[i]
			}
		default:
			copy(d, s)
		}
	}
}

func (rc *rasterContext) DrawLine(x1, y1, x2, y2 int) {
	lYDelta := y2 - y1
	if lYDelta < 0 {
		lYDelta = -lYDelta
	}
	lXDelta := x2 - x1
	if lXDelta < 0 {
		lXDelta = -lXDelta
	}
	// var drawUpdates = updates ?? new List<Rectangle>();

	var offset int
	switch {
	case lXDelta == 0:
		rc.fillY(x1, minInt(y1, y2), lYDelta+1, &offset)
	case lYDelta == 0:
		rc.fillX(y1, minInt(x1, x2), lXDelta+1, &offset)
	case lXDelta >= lYDelta:
		lAdvance := 1
		var pos Point
		var lStep int
		if y1 < y2 {
			pos = Point{X: x1, Y: y1}
			if x1 > x2 {
				lStep = -1
			} else {
				lStep = 1
			}
		} else {
			pos = Point{X: x2, Y: y2}
			if x2 > x1 {
				lStep = -1
			} else {
				lStep = 1
			}
		}

		lWholeStep := (lXDelta / lYDelta) * lStep
		lAdjUp := (lXDelta % lYDelta)
		lAdjDown := lYDelta * 2
		lError := lAdjUp - lAdjDown
		lAdjUp *= 2

		lStartLength := (lWholeStep / 2) + lStep
		lEndLength := lStartLength
		if (lAdjUp == 0) && ((lWholeStep & 0x01) == 0) {
			lStartLength -= lStep
		}

		if (lWholeStep & 0x01) != 0 {
			lError += lYDelta
		}

		rc.fillX(pos.Y, pos.X, lStartLength, &offset)
		pos.X += lStartLength
		pos.Y += lAdvance

		for lCount := 0; lCount < lYDelta-1; lCount++ {
			lRunLength := lWholeStep
			lError += lAdjUp
			if lError > 0 {
				lRunLength += lStep
				lError -= lAdjDown
			}
			rc.fillX(pos.Y, pos.X, lRunLength, &offset)
			pos.X += lRunLength
			pos.Y += lAdvance
		}
		rc.fillX(pos.Y, pos.X, lEndLength, &offset)
	case lXDelta < lYDelta:
		var pos Point
		var lAdvance int
		if y1 < y2 {
			pos = Point{X: x1, Y: y1}
			if x1 > x2 {
				lAdvance = -1
			} else {
				lAdvance = 1
			}
		} else {
			pos = Point{X: x2, Y: y2}
			if x2 > x1 {
				lAdvance = -1
			} else {
				lAdvance = 1
			}
		}

		lWholeStep := lYDelta / lXDelta
		lAdjUp := lYDelta % lXDelta
		lAdjDown := lXDelta * 2
		lError := lAdjUp - lAdjDown
		lAdjUp *= 2
		lStartLength := (lWholeStep / 2) + 1
		lEndLength := lStartLength
		if lAdjUp == 0 && (lWholeStep&0x01) == 0 {
			lStartLength--
		}
		if (lWholeStep & 0x01) != 0 {
			lError += lXDelta
		}

		rc.fillY(pos.X, pos.Y, lStartLength, &offset)
		pos.Y += lStartLength
		pos.X += lAdvance

		for lCount := 0; lCount < (lXDelta - 1); lCount++ {
			lRunLength := lWholeStep
			lError += lAdjUp
			if lError > 0 {
				lRunLength++
				lError -= lAdjDown
			}

			rc.fillY(pos.X, pos.Y, lRunLength, &offset)
			pos.Y += lRunLength
			pos.X += lAdvance
		}
		rc.fillY(pos.X, pos.Y, lEndLength, &offset)
	}
	// if (updates == null)
	//	UpdateRegion(drawUpdates);
}

// func (rc *rasterContext) DrawLine(x0, y0, x1, y1 int) {
//	if rc.lineWidth == 1 {
//		if x0 == x1 && y0 == y1 {
//			setPixel(rc.im, x0, y0, rc.fgColor)
//		} else if rc.linePattern == 0xffff {
//			drawLine(rc.im, x0, y0, x1, y1, rc.fgColor)
//		} else {
//			drawPatternedLine(rc.im, x0, y0, x1, y1, bitPattern(rc.linePattern, rc.fgColor, color.RGBA{}))
//		}
//	} else {
//		sideWidth := float64(rc.lineWidth) / 2
//		if x0 == x1 && y0 == y1 {
//			// TODO: what does lineWidth do here?
//			setPixel(rc.im, x0, y0, rc.fgColor)
//		} else if rc.linePattern == 0xffff {
//			drawVarThickLine(rc.im, x0, y0, x1, y1, fixedWidth(sideWidth), fixedWidth(sideWidth), rc.fgColor)
//		} else {
//			log.Printf("Pattern not supported for line thickness > 1")
//			drawVarThickLine(rc.im, x0, y0, x1, y1, fixedWidth(sideWidth), fixedWidth(sideWidth), rc.fgColor)
//		}
//	}
// }

func (rc *rasterContext) DrawFilledPolygon(points []Point) {
	if len(points) <= 1 {
		return
	}

	rows := rc.newScanRows()

	// No vertex culling here: a polygon can have vertices off canvas and still
	// be partly visible. setPixel clips per pixel.
	for i := 1; i < len(points); i++ {
		scanLines(i-1, i, rows, points, false)
	}
	scanLines(len(points)-1, 0, rows, points, false)

	if rc.fillPattern != fillPatterns[0] {
		for i, row := range rows {
			y := i - 1
			if len(row) != 0 {
				slices.Sort(row)
				on := false
				lastx := -1
				for _, curx := range row {
					if on {
						rc.DrawFilledRectangle(lastx, y, curx, y)
					}
					on = !on
					lastx = curx
				}
			}
		}
	}
	if rc.fgColor != 0 {
		rc.DrawPolygon(points, true)
	}
}

func (rc *rasterContext) fillX(y, startx, count int, offset *int) {
	starty := y - rc.lineWidth/2
	endy := starty + rc.lineWidth - 1
	endx := startx + count
	if count > 0 {
		endx--
	} else {
		endx++
		*offset -= count
	}

	starty, endy = rc.clipYSpan(starty, endy)

	inc := 1
	if count < 0 {
		inc = -1
	}
	if startx > endx {
		startx, endx = endx, startx
	}

	// The line pattern is anchored to the run, not to the part of it that
	// happens to be visible: it steps once per pixel of the whole run whether
	// that pixel is drawn or not. So walk the pattern over the full run and only
	// the drawing over the clipped span, otherwise a line that enters the clip
	// from the left picks up the phase of its first visible pixel, and every
	// later segment sharing this offset inherits the error.
	drawStart, drawEnd := rc.clipXSpan(startx, endx)
	pat := *offset + inc*(drawStart-startx)
	*offset += inc * (endx - startx + 1)

	for x := drawStart; x <= drawEnd; x++ {
		// if lineStyleBits[Math.Abs(offset % lineStyleBits.Length)] {
		if rc.linePattern>>(15-(pat&15))&1 != 0 {
			for cy := starty; cy <= endy; cy++ {
				rc.setPixel(x, cy, rc.fgColor)
			}
		}
		pat += inc
	}
	if count < 0 {
		*offset -= count
	}
}

func (rc *rasterContext) fillY(x, starty, count int, offset *int) {
	startx := x - rc.lineWidth/2
	endx := startx + rc.lineWidth - 1
	endy := starty + count
	if count > 0 {
		endy--
	} else {
		endy++
		*offset += count
	}

	startx, endx = rc.clipXSpan(startx, endx)

	if starty > endy {
		starty, endy = endy, starty
	}

	// See fillX: the pattern walks the whole run, the drawing only the visible
	// part of it.
	drawStart, drawEnd := rc.clipYSpan(starty, endy)
	pat := *offset + drawStart - starty
	*offset += endy - starty + 1

	for y := drawStart; y <= drawEnd; y++ {
		// if (lineStyleBits[Math.Abs(offset++ % lineStyleBits.Length)]) {
		if rc.linePattern>>(15-(pat&15))&1 != 0 {
			for cx := startx; cx <= endx; cx++ {
				rc.setPixel(cx, y, rc.fgColor)
			}
		}
		pat++
	}
	if count < 0 {
		*offset += count
	}
}

func (rc *rasterContext) DrawPolygon(points []Point, closed bool) {
	if len(points) == 0 {
		return
	}
	lastPoint := points[0]
	for _, p := range points[1:] {
		rc.DrawLine(lastPoint.X, lastPoint.Y, p.X, p.Y)
		lastPoint = p
	}
	if closed {
		rc.DrawLine(lastPoint.X, lastPoint.Y, points[0].X, points[0].Y)
	}
	// TODO: corners of lines shouldn't overlap as that will affect drawing modes like XOR
}

func (rc *rasterContext) DrawRectangle(x0, y0, x1, y1 int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	// TODO: clipping for optimization
	// TODO: optimize for lines
	// Drawn as four lines so the line pattern and thickness apply, which the
	// spec marks RIP_RECTANGLE as using.
	// TODO: corners of lines shouldn't overlap as that will affect drawing modes like XOR
	rc.DrawLine(x0, y0, x1, y0)
	rc.DrawLine(x1, y0, x1, y1)
	rc.DrawLine(x1, y1, x0, y1)
	rc.DrawLine(x0, y1, x0, y0)
}

// DrawFilledRectangle fills a rectangle with the current fill pattern. Every other
// fill is drawn through it. It ignores the write mode, as PabloDraw does. Only the
// outline of a filled shape uses it.
func (rc *rasterContext) DrawFilledRectangle(x0, y0, x1, y1 int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}

	// Both pattern indices below are pure functions of the absolute coordinate, so
	// starting at the clipped edge picks the same bits.
	x0, x1 = rc.clipXSpan(x0, x1)
	y0, y1 = rc.clipYSpan(y0, y1)
	if x0 > x1 {
		return
	}

	for y := y0; y <= y1; y++ {
		row := rc.im.Pix[y*rc.im.Stride+x0 : y*rc.im.Stride+x1+1]
		pat := rc.fillPattern[y&7]
		for i := range row {
			if pat&(128>>((x0+i)&7)) != 0 {
				row[i] = rc.fillColor
			} else {
				row[i] = rc.bgColor
			}
		}
	}
}

// func (rc *rasterContext) fillColorForXY(x, y int) byte {
// 	if (rc.fillPattern[y&7]>>(7-(x&7)))&1 == 0 {
// 		return rc.bgColor
// 	}
// 	return rc.fillColor
// }

//nolint:revive // currently a no-op so the arguments are not used
func (rc *rasterContext) DrawRoundedRectangle(x, y, width, height, r float64) {
	panic("TODO")
}

// DrawText draws at the current position, for RIP_TEXT. Stroke glyphs are drawn
// with the current line style: at thickness 3 the reference lays down 1336 ink
// pixels for the same string where a thin one lays 455, and a dashed style dashes
// the strokes. testdata/no-l.rip depends on it.
//
// Vertical text runs upward from the current position, where DrawTextXY places it
// below the given point.
func (rc *rasterContext) DrawText(s string) {
	rc.drawText(rc.curX, rc.curY, s, true)
}

// DrawTextXY draws at an explicit position, for RIP_TEXT_XY. Unlike DrawText
// this ignores the line style and always draws thin, solid glyphs. The asymmetry
// is PabloDraw's, measured with the same string drawn both ways under a thick
// line style, and it is load bearing: applying the line style here as well
// thickens the labels in sixteen corpus files that the reference draws thin.
func (rc *rasterContext) DrawTextXY(x, y int, s string) {
	if rc.textDirection == TextDirectionVertical {
		_, height := fonts[rc.font].TextSize(s, rc.charSize, true)
		y += height
	}
	rc.drawText(x, y, s, false)
}

// drawText renders s with the current font. useLineStyle selects whether the
// stroke fonts pick up the current line width and pattern; the bitmap font sets
// pixels directly and is unaffected either way.
//
// The current position is left at the end of the text, so that another RIP_TEXT
// continues it.
func (rc *rasterContext) drawText(x, y int, s string, useLineStyle bool) {
	if s == "" {
		return
	}
	oldLineWidth := rc.lineWidth
	oldLinePattern := rc.linePattern
	if !useLineStyle {
		rc.lineWidth = 1
		rc.linePattern = linePatterns[0]
	}

	font := fonts[rc.font]
	// Iterate bytes, not runes: RIP files hold raw CP437/CP737 text, so decoding
	// as UTF-8 would turn every byte >= 0x80 into utf8.RuneError.
	for i := range len(s) {
		width := font.DrawCharacter(rc, s[i], x, y, rc.charSize, rc.textDirection == TextDirectionVertical)
		if rc.textDirection == TextDirectionHorizontal {
			x += width
		} else {
			y -= width
		}
	}

	rc.lineWidth = oldLineWidth
	rc.linePattern = oldLinePattern
	// Drawing stroke glyphs moved the position to the end of the last stroke.
	rc.curX = x
	rc.curY = y
}

func (rc *rasterContext) MoveTo(x, y int) {
	rc.curX = x
	rc.curY = y
}

func (rc *rasterContext) LineTo(x, y int) {
	rc.DrawLine(rc.curX, rc.curY, x, y)
	rc.curX = x
	rc.curY = y
}

type lineInfo struct {
	x1, x2, y int
}

type fillLineInfo struct {
	lineInfo
	dir int
}

func (rc *rasterContext) Flood(x, y int, border byte) {
	// Indexed by absolute y. The clip rectangle is contained in the canvas, so
	// every row a fill can reach is in range.
	fillLines := make([][]lineInfo, rc.h)
	var pointStack []fillLineInfo

	clip := rc.clipRect()
	if !rc.inClip(x, y) {
		return
	}

	if rc.getPixel(x, y) != border {
		li, found := rc.findLine(x, y, border)
		if found {
			fillLines[li.y] = append(fillLines[li.y], li)
			pointStack = append(pointStack, fillLineInfo{lineInfo: li, dir: 1})
			pointStack = append(pointStack, fillLineInfo{lineInfo: li, dir: -1})
			for len(pointStack) > 0 {
				fli := pointStack[len(pointStack)-1]
				pointStack = pointStack[:len(pointStack)-1]

				cury := fli.y + fli.dir
				if cury >= clip.Min.Y && cury < clip.Max.Y {
					for cx := fli.x1; cx <= fli.x2; cx++ {
						if rc.getPixel(cx, cury) == border {
							// it's a border color, so don't scan any more this direction
							continue
						}
						if alreadyDrawn(fillLines, cx, cury) {
							continue // already been here
						}
						li, found = rc.findLine(cx, cury, border) // find the borders on this line
						if found {
							fillLines[li.y] = append(fillLines[li.y], li)
							cx = li.x2
							pointStack = append(pointStack, fillLineInfo{lineInfo: li, dir: fli.dir})
							if rc.fillColor != 0 {
								// bgi doesn't go backwards when filling black!  why?  dunno.  it just does.
								// if we go out of current line's bounds, check the opposite dir for those
								if li.x2 > fli.x2 {
									pointStack = append(pointStack, fillLineInfo{lineInfo: lineInfo{y: li.y, x1: fli.x2 + 1, x2: li.x2}, dir: -fli.dir})
								}
								if li.x1 < fli.x1 {
									pointStack = append(pointStack, fillLineInfo{lineInfo: lineInfo{y: li.y, x1: li.x1, x2: fli.x1 - 1}, dir: -fli.dir})
								}
							}
						}
					}
				}
			}
		}
	}

	for _, line := range fillLines {
		for _, cli := range line {
			rc.DrawFilledRectangle(cli.x1, cli.y, cli.x2, cli.y)
		}
	}
}

func alreadyDrawn(fillLines [][]lineInfo, x, y int) bool {
	for _, li := range fillLines[y] {
		if y == li.y && x >= li.x1 && x <= li.x2 {
			return true
		}
	}
	return false
}

func (rc *rasterContext) findLine(x, y int, border byte) (lineInfo, bool) {
	// The scan stops at the clip border: nothing outside it can be painted, so
	// the border of the clipping rectangle is the edge of the fillable region.
	clip := rc.clipRect()

	// find end pixel
	endx := clip.Max.X - 1
	for xi := x; xi < clip.Max.X; xi++ {
		if rc.getPixel(xi, y) == border {
			endx = xi - 1
			break
		}
	}

	// find beginning pixel
	startx := clip.Min.X
	for xi := x - 1; xi >= clip.Min.X; xi-- {
		if rc.getPixel(xi, y) == border {
			startx = xi + 1
			break
		}
	}

	// a weird condition for solid fills and the sides of the screen
	if (startx == clip.Min.X || endx == clip.Max.X-1) && (endx == startx) {
		return lineInfo{}, false
	}

	return lineInfo{y: y, x1: startx, x2: endx}, true
}

func (rc *rasterContext) GetImage(x0, y0, x1, y1 int) *image.Paletted {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	im := image.NewPaletted(image.Rect(0, 0, x1-x0+1, y1-y0+1), append([]color.Color(nil), rc.im.Palette...))
	// The captured region keeps its requested size so a later blit lines up;
	// only the reads are bounded. Anything outside stays color 0, which is what
	// reading past the canvas used to yield.
	//
	// Copy the palette indices, not the colors. Going through color.Color would
	// send each pixel through Palette.Index, which returns the *first* index
	// holding that color — so a palette with two slots set to the same RGB, which
	// RIP files do produce, silently rewrites one index to the other. That is
	// invisible on screen and fatal later: RIP_FILL takes a border color by index,
	// so a boundary pasted back under the wrong index stops stopping the fill.
	clip := rc.clipRect()
	for y := maxInt(y0, clip.Min.Y); y <= minInt(y1, clip.Max.Y-1); y++ {
		for x := maxInt(x0, clip.Min.X); x <= minInt(x1, clip.Max.X-1); x++ {
			im.SetColorIndex(x-x0, y-y0, rc.im.ColorIndexAt(x, y))
		}
	}
	return im
}

func (rc *rasterContext) Image() *image.Paletted {
	return rc.im
}

func (rc *rasterContext) SetFillColor(c byte) {
	rc.fillColor = c
}

func (rc *rasterContext) SetFillPattern(pattern [8]uint8) {
	rc.fillPattern = pattern
}

func (rc *rasterContext) SetFGColor(c byte) {
	rc.fgColor = c
}

func (rc *rasterContext) SetBGColor(c byte) {
	rc.bgColor = c
}

func (rc *rasterContext) SetLinePattern(p uint16) {
	rc.linePattern = p
}

// SetLineWidth sets the line thickness. The spec only defines 1 (normal) and 3
// (thick); anything below 1 would draw nothing at all, so it's treated as 1 the
// way BGI does.
func (rc *rasterContext) SetLineWidth(w int) {
	if w < 1 {
		slog.Warn("ripscrip: line width below 1, using 1", "width", w)
		w = 1
	}
	rc.lineWidth = w
}

func (rc *rasterContext) SetTextStyle(font int, direction TextDirection, size int) {
	rc.font = clampIndex("font", font, len(fonts))
	// Any direction other than horizontal is vertical, as in PabloDraw.
	if direction != TextDirectionHorizontal {
		direction = TextDirectionVertical
	}
	rc.textDirection = direction
	rc.charSize = max(1, min(10, size))
}

// SetWriteMode sets how lines, curves, pixels and text combine with the canvas.
// RIP_WRITE_MODE only defines normal and XOR, so any other mode is normal.
func (rc *rasterContext) SetWriteMode(mode WriteMode) {
	if mode != WriteModeNormal && mode != WriteModeXOR {
		slog.Warn("ripscrip: unsupported write mode, using normal", "mode", mode)
		mode = WriteModeNormal
	}
	rc.writeMode = mode
}

func (rc *rasterContext) SetPixel(x, y int) {
	rc.setPixel(x, y, rc.fgColor)
}

// setPixel plots a pixel using the current write mode. Fills don't use the write
// mode and store their pixels directly.
func (rc *rasterContext) setPixel(x, y int, c byte) {
	if !rc.inClip(x, y) {
		return
	}
	if rc.writeMode == WriteModeXOR {
		rc.im.Pix[y*rc.im.Stride+x] ^= c
	} else {
		rc.im.Pix[y*rc.im.Stride+x] = c
	}
}

func (rc *rasterContext) getPixel(x, y int) byte {
	if x >= 0 && x < rc.w && y >= 0 && y < rc.h {
		return rc.im.Pix[y*rc.im.Stride+x]
	}
	return 0
}

// clipRect returns the rectangle all drawing is clipped to, in absolute canvas
// coordinates. It is canonical and contained in bounds(), and may be empty, in
// which case nothing draws.
//
// Note this is a clipping rectangle only. Unlike BGI's setviewport(), RIPscrip's
// graphics window does not move the coordinate origin: a shape crossing the
// border is truncated, never shifted.
func (rc *rasterContext) clipRect() image.Rectangle {
	return rc.viewport
}

// bounds returns the full canvas rectangle. It is for sizing allocations; use
// clipRect to decide what may be drawn.
func (rc *rasterContext) bounds() image.Rectangle {
	return rc.im.Bounds()
}

// inClip reports whether the pixel at (x,y) is inside the clipping rectangle.
func (rc *rasterContext) inClip(x, y int) bool {
	return image.Pt(x, y).In(rc.clipRect())
}

// clipXSpan clamps the inclusive span [x0,x1] to the clipping rectangle. The
// result is empty (lo > hi) when the span lies outside.
func (rc *rasterContext) clipXSpan(x0, x1 int) (lo, hi int) {
	clip := rc.clipRect()
	return maxInt(x0, clip.Min.X), minInt(x1, clip.Max.X-1)
}

// clipYSpan is clipXSpan for the y axis.
func (rc *rasterContext) clipYSpan(y0, y1 int) (lo, hi int) {
	clip := rc.clipRect()
	return maxInt(y0, clip.Min.Y), minInt(y1, clip.Max.Y-1)
}

func scanLines(startIndex, endIndex int, rows [][]int, points []Point, full bool) {
	scanLine(points[startIndex], points[endIndex], rows, full)
}

func scanLine(start, end Point, rows [][]int, full bool) {
	ydelta := absInt(end.Y - start.Y)

	if full || start.Y < end.Y {
		addScanRow(rows, start.X, start.Y)
	}
	if ydelta > 0 {
		xdelta := end.X - start.X
		if start.Y > end.Y {
			xdelta = start.X - end.X
		}
		minX := start.X
		if start.Y > end.Y {
			minX = end.X
		}
		posY := minInt(start.Y, end.Y)

		posY++
		for count := 1; count < ydelta; count++ {
			posX := (xdelta * count / ydelta) + minX

			if posY >= 0 && posY < len(rows) {
				addScanRow(rows, posX, posY)
			}
			posY++
		}
	}
	if full || end.Y < start.Y {
		addScanRow(rows, end.X, end.Y)
	}
}

func (rc *rasterContext) fillScan(rows [][]int) {
	for y := 0; y < len(rows)-2; y++ {
		row := rows[y+1]
		if len(row) != 0 {
			sort.Ints(row)
			rc.DrawFilledRectangle(row[0], y, row[len(row)-1], y)
		}
	}
}

// drawScan plots the recorded points. The scan converters record some points more
// than once, and plotting those twice would erase them in XOR mode.
func (rc *rasterContext) drawScan(rows [][]int) {
	for i, row := range rows {
		slices.Sort(row)
		for _, x := range slices.Compact(row) {
			rc.SetPixel(x, i-1)
		}
	}
}

func (rc *rasterContext) scanEllipse(x, y, startAngle, endAngle, radiusx, radiusy int, rows [][]int) {
	// check if valid angles
	if startAngle > endAngle {
		startAngle, endAngle = endAngle, startAngle
	}

	radiusx = maxInt(1, radiusx)
	radiusy = maxInt(1, radiusy)

	diameterx := radiusx * 2
	diametery := radiusy * 2
	b1 := diametery & 1
	stopx := 4 * (1 - diameterx) * diametery * diametery
	stopy := 4 * (b1 + 1) * diameterx * diameterx // error increment
	er := stopx + stopy + b1*diameterx*diameterx  // error of 1 step

	xoffset := radiusx
	yoffset := 0
	incx := 8 * diameterx * diameterx
	incy := 8 * diametery * diametery

	aspect := float64(radiusx) / float64(radiusy)

	// calculate horizontal fill angle
	var horizontalAngle float64
	if radiusx < radiusy {
		horizontalAngle = 90.0 - (45.0 * aspect)
	} else {
		horizontalAngle = 45.0 / aspect
	}

	for {
		e2 := 2 * er
		var angle = math.Atan(float64(yoffset)*aspect/float64(xoffset)) * rad2deg

		rc.symmetryScan(x, y, startAngle, endAngle, xoffset, yoffset, roundToInt(angle), angle <= horizontalAngle, rows)
		if math.Abs(angle-horizontalAngle) < 1 {
			rc.symmetryScan(x, y, startAngle, endAngle, xoffset, yoffset, roundToInt(angle), !(angle <= horizontalAngle), rows)
		}

		if e2 <= stopy {
			yoffset++
			// er += stopy += incx;
			stopy += incx
			er += stopy
		}
		if e2 >= stopx {
			xoffset--
			// er += stopx += incy;
			stopx += incy
			er += stopx
		}
		if xoffset < 0 {
			break
		}
	}

	xoffset++
	for yoffset < radiusy {
		var angle = math.Atan(float64(yoffset)*aspect/float64(xoffset)) * rad2deg
		rc.symmetryScan(x, y, startAngle, endAngle, xoffset, yoffset, roundToInt(angle), angle <= horizontalAngle, rows)
		if angle == horizontalAngle {
			rc.symmetryScan(x, y, startAngle, endAngle, xoffset, yoffset, roundToInt(angle), !(angle <= horizontalAngle), rows)
		}
		yoffset++
	}
}

func inAngle(angle, startAngle, endAngle int) bool {
	return angle >= startAngle && angle <= endAngle
}

func (rc *rasterContext) symmetryScan(x, y, startAngle, endAngle, xoffset, yoffset, angle int, horizontal bool, rows [][]int) {
	if rc.lineWidth == 1 {
		if inAngle(angle, startAngle, endAngle) {
			addScanRow(rows, x+xoffset, y-yoffset)
		}
		if inAngle(180-angle, startAngle, endAngle) {
			addScanRow(rows, x-xoffset, y-yoffset)
		}
		if inAngle(180+angle, startAngle, endAngle) {
			addScanRow(rows, x-xoffset, y+yoffset)
		}
		if inAngle(360-angle, startAngle, endAngle) {
			addScanRow(rows, x+xoffset, y+yoffset)
		}
	} else {
		offset := rc.lineWidth / 2
		if horizontal {
			if inAngle(angle, startAngle, endAngle) {
				addScanHorizontal(rows, x+xoffset-offset, y-yoffset, rc.lineWidth)
			}
			if inAngle(180-angle, startAngle, endAngle) {
				addScanHorizontal(rows, x-xoffset-offset, y-yoffset, rc.lineWidth)
			}
			if inAngle(180+angle, startAngle, endAngle) {
				addScanHorizontal(rows, x-xoffset-offset, y+yoffset, rc.lineWidth)
			}
			if inAngle(360-angle, startAngle, endAngle) {
				addScanHorizontal(rows, x+xoffset-offset, y+yoffset, rc.lineWidth)
			}
		} else {
			if inAngle(angle, startAngle, endAngle) {
				addScanVertical(rows, x+xoffset, y-yoffset-offset, rc.lineWidth)
			}
			if inAngle(180-angle, startAngle, endAngle) {
				addScanVertical(rows, x-xoffset, y-yoffset-offset, rc.lineWidth)
			}
			if inAngle(180+angle, startAngle, endAngle) {
				addScanVertical(rows, x-xoffset, y+yoffset-offset, rc.lineWidth)
			}
			if inAngle(360-angle, startAngle, endAngle) {
				addScanVertical(rows, x+xoffset, y+yoffset-offset, rc.lineWidth)
			}
		}
	}
}

func addScanVertical(rows [][]int, x, y, count int) {
	for i := range count {
		addScanRow(rows, x, y+i)
	}
}

func addScanHorizontal(rows [][]int, x, y, count int) {
	for i := range count {
		addScanRow(rows, x+i, y)
	}
}

// addScanRow records an x crossing for row y. Index i holds the crossings for
// y == i-1, so a shape may overhang the canvas by one row on each side.
func addScanRow(rows [][]int, x, y int) {
	i := y + 1
	if i < 0 || i >= len(rows) {
		return
	}
	rows[i] = append(rows[i], x)
}

// newScanRows allocates the per-row buckets used by the scan converters: one row
// of slack above the canvas and one below, which drawScan then discards. The two
// slack rows pair with the -2 in fillScan, which would otherwise drop the last
// canvas row.
func (rc *rasterContext) newScanRows() [][]int {
	return make([][]int, rc.h+2)
}

func angleSize(angle, rx, ry int) Point {
	return Point{roundToInt(math.Cos(float64(angle)*deg2rad) * float64(rx)),
		-roundToInt(math.Sin(float64(angle)*deg2rad) * float64(ry))}
}
