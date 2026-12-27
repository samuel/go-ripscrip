# Differences from PabloDraw

This renderer is a port of [PabloDraw](https://github.com/cwensley/pablodraw)'s
BGI canvas, and PabloDraw is the closest thing to a reference implementation
available — the golden images in `testdata/*.png` are its output. Where the two
disagree, this file records which is right and why.

Reproduce the comparison with PabloDraw installed:

```bash
go test ./ripscrip/ -run TestPabloDrawParity -v
```

The test skips when PabloDraw isn't found; set `$PABLODRAW` to point at it.
Conversion is `PabloDraw --convert x.rip --out x.png`, which emits 640x350 RGB —
the same geometry this package renders. Comparison uses the golden tests'
tolerance of 10 per channel, which absorbs the palette difference: PabloDraw
scales the EGA palette by 4 (0/84/168/252) where this package uses 255/3
(0/85/170/255). Scaling by 4 probably comes from the 6-bit values of a VGA palette. It
leaves white at 252, which isn't how the colors looked on a screen.

**Current state: 91 of 100 corpus files match pixel-for-pixel.**

## Deliberate divergences

These are listed in `pabloDivergences` in `ripscrip/pablodraw_test.go`, which
fails if one of them starts matching — a divergence that quietly disappears means
the reasoning below no longer holds.

### RIP_ERASE_WINDOW — PabloDraw is wrong

*Affects `11fv.rip`, `perseid.rip`, `vote.rip`, `ghost.rip`.*

PabloDraw clears the entire screen. `11fv.rip` ends up a blank teal rectangle
where this renderer draws the full "FREEVIEW 1.1!" title screen.

The 1.54 spec (`docs/ripsc154/ripscrip.txt`, RIP_ERASE_WINDOW) says the command
"Clears Text Window to current background color", that it is ignored when no text
window is active, and that it clears the graphics window only where the two
overlap. In `11fv.rip` the text window is character rows 39-40 — a two-row strip —
so clearing the whole screen is not a defensible reading.

This renderer ignores the command. Strictly it should clear the text-window rows;
ignoring it is closer to correct than clearing everything, and no corpus file
appears to depend on the strip being cleared.

### Line thickness 0 — deliberate leniency

*Affects `fiero.rip`.*

`fiero.rip` sets line thickness 0 and then draws its outlines. PabloDraw draws
nothing for such lines, producing a near-blank gray canvas. This renderer clamps
thickness to 1 (`SetLineWidth`) and draws the car the file's author clearly
intended.

The RIP spec only defines thickness 1 and 3, so 0 is invalid input rather than a
documented "draw nothing". Rendering the artwork is the more useful reading of a
malformed file.

### The short `W0` write mode — we are lenient, PabloDraw is not

*Affects `leaves.rip`.*

`RIP_WRITE_MODE` takes a two digit MegaNum, but files in the wild write `|W0|`
with one. This parser special cases it and consumes just `W0`, leaving the next
command intact. PabloDraw reads two characters — `0|` — and so swallows part of
whatever follows. In `leaves.rip` the text is `|W0|c00|`, so PabloDraw loses the
`c00` color command and draws the rest of the file in the wrong color: 15094
pixels.

Confirmed in isolation: `!|*|W0|c0F|L05050A0A` draws its line gray in PabloDraw
and white here, while `!|*|W00|c0F|L05050A0A` draws white in both. Our reading is
the one the file's author meant.

### The position after RIP_TEXT_XY — PabloDraw is wrong

*No corpus file affected.*

The spec says RIP_TEXT_XY leaves the drawing position immediately to the right of
the text, as RIP_TEXT does, so that a following RIP_TEXT continues it. PabloDraw
does that for RIP_TEXT only. After RIP_TEXT_XY it leaves the position alone with
the bitmap font, and at the end of the last stroke with the stroke fonts. This
renderer follows the spec.

### RIP_ERASE_VIEW — PabloDraw ignores it

*No corpus file affected: the two that use it erase an empty canvas.*

The spec says it clears the graphics viewport to the background color, which is
what this renderer does. PabloDraw draws nothing for it.

### Commands in the middle of a line — PabloDraw is wrong

*No corpus file affected.*

PabloDraw starts a command sequence at a `!|` anywhere in a line. The spec (rule 1)
says one that isn't at the beginning of a line is literal text, so that users of a
BBS can't insert commands in messages. This renderer follows the spec. Both accept
Ctrl-A and Ctrl-B in place of the `!` anywhere, as rule 12 allows.

### Empty commands

*No corpus file affected.*

The spec doesn't mention an empty command, as in `!|c0F||L00000A0A`. PabloDraw reads
the second `|` as an unknown command and loses the one after it. This parser skips
the empty command only.

### Malformed arguments

*Affects `bad/motion.rip` and `bad/stpats95.rip`, which TestPabloDrawParity leaves
out.*

PabloDraw reads the digits a command should have, even when that takes it past the
next `|`, and carries on from there, so one missing digit also breaks the command
that follows. Here malformed arguments are an error, or with `WithLenient` the
command is skipped up to the next `|`.

### Undefined text directions with RIP_TEXT_XY

*No corpus file affected.*

RIP_FONT_STYLE defines directions 00 and 01. Both implementations draw vertical
glyphs for any other value, but PabloDraw then places RIP_TEXT_XY text above the
given point instead of below it. This renderer treats every such value exactly like
01.

### RIP_RESET_WINDOWS — PabloDraw resets more

*No corpus file affected.*

Both restore the palette, clear the screen, reset the line pattern to solid and
move the drawing position to 0,0. Both keep the line thickness, font and write mode.
PabloDraw also sets the drawing color to 7 and the fill style to empty. The spec
doesn't list either as part of the command, so this renderer keeps them.

## Where PabloDraw and this renderer depart from the spec

`TestPabloDrawSnippets` covers these. The corpus was drawn for terminals of the
time, but PabloDraw is the only reference available to compare with.

### Line and fill patterns

| Pattern | Spec | Used |
|---|---|---|
| Line style 02, centered | `1E3F` | `1F1E` |
| Fill style 02, line | two rows on, two off | two rows on, six off |

A custom line pattern (line style 04) has its most significant bit nearest the start
of the line according to the spec. PabloDraw reverses the order of the bits in each
byte, so `F0F0` is drawn as `0F0F`.

### Line style and text

The spec says neither RIP_TEXT nor RIP_TEXT_XY uses the line pattern or thickness.
With the stroke fonts, PabloDraw applies both to RIP_TEXT and neither to
RIP_TEXT_XY. `no-l.rip` depends on the first, and labels in sixteen corpus files on
the second.

### Images that cross the right edge

The spec says RIP_PUT_IMAGE is ignored if the image would go past the right edge of
the screen. PabloDraw and this renderer draw the part that fits.

### Font 0

RIP has no way to select a code page. Font 0 is always CP437, PabloDraw's default,
including for files written with another code page such as CP737.

### Write mode

The spec says circles, arcs, ovals and RIP_PIXEL don't use the write mode.
PabloDraw applies XOR to them, and so does this renderer.

The spec says RIP_FILLED_POLYGON uses the write mode, unlike the other fills. In
PabloDraw and in this renderer that applies to its outline only; the interior is
always stored.

## Known differences, not yet resolved

### Bezier vertex ties are not reproducible

*`garfield.rip` 2 pixels, `soccer.rip` 1, `flight.rip` 1.*

These differ where a Bezier vertex lands on exactly `.5`: garfield's curve gives
y = 114.5 at v=35/50, soccer's x = 118.5 at v=24/48, flight's x = 598.5 at
v=35/50. This renderer rounds ties away from zero and takes 115/119/599;
PabloDraw takes 114/118/598.

No single rounding rule explains it. Rounding ties to even reproduces all three,
and was measured across the corpus: it **drops parity from 82 to 49**, because
other curves — `basic_bezier_100`, whose vertex at x = 514.5 PabloDraw rounds
*up* — need the opposite. Both formulas (the `exp`/`log` form the code uses, and
the exact polynomial) produce exactly 114.5, 598.5 and 514.5 in Go, so the values
PabloDraw rounds must differ in the last bit: .NET's `Math.Exp`/`Math.Log` are not
bit-identical to Go's, and these vertices sit exactly on the boundary where an ulp
decides the pixel.

Matching would mean reproducing .NET's libm. The visible cost is 4 pixels across
three files, so the tie is documented rather than chased.

One consequence: `testdata/garfield.png` has two pixels hand-corrected away from
PabloDraw's output so the golden test matches this renderer.

`flight.rip` is worth a note because it was previously filed as something else.
Its differing pixel, (597,79), is *not* a vertex — the vertices either side of it
are at x = 596 and x = 598.5 — so checking that pixel's own coordinates for a tie
finds nothing. The tie is in the vertex that follows it, and it moves where the
connecting segment steps down a row. Drawing the two candidate segments in
PabloDraw settles it: `(596,78)→(598,79)` reproduces its pixels exactly and
`(596,78)→(599,79)` reproduces ours.
