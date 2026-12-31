// Tests for the Azure page against the OSIRIS JSON Producer's golden
// hub and spoke documents: an ExpressRoute circuit with its gateway and
// connection resource, an Azure Route Server with explicit BGP peers on
// a network virtual appliance pair, a route table with a resolved next
// hop, private endpoints, and a cross-subscription VNet stub described
// by the document's own tenant/subscription catalog. They pin what the
// page must show, and just as much what it must never imply: no Route
// Server <-> gateway route exchange, no next hop the document does not
// resolve, no name the catalog does not carry.
package azure

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/topology"
)

const (
	hubFixture    = "osiris/hyperscalers/azure/hub-spoke/hub/purpose/golden_audit.json"
	hubDocFixture = "osiris/hyperscalers/azure/hub-spoke/hub/purpose/golden_documentation.json"
)

// drawnCell is one mxCell of a rendered page.
type drawnCell struct {
	ID     string `xml:"id,attr"`
	Value  string `xml:"value,attr"`
	Style  string `xml:"style,attr"`
	Parent string `xml:"parent,attr"`
	Source string `xml:"source,attr"`
	Target string `xml:"target,attr"`
	Edge   string `xml:"edge,attr"`
}

// page renders a fixture and returns its cells by id plus every
// resource's cell id by resource name.
func page(t *testing.T, rel string) (cells map[string]drawnCell, edges []drawnCell, cellOf map[string]string, m *topology.Topology) {
	t.Helper()
	doc, g, model := loadFixture(t, rel)
	out := renderXML(t, doc, g, model, fixedTime)
	var file struct {
		Cells []drawnCell `xml:"diagram>mxGraphModel>root>mxCell"`
	}
	if err := xml.Unmarshal([]byte(out), &file); err != nil {
		t.Fatalf("output is not well-formed XML: %v", err)
	}
	cells = make(map[string]drawnCell, len(file.Cells))
	for _, c := range file.Cells {
		cells[c.ID] = c
		if c.Edge == "1" {
			edges = append(edges, c)
		}
	}
	idx := buildHierarchyIndex(model)
	cellOf = make(map[string]string, len(model.Nodes))
	for _, n := range model.Nodes {
		cellOf[n.Label] = idx.cellID[n.ID]
	}
	return cells, edges, cellOf, model
}

func TestGenericCountsAreUnchanged(t *testing.T) {
	want := map[string]topology.Counts{
		hubFixture:      {Nodes: 54, Edges: 61, Groups: 7},
		hubDocFixture:   {Nodes: 49, Edges: 45, Groups: 7},
		azureFixture:    {Nodes: 47, Edges: 46, Groups: 7},
		azureDocFixture: {Nodes: 42, Edges: 38, Groups: 7},
	}
	for _, rel := range allFixtures {
		_, _, _, m := page(t, rel)
		if got := m.Counts(); got != want[rel] {
			t.Errorf("%s: generic Counts() = %+v, want %+v (fixture baseline)", rel, got, want[rel])
		}
	}
}

// TestSubnetsNestInTheirVNet is the G-1 regression: the OSIRIS JSON
// Producer emits "contains" VNet -> subnet (the specification's
// direction), and every such subnet must sit inside its VNet's
// container.
func TestSubnetsNestInTheirVNet(t *testing.T) {
	for rel, vnet := range map[string]string{hubFixture: "LAB-HUB-VNET", azureFixture: "LAB-SPOKE-VNET"} {
		cells, edges, cellOf, m := page(t, rel)
		subnets := map[string]bool{}
		for _, n := range m.Nodes {
			if n.Type != "network.subnet" {
				continue
			}
			subnets[cellOf[n.Label]] = true
			if parent := cells[cellOf[n.Label]].Parent; parent != cellOf[vnet] {
				t.Errorf("subnet %q is nested in cell %q, want %s", n.Label, parent, vnet)
			}
		}
		for _, e := range edges {
			if e.Value == "contains" && subnets[e.Target] {
				t.Errorf("a nested subnet's contains edge must be consumed, not also drawn: %+v", e)
			}
		}
	}
}

// TestHubNeverImpliesConnectivityTheDocumentDoesNotAssert: the Route
// Server exchanges routes with nothing but its resolved BGP peers, and
// the Log Analytics workspaces are curated off with their edges.
func TestHubNeverImpliesConnectivityTheDocumentDoesNotAssert(t *testing.T) {
	cells, edges, cellOf, m := page(t, hubFixture)
	expressRoute := map[string]bool{cellOf["LAB-HUB-ER01"]: true, cellOf["LAB-HUB-ERGW"]: true, cellOf["LAB-HUB-ER01-CONN"]: true}
	bgpPeers := map[string]bool{cellOf["LAB-NVA01-nic"]: true, cellOf["LAB-NVA02-nic"]: true}
	rs := cellOf["LAB-HUB-ARS"]
	if rs == "" || len(bgpPeers) != 2 || len(expressRoute) != 3 {
		t.Fatal("fixture sanity: Route Server, ExpressRoute or NVA resources not found")
	}
	bgp := 0
	for _, e := range edges {
		if (e.Source == rs && expressRoute[e.Target]) || (e.Target == rs && expressRoute[e.Source]) {
			t.Errorf("edge %q joins the Route Server to an ExpressRoute resource; none is asserted", e.Value)
		}
		if e.Value != "network.bgp" {
			continue
		}
		bgp++
		peer := e.Source
		if peer == rs {
			peer = e.Target
		}
		if !bgpPeers[peer] {
			t.Errorf("BGP edge to %q, want only the explicit peers", peer)
		}
	}
	if bgp != 2 {
		t.Errorf("BGP edges = %d, want 2 (the third peer resolves to no resource)", bgp)
	}
	found := 0
	for _, n := range m.Nodes {
		if n.Type != "osiris.azure.loganalytics" {
			continue
		}
		found++
		for id, c := range cells {
			if strings.HasPrefix(c.Value, n.Label) {
				t.Errorf("Log Analytics is hidden on this page; %q is drawn as cell %q", n.Label, id)
			}
		}
		for _, e := range edges {
			if c := cellOf[n.Label]; c != "" && (e.Source == c || e.Target == c) {
				t.Errorf("Log Analytics is hidden on this page; edge %q must not be drawn", e.Value)
			}
		}
	}
	if found != 2 {
		t.Errorf("fixture sanity: %d Log Analytics workspaces, want 2", found)
	}
}

// TestSpokeNextHopStaysUnresolved: the spoke's routes point at the
// hub's load balancer frontend, which its document does not carry, so
// no next-hop line may be drawn.
func TestSpokeNextHopStaysUnresolved(t *testing.T) {
	_, edges, _, _ := page(t, azureFixture)
	for _, e := range edges {
		if strings.HasPrefix(e.Value, "UDR next hop") {
			t.Errorf("unexpected next-hop edge %q", e.Value)
		}
	}
}

// TestHubRelationshipClassesAreDistinct pins each v0.6.0 relationship
// class's label and style family (item 2): structural attachment,
// configuration association, routing intent, control plane.
func TestHubRelationshipClassesAreDistinct(t *testing.T) {
	_, edges, _, _ := page(t, hubFixture)
	count := map[string]int{}
	style := map[string]string{}
	for _, e := range edges {
		count[e.Value]++
		style[e.Value] = e.Style
	}
	for _, tt := range []struct {
		label, styleFragment string
		n                    int
	}{
		{"ExpressRoute circuit", "strokeColor=#0078D4;strokeWidth=2.5;", 1},
		{"connection endpoint circuit", "dashPattern=1 3;", 1},
		{"connection endpoint gateway", "dashPattern=1 3;", 1},
		{"network.bgp", "strokeColor=#3333FF;", 2},
		{"UDR next hop 192.0.2.10", "strokeColor=#D79B00;", 1},
		{"route table association", "dashPattern=1 3;", 1},
		{"LB backend", "strokeColor=#b85450;", 2},
		{"network.peering", "strokeColor=#FF3399;", 1},
		// Subnet and NIC associations are badges; the scale set is not a
		// badge anchor, so its association stays a line.
		{"NSG association", "strokeColor=#9673a6;", 1},
	} {
		if count[tt.label] != tt.n {
			t.Errorf("edges labelled %q = %d, want %d (all: %v)", tt.label, count[tt.label], tt.n, count)
			continue
		}
		if !strings.Contains(style[tt.label], tt.styleFragment) {
			t.Errorf("%q style = %q, want it to contain %q", tt.label, style[tt.label], tt.styleFragment)
		}
	}
	for label := range count {
		if strings.HasPrefix(label, "osiris.azure.") {
			t.Errorf("v0.6.0 relationship %q fell back to the unclassified literal label", label)
		}
	}
}

const (
	spokeSubscription = "00000000-0000-4000-8000-000000000012"
	labTenant         = "00000000-0000-4000-8000-0000000000aa"
)

// TestHubCrossSubscriptionBucketUsesCatalogName covers G-2 and item 3:
// the same-tenant stub (subscription in provider.account) groups under
// a container titled from the catalog; catalog subscriptions no
// resource points at get no container.
func TestHubCrossSubscriptionBucketUsesCatalogName(t *testing.T) {
	cells, _, cellOf, _ := page(t, hubFixture)
	named, ok := cells["xsub-"+spokeSubscription]
	if !ok {
		t.Fatalf("expected a cross-subscription container for the same-tenant stub")
	}
	if named.Value != "LAB-SPOKE-SUB ("+spokeSubscription+")" {
		t.Errorf("bucket title = %q, want the catalog name plus the raw subscription id", named.Value)
	}
	if got := cells[cellOf["LAB-SPOKE-VNET"]].Parent; got != named.ID {
		t.Errorf("same-tenant stub parent = %q, want the bucket %q", got, named.ID)
	}
	for id := range cells {
		if strings.HasPrefix(id, "xsub-") && !strings.HasPrefix(id, named.ID) {
			t.Errorf("unexpected cross-subscription cell %q", id)
		}
	}
}

// TestSpokeCrossSubscriptionBucketUsesCatalogName: the spoke document groups its hub stub
// the same way, from its own catalog.
func TestSpokeCrossSubscriptionBucketUsesCatalogName(t *testing.T) {
	cells, _, _, _ := page(t, azureFixture)
	const hub = "00000000-0000-4000-8000-000000000011"
	if got := cells["xsub-"+hub].Value; got != "LAB-HUB-SUB ("+hub+")" {
		t.Errorf("bucket title = %q", got)
	}
}

func TestOwnTenantComesFromScopedResourcesNotScopeAccounts(t *testing.T) {
	doc, g, m := loadFixture(t, hubFixture)
	r := NewTopologyRenderer(m, g, doc.Metadata, fixedTime)
	if !r.ownTenants[labTenant] {
		t.Errorf("own tenants = %v, want the scoped resource's tenant", r.ownTenants)
	}
	if r.ownTenants["00000000-0000-4000-8000-000000000011"] {
		t.Errorf("metadata.scope.accounts holds the subscription id in v0.6.0 and must not be taken for a tenant")
	}
}

// hubWithoutStubTenant returns the rendered hub page with the stub's
// own provider.tenant removed, and the whole catalog too when
// dropCatalog is set.
func hubWithoutStubTenant(t *testing.T, dropCatalog bool) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", filepath.FromSlash(hubFixture)))
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	stripped := false
	for _, r := range obj["topology"].(map[string]any)["resources"].([]any) {
		res := r.(map[string]any)
		if res["name"] == "LAB-SPOKE-VNET" {
			delete(res["provider"].(map[string]any), "tenant")
			stripped = true
		}
	}
	if !stripped {
		t.Fatal("fixture sanity: stub not found")
	}
	if dropCatalog {
		delete(obj["metadata"].(map[string]any), catalogMetadataKey)
	}
	if raw, err = json.Marshal(obj); err != nil {
		t.Fatal(err)
	}
	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	m, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatal(err)
	}
	return renderXML(t, doc, g, m, fixedTime)
}

// TestCrossSubscriptionTenantFallsBackToCatalog: a stub whose own
// provider.tenant is absent still groups as same-tenant when the
// document's catalog asserts its subscription's tenant (an OSIRIS JSON
// Producer statement, not an inference).
func TestCrossSubscriptionTenantFallsBackToCatalog(t *testing.T) {
	if !strings.Contains(hubWithoutStubTenant(t, false), `id="xsub-`+spokeSubscription+`"`) {
		t.Errorf("expected the catalog tenant to place the stub in a same-tenant bucket")
	}
}

// TestCrossSubscriptionWithoutAnyTenantStaysUngrouped: with no tenant
// on the stub or in a catalog, nothing says it is the same tenant.
func TestCrossSubscriptionWithoutAnyTenantStaysUngrouped(t *testing.T) {
	out := hubWithoutStubTenant(t, true)
	if strings.Contains(out, `id="xsub-`) {
		t.Errorf("a stub with no tenant (document or catalog) must not be grouped as same-tenant")
	}
	if !strings.Contains(out, `value="LAB-SPOKE-VNET"`) {
		t.Errorf("the ungrouped stub must still be drawn")
	}
}
