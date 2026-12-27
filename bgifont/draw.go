package bgifont

var (
	scaleup   = []int{1, 6, 2, 3, 1, 4, 5, 2, 5, 3, 4}
	scaledown = []int{1, 10, 3, 4, 1, 3, 3, 1, 2, 1, 1}
)

// scale scales v for a character size. The sizes are 0 to 10, where 0 and 4 are
// unscaled, and any other size is treated as the nearest of them.
func scale(v, size int) int {
	size = max(0, min(size, len(scaleup)-1))
	return v * scaleup[size] / scaledown[size]
}

type Drawer interface {
	MoveTo(x, y int)
	LineTo(x, y int)
}

// DrawCharacter draws one character of the font if it's available and returns the width. If the font
// does not have data for the character then it is a noop and 0 is returned.
func (f *Font) DrawCharacter(drawer Drawer, character byte, x, y, size int, vertical bool) int {
	c := f.Characters[character]
	if c == nil {
		return 0
	}
	c.Draw(f, drawer, x, y, size, vertical)
	return c.ScaledWidth(size)
}

func (f *Character) ScaledWidth(size int) int {
	return scale(f.Width, size)
}

func (f *Character) Draw(font *Font, drawer Drawer, x, y, size int, vertical bool) {
	var height = scale(font.Height(), size)
	if !vertical {
		for _, stroke := range f.Strokes {
			curx := x + scale(stroke.X, size)
			cury := y + height - scale(stroke.Y, size)
			if !stroke.Draw {
				drawer.MoveTo(curx, cury)
			} else {
				drawer.LineTo(curx, cury)
			}
		}
	} else {
		for _, stroke := range f.Strokes {
			curx := x + height - scale(stroke.Y, size)
			cury := y - scale(stroke.X, size)
			if !stroke.Draw {
				drawer.MoveTo(curx, cury)
			} else {
				drawer.LineTo(curx, cury)
			}
		}
	}
}
