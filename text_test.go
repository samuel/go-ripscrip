package ripscrip

import (
	"bytes"
	"fmt"
	"testing"
)

// TestTextPosition checks that text leaves the current position at its end, so
// that a string split over several commands draws the same as a whole one.
func TestTextPosition(t *testing.T) {
	for font := range fonts {
		for _, direction := range []TextDirection{TextDirectionHorizontal, TextDirectionVertical} {
			t.Run(fmt.Sprintf("font %d direction %d", font, direction), func(t *testing.T) {
				draw := func(f func(rc *rasterContext)) []byte {
					rc := newRasterContext(EGAWidth, EGAHeight, 0, nil)
					// Size 4 is unscaled for the stroke fonts. Other sizes round
					// the width of each string.
					rc.SetTextStyle(font, direction, 4)
					rc.MoveTo(100, 200)
					f(rc)
					return rc.Image().Pix
				}

				whole := draw(func(rc *rasterContext) { rc.DrawText("AbgCd") })
				split := draw(func(rc *rasterContext) {
					rc.DrawText("Abg")
					// Drawing doesn't move the position.
					rc.SetFGColor(0)
					rc.DrawLine(0, 0, 20, 5)
					rc.SetFGColor(7)
					rc.DrawText("Cd")
				})
				if !bytes.Equal(whole, split) {
					t.Error("DrawText: split text differs from whole text")
				}

				// Vertical text starts below the point by its own length, so the
				// shorter string has to be placed lower to start in the same spot.
				var y int
				if direction == TextDirectionVertical {
					_, y = fonts[font].TextSize("Cd", 4, true)
				}
				whole = draw(func(rc *rasterContext) { rc.DrawTextXY(300, 50, "AbgCd") })
				split = draw(func(rc *rasterContext) {
					rc.DrawTextXY(300, 50+y, "Abg")
					rc.DrawText("Cd")
				})
				if !bytes.Equal(whole, split) {
					t.Error("DrawTextXY: following text differs from whole text")
				}
			})
		}
	}
}

// TestVerticalTextOrigin checks where vertical text goes: up from the current
// position for RIP_TEXT, and below the given point for RIP_TEXT_XY.
func TestVerticalTextOrigin(t *testing.T) {
	rows := func(in string) (top, bottom int) {
		pix := renderPix(t, in)
		top = bytes.IndexFunc(pix, func(r rune) bool { return r != 0 }) / EGAWidth
		bottom = bytes.LastIndexFunc(pix, func(r rune) bool { return r != 0 }) / EGAWidth
		return top, bottom
	}
	// Two full blocks at size 2, 32 pixels long, at y = 144.
	if top, bottom := rows("!|Y00010200|m2S40|T\xdb\xdb"); top != 113 || bottom != 144 {
		t.Errorf("RIP_TEXT covers rows %d-%d, expected 113-144", top, bottom)
	}
	if top, bottom := rows("!|Y00010200|@2S40\xdb\xdb"); top != 145 || bottom != 176 {
		t.Errorf("RIP_TEXT_XY covers rows %d-%d, expected 145-176", top, bottom)
	}
}

// TestTextDirectionUndefined checks that an undefined direction is vertical.
func TestTextDirectionUndefined(t *testing.T) {
	const text = "0200|m2S40|TAbg"
	want := renderPix(t, "!|Y0001"+text)
	for _, direction := range []string{"02", "03", "ZZ"} {
		if !bytes.Equal(renderPix(t, "!|Y00"+direction+text), want) {
			t.Errorf("direction %s doesn't draw like vertical", direction)
		}
	}
}

// TestResetWindowsPosition checks that RIP_RESET_WINDOWS returns the current
// position to the origin.
func TestResetWindowsPosition(t *testing.T) {
	if !bytes.Equal(renderPix(t, "!|m2S40|*|TAbg"), renderPix(t, "!|TAbg")) {
		t.Error("text after a reset isn't at the origin")
	}
}
