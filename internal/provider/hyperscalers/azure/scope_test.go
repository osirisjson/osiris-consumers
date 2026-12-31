// This file tests the azure-rg v1 selection policy against the OSIRIS
// JSON Producer's golden spoke and hub documents, and the way the Azure
// Markdown, workbook and topology page present a selection.

package azure

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/scope"
	"go.osirisjson.org/consumers/internal/topology"
)

// selectFixture applies the policy to fixture and returns the subset,
// its graph and the selection.
func selectFixture(t *testing.T, fixture string, selectors ...string) (*document.Document, *graph.Graph, *scope.Selection) {
	t.Helper()
	doc, g := loadGraph(t, fixture)
	sub, sel, err := scope.Select(context.Background(), doc, g, ScopePolicy(g, doc.Metadata), scope.Request{Selectors: selectors})
	if err != nil {
		t.Fatal(err)
	}
	sg, err := graph.Build(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return sub, sg, sel
}

// contextNames returns the sorted names of the context resources, each
// with the rules that added it.
func contextNames(g *graph.Graph, sel *scope.Selection) []string {
	var out []string
	for id, role := range sel.ResourceRole {
		if role != scope.RoleContext {
			continue
		}
		var rules []string
		for _, e := range sel.Evidence[id] {
			if !slices.Contains(rules, e.Rule) {
				rules = append(rules, e.Rule)
			}
		}
		out = append(out, g.Resources[id].Name+" "+strings.Join(rules, ","))
	}
	slices.Sort(out)
	return out
}

func TestScopePolicySpokeApp(t *testing.T) {
	_, g, sel := selectFixture(t, azureFixture, "RG-LAB-SPOKE-APP")
	if sel.Seeds != 18 {
		t.Fatalf("seeds = %d, want 18", sel.Seeds)
	}
	// Every resource one connection away from the app's own resources
	// (C8 catches the metric alert's dependencies on the data resource
	// group), the subnets those context resources sit in (C9: the
	// private endpoint's LAB-SNET-PE, the SQL MI's LAB-SNET-SQLMI), plus
	// the VNet and associations of the kept subnets. A private endpoint
	// reaches its subnet through the NIC it contains, so C9 brings that
	// NIC first. Nothing two hops away: LAB-SNET-DATA (a subnet nothing
	// selected sits in) and the peered hub VNet stay out.
	want := []string{
		"LAB-ASG-APP C4",
		"LAB-PE-ACR01 C6",
		"LAB-PE-ACR01-nic C9",
		"LAB-PE-WEB01 C6",
		"LAB-PE-WEB01-nic C9",
		"LAB-SNET-APP C1",
		"LAB-SNET-INTEG C1",
		"LAB-SNET-PE C9",
		"LAB-SNET-SQLMI C9",
		"LAB-SPOKE-KV01 C8",
		"LAB-SPOKE-NSG C4",
		"LAB-SPOKE-RT C4",
		"LAB-SPOKE-VNET C2",
		"lab-sqlmi01 C8",
		"labspokesa01 C8",
	}
	if got := contextNames(g, sel); !slices.Equal(got, want) {
		t.Fatalf("context = %v\nwant %v", got, want)
	}
	if m := sel.Matched[0]; m.Qualifier != "LAB-SPOKE-SUB" {
		t.Fatalf("qualifier = %q, want the subscription name", m.Qualifier)
	}
}

func TestScopePolicyIsOneHop(t *testing.T) {
	_, sg, sel := selectFixture(t, hubFixture, "RG-LAB-HUB-NVA")
	// A selected NVA's BGP peer, its load balancer, its public IP and
	// its backup vault are one connection away and come in through C8.
	for _, want := range []string{"LAB-HUB-ARS C8", "LAB-HUB-ILB C8", "LAB-NVA01-PIP C8", "LAB-HUB-RSV01 C8"} {
		if !slices.Contains(contextNames(sg, sel), want) {
			t.Errorf("context lacks %q: %v", want, contextNames(sg, sel))
		}
	}
	// Every context resource is reached from a seed, except the VNet of
	// a kept subnet (C2) and a kept subnet's association (C4).
	for id, role := range sel.ResourceRole {
		if role != scope.RoleContext {
			continue
		}
		for _, e := range sel.Evidence[id] {
			from := sel.ResourceRole[e.From]
			if from == scope.RoleSeed {
				continue
			}
			if (e.Rule == "C2" || e.Rule == "C4") && sg.Resources[e.From].Type == "network.subnet" {
				continue
			}
			if e.Rule == "C9" && sg.Resources[id].Type == "network.subnet" {
				continue
			}
			t.Errorf("%s reached through %s from context resource %s: two hops", id, e.Rule, e.From)
		}
	}
	// The Route Server is placed in its own subnet and VNet (C9, C2),
	// but its public IP and its alert, a second hop, stay out.
	names := contextNames(sg, sel)
	if !slices.Contains(names, "RouteServerSubnet C9") {
		t.Errorf("the Route Server's subnet is missing: %v", names)
	}
	for _, n := range names {
		if strings.HasPrefix(n, "LAB-HUB-ARS-PIP") || strings.HasPrefix(n, "LAB-HUB-ARS-BGP") {
			t.Errorf("%s is two hops away", n)
		}
	}
	// The Route Server keeps its own resource group, as a supporting
	// group holding only what was selected from it.
	for _, grp := range sg.Groups {
		if grp.Name == "RG-LAB-HUB-NET" && sel.GroupRole[grp.ID] != scope.GroupSupporting {
			t.Errorf("RG-LAB-HUB-NET role = %q", sel.GroupRole[grp.ID])
		}
	}
}

func TestScopePolicyQualifiesBySubscriptionNameOrID(t *testing.T) {
	for _, sel := range []string{
		"LAB-SPOKE-SUB/RG-LAB-SPOKE-APP",
		"00000000-0000-4000-8000-000000000012/RG-LAB-SPOKE-APP",
		"group-logical.resourcegroup-rg-lab-spoke-app-18a25a34c941bf8f",
	} {
		_, _, s := selectFixture(t, azureFixture, sel)
		if s.Matched[0].Name != "RG-LAB-SPOKE-APP" {
			t.Errorf("%s matched %s", sel, s.Matched[0].Name)
		}
	}
}

func TestHasResourceGroups(t *testing.T) {
	_, g := loadGraph(t, azureFixture)
	if !HasResourceGroups(g) {
		t.Fatal("the spoke golden has resource groups")
	}
	if HasResourceGroups(&graph.Graph{}) {
		t.Fatal("an empty graph has none")
	}
}

func TestSelectedReportPresentsSelection(t *testing.T) {
	sub, g, sel := selectFixture(t, azureFixture, "RG-LAB-SPOKE-APP", "nope")
	m := BuildReportModel(g, sub.Metadata, sub.SHA256())
	m.Selection = sel

	var md bytes.Buffer
	if err := NewReportRenderer(m, fixedTime, "x.xlsx").Render(context.Background(), &md); err != nil {
		t.Fatal(err)
	}
	out := md.String()
	for _, want := range []string{
		"(selected resource groups)",
		`**Partial selection:** no resource group matched "nope"`,
		"- [Selection](#selection)",
		"## Selection",
		"| Resources | 33 of 47 in the snapshot: 18 in the selected resource groups, 15 context |",
		"### Context resources",
		"| LAB\\-SPOKE\\-VNET | network\\.vpc | RG\\-LAB\\-SPOKE\\-NET | C2 |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Markdown lacks %q", want)
		}
	}

	sheets := buildXLSXSheets(m)
	if sheets[0].Name != "Selection" {
		t.Fatalf("first sheet = %q, want Selection", sheets[0].Name)
	}
	for _, s := range sheets {
		switch s.Name {
		case "All resources":
			if n := len(s.Header); s.Header[n-2] != "Selection role" || s.Header[n-1] != "Selection evidence" {
				t.Errorf("All resources header = %v", s.Header)
			}
			if len(s.Rows) != sel.Resources.Selected {
				t.Errorf("All resources rows = %d, want %d", len(s.Rows), sel.Resources.Selected)
			}
		case "Groups":
			if n := len(s.Header); s.Header[n-1] != "Children in snapshot" {
				t.Errorf("Groups header = %v", s.Header)
			}
		}
	}
}

func TestUnselectedReportHasNoSelection(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	var md bytes.Buffer
	if err := NewReportRenderer(m, fixedTime, "").Render(context.Background(), &md); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(md.String(), "Selection") || buildXLSXSheets(m)[0].Name == "Selection" {
		t.Fatal("a whole-document report must not mention a selection")
	}
}

func TestSelectedTopologyBannerAndCounts(t *testing.T) {
	sub, g, sel := selectFixture(t, azureFixture, "RG-LAB-SPOKE-APP", "RG-LAB-SPOKE-DATA")
	model, err := topology.Build(context.Background(), sub, g)
	if err != nil {
		t.Fatal(err)
	}
	r := NewTopologyRenderer(model, g, sub.Metadata, fixedTime).WithSelection(sel)
	var out bytes.Buffer
	if err := r.Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{`id="selection-banner"`, "(selected resource groups)", "Resources: 45 of 47 in the snapshot"} {
		if !strings.Contains(s, want) {
			t.Errorf("topology lacks %q", want)
		}
	}
	rc := r.RelationshipCounts()
	if rc.Drawn+rc.Represented+rc.NotDrawn != sel.Connections.Selected {
		t.Fatalf("drawn %d + represented %d + not drawn %d != selected %d", rc.Drawn, rc.Represented, rc.NotDrawn, sel.Connections.Selected)
	}
	if first, second := r.Page(), r.Page(); first != second || first.Format == "" {
		t.Fatal("Page must be stable")
	}

	// Without a selection the page has no banner and keeps its header.
	doc, fg, fm := loadFixture(t, azureFixture)
	var plain bytes.Buffer
	if err := NewTopologyRenderer(fm, fg, doc.Metadata, fixedTime).Render(context.Background(), &plain); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.String(), "selection-banner") || strings.Contains(plain.String(), "selected resource groups") {
		t.Fatal("a whole-document page must not carry a selection banner")
	}
}
