// This file holds text measurement and the WinAnsiEncoding byte mapping.
// Page text is drawn with glyph indices (cidfont.go); WinAnsi applies
// only to the PDF's own literal strings, such as the document title,
// bookmark titles and link addresses.
package pdf

// face selects the weight a run of text is measured and drawn with; the
// zero value is JetBrains Mono Regular.
type face struct {
	bold bool
}

// winAnsiHigh maps the runes that WinAnsiEncoding places in 0x80..0x9F
// (the range where CP1252 departs from Latin-1) to their byte. Every
// other rune in 0xA0..0xFF encodes as itself.
var winAnsiHigh = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84,
	'…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88,
	'‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C,
	'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93,
	'”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97,
	'˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B,
	'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// encodeRune returns r's WinAnsiEncoding byte, and whether r is
// representable at all. An unrepresentable rune becomes '?' rather
// than being dropped: a reader must never silently lose a character.
//
// An ASCII control character becomes a space instead, as in page text
// (glyphFor, cidfont.go): a tab or a stray carriage return inside a
// document's own string value is whitespace in intent turning it
// into a space keeps words apart, where '?' would read as data the
// document never carried.
func encodeRune(r rune) (byte, bool) {
	switch {
	case r < 32 || r == 127:
		return ' ', true
	case r <= 126:
		return byte(r), true
	case r >= 0xA0 && r <= 0xFF:
		return byte(r), true
	}
	if b, ok := winAnsiHigh[r]; ok {
		return b, true
	}
	return '?', false
}

// runeWidth returns the advance width, in 1/1000 units, of the glyph
// drawn for r. It resolves r exactly as drawing does, so measured and
// drawn text never disagree.
func runeWidth(r rune, f face) int {
	gid, _ := glyphFor(r, f.bold)
	return fontFor(f.bold).advanceWidth1000(gid)
}

// textWidth returns s's rendered width in points at size for f.
func textWidth(s string, size float64, f face) float64 {
	total := 0
	for _, r := range s {
		total += runeWidth(r, f)
	}
	return float64(total) * size / 1000
}
