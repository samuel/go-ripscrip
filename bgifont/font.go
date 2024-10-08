package bgifont

import (
	"bytes"
	"fmt"
	"io"
)

type InvalidFontError struct {
	Reason string
}

type UnsupportedFontError struct {
	Reason string
}

func (e InvalidFontError) Error() string {
	return fmt.Sprintf("bgifont: invalid font, %s", e.Reason)
}

func (e UnsupportedFontError) Error() string {
	return fmt.Sprintf("bgifont: unsupported font, %s", e.Reason)
}

type Font struct {
	Name                    string
	Description             string
	InternalName            string
	MajorVersion            byte
	MinorVersion            byte
	OriginTopOfCapital      int
	OriginToBaseline        int
	OriginToBottomDescender int
	CapitalHeight           int
	BaseHeight              int
	DescenderHeight         int
	LowerCaseHeight         int
	Characters              [256]*Character
}

type Character struct {
	Width   int
	Strokes []Stroke
}

type Stroke struct {
	Draw bool
	X, Y int
}

var magic = [8]byte{'P', 'K', 8, 8, 'B', 'G', 'I', ' '}

// type header struct {
// 	magic [8]byte
// }

func Load(r io.Reader) (*Font, error) {
	buf, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(buf[:8], magic[:]) {
		return nil, InvalidFontError{Reason: "bad magic"}
	}
	hdr := buf[8:]
	ix := bytes.IndexByte(hdr, 26)
	if ix < 0 {
		return nil, InvalidFontError{Reason: "missing description"}
	}
	fnt := &Font{
		Description: string(hdr[:ix]),
	}
	hdr = hdr[ix+1:]
	headerSize := int(hdr[0]) | (int(hdr[1]) << 8)
	if headerSize != 0x80 {
		return nil, InvalidFontError{Reason: "bad header size"}
	}
	fnt.InternalName = string(hdr[2:6])
	hdr = hdr[6:]
	// fileSize := int(hdr[0]) | (int(hdr[1]) << 8) // should be size of file minus header size
	fnt.MajorVersion = hdr[2]
	fnt.MinorVersion = hdr[3]
	//fnt.BGIMinMajorVersion = hdr[4]
	//fnt.BGIMinMinorVersion = hdr[5]
	if hdr[4] != 0x01 || hdr[5] != 0x00 { // minimum major and minor version
		return nil, InvalidFontError{Reason: "bad minimum version"}
	}
	hdr = buf[0x80:]
	if hdr[0] != '+' { // Signature byte, '+' means stroke font
		return nil, InvalidFontError{Reason: "bad signature byte"}
	}
	numChar := int(hdr[1]) | (int(hdr[2]) << 8)
	firstCharacter := int(hdr[4])
	strokeDefOffset := int(hdr[5]) | (int(hdr[6]) << 8) + headerSize
	//scananble := hdr[7] != 0
	fnt.OriginTopOfCapital = int(int8(hdr[8]))
	fnt.OriginToBaseline = int(int8(hdr[9]))
	fnt.OriginToBottomDescender = int(int8(hdr[10]))
	fnt.Name = string(hdr[11:15])
	//fmt.Printf("NumChar=%d firstChar=%d strokeDefOffset=%d (%04x)\n", numChar, firstChar, strokeDefOffset, strokeDefOffset)
	hdr = hdr[16:]
	charDefOffsets := make([]int, numChar)
	for i := range charDefOffsets {
		charDefOffsets[i] = int(hdr[i*2]) | (int(hdr[i*2+1]) << 8)
	}
	hdr = hdr[numChar*2:]
	charWidths := make([]int, numChar)
	for i := range charDefOffsets {
		charWidths[i] = int(hdr[i])
	}

	for c := 0; c < numChar; c++ {
		char, err := decodeCharacter(buf[strokeDefOffset+charDefOffsets[c]:], charWidths[c])
		if err != nil {
			return nil, err
		}
		fnt.Characters[c+firstCharacter] = char
	}

	fnt.CapitalHeight = 40
	fnt.BaseHeight = 0
	fnt.DescenderHeight = -7
	bc := fnt.Characters['E']
	if bc == nil {
		bc = fnt.Characters['M']
	}
	if bc != nil {
		min, max := bc.YRange()
		fnt.CapitalHeight = absInt(max)
		fnt.BaseHeight = absInt(min)
	}
	fnt.LowerCaseHeight = fnt.CapitalHeight / 2
	if bc := fnt.Characters['q']; bc != nil {
		min, _ := bc.YRange()
		fnt.DescenderHeight = absInt(min)
	}
	if bc := fnt.Characters['x']; bc != nil {
		_, max := bc.YRange()
		fnt.LowerCaseHeight = absInt(max)
	}

	return fnt, nil
}

func (f *Font) Height() int {
	return absInt(f.OriginTopOfCapital) + absInt(f.OriginToBottomDescender)
}

func (f *Font) TextSize(s string, size int, vertical bool) (width, height int) {
	w := 0
	for _, r := range s {
		ch := f.Characters[byte(r)]
		if ch != nil {
			w += ch.Width
		}
	}
	width = w * scaleup[size] / scaledown[size]
	height = (f.Height() + absInt(f.OriginToBottomDescender) + 1) * scaleup[size] / scaledown[size]
	if vertical {
		width, height = height, width
	}
	return width, height
}

func (c *Character) YRange() (min, max int) {
	if c == nil {
		return 0, 0
	}
	isFirst := true
	for _, s := range c.Strokes {
		if isFirst || s.Y > max {
			max = s.Y
		}
		if isFirst || s.Y < min {
			min = s.Y
		}
		isFirst = false
	}
	return min, max
}

func decodeCharacter(d []byte, width int) (*Character, error) {
	var strokes []Stroke
	complete := false
decodeLoop:
	for i := 0; i < len(d)-1; i += 2 {
		b1, b2 := d[i], d[i+1]
		op1 := b1 >> 7
		op2 := b2 >> 7
		var x, y int
		if b1&0x40 != 0 {
			x = -int(^b1&0x3f) - 1
		} else {
			x = int(b1 & 0x3f)
		}
		if b2&0x40 != 0 {
			y = -int(^b2&0x3f) - 1
		} else {
			y = int(b2 & 0x3f)
		}
		switch (op1 << 1) | op2 {
		case 0b00:
			// End of character definition
			complete = true
			break decodeLoop
		case 0b01:
			// Do scan
			// TODO: ?? what is this ??
		case 0b10:
			// Move the pointer to (x,y)
			strokes = append(strokes, Stroke{Draw: false, X: x, Y: y})
		case 0b11:
			// Draw from current pointer to (x,y)
			strokes = append(strokes, Stroke{Draw: true, X: x, Y: y})
		}
	}
	if !complete {
		return nil, InvalidFontError{Reason: "truncated character data"}
	}
	return &Character{
		Width:   width,
		Strokes: strokes,
	}, nil
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
