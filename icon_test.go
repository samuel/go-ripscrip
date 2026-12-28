package ripscrip

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// specIcon is the worked example from the 1.54 spec's icon file format section
// (docs/ripsc154/ripscrip.txt, "RIPscrip ICON FILE FORMAT SPECIFICATION"): a 6x2
// image, its bit planes, and the exact bytes they pack into. Using the spec's own
// numbers makes this an independent check rather than a snapshot of our output.
//
// One correction: the spec's last byte is printed as "H: 11010100 = C4h", and
// those disagree — 11010100 is D4h. The binary is the one consistent with the
// pixel values the same example starts from, so the hex is a typo and D4 is used
// here. With C4 the fourth pixel of the second row decodes as 2 where the example
// says 3.
var (
	specIcon = []byte{
		0x05, 0x00, // width  6-1
		0x01, 0x00, // height 2-1
		0x0C, 0x14, 0x24, 0x44, // scan line 0, bit planes 3, 2, 1, 0
		0x20, 0x40, 0x98, 0xD4, // scan line 1
		0x00, // trash byte
	}
	specIconPixels = [2][6]byte{
		{0x00, 0x01, 0x02, 0x04, 0x08, 0x0F},
		{0x03, 0x05, 0x08, 0x03, 0x02, 0x01},
	}
)

func TestDecodeIcon(t *testing.T) {
	im, err := decodeIcon(specIcon)
	if err != nil {
		t.Fatalf("decodeIcon: %s", err)
	}
	if w, h := im.Bounds().Dx(), im.Bounds().Dy(); w != 6 || h != 2 {
		t.Fatalf("decoded %dx%d, expected 6x2", w, h)
	}
	for y, row := range specIconPixels {
		for x, want := range row {
			if got := im.ColorIndexAt(x, y); got != want {
				t.Errorf("pixel (%d,%d) is index %d, expected %d", x, y, got, want)
			}
		}
	}
}

// TestDecodeIconMalformed checks that a corrupt icon is an error, never a panic
// or a huge allocation. The header is four bytes and can claim 65536x65536.
func TestDecodeIconMalformed(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"header only", specIcon[:4]},
		{"short header", specIcon[:3]},
		{"truncated pixels", specIcon[:8]},
		{"one byte short", specIcon[:len(specIcon)-2]},
		{"too wide", []byte{0xFF, 0xFF, 0x00, 0x00}},
		{"too tall", []byte{0x00, 0x00, 0xFF, 0xFF}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeIcon(tc.data); err == nil {
				t.Errorf("decodeIcon(%d bytes) succeeded, expected an error", len(tc.data))
			}
		})
	}
	// The trash byte is optional in practice: files in the wild have been seen
	// both with and without it, and it holds nothing.
	if _, err := decodeIcon(specIcon[:len(specIcon)-1]); err != nil {
		t.Errorf("decodeIcon without the trash byte: %s", err)
	}
	if _, err := decodeIcon(specIcon[:4]); !errors.Is(err, errShortIcon) {
		t.Errorf("a header-only icon should wrap errShortIcon, got %v", err)
	}
}

// loadIconRIP draws an icon at (10,10) in copy mode, with clipboard capture off.
// Arguments are x:2 y:2 mode:2 clipboard:1 res:2, then the filename; res is "10"
// because the spec says this reserved field should be set to that.
const loadIconRIP = "!|1I0A0A00010"

func TestLoadIcon(t *testing.T) {
	fsys := fstest.MapFS{"button.icn": {Data: specIcon}}
	img, err := Render(t.Context(), strings.NewReader(loadIconRIP+"button"), WithIconFS(fsys))
	if err != nil {
		t.Fatalf("Render: %s", err)
	}
	// The icon's own pixels, stamped at (10,10). Index 0 is background, so the
	// two 0x00 pixels in the example are indistinguishable from the canvas.
	for y, row := range specIconPixels {
		for x, want := range row {
			if got := img.ColorIndexAt(10+x, 10+y); got != want {
				t.Errorf("pixel (%d,%d) is index %d, expected %d", 10+x, 10+y, got, want)
			}
		}
	}
}

// TestLoadIconResolution covers the two ways the name in the file differs from
// the name on disk: a missing .ICN extension, and DOS-era upper case.
func TestLoadIconResolution(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		request string
		found   bool
	}{
		{name: "exact", file: "button.icn", request: "button.icn", found: true},
		{name: "extension appended", file: "button.icn", request: "button", found: true},
		{name: "upper case on disk", file: "BUTTON.ICN", request: "button.icn", found: true},
		{name: "mixed case both ways", file: "Button.Icn", request: "BUTTON.ICN", found: true},
		{name: "other extension kept", file: "button.img", request: "button.img", found: true},
		{name: "missing", file: "button.icn", request: "missing.icn"},
		{name: "path rejected", file: "button.icn", request: "icons/button.icn"},
		{name: "dos path rejected", file: "button.icn", request: `..\button.icn`},
		{name: "empty name", file: "button.icn", request: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{tc.file: {Data: specIcon}}
			img, err := Render(t.Context(), strings.NewReader(loadIconRIP+tc.request), WithIconFS(fsys))
			if err != nil {
				t.Fatalf("Render: %s", err)
			}
			// Pixel (15,10) is the icon's index 15, and nothing else draws.
			drawn := img.ColorIndexAt(15, 10) == 0x0F
			if drawn != tc.found {
				t.Errorf("icon drawn = %v, expected %v", drawn, tc.found)
			}
		})
	}
}

// TestLoadIconWithoutFS checks the default: no icon FS means the command is
// parsed and draws nothing, which is what PabloDraw does, so a scene that loads
// icons still renders the rest of itself.
func TestLoadIconWithoutFS(t *testing.T) {
	img, err := Render(t.Context(), strings.NewReader(loadIconRIP+"button"))
	if err != nil {
		t.Fatalf("Render: %s", err)
	}
	for _, b := range img.Pix {
		if b != 0 {
			t.Fatal("something was drawn without an icon FS")
		}
	}
}

// TestLoadIconClipboard checks that the clipboard flag captures the icon, so a
// later RIP_PUT_IMAGE can stamp it again.
func TestLoadIconClipboard(t *testing.T) {
	fsys := fstest.MapFS{"button.icn": {Data: specIcon}}
	// Load with clipboard=1 at (10,10), then put the clipboard at (30,30).
	const rip = "!|1I0A0A00110button\n!|1P0U0U000"
	img, err := Render(t.Context(), strings.NewReader(rip), WithIconFS(fsys))
	if err != nil {
		t.Fatalf("Render: %s", err)
	}
	for y, row := range specIconPixels {
		for x, want := range row {
			if got := img.ColorIndexAt(30+x, 30+y); got != want {
				t.Errorf("pasted pixel (%d,%d) is index %d, expected %d", 30+x, 30+y, got, want)
			}
		}
	}
}
