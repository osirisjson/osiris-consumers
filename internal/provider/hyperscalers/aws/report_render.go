// This file is the deterministic Markdown renderer for the AWS report
// model. Every document string is escaped through
// internal/render/markdown; the only variable input is the injected
// artifact time.
package aws

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/markdown"
)

const reportTitle = "OSIRIS JSON Amazon AWS report"

// ReportRenderer renders a ReportModel as Markdown.
// The zero value is not usable; construct one with NewReportRenderer.
type ReportRenderer struct {
	model    ReportModel
	artifact time.Time
	xlsxName string
}

// NewReportRenderer returns a renderer for model. The zero artifactTime
// omits the "Report generated" row. xlsxName is the .xlsx companion's
// file name, or "" when none is written: only a companion that exists
// may take over a long table, so without one every table is complete
// here.
func NewReportRenderer(model ReportModel, artifactTime time.Time, xlsxName string) *ReportRenderer {
	return &ReportRenderer{model: model, artifact: artifactTime.UTC(), xlsxName: xlsxName}
}

// Render writes the Markdown report to w.
func (r *ReportRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &mdPrinter{w: cw, xlsxName: strings.ReplaceAll(r.xlsxName, "`", ""), companion: r.xlsxName != "" && r.model.NeedsXLSXCompanion()}
	m := r.model

	type section struct {
		title string
		write func()
	}
	sections := []section{
		{"Snapshot overview", func() { sectionOverview(p, m) }},
		{"Accounts", func() { sectionAccounts(p, m) }},
		{"Collection coverage", func() { sectionCoverage(p, m) }},
	}
	for _, t := range m.Categories {
		sections = append(sections, section{t.Title, func() { p.table(t) }})
		if t.Title == knownTypes["osiris.aws.routetable"].label {
			sections = append(sections, section{"Routes", func() { p.table(m.Routes) }})
		}
	}
	sections = append(sections,
		section{"Other resources", func() { sectionOther(p, m) }},
		section{"Connections", func() { sectionConnections(p, m) }},
		section{"Groups", func() { p.table(dropLast(m.Groups, 1)) }},
		section{"Regions", func() { p.table(m.Regions) }},
		section{"Out of scope for this report", func() { sectionScope(p, m) }},
	)

	title := reportTitle
	if m.Scope.Name != "" {
		title += " for " + markdown.Text(m.Scope.Name)
	}
	p.line("# " + title)
	p.blank()
	sectionSignature(p, m, r.artifact)
	toc := make([]string, len(sections))
	for i, s := range sections {
		toc[i] = s.title
	}
	p.raw(markdown.TableOfContentsSection(toc))
	for _, s := range sections {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.line("## " + s.title)
		p.blank()
		s.write()
	}
	return cw.Err()
}

// dropLast returns t without its last n columns: identifiers the
// workbook carries and a page has no room for.
func dropLast(t Table, n int) Table {
	out := Table{Title: t.Title, Header: t.Header[:len(t.Header)-n]}
	for _, row := range t.Rows {
		out.Rows = append(out.Rows, row[:len(row)-n])
	}
	return out
}

func sectionSignature(p *mdPrinter, m ReportModel, artifact time.Time) {
	name, version, url := absent, absent, absent
	if g := m.Generator; g != nil {
		name, version = stringOrAbsent(g.Name), stringOrAbsent(g.Version)
		if g.URL != "" {
			url = markdown.Link(g.URL, g.URL)
		}
	}
	p.fieldHeader()
	p.line("| Document fingerprint (SHA-256) | `" + hexOnly(m.InputSHA256) + "` |")
	if !artifact.IsZero() {
		p.line("| Report generated | " + artifact.Format(time.RFC3339) + " |")
	}
	p.field("Snapshot timestamp", m.Timestamp)
	p.field("OSIRIS JSON Producer", name)
	p.field("OSIRIS JSON Producer version", version)
	p.line("| OSIRIS JSON Producer URL | " + url + " |")
	p.field("Scope name", stringOrAbsent(m.Scope.Name))
	p.field("Scope description", stringOrAbsent(m.Scope.Description))
	p.field("Scope purpose", stringOrAbsent(m.Scope.Purpose))
	p.field("Scope providers", list(m.Scope.Providers))
	p.field("Scope accounts", list(m.Scope.Accounts))
	p.field("Scope regions", list(m.Scope.Regions))
	p.field("Scope environments", list(m.Scope.Environments))
	p.field("Additional metadata fields", list(m.ExtraMetadata))
	p.blank()
}

// sectionOverview restates values the report carries, with no
// assessment.
func sectionOverview(p *mdPrinter, m ReportModel) {
	p.line("This is an exhaustive inventory report: every resource, connection, and group in the")
	if p.companion {
		p.line("snapshot is listed in the sections that follow, or in `" + p.xlsxName + "` where a table is")
		p.line("too long for this document. The values below restate what the document records; they")
		p.line("are not an assessment.")
	} else {
		p.line("snapshot is listed in the sections that follow. The values below restate what the")
		p.line("document records; they are not an assessment.")
	}
	p.blank()
	p.fieldHeader()
	p.field("Contents", fmt.Sprintf("%d resources, %d connections, %d groups", m.Resources, m.ConnectionCount, m.GroupCount))
	p.field("Exported account", list(m.ExportedAccounts))
	p.field("Other accounts", fmt.Sprintf("%d referenced", len(m.Accounts.Rows)-len(m.ExportedAccounts)))
	cats := append([]Table(nil), m.Categories...)
	if len(m.Other.Rows) > 0 {
		cats = append(cats, m.Other)
	}
	sort.SliceStable(cats, func(i, j int) bool { return len(cats[i].Rows) > len(cats[j].Rows) })
	var top []string
	for _, c := range cats[:min(5, len(cats))] {
		top = append(top, fmt.Sprintf("%s (%d)", c.Title, len(c.Rows)))
	}
	p.field("Largest resource categories", list(top))
	var regions []string
	for _, r := range m.Regions.Rows {
		regions = append(regions, r[0]+" ("+r[1]+")")
	}
	p.field("Regions recorded on resources", list(regions))
	p.field("Core collection complete", m.CoreComplete)
	p.blank()
}

func sectionAccounts(p *mdPrinter, m ReportModel) {
	p.line("An account with coverage \"exported\" is the one this snapshot inventoried. Any other is")
	p.line("only referenced: a resource points at it, and a name or organization is shown only")
	p.line("where the document records one.")
	p.blank()
	p.table(m.Accounts)
}

// sectionCoverage discloses what the OSIRIS JSON Producer records about
// its own collection: what is missing here may not have been read.
func sectionCoverage(p *mdPrinter, m ReportModel) {
	p.line("What the OSIRIS JSON Producer records about its own collection. The service lists do not tell an empty")
	p.line("result from a read that failed, so a resource type missing from this report is not evidence")
	p.line("that the account has none. Only a core operation with a recorded outcome does.")
	p.blank()
	p.fieldHeader()
	p.field("Core collection complete", m.CoreComplete)
	p.field("Services attempted but not in services_succeeded", list(m.NotSucceeded))
	p.field("Services with unverified pagination", list(m.Unverified))
	p.blank()
	p.table(m.CoreCalls)
}

func sectionOther(p *mdPrinter, m ReportModel) {
	p.line("Every resource whose type has no section above. A type this report does not know is")
	p.line("listed here in full, never dropped.")
	p.blank()
	p.table(m.Other)
}

func sectionConnections(p *mdPrinter, m ReportModel) {
	p.line("Each row is one relationship the snapshot records, with its literal type and direction;")
	p.line("it is not a verified traffic flow.")
	p.blank()
	p.table(dropLast(m.Connections, 3))
}

func sectionScope(p *mdPrinter, m ReportModel) {
	p.line("This report reflects a point-in-time OSIRIS JSON snapshot: the inventory and assertions " +
		"the document itself carries, not live CloudWatch metrics, cost data, effective IAM permissions, " +
		"CloudTrail activity, or a Well-Architected assessment. \"(absent)\" means the document carries no " +
		"value, which includes every property the OSIRIS JSON Producer withholds at this document's purpose; \"(unverified)\" means the OSIRIS JSON Producer records that it could not read the setting.")
	if g := m.Generator; g != nil && g.URL != "" {
		p.blank()
		p.line("Coverage may grow in a future release of the OSIRIS JSON Producer for Amazon AWS, see " +
			markdown.Link(g.URL, g.URL) + " for what it currently emits.")
	}
	p.blank()
}

// list joins vals, or returns "(none)".
func list(vals []string) string {
	if len(vals) == 0 {
		return "(none)"
	}
	return strings.Join(vals, ", ")
}

// hexOnly keeps a malformed hash from injecting Markdown.
func hexOnly(s string) string {
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "(unknown)"
		}
	}
	if s == "" {
		return "(unknown)"
	}
	return s
}

type mdPrinter struct {
	w         *render.CheckedWriter
	xlsxName  string
	companion bool
}

func (p *mdPrinter) raw(s string)  { _, _ = p.w.WriteString(s) }
func (p *mdPrinter) line(s string) { p.raw(s + "\n") }
func (p *mdPrinter) blank()        { p.raw("\n") }

func (p *mdPrinter) fieldHeader() { p.line("| Field | Value |\n| --- | --- |") }

func (p *mdPrinter) field(name, value string) {
	p.line("| " + name + " | " + markdown.TableCell(value) + " |")
}

// table writes t in full, or, when it is long and the companion
// workbook is written, its row count and where to find it.
func (p *mdPrinter) table(t Table) {
	switch {
	case len(t.Rows) == 0:
		p.line("None in this document.")
	case p.companion && len(t.Rows) > xlsxRowThreshold:
		p.line(fmt.Sprintf("%d rows: the complete table is in `%s`.", len(t.Rows), p.xlsxName))
	default:
		p.line("| " + strings.Join(t.Header, " | ") + " |")
		p.line("|" + strings.Repeat(" --- |", len(t.Header)))
		for _, row := range t.Rows {
			cells := make([]string, len(row))
			for i, c := range row {
				cells[i] = markdown.TableCell(c)
			}
			p.line("| " + strings.Join(cells, " | ") + " |")
		}
	}
	p.blank()
}
