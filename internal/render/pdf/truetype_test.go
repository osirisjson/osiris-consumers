// Tests for the hand-rolled TTF parser, against the two real embedded
// JetBrains Mono files not a synthetic font, so these are the actual
// bytes writer.go will put in a PDF's FontFile2 stream.
package pdf

import (
	"bytes"
	"testing"
)

func TestEmbeddedFontParsesWithSaneMetrics(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    *ttfFont
	}{
		{"Regular", jetBrainsMonoRegular},
		{"Bold", jetBrainsMonoBold},
	} {
		f := tc.f
		if f.unitsPerEm == 0 {
			t.Errorf("%s: unitsPerEm is 0", tc.name)
		}
		if f.numGlyphs < 1000 {
			t.Errorf("%s: numGlyphs = %d, implausibly low for JetBrains Mono", tc.name, f.numGlyphs)
		}
		if len(f.widths) != f.numGlyphs {
			t.Errorf("%s: got %d widths, want %d (one per glyph)", tc.name, len(f.widths), f.numGlyphs)
		}
		if f.ascent <= 0 || f.descent >= 0 {
			t.Errorf("%s: ascent/descent look wrong: %d/%d", tc.name, f.ascent, f.descent)
		}
		if len(f.cmap) < 200 {
			t.Errorf("%s: cmap has only %d entries, expected broad Latin coverage", tc.name, len(f.cmap))
		}
	}
}

func TestEmbeddedFontResolvesASCIILetters(t *testing.T) {
	for _, r := range []rune{'A', 'W', 'i', 'g', '0', ' ', '?'} {
		gid, ok := jetBrainsMonoRegular.glyphIndex(r)
		if !ok {
			t.Errorf("Regular: no glyph for %q", r)
			continue
		}
		if gid == 0 {
			t.Errorf("Regular: %q resolved to glyph 0 (.notdef)", r)
		}
	}
}

// TestEmbeddedFontIsMonospaced: every printable ASCII character has the
// same advance in both weights, so table columns line up.
func TestEmbeddedFontIsMonospaced(t *testing.T) {
	for _, bold := range []bool{false, true} {
		for r := rune(' '); r <= '~'; r++ {
			if _, ok := fontFor(bold).glyphIndex(r); !ok {
				t.Errorf("bold=%v: no glyph for %q", bold, r)
			}
			if w := runeWidth(r, face{bold: bold}); w != 600 {
				t.Errorf("bold=%v: %q is %d units wide, want 600", bold, r, w)
			}
		}
	}
}

// TestEmbeddedRegularAndBoldAreDistinctFontPrograms: both weights share
// every advance width, so only the font programs tell them apart.
func TestEmbeddedRegularAndBoldAreDistinctFontPrograms(t *testing.T) {
	if bytes.Equal(jetBrainsMonoRegularTTF, jetBrainsMonoBoldTTF) {
		t.Fatal("Regular and Bold embed the same font program")
	}
}

func TestEmbeddedFontHasNoGlyphForUnrepresentableCJK(t *testing.T) {
	if _, ok := jetBrainsMonoRegular.glyphIndex('中'); ok {
		t.Error("JetBrains Mono unexpectedly has a glyph for a CJK code point")
	}
}

func TestParseTTFRejectsGarbage(t *testing.T) {
	if _, err := parseTTF([]byte("not a font")); err == nil {
		t.Fatal("parsing a non-font byte string was accepted")
	}
}

func TestParseTTFRejectsTruncatedHeader(t *testing.T) {
	if _, err := parseTTF(jetBrainsMonoRegularTTF[:40]); err == nil {
		t.Fatal("a truncated font was accepted")
	}
}
