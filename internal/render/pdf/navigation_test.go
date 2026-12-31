// Tests for PDF navigation and table readability: the hierarchical
// bookmark outline (level-3 headings nested, collapsed, under the
// level-2 heading before them), the linked contents page (one line per
// level-2 heading, page numbers and link destinations that match the
// final pagination), and table columns that never split a header word
// or lose any part of a long cell value.
package pdf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// pdfObjects maps every object number in out to its body text.
func pdfObjects(out []byte) map[int]string {
	objs := map[int]string{}
	re := regexp.MustCompile(`(?ms)^(\d+) 0 obj\n(.*?)\nendobj$`)
	for _, m := range re.FindAllSubmatch(out, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		objs[n] = string(m[2])
	}
	return objs
}

// pageIndexByObject maps each page object number to its 0-based index
// in the page tree.
func pageIndexByObject(t *testing.T, objs map[int]string) map[int]int {
	t.Helper()
	for _, body := range objs {
		if !strings.Contains(body, "/Type /Pages") {
			continue
		}
		kids := regexp.MustCompile(`/Kids \[([^\]]*)\]`).FindStringSubmatch(body)
		out := map[int]int{}
		for i, ref := range regexp.MustCompile(`(\d+) 0 R`).FindAllStringSubmatch(kids[1], -1) {
			n, _ := strconv.Atoi(ref[1])
			out[n] = i
		}
		return out
	}
	t.Fatal("no page tree")
	return nil
}

var (
	titleRe = regexp.MustCompile(`/Title \(([^)]*)\)`)
	refRe   = func(key string) *regexp.Regexp { return regexp.MustCompile(key + ` (\d+) 0 R`) }
	countRe = regexp.MustCompile(`/Count (-?\d+)`)
	destRe  = regexp.MustCompile(`/Dest \[(\d+) 0 R /XYZ 0 ([0-9.]+) 0\]`)
)

// outlineItems returns every outline item object keyed by its title.
func outlineItems(objs map[int]string) map[string]int {
	items := map[string]int{}
	for n, body := range objs {
		if m := titleRe.FindStringSubmatch(body); m != nil && strings.Contains(body, "/Parent") {
			items[m[1]] = n
		}
	}
	return items
}

func refOf(body, key string) int {
	m := refRe(key).FindStringSubmatch(body)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestOutlineNestsLevel3UnderPrecedingLevel2Collapsed(t *testing.T) {
	out := render(t, Document{Title: "OSIRIS JSON test report", Blocks: []Block{
		Heading{Level: 2, Text: "Resources"},
		Heading{Level: 2, Text: "Groups"},
		Heading{Level: 3, Text: "LAB-RG01"},
		Heading{Level: 3, Text: "LAB-RG02"},
		Heading{Level: 2, Text: "Structural anomalies"},
	}})
	objs := pdfObjects(out)
	items := outlineItems(objs)
	var root string
	for _, body := range objs {
		if strings.Contains(body, "/Type /Outlines") {
			root = body
		}
	}
	if m := countRe.FindStringSubmatch(root); m == nil || m[1] != "3" {
		t.Errorf("outline root = %q, want /Count 3 (three top-level sections)", root)
	}
	groups := objs[items["Groups"]]
	if refOf(groups, "/First") != items["LAB-RG01"] || refOf(groups, "/Last") != items["LAB-RG02"] {
		t.Errorf("Groups = %q, want /First LAB-RG01 and /Last LAB-RG02", groups)
	}
	if m := countRe.FindStringSubmatch(groups); m == nil || m[1] != "-2" {
		t.Errorf("Groups = %q, want /Count -2 (two children, collapsed)", groups)
	}
	for _, child := range []string{"LAB-RG01", "LAB-RG02"} {
		if refOf(objs[items[child]], "/Parent") != items["Groups"] {
			t.Errorf("%s parent is not Groups: %q", child, objs[items[child]])
		}
	}
	if refOf(objs[items["LAB-RG01"]], "/Next") != items["LAB-RG02"] {
		t.Errorf("LAB-RG01 /Next must be its sibling LAB-RG02")
	}
	if refOf(objs[items["Groups"]], "/Next") != items["Structural anomalies"] {
		t.Errorf("Groups /Next must skip its children to the next section")
	}
}

func TestOutlineLevel3WithoutLevel2IsTopLevel(t *testing.T) {
	out := render(t, Document{Title: "OSIRIS JSON test report", Blocks: []Block{
		Heading{Level: 3, Text: "Orphan A"},
		Heading{Level: 3, Text: "Orphan B"},
	}})
	objs := pdfObjects(out)
	items := outlineItems(objs)
	for _, title := range []string{"Orphan A", "Orphan B"} {
		parent := objs[refOf(objs[items[title]], "/Parent")]
		if !strings.Contains(parent, "/Type /Outlines") {
			t.Errorf("%s parent = %q, want the outline root", title, parent)
		}
	}
}

// contentsDoc is a titled document with many sections and subsections
// across several pages.
func contentsDoc(sections int) Document {
	blocks := []Block{Contents{}}
	for i := 0; i < sections; i++ {
		blocks = append(blocks, Heading{Level: 2, Text: fmt.Sprintf("Section %02d", i), PageBreakBefore: i%3 == 0})
		blocks = append(blocks, Heading{Level: 3, Text: fmt.Sprintf("Subsection %02d", i)})
		blocks = append(blocks, Paragraph{Text: strings.Repeat("Body text. ", 80)})
	}
	return Document{Title: "OSIRIS JSON test report", Blocks: blocks}
}

// TestContentsLinksMatchBookmarksAndPrintedPageNumbers proves every
// contents line links to the same destination as its bookmark and
// prints the page number that page's own footer prints, for one and
// for several contents pages; level-3 headings are never listed.
func TestContentsLinksMatchBookmarksAndPrintedPageNumbers(t *testing.T) {
	for _, sections := range []int{5, 90} {
		t.Run(strconv.Itoa(sections), func(t *testing.T) {
			out := render(t, contentsDoc(sections))
			objs := pdfObjects(out)
			pageIdx := pageIndexByObject(t, objs)
			items := outlineItems(objs)
			streams := contentStreams(t, out)

			var links []string
			for n := 1; n <= len(objs); n++ {
				if strings.Contains(objs[n], "/Subtype /Link") {
					links = append(links, objs[n])
				}
			}
			if len(links) != sections {
				t.Fatalf("links = %d, want one per level-2 heading (%d), none for level 3", len(links), sections)
			}
			for i, link := range links {
				title := fmt.Sprintf("Section %02d", i)
				bm := destRe.FindStringSubmatch(objs[items[title]])
				ld := destRe.FindStringSubmatch(link)
				if bm == nil || ld == nil || bm[1] != ld[1] || bm[2] != ld[2] {
					t.Fatalf("%s: link dest %v != bookmark dest %v", title, ld, bm)
				}
				target, _ := strconv.Atoi(ld[1])
				want := fmt.Sprintf("Page %d of %d", pageIdx[target]+1, len(streams))
				if !strings.Contains(streams[pageIdx[target]], want) {
					t.Errorf("%s: target page footer does not read %q", title, want)
				}
			}
			// The contents page(s) follow the cover and print each
			// section's page number.
			contents := strings.Join(streams[1:1+expectedContentsPages(sections)], "")
			if !strings.Contains(streams[1], "(Contents)") {
				t.Errorf("page 2 does not start the contents")
			}
			if strings.Contains(contents, "Subsection") {
				t.Errorf("contents must list level-2 headings only")
			}
			for i := 0; i < sections; i++ {
				if !strings.Contains(contents, fmt.Sprintf("(Section %02d)", i)) {
					t.Errorf("contents missing Section %02d", i)
				}
			}
		})
	}
}

func expectedContentsPages(sections int) int {
	l := &layouter{doc: Document{Title: "x"}, pw: a4Width, ph: a4Height, hasCover: true}
	per := l.contentsPerPage()
	return (sections + per - 1) / per
}

func TestNoContentsBlockMeansNoContentsAndRenderIsDeterministic(t *testing.T) {
	doc := contentsDoc(4)
	doc.Blocks = doc.Blocks[1:]
	if out := render(t, doc); strings.Contains(string(out), "/Subtype /Link") {
		t.Errorf("a document with no Contents block must not get a contents page")
	}
	a, b := render(t, contentsDoc(12)), render(t, contentsDoc(12))
	if string(a) != string(b) {
		t.Errorf("two renders of the same document differ")
	}
}

// TestColumnWidthsNeverSplitAHeaderWord reproduces the narrow
// "Resources" column next to a very wide one: the header word must keep
// its own width.
func TestColumnWidthsNeverSplitAHeaderWord(t *testing.T) {
	l := &layouter{pw: a4Width, ph: a4Height, avail: a4Width - marginLeft - marginRight}
	tbl := Table{
		Columns: []string{"Provider", "Resources", "Resource types"},
		Rows:    [][]string{{"azure", "2962", strings.Repeat("osiris.azure.example.type, ", 60)}},
	}
	widths := l.columnWidths(tbl, 3)
	for c, col := range tbl.Columns {
		if need := widestWord(col, tableFontSize(3), face{bold: true}) + 2*cellPadX; widths[c] < need-0.01 {
			t.Errorf("column %q is %.2fpt, narrower than its header word (%.2fpt)", col, widths[c], need)
		}
	}
	total := 0.0
	for _, w := range widths {
		total += w
	}
	if total > l.avail+0.5 {
		t.Errorf("columns total %.2fpt over the %.2fpt printable width", total, l.avail)
	}
}

// TestLongIdentifierIsDrawnCompletely: a long unbroken identifier in a
// narrow column wraps across lines but every character is drawn, in
// order.
func TestLongIdentifierIsDrawnCompletely(t *testing.T) {
	id := "azure::/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/FACTORY-00-rgp/providers/" +
		"Microsoft.Network/virtualNetworks/FACTORY-00-vnet/subnets/FACTORY-00-snet-app"
	out := render(t, Document{Blocks: []Block{Table{
		Columns: []string{"ID", "Type", "Name", "Region", "Status", "State", "Out", "In", "Groups", "Carries"},
		Rows:    [][]string{{id, "network.subnet", "FACTORY-00-snet-app", "westeurope", "active", "(none)", "0", "1", "(none)", "properties"}},
	}}})
	var drawn strings.Builder
	for _, s := range contentStreams(t, out) {
		for _, m := range regexp.MustCompile(`\(((?:[^()\\]|\\.)*)\) Tj`).FindAllStringSubmatch(s, -1) {
			drawn.WriteString(m[1])
		}
	}
	if !strings.Contains(drawn.String(), id) {
		t.Errorf("identifier not drawn completely; drawn text = %q", drawn.String())
	}
}

// TestHeaderWordIsDrawnWhole lays the real Providers table out and
// checks the drawn header text itself, not only the computed widths:
// a column exactly as wide as its header word must still fit the word
// on one line.
func TestHeaderWordIsDrawnWhole(t *testing.T) {
	l := &layouter{pw: a4Width, ph: a4Height, avail: a4Width - marginLeft - marginRight}
	tbl := Table{
		Columns: []string{"Provider", "Resources", "Resource types"},
		Rows:    [][]string{{"azure", "2962", strings.Repeat("osiris.azure.example.type, ", 60)}},
	}
	widths := l.columnWidths(tbl, 3)
	for c, col := range tbl.Columns {
		if lines := wrap(col, tableFontSize(3), l.face(true), widths[c]-2*cellPadX); len(lines) != 1 {
			t.Errorf("header %q wraps to %q at column width %.4f", col, lines, widths[c])
		}
	}
}

func TestFindURLs(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want []string
	}{
		{"Read more on https://osirisjson.org", []string{"https://osirisjson.org"}},
		{"docs (https://osirisjson.org/docs/producers/getting-started/), then.", []string{"https://osirisjson.org/docs/producers/getting-started/"}},
		{"see http://example.com. And https://example.org/a?b=1;", []string{"http://example.com", "https://example.org/a?b=1"}},
		{"no address, just http and https:// alone", nil},
	} {
		var got []string
		for _, s := range findURLs(tt.in) {
			got = append(got, s.url)
			if tt.in[s.start:s.end] != s.url {
				t.Errorf("span [%d,%d) does not cover %q", s.start, s.end, s.url)
			}
		}
		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("findURLs(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

var uriRe = regexp.MustCompile(`/Subtype /Link /Rect \[([0-9. ]+)\] /Border \[0 0 0\] /A << /S /URI /URI \(([^)]*)\) >>`)

// TestWebAddressesAreClickable: an address in a paragraph and one that
// wraps across lines inside a narrow table cell both become link
// annotations, each opening the complete address.
func TestWebAddressesAreClickable(t *testing.T) {
	long := "https://osirisjson.org/docs/producers/hyperscalers/microsoft-azure/reference/resources/network"
	// Every column carries long text, so the Value column is capped and
	// the address wraps inside its cell; a second, longer address wraps
	// inside a paragraph.
	filler := strings.Repeat("filler text ", 12)
	longer := long + "/" + strings.Repeat("segment-", 70)
	out := render(t, Document{Blocks: []Block{
		Paragraph{Text: "See https://osirisjson.org for details."},
		Paragraph{Text: "Address " + longer + " ends here."},
		Table{
			Columns: []string{"Field", "Value", "A", "B", "C", "D", "E", "F"},
			Rows:    [][]string{{"OSIRIS JSON Producer URL", long, filler, filler, filler, filler, filler, filler}},
		},
	}})
	links := uriRe.FindAllStringSubmatch(string(out), -1)
	var short, wrapped, para int
	for _, m := range links {
		switch m[2] {
		case "https://osirisjson.org":
			short++
		case long:
			wrapped++
		case longer:
			para++
		default:
			t.Errorf("link to a partial or unexpected address %q", m[2])
		}
	}
	if short != 1 {
		t.Errorf("paragraph address links = %d, want 1", short)
	}
	if wrapped < 2 {
		t.Errorf("wrapped table-cell address links = %d, want one per line it spans (at least 2)", wrapped)
	}
	if para < 2 {
		t.Errorf("wrapped paragraph address links = %d, want one per line it spans (at least 2)", para)
	}
}

// TestFooterReadMoreRowIsClickableOnEveryPage: the third footer row
// links on every page after the cover.
func TestFooterReadMoreRowIsClickableOnEveryPage(t *testing.T) {
	doc := contentsDoc(12)
	doc.FooterLeft = FooterNotice(time.Time{})
	out := render(t, doc)
	objs := pdfObjects(out)
	pages := 0
	for _, body := range objs {
		if strings.Contains(body, "/Type /Page ") || strings.HasPrefix(body, "<< /Type /Page /") {
			pages++
		}
	}
	readMore := 0
	for _, m := range uriRe.FindAllStringSubmatch(string(out), -1) {
		if m[2] == "https://osirisjson.org" {
			readMore++
		}
	}
	// One footer address per page (the "Read more" row), every page
	// but the cover.
	if want := pages - 1; readMore != want {
		t.Errorf("footer address links = %d, want %d (1 per page, %d pages after the cover)", readMore, want, pages-1)
	}
	if !strings.HasPrefix(doc.FooterLeft, "(c) ") || strings.Contains(strings.Split(doc.FooterLeft, "\n")[0], "http") {
		t.Errorf("FooterNotice first row must be the copyright only: %q", doc.FooterLeft)
	}
	if !strings.Contains(doc.FooterLeft, "\nRead more on https://osirisjson.org") {
		t.Errorf("FooterNotice third row missing: %q", doc.FooterLeft)
	}
}

// TestFooterRowsNeverOverlap uses the real footer content: the three
// FooterNotice rows on the left, the generator and a full SHA-256
// fingerprint on the right. The fingerprint is drawn whole and every
// right row starts after its left neighbour ends.
func TestFooterRowsNeverOverlap(t *testing.T) {
	fp := strings.Repeat("0123456789abcdef", 4)
	doc := contentsDoc(2)
	doc.FooterLeft = FooterNotice(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	doc.FooterRight = "osirisjson-producer-azure 0.6.0\nSHA-256 " + fp
	out := render(t, doc)
	page := contentStreams(t, out)[2]
	type run struct {
		x, y float64
		s    string
	}
	var runs []run
	for _, m := range regexp.MustCompile(`([0-9.]+) ([0-9.]+) Td \(((?:[^()\\]|\\.)*)\) Tj`).FindAllStringSubmatch(page, -1) {
		runs = append(runs, run{atof(m[1]), atof(m[2]), m[3]})
	}
	found := false
	for _, r := range runs {
		if r.s == "SHA-256 "+fp {
			found = true
			for _, o := range runs {
				if o.y == r.y && o.x < r.x {
					if end := o.x + textWidth(o.s, footerSize, face{}); end+footerGap > r.x+0.01 {
						t.Errorf("left row %q ends at %.1f, overlapping the fingerprint at %.1f", o.s, end, r.x)
					}
				}
			}
		}
	}
	if !found {
		t.Errorf("the full fingerprint row was not drawn whole")
	}
}
