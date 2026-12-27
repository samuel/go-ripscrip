package main

import (
	"image"
	"image/color"
	"image/gif"
	"math"
	"slices"
)

const (
	// minFrameDelay is the shortest frame, in hundredths of a second. Viewers
	// commonly slow down anything shorter.
	minFrameDelay = 2
	maxFPS        = 100 / minFrameDelay
	// maxFrameDelay is the longest delay a GIF can hold.
	maxFrameDelay = math.MaxUint16
)

// animation builds a GIF from successive states of the screen. Each frame holds
// only the area that changed, with the pixels in it that didn't left transparent,
// and has its own palette since a drawing can change the palette as it goes.
//
// All times are in hundredths of a second, the unit of GIF delays.
type animation struct {
	g      gif.GIF
	screen *image.Paletted // what the last frame shows
	start  int             // when the last frame starts
}

// show adds a frame that starts at a given time. If im looks the same as the last
// frame, that one just lasts longer.
func (a *animation) show(im *image.Paletted, start int) {
	if a.screen == nil {
		a.g.Config = image.Config{ColorModel: framePalette(im), Width: im.Rect.Dx(), Height: im.Rect.Dy()}
		a.g.LoopCount = -1
		a.add(im.Rect, im)
	} else {
		changed := changedArea(a.screen, im)
		if changed.Empty() {
			return
		}
		a.extend(start)
		a.add(changed, im)
	}
	a.start = start
	a.screen = &image.Paletted{
		Pix: slices.Clone(im.Pix), Stride: im.Stride, Rect: im.Rect, Palette: slices.Clone(im.Palette),
	}
}

// finish makes the last frame last until end and returns the GIF.
func (a *animation) finish(end int) *gif.GIF {
	a.extend(end)
	return &a.g
}

// extend makes the last frame last until end, repeating it if that is longer than
// one frame can last.
func (a *animation) extend(end int) {
	last := len(a.g.Delay) - 1
	for end-a.start > maxFrameDelay {
		a.g.Delay[last] = maxFrameDelay
		a.start += maxFrameDelay
		a.add(image.Rect(0, 0, 1, 1), a.screen)
		last++
	}
	a.g.Delay[last] = end - a.start
}

// add appends a frame with the given area of im.
func (a *animation) add(area image.Rectangle, im *image.Paletted) {
	frame := image.NewPaletted(area, framePalette(im))
	transparent := byte(len(im.Palette))
	var same [256][256]bool
	if a.screen != nil {
		same = sameColors(a.screen.Palette, im.Palette)
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		dst := frame.Pix[frame.PixOffset(area.Min.X, y):][:area.Dx()]
		src := im.Pix[im.PixOffset(area.Min.X, y):][:area.Dx()]
		copy(dst, src)
		if a.screen == nil {
			continue
		}
		for i, old := range a.screen.Pix[a.screen.PixOffset(area.Min.X, y):][:area.Dx()] {
			if same[old][src[i]] {
				dst[i] = transparent
			}
		}
	}
	a.g.Image = append(a.g.Image, frame)
	a.g.Delay = append(a.g.Delay, 0)
	a.g.Disposal = append(a.g.Disposal, gif.DisposalNone)
}

// framePalette returns a copy of the palette of im with a transparent color added.
func framePalette(im *image.Paletted) color.Palette {
	return append(slices.Clone(im.Palette), color.Transparent)
}

// changedArea returns the smallest rectangle around the pixels whose color differs
// between two images of the same size.
func changedArea(a, b *image.Paletted) image.Rectangle {
	same := sameColors(a.Palette, b.Palette)
	var area image.Rectangle
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		rowA := a.Pix[a.PixOffset(a.Rect.Min.X, y):][:a.Rect.Dx()]
		rowB := b.Pix[b.PixOffset(b.Rect.Min.X, y):][:b.Rect.Dx()]
		first, last := -1, 0
		for i := range rowA {
			if !same[rowA[i]][rowB[i]] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first >= 0 {
			x := a.Rect.Min.X
			area = area.Union(image.Rect(x+first, y, x+last+1, y+1))
		}
	}
	return area
}

// sameColors reports, for an index into each of two palettes, whether they hold the
// same color.
func sameColors(a, b color.Palette) (same [256][256]bool) {
	for i, ca := range a {
		for j, cb := range b {
			same[i][j] = ca == cb
		}
	}
	return same
}
