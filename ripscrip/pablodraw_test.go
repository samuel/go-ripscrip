package ripscrip

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// divergence is a corpus file this renderer deliberately renders differently from
// PabloDraw, with the reason. A file listed here must still differ: a divergence
// that quietly disappears means the reasoning below no longer applies and should
// be revisited, not silently accepted.
type divergence struct {
	file   string
	reason string
}

var pabloDivergences = []divergence{
	// Deliberate: this renderer is right. See DIVERGENCES.md.
	{"testdata/11fv.rip", "EraseWindow: PabloDraw clears the whole screen, we ignore it"},
	{"testdata/perseid.rip", "EraseWindow: PabloDraw clears the whole screen, we ignore it"},
	{"testdata/vote.rip", "EraseWindow: PabloDraw clears the whole screen, we ignore it"},
	{"testdata/ghost.rip", "EraseWindow: PabloDraw clears the whole screen, we ignore it"},
	{"testdata/fiero.rip", "line thickness 0: PabloDraw draws nothing, we treat it as 1"},

	// Won't fix: the vertex sits exactly on .5 and the last bit of .NET's
	// Math.Exp/Math.Log decides it. No rounding rule reproduces PabloDraw's
	// choices — ties-to-even matches these two but drops parity from 82 to 49.
	{"testdata/garfield.rip", "Bezier vertex tie at y=114.5"},
	{"testdata/soccer.rip", "Bezier vertex tie at x=118.5"},

	// Unresolved: PabloDraw is probably right. Each needs its own diagnosis.
	{"testdata/leaves.rip", "PutImage, probably downstream of another primitive"},
	{"testdata/prelog.rip", "we draw nothing where PabloDraw draws; stroke font 7"},
	{"testdata/postrip.rip", "FilledPolygon edges"},
	{"testdata/no-l.rip", "flood fill extent"},
	{"testdata/capitol.rip", "FilledPolygon edges"},
	{"testdata/posada.rip", "flood fill extent"},
	{"testdata/flight.rip", "one pixel at an exact Bezier vertex, not a tie"},
}

// pabloDrawBinary finds PabloDraw, preferring $PABLODRAW.
func pabloDrawBinary() string {
	if p := os.Getenv("PABLODRAW"); p != "" {
		return p
	}
	p := filepath.Join("/Applications", "PabloDraw.app", "Contents", "MacOS", "PabloDraw")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p = filepath.Join(home, "Applications", "PabloDraw.app", "Contents", "MacOS", "PabloDraw")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// TestPabloDrawParity renders every corpus file with both this library and
// PabloDraw and compares the results.
//
// PabloDraw is the implementation this package is a port of, so it is the closest
// thing to a reference available — the golden images in testdata/ are its output.
// It has to be installed locally, so this test skips when it isn't; the corpus
// hashes in TestCorpus are what guard the same ground on CI.
//
// The comparison uses the same tolerance as the golden tests, which absorbs the
// palette difference: PabloDraw scales the EGA palette by 4 (0/84/168/252) where
// this package uses 255/3 (0/85/170/255).
func TestPabloDrawParity(t *testing.T) {
	bin := pabloDrawBinary()
	if bin == "" {
		t.Skip("PabloDraw not found; set PABLODRAW to its path to run this")
	}

	expected := make(map[string]string, len(pabloDivergences))
	for _, d := range pabloDivergences {
		expected[d.file] = d.reason
	}

	dir := t.TempDir()
	var matched, differed int
	var unexpected []string

	for _, path := range corpusFiles(t) {
		name := corpusName(path)
		if strings.HasPrefix(name, "testdata/bad/") {
			continue // these don't parse; TestRenderMalformed covers them
		}
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(dir, strings.ReplaceAll(name, "/", "_")+".png")
			cmd := exec.Command(bin, "--convert", path, "--out", out)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Skipf("PabloDraw failed to convert: %s\n%s", err, b)
			}
			ref, err := os.Open(out)
			if err != nil {
				t.Skipf("PabloDraw produced no output: %s", err)
			}
			defer ref.Close()
			want, _, err := image.Decode(ref)
			if err != nil {
				t.Fatalf("decoding PabloDraw output: %s", err)
			}

			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := Render(f)
			if err != nil {
				t.Fatalf("render: %s", err)
			}
			if got.Bounds() != want.Bounds() {
				t.Fatalf("bounds %v, PabloDraw %v", got.Bounds(), want.Bounds())
			}

			var diff int
			var first image.Point
			for y := range got.Bounds().Dy() {
				for x := range got.Bounds().Dx() {
					if cmpColor(got.At(x, y), want.At(x, y)) {
						continue
					}
					if diff == 0 {
						first = image.Pt(x, y)
					}
					diff++
				}
			}

			reason, isKnown := expected[name]
			switch {
			case diff == 0 && isKnown:
				t.Errorf("matches PabloDraw but is listed as a divergence (%s); remove it from pabloDivergences", reason)
			case diff == 0:
				matched++
			case isKnown:
				differed++
				t.Logf("differs by %d px as expected: %s", diff, reason)
			default:
				differed++
				unexpected = append(unexpected, fmt.Sprintf("%s (%d px, first at %v)", name, diff, first))
				t.Errorf("differs from PabloDraw by %d px, first at %v; fix it or add it to pabloDivergences", diff, first)
			}
		})
	}

	sort.Strings(unexpected)
	t.Logf("parity: %d matched, %d differed (%d expected, %d not)",
		matched, differed, len(pabloDivergences), len(unexpected))
	for _, u := range unexpected {
		t.Logf("  unexpected: %s", u)
	}
}
