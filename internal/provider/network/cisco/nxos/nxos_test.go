// This file tests when the Cisco NX-OS enrichment applies to a
// document.

package nxos

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// auditFixture and docFixture are the OSIRIS JSON Producer's own golden
// documents, one switch at both purposes.
const (
	auditFixture = "golden_audit.json"
	docFixture   = "golden_documentation.json"
)

func loadFixture(t *testing.T, name string) *graph.Graph {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "testdata", "osiris", "network", "cisco", "nxos",
		"n9k_c9300v", "purpose", name)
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
	return g
}

func fixture(t *testing.T) *graph.Graph {
	t.Helper()
	return loadFixture(t, auditFixture)
}

// linkedDocument is a synthetic C93180YC-FX (the confirmed chassis with
// both a front and a rear illustration) in the OSIRIS JSON Producer's
// own shapes, for what the golden switch does not have: CDP/LLDP
// neighbours on the front and on mgmt0, a port-channel, and a protocol
// peer next to them.
func linkedDocument(t *testing.T) *graph.Graph {
	t.Helper()
	const sw = "cisco.nxos::TST0000001"
	own := document.Provider{Name: ProviderName}
	ext := document.Provider{Name: "unknown"}
	port := func(name, status string) document.Resource {
		return document.Resource{ID: sw + "/" + name, Type: "network.switch.port", Name: name, Status: status, Provider: own,
			Properties: []byte(`{"interface_name":"` + name + `"}`)}
	}
	neighbour := func(system, remotePort string) document.Resource {
		return document.Resource{ID: sw + "/neighbor/" + system + "/" + remotePort, Type: "network.interface",
			Name: system + ":" + remotePort, Provider: ext,
			Properties: []byte(`{"remote_system":"` + system + `","remote_port":"` + remotePort + `","discovered_via":["lldp","cdp"]}`)}
	}
	conn := func(typ, src, dst, props string) document.Connection {
		return document.Connection{ID: typ + "|" + src + "|" + dst, Type: typ, Source: src, Target: dst,
			Direction: "bidirectional", Properties: []byte(props)}
	}
	const (
		peer = sw + "/bgp-neighbor/203.0.113.6"
		via  = `{"discovered_via":["lldp","cdp"]}`
	)
	doc := &document.Document{Topology: document.Topology{
		Resources: []document.Resource{
			{ID: sw, Type: "network.switch", Name: "LAB-N9K01", Provider: own,
				Properties: []byte(`{"model":"Nexus9000 C93180YC-FX chassis","serial_number":"TST0000001"}`),
				Extensions: []byte(`{"osiris.cisco":{"inventory":[{"name":"Chassis","product_id":"N9K-C93180YC-FX"}]}}`)},
			port("Ethernet1/1", "active"), port("Ethernet1/2", "inactive"), port("Ethernet1/50", "active"), port("mgmt0", "active"),
			{ID: sw + "/port-channel10", Type: "network.interface.lag", Name: "port-channel10", Provider: own,
				Properties: []byte(`{"member_count":2,"protocol":"lacp"}`)},
			{ID: sw + "/vlan/10", Type: "network.vlan", Name: "VLAN10", Provider: own, Properties: []byte(`{"vlan_id":10}`)},
			neighbour("LAB-SW02", "Eth1/7"), neighbour("LAB-SW03", "Eth1/8"), neighbour("LAB-MGMT01", "Gi0/1"),
			{ID: peer, Type: "network.interface", Name: "bgp-neighbor:203.0.113.6", Provider: ext,
				Properties: []byte(`{"remote_asn":"64497","remote_mgmt_addr":"203.0.113.6"}`)},
		},
		Connections: []document.Connection{
			conn("physical.ethernet", sw+"/Ethernet1/1", sw+"/neighbor/LAB-SW02/Eth1/7", via),
			conn("physical.ethernet", sw+"/Ethernet1/50", sw+"/neighbor/LAB-SW03/Eth1/8", via),
			conn("physical.ethernet", sw+"/mgmt0", sw+"/neighbor/LAB-MGMT01/Gi0/1", via),
			conn("contains", sw+"/port-channel10", sw+"/Ethernet1/1", `{}`),
			conn("contains", sw+"/port-channel10", sw+"/Ethernet1/2", `{}`),
			conn("contains.logical", sw, sw+"/port-channel10", `{}`),
			conn("network.l2", sw+"/port-channel10", sw+"/vlan/10", `{}`),
			conn("network.bgp", sw, peer, `{"state":"Established","vrf":"default"}`),
		},
	}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	return g
}

func TestAppliesOnRealFixture(t *testing.T) {
	for _, name := range []string{auditFixture, docFixture} {
		if !Applies(loadFixture(t, name)) {
			t.Errorf("%s: expected the OSIRIS JSON Producer's golden document to trigger enrichment", name)
		}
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
				{ID: "a", Type: "network.switch", Provider: document.Provider{Name: ProviderName}},
				{ID: "b", Type: "network.switch", Provider: document.Provider{Name: "hpe.arubacentral"}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if Applies(g) {
		t.Error("Applies fired on a document mixing Cisco NX-OS with a genuinely different provider")
	}
}

func TestAppliesRejectsWithoutTheRealProvider(t *testing.T) {
	// A document made entirely of "unknown"-provider resources (no real
	// Cisco NX-OS resource at all) must not qualify, Applies requires
	// at least one ProviderName resource, not merely the absence of a
	// conflicting one.
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{ID: "a", Type: "network.interface", Provider: document.Provider{Name: "unknown"}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if Applies(g) {
		t.Error("Applies fired on a document with no ProviderName resource at all")
	}
}

func TestAppliesAcceptsProviderPlusUnknownNeighbours(t *testing.T) {
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{ID: "a", Type: "network.switch", Provider: document.Provider{Name: ProviderName}},
				{ID: "b", Type: "network.interface", Provider: document.Provider{Name: "unknown"}},
				{ID: "c", Type: "network.interface", Provider: document.Provider{}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !Applies(g) {
		t.Error("Applies did not fire on ProviderName plus unknown/absent-provider discovery stubs")
	}
}
