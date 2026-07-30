package ripscrip

import (
	"image"
	"slices"
	"strings"
	"testing"
)

// clipTestRect is the sub-rectangle used by the clipping tests. Shapes below are
// drawn to straddle all four of its edges.
var clipTestRect = image.Rect(100, 80, 300, 200)

// newClipContext returns a context clipped to clipTestRect, with a solid fill so
// filled primitives actually draw (the default pattern fills with the background).
func newClipContext() *rasterContext {
	rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
	rc.SetViewport(clipTestRect)
	rc.SetFGColor(15)
	rc.SetFillColor(2)
	rc.SetFillPattern(fillPatterns[1])
	return rc
}

// assertClipped runs draw and checks that it changed pixels only inside the clip
// rectangle, and that it changed at least one (so a test can't pass by drawing
// nothing at all).
func assertClipped(t *testing.T, rc *rasterContext, draw func()) {
	t.Helper()
	before := append([]byte(nil), rc.Image().Pix...)
	draw()
	after := rc.Image().Pix
	clip := rc.clipRect()
	var inside, outside int
	var firstOut image.Point
	for i := range after {
		if after[i] == before[i] {
			continue
		}
		p := image.Pt(i%rc.im.Stride, i/rc.im.Stride)
		if p.In(clip) {
			inside++
		} else {
			if outside == 0 {
				firstOut = p
			}
			outside++
		}
	}
	if outside != 0 {
		t.Errorf("drew %d pixels outside the clip rectangle %v, first at %v", outside, clip, firstOut)
	}
	if inside == 0 {
		t.Error("drew nothing inside the clip rectangle, so this proves nothing")
	}
}

// assertSameInside checks that clipping only removes: drawing the same thing on a
// full-canvas context and on a clipped one must agree everywhere inside the clip.
func assertSameInside(t *testing.T, draw func(*rasterContext)) {
	t.Helper()
	full := newRasterContext(EGAWidth, EGAHeight, 0, nil)
	full.SetFGColor(15)
	full.SetFillColor(2)
	full.SetFillPattern(fillPatterns[1])
	clipped := newClipContext()
	draw(full)
	draw(clipped)

	clip := clipped.clipRect()
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			i := y*full.im.Stride + x
			if full.Image().Pix[i] != clipped.Image().Pix[i] {
				t.Fatalf("pixel %d,%d differs inside the clip: unclipped %d, clipped %d",
					x, y, full.Image().Pix[i], clipped.Image().Pix[i])
			}
		}
	}
}

// TestClipPrimitives checks that no drawing primitive escapes the clip rectangle.
// A new primitive that forgets to clip fails here without anyone adding a test.
func TestClipPrimitives(t *testing.T) {
	tests := []struct {
		name string
		draw func(*rasterContext)
	}{
		{"SetPixel", func(rc *rasterContext) {
			for x := 90; x < 310; x++ {
				rc.SetPixel(x, 100)
			}
		}},
		{"DrawLine horizontal", func(rc *rasterContext) { rc.DrawLine(0, 120, 639, 120) }},
		{"DrawLine vertical", func(rc *rasterContext) { rc.DrawLine(150, 0, 150, 349) }},
		{"DrawLine diagonal", func(rc *rasterContext) { rc.DrawLine(0, 0, 639, 349) }},
		{"DrawLine thick", func(rc *rasterContext) {
			rc.SetLineWidth(3)
			rc.DrawLine(0, 81, 639, 81)
		}},
		// Patterned lines entering the clip from the left and from the top: the
		// pattern must keep the phase it would have had unclipped.
		{"DrawLine dotted horizontal", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[1])
			rc.DrawLine(0, 120, 639, 120)
		}},
		{"DrawLine dotted vertical", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[1])
			rc.DrawLine(150, 0, 150, 349)
		}},
		{"DrawLine dotted reversed", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[1])
			rc.DrawLine(639, 120, 0, 120)
		}},
		{"DrawLine dashed diagonal", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[3])
			rc.DrawLine(0, 0, 639, 349)
		}},
		{"DrawPolygon dotted", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[1])
			rc.DrawPolygon([]Point{{X: 50, Y: 50}, {X: 400, Y: 60}, {X: 200, Y: 340}}, true)
		}},
		{"DrawRectangle dotted", func(rc *rasterContext) {
			rc.SetLinePattern(linePatterns[1])
			rc.DrawRectangle(150, 120, 400, 300)
		}},
		{"DrawRectangle", func(rc *rasterContext) { rc.DrawRectangle(150, 120, 400, 300) }},
		{"DrawFilledRectangle", func(rc *rasterContext) { rc.DrawFilledRectangle(50, 50, 400, 300) }},
		{"DrawFilledRectangle patterned", func(rc *rasterContext) {
			rc.SetFillPattern(fillPatterns[3])
			rc.DrawFilledRectangle(50, 50, 400, 300)
		}},
		{"DrawPolygon", func(rc *rasterContext) {
			rc.DrawPolygon([]Point{{X: 50, Y: 50}, {X: 400, Y: 60}, {X: 200, Y: 340}}, true)
		}},
		{"DrawFilledPolygon", func(rc *rasterContext) {
			rc.DrawFilledPolygon([]Point{{X: 50, Y: 50}, {X: 400, Y: 60}, {X: 200, Y: 340}})
		}},
		{"DrawEllipse", func(rc *rasterContext) { rc.DrawEllipse(100, 80, 80, 60) }},
		{"DrawCircle", func(rc *rasterContext) { rc.DrawCircle(100, 80, 80) }},
		{"DrawArc", func(rc *rasterContext) { rc.DrawArc(100, 80, 80, 0, 180) }},
		{"DrawEllipticalArc", func(rc *rasterContext) { rc.DrawEllipticalArc(100, 80, 80, 60, 0, 270) }},
		{"DrawFilledEllipse", func(rc *rasterContext) { rc.DrawFilledEllipse(200, 140, 250, 200) }},
		{"DrawPieSlice center outside", func(rc *rasterContext) { rc.DrawPieSlice(320, 340, 45, 180, 300) }},
		{"DrawTextXY bitmap font", func(rc *rasterContext) {
			rc.SetTextStyle(0, TextDirectionHorizontal, 1)
			rc.DrawTextXY(80, 76, strings.Repeat("W", 40))
		}},
		{"DrawTextXY stroke font", func(rc *rasterContext) {
			rc.SetTextStyle(2, TextDirectionHorizontal, 4)
			rc.DrawTextXY(80, 190, strings.Repeat("W", 40))
		}},
		{"DrawTextXY vertical", func(rc *rasterContext) {
			rc.SetTextStyle(0, TextDirectionVertical, 1)
			rc.DrawTextXY(150, 40, strings.Repeat("W", 10))
		}},
		{"Flood", func(rc *rasterContext) { rc.Flood(200, 140, 9) }},
		{"ClearViewport", func(rc *rasterContext) { rc.ClearViewport(7) }},
		{"DrawImage", func(rc *rasterContext) { rc.DrawImage(90, 70, testBlit(40, 40, 5), WriteModeNormal) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := newClipContext()
			assertClipped(t, rc, func() { tc.draw(rc) })
		})
		t.Run(tc.name+" same inside", func(t *testing.T) {
			if tc.name == "Flood" {
				// Flood is bounded by the clip, so an unclipped flood legitimately
				// reaches areas the clipped one can't. Covered by TestClipFlood.
				t.Skip("flood spread is clip dependent")
			}
			assertSameInside(t, tc.draw)
		})
	}
}

// testBlit builds a w*h image filled with color index c.
func testBlit(w, h int, c byte) *image.Paletted {
	im := image.NewPaletted(image.Rect(0, 0, w, h), defaultPalette[:])
	for i := range im.Pix {
		im.Pix[i] = c
	}
	return im
}

func TestClipFlood(t *testing.T) {
	t.Run("fills exactly the clip", func(t *testing.T) {
		rc := newClipContext()
		rc.Flood(200, 140, 9)
		clip := rc.clipRect()
		for y := range EGAHeight {
			for x := range EGAWidth {
				got := rc.Image().Pix[y*rc.im.Stride+x]
				want := byte(0)
				if image.Pt(x, y).In(clip) {
					want = 2
				}
				if got != want {
					t.Fatalf("pixel %d,%d = %d, expected %d", x, y, got, want)
				}
			}
		}
	})

	t.Run("seed outside the clip", func(t *testing.T) {
		rc := newClipContext()
		before := append([]byte(nil), rc.Image().Pix...)
		rc.Flood(10, 10, 9)
		for i, b := range rc.Image().Pix {
			if b != before[i] {
				t.Fatalf("flood seeded outside the clip changed pixel %d", i)
			}
		}
	})

	t.Run("does not leak through a gap outside the clip", func(t *testing.T) {
		// A border with an opening below the clip rectangle. The fill must stop at
		// the clip edge instead of escaping through the gap.
		rc := newClipContext()
		rc.SetViewport(rc.bounds())
		rc.SetFGColor(9)
		rc.DrawRectangle(100, 80, 299, 260) // extends below the clip rectangle
		rc.SetViewport(clipTestRect)
		rc.Flood(200, 140, 9)
		for y := 201; y < EGAHeight; y++ {
			for x := range EGAWidth {
				if rc.Image().Pix[y*rc.im.Stride+x] == 2 {
					t.Fatalf("fill leaked outside the clip at %d,%d", x, y)
				}
			}
		}
	})

	t.Run("single column hits the edge sentinel", func(t *testing.T) {
		// A one pixel wide fillable region flush against both edges is BGI's
		// "solid fill at the side of the screen" case, which draws nothing.
		rc := newClipContext()
		rc.SetViewport(image.Rect(150, 80, 151, 200))
		rc.Flood(150, 140, 9)
		for _, b := range rc.Image().Pix {
			if b != 0 {
				t.Fatal("expected the edge sentinel to suppress the fill")
			}
		}
	})

	t.Run("two columns fill normally", func(t *testing.T) {
		rc := newClipContext()
		rc.SetViewport(image.Rect(150, 80, 152, 200))
		rc.Flood(150, 140, 9)
		var n int
		for _, b := range rc.Image().Pix {
			if b != 0 {
				n++
			}
		}
		if want := 2 * 120; n != want {
			t.Errorf("filled %d px, expected %d", n, want)
		}
	})
}

func TestClipDrawImage(t *testing.T) {
	blit := testBlit(40, 40, 5)

	t.Run("negative destination", func(t *testing.T) {
		// Must clip rather than index backwards into the previous scanline.
		rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		rc.DrawImage(-10, -10, blit, WriteModeNormal)
		for y := range EGAHeight {
			for x := range EGAWidth {
				want := byte(0)
				if x < 30 && y < 30 {
					want = 5
				}
				if got := rc.Image().Pix[y*rc.im.Stride+x]; got != want {
					t.Fatalf("pixel %d,%d = %d, expected %d", x, y, got, want)
				}
			}
		}
	})

	t.Run("past the right and bottom edges", func(t *testing.T) {
		rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		rc.DrawImage(EGAWidth-10, EGAHeight-10, blit, WriteModeNormal)
		var n int
		for _, b := range rc.Image().Pix {
			if b != 0 {
				n++
			}
		}
		if n != 100 {
			t.Errorf("blit drew %d px, expected 100", n)
		}
	})

	t.Run("wholly outside", func(t *testing.T) {
		rc := newClipContext()
		rc.DrawImage(400, 250, blit, WriteModeNormal)
		for _, b := range rc.Image().Pix {
			if b != 0 {
				t.Fatal("blit outside the clip drew something")
			}
		}
	})

	t.Run("into an offset viewport", func(t *testing.T) {
		// Regression: the old bounds check compared against the viewport size as
		// if its origin were 0,0, so a blit into an offset viewport drew nothing.
		rc := newClipContext()
		rc.DrawImage(150, 100, blit, WriteModeNormal)
		var n int
		for _, b := range rc.Image().Pix {
			if b != 0 {
				n++
			}
		}
		if n != 40*40 {
			t.Errorf("blit into an offset viewport drew %d px, expected %d", n, 40*40)
		}
	})

	t.Run("write modes", func(t *testing.T) {
		// Base 3 over source 5, so every mode produces something other than 3.
		tests := []struct {
			mode WriteMode
			want byte
		}{
			{WriteModeNormal, 5},
			{WriteModeAND, 3 & 5},
			{WriteModeOR, 3 | 5},
			{WriteModeXOR, 3 ^ 5},
			{WriteModeNOT, 3 &^ 5},
		}
		for _, tc := range tests {
			rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
			rc.SetViewport(clipTestRect)
			rc.ClearViewport(3)
			rc.SetWriteMode(tc.mode)
			assertClipped(t, rc, func() { rc.DrawImage(90, 70, blit, tc.mode) })
			if got := rc.Image().Pix[85*rc.im.Stride+105]; got != tc.want {
				t.Errorf("write mode %v produced %d, expected %d", tc.mode, got, tc.want)
			}
		}
	})

	t.Run("unsupported write mode does not panic", func(t *testing.T) {
		rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		rc.DrawImage(10, 10, blit, WriteMode(200))
		if rc.Image().Pix[10*rc.im.Stride+10] != 5 {
			t.Error("expected an unsupported write mode to fall back to normal")
		}
	})
}

func TestClipGetImage(t *testing.T) {
	rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
	rc.SetFGColor(6)
	rc.SetPixel(0, 0)

	t.Run("region past the canvas", func(t *testing.T) {
		im := rc.GetImage(-5, -5, 5, 5)
		if got := im.Bounds(); got != image.Rect(0, 0, 11, 11) {
			t.Fatalf("bounds %v, expected an 11x11 region", got)
		}
		if got := im.Pix[5*im.Stride+5]; got != 6 {
			t.Errorf("pixel at the origin = %d, expected 6", got)
		}
		if got := im.Pix[0]; got != 0 {
			t.Errorf("pixel outside the canvas = %d, expected 0", got)
		}
	})

	t.Run("swapped corners", func(t *testing.T) {
		if got := rc.GetImage(5, 5, 0, 0).Bounds(); got != image.Rect(0, 0, 6, 6) {
			t.Errorf("bounds %v, expected a 6x6 region", got)
		}
	})

	t.Run("round trip through a clip", func(t *testing.T) {
		src := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		src.SetFillPattern(fillPatterns[1])
		src.SetFillColor(4)
		src.DrawFilledRectangle(0, 0, 19, 19)
		clip := src.GetImage(0, 0, 19, 19)

		dst := newClipContext()
		assertClipped(t, dst, func() { dst.DrawImage(90, 70, clip, WriteModeNormal) })
		if got := dst.Image().Pix[85*dst.im.Stride+105]; got != 4 {
			t.Errorf("pixel inside the clip = %d, expected the captured color 4", got)
		}
	})
}

func TestSetViewport(t *testing.T) {
	tests := []struct {
		name string
		in   image.Rectangle
		want image.Rectangle
	}{
		{"inverted", image.Rect(300, 200, 100, 80), clipTestRect},
		{"past the canvas", image.Rect(-50, -50, 900, 900), image.Rect(0, 0, EGAWidth, EGAHeight)},
		{"disjoint", image.Rect(700, 400, 800, 500), image.Rectangle{}},
		{"empty", image.Rectangle{}, image.Rectangle{}},
		{"single pixel", image.Rect(10, 10, 11, 11), image.Rect(10, 10, 11, 11)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
			rc.SetViewport(tc.in)
			if got := rc.Viewport(); got != tc.want {
				t.Errorf("SetViewport(%v) = %v, expected %v", tc.in, got, tc.want)
			}
		})
	}

	t.Run("empty viewport draws nothing", func(t *testing.T) {
		rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		rc.SetViewport(image.Rectangle{})
		rc.SetFGColor(15)
		rc.SetFillColor(15)
		rc.SetFillPattern(fillPatterns[1])
		rc.DrawFilledRectangle(0, 0, 639, 349)
		rc.DrawLine(0, 0, 639, 349)
		rc.DrawCircle(320, 175, 100)
		rc.DrawTextXY(10, 10, "hello")
		rc.Flood(320, 175, 9)
		rc.ClearViewport(7)
		rc.DrawImage(0, 0, testBlit(10, 10, 3), WriteModeNormal)
		for _, b := range rc.Image().Pix {
			if b != 0 {
				t.Fatal("drew with an empty viewport")
			}
		}
	})
}

func TestViewportRect(t *testing.T) {
	tests := []struct {
		name           string
		x0, y0, x1, y1 int
		want           image.Rectangle
	}{
		{name: "normal", x0: 10, y0: 20, x1: 30, y1: 40, want: image.Rect(10, 20, 31, 41)},
		{name: "inverted x", x0: 30, y0: 20, x1: 10, y1: 40, want: image.Rect(10, 20, 31, 41)},
		{name: "inverted y", x0: 10, y0: 40, x1: 30, y1: 20, want: image.Rect(10, 20, 31, 41)},
		{name: "single pixel", x0: 5, y0: 5, x1: 5, y1: 5, want: image.Rect(5, 5, 6, 6)},
		{name: "full screen", x0: 0, y0: 0, x1: 639, y1: 349, want: image.Rect(0, 0, 640, 350)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := viewportRect(tc.x0, tc.y0, tc.x1, tc.y1); got != tc.want {
				t.Errorf("viewportRect(%d,%d,%d,%d) = %v, expected %v", tc.x0, tc.y0, tc.x1, tc.y1, got, tc.want)
			}
		})
	}
}

func TestClearVersusClearViewport(t *testing.T) {
	t.Run("Clear covers the whole canvas", func(t *testing.T) {
		rc := newClipContext()
		rc.Clear(7)
		for i, b := range rc.Image().Pix {
			if b != 7 {
				t.Fatalf("pixel %d = %d, expected the whole canvas cleared", i, b)
			}
		}
	})

	t.Run("ClearViewport covers only the clip", func(t *testing.T) {
		rc := newClipContext()
		rc.ClearViewport(7)
		clip := rc.clipRect()
		for y := range EGAHeight {
			for x := range EGAWidth {
				want := byte(0)
				if image.Pt(x, y).In(clip) {
					want = 7
				}
				if got := rc.Image().Pix[y*rc.im.Stride+x]; got != want {
					t.Fatalf("pixel %d,%d = %d, expected %d", x, y, got, want)
				}
			}
		}
	})

	t.Run("erasing ignores the write mode", func(t *testing.T) {
		rc := newClipContext()
		rc.SetWriteMode(WriteModeXOR)
		rc.ClearViewport(7)
		if got := rc.Image().Pix[100*rc.im.Stride+150]; got != 7 {
			t.Errorf("pixel = %d, expected a plain store of 7", got)
		}
	})
}

// TestScanRowsFromContextHeight covers task 4.3: the scan converters used to
// hardcode the EGA height, so nothing drew below y=350 on a taller canvas.
func TestScanRowsFromContextHeight(t *testing.T) {
	t.Run("sized from the context", func(t *testing.T) {
		for _, h := range []int{350, 480} {
			rc := newRasterContext(640, h, 0, nil)
			if got := len(rc.newScanRows()); got != h+2 {
				t.Errorf("newScanRows on a %d high context returned %d rows, expected %d", h, got, h+2)
			}
		}
	})

	t.Run("row bounds", func(t *testing.T) {
		rc := newRasterContext(640, 350, 0, nil)
		rows := rc.newScanRows()
		for _, y := range []int{-1, 0, 349, 350} {
			addScanRow(rows, 1, y)
			if len(rows[y+1]) != 1 {
				t.Errorf("addScanRow(%d) was dropped", y)
			}
		}
		for _, y := range []int{-2, 351} {
			addScanRow(rows, 1, y) // must not panic
		}
	})

	t.Run("draws below the EGA height on a larger canvas", func(t *testing.T) {
		// Square pixels: the EGA aspect correction doesn't apply off EGA.
		rc := newRasterContext(800, 480, 1, nil)
		rc.SetFGColor(15)
		rc.DrawEllipse(400, 420, 50, 40)
		var n int
		for _, b := range rc.Image().Pix {
			if b != 0 {
				n++
			}
		}
		if n == 0 {
			t.Error("ellipse at y=420 on a 640x480 canvas drew nothing")
		}
	})
}

// TestRenderViewportCommand covers the renderer side: the command is inert unless
// the option is set, and all-zero parameters disable drawing.
func TestRenderViewportCommand(t *testing.T) {
	// Viewport (0,0)-(99,99) then a line crossing its bottom edge.
	const clipped = "!|v00002R2R|L05052S2S"

	t.Run("inert by default", func(t *testing.T) {
		withOpt := renderCount(t, clipped, WithViewport(true))
		noOpt := renderCount(t, clipped)
		if withOpt >= noOpt {
			t.Errorf("viewport on drew %d px and off drew %d px; on should draw fewer", withOpt, noOpt)
		}
	})

	t.Run("disabled by all zero parameters", func(t *testing.T) {
		if n := renderCount(t, "!|v00000000|L05052S2S", WithViewport(true)); n != 0 {
			t.Errorf("a disabled viewport drew %d px, expected 0", n)
		}
	})

	t.Run("state commands still apply while disabled", func(t *testing.T) {
		// Disable, set a color, re-enable the full screen, then draw: if the color
		// command had been dropped the line would be white.
		img, err := Render(strings.NewReader("!|v00000000|c04|v0000HR9N|L05052S2S"), WithViewport(true))
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		if slices.Contains(img.Pix, 4) {
			found = true
		}
		if !found {
			t.Error("expected the drawing color set while disabled to still apply")
		}
	})

	t.Run("reset restores the full screen", func(t *testing.T) {
		if n := renderCount(t, "!|v00000000|*|L05052S2S", WithViewport(true)); n == 0 {
			t.Error("expected RIP_RESET_WINDOWS to re-enable drawing")
		}
	})

	t.Run("erase view clears only the viewport", func(t *testing.T) {
		// Full screen viewport, solid fill color 4, bar over everything, then a
		// smaller viewport and an erase: only the smaller region goes back to 0.
		const in = "!|v0000HR9P|S0104|B0000HR9P|v00002R2R|E"
		img, err := Render(strings.NewReader(in), WithViewport(true))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Pix[50*img.Stride+50]; got != 0 {
			t.Errorf("pixel inside the erased viewport = %d, expected 0", got)
		}
		if got := img.Pix[200*img.Stride+200]; got != 4 {
			t.Errorf("pixel outside the erased viewport = %d, expected it left alone", got)
		}
	})
}

func renderCount(t *testing.T, in string, opts ...Option) int {
	t.Helper()
	img, err := Render(strings.NewReader(in), opts...)
	if err != nil {
		t.Fatalf("Render(%q): %s", in, err)
	}
	var n int
	for _, b := range img.Pix {
		if b != 0 {
			n++
		}
	}
	return n
}

// TestLinePatternPhaseAcrossClip checks that the line pattern is anchored to the
// line, not to the visible part of it: a patterned line entering the clip must
// carry the phase it would have had if nothing were clipped, and it must leave
// the shared offset advanced by the whole run so later segments line up too.
//
// The clip origin here is deliberately not a multiple of the pattern period. With
// a 4-bit pattern and an origin at a multiple of 4 the phase error aliases away
// and the test passes even when the phase is wrong.
func TestLinePatternPhaseAcrossClip(t *testing.T) {
	// One bit in sixteen, so any phase shift that isn't a multiple of 16 shows.
	const sparse = uint16(0b1000000000000000)
	clip := image.Rect(101, 83, 301, 203)

	draws := []struct {
		name string
		draw func(*rasterContext)
	}{
		{"horizontal", func(rc *rasterContext) { rc.DrawLine(0, 120, 639, 120) }},
		{"horizontal reversed", func(rc *rasterContext) { rc.DrawLine(639, 120, 0, 120) }},
		{"vertical", func(rc *rasterContext) { rc.DrawLine(150, 0, 150, 349) }},
		{"vertical reversed", func(rc *rasterContext) { rc.DrawLine(150, 349, 150, 0) }},
		{"diagonal", func(rc *rasterContext) { rc.DrawLine(0, 0, 639, 349) }},
		{"starts off canvas", func(rc *rasterContext) { rc.DrawLine(-500, 120, 639, 120) }},
		// A polyline whose first segment is partly clipped: the second segment
		// only lands in phase if the first advanced the offset over its whole run.
		{"polyline", func(rc *rasterContext) {
			rc.DrawPolygon([]Point{{X: 0, Y: 100}, {X: 400, Y: 100}, {X: 400, Y: 300}, {X: 120, Y: 190}}, true)
		}},
	}
	for _, tc := range draws {
		t.Run(tc.name, func(t *testing.T) {
			full := newRasterContext(EGAWidth, EGAHeight, 0, nil)
			full.SetFGColor(15)
			full.SetLinePattern(sparse)
			clipped := newRasterContext(EGAWidth, EGAHeight, 0, nil)
			clipped.SetFGColor(15)
			clipped.SetLinePattern(sparse)
			clipped.SetViewport(clip)

			tc.draw(full)
			tc.draw(clipped)

			var drawn int
			for y := clip.Min.Y; y < clip.Max.Y; y++ {
				for x := clip.Min.X; x < clip.Max.X; x++ {
					i := y*full.im.Stride + x
					if full.Image().Pix[i] != clipped.Image().Pix[i] {
						t.Fatalf("pixel %d,%d differs inside the clip: unclipped %d, clipped %d",
							x, y, full.Image().Pix[i], clipped.Image().Pix[i])
					}
					if clipped.Image().Pix[i] != 0 {
						drawn++
					}
				}
			}
			if drawn == 0 {
				t.Error("nothing drawn inside the clip, so the comparison proves nothing")
			}
		})
	}
}
