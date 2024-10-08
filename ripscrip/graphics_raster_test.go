package ripscrip

import (
	"image/png"
	"os"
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

	f, err := os.Create("testout/raster_test_text.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, c.Image()); err != nil {
		t.Fatal(err)
	}
}

//func TestRasterContext(t *testing.T) {
//	c := newRasterContext(egaWidth, egaHeight, 0)
//	c.Clear()
//
//	// c.DrawLine(10, 30, 30, 30)
//	// c.DrawLine(50, 30, 30, 30)
//	// c.DrawLine(30, 10, 30, 30)
//	// c.DrawLine(30, 50, 30, 30)
//
//	// c.DrawLine(15, 15, 30, 30)
//	// c.DrawLine(45, 45, 30, 30)
//	// c.DrawLine(30, 30, 15, 45)
//	// c.DrawLine(30, 30, 45, 15)
//
//	da := math.Pi * 2 / 32
//	for i := 0; i < 32; i++ {
//		x1, y1 := int(50+math.Cos(da*float64(i))*50+0.5), int(50+math.Sin(da*float64(i))*50+0.5)
//		//fmt.Printf("(%d, %d)  (%d, %d)\n", 50, 50, x1, y1)
//		c.DrawLine(50, 50, x1, y1)
//		//drawVarThickLine(c.im, 175, 50, 125+x1, y1, fixedWidth(2), fixedWidth(2), color.RGBA{255, 255, 255, 255})
//		//drawLine(c.im, 175, 50, 125+x1, y1, color.RGBA{255, 0, 255, 255})
//		//drawPatternedLine(c.im, 300, 50, 250+x1, y1,
//		//	bitPattern(linePatterns[1], color.RGBA{255, 255, 255, 255}, color.RGBA{255, 0, 0, 255}))
//		//drawPatternedLine(c.im, 425, 50, 375+x1, y1,
//		//	bitPattern(linePatterns[2], color.RGBA{255, 255, 255, 255}, color.RGBA{255, 0, 0, 255}))
//	}
//
//	points := []Point{
//		{X: 50, Y: 250},
//		{X: 100, Y: 200},
//		{X: 150, Y: 300},
//		{X: 200, Y: 250},
//	}
//	for _, p := range points {
//		c.DrawFilledRectangle(p.X-1, p.Y-1, p.X+1, p.Y+1)
//	}
//	c.DrawBezier(points, 1000)
//
//	f, err := os.Create("raster_test.png")
//	if err != nil {
//		log.Fatal(err)
//	}
//	defer f.Close()
//	if err := png.Encode(f, c.Image()); err != nil {
//		t.Fatal(err)
//	}
//}
