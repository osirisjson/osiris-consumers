// This file resolves text to glyphs of the embedded fonts
// (jetbrainsmono.go), encodes it as the Identity-H hex string a
// CIDFontType2 content stream operand requires, and tracks which glyphs
// a document drew, so writer.go can build a per-font width array and
// ToUnicode CMap from only those.
//
// Identity-H uses the glyph index itself as the character ID (CID),
// two bytes each, so a run of text becomes a hex string of 4-digit
// glyph indices. Measurement (font.go) and drawing both resolve a rune
// through glyphFor; otherwise the widths used to lay the text out would
// not match what gets drawn.
package pdf

import (
	"fmt"
	"strings"
)

// fontFor returns the embedded Regular or Bold instance.
func fontFor(bold bool) *ttfFont {
	if bold {
		return jetBrainsMonoBold
	}
	return jetBrainsMonoRegular
}

// glyphFor resolves r to the glyph actually drawn for it: a
// space's glyph for an ASCII control character, r's own glyph
// otherwise when the font has one, or '?' for anything else the font
// cannot represent. It returns the resolved rune alongside the glyph
// index, since that is the Unicode value a ToUnicode CMap must report
// for this glyph what is visually on the page, not what the caller
// originally asked for.
//
// The control-character check runs before the font's own cmap lookup: a
// TrueType cmap can carry a real glyph for a C0 control code, and
// drawing it would put an invisible character into the text a reader
// extracts, instead of the whitespace it stands for.
func glyphFor(r rune, bold bool) (gid uint16, resolved rune) {
	f := fontFor(bold)
	if r < 32 || r == 127 {
		if g, ok := f.glyphIndex(' '); ok {
			return g, ' '
		}
	}
	if g, ok := f.glyphIndex(r); ok {
		return g, r
	}
	if g, ok := f.glyphIndex('?'); ok {
		return g, '?'
	}
	return 0, r
}

// glyphHexString returns s's Identity-H content-stream operand
// a hex string of one 2-byte glyph index per rune, framed in angle
// brackets and records each glyph it used in usage so writer.go can
// build that weight's width array and ToUnicode CMap afterward.
func glyphHexString(usage *fontUsage, s string, bold bool) string {
	var b strings.Builder
	b.WriteByte('<')
	for _, r := range s {
		gid, resolved := glyphFor(r, bold)
		fmt.Fprintf(&b, "%04X", gid)
		usage.record(bold, gid, resolved)
	}
	b.WriteByte('>')
	return b.String()
}

// fontUsage accumulates, per weight, which glyphs a
// document actually drew and which Unicode value each one represents.
// writer.go uses this to build a CIDFontType2's /W width array and its
// ToUnicode CMap from only what the document references the font
// program itself is still embedded whole (jetbrainsmono.go), but the
// bookkeeping around it stays proportional to the document's own text,
// not the font's full few-thousand-glyph repertoire.
type fontUsage struct {
	glyphUnicode [2]map[uint16]rune
}

// newFontUsage returns an empty tracker.
func newFontUsage() *fontUsage {
	return &fontUsage{glyphUnicode: [2]map[uint16]rune{{}, {}}}
}

func weightIndex(bold bool) int {
	if bold {
		return 1
	}
	return 0
}

func (u *fontUsage) record(bold bool, gid uint16, r rune) {
	u.glyphUnicode[weightIndex(bold)][gid] = r
}

// glyphs returns the weight's recorded glyph-to-Unicode map, never
// nil (possibly empty, when that weight was never drawn).
func (u *fontUsage) glyphs(bold bool) map[uint16]rune {
	return u.glyphUnicode[weightIndex(bold)]
}
