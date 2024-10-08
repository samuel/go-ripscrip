package bgifont

type Direction int

const (
	DirectionHorizontal Direction = 0
	DirectionVertical   Direction = 1
)

var (
	scaleup   = []int{1, 6, 2, 3, 1, 4, 5, 2, 5, 3, 4}
	scaledown = []int{1, 10, 3, 4, 1, 3, 3, 1, 2, 1, 1}
)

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
	return f.Width * scaleup[size] / scaledown[size]
}

func (f *Character) Draw(font *Font, drawer Drawer, x, y, size int, vertical bool) {
	var height = font.Height() * scaleup[size] / scaledown[size]
	if !vertical {
		for _, stroke := range f.Strokes {
			curx := x + (stroke.X * scaleup[size] / scaledown[size])
			cury := y + height - (stroke.Y * scaleup[size] / scaledown[size])
			if !stroke.Draw {
				drawer.MoveTo(curx, cury)
			} else {
				drawer.LineTo(curx, cury)
			}
		}
	} else {
		for _, stroke := range f.Strokes {
			curx := x + height - (stroke.Y * scaleup[size] / scaledown[size])
			cury := y - (stroke.X * scaleup[size] / scaledown[size])
			if !stroke.Draw {
				drawer.MoveTo(curx, cury)
			} else {
				drawer.LineTo(curx, cury)
			}
		}
	}
}
