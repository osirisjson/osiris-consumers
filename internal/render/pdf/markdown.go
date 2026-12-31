// This file converts the Markdown a report renderer produced into a PDF
// Document, so a PDF report always has exactly the sections, order,
// tables, values, row limits and omission notices of its Markdown.
//
// It reads the closed Markdown subset this repository's report
// renderers write, not arbitrary CommonMark: ATX headings levels 1 to 4,
// paragraphs, "- " bullet items, pipe tables with a delimiter row, the
// generated table of contents, and inline backslash escapes, code spans,
// links and "_" or "*" emphasis. Anything else is never dropped: the
// line is kept verbatim in the PDF behind a visible notice and is also
// returned as a MarkdownNotice so the caller can report it.
//
// Mapping:
//   - the first level-1 heading becomes the document title (cover page
//     and running header), split into two rows after its first " for ";
//   - the level-2 heading named TOCHeading, with its link list, becomes
//     the PDF contents page at the same position;
//   - other level-2 headings become sections (top-level bookmarks);
//     level-3 and level-4 headings become subsections (nested
//     bookmarks);
//   - every Markdown table becomes a PDF table with its header row and
//     column alignment.
package pdf

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/render/markdown"
)

// TOCHeading is the table-of-contents heading text the report renderers
// write (markdown.TOCHeading); the converter replaces that section with
// the PDF contents page.
const TOCHeading = markdown.TOCHeading

// MarkdownOptions carries what a PDF needs beyond the Markdown text.
type MarkdownOptions struct {
	Subject      string
	CreationDate time.Time
	FooterLeft   string
	FooterRight  string
}

// A MarkdownNotice reports a Markdown line the converter does not
// support. The line is still rendered, verbatim, behind a visible
// notice; nothing is dropped.
type MarkdownNotice struct {
	Line int
	Text string
}

// String describes the notice for a diagnostic line.
func (n MarkdownNotice) String() string {
	return fmt.Sprintf("unsupported Markdown construct at line %d, rendered verbatim: %s", n.Line, n.Text)
}

// FooterNotice is the OSIRIS JSON brand, copyright and "Read more" lines
// every report PDF carries in its running footer (three rows).
func FooterNotice(artifact time.Time) string {
	return fmt.Sprintf("(c) %d OSIRIS JSON\n", artifact.Year()) +
		"Open Specification for Infrastructure Resource Interchange Schema.\n" +
		"Read more on https://osirisjson.org"
}

// FromMarkdown converts md into a Document.
func FromMarkdown(md string, opts MarkdownOptions) (Document, []MarkdownNotice) {
	doc := Document{
		Subject:      opts.Subject,
		CreationDate: opts.CreationDate,
		FooterLeft:   opts.FooterLeft,
		FooterRight:  opts.FooterRight,
	}
	var notices []MarkdownNotice
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")

	var para []string
	flush := func() {
		if len(para) > 0 {
			doc.Blocks = append(doc.Blocks, Paragraph{Text: strings.Join(para, " ")})
			para = nil
		}
	}
	unsupported := func(i int, line string) {
		flush()
		notices = append(notices, MarkdownNotice{Line: i + 1, Text: line})
		doc.Blocks = append(doc.Blocks, Paragraph{
			Text: fmt.Sprintf("[Unsupported Markdown at line %d, shown verbatim]\n%s", i+1, line),
		})
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			flush()

		case strings.HasPrefix(line, "# "):
			flush()
			text := inline(line[2:])
			if doc.Title == "" {
				doc.Title = titleRows(text)
			} else {
				unsupported(i, line)
			}

		case strings.HasPrefix(line, "## "):
			flush()
			text := inline(line[3:])
			if text == TOCHeading {
				doc.Blocks = append(doc.Blocks, Contents{})
				// The link list that follows is regenerated from the
				// headings with page numbers.
				for i+1 < len(lines) && (strings.TrimSpace(lines[i+1]) == "" || strings.HasPrefix(lines[i+1], "- [")) {
					i++
				}
				continue
			}
			doc.Blocks = append(doc.Blocks, Heading{Level: 2, Text: text})

		case strings.HasPrefix(line, "### "):
			flush()
			doc.Blocks = append(doc.Blocks, Heading{Level: 3, Text: inline(line[4:])})

		case strings.HasPrefix(line, "#### "):
			flush()
			doc.Blocks = append(doc.Blocks, Heading{Level: 3, Text: inline(line[5:])})

		case strings.HasPrefix(line, "- "):
			flush()
			doc.Blocks = append(doc.Blocks, ListItem{Text: inline(line[2:])})

		case strings.HasPrefix(line, "|"):
			flush()
			start := i
			for i+1 < len(lines) && strings.HasPrefix(lines[i+1], "|") {
				i++
			}
			tbl, ok := parseTable(lines[start : i+1])
			if !ok {
				for k := start; k <= i; k++ {
					unsupported(k, lines[k])
				}
				continue
			}
			doc.Blocks = append(doc.Blocks, tbl)

		case isUnsupportedStart(line):
			unsupported(i, line)

		default:
			para = append(para, inline(trimmed))
		}
	}
	flush()
	return doc, notices
}

// titleRows splits a report title into the cover's two rows after its
// first " for ", the convention the running header and cover use.
func titleRows(title string) string {
	if head, tail, ok := strings.Cut(title, " for "); ok && tail != "" {
		return head + " for\n" + tail
	}
	return title
}

// isUnsupportedStart reports a line beginning with a block construct the
// report renderers never write.
func isUnsupportedStart(line string) bool {
	if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
		return true
	}
	t := strings.TrimSpace(line)
	for _, p := range []string{">", "```", "~~~", "<", "* ", "+ ", "![", "#", "---", "***", "___", "="} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	// An ordered list item: digits then ". ".
	j := 0
	for j < len(t) && t[j] >= '0' && t[j] <= '9' {
		j++
	}
	return j > 0 && strings.HasPrefix(t[j:], ". ")
}

// parseTable reads a pipe table: a header row, a delimiter row, then
// data rows. It reports false for anything else, or for a data row with
// more cells than the header.
func parseTable(rows []string) (Table, bool) {
	if len(rows) < 2 {
		return Table{}, false
	}
	header := splitRow(rows[0])
	delim := splitRow(rows[1])
	if len(delim) != len(header) {
		return Table{}, false
	}
	t := Table{Columns: make([]string, len(header)), Align: make([]Align, len(header))}
	for c, cell := range header {
		t.Columns[c] = inline(cell)
	}
	for c, cell := range delim {
		d := strings.TrimSpace(cell)
		if strings.Trim(d, ":-") != "" || !strings.Contains(d, "-") {
			return Table{}, false
		}
		if strings.HasSuffix(d, ":") && !strings.HasPrefix(d, ":") {
			t.Align[c] = AlignRight
		}
	}
	for _, r := range rows[2:] {
		cells := splitRow(r)
		if len(cells) > len(header) {
			return Table{}, false
		}
		row := make([]string, len(cells))
		for c, cell := range cells {
			row[c] = inline(cell)
		}
		t.Rows = append(t.Rows, row)
	}
	return t, true
}

// splitRow splits one pipe-table row into its raw cells, honoring a
// backslash-escaped "|" inside a cell and a "|" inside a code span.
func splitRow(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = row[:len(row)-1]
	}
	var cells []string
	var cur strings.Builder
	inCode := false
	for i := 0; i < len(row); i++ {
		c := row[i]
		switch {
		case c == '\\' && i+1 < len(row) && !inCode:
			cur.WriteByte(c)
			cur.WriteByte(row[i+1])
			i++
		case c == '`':
			inCode = !inCode
			cur.WriteByte(c)
		case c == '|' && !inCode:
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

// inline reduces Markdown inline syntax to the plain text a reader
// sees: backslash escapes resolved, code spans kept literally, emphasis
// markers removed, and a link shown as its text (an external link whose
// text is not its own address also shows the address).
func inline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]):
			b.WriteByte(s[i+1])
			i++
		case c == '`':
			end := strings.IndexByte(s[i+1:], '`')
			if end < 0 {
				b.WriteByte(c)
				continue
			}
			b.WriteString(s[i+1 : i+1+end])
			i += end + 1
		case c == '[':
			text, url, n, ok := parseLink(s[i:])
			if !ok {
				b.WriteByte(c)
				continue
			}
			label := inline(text)
			b.WriteString(label)
			if !strings.HasPrefix(url, "#") && label != url {
				b.WriteString(" (" + url + ")")
			}
			i += n - 1
		case c == '_' || c == '*':
			// Emphasis marker: every literal "_" or "*" in document
			// text is backslash-escaped by the renderers.
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// parseLink parses "[text](url)" at the start of s, honoring escaped
// brackets in text, and returns the bytes consumed.
func parseLink(s string) (text, url string, n int, ok bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if i+1 >= len(s) || s[i+1] != '(' {
					return "", "", 0, false
				}
				end := strings.IndexByte(s[i+2:], ')')
				if end < 0 {
					return "", "", 0, false
				}
				return s[1:i], s[i+2 : i+2+end], i + 3 + end, true
			}
		}
	}
	return "", "", 0, false
}

func isASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

// MarkdownRenderer renders Markdown report text as a PDF, the renderer
// the facade uses for every PDF report. After Render, Notices holds any
// unsupported construct the converter met (rendered verbatim).
//
// The zero value is not usable; construct one with NewMarkdownRenderer.
type MarkdownRenderer struct {
	md      string
	opts    MarkdownOptions
	Notices []MarkdownNotice
}

// NewMarkdownRenderer returns a renderer for md.
func NewMarkdownRenderer(md string, opts MarkdownOptions) *MarkdownRenderer {
	return &MarkdownRenderer{md: md, opts: opts}
}

// Render writes the PDF to w. It checks ctx before converting and
// before writing, and returns the first write error unwrapped.
func (r *MarkdownRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	doc, notices := FromMarkdown(r.md, r.opts)
	r.Notices = notices
	if err := ctx.Err(); err != nil {
		return err
	}
	return Write(w, doc)
}
