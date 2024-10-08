package ripscrip

import (
	"bytes"
	"math"
	"os"
	"testing"
)

func TestWriterLines(t *testing.T) {
	b := &bytes.Buffer{}
	w := NewWriter(b)
	if err := w.Command(&KillMouseFields{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&ResetWindows{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Color{Color: 15}); err != nil {
		t.Fatal(err)
	}
	const sz = 50
	for thick := 1; thick < 4; thick++ {
		for style := 0; style < 4; style++ {
			ox := sz + 2*sz*style
			oy := sz + 2*sz*(thick-1)
			if err := w.Command(&LineStyle{Style: style, Thick: thick}); err != nil {
				t.Fatal(err)
			}
			da := math.Pi * 2 / 32
			for i := 0; i < 32; i++ {
				x1, y1 := ox+int(math.Cos(da*float64(i))*sz+0.5), oy+int(math.Sin(da*float64(i))*sz+0.5)
				if err := w.Command(&Line{X0: ox, Y0: oy, X1: x1, Y1: y1}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}

	if err := w.Command(&Color{Color: 14}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&LineStyle{Style: 0, Thick: 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Line{X0: 409, Y0: 0, X1: 409, Y1: 35}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Color{Color: 15}); err != nil {
		t.Fatal(err)
	}
	for style := 0; style < 4; style++ {
		if err := w.Command(&LineStyle{Style: style, Thick: 1}); err != nil {
			t.Fatal(err)
		}
		if err := w.Command(&Line{X0: 410, Y0: 5 + style*5, X1: 500, Y1: 5 + style*5}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Command(&LineStyle{Style: 4, Thick: 1, UserPat: 0b1111000011110000}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Line{X0: 410, Y0: 25, X1: 500, Y1: 25}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&LineStyle{Style: 4, Thick: 1, UserPat: 0b1011011101111000}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Line{X0: 410, Y0: 30, X1: 500, Y1: 30}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&NoMore{}); err != nil {
		t.Fatal(err)
	}
	t.Log(b.String())

	if err := os.WriteFile("../testfiles/basic_lines.rip", b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestWriterBar(t *testing.T) {
	b := &bytes.Buffer{}
	w := NewWriter(b)
	if err := w.Command(&KillMouseFields{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&ResetWindows{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Color{Color: 15}); err != nil {
		t.Fatal(err)
	}
	const sz = 80
	for pattern := 0; pattern < 8; pattern++ {
		ox := sz * (pattern % 4)
		oy := sz * (pattern / 4)
		if err := w.Command(&FillStyle{
			Pattern: pattern,
			Color:   13,
		}); err != nil {
			t.Fatal(err)
		}
		if err := w.Command(Bar{X0: ox, Y0: oy, X1: ox + sz, Y1: oy + sz}); err != nil {
			t.Fatal(err)
		}
	}

	if err := w.Command(&NoMore{}); err != nil {
		t.Fatal(err)
	}
	t.Log(b.String())

	if err := os.WriteFile("../testfiles/basic_bar.rip", b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestWriterPieSlice(t *testing.T) {
	b := &bytes.Buffer{}
	w := NewWriter(b)
	if err := w.Command(&KillMouseFields{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&ResetWindows{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Color{Color: 15}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&PieSlice{X: 40, Y: 40, StartAngle: 0, EndAngle: 45, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 120, Y: 40, StartAngle: 45, EndAngle: 180, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 200, Y: 40, StartAngle: 0, EndAngle: 360, Radius: 30}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&PieSlice{X: 40, Y: 120, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&LineStyle{
		Thick: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 120, Y: 120, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&LineStyle{
		Style: 1,
		Thick: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 200, Y: 120, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&FillStyle{
		Pattern: 1,
		Color:   15,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 40, Y: 240, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&FillStyle{
		Pattern: 2,
		Color:   14,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&LineStyle{
		Thick: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 120, Y: 240, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&FillStyle{
		Pattern: 3,
		Color:   13,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 200, Y: 240, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&LineStyle{
		Style: 1,
		Thick: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&PieSlice{X: 200, Y: 240, StartAngle: 0, EndAngle: 260, Radius: 30}); err != nil {
		t.Fatal(err)
	}

	if err := w.Command(&NoMore{}); err != nil {
		t.Fatal(err)
	}
	t.Log(b.String())

	if err := os.WriteFile("../testfiles/basic_pie.rip", b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestWriterText(t *testing.T) {
	b := &bytes.Buffer{}
	w := NewWriter(b)
	if err := w.Command(&KillMouseFields{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&ResetWindows{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Command(&Color{Color: 15}); err != nil {
		t.Fatal(err)
	}

	// With default font styling
	if err := w.Command(&TextXY{
		X:    0,
		Y:    200,
		Text: "Meow",
	}); err != nil {
		t.Fatal(err)
	}

	texts := []struct {
		X, Y int
		F, S int
		D    TextDirection
	}{
		{0, 0, 0, 1, TextDirectionHorizontal},
		{0, 10, 0, 2, TextDirectionHorizontal},
		{0, 25, 0, 3, TextDirectionHorizontal},

		{80, 0, 1, 3, TextDirectionHorizontal},
		{150, 20, 1, 2, TextDirectionHorizontal},
		{150, 55, 1, 1, TextDirectionHorizontal},

		{250, 0, 2, 4, TextDirectionHorizontal},
		{250, 20, 2, 3, TextDirectionHorizontal},
		{250, 50, 2, 2, TextDirectionHorizontal},
		{250, 75, 2, 1, TextDirectionHorizontal},

		{550, 0, 0, 1, TextDirectionVertical},
		{450, 0, 0, 2, TextDirectionVertical},
		{550, 200, 1, 1, TextDirectionVertical},
		{450, 200, 1, 2, TextDirectionVertical},
	}
	for _, tx := range texts {
		if err := w.Command(&FontStyle{Font: tx.F, Size: tx.S, Direction: tx.D}); err != nil {
			t.Fatal(err)
		}
		if err := w.Command(&TextXY{
			X:    tx.X,
			Y:    tx.Y,
			Text: "Meow",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Command(&NoMore{}); err != nil {
		t.Fatal(err)
	}
	t.Log(b.String())

	if err := os.WriteFile("../testfiles/basic_text.rip", b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
