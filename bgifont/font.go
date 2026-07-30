package bgifont

import (
	"bytes"
	"io"
)

type InvalidFontError struct {
	Reason string
}

type UnsupportedFontError struct {
	Reason string
}

func (e InvalidFontError) Error() string {
	return "bgifont: invalid font, " + e.Reason
}

func (e UnsupportedFontError) Error() string {
	return "bgifont: unsupported font, " + e.Reason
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
	if len(buf) < 8 || !bytes.Equal(buf[:8], magic[:]) {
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
	if len(hdr) < 12 {
		return nil, InvalidFontError{Reason: "truncated header"}
	}
	headerSize := int(hdr[0]) | (int(hdr[1]) << 8)
	if headerSize != 0x80 {
		return nil, InvalidFontError{Reason: "bad header size"}
	}
	fnt.InternalName = string(hdr[2:6])
	hdr = hdr[6:]
	// fileSize -> int(hdr[0]) | (int(hdr[1]) << 8) // should be size of file minus header size
	fnt.MajorVersion = hdr[2]
	fnt.MinorVersion = hdr[3]
	// BGIMinMajorVersion -> hdr[4]
	// BGIMinMinorVersion -> hdr[5]
	if hdr[4] != 0x01 || hdr[5] != 0x00 { // minimum major and minor version
		return nil, InvalidFontError{Reason: "bad minimum version"}
	}
	if len(buf) < 0x80+16 {
		return nil, InvalidFontError{Reason: "truncated character header"}
	}
	hdr = buf[0x80:]
	if hdr[0] != '+' { // Signature byte, '+' means stroke font
		return nil, InvalidFontError{Reason: "bad signature byte"}
	}
	numChar := int(hdr[1]) | (int(hdr[2]) << 8)
	firstCharacter := int(hdr[4])
	strokeDefOffset := (int(hdr[5]) | (int(hdr[6]) << 8)) + headerSize
	// scannable -> hdr[7] != 0
	fnt.OriginTopOfCapital = int(int8(hdr[8]))
	fnt.OriginToBaseline = int(int8(hdr[9]))
	fnt.OriginToBottomDescender = int(int8(hdr[10]))
	fnt.Name = string(hdr[11:15])
	hdr = hdr[16:]
	if numChar < 0 || len(hdr) < numChar*3 {
		return nil, InvalidFontError{Reason: "truncated character tables"}
	}
	if firstCharacter+numChar > 256 {
		return nil, InvalidFontError{Reason: "character range past 255"}
	}
	charDefOffsets := make([]int, numChar)
	for i := range charDefOffsets {
		charDefOffsets[i] = int(hdr[i*2]) | (int(hdr[i*2+1]) << 8)
	}
	hdr = hdr[numChar*2:]
	charWidths := make([]int, numChar)
	for i := range charWidths {
		charWidths[i] = int(hdr[i])
	}

	for c := range numChar {
		off := strokeDefOffset + charDefOffsets[c]
		if off < 0 || off > len(buf) {
			return nil, InvalidFontError{Reason: "character definition offset out of range"}
		}
		char, err := decodeCharacter(buf[off:], charWidths[c])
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
		ymin, ymax := bc.YRange()
		fnt.CapitalHeight = absInt(ymax)
		fnt.BaseHeight = absInt(ymin)
	}
	fnt.LowerCaseHeight = fnt.CapitalHeight / 2
	if bc := fnt.Characters['q']; bc != nil {
		ymin, _ := bc.YRange()
		fnt.DescenderHeight = absInt(ymin)
	}
	if bc := fnt.Characters['x']; bc != nil {
		_, ymax := bc.YRange()
		fnt.LowerCaseHeight = absInt(ymax)
	}

	return fnt, nil
}

func (f *Font) Height() int {
	return absInt(f.OriginTopOfCapital) + absInt(f.OriginToBottomDescender)
}

func (f *Font) TextSize(s string, size int, vertical bool) (width, height int) {
	w := 0
	// Iterate bytes, not runes: callers pass raw code page text, not UTF-8.
	for i := range len(s) {
		ch := f.Characters[s[i]]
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

func (c *Character) YRange() (ymin, ymax int) {
	if c == nil {
		return 0, 0
	}
	isFirst := true
	for _, s := range c.Strokes {
		if isFirst || s.Y > ymax {
			ymax = s.Y
		}
		if isFirst || s.Y < ymin {
			ymin = s.Y
		}
		isFirst = false
	}
	return ymin, ymax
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
