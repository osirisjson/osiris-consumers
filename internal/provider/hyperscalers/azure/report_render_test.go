// This file tests the Microsoft Azure Markdown report.

package azure

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/render/markdown"
)

func buildReportMD(t *testing.T, m ReportModel, artifactTime time.Time, xlsxFileName string) string {
	t.Helper()
	var buf bytes.Buffer
	r := NewReportRenderer(m, artifactTime, xlsxFileName)
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

func TestReportTitleAndSections(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	out := buildReportMD(t, m, fixedTime, "")

	if !strings.HasPrefix(out, "# OSIRIS JSON Microsoft Azure report for") {
		t.Errorf("unexpected title line: %q", strings.SplitN(out, "\n", 2)[0])
	}
	for _, want := range []string{
		"## Hierarchy", "## Subscriptions", "## Resource groups", "## Virtual Machines", "## Storage Accounts",
		"## Disks", "## Virtual Networks", "## Subnets", "## Network Security Groups",
		"## Public IP Addresses", "## Load Balancers", "## Network Interfaces",
		"## Bastion Hosts", "## SQL Virtual Machines", "## Other resources",
		"## Out of scope for this report",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing section %q", want)
		}
	}
}

func TestReportTitleFallsBackWithoutScopeName(t *testing.T) {
	out := buildReportMD(t, ReportModel{}, time.Time{}, "")
	if !strings.HasPrefix(out, "# OSIRIS JSON Microsoft Azure report\n") {
		t.Errorf("expected the plain title with no scope name, got %q", strings.SplitN(out, "\n", 2)[0])
	}
}

func TestReportArtifactTime(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if !strings.Contains(buildReportMD(t, m, fixedTime, ""), "Report generated | 2026-03-04T05:06:07Z") {
		t.Error("injected artifact time not stamped into the Signature table")
	}
	if strings.Contains(buildReportMD(t, m, time.Time{}, ""), "Report generated") {
		t.Error("zero artifact time must not stamp a Report generated row")
	}
}

func TestReportXLSXInviteNoteAppearsOnlyAboveThreshold(t *testing.T) {
	m := ReportModel{Categories: []ResourceCategory{{Label: "Virtual Machines", Rows: make([]ResourceRow, azureXLSXRowThreshold+1)}}}
	out := buildReportMD(t, m, time.Time{}, "microsoft-azure-report.xlsx")
	if !strings.Contains(out, "`microsoft-azure-report.xlsx`") {
		t.Error("expected the xlsx invite note naming the real file")
	}
	if strings.Contains(out, "| Name | Resource Group |") {
		t.Error("a category over threshold must not also render its inline table")
	}

	small := ReportModel{Categories: []ResourceCategory{{Label: "Virtual Machines", Rows: []ResourceRow{{Name: "vm1"}}}}}
	if strings.Contains(buildReportMD(t, small, time.Time{}, ""), "accompanying spreadsheet") {
		t.Error("a small document must not mention an xlsx companion at all")
	}
}

func TestReportInjectionSafety(t *testing.T) {
	m := ReportModel{
		Signature: SignatureInfo{ScopeName: "a\nb|c`d"},
		Categories: []ResourceCategory{
			{Label: "Virtual Machines", Rows: []ResourceRow{{Name: "| pipe | attempt |"}}},
		},
	}
	out := buildReportMD(t, m, time.Time{}, "")
	// markdown.TableCell backslash-escapes an embedded pipe rather than
	// removing it the raw, unescaped three-pipe name must never appear
	// verbatim (that would corrupt the table's column structure).
	if strings.Contains(out, "| | pipe | attempt | |") {
		t.Error("an unescaped pipe in a resource name reached the table row")
	}
	if !strings.Contains(out, `\| pipe \| attempt \|`) {
		t.Error("expected the resource name's pipes to be backslash-escaped")
	}
}

func TestReportCancellation(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := NewReportRenderer(m, time.Time{}, "")
	var buf bytes.Buffer
	if err := r.Render(ctx, &buf); err == nil {
		t.Fatal("expected cancellation to propagate")
	}
}

func TestReportPropagatesWriteError(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	r := NewReportRenderer(m, time.Time{}, "")
	if err := r.Render(context.Background(), failingWriter{}); err == nil {
		t.Fatal("expected the first write error to propagate")
	}
}

// TestReportSnapshotOverviewOnHubFixture: the Azure overview restates
// the hub fixture's own values and draws no conclusion.
func TestReportSnapshotOverviewOnHubFixture(t *testing.T) {
	doc, g := loadGraph(t, hubFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	out := buildReportMD(t, m, fixedTime, "")
	for _, want := range []string{
		"## Snapshot overview",
		"| Field | Value |",
		"| Scope | LAB\\-HUB\\-SUB |",
		"| Snapshot timestamp | 2026\\-01\\-01T00\\:00\\:00Z |",
		"| OSIRIS JSON Producer | " + markdown.Text(doc.Metadata.Generator.Name+" "+doc.Metadata.Generator.Version) + " |",
		"| Contents | 54 resources, 61 connections, 7 groups |",
		"| Exported subscription | LAB\\-HUB\\-SUB \\(00000000\\-0000\\-4000\\-8000\\-000000000011\\) |",
		"| Other subscriptions | 3 referenced only (2 with a catalog name, 1 without) |",
		"| Resource groups | 3 |",
		"| Regions recorded on resources | global (5), westeurope (48) |",
		"| Tags | tables show each resource's tag count; every tag key and value is in the companion workbook |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("overview missing %q", want)
		}
	}
	if ov, toc := strings.Index(out, "## Snapshot overview"), strings.Index(out, "## "+markdown.TOCHeading); ov < toc {
		t.Errorf("the overview is the first section after the table of contents")
	}
}

// TestReportSubscriptionsConnectionsAndGroupsOnHubFixture: the exported
// subscription is shown by name; referenced-only subscriptions are
// summarized without being presented as inventoried; every connection
// and group is listed, or, for the 61 connections above the row
// threshold, moved to the companion, where group member names are too;
// the obsolete scope subscriptions signature row is gone.
func TestReportSubscriptionsConnectionsAndGroupsOnHubFixture(t *testing.T) {
	doc, g := loadGraph(t, hubFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if !m.NeedsXLSXCompanion() {
		t.Fatal("fixture sanity: the hub fixture's 61 connections need the companion")
	}
	out := buildReportMD(t, m, fixedTime, "")
	for _, want := range []string{
		"Exported: the subscription this snapshot inventoried.",
		"| Referenced-only subscriptions | 3 |",
		"| With a catalog name | 2 |",
		"| Without a catalog name | 1 |",
		"They were not inventoried by this snapshot",
		"## Connections",
		"61 connection(s) table moved to the accompanying spreadsheet",
		"## Groups",
		"| Name | Type | Parent | Members | Children |\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q", want)
		}
	}
	if strings.Contains(out, "Scope subscriptions") {
		t.Error("the obsolete Scope subscriptions signature row must be gone")
	}
	groups := sectionBody(out, "## Groups")
	if rows := strings.Count(groups, "\n| ") - 2; rows != 7 {
		t.Errorf("group rows = %d, want 7", rows)
	}
}

// TestReportListsEveryConnectionOnSpokeFixture: at the row threshold
// (50 connections) no companion is needed and every connection is
// listed inline, never presented as a traffic flow.
func TestReportListsEveryConnectionOnSpokeFixture(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if m.NeedsXLSXCompanion() {
		t.Fatal("fixture sanity: the spoke fixture needs no companion")
	}
	out := buildReportMD(t, m, fixedTime, "")
	if !strings.Contains(out, "| Name | Type | Parent | Members | Children | Member names |") {
		t.Error("without a companion the groups table must name its members")
	}
	conn := sectionBody(out, "## Connections")
	for _, want := range []string{
		"it is not a verified traffic flow.",
		"| Type | Source | Source type | Target | Target type | Direction |",
	} {
		if !strings.Contains(conn, want) {
			t.Errorf("connections section missing %q", want)
		}
	}
	if rows := strings.Count(conn, "\n| ") - 2; rows != 46 {
		t.Errorf("connection rows = %d, want 46", rows)
	}
}

// sectionBody returns the text from heading up to the next "## ".
func sectionBody(out, heading string) string {
	i := strings.Index(out, heading)
	if i < 0 {
		return ""
	}
	rest := out[i+len(heading):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// TestLongTablesMoveToTheCompanionAndTagsBecomeCounts: above the row
// threshold the resource-group, connection and group tables move to the
// companion, and remaining tables show a tag count instead of one
// column per tag key.
func TestLongTablesMoveToTheCompanionAndTagsBecomeCounts(t *testing.T) {
	m := ReportModel{}
	for i := 0; i < azureXLSXRowThreshold+1; i++ {
		m.ResourceGroups = append(m.ResourceGroups, ResourceGroupRow{Name: fmt.Sprintf("FACTORY-%02d-rgp", i)})
		m.Connections = append(m.Connections, ConnectionRow{Type: "network"})
		m.Groups = append(m.Groups, GroupRow{Name: "g"})
	}
	m.Categories = []ResourceCategory{{Label: "Virtual Machines", Rows: []ResourceRow{{
		Name: "TEST-VM01", Tags: map[string]string{"env": "lab", "owner": "InGen", "cost": "x"},
	}}}}
	if !m.NeedsXLSXCompanion() {
		t.Fatal("expected the companion to be needed")
	}
	out := buildReportMD(t, m, time.Time{}, "report.xlsx")
	for _, want := range []string{
		"51 resource group(s) table moved to the accompanying spreadsheet",
		"51 connection(s) table moved to the accompanying spreadsheet",
		"51 group(s) table moved to the accompanying spreadsheet",
		"| Name | Resource Group | Region | ARM Type | Status | State | Tags |",
		"| TEST\\-VM01 |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q", want)
		}
	}
	vm := sectionBody(out, "## Virtual Machines")
	if !strings.Contains(vm, "| 3 |") || strings.Contains(vm, "env=lab") {
		t.Errorf("with a companion the Tags cell is a count: %s", vm)
	}
	if strings.Contains(out, "| env |") || strings.Contains(out, "| owner |") {
		t.Error("tag keys must never become report columns")
	}
}

// TestSignatureScopeNameFromExportedCatalogEntry: the "Scope name" row,
// right before "Scope accounts", is the catalog name of the exported
// scope account; with no catalog it is "(absent)", never invented.
func TestSignatureScopeNameFromExportedCatalogEntry(t *testing.T) {
	for _, tt := range []struct{ fx, want string }{
		{hubFixture, "| Scope name | LAB\\-HUB\\-SUB |\n| Scope accounts | 00000000\\-0000\\-4000\\-8000\\-000000000011 |"},
		{azureFixture, "| Scope name | LAB\\-SPOKE\\-SUB |\n| Scope accounts | 00000000\\-0000\\-4000\\-8000\\-000000000012 |"},
	} {
		doc, g := loadGraph(t, tt.fx)
		out := buildReportMD(t, BuildReportModel(g, doc.Metadata, doc.SHA256()), fixedTime, "")
		if !strings.Contains(out, tt.want) {
			t.Errorf("%s: signature missing %q", tt.fx, tt.want)
		}
	}
	doc, g := loadGraph(t, hubFixture)
	md := doc.Metadata
	md.Extra = nil // no catalog
	out := buildReportMD(t, BuildReportModel(g, md, doc.SHA256()), fixedTime, "")
	if !strings.Contains(out, "| Scope name | (absent) |") {
		t.Error("without a catalog the Scope name row must read (absent)")
	}
}
