package ripscrip

import (
	"bytes"
	"strings"
	"testing"
)

// renderPix renders a RIP fragment and returns its pixels.
func renderPix(t *testing.T, in string) []byte {
	t.Helper()
	img, err := Render(t.Context(), strings.NewReader(in))
	if err != nil {
		t.Fatalf("Render(%q): %s", in, err)
	}
	return img.Pix
}

// TestFillIgnoresWriteMode checks that fills store pixels whatever the write mode
// is. The outlines are drawn in color 0, which XOR leaves unchanged, so the
// background is drawn in a color the fills replace.
func TestFillIgnoresWriteMode(t *testing.T) {
	const setup = "!|c00|S0106|B0A0A8C8C|S0903"
	tests := []struct {
		name string
		cmd  string
		// outlined is set when the command also draws an outline, which does use
		// the write mode.
		outlined bool
	}{
		{name: "bar", cmd: "|B20205050"},
		{name: "flood", cmd: "|F4K4K0F"},
		{name: "polygon", cmd: "|p0320208A3A3A8A"},
		{name: "oval", cmd: "|o4K4K1E0U", outlined: true},
		{name: "pie slice", cmd: "|I4K4K002I1E", outlined: true},
		{name: "oval pie slice", cmd: "|i4K4K002I1E0U", outlined: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			background := renderPix(t, setup)
			normal := renderPix(t, setup+tc.cmd)
			xor := renderPix(t, setup+"|W01"+tc.cmd)
			if bytes.Equal(normal, background) {
				t.Fatal("the fill drew nothing")
			}
			for i := range normal {
				if normal[i] == xor[i] || tc.outlined && normal[i] == 0 {
					continue
				}
				t.Fatalf("pixel %d,%d = %d in XOR mode, expected %d", i%EGAWidth, i/EGAWidth, xor[i], normal[i])
			}
		})
	}
}

// TestCurvesXOR checks that a curve plots each of its pixels once, so that XOR
// draws the same outline on an empty canvas as normal mode does.
func TestCurvesXOR(t *testing.T) {
	for _, cmd := range []string{
		"|C4K4K01", "|C4K4K05", "|C4K4K14", "|C4K4K2S",
		"|A4K4K0A3I1E", "|O4K4K00A01E0A", "|V4K4K8C1E1E0U", "|V4K4K001K0A1E",
	} {
		for _, style := range []string{"|=00000001", "|=00000003"} {
			in := style + cmd
			if !bytes.Equal(renderPix(t, "!"+in), renderPix(t, "!|W01"+in)) {
				t.Errorf("%s draws different pixels in XOR mode", in)
			}
		}
	}
}

// TestUndefinedWriteMode checks that only mode 01 is anything but normal. 74 and
// 75 are 256 and 257, which must not wrap to the two valid modes.
func TestUndefinedWriteMode(t *testing.T) {
	const setup, draw = "!|S0106|B0A0A8C8C|c09", "|L0A0A6M5A|C4K4K1E|X2020"
	want := renderPix(t, setup+draw)
	for _, mode := range []string{"02", "03", "04", "05", "74", "75", "ZZ"} {
		if !bytes.Equal(renderPix(t, setup+"|W"+mode+draw), want) {
			t.Errorf("mode %s doesn't draw like normal mode", mode)
		}
	}
	if bytes.Equal(renderPix(t, setup+"|W01"+draw), want) {
		t.Error("mode 01 draws like normal mode")
	}
}

// TestFloodBorderOutsidePalette checks that a border color that doesn't exist
// matches nothing. 7J is 271, which is 15 if truncated to a byte, and 74 is 256.
func TestFloodBorderOutsidePalette(t *testing.T) {
	for _, border := range []string{"0G", "73", "74", "7J", "ZZ"} {
		pix := renderPix(t, "!|c0F|C4K4K1E|S0105|F4K4K"+border)
		if n := bytes.Count(pix, []byte{5}); n != EGAWidth*EGAHeight {
			t.Errorf("border %s filled %d px, expected the whole canvas", border, n)
		}
	}
}
