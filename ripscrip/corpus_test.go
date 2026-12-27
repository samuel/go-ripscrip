package ripscrip

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// update rewrites the checked-in expectations: the corpus manifest and the .rip
// files the writer tests generate. Run it after a deliberate change, and read the
// diff before committing it:
//
//	go test ./ripscrip/ -run TestCorpus -update
//	go test ./ripscrip/ -run TestWriter -update
var update = flag.Bool("update", false, "rewrite the corpus manifest and writer fixtures instead of checking them")

const (
	corpusManifest = "../testdata/corpus.sha256"
	corpusSlow     = time.Second
)

// corpusDirs are searched for .rip files, relative to this package. Only the
// basic_* files are distributed with the repository, so the subdirectories may be
// absent.
var corpusDirs = []string{"../testdata", "../testdata/bad", "../testdata/largetests"}

// TestCorpus renders every file in the corpus and compares a hash of the result
// against a checked-in manifest.
//
// Only 16 of the ~80 corpus files have golden images, so most of the corpus used
// to be covered by nothing: testdata/fiero.rip rendered as a near-blank canvas
// for a long time without any test noticing. Hashes cover every file for the size
// of one text file, at the cost of telling you only that a render changed, not
// how. Use -save to write the new image to testout/ when one does.
//
// The manifest also records files that fail to parse, so a file that starts or
// stops erroring is a visible change rather than a silent one.
//
// Third-party art that isn't present is logged and left unchecked.
func TestCorpus(t *testing.T) {
	got := make(map[string]string)
	var slow []string
	for _, path := range corpusFiles(t) {
		name := corpusName(path)
		start := time.Now()
		img, err := renderCorpusFile(t, path, false)
		if d := time.Since(start); d > corpusSlow {
			slow = append(slow, fmt.Sprintf("%s took %s", name, d))
		}
		switch {
		case err != nil:
			got[name] = "error: " + err.Error()
		default:
			got[name] = hashImage(img)
		}
	}
	// The viewport option changes what three files render, so pin both ways.
	for _, p := range viewportImages {
		path := "../testdata/" + p.name + ".rip"
		if _, ok := got[corpusName(path)]; !ok {
			continue // not present, reported below
		}
		img, err := renderCorpusFile(t, path, true)
		if err != nil {
			t.Fatalf("%s with the viewport enabled: %s", p.name, err)
		}
		got[corpusName(path)+" [viewport]"] = hashImage(img)
	}

	for _, s := range slow {
		t.Logf("slow: %s", s)
	}

	if *update {
		// Keep the entries for art that isn't present here. Drop the line by hand
		// when removing a file from the corpus.
		if _, err := os.Stat(corpusManifest); err == nil {
			for name, hash := range readManifest(t) {
				if _, ok := got[name]; !ok {
					t.Logf("%s was not rendered, keeping its manifest entry", name)
					got[name] = hash
				}
			}
		}
		writeManifest(t, got)
		t.Logf("wrote %s with %d entries", corpusManifest, len(got))
		return
	}

	want := readManifest(t)
	for name, hash := range got {
		switch w, ok := want[name]; {
		case !ok:
			t.Errorf("%s is not in the manifest; rerun with -update", name)
		case w != hash:
			t.Errorf("%s rendered differently:\n  manifest %s\n  got      %s", name, w, hash)
		}
	}
	var absent int
	for name := range want {
		if _, ok := got[name]; ok {
			continue
		}
		if strings.HasPrefix(name, "testdata/basic_") {
			t.Errorf("%s is in the manifest but was not rendered", name)
			continue
		}
		absent++
	}
	if absent > 0 {
		t.Logf("%d of %d manifest entries not checked: third-party art is not distributed with the repository", absent, len(want))
	}
}

func corpusFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, dir := range corpusDirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) && dir != corpusDirs[0] {
			continue
		}
		if err != nil {
			t.Fatalf("Failed to read %s: %s", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".rip") {
				continue
			}
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no corpus files found")
	}
	return files
}

// corpusName is the manifest key: the path without the leading "../".
func corpusName(path string) string {
	return filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../"))
}

func renderCorpusFile(t *testing.T, path string, viewport bool) (img *image.Paletted, err error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("Failed to open %s: %s", path, err)
	}
	defer f.Close()
	// A panic here is a bug worth reporting as a test failure with the file name
	// attached, rather than taking down the whole run with no context.
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", path, r)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return Render(f, WithViewport(viewport))
}

func hashImage(img *image.Paletted) string {
	sum := sha256.Sum256(img.Pix)
	return hex.EncodeToString(sum[:])
}

func readManifest(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(corpusManifest)
	if err != nil {
		t.Fatalf("Failed to read %s (create it with -update): %s", corpusManifest, err)
	}
	want := make(map[string]string)
	for line := range strings.SplitSeq(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, hash, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("malformed manifest line %q", line)
		}
		want[name] = hash
	}
	return want
}

func writeManifest(t *testing.T, got map[string]string) {
	t.Helper()
	names := make([]string, 0, len(got))
	for name := range got {
		names = append(names, name)
	}
	sort.Strings(names)

	var sb strings.Builder
	sb.WriteString("# sha256 of the rendered pixels for every corpus file, checked by TestCorpus.\n")
	sb.WriteString("# Regenerate with: go test ./ripscrip/ -run TestCorpus -update\n")
	for _, name := range names {
		fmt.Fprintf(&sb, "%s  %s\n", name, got[name])
	}
	if err := os.MkdirAll(filepath.Dir(corpusManifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corpusManifest, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
