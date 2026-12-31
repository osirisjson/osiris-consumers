// Package pdf writes a deterministic, paginated PDF 1.7 document using
// only the standard library, no third-party dependency, same
// for internal/render/xlsx.
//
// The caller describes a document as an ordered list of blocks
// (headings, paragraphs, tables, explicit page breaks) and this
// package does the rest: it measures text against the embedded
// font's own metrics, wraps it, fits table columns to the printable
// width, breaks pages, repeats a table's header row after every break,
// numbers the pages, draws every table with a header row and full
// borders, emits a hierarchical bookmark outline for the headings, and
// a linked contents page where the caller places one.
//
// Every document is set in JetBrains Mono, Regular and Bold, embedded as
// CIDFontType2 fonts (jetbrainsmono.go, cidfont.go) and encoded as
// Identity-H. No other font is used or referenced. A rune the font has
// no glyph for is drawn as '?' rather than dropped.
//
// A Document whose Title is non-empty gets a cover page (its own,
// centered layout: the OSIRIS JSON word mark, the title, the subject,
// and the creation timestamp) plus a running header (the mark on the
// left, the title on the right) and footer (a caller-supplied left
// line, and a caller-supplied right line followed by the timestamp
// and "Page X of N") on every page after it. A Document with no title
// gets none of this a single content flow with no cover, no header,
// and a minimal page-number-only footer, exactly as this package
// behaved before the cover/header/footer feature existed.
//
// Determinism: the output is a pure function of the Document value.
// Nothing here reads the wall clock a creation date is an injected
// field, omitted entirely when zero and every object number, page
// break and column width follows from the content alone.
package pdf

import (
	"fmt"
	"io"
	"time"
)

// Align is a table column's horizontal alignment.
type Align int

// The supported column alignments.
const (
	AlignLeft Align = iota
	AlignRight
)

// A Block is one renderable element of a Document. The implementations
// are Heading, Paragraph, ListItem, Table, Contents and PageBreak.
type Block interface {
	block()
}

// Heading is a section title. Level 1 is the document title, drawn
// once at the top with a rule beneath it; level 2 is a section
// heading; level 3 is a subsection heading. Every level-2 heading
// becomes a top-level entry in the PDF bookmark outline, in emission
// order, and every level-3 heading a child of the level-2 entry before
// it (collapsed by default), so a long run of subsections never buries
// the sections themselves. A level-3 heading with no level-2 heading
// before it becomes a top-level entry. PageBreakBefore forces a new
// page ahead of this heading, the same way an explicit PageBreak block
// would, rather than only breaking when the heading does not otherwise
// fit (ensure's orphan guard) a no-op on a page that is already blank.
type Heading struct {
	Level           int
	Text            string
	PageBreakBefore bool
}

// Paragraph is a run of body text, wrapped to the printable width. A
// newline in Text forces a line break; the text is not otherwise
// interpreted, so it carries no markup of any kind.
type Paragraph struct {
	Text string
}

// ListItem is one bullet-list item: a bullet and its text, wrapped with
// a hanging indent.
type ListItem struct {
	Text string
}

// Contents marks where the contents page (or pages) go: one line per
// level-2 heading in the whole document, in order, with the page number
// its bookmark targets and a link annotation to the same destination.
// Level-3 headings are not listed. The contents start on a fresh page
// and the following block starts on a fresh page after them. The page
// count is fixed before layout from the number of level-2 headings, so
// every page number shown is the final one.
type Contents struct{}

// Table is a grid of strings. Columns is the header row and is
// required: Write rejects a table without one.
// Align may be nil, shorter than the column count, or full length; a
// column it does not cover is left-aligned. A row may be shorter than
// the header (the remaining cells render blank) but never longer
// Write returns an error rather than silently dropping a value.
type Table struct {
	Columns []string
	Align   []Align
	Rows    [][]string
}

// PageBreak starts the following block on a new page.
type PageBreak struct{}

func (Heading) block()   {}
func (Paragraph) block() {}
func (ListItem) block()  {}
func (Table) block()     {}
func (Contents) block()  {}
func (PageBreak) block() {}

// Document is a complete PDF: its catalogue metadata plus the blocks
// to lay out.
//
// Title is used for the PDF Info dictionary, the cover page, and the
// running header a generic string, not an OSIRIS JSON field name,
// since this package carries no document-model assumptions. An
// embedded newline splits the running header into two rows instead
// of one (see drawHeaderBand); the cover wraps the same string
// naturally by width regardless, and the Info dictionary's /Title
// renders it as a single line (a control character, which a newline
// is, becomes a space there font.go's encodeRune). A document that
// wants an in-flow title block in addition to (or instead of) the
// cover starts its Blocks with a level-1 Heading, unaffected by
// Title. Subject appears on the cover,
// under the title, and in the Info dictionary. Landscape swaps the A4
// page dimensions, which suits a wide inventory table. CreationDate is
// an injected artifact time; the zero time omits it from the cover,
// the footer, and the Info dictionary, keeping the output byte-
// identical across runs.
//
// FooterLeft and FooterRight are caller-supplied, generic lines for
// the running footer (a copyright notice, OSIRIS JSON Producer and version,
// a purpose string whatever the caller's own document model wants
// to disclose); this package only places them, never interprets their
// content, with one exception: an embedded newline in FooterLeft (not
// FooterRight, whose own second line is always the timestamp and page
// number) starts a second footer line, the same convention
// Paragraph.Text already uses. They render under Title != "" the same
// as the cover and header; a Document with no title keeps the minimal
// page-number-only footer this package always had, and FooterLeft/
// FooterRight are ignored.
type Document struct {
	Title        string
	Subject      string
	Author       string
	Landscape    bool
	CreationDate time.Time
	FooterLeft   string
	FooterRight  string
	Blocks       []Block
}

// A4 page dimensions in points.
const (
	a4Width  = 595.28
	a4Height = 841.89
)

// Write lays doc out and writes the resulting PDF to w.
func Write(w io.Writer, doc Document) error {
	for i, b := range doc.Blocks {
		t, ok := b.(Table)
		if !ok {
			continue
		}
		if len(t.Columns) == 0 {
			return fmt.Errorf("pdf: block %d is a table without a header row", i)
		}
		for j, row := range t.Rows {
			if len(row) > len(t.Columns) {
				return fmt.Errorf("pdf: block %d row %d has %d cells, more than its %d header columns", i, j, len(row), len(t.Columns))
			}
		}
	}

	pw, ph := a4Width, a4Height
	if doc.Landscape {
		pw, ph = ph, pw
	}

	pages, outline, usage := layout(doc, pw, ph)
	return writeDocument(w, doc, pages, outline, usage, pw, ph)
}
