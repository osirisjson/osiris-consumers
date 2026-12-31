// This file tests the Microsoft Azure report model: categories,
// hierarchy, subscriptions, regions and evidence collections.

package azure

import (
	"context"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

func loadGraph(t *testing.T, rel string) (*document.Document, *graph.Graph) {
	t.Helper()
	doc, g, _ := loadFixture(t, rel)
	return doc, g
}

func TestBuildReportModelCategoriesAndHierarchy(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	byLabel := make(map[string]int, len(m.Categories))
	tracked := 0
	for _, c := range m.Categories {
		byLabel[c.Label] = len(c.Rows)
		tracked += len(c.Rows)
	}
	want := map[string]int{
		"Virtual Machines":        2,
		"Storage Accounts":        1,
		"Disks":                   2,
		"Virtual Networks":        2,
		"Subnets":                 5,
		"Network Security Groups": 1,
		"Public IP Addresses":     0,
		"Load Balancers":          0,
		"Network Interfaces":      6,
		"Bastion Hosts":           0,
		"SQL Virtual Machines":    1,
	}
	for label, count := range want {
		if got := byLabel[label]; got != count {
			t.Errorf("category %q has %d rows, want %d", label, got, count)
		}
	}
	// Every type without its own category is listed under "Other
	// resources"; only the resource group's own entries are folded into
	// the resource-group table.
	if len(m.Other.Rows) != 24 {
		t.Errorf("Other has %d rows, want 24", len(m.Other.Rows))
	}
	if got := tracked + len(m.Other.Rows) + len(m.ResourceGroups); got != len(g.ResourceIDs) {
		t.Errorf("the report lists %d resources, the document has %d", got, len(g.ResourceIDs))
	}

	wantRG := map[string]int{"RG-LAB-SPOKE-APP": 18, "RG-LAB-SPOKE-DATA": 10, "RG-LAB-SPOKE-NET": 18}
	if len(m.ResourceGroups) != len(wantRG) {
		t.Fatalf("expected %d resource groups, got %d", len(wantRG), len(m.ResourceGroups))
	}
	for _, rg := range m.ResourceGroups {
		if rg.ResourceCount != wantRG[rg.Name] {
			t.Errorf("resource group %q count = %d, want %d", rg.Name, rg.ResourceCount, wantRG[rg.Name])
		}
	}

	if len(m.Hierarchy) != 3 {
		t.Fatalf("expected 3 hierarchy rows (2 management groups + 1 subscription), got %d: %+v", len(m.Hierarchy), m.Hierarchy)
	}
}

func TestBuildReportModelSignature(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	s := m.Signature
	if s.InputSHA256 == "" {
		t.Error("InputSHA256 must not be empty")
	}
	if s.GeneratorName != "osirisjson-producer-azure" {
		t.Errorf("GeneratorName = %q", s.GeneratorName)
	}
	if s.ScopeName != "LAB-SPOKE-SUB" {
		t.Errorf("ScopeName = %q", s.ScopeName)
	}
	if s.ScopePurpose != "audit" {
		t.Errorf("ScopePurpose = %q", s.ScopePurpose)
	}
}

func TestNeedsXLSXCompanionThreshold(t *testing.T) {
	small := ReportModel{Categories: []ResourceCategory{{Label: "x", Rows: make([]ResourceRow, azureXLSXRowThreshold)}}}
	if small.NeedsXLSXCompanion() {
		t.Error("exactly at threshold must not trigger the companion")
	}
	big := ReportModel{Categories: []ResourceCategory{{Label: "x", Rows: make([]ResourceRow, azureXLSXRowThreshold+1)}}}
	if !big.NeedsXLSXCompanion() {
		t.Error("one row over threshold must trigger the companion")
	}
	bigRG := ReportModel{ResourceGroups: make([]ResourceGroupRow, azureXLSXRowThreshold+1)}
	if !bigRG.NeedsXLSXCompanion() {
		t.Error("resource groups over threshold must also trigger the companion")
	}
	bigOther := ReportModel{Other: ResourceCategory{Rows: make([]ResourceRow, azureXLSXRowThreshold+1)}}
	if !bigOther.NeedsXLSXCompanion() {
		t.Error("'Other resources over threshold must also trigger the companion")
	}
}

// TestBuildReportModelDoesNotHideAnythingFromTopologyPage proves the
// report is a complete inventory, unlike the curated topology page:
// storage.volume (hidden from the topology) and the resource group's
// own container.resourcegroup self-entry (also hidden there) both show
// up here the disk in its own category, the self-entry folded into
// the resource-group summary's own ResourceCount rather than dropped.
func TestBuildReportModelDoesNotHideAnythingFromTopologyPage(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	for _, c := range m.Categories {
		if c.Label == "Disks" && len(c.Rows) != 2 {
			t.Errorf("Disks category = %d rows, want 2 (the report never hides storage.volume)", len(c.Rows))
		}
	}
}

// TestBuildSubscriptionsFromCatalogAndResources covers item 3 on the
// hub fixture: the exported subscription first, then the referenced
// ones by identifier; catalog names and tenant names shown verbatim;
// an entry the catalog only gives a coverage for keeps "(absent)" for
// everything else, never an invented name or tenant.
func TestBuildSubscriptionsFromCatalogAndResources(t *testing.T) {
	doc, g := loadGraph(t, hubFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	want := []SubscriptionRow{
		{ID: "00000000-0000-4000-8000-000000000011", Name: "LAB-HUB-SUB", Tenant: "LAB-TENANT (" + labTenant + ")", Coverage: "exported", Resources: 53},
		{ID: spokeSubscription, Name: "LAB-SPOKE-SUB", Tenant: "LAB-TENANT (" + labTenant + ")", Coverage: "reference_only", Resources: 1},
		{ID: "00000000-0000-4000-8000-000000000014", Name: "LAB-PARTNER-SUB", Tenant: "LAB-PARTNER (00000000-0000-4000-8000-0000000000bb)", Coverage: "reference_only"},
		{ID: "00000000-0000-4000-8000-000000000015", Name: "(absent)", Tenant: "(absent)", Coverage: "reference_only"},
	}
	if len(m.Subscriptions) != len(want) {
		t.Fatalf("subscriptions = %+v, want %d rows", m.Subscriptions, len(want))
	}
	for i := range want {
		if m.Subscriptions[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, m.Subscriptions[i], want[i])
		}
	}
}

func TestBuildSubscriptionsWithoutCatalogUsesResourceAccounts(t *testing.T) {
	g := &graph.Graph{
		ResourceIDs: []string{"r1", "r2"},
		Resources: map[string]*document.Resource{
			"r1": {Provider: document.Provider{Account: "sub-a", Tenant: "tenant-a"}},
			"r2": {Provider: document.Provider{Subscription: "sub-b"}},
		},
	}
	got := buildSubscriptions(g, azureCatalog{})
	want := []SubscriptionRow{
		{ID: "sub-a", Name: "(absent)", Tenant: "tenant-a", Coverage: "(absent)", Resources: 1},
		{ID: "sub-b", Name: "(absent)", Tenant: "(absent)", Coverage: "(absent)", Resources: 1},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("buildSubscriptions = %+v, want %+v", got, want)
	}
}

// TestRegionsIncludeResourceGroupEntries: a region recorded only on a
// resource group's own entry is still a region recorded in the
// document.
func TestRegionsIncludeResourceGroupEntries(t *testing.T) {
	g := &graph.Graph{
		ResourceIDs: []string{"rg", "vm"},
		Resources: map[string]*document.Resource{
			"rg": {Type: rgResourceType, Provider: document.Provider{Region: "northeurope"}},
			"vm": {Type: "compute.vm", Provider: document.Provider{Region: "westeurope"}},
		},
	}
	m := BuildReportModel(g, document.Metadata{}, "")
	if len(m.Regions) != 2 || m.Regions[0] != "northeurope" || m.Regions[1] != "westeurope" {
		t.Errorf("Regions = %v, want [northeurope westeurope]", m.Regions)
	}
}

// TestEvidenceCollectionsAreComplete: the model behind the companion
// covers every resource, connection, group, membership and region of
// the hub fixture.
func TestEvidenceCollectionsAreComplete(t *testing.T) {
	doc, g := loadGraph(t, hubFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if len(m.AllResources) != len(doc.Topology.Resources) {
		t.Errorf("AllResources = %d, want %d", len(m.AllResources), len(doc.Topology.Resources))
	}
	if len(m.Connections) != len(doc.Topology.Connections) {
		t.Errorf("Connections = %d, want %d", len(m.Connections), len(doc.Topology.Connections))
	}
	if len(m.Groups) != len(doc.Topology.Groups) {
		t.Errorf("Groups = %d, want %d", len(m.Groups), len(doc.Topology.Groups))
	}
	members := 0
	for _, grp := range doc.Topology.Groups {
		members += len(grp.Members)
	}
	if len(m.Memberships) != members {
		t.Errorf("Memberships = %d, want %d", len(m.Memberships), members)
	}
	regioned := 0
	for _, r := range doc.Topology.Resources {
		if r.Provider.Region != "" {
			regioned++
		}
	}
	sum := 0
	for _, r := range m.RegionCounts {
		sum += r.Resources
	}
	if sum != regioned {
		t.Errorf("region census = %d, want %d", sum, regioned)
	}
}

// TestUnclaimedResourceGroupEntryIsListed: a container.resourcegroup
// resource that no logical.resourcegroup group lists has no row to fold
// into, so it must appear among the other resources, not disappear.
func TestUnclaimedResourceGroupEntryIsListed(t *testing.T) {
	doc, err := document.Parse([]byte(`{"version":"1.0.0","metadata":{"timestamp":"2026-01-01T00:00:00Z"},"topology":{"resources":[
		{"id":"rg-a","type":"container.resourcegroup","name":"RG-LAB-A","provider":{"name":"azure"}},
		{"id":"rg-b","type":"container.resourcegroup","name":"RG-LAB-B","provider":{"name":"azure"}}
	],"groups":[{"id":"g-b","type":"logical.resourcegroup","name":"RG-LAB-B","members":["rg-b"]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if len(m.Other.Rows) != 1 || m.Other.Rows[0].ResourceID != "rg-a" {
		t.Errorf("Other = %+v, want only rg-a", m.Other.Rows)
	}
	if len(m.ResourceGroups) != 1 || m.ResourceGroups[0].Name != "RG-LAB-B" {
		t.Errorf("ResourceGroups = %+v, want only RG-LAB-B", m.ResourceGroups)
	}
}
