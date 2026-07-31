package ripscrip

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
)

// iconPlanes is the number of bit planes in a 16-color icon, one per bit of the
// 4-bit color index. The format also defines an 8-plane 256-color variant, which
// RIPscrip's 16-color canvas can't hold.
const iconPlanes = 4

// maxIconDim bounds a declared icon size. The header can claim 65536x65536,
// which would be a 4 GiB allocation from four bytes of input. Nothing larger
// than the screen can be drawn anyway.
const maxIconDim = EGAWidth

// decodeIcon decodes a RIPscrip .ICN file, which the 1.54 spec defines as the
// Borland BGI getimage()/putimage() buffer layout:
//
//	width-1, height-1   two 16-bit little-endian ints
//	per scan line       four monochrome bit planes, high plane first, each
//	                    padded to a whole number of bytes
//	one trash byte      undefined value, per the spec
//
// Plane n holds bit n of each pixel's palette index, so a pixel's color is
// assembled from one bit in each of its line's four planes.
func decodeIcon(data []byte) (*image.Paletted, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("icon is %d bytes, too short for a header: %w", len(data), errShortIcon)
	}
	// The header stores the dimensions minus one, so the smallest icon is 1x1 and
	// there is no way to encode an empty one.
	w := int(binary.LittleEndian.Uint16(data[0:2])) + 1
	h := int(binary.LittleEndian.Uint16(data[2:4])) + 1
	if w > maxIconDim || h > maxIconDim {
		return nil, fmt.Errorf("icon is %dx%d, larger than the %d pixel limit", w, h, maxIconDim)
	}

	stride := (w + 7) / 8 // bytes per plane per scan line, padded to a byte
	need := 4 + h*stride*iconPlanes
	if len(data) < need {
		return nil, fmt.Errorf("icon is %dx%d and needs %d bytes, got %d: %w", w, h, need, len(data), errShortIcon)
	}

	im := image.NewPaletted(image.Rect(0, 0, w, h), append(color.Palette(nil), defaultPalette[:]...))
	for y := range h {
		line := data[4+y*stride*iconPlanes:]
		for p := range iconPlanes {
			// Planes are stored high first, so the first plane holds bit 3.
			bit := uint8(1) << (iconPlanes - 1 - p)
			plane := line[p*stride : p*stride+stride]
			for x := range w {
				if plane[x/8]&(1<<(7-x%8)) != 0 {
					im.Pix[y*im.Stride+x] |= bit
				}
			}
		}
	}
	return im, nil
}

// errShortIcon reports an icon file that ends before its pixels do. Wrapped so a
// caller can tell a truncated file from a rejected one.
var errShortIcon = errors.New("icon data is truncated")
