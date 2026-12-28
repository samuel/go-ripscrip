package ripscrip

import (
	"strings"
	"testing"
)

// renderPixelCount renders a RIP fragment and counts the non-background pixels.
func renderPixelCount(t *testing.T, in string, opts ...Option) int {
	t.Helper()
	img, err := Render(t.Context(), strings.NewReader(in), opts...)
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

// TestDrawOvalArcAngles checks that an oval with a partial sweep doesn't get
// drawn as a full ellipse, which is what happened while the renderer special
// cased equal radii.
func TestDrawOvalArcAngles(t *testing.T) {
	quarter := renderPixelCount(t, "!|V2S2S002I1E1E") // 0-90 degrees, radius 50,50
	full := renderPixelCount(t, "!|V2S2S00A01E1E")    // 0-360 degrees, radius 50,50
	if quarter >= full {
		t.Errorf("quarter oval drew %d px, full oval %d px; the quarter should be smaller", quarter, full)
	}
	// A zero length arc plots the single point at that angle. testdata/finishln.rip
	// relies on this: it draws one pixel with a 278-278 degree OvalArc.
	if point := renderPixelCount(t, "!|V2S2S00000001E1E"); point != 1 {
		t.Errorf("oval with equal start and end angles drew %d px, expected 1", point)
	}
}

// TestDrawArcAspectRatio checks that a full-sweep arc matches the circle of the
// same radius, i.e. that the arc gets the same aspect ratio correction.
func TestDrawArcAspectRatio(t *testing.T) {
	circle := renderPixelCount(t, "!|C2S2S1E")
	arc := renderPixelCount(t, "!|A2S2S00A01E")
	if circle != arc {
		t.Errorf("circle drew %d px but the equivalent arc drew %d px; they should match", circle, arc)
	}
}

// TestDrawOvalPieSlice checks that RIP_OVAL_PIE_SLICE takes both radii from the
// command while RIP_PIE_SLICE derives the y radius from the aspect ratio, which is
// the only difference between the two and the whole point of having both.
//
// Both were verified pixel-for-pixel against PabloDraw over eight angle sweeps,
// both thicknesses and eight fill patterns; these assertions are the part of that
// which can run without the binary installed.
func TestDrawOvalPieSlice(t *testing.T) {
	// An oval slice with rx == ry is a circle on a square canvas, so it must be
	// wider than the circular slice of the same radius, which squashes y by 0.772.
	// Both sweep 0-360; the oval takes rx 50 and ry 50, the circle radius 50.
	oval := renderPixelCount(t, "!|i2S2S00A01E1E")
	circle := renderPixelCount(t, "!|I2S2S00A01E")
	if oval <= circle {
		t.Errorf("oval pie slice drew %d px, circular %d px; the unsquashed one should be larger", oval, circle)
	}
	// Giving the oval the aspect-corrected radius the circular one computes
	// (round(50 * 0.772) = 39) must reproduce it exactly.
	if same := renderPixelCount(t, "!|i2S2S00A01E13"); same != circle {
		t.Errorf("oval pie slice with the aspect-corrected radius drew %d px, circular drew %d px", same, circle)
	}
	// A quarter sweep is a wedge, so smaller than the whole ellipse.
	if quarter := renderPixelCount(t, "!|i2S2S002I1E1E"); quarter >= oval {
		t.Errorf("quarter oval pie slice drew %d px, full %d px; the quarter should be smaller", quarter, oval)
	}
}

// TestDrawTextRawBytes checks that text is drawn as raw code page bytes. Decoding
// it as UTF-8 collapsed the whole upper half of the code page onto one glyph.
func TestDrawTextRawBytes(t *testing.T) {
	// Set pixel counts of the CP437 8x8 bitmap glyphs.
	tests := []struct {
		char byte
		want int
	}{
		{char: 0xB0, want: 16}, // light shade
		{char: 0xDB, want: 64}, // full block
		{char: 0xFD, want: 15}, // superscript two
	}
	for _, tc := range tests {
		got := renderPixelCount(t, "!|Y00000000|@0505"+string([]byte{tc.char}))
		if got != tc.want {
			t.Errorf("byte %#02x drew %d px, expected %d", tc.char, got, tc.want)
		}
	}
}

// TestDrawRectangleLineStyle checks that a rectangle honors the line thickness
// and pattern, which it ignored while it plotted pixels directly.
func TestDrawRectangleLineStyle(t *testing.T) {
	const rect = "|R05052S2S"
	thin := renderPixelCount(t, "!|=00000001"+rect)   // solid, thickness 1
	thick := renderPixelCount(t, "!|=00000003"+rect)  // solid, thickness 3
	dotted := renderPixelCount(t, "!|=01000001"+rect) // dotted, thickness 1
	if thick <= thin {
		t.Errorf("thickness 3 drew %d px, thickness 1 drew %d px; the thick one should draw more", thick, thin)
	}
	if dotted >= thin {
		t.Errorf("dotted drew %d px, solid drew %d px; the dotted one should draw fewer", dotted, thin)
	}
}

// TestDrawFilledPolygonOffscreenVertex checks that a polygon is clipped per pixel
// rather than discarded when its first vertex falls outside the viewport.
func TestDrawFilledPolygonOffscreenVertex(t *testing.T) {
	// A triangle whose third vertex is below the bottom of the canvas.
	tri := []Point{{X: 100, Y: 100}, {X: 200, Y: 100}, {X: 150, Y: 400}}
	var want int
	for i := range tri {
		// Same triangle, rotated so each vertex takes a turn as the first one.
		rotated := append(append([]Point{}, tri[i:]...), tri[:i]...)
		rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
		rc.SetFillPattern(fillPatterns[1])
		rc.SetFillColor(2)
		rc.SetFGColor(1)
		rc.DrawFilledPolygon(rotated)
		var n int
		for _, b := range rc.Image().Pix {
			if b != 0 {
				n++
			}
		}
		if i == 0 {
			want = n
			if want == 0 {
				t.Fatal("triangle drew nothing")
			}
			continue
		}
		if n != want {
			t.Errorf("triangle starting at vertex %v drew %d px, expected %d", rotated[0], n, want)
		}
	}
}
