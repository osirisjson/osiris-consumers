// This file proves the report PDF is the report Markdown converted:
// through GenerateAll, the PDF's top-level bookmarks are exactly the
// Markdown's level-2 sections in order, the contents page links each of
// them, no Markdown construct is reported unsupported, and the
// single-artifact PDF equals the GenerateAll PDF byte for byte. Table
// parity is checked at the converter level (internal/render/pdf).

package consumer

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/render/markdown"
)

var (
	h2Re          = regexp.MustCompile(`(?m)^## (.*)$`)
	mdEscapeRe    = regexp.MustCompile(`\\(.)`)
	outlineItemRe = regexp.MustCompile(`(?ms)^(\d+) 0 obj\n(.*?)\nendobj$`)
	titleRe       = regexp.MustCompile(`/Title \(((?:[^()\\]|\\.)*)\)`)
	parentRe      = regexp.MustCompile(`/Parent (\d+) 0 R`)
)

// topLevelBookmarks returns the PDF's top-level outline titles in
// object order (the order the writer emits them).
func topLevelBookmarks(pdf []byte) []string {
	objs := map[string]string{}
	var order []string
	for _, m := range outlineItemRe.FindAllSubmatch(pdf, -1) {
		objs[string(m[1])] = string(m[2])
		order = append(order, string(m[1]))
	}
	var out []string
	for _, n := range order {
		body := objs[n]
		p := parentRe.FindStringSubmatch(body)
		t := titleRe.FindStringSubmatch(body)
		if p == nil || t == nil || !strings.Contains(objs[p[1]], "/Type /Outlines") {
			continue
		}
		out = append(out, strings.NewReplacer(`\(`, "(", `\)`, ")").Replace(t[1]))
	}
	return out
}

func TestReportPDFIsTheMarkdownConverted(t *testing.T) {
	for _, fx := range []string{
		azureSpokeFixture,
		azureHubFixture,
		awsFixture,
		"valid/mixed-provider.json",
		"valid/unknown-fields.json",
	} {
		t.Run(fx, func(t *testing.T) {
			raw := fixtureBytes(t, fx)
			var md, pdfAll, xlsx bytes.Buffer
			res, err := GenerateAll(context.Background(), AllRequest{
				Input: raw, Markdown: &md, PDF: &pdfAll, XLSX: &xlsx,
			})
			if err != nil {
				t.Fatalf("GenerateAll: %v", err)
			}
			if len(res.PDF.Notices) != 0 {
				t.Errorf("unsupported Markdown: %v", res.PDF.Notices)
			}
			var sections []string
			for _, m := range h2Re.FindAllStringSubmatch(md.String(), -1) {
				h := mdEscapeRe.ReplaceAllString(m[1], "$1")
				if h != markdown.TOCHeading {
					sections = append(sections, h)
				}
			}
			got := topLevelBookmarks(pdfAll.Bytes())
			if strings.Join(got, "|") != strings.Join(sections, "|") {
				t.Errorf("PDF sections\n%v\nMarkdown sections\n%v", got, sections)
			}
			if links := strings.Count(pdfAll.String(), "/Border [0 0 0] /Dest ["); links != len(sections) {
				t.Errorf("contents links = %d, want %d", links, len(sections))
			}

			var pdfOne bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: raw, Output: &pdfOne, Options: Options{OutputFormat: "pdf"},
			}); err != nil {
				t.Fatalf("GenerateReport pdf: %v", err)
			}
			if !bytes.Equal(pdfOne.Bytes(), pdfAll.Bytes()) {
				t.Errorf("the single-artifact PDF differs from the GenerateAll PDF")
			}
		})
	}
}
