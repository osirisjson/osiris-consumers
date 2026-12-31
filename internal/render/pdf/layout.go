// This file is the layout engine: it turns a Document's ordered blocks
// into a sequence of pages, each carrying a finished content stream.
//
// Layout is a single forward pass with no backtracking, which is what
// makes it deterministic: measure the block against the space left on
// the current page, break to a new page when it does not fit, draw,
// advance the cursor. The one lookahead is a table's header row, which
// is re-drawn at the top of every page the table continues onto so a
// continued table is never a headerless block of cells.
//
// The cursor y is held as a distance from the top of the page, which
// reads naturally for top-to-bottom flow; the drawing helpers convert
// to PDF's bottom-left origin at the moment they emit an operator.
//
// A Document whose Title is set gets a cover page (its own layout,
// built by addCoverPage, never touched by the block-layout loop) plus
// a running header and a two-line footer on every page after it see
// contentTop/contentBottomLimit for how that reserved space is
// carved out of the normal content area, and pdf.go's Document doc
// comment for the feature as a whole. A Document with no title gets
// none of it: contentTop/contentBottomLimit fall back to the plain
// marginTop/marginBottom this package always used, so that caller's
// output is unaffected.
package pdf

import (
	"fmt"
	"strings"
	"time"
)

// Page geometry and type sizes, in points.
const (
	marginLeft   = 42.0
	marginRight  = 42.0
	marginTop    = 46.0
	marginBottom = 46.0

	titleSize = 14
	h2Size    = 12
	h3Size    = 10
	bodySize  = 9.0
	// footerSize fits a three-row footer with a full SHA-256 fingerprint
	// beside the longest left row on A4 portrait.
	footerSize = 6.0

	// listIndent is a list item's hanging indent; the bullet sits at
	// the left margin.
	listIndent = 12.0

	// tableBorderGray and tableBorderWidth draw every table rule: the
	// outer border, the column separators and the row separators.
	tableBorderGray  = 0.55
	tableBorderWidth = 0.4

	cellPadX    = 4.0
	cellPadY    = 3.2
	minColWidth = 34.0

	// Space a level-2 heading needs below it before it is worth
	// starting on this page at all, so a heading never sits alone at
	// the foot of a page.
	headingOrphanGuard = 46.0

	// headerBandHeight is the running header's own height (logo, title,
	// rule), reserved above marginTop on every page after the cover.
	// headerTitleSize is its own size, deliberately smaller than
	// h2Size (the body's own level-2 heading size, which the header
	// used to share before this existed) a running header reads as
	// a compact label, not a section heading.
	headerBandHeight = 42.0
	headerLogoTop    = 35.0
	headerLogoHeight = 15.0
	headerTitleSize  = 8.0

	// footerBandHeight is the running footer's extra height (two lines
	// on the right, up to two on the left, a rule) beyond the plain
	// marginBottom this package always reserved, on every page after
	// the cover. footerRuleGap is the gap between that rule and the
	// text baseline below it.
	footerBandHeight = 34.0
	footerRuleGap    = 14.0
	// maxFooterRows is how many rows each footer side holds within the
	// band: FooterLeft up to three; FooterRight up to two, its last row
	// being shared below them with the timestamp and page number.
	maxFooterRows = 3
	// footerGap is the least space between a left and a right footer
	// row on the same line.
	footerGap = 12.0

	coverLogoHeight = 50.0
	// coverTitleSize is the cover title's first row (the fixed
	// "<product> report for" part, when Title has two rows see
	// addCoverPage); coverTitleSize2 is its second row (the specific
	// document's own name), deliberately smaller so the two rows read
	// as a heading and its subject, not two equal titles.
	coverTitleSize   = 18.0
	coverTitleSize2  = 13.0
	coverSubjectSize = 12.0
	coverMetaSize    = 9.0

	// contentsRowHeight is one contents-page line's pitch; the title
	// block above the first line takes contentsTitleBlock.
	// wrapTolerance absorbs floating-point rounding when a line is
	// measured against a width derived from that same text's width.
	wrapTolerance = 0.01

	contentsRowHeight  = 16.0
	contentsTitleBlock = 34.0
	contentsTitle      = "Contents"
)

// leadingFor returns the baseline-to-baseline distance for size.
func leadingFor(size float64) float64 { return size * 1.32 }

// page is one laid-out page and its accumulated content stream.
// usage is the document's shared glyph tracker. isCover marks the
// one page addCoverPage built directly footers() and the running
// header never touch it.
type page struct {
	buf     strings.Builder
	ph      float64
	usage   *fontUsage
	isCover bool
	links   []pageLink
}

// pageLink is one clickable rectangle on a page (PDF coordinates, from
// the page bottom). With uri set it opens that address; otherwise its
// destination is position y on page pageIdx.
type pageLink struct {
	x1, y1, x2, y2 float64
	pageIdx        int
	y              float64
	uri            string
}

// urlSpan is one web address inside a string: its byte range and the
// complete address.
type urlSpan struct {
	start, end int
	url        string
}

// findURLs returns every http:// or https:// address in s. An address
// runs to the next whitespace or one of "<>()\"", without trailing
// sentence punctuation.
func findURLs(s string) []urlSpan {
	var out []urlSpan
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], "http")
		if j < 0 {
			break
		}
		start := i + j
		rest := s[start:]
		if !strings.HasPrefix(rest, "http://") && !strings.HasPrefix(rest, "https://") {
			i = start + 4
			continue
		}
		end := start
		for end < len(s) && !strings.ContainsRune(" \t\n<>()\"", rune(s[end])) {
			end++
		}
		for end > start && strings.ContainsRune(".,;:!?'", rune(s[end-1])) {
			end--
		}
		if prefix := s[start:end]; prefix != "http://" && prefix != "https://" { // NOSONAR: compares text, opens no connection
			out = append(out, urlSpan{start: start, end: end, url: prefix})
		}
		i = end
	}
	return out
}

// lineRanges maps each line wrap produced from orig back to its byte
// range in orig: wrap only joins whitespace-separated words with single
// spaces and splits overlong words, so each line is orig's text with
// whitespace runs collapsed. It returns nil if a line does not match.
func lineRanges(orig string, lines []string) [][2]int {
	out := make([][2]int, 0, len(lines))
	pos := 0
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
	for _, line := range lines {
		for pos < len(orig) && isSpace(orig[pos]) {
			pos++
		}
		start := pos
		for k := 0; k < len(line); k++ {
			if line[k] == ' ' {
				if pos >= len(orig) || !isSpace(orig[pos]) {
					return nil
				}
				for pos < len(orig) && isSpace(orig[pos]) {
					pos++
				}
				continue
			}
			if pos >= len(orig) || orig[pos] != line[k] {
				return nil
			}
			pos++
		}
		out = append(out, [2]int{start, pos})
	}
	return out
}

// lineLinks is the web addresses of one original string and the byte
// range each of its wrapped lines covers; zero value means no links.
type lineLinks struct {
	spans  []urlSpan
	ranges [][2]int
}

// prepareLinks finds orig's web addresses and maps lines (wrap's output
// for orig) back onto it.
func prepareLinks(orig string, lines []string) lineLinks {
	spans := findURLs(orig)
	if len(spans) == 0 {
		return lineLinks{}
	}
	ranges := lineRanges(orig, lines)
	if ranges == nil {
		return lineLinks{}
	}
	return lineLinks{spans: spans, ranges: ranges}
}

// linkLine makes the web addresses on line k of lines clickable on page
// p, where that line was drawn at x with its baseline at baseline. A
// wrapped address gets one rectangle per line it spans, each opening the
// complete address, on whichever page that line landed.
func (l *layouter) linkLine(p *page, ll lineLinks, lines []string, k int, x, baseline, size float64, f face) {
	if len(ll.spans) == 0 || k >= len(ll.ranges) {
		return
	}
	line := lines[k]
	ls, le := ll.ranges[k][0], ll.ranges[k][1]
	for _, sp := range ll.spans {
		a, b := sp.start, sp.end
		if b <= ls || a >= le {
			continue
		}
		if a < ls {
			a = ls
		}
		if b > le {
			b = le
		}
		// Inside an address there is no whitespace, so the overlap maps
		// one to one onto the line's own bytes.
		off, seg := a-ls, b-a
		if off < 0 || off+seg > len(line) {
			continue
		}
		x1 := x + textWidth(line[:off], size, f)
		x2 := x1 + textWidth(line[off:off+seg], size, f)
		p.links = append(p.links, pageLink{
			x1: x1, y1: p.ph - baseline - size*0.25,
			x2: x2, y2: p.ph - baseline + size*0.9,
			uri: sp.url,
		})
	}
}

// text draws s at x with its baseline yTop points below the page top.
func (p *page) text(x, yTop, size float64, bold bool, gray float64, s string) {
	if s == "" {
		return
	}
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(&p.buf, "BT /%s %s Tf %s g %s %s Td %s Tj ET\n",
		font, num(size), num(gray), num(x), num(p.ph-yTop), glyphHexString(p.usage, s, bold))
}

// rect fills a rectangle whose top edge is yTop below the page top.
func (p *page) rect(x, yTop, w, h, gray float64) {
	fmt.Fprintf(&p.buf, "%s g %s %s %s %s re f\n",
		num(gray), num(x), num(p.ph-yTop-h), num(w), num(h))
}

// vline strokes a vertical rule at x from yTop to yBottom below the page
// top.
func (p *page) vline(x, yTop, yBottom, width, gray float64) {
	fmt.Fprintf(&p.buf, "%s G %s w %s %s m %s %s l S\n",
		num(gray), num(width), num(x), num(p.ph-yTop), num(x), num(p.ph-yBottom))
}

// hline strokes a horizontal rule at yTop below the page top.
func (p *page) hline(x1, x2, yTop, width, gray float64) {
	fmt.Fprintf(&p.buf, "%s G %s w %s %s m %s %s l S\n",
		num(gray), num(width), num(x1), num(p.ph-yTop), num(x2), num(p.ph-yTop))
}

// outlineEntry is one bookmark: a level-2 or level-3 heading and
// where it landed.
type outlineEntry struct {
	title   string
	level   int
	pageIdx int
	y       float64 // PDF coordinates, measured from the page bottom
}

type layouter struct {
	doc      Document
	pw, ph   float64
	avail    float64
	pages    []*page
	cur      *page
	y        float64
	outline  []outlineEntry
	usage    *fontUsage
	hasCover bool
	// contentsPages are the page indexes a Contents block reserved,
	// filled once every heading has been placed.
	contentsPages []int
}

// layout lays doc out on pw x ph pages and returns the finished pages,
// the bookmark outline, and the glyphs it actually used.
func layout(doc Document, pw, ph float64) ([]*page, []outlineEntry, *fontUsage) {
	l := &layouter{
		doc: doc, pw: pw, ph: ph, avail: pw - marginLeft - marginRight,
		usage: newFontUsage(), hasCover: doc.Title != "",
	}
	if l.hasCover {
		l.addCoverPage()
	}
	l.newPage()

	for _, b := range doc.Blocks {
		switch v := b.(type) {
		case Heading:
			l.heading(v)
		case Paragraph:
			l.paragraph(v)
		case ListItem:
			l.listItem(v)
		case Table:
			l.table(v)
		case Contents:
			l.reserveContents()
		case PageBreak:
			if l.y > l.contentTop() {
				l.newPage()
			}
		}
	}

	l.fillContents(l.contentsPages)
	l.footers()
	return l.pages, l.outline, l.usage
}

// reserveContents reserves the contents pages at the Contents block's
// position: they start on a fresh page, and the next block starts on a
// fresh page after them. A second Contents block reserves nothing.
func (l *layouter) reserveContents() {
	if l.contentsPages != nil {
		return
	}
	n := l.contentsPageCount()
	if n == 0 {
		return
	}
	if l.y > l.contentTop() {
		l.newPage()
	}
	l.contentsPages = []int{len(l.pages) - 1}
	for i := 1; i < n; i++ {
		l.newPage()
		l.contentsPages = append(l.contentsPages, len(l.pages)-1)
	}
	l.newPage()
}

// contentsPageCount returns how many contents pages the document's
// level-2 headings need. It is known before layout because every
// level-2 heading becomes exactly one contents line.
func (l *layouter) contentsPageCount() int {
	n := 0
	for _, b := range l.doc.Blocks {
		if h, ok := b.(Heading); ok && h.Level == 2 {
			n++
		}
	}
	if n == 0 {
		return 0
	}
	per := l.contentsPerPage()
	return (n + per - 1) / per
}

func (l *layouter) contentsPerPage() int {
	avail := l.contentBottomLimit() - l.contentTop() - contentsTitleBlock
	per := int(avail / contentsRowHeight)
	if per < 1 {
		per = 1
	}
	return per
}

// fillContents draws the reserved contents pages once layout knows
// where every level-2 heading landed: its title, a dotted leader, the
// 1-based page number the footer also prints, and a link annotation
// to the same destination its bookmark uses.
func (l *layouter) fillContents(pages []int) {
	if len(pages) == 0 {
		return
	}
	var entries []outlineEntry
	for _, e := range l.outline {
		if e.level == 2 {
			entries = append(entries, e)
		}
	}
	per := l.contentsPerPage()
	rightEdge := l.pw - marginRight
	numW := textWidth("0000", bodySize, l.face(false))
	dotW := textWidth(".", bodySize, l.face(false))
	for pi, pageIdx := range pages {
		p := l.pages[pageIdx]
		y := l.contentTop()
		if pi == 0 {
			p.text(marginLeft, y+h2Size*0.82, h2Size, true, 0, contentsTitle)
		}
		y += contentsTitleBlock
		start := pi * per
		end := start + per
		if end > len(entries) {
			end = len(entries)
		}
		for _, e := range entries[start:end] {
			label := fmt.Sprintf("%d", e.pageIdx+1)
			title := truncateToWidth(e.title, bodySize, l.face(false), l.avail-numW-24)
			baseline := y + bodySize*0.82
			p.text(marginLeft, baseline, bodySize, false, 0, title)
			titleEnd := marginLeft + textWidth(title, bodySize, l.face(false)) + 6
			numX := rightEdge - textWidth(label, bodySize, l.face(false))
			if dots := int((numX - 6 - titleEnd) / dotW); dots > 0 {
				p.text(titleEnd, baseline, bodySize, false, 0.6, strings.Repeat(".", dots))
			}
			p.text(numX, baseline, bodySize, false, 0, label)
			p.links = append(p.links, pageLink{
				x1: marginLeft, y1: l.ph - y - contentsRowHeight + 4,
				x2: rightEdge, y2: l.ph - y + 2,
				pageIdx: e.pageIdx, y: e.y,
			})
			y += contentsRowHeight
		}
	}
}

// face returns the measurement and drawing face for the given weight.
func (l *layouter) face(bold bool) face {
	return face{bold: bold}
}

// contentTop and contentBottomLimit are the vertical bounds every
// page-break decision measures against. They fall back to the plain
// marginTop/marginBottom whenever there is no cover (and so no
// running header or footer band), which is what keeps a Document
// with no Title laid out exactly as this package always laid it out.
func (l *layouter) contentTop() float64 {
	if l.hasCover {
		return marginTop + headerBandHeight
	}
	return marginTop
}

func (l *layouter) contentBottomLimit() float64 {
	if l.hasCover {
		return l.ph - marginBottom - footerBandHeight
	}
	return l.ph - marginBottom
}

func (l *layouter) newPage() {
	p := &page{ph: l.ph, usage: l.usage}
	l.pages = append(l.pages, p)
	l.cur = p
	if l.hasCover {
		l.drawHeaderBand()
	}
	l.y = l.contentTop()
}

// drawHeaderBand draws the running header onto the current page: the
// word mark at the left margin and the document title to its right,
// right-aligned against the right margin (truncated with an ellipsis
// rather than wrapped, never wrapped across more lines than it is
// explicitly given a header stays a fixed, predictable height). No
// rule underneath the header band's own whitespace is what
// separates it from the body content.
//
// An embedded newline in Title (the same convention FooterLeft uses)
// splits it into exactly two header rows instead of one, vertically
// centered as a block against the logo a caller that wants, say,
// a fixed "<product> report for" on the first row and the specific
// document's own name on the second sets Title accordingly. A Title
// with no newline renders as a single row, same as before this
// existed. The cover page's own title is unaffected either way: it
// wraps naturally by width (addCoverPage's wrap() call), and Go's
// Fields-based word splitting already treats a newline as plain
// whitespace there.
func (l *layouter) drawHeaderBand() {
	logoW := drawLogo(&l.cur.buf, l.ph, marginLeft, headerLogoTop, headerLogoHeight)

	rightEdge := l.pw - marginRight
	titleAvail := rightEdge - (marginLeft + logoW + 12)
	line1, line2, twoRows := strings.Cut(l.doc.Title, "\n")
	line1 = truncateToWidth(line1, headerTitleSize, l.face(false), titleAvail)

	if !twoRows {
		baseline := headerLogoTop + headerLogoHeight*0.72
		l.cur.text(rightEdge-textWidth(line1, headerTitleSize, l.face(false)), baseline, headerTitleSize, false, 0.1, line1)
		return
	}

	line2 = truncateToWidth(line2, headerTitleSize, l.face(false), titleAvail)
	lead := leadingFor(headerTitleSize)
	logoCenter := headerLogoTop + headerLogoHeight/2
	baseline1 := logoCenter - lead/2 + headerTitleSize*0.36
	l.cur.text(rightEdge-textWidth(line1, headerTitleSize, l.face(false)), baseline1, headerTitleSize, false, 0.1, line1)
	l.cur.text(rightEdge-textWidth(line2, headerTitleSize, l.face(false)), baseline1+lead, headerTitleSize, false, 0.1, line2)
}

// addCoverPage builds the one-off cover page: the word mark centered
// on the page itself (both axes the single fixed point everything
// else is laid out relative to), the title below it, and the subject
// and creation timestamp (each optional). It is never touched by the
// normal block-layout loop Blocks starts rendering on the page
// newPage builds right after it.
//
// Title follows the same two-row convention drawHeaderBand uses (an
// embedded newline), but at two distinct sizes here rather than one:
// row one (coverTitleSize) reads as the heading, row two
// (coverTitleSize2, smaller) as the specific document's own name a
// Title with no newline draws as a single row at coverTitleSize, same
// as before two-row support existed.
func (l *layouter) addCoverPage() {
	p := &page{ph: l.ph, usage: l.usage, isCover: true}
	l.pages = append(l.pages, p)
	cx := l.pw / 2

	logoW := logoAspect() * coverLogoHeight
	logoTop := l.ph/2 - coverLogoHeight/2
	drawLogo(&p.buf, l.ph, cx-logoW/2, logoTop, coverLogoHeight)

	y := logoTop + coverLogoHeight + 30
	// centered draws text centered on the page, wrapped to the
	// printable width.
	centered := func(text string, size float64, bold bool, gray float64) {
		for _, line := range wrap(text, size, l.face(bold), l.avail) {
			p.text(cx-textWidth(line, size, l.face(bold))/2, y+size*0.82, size, bold, gray, line)
			y += leadingFor(size)
		}
	}

	line1, line2, twoRows := strings.Cut(l.doc.Title, "\n")
	centered(line1, coverTitleSize, true, 0)
	if twoRows {
		centered(line2, coverTitleSize2, true, 0.15)
	}
	y += 10

	if l.doc.Subject != "" {
		centered(l.doc.Subject, coverSubjectSize, false, 0.25)
		y += 8
	}
	if !l.doc.CreationDate.IsZero() {
		centered("Generated "+l.doc.CreationDate.UTC().Format(time.RFC3339), coverMetaSize, false, 0.4)
	}
}

// ensure breaks to a new page when h points do not fit below the
// cursor. A block taller than a whole page is drawn anyway rather than
// looping forever; it simply starts at the top of a fresh page.
func (l *layouter) ensure(h float64) {
	if l.y+h <= l.contentBottomLimit() {
		return
	}
	if l.y <= l.contentTop() {
		return
	}
	l.newPage()
}

func (l *layouter) heading(h Heading) {
	if h.PageBreakBefore && l.y > l.contentTop() {
		l.newPage()
	}

	if h.Level <= 1 {
		lines := wrap(h.Text, titleSize, l.face(true), l.avail)
		lead := leadingFor(titleSize)
		l.ensure(float64(len(lines))*lead + 14)
		for _, line := range lines {
			l.cur.text(marginLeft, l.y+titleSize*0.82, titleSize, true, 0, line)
			l.y += lead
		}
		l.y += 5
		l.cur.hline(marginLeft, l.pw-marginRight, l.y, 1.1, 0.35)
		l.y += 13
		return
	}

	size, level := float64(h2Size), 2
	if h.Level >= 3 {
		size, level = h3Size, 3
	}
	lines := wrap(h.Text, size, l.face(true), l.avail)
	lead := leadingFor(size)
	if l.y > l.contentTop() {
		l.y += 11
	}
	l.ensure(float64(len(lines))*lead + headingOrphanGuard)
	l.outline = append(l.outline, outlineEntry{
		title:   h.Text,
		level:   level,
		pageIdx: len(l.pages) - 1,
		y:       l.ph - l.y + size,
	})
	for _, line := range lines {
		l.cur.text(marginLeft, l.y+size*0.82, size, true, 0, line)
		l.y += lead
	}
	l.y += 2.5
	if level == 2 {
		l.cur.hline(marginLeft, l.pw-marginRight, l.y, 0.5, 0.72)
	}
	l.y += 8
}

func (l *layouter) paragraph(p Paragraph) {
	lead := leadingFor(bodySize)
	for _, para := range strings.Split(p.Text, "\n") {
		lines := wrap(para, bodySize, l.face(false), l.avail)
		ll := prepareLinks(para, lines)
		for k, line := range lines {
			l.ensure(lead)
			baseline := l.y + bodySize*0.82
			l.cur.text(marginLeft, baseline, bodySize, false, 0, line)
			l.linkLine(l.cur, ll, lines, k, marginLeft, baseline, bodySize, l.face(false))
			l.y += lead
		}
	}
	l.y += 7
}

// listItem draws one bullet and its wrapped text with a hanging indent.
func (l *layouter) listItem(it ListItem) {
	lead := leadingFor(bodySize)
	lines := wrap(it.Text, bodySize, l.face(false), l.avail-listIndent)
	ll := prepareLinks(it.Text, lines)
	for i, line := range lines {
		l.ensure(lead)
		if i == 0 {
			l.cur.text(marginLeft+3, l.y+bodySize*0.82, bodySize, false, 0, "\u2022")
		}
		baseline := l.y + bodySize*0.82
		l.cur.text(marginLeft+listIndent, baseline, bodySize, false, 0, line)
		l.linkLine(l.cur, ll, lines, i, marginLeft+listIndent, baseline, bodySize, l.face(false))
		l.y += lead
	}
	l.y += 2
}

// tableFontSize is a table's type size, by column count: a narrow
// key/value table reads at near body size, a wide inventory table
// shrinks so its columns fit the page.
func tableFontSize(cols int) float64 {
	switch {
	case cols <= 2:
		return 8
	case cols <= 4:
		return 7
	case cols <= 7:
		return 6
	default:
		return 5
	}
}

func (l *layouter) table(t Table) {
	cols := len(t.Columns)
	for _, r := range t.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return
	}

	size := tableFontSize(cols)
	widths := l.columnWidths(t, cols)
	lead := leadingFor(size)

	// wrapped holds every row's cells pre-wrapped to their column, so
	// a row's height is known before anything is drawn.
	wrapped := make([][][]string, len(t.Rows))
	heights := make([]float64, len(t.Rows))
	for i, row := range t.Rows {
		cells := make([][]string, cols)
		maxLines := 1
		for c := 0; c < cols; c++ {
			var cell string
			if c < len(row) {
				cell = row[c]
			}
			cells[c] = wrap(cell, size, l.face(false), widths[c]-2*cellPadX)
			if n := len(cells[c]); n > maxLines {
				maxLines = n
			}
		}
		wrapped[i] = cells
		heights[i] = float64(maxLines)*lead + 2*cellPadY
	}

	headerH := 0.0
	var headerLines [][]string
	if len(t.Columns) > 0 {
		headerLines = make([][]string, cols)
		maxLines := 1
		for c := 0; c < cols; c++ {
			var cell string
			if c < len(t.Columns) {
				cell = t.Columns[c]
			}
			headerLines[c] = wrap(cell, size, l.face(true), widths[c]-2*cellPadX)
			if n := len(headerLines[c]); n > maxLines {
				maxLines = n
			}
		}
		headerH = float64(maxLines)*lead + 2*cellPadY
	}

	firstRowH := 0.0
	if len(heights) > 0 {
		firstRowH = heights[0]
	}
	l.ensure(headerH + firstRowH)
	segTop := l.y
	l.drawHeader(t, headerLines, widths, headerH, lead, size)

	for i := range t.Rows {
		if l.y+heights[i] > l.contentBottomLimit() && l.y > l.contentTop() {
			l.drawBorders(widths, segTop, l.y)
			l.newPage()
			segTop = l.y
			l.drawHeader(t, headerLines, widths, headerH, lead, size)
		}
		l.drawRow(t, t.Rows[i], wrapped[i], widths, heights[i], lead, size)
	}
	l.drawBorders(widths, segTop, l.y)
	l.y += 8
}

// drawBorders strokes the outer border and every column separator of
// the part of a table drawn on the current page, from yTop (the top of
// its header row) to yBottom. Row separators are drawn by drawHeader
// and drawRow.
func (l *layouter) drawBorders(widths []float64, yTop, yBottom float64) {
	x := marginLeft
	total := 0.0
	for _, w := range widths {
		total += w
	}
	l.cur.hline(x, x+total, yTop, tableBorderWidth, tableBorderGray)
	l.cur.vline(x, yTop, yBottom, tableBorderWidth, tableBorderGray)
	for _, w := range widths {
		x += w
		l.cur.vline(x, yTop, yBottom, tableBorderWidth, tableBorderGray)
	}
}

// drawHeader draws the header band when the table has one. It is a
// no-op for a headerless table, so a key/value block gets no band.
func (l *layouter) drawHeader(t Table, headerLines [][]string, widths []float64, headerH, lead, size float64) {
	if headerH == 0 {
		return
	}
	total := 0.0
	for _, w := range widths {
		total += w
	}
	l.cur.rect(marginLeft, l.y, total, headerH, 0.91)
	x := marginLeft
	for c, lines := range headerLines {
		for k, line := range lines {
			l.cur.text(l.cellX(t, c, x, widths[c], line, l.face(true), size), l.y+cellPadY+size*0.82+float64(k)*lead,
				size, true, 0, line)
		}
		x += widths[c]
	}
	l.y += headerH
	l.cur.hline(marginLeft, marginLeft+total, l.y, 0.6, tableBorderGray)
}

func (l *layouter) drawRow(t Table, raw []string, cells [][]string, widths []float64, rowH, lead, size float64) {
	total := 0.0
	for _, w := range widths {
		total += w
	}
	x := marginLeft
	for c, lines := range cells {
		var ll lineLinks
		if c < len(raw) {
			ll = prepareLinks(raw[c], lines)
		}
		for k, line := range lines {
			cx := l.cellX(t, c, x, widths[c], line, l.face(false), size)
			base := l.y + cellPadY + size*0.82 + float64(k)*lead
			l.cur.text(cx, base, size, false, 0, line)
			l.linkLine(l.cur, ll, lines, k, cx, base, size, l.face(false))
		}
		x += widths[c]
	}
	l.y += rowH
	l.cur.hline(marginLeft, marginLeft+total, l.y, tableBorderWidth, tableBorderGray)
}

// cellX returns a cell line's x, honouring the column's alignment.
func (l *layouter) cellX(t Table, col int, x, w float64, line string, f face, size float64) float64 {
	if col < len(t.Align) && t.Align[col] == AlignRight {
		return x + w - cellPadX - textWidth(line, size, f)
	}
	return x + cellPadX
}

// columnWidths fits the table's natural column widths into the
// printable width.
//
// A column's natural width is its widest cell. When the naturals fit,
// they are used as-is. When they do not, a single cap is found such
// that every column takes min(natural, max(floor, cap)) and the total
// lands on the printable width: wide columns give up space, narrow
// ones keep theirs. Any slack left over is handed back to the capped
// columns in proportion, so the table always spans the full width.
func (l *layouter) columnWidths(t Table, cols int) []float64 {
	size := tableFontSize(cols)
	natural := make([]float64, cols)
	for c := 0; c < cols; c++ {
		w := 0.0
		if c < len(t.Columns) {
			w = textWidth(t.Columns[c], size, l.face(true))
		}
		for _, row := range t.Rows {
			if c >= len(row) {
				continue
			}
			if cw := textWidth(row[c], size, l.face(false)); cw > w {
				w = cw
			}
		}
		natural[c] = w + 2*cellPadX
	}

	total := 0.0
	maxNatural := 0.0
	for _, w := range natural {
		total += w
		if w > maxNatural {
			maxNatural = w
		}
	}
	if total <= l.avail {
		return natural
	}

	floor := minColWidth
	if float64(cols)*floor > l.avail {
		floor = l.avail / float64(cols)
	}
	// floors keeps every header word on one line: a column is never
	// narrowed below its own widest header word, so a label such as
	// "Resources" cannot be split mid-word. Long cell content still
	// wraps (and hard-splits) inside the column; nothing is clipped.
	// When the header words alone cannot fit the printable width, the
	// uniform floor applies instead.
	floors := make([]float64, cols)
	floorSum := 0.0
	for c := range floors {
		floors[c] = floor
		if c < len(t.Columns) {
			if hw := widestWord(t.Columns[c], size, l.face(true)) + 2*cellPadX; hw > floors[c] {
				floors[c] = hw
			}
		}
		if floors[c] > natural[c] {
			floors[c] = natural[c]
		}
		floorSum += floors[c]
	}
	if floorSum > l.avail {
		for c := range floors {
			floors[c] = floor
		}
	}

	widthsAt := func(cap float64) ([]float64, float64) {
		out := make([]float64, cols)
		sum := 0.0
		for c, n := range natural {
			w := cap
			if w < floors[c] {
				w = floors[c]
			}
			if w > n {
				w = n
			}
			out[c] = w
			sum += w
		}
		return out, sum
	}

	// Seed with the narrowest possible fit rather than the natural
	// widths: when every column is already pinned to the floor, no
	// search iteration can improve on it, and starting from the
	// overflowing naturals would leave them in place.
	lo, hi := 0.0, maxNatural
	widths, _ := widthsAt(lo)
	for i := 0; i < 64; i++ {
		mid := (lo + hi) / 2
		w, sum := widthsAt(mid)
		if sum > l.avail+0.001 {
			hi = mid
		} else {
			lo = mid
			widths = w
		}
	}

	sum := 0.0
	cappedTotal := 0.0
	for c, w := range widths {
		sum += w
		if w < natural[c] {
			cappedTotal += w
		}
	}
	if slack := l.avail - sum; slack > 0.01 && cappedTotal > 0 {
		for c, w := range widths {
			if w < natural[c] {
				widths[c] = w + slack*(w/cappedTotal)
			}
		}
	}
	return widths
}

// widestWord returns the width of s's widest space-separated word.
func widestWord(s string, size float64, f face) float64 {
	w := 0.0
	for _, word := range strings.Fields(s) {
		if ww := textWidth(word, size, f); ww > w {
			w = ww
		}
	}
	return w
}

// footers stamps the running footer onto every page once the total
// page count is known every page except the cover, which has none.
//
// With no cover (and so no FooterLeft/FooterRight/running header),
// this draws exactly the single page-number line this package always
// drew, unchanged. With a cover, the footer becomes two lines: the
// caller's FooterLeft on the left and FooterRight on the right at
// the top line, then the creation timestamp and "Page X of N" on the
// line below as two separate text draws, not one joined string, so
// a reader (and TestTableRepeatsHeaderOnEveryPage) can still find the
// exact "Page X of N" text as its own run. FooterLeft alone may carry
// an embedded newline for a second line of its own (the same
// convention Paragraph.Text already uses) a copyright notice split
// across "OSIRIS JSON" and a longer description line, say which
// then renders aligned with the right side's second line. FooterRight
// has no second line of its own: its own row is shared with the
// timestamp and "Page X of N", which the engine always draws there.
func (l *layouter) footers() {
	n := len(l.pages)
	for i, p := range l.pages {
		if p.isCover {
			continue
		}
		if !l.hasCover {
			y := l.ph - marginBottom + 16
			p.hline(marginLeft, l.pw-marginRight, y-10, 0.4, 0.8)
			label := fmt.Sprintf("Page %d of %d", i+1, n)
			p.text(l.pw-marginRight-textWidth(label, footerSize, l.face(false)), y, footerSize, false, 0.45, label)
			continue
		}

		lineGap := leadingFor(footerSize)
		top := l.ph - marginBottom - footerBandHeight + 14
		p.hline(marginLeft, l.pw-marginRight, top-footerRuleGap, 0.4, 0.8)

		// leftEnd[k] is where left row k ends, so the right row on the
		// same line never runs into it.
		var leftEnd [maxFooterRows]float64
		if left := l.doc.FooterLeft; left != "" {
			for k, line := range footerRows(left) {
				line = truncateToWidth(line, footerSize, l.face(false), l.avail*0.5)
				y := top + float64(k)*lineGap
				leftEnd[k] = marginLeft + textWidth(line, footerSize, l.face(false))
				p.text(marginLeft, y, footerSize, false, 0.45, line)
				l.linkLine(p, prepareLinks(line, []string{line}), []string{line}, 0, marginLeft, y, footerSize, l.face(false))
			}
		}
		rightRows := footerRows(l.doc.FooterRight)
		for k, line := range rightRows {
			room := l.pw - marginRight - leftEnd[k] - footerGap
			if leftEnd[k] == 0 {
				room = l.avail
			}
			line = truncateToWidth(line, footerSize, l.face(false), room)
			x := l.pw - marginRight - textWidth(line, footerSize, l.face(false))
			y := top + float64(k)*lineGap
			p.text(x, y, footerSize, false, 0.45, line)
			l.linkLine(p, prepareLinks(line, []string{line}), []string{line}, 0, x, y, footerSize, l.face(false))
		}

		label := fmt.Sprintf("Page %d of %d", i+1, n)
		labelW := textWidth(label, footerSize, l.face(false))
		pageRow := len(rightRows)
		if pageRow < 1 {
			pageRow = 1
		}
		y2 := top + float64(pageRow)*lineGap
		p.text(l.pw-marginRight-labelW, y2, footerSize, false, 0.45, label)
		if !l.doc.CreationDate.IsZero() {
			ts := "Document created on " + l.doc.CreationDate.UTC().Format(time.RFC3339)
			tsW := textWidth(ts, footerSize, l.face(false))
			const gap = 10.0
			p.text(l.pw-marginRight-labelW-gap-tsW, y2, footerSize, false, 0.45, ts)
		}
	}
}

// footerRows splits a footer string into its rows, at most
// maxFooterRows; an empty string has none.
func footerRows(s string) []string {
	if s == "" {
		return nil
	}
	rows := strings.Split(s, "\n")
	if len(rows) > maxFooterRows {
		rows = rows[:maxFooterRows]
	}
	return rows
}

// wrap breaks s into lines no wider than maxW, splitting on spaces and
// hard-splitting any single token too long to fit on a line of its
// own. It always returns at least one line, so an empty cell still
// occupies its row.
func wrap(s string, size float64, f face, maxW float64) []string {
	if s == "" {
		return []string{""}
	}
	if maxW <= 0 {
		return []string{s}
	}
	// A column sized to exactly a word's width (columnWidths adds and
	// later subtracts the same padding) can come back a rounding error
	// narrower than the word; the tolerance keeps such a word whole.
	maxW += wrapTolerance
	if textWidth(s, size, f) <= maxW {
		return []string{s}
	}

	var lines []string
	var cur string
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, word := range strings.Fields(s) {
		candidate := word
		if cur != "" {
			candidate = cur + " " + word
		}
		if textWidth(candidate, size, f) <= maxW {
			cur = candidate
			continue
		}
		flush()
		if textWidth(word, size, f) <= maxW {
			cur = word
			continue
		}
		// Every chunk but the last becomes a line of its own; the
		// last stays in cur so the following word can share its line.
		chunks := hardSplit(word, size, f, maxW)
		for i, chunk := range chunks {
			if i == len(chunks)-1 {
				cur = chunk
				break
			}
			lines = append(lines, chunk)
		}
	}
	flush()
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

// hardSplit breaks an unbreakable token into rune chunks that each fit
// maxW. The final chunk is returned last so the caller can continue
// filling the line with it.
func hardSplit(s string, size float64, f face, maxW float64) []string {
	var out []string
	var cur strings.Builder
	curW := 0.0
	for _, r := range s {
		rw := float64(runeWidth(r, f)) * size / 1000
		if curW+rw > maxW && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// truncateToWidth shortens s with an ellipsis so it fits maxW.
func truncateToWidth(s string, size float64, f face, maxW float64) string {
	if textWidth(s, size, f) <= maxW {
		return s
	}
	const ell = "..."
	ellW := textWidth(ell, size, f)
	var b strings.Builder
	w := 0.0
	for _, r := range s {
		rw := float64(runeWidth(r, f)) * size / 1000
		if w+rw+ellW > maxW {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + ell
}
