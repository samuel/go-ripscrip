package ripscrip

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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

	{"testdata/leaves.rip", "short W0 write mode: we consume one digit, PabloDraw two"},

	// Won't fix: the vertex sits exactly on .5 and the last bit of .NET's
	// Math.Exp/Math.Log decides it. No rounding rule reproduces PabloDraw's
	// choices — ties-to-even matches these three but drops parity from 82 to 49.
	{"testdata/garfield.rip", "Bezier vertex tie at y=114.5"},
	{"testdata/soccer.rip", "Bezier vertex tie at x=118.5"},
	{"testdata/flight.rip", "Bezier vertex tie at x=598.5"},
}

// maxPabloDraw limits how many PabloDraw processes run at once.
const maxPabloDraw = 4

var pabloDrawSem = make(chan struct{}, maxPabloDraw)

// pabloDrawDiff renders the RIP file at path with this package and with
// PabloDraw. It returns the number of pixels that differ and the first of them.
func pabloDrawDiff(t *testing.T, bin, path string) (diff int, first image.Point) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.png")
	cmd := exec.Command(bin, "--convert", path, "--out", out)
	pabloDrawSem <- struct{}{}
	b, err := cmd.CombinedOutput()
	<-pabloDrawSem
	if err != nil {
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
	got, err := Render(t.Context(), f)
	if err != nil {
		t.Fatalf("render: %s", err)
	}
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds %v, PabloDraw %v", got.Bounds(), want.Bounds())
	}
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
	return diff, first
}

// pabloDrawBinary finds PabloDraw, preferring $PABLODRAW.
func pabloDrawBinary() string {
	if p := os.Getenv("PABLODRAW"); p != "" {
		return p
	}
	p := "/Applications/PabloDraw.app/Contents/MacOS/PabloDraw"
	if _, err := os.Stat(p); err == nil {
		return p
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
//
// Each conversion starts a PabloDraw process, so they run in parallel up to
// maxPabloDraw at a time.
func TestPabloDrawParity(t *testing.T) {
	bin := pabloDrawBinary()
	if bin == "" {
		t.Skip("PabloDraw not found; set PABLODRAW to its path to run this")
	}

	expected := make(map[string]string, len(pabloDivergences))
	for _, d := range pabloDivergences {
		expected[d.file] = d.reason
	}

	var mu sync.Mutex
	var matched, differed int
	var unexpected []string

	// Cleanup runs once the parallel subtests have finished.
	t.Cleanup(func() {
		sort.Strings(unexpected)
		t.Logf("parity: %d matched, %d differed (%d not expected)", matched, differed, len(unexpected))
		for _, u := range unexpected {
			t.Logf("  unexpected: %s", u)
		}
	})

	for _, path := range corpusFiles(t) {
		name := corpusName(path)
		if strings.HasPrefix(name, "testdata/bad/") {
			continue // these don't parse; TestCorpus pins their errors
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			diff, first := pabloDrawDiff(t, bin, path)

			reason, isKnown := expected[name]
			mu.Lock()
			defer mu.Unlock()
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
}

// TestPabloDrawSnippets compares short scenes with PabloDraw. They cover cases
// that no corpus file uses.
func TestPabloDrawSnippets(t *testing.T) {
	bin := pabloDrawBinary()
	if bin == "" {
		t.Skip("PabloDraw not found; set PABLODRAW to its path to run this")
	}
	const (
		text       = "|m2S46|TAbg|c0C|TCd|c0A|Tx"
		background = "|S0106|B0A0A8C8C"
		fills      = "|S0903|B20205050|p0350508A3A3A8A|o4K4K1E0U|I2S6O0A3I1E|S0105|F4K4K0F"
		curves     = "|C4K4K1E|A4K4K0A3I14|V4K4K8C1E1E0U|Z05052S2S05206A6A0A|R20205050"
	)
	for _, tc := range []struct{ name, rip string }{
		{"text bitmap horizontal", "|Y00000200" + text},
		{"text bitmap vertical", "|Y00010200" + text},
		{"text stroke horizontal", "|Y01000400" + text},
		{"text stroke vertical", "|Y01010400" + text},
		{"text small scaled", "|Y02000200" + text},
		{"text thick", "|Y03000400|=00000003" + text},
		{"text undefined direction", "|Y00020200" + text},
		{"text after reset", "|m2S46|*|c0F|TAbg"},
		{"XOR fills", background + "|W01" + fills},
		{"XOR curves", background + "|W01" + curves},
		{"XOR thick curves", background + "|=00000003|W01" + curves},
		{"write mode 02", background + "|W02" + curves + fills},
		{"write mode 03", background + "|W03" + curves + fills},
		{"write mode 04", background + "|W04" + curves + fills},
		{"write mode 257", background + "|W75" + curves + fills},
		{"line style centered", "|=02000001|L0A0A6M5A"},
		{"line style custom", "|=041BLD01|L0A0A6M0A|L0A0A0A5A"},
		{"fill style line", "|S0203|B0A0A5050"},
		{"text thick at a position", "|Y03000400|=00000003|@2S46Abg"},
		{"line style after reset", "|=01000003|*|c0F|L0A0A6M0A"},
		{"put image past the right edge", "|S0103|B00002020|1C000020200|1PGK0A000"},
		{"flood border 256", "|C4K4K1E|S0105|F4K4K74"},
		{"flood border 271", "|C4K4K1E|S0105|F4K4K7J"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "in.rip")
			if err := os.WriteFile(path, []byte("!|*|c0F"+tc.rip+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if diff, first := pabloDrawDiff(t, bin, path); diff != 0 {
				t.Errorf("differs from PabloDraw by %d px, first at %v", diff, first)
			}
		})
	}
}
