// Package stockfonts holds the Borland BGI stroke fonts as distributed with
// Turbo Pascal and Turbo C.
//
// It is data only, and must not import bgifont. Staying dependency free is what
// lets bgifont's own tests use these fonts without an import cycle, and what lets
// a program that needs only the parser avoid linking the font data.
package stockfonts

import (
	"embed"
	"io/fs"
)

//go:embed *.chr
var files embed.FS

// FS returns a read-only filesystem holding the stock fonts, named in lowercase:
// bold.chr, euro.chr, goth.chr, lcom.chr, litt.chr, sans.chr, scri.chr, simp.chr,
// trip.chr and tscr.chr.
func FS() fs.FS {
	return files
}
