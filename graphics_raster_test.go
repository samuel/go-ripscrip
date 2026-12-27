package ripscrip

import (
	"testing"
)

func TestRasterContextText(t *testing.T) {
	c := newRasterContext(EGAWidth, EGAHeight, 0, nil)
	c.Clear(0)

	c.SetBGColor(0)
	c.SetFGColor(15)

	c.SetTextStyle(0, TextDirectionHorizontal, 1)
	c.DrawTextXY(0, 0, "Testing")

	c.SetTextStyle(1, TextDirectionHorizontal, 1)
	c.DrawTextXY(0, 20, "Testing")

	encodeTestOutputPNG(t, c.Image(), "raster_test_text.png")
}
