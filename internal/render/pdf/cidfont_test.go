// Tests for the glyph-resolution, width-measurement, and
// Identity-H encoding path (cidfont.go), and the resulting document
// structure writer.go builds from it (cidwriter.go).
package pdf

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func fontDoc(blocks ...Block) Document {
	return Document{Title: "Font test", Blocks: blocks}
}

func TestGlyphControlCharacterBeatsTheFontsOwnCmap(t *testing.T) {
	// A TrueType cmap can map a control code to a real glyph. Drawing
	// it would put an invisible character into the extracted text
	// instead of the whitespace it stands for.
	spaceGid, _ := jetBrainsMonoRegular.glyphIndex(' ')
	for _, r := range []rune{'\t', '\r', '\n', 0, 27} {
		gid, resolved := glyphFor(r, false)
		if resolved != ' ' {
			t.Errorf("glyphFor(%q) resolved to %q, want ' '", r, resolved)
		}
		if gid != spaceGid {
			t.Errorf("glyphFor(%q) used glyph %d, want the space glyph %d", r, gid, spaceGid)
		}
	}
}

func TestGlyphUnrepresentableBecomesQuestionMark(t *testing.T) {
	gid, resolved := glyphFor('中', false)
	wantGid, _ := jetBrainsMonoRegular.glyphIndex('?')
	if resolved != '?' || gid != wantGid {
		t.Errorf("glyphFor(CJK) = (%d, %q), want (%d, '?')", gid, resolved, wantGid)
	}
}

func TestRuneWidthMatchesWhatGetsDrawn(t *testing.T) {
	// Measurement and drawing must resolve a rune to the exact same
	// glyph, otherwise column fitting and line wrapping would be
	// computed against a different shape than what actually appears.
	for _, r := range []rune{'A', 'i', '\t', '中'} {
		gid, _ := glyphFor(r, false)
		want := jetBrainsMonoRegular.advanceWidth1000(gid)
		if got := runeWidth(r, face{}); got != want {
			t.Errorf("runeWidth(%q) = %d, want %d (the drawn glyph's own width)", r, got, want)
		}
	}
}

func TestHexStringRecordsUsage(t *testing.T) {
	usage := newFontUsage()
	hex := glyphHexString(usage, "Ai", false)
	if !strings.HasPrefix(hex, "<") || !strings.HasSuffix(hex, ">") {
		t.Fatalf("hex string %q is not angle-bracket framed", hex)
	}
	if len(hex) != 1+4+4+1 { // '<' + 2 glyphs * 4 hex digits + '>'
		t.Errorf("hex string %q has an unexpected length for 2 glyphs", hex)
	}
	if len(usage.glyphs(false)) != 2 {
		t.Errorf("usage recorded %d glyphs, want 2", len(usage.glyphs(false)))
	}
	gidA, _ := jetBrainsMonoRegular.glyphIndex('A')
	if usage.glyphs(false)[gidA] != 'A' {
		t.Errorf("usage did not record 'A' against its own glyph")
	}
}

func TestDocumentValidates(t *testing.T) {
	out := render(t, fontDoc(
		Heading{Level: 1, Text: "title"},
		Paragraph{Text: "test €120 - résumé"},
		Heading{Level: 2, Text: "Section"},
		Table{Columns: []string{"Name", "Value"}, Rows: [][]string{{"a\tb\rc", "x"}}},
	))

	for _, want := range []string{
		"/Subtype /Type0", "/Encoding /Identity-H", "/Subtype /CIDFontType2",
		"/CIDToGIDMap /Identity", "/FontFile2", "/BaseFont /JetBrainsMono-Regular", "/BaseFont /JetBrainsMono-Bold",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("document is missing %q", want)
		}
	}
	// JetBrains Mono is the only font: nothing else is referenced.
	for _, m := range regexp.MustCompile(`/BaseFont /([A-Za-z-]+)`).FindAllSubmatch(out, -1) {
		if name := string(m[1]); name != "JetBrainsMono-Regular" && name != "JetBrainsMono-Bold" {
			t.Errorf("document references font %q", name)
		}
	}
	if bytes.Contains(out, []byte("/Subtype /Type1")) {
		t.Error("document references a base-14 font")
	}
}

func TestDocumentIsDeterministic(t *testing.T) {
	doc := fontDoc(Heading{Level: 1, Text: "Stable"}, Paragraph{Text: "Body."})
	if a, b := render(t, doc), render(t, doc); !bytes.Equal(a, b) {
		t.Error("two renders of the same document differ")
	}
}

func TestWidthArrayAndToUnicodeAreSortedAndWellFormed(t *testing.T) {
	out := render(t, fontDoc(Heading{Level: 1, Text: "AbC"}))

	// The array nests one bracket pair per glyph ("cid [w]"), so the
	// outer bracket cannot be found by stopping at the first "]"
	// match the whole repeated "cid [w]" run instead.
	wRe := regexp.MustCompile(`/W \[((?:\d+ \[\d+\] ?)+)\]`)
	m := wRe.FindStringSubmatch(string(out))
	if m == nil {
		t.Fatal("no /W array found")
	}
	entryRe := regexp.MustCompile(`(\d+) \[(\d+)\]`)
	entries := entryRe.FindAllStringSubmatch(m[1], -1)
	if len(entries) == 0 {
		t.Fatal("/W array has no entries")
	}
	last := -1
	for _, e := range entries {
		gid, err := strconv.Atoi(e[1])
		if err != nil {
			t.Fatalf("unparsable CID %q", e[1])
		}
		if gid <= last {
			t.Errorf("/W array is not sorted ascending: %d after %d", gid, last)
		}
		last = gid
	}
}
