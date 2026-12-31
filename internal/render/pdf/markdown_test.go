// Tests for the Markdown-to-PDF converter: inline syntax, tables, the
// generated table of contents, unsupported constructs (kept verbatim
// behind a notice, never dropped), section parity with real generic
// report Markdown, cancellation, and write-error propagation.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render/markdown"
	"go.osirisjson.org/consumers/internal/report"
	"go.osirisjson.org/sdk/validation"
)

func TestInlineResolvesEscapesCodeLinksAndEmphasis(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{`FACTORY\-00\-hub\-sub`, "FACTORY-00-hub-sub"},
		{"2026\\-11\\-02T00\\:00\\:00Z", "2026-11-02T00:00:00Z"},
		{"`a_b*c`", "a_b*c"},
		{"_Generated 2026. Input SHA-256 `abc`._", "Generated 2026. Input SHA-256 abc."},
		{"[Virtual Machines](#virtual-machines)", "Virtual Machines"},
		{`[https\:\/\/osirisjson.org](https://osirisjson.org)`, "https://osirisjson.org"},
		{`[docs](https://osirisjson.org)`, "docs (https://osirisjson.org)"},
		{`a \| b`, "a | b"},
		{`\[not a link\]`, "[not a link]"},
	} {
		if got := inline(tt.in); got != tt.want {
			t.Errorf("inline(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTableKeepsHeaderAlignmentAndEscapedPipes(t *testing.T) {
	doc, notices := FromMarkdown("| Name | Count |\n| --- | --: |\n| a \\| b | 3 |\n| `x|y` | 4 |\n", MarkdownOptions{})
	if len(notices) != 0 {
		t.Fatalf("notices: %v", notices)
	}
	tbl := doc.Blocks[0].(Table)
	if strings.Join(tbl.Columns, ",") != "Name,Count" || tbl.Align[1] != AlignRight || tbl.Align[0] != AlignLeft {
		t.Errorf("header/align = %v %v", tbl.Columns, tbl.Align)
	}
	if tbl.Rows[0][0] != "a | b" || tbl.Rows[1][0] != "x|y" || tbl.Rows[1][1] != "4" {
		t.Errorf("rows = %q", tbl.Rows)
	}
}

func TestTitleSectionsAndContentsPlacement(t *testing.T) {
	md := "# OSIRIS JSON Microsoft Azure report for FACTORY\\-00\\-sub\n\n" +
		"| Field | Value |\n| --- | --- |\n| Scope | x |\n\n" +
		"## " + TOCHeading + "\n\n- [Snapshot overview](#snapshot-overview)\n- [Groups](#groups)\n\n" +
		"## Snapshot overview\n\nText line one\nline two.\n\n## Groups\n\n### LAB-RG01\n\n#### Pod 1\n"
	doc, notices := FromMarkdown(md, MarkdownOptions{})
	if len(notices) != 0 {
		t.Fatalf("notices: %v", notices)
	}
	if doc.Title != "OSIRIS JSON Microsoft Azure report for\nFACTORY-00-sub" {
		t.Errorf("title = %q", doc.Title)
	}
	var kinds []string
	for _, b := range doc.Blocks {
		switch v := b.(type) {
		case Heading:
			kinds = append(kinds, "h"+string(rune('0'+v.Level))+":"+v.Text)
		case Contents:
			kinds = append(kinds, "contents")
		case Table:
			kinds = append(kinds, "table")
		case Paragraph:
			kinds = append(kinds, "p:"+v.Text)
		case ListItem:
			kinds = append(kinds, "li:"+v.Text)
		}
	}
	want := "table|contents|h2:Snapshot overview|p:Text line one line two.|h2:Groups|h3:LAB-RG01|h3:Pod 1"
	if got := strings.Join(kinds, "|"); got != want {
		t.Errorf("blocks =\n%s\nwant\n%s", got, want)
	}
}

// TestUnsupportedConstructsAreVisibleNeverDropped: every unsupported
// line is reported and still present, verbatim, in the document.
func TestUnsupportedConstructsAreVisibleNeverDropped(t *testing.T) {
	lines := []string{"> quoted", "```", "1. first", "* star", "<b>html</b>", "![img](x.png)", "##### deep", "    indented", "---"}
	doc, notices := FromMarkdown(strings.Join(lines, "\n"), MarkdownOptions{})
	if len(notices) != len(lines) {
		t.Fatalf("notices = %d, want %d: %v", len(notices), len(lines), notices)
	}
	var text strings.Builder
	for _, b := range doc.Blocks {
		if p, ok := b.(Paragraph); ok {
			text.WriteString(p.Text + "\n")
		}
	}
	for i, l := range lines {
		if !strings.Contains(text.String(), l) {
			t.Errorf("line %q dropped", l)
		}
		if notices[i].Line != i+1 {
			t.Errorf("notice %d line = %d", i, notices[i].Line)
		}
	}
	// A malformed table (no delimiter row) is kept verbatim too.
	_, n := FromMarkdown("| a | b |\n| c | d |\n", MarkdownOptions{})
	if len(n) != 2 {
		t.Errorf("malformed table notices = %d, want 2", len(n))
	}
}

// genericMarkdown renders the generic report Markdown for a fixture.
func genericMarkdown(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", rel))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := document.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	m, err := report.Build(context.Background(), doc, g, validation.Report{EngineVersion: "1"}, report.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := markdown.NewReportRenderer(m, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// TestGenericReportMarkdownParity: real generic report Markdown converts
// with no notice; the PDF's top-level bookmarks are exactly the
// Markdown's level-2 headings in order (the table of contents becoming
// the contents page); every Markdown table becomes a PDF table with a
// header; the contents page links every section.
func TestGenericReportMarkdownParity(t *testing.T) {
	for _, fx := range []string{"valid/mixed-provider.json", "valid/unknown-fields.json", "rendering/injection-strings.json"} {
		t.Run(fx, func(t *testing.T) {
			md := genericMarkdown(t, fx)
			doc, notices := FromMarkdown(md, MarkdownOptions{FooterLeft: FooterNotice(time.Time{})})
			if len(notices) != 0 {
				t.Fatalf("unexpected notices: %v", notices)
			}
			var mdH2 []string
			for _, m := range regexp.MustCompile(`(?m)^## (.*)$`).FindAllStringSubmatch(md, -1) {
				if h := inline(m[1]); h != TOCHeading {
					mdH2 = append(mdH2, h)
				}
			}
			mdTables := len(regexp.MustCompile(`(?m)^\| ?:?-`).FindAllString(md, -1))
			pdfTables := 0
			for _, b := range doc.Blocks {
				if tb, ok := b.(Table); ok {
					pdfTables++
					if len(tb.Columns) == 0 {
						t.Errorf("table without header")
					}
				}
			}
			if pdfTables != mdTables {
				t.Errorf("PDF tables = %d, Markdown tables = %d", pdfTables, mdTables)
			}
			out := render(t, doc)
			objs := pdfObjects(out)
			var top []string
			for n := 1; n <= len(objs)+1; n++ {
				body := objs[n]
				if p := refOf(body, "/Parent"); p != 0 && strings.Contains(objs[p], "/Type /Outlines") {
					if m := titleRe.FindStringSubmatch(body); m != nil {
						top = append(top, m[1])
					}
				}
			}
			if strings.Join(top, "|") != strings.Join(mdH2, "|") {
				t.Errorf("PDF sections\n%v\nMarkdown sections\n%v", top, mdH2)
			}
			if links := strings.Count(string(out), "/Border [0 0 0] /Dest ["); links != len(mdH2) {
				t.Errorf("contents links = %d, want %d", links, len(mdH2))
			}
		})
	}
}

func TestMarkdownRendererCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	r := NewMarkdownRenderer("# Title\n\n## Section\n\nText.\n", MarkdownOptions{})
	if err := r.Render(ctx, &buf); err == nil {
		t.Fatal("Render returned nil on a cancelled context")
	}
}

func TestMarkdownRendererPropagatesWriteError(t *testing.T) {
	r := NewMarkdownRenderer("# Title\n\n## Section\n\nText.\n", MarkdownOptions{})
	if err := r.Render(context.Background(), failingWriter{}); !errors.Is(err, errWriteFailed) {
		t.Fatalf("Render error = %v, want it to wrap the writer's own error", err)
	}
}

var errWriteFailed = errors.New("write failed")

// failingWriter rejects every write with errWriteFailed.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWriteFailed }
