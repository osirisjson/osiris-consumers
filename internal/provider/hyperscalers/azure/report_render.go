// This file is the deterministic Markdown renderer for the Azure
// report model: a Signature table, the management-group/subscription
// hierarchy, every subscription scoped or referenced, a resource-group
// inventory, one table per confirmed
// resource category, a generic fallback table for anything
// unrecognized, and an explicit note on what a snapshot document
// cannot show. Every dynamic string is escaped through
// internal/render/markdown's destination-aware helpers; the only
// variable input is the injected artifact time.
package azure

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

// azureReportTOC is every H2 heading this renderer writes, in emission
// order kept in sync with Render's own section list by hand (see
// markdown.TableOfContent's doc comment). Signature has no heading of
// its own (it goes straight under the title, matching every other
// vendor report) and so is not listed here.
var azureReportTOC = []string{
	"Snapshot overview",
	"Hierarchy",
	"Subscriptions",
	"Resource groups",
	"Virtual Machines",
	"Storage Accounts",
	"Disks",
	"Virtual Networks",
	"Subnets",
	"Network Security Groups",
	"Public IP Addresses",
	"Load Balancers",
	"Network Interfaces",
	"Bastion Hosts",
	"SQL Virtual Machines",
	"Other resources",
	"Connections",
	"Groups",
	"Out of scope for this report",
}

// reportTitle appends the document's own scope name to the report
// title when present; falls back to the plain title otherwise, rather
// than fabricating a name.
func reportTitle(scopeName string) string {
	const base = "OSIRIS JSON Microsoft Azure report"
	if scopeName == "" {
		return base
	}
	return base + " for " + markdown.Text(scopeName)
}

// ReportRenderer renders a ReportModel as Markdown.
// The zero value is not usable; construct one with NewReportRenderer.
type ReportRenderer struct {
	model        ReportModel
	artifact     time.Time
	xlsxFileName string
}

// NewReportRenderer returns a renderer for model. artifactTime is this
// render's own generation time, distinct from the document's own
// metadata.timestamp (which appears in the Signature section
// regardless); the zero time omits the "Report generated" row.
// xlsxFileName is the .xlsx companion's own file name (not a path),
// named literally in the invite note wherever NeedsXLSXCompanion is
// true; pass "" when the caller has no companion file name yet.
func NewReportRenderer(model ReportModel, artifactTime time.Time, xlsxFileName string) *ReportRenderer {
	return &ReportRenderer{model: model, artifact: artifactTime.UTC(), xlsxFileName: xlsxFileName}
}

// Render writes the Markdown report to w.
func (r *ReportRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &azureMDPrinter{w: cw, xlsxFileName: r.xlsxFileName}

	title := reportTitle(r.model.Signature.ScopeName)
	if r.model.Selection != nil {
		title += " (selected resource groups)"
	}
	p.linef("# %s", title)
	p.blank()
	partialSelectionWarning(p, r.model)

	if err := ctx.Err(); err != nil {
		return err
	}
	sectionSignature(p, r.model, r.artifact)

	p.raw(markdown.TableOfContentsSection(reportTOC(r.model)))

	sections := []func(*azureMDPrinter, ReportModel){sectionOverview}
	if r.model.Selection != nil {
		sections = append(sections, sectionSelection)
	}
	sections = append(sections,
		sectionHierarchy,
		sectionSubscriptions,
		sectionResourceGroups,
	)
	for _, c := range categoryOrder {
		label := c.label
		sections = append(sections, func(p *azureMDPrinter, m ReportModel) {
			sectionCategory(p, m, label)
		})
	}
	sections = append(sections, sectionOther, sectionConnections, sectionGroups, sectionScopeNote)

	for _, section := range sections {
		if err := ctx.Err(); err != nil {
			return err
		}
		section(p, r.model)
	}

	return cw.Err()
}

// sectionSignature is the document's own provenance, as a table: the
// exact input hash and every "metadata" field the document carries. No
// heading (matches every other vendor report): it goes straight under
// the title.
func sectionSignature(p *azureMDPrinter, m ReportModel, artifact time.Time) {
	s := m.Signature
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	p.linef("| Document fingerprint (SHA-256) | `%s` |", hexOnlySHA(s.InputSHA256))
	if !artifact.IsZero() {
		p.linef("| Report generated | %s |", artifact.Format(time.RFC3339))
	}
	p.linef("| Snapshot timestamp | %s |", markdown.TableCell(s.Timestamp))
	p.linef("| OSIRIS JSON Producer | %s |", markdown.TableCell(s.GeneratorName))
	p.linef("| OSIRIS JSON Producer version | %s |", markdown.TableCell(s.GeneratorVersion))
	p.linef("| OSIRIS JSON Producer URL | %s |", generatorURLCell(s.GeneratorURL))
	p.linef("| Scope purpose | %s |", markdown.TableCell(s.ScopePurpose))
	p.linef("| Scope providers | %s |", joinOrAbsentCell(s.ScopeProviders))
	p.linef("| Scope name | %s |", joinOrAbsentCell(s.ScopeAccountNames))
	p.linef("| Scope accounts | %s |", joinOrAbsentCell(s.ScopeAccounts))
	p.linef("| Scope regions | %s |", joinOrAbsentCell(s.ScopeRegions))
	extra := "(none)"
	if len(s.ExtraMetadataKeys) > 0 {
		extra = joinOrAbsentCell(s.ExtraMetadataKeys)
	}
	p.linef("| Additional metadata fields | %s |", extra)
	if len(m.Regions) > 0 {
		p.linef("| Regions observed among this document's resources | %s |", joinOrAbsentCell(m.Regions))
	}
	p.blank()
}

func generatorURLCell(url string) string {
	if url == "" {
		return "(absent)"
	}
	return markdown.Link(url, url)
}

func joinOrAbsentCell(vals []string) string {
	if len(vals) == 0 {
		return "(absent)"
	}
	out := vals[0]
	for _, v := range vals[1:] {
		out += ", " + v
	}
	return markdown.TableCell(out)
}

func hexOnlySHA(s string) string {
	if s == "" {
		return "(unknown)"
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "(unknown)"
		}
	}
	return s
}

// xlsxInviteNote returns the line inviting the reader to the .xlsx
// companion for what, or "" when m does not need one.
func xlsxInviteNote(p *azureMDPrinter, m ReportModel, what string) string {
	if !m.NeedsXLSXCompanion() {
		return ""
	}
	file := "the accompanying spreadsheet (same file name, `.xlsx` extension)"
	if p.xlsxFileName != "" {
		safe := strings.ReplaceAll(p.xlsxFileName, "`", "")
		file = "`" + safe + "`"
	}
	return "The complete " + what + " is also available in " + file + " for easier sorting and filtering."
}

// overviewTopCategories is how many resource categories the Snapshot
// overview names; every category has its own section below.
const overviewTopCategories = 5

// sectionOverview is a short factual introduction, as a Field/Value
// table, restating values this report already carries: scope, snapshot
// timestamp, OSIRIS JSON Producer, totals, the exported subscription by
// name, referenced-only subscriptions, resource groups, the largest
// resource categories and the regions recorded on resources. It draws
// no conclusion from them.
func sectionOverview(p *azureMDPrinter, m ReportModel) {
	s := m.Signature
	p.line("## Snapshot overview")
	p.blank()
	if m.Selection != nil {
		p.line("This report covers the selected resource groups and the structural context they cannot")
		p.line("be read without (see Selection). Every selected resource, connection, and group is listed")
		p.line("in the sections that follow, or in the accompanying spreadsheet where a table is too long")
		p.line("for this document. The values below restate what the document records; they are not an")
		p.line("assessment.")
	} else if m.NeedsXLSXCompanion() {
		p.line("This is an exhaustive inventory report: every resource, connection, and group in the")
		p.line("snapshot is listed in the sections that follow, or in the accompanying spreadsheet")
		p.line("where a table is too long for this document. The values below restate what the")
		p.line("document records; they are not an assessment.")
	} else {
		p.line("This is an exhaustive inventory report: every resource, connection, and group in the")
		p.line("snapshot is listed in the sections that follow. The values below restate what the")
		p.line("document records; they are not an assessment.")
	}
	p.blank()
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	row := func(field, value string) { p.linef("| %s | %s |", field, value) }
	scope := s.ScopeName
	if scope == "" {
		scope = "(absent)"
	}
	row("Scope", markdown.TableCell(scope))
	row("Snapshot timestamp", markdown.TableCell(s.Timestamp))
	row("OSIRIS JSON Producer", markdown.TableCell(s.GeneratorName+" "+s.GeneratorVersion))
	if sel := m.Selection; sel != nil {
		row("Contents", fmt.Sprintf("%d of %d resources, %d of %d connections, %d of %d groups in the snapshot",
			sel.Resources.Selected, sel.Resources.Total, sel.Connections.Selected, sel.Connections.Total,
			sel.Groups.Selected, sel.Groups.Total))
	} else {
		row("Contents", fmt.Sprintf("%d resources, %d connections, %d groups", m.Totals.Resources, m.Totals.Connections, m.Totals.Groups))
	}
	exported, referenced, uncovered := splitSubscriptions(m.Subscriptions)
	if len(exported) == 0 {
		row("Exported subscription", "(none marked exported in the catalog)")
	} else {
		names := make([]string, 0, len(exported))
		for _, sub := range exported {
			names = append(names, subscriptionLabel(sub))
		}
		row("Exported subscription", markdown.TableCell(strings.Join(names, ", ")))
	}
	if len(referenced)+len(uncovered) > 0 {
		named := 0
		for _, sub := range referenced {
			if sub.Name != "(absent)" {
				named++
			}
		}
		value := fmt.Sprintf("%d referenced only (%d with a catalog name, %d without)", len(referenced), named, len(referenced)-named)
		if len(uncovered) > 0 {
			value += fmt.Sprintf("; %d named by resources but absent from the catalog", len(uncovered))
		}
		row("Other subscriptions", value)
	}
	row("Resource groups", fmt.Sprintf("%d", len(m.ResourceGroups)))
	type cat struct {
		label string
		n     int
	}
	var cats []cat
	for _, c := range m.Categories {
		if len(c.Rows) > 0 {
			cats = append(cats, cat{c.Label, len(c.Rows)})
		}
	}
	if len(m.Other.Rows) > 0 {
		cats = append(cats, cat{otherCategoryLabel, len(m.Other.Rows)})
	}
	sort.SliceStable(cats, func(i, j int) bool { return cats[i].n > cats[j].n })
	if len(cats) > overviewTopCategories {
		cats = cats[:overviewTopCategories]
	}
	if len(cats) == 0 {
		row("Largest resource categories", "(none)")
	} else {
		parts := make([]string, 0, len(cats))
		for _, c := range cats {
			parts = append(parts, fmt.Sprintf("%s (%d)", c.label, c.n))
		}
		row("Largest resource categories", strings.Join(parts, ", "))
	}
	if len(m.RegionCounts) == 0 {
		row("Regions recorded on resources", "no resource records a region")
	} else {
		parts := make([]string, 0, len(m.RegionCounts))
		for _, r := range m.RegionCounts {
			parts = append(parts, fmt.Sprintf("%s (%d)", markdown.TableCell(r.Region), r.Resources))
		}
		row("Regions recorded on resources", strings.Join(parts, ", "))
	}
	if m.NeedsXLSXCompanion() {
		row("Tags", "tables show each resource's tag count; every tag key and value is in the companion workbook")
	} else {
		row("Tags", "tables list each resource's tags as key=value pairs")
	}
	p.blank()
}

// splitSubscriptions partitions rows by catalog coverage: exported,
// reference-only, and those a resource names that the catalog does not
// list at all.
func splitSubscriptions(rows []SubscriptionRow) (exported, referenced, uncovered []SubscriptionRow) {
	for _, r := range rows {
		switch r.Coverage {
		case coverageExported:
			exported = append(exported, r)
		case coverageReferenceOnly:
			referenced = append(referenced, r)
		default:
			uncovered = append(uncovered, r)
		}
	}
	return exported, referenced, uncovered
}

// subscriptionLabel is "name (id)", or the bare id when unnamed.
func subscriptionLabel(r SubscriptionRow) string {
	if r.Name == "(absent)" {
		return r.ID
	}
	return r.Name + " (" + r.ID + ")"
}

func sectionHierarchy(p *azureMDPrinter, m ReportModel) {
	p.line("## Hierarchy")
	p.blank()
	if len(m.Hierarchy) == 0 {
		p.line("No management group or subscription resource in this document.")
		p.blank()
		return
	}
	p.line("| Kind | Name | Parent |")
	p.line("| --- | --- | --- |")
	for _, h := range m.Hierarchy {
		p.linef("| %s | %s | %s |", markdown.TableCell(h.Kind), markdown.TableCell(h.Name), markdown.TableCell(h.Parent))
	}
	p.blank()
}

// sectionSubscriptions shows the exported (inventoried) subscription by
// name, then summarizes the subscriptions the snapshot only references:
// how many, how many the catalog names, how many have a recorded
// tenant. It never presents a referenced subscription as inventoried or
// as belonging to the exported tenant. The full referenced list follows,
// or moves to the .xlsx companion above azureXLSXRowThreshold rows.
func sectionSubscriptions(p *azureMDPrinter, m ReportModel) {
	p.line("## Subscriptions")
	p.blank()
	if len(m.Subscriptions) == 0 {
		p.line("No subscription is named by this document.")
		p.blank()
		return
	}
	exported, referenced, uncovered := splitSubscriptions(m.Subscriptions)
	p.line("Exported: the subscription this snapshot inventoried.")
	p.blank()
	if len(exported) == 0 {
		p.line("No subscription is marked exported in the document's catalog.")
		p.blank()
	} else {
		writeSubscriptionTable(p, exported)
	}
	others := append(append([]SubscriptionRow(nil), referenced...), uncovered...)
	if len(others) == 0 {
		return
	}
	p.line("Referenced only: subscriptions that resources in this snapshot point at (for example a")
	p.line("VNet peering or a private DNS zone link). They were not inventoried by this snapshot, and")
	p.line("a tenant is shown only where the document's catalog records one.")
	p.blank()
	named, withTenant := 0, 0
	for _, r := range referenced {
		if r.Name != "(absent)" {
			named++
		}
		if r.Tenant != "(absent)" {
			withTenant++
		}
	}
	p.line("| Measure | Count |")
	p.line("| --- | --: |")
	p.linef("| Referenced-only subscriptions | %d |", len(referenced))
	p.linef("| With a catalog name | %d |", named)
	p.linef("| Without a catalog name | %d |", len(referenced)-named)
	p.linef("| With a tenant recorded in the catalog | %d |", withTenant)
	if len(uncovered) > 0 {
		p.linef("| Named by resources but absent from the catalog | %d |", len(uncovered))
	}
	p.blank()
	if len(others) > azureXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, "subscription list"); note != "" {
			p.line(note)
			p.blank()
		}
		p.linef("%d subscription(s) table moved to the accompanying spreadsheet above this row count.", len(others))
		p.blank()
		return
	}
	writeSubscriptionTable(p, others)
}

func writeSubscriptionTable(p *azureMDPrinter, rows []SubscriptionRow) {
	p.line("| Subscription | Name | Tenant | Coverage | Resources |")
	p.line("| --- | --- | --- | --- | --: |")
	for _, s := range rows {
		p.linef("| %s | %s | %s | %s | %d |", markdown.TableCell(s.ID), markdown.TableCell(s.Name),
			markdown.TableCell(s.Tenant), markdown.TableCell(s.Coverage), s.Resources)
	}
	p.blank()
}

// sectionResourceGroups lists every resource group with a concise set
// of columns; above azureXLSXRowThreshold rows the table moves to the
// .xlsx companion, which also carries one column per tag key.
func sectionResourceGroups(p *azureMDPrinter, m ReportModel) {
	p.line("## Resource groups")
	p.blank()
	if len(m.ResourceGroups) == 0 {
		p.line("This document records no resource group membership.")
		p.blank()
		return
	}
	if len(m.ResourceGroups) > azureXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, "resource group inventory"); note != "" {
			p.line(note)
			p.blank()
		}
		p.linef("%d resource group(s) table moved to the accompanying spreadsheet above this row count.", len(m.ResourceGroups))
		p.blank()
		return
	}
	p.line("| Name | Region | Status | State | Resources | Tags |")
	p.line("| --- | --- | --- | --- | --: | --- |")
	for _, rg := range m.ResourceGroups {
		p.linef("| %s | %s | %s | %s | %d | %s |",
			markdown.TableCell(rg.Name), markdown.TableCell(rg.Region), markdown.TableCell(rg.Status),
			markdown.TableCell(rg.State), rg.ResourceCount, tagsCell(m, rg.Tags))
	}
	p.blank()
}

// tagsCell is a table's single Tags cell: the tag count when the .xlsx
// companion (one column per tag key) is written for this document, or
// every tag as sorted "key=value" pairs when it is not, so no tag is
// ever only in a file that does not exist.
func tagsCell(m ReportModel, tags map[string]string) string {
	if len(tags) == 0 {
		return "(none)"
	}
	if m.NeedsXLSXCompanion() {
		return fmt.Sprintf("%d", len(tags))
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+tags[k])
	}
	return markdown.TableCell(strings.Join(parts, "; "))
}

// sectionCategory writes one confirmed resource category's table,
// looked up from m.Categories by label. Above azureXLSXRowThreshold
// rows, the table moves to the .xlsx companion entirely and only the
// count stays inline same compacting rule as every other vendor
// report.
func sectionCategory(p *azureMDPrinter, m ReportModel, label string) {
	p.linef("## %s", label)
	p.blank()
	var rows []ResourceRow
	for _, c := range m.Categories {
		if c.Label == label {
			rows = c.Rows
		}
	}
	writeResourceTable(p, m, label, rows)
}

func sectionOther(p *azureMDPrinter, m ReportModel) {
	p.line("## Other resources")
	p.blank()
	p.line("Every resource whose type is not one of the categories above present in full, per " +
		"\"generic first, provider optional\": an unrecognized type is never dropped from this report.")
	p.blank()
	writeResourceTable(p, m, otherCategoryLabel, m.Other.Rows)
}

func writeResourceTable(p *azureMDPrinter, m ReportModel, what string, rows []ResourceRow) {
	if len(rows) == 0 {
		p.line("None in this document.")
		p.blank()
		return
	}
	if len(rows) > azureXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, strings.ToLower(what)); note != "" {
			p.line(note)
			p.blank()
		}
		p.linef("%d resource(s) table moved to the accompanying spreadsheet above this row count.", len(rows))
		p.blank()
		return
	}
	if labelShowsAddressRange(what) {
		p.line("| Name | Address range | Resource Group | Region | ARM Type | Status | State | Tags |")
		p.line("| --- | --- | --- | --- | --- | --- | --- | --- |")
	} else {
		p.line("| Name | Resource Group | Region | ARM Type | Status | State | Tags |")
		p.line("| --- | --- | --- | --- | --- | --- | --- |")
	}
	for _, r := range rows {
		name := markdown.TableCell(r.Name)
		if labelShowsAddressRange(what) {
			name += " | " + markdown.TableCell(r.AddressRange)
		}
		p.linef("| %s | %s | %s | %s | %s | %s | %s |",
			name, markdown.TableCell(r.ResourceGroup), markdown.TableCell(r.Region),
			markdown.TableCell(r.ARMType), markdown.TableCell(r.Status), markdown.TableCell(r.State),
			tagsCell(m, r.Tags))
	}
	p.blank()
}

// sectionConnections lists every connection as the document records it:
// its literal type and direction and each endpoint's name and type. A
// connection records a relationship, not a verified traffic flow. Above
// azureXLSXRowThreshold rows the table moves to the .xlsx companion,
// which also carries every connection and endpoint identifier.
func sectionConnections(p *azureMDPrinter, m ReportModel) {
	p.line("## Connections")
	p.blank()
	if len(m.Connections) == 0 {
		p.line("None in this document.")
		p.blank()
		return
	}
	p.line("Each row is one relationship the snapshot records, with its literal type and direction;")
	p.line("it is not a verified traffic flow.")
	p.blank()
	if len(m.Connections) > azureXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, "connection list"); note != "" {
			p.line(note)
			p.blank()
		}
		p.linef("%d connection(s) table moved to the accompanying spreadsheet above this row count.", len(m.Connections))
		p.blank()
		return
	}
	p.line("| Type | Source | Source type | Target | Target type | Direction |")
	p.line("| --- | --- | --- | --- | --- | --- |")
	for _, c := range m.Connections {
		p.linef("| %s | %s | %s | %s | %s | %s |",
			markdown.TableCell(c.Type), markdown.TableCell(c.SourceName), markdown.TableCell(c.SourceType),
			markdown.TableCell(c.TargetName), markdown.TableCell(c.TargetType), markdown.TableCell(c.Direction))
	}
	p.blank()
}

// sectionGroups lists every group (management groups, subscriptions,
// resource groups, regions, and any other type) with its parent and
// literal member and child counts; when no .xlsx companion is written,
// each group's members are listed by name too, so membership is never
// only in a file that does not exist. Above azureXLSXRowThreshold rows
// the table moves to the companion.
func sectionGroups(p *azureMDPrinter, m ReportModel) {
	p.line("## Groups")
	p.blank()
	if len(m.Groups) == 0 {
		p.line("None in this document.")
		p.blank()
		return
	}
	if len(m.Groups) > azureXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, "group and membership list"); note != "" {
			p.line(note)
			p.blank()
		}
		p.linef("%d group(s) table moved to the accompanying spreadsheet above this row count.", len(m.Groups))
		p.blank()
		return
	}
	withMembers := !m.NeedsXLSXCompanion()
	if withMembers {
		p.line("| Name | Type | Parent | Members | Children | Member names |")
		p.line("| --- | --- | --- | --: | --: | --- |")
	} else {
		p.line("| Name | Type | Parent | Members | Children |")
		p.line("| --- | --- | --- | --: | --: |")
	}
	for _, g := range m.Groups {
		parent := g.ParentName
		if parent == "" {
			parent = "(root)"
		}
		line := fmt.Sprintf("| %s | %s | %s | %d | %d |",
			markdown.TableCell(g.Name), markdown.TableCell(g.Type), markdown.TableCell(parent), g.Members, g.Children)
		if withMembers {
			names := "(none)"
			if len(g.MemberNames) > 0 {
				names = markdown.TableCell(strings.Join(g.MemberNames, ", "))
			}
			line += " " + names + " |"
		}
		p.line(line)
	}
	p.blank()
}

// sectionScopeNote explains what a single OSIRIS JSON snapshot cannot
// show and points at the OSIRIS JSON Producer's own documentation page
// for future coverage the URL comes from the document's own
// metadata.generator.url, never hardcoded.
func sectionScopeNote(p *azureMDPrinter, m ReportModel) {
	p.line("## Out of scope for this report")
	p.blank()
	p.line("This report reflects a point-in-time OSIRIS JSON snapshot: resource inventory and " +
		"assertions the document itself carries, not a live Azure Monitor metrics, cost data, policy " +
		"or RBAC assignments, activity logs, or a Well-Architected assessment. A resource type this " +
		"OSIRIS JSON Producer version does not yet emit properties for shows \"(absent)\" fields above rather than " +
		"a guess or invented value.")
	if url := m.Signature.GeneratorURL; url != "" {
		p.blank()
		p.line("Coverage and report capabilities may grow in a future release of the OSIRIS JSON Producer for Microsoft Azure, see " +
			markdown.Link(url, url) + " for what it currently emits.")
	}
	p.blank()
}

// printer

type azureMDPrinter struct {
	w            *render.CheckedWriter
	xlsxFileName string
}

func (p *azureMDPrinter) line(s string) { _, _ = p.w.WriteString(s + "\n") }
func (p *azureMDPrinter) blank()        { _, _ = p.w.WriteString("\n") }
func (p *azureMDPrinter) raw(s string)  { _, _ = p.w.WriteString(s) }
func (p *azureMDPrinter) linef(format string, a ...any) {
	_, _ = p.w.WriteString(fmt.Sprintf(format, a...) + "\n")
}
