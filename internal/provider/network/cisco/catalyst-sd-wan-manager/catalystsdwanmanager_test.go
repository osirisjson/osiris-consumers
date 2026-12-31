// This file tests when the Cisco Catalyst SD-WAN Manager enrichment
// applies to a document.

package catalystsdwanmanager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// The OSIRIS JSON Producer's own golden documents, by path under
// testdata/osiris/network/cisco/catalyst-sd-wan-manager/.
const (
	branchFixture = "lab_cross_site/purpose/branch_00_golden_audit.json"
	mxpFixture    = "lab_cross_site/purpose/mxp_golden_audit.json"
	officeFixture = "lab_cross_site/purpose/office_00_golden_audit.json"
	labFixture    = "lab_sdwan/purpose/golden_audit.json"
)

// allFixtures is every golden document of the OSIRIS JSON Producer,
// both purposes.
var allFixtures = []string{
	branchFixture, "lab_cross_site/purpose/branch_00_golden_documentation.json",
	mxpFixture, "lab_cross_site/purpose/mxp_golden_documentation.json",
	officeFixture, "lab_cross_site/purpose/office_00_golden_documentation.json",
	labFixture, "lab_sdwan/purpose/golden_documentation.json",
}

// loadFixture reads and indexes one OSIRIS JSON Producer golden
// document.
func loadFixture(t *testing.T, rel string) (*document.Document, *graph.Graph) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "testdata", "osiris", "network", "cisco",
		"catalyst-sd-wan-manager", filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing fixture: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing fixture: %v", err)
	}
	return doc, g
}

func fixture(t *testing.T) *graph.Graph {
	t.Helper()
	_, g := loadFixture(t, branchFixture)
	return g
}

// panelDocument is a synthetic single-router document of the one
// confirmed chassis model, in the OSIRIS JSON Producer's own field
// shapes: no OSIRIS JSON Producer golden document describes that
// chassis.
func panelDocument(t *testing.T) *graph.Graph {
	t.Helper()
	port := func(n, status, props, ext string) document.Resource {
		return document.Resource{
			ID: "cisco.catalystsdwanmanager::TST0000001-GigabitEthernet0/0/" + n, Type: "network.router.port",
			Name: "GigabitEthernet0/0/" + n, Status: status, Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"interface_name":"GigabitEthernet0/0/` + n + `"` + props + `}`),
			Extensions: []byte(`{"osiris.cisco.catalystsdwanmanager":{` + ext + `}}`),
		}
	}
	doc := &document.Document{Topology: document.Topology{
		Resources: []document.Resource{
			{
				ID: "cisco.catalystsdwanmanager::TST0000001", Type: "network.router", Name: "LAB-RTR01", Status: "active",
				Provider:   document.Provider{Name: ProviderName, Site: "BRANCH-00"},
				Properties: []byte(`{"model":"vedge-C8200L-1N-4T","serial_number":"TST0000001","management_ip":"192.0.2.10"}`),
				Extensions: []byte(`{"osiris.cisco.catalystsdwanmanager":{"system_ip":"192.0.2.11","chassis_number":"C8200L-TST0000001"}}`),
			},
			port("0", "active", `,"speed_mbps":1000,"mtu":1500,"vpn_id":"10","mac_address":"02:00:5e:00:53:11","ip_addresses":{"public_ip":"203.0.113.10"}`, `"color":"biz-internet"`),
			port("1", "active", "", ""),
			port("2", "degraded", "", ""),
			port("3", "inactive", "", ""),
		},
	}}
	for _, r := range doc.Topology.Resources[1:] {
		doc.Topology.Connections = append(doc.Topology.Connections, document.Connection{
			ID: "conn-" + r.Name, Type: "contains", Source: doc.Topology.Resources[0].ID, Target: r.ID, Direction: "forward",
		})
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	return g
}

// fixtureWithModel builds a minimal single-router document with the
// given "properties.model" string, for tests that only care about
// model-based dispatch (ConfirmedTopologyApplies).
func fixtureWithModel(t *testing.T, model string) *graph.Graph {
	t.Helper()
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{
					ID: "test-router01", Type: "network.router", Name: "TEST-ROUTER01", Provider: document.Provider{Name: ProviderName},
					Properties: []byte(`{"model":"` + model + `"}`),
				},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	return g
}

func TestAppliesOnEveryProducerFixture(t *testing.T) {
	for _, rel := range allFixtures {
		t.Run(rel, func(t *testing.T) {
			if _, g := loadFixture(t, rel); !Applies(g) {
				t.Error("expected the OSIRIS JSON Producer's golden document to trigger enrichment")
			}
		})
	}
}

func TestAppliesRejectsEmptyDocument(t *testing.T) {
	g, err := graph.Build(context.Background(), &document.Document{})
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if Applies(g) {
		t.Error("Applies fired on a document with no resources")
	}
}

func TestAppliesRejectsThirdProvider(t *testing.T) {
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{ID: "a", Type: "network.router", Provider: document.Provider{Name: ProviderName}},
				{ID: "b", Type: "network.router", Provider: document.Provider{Name: "cisco.nxos"}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if Applies(g) {
		t.Error("Applies fired on a document mixing Cisco Catalyst SD-WAN Manager with a genuinely different provider")
	}
}

func TestAppliesRejectsMixedUnknownProvider(t *testing.T) {
	// Unlike Cisco NX-OS, Catalyst SD-WAN Manager own fixtures carry no
	// CDP/LLDP-style discovery stub under an "unknown"/absent provider
	// name so, unlike nxos.Applies, this package's Applies has no such
	// carve-out and must reject a document mixing ProviderName with
	// one.
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{ID: "a", Type: "network.router", Provider: document.Provider{Name: ProviderName}},
				{ID: "b", Type: "network.router.port", Provider: document.Provider{Name: "unknown"}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if Applies(g) {
		t.Error("Applies fired on a document mixing Cisco Catalyst SD-WAN Manager with an unknown-provider resource")
	}
}
