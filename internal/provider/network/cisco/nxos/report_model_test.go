// This file tests the Cisco NX-OS report model.

package nxos

import (
	"testing"

	"go.osirisjson.org/consumers/internal/document"
)

func TestBuildReportModelOnRealFixture(t *testing.T) {
	g := fixture(t)
	m := BuildReportModel(g, document.Metadata{}, "deadbeef")

	if m.Switch.Name != "LAB-N9K01" {
		t.Errorf("Switch.Name = %q, want LAB-N9K01", m.Switch.Name)
	}
	if m.Switch.ChassisProductID != "N9K-C9300v" {
		t.Errorf("Switch.ChassisProductID = %q, want N9K-C9300v", m.Switch.ChassisProductID)
	}
	if m.Switch.ManagementIP != "203.0.113.200" {
		t.Errorf("Switch.ManagementIP = %q, want 203.0.113.200", m.Switch.ManagementIP)
	}

	// Known counts for this fixture, cross-checked against
	// internal/graph's own OSIRIS JSON Producer fixture test.
	if m.Ports.Total != 65 {
		t.Errorf("Ports.Total = %d, want 65", m.Ports.Total)
	}
	if len(m.Ports.Rows) != 65 {
		t.Errorf("len(Ports.Rows) = %d, want 65", len(m.Ports.Rows))
	}
	if m.Interfaces.Total != 32 {
		t.Errorf("Interfaces.Total = %d, want 32", m.Interfaces.Total)
	}
	if len(m.LAGs) != 0 {
		t.Errorf("len(LAGs) = %d, want 0", len(m.LAGs))
	}
	if m.VLANs.Total != 21 {
		t.Errorf("VLANs.Total = %d, want 21", m.VLANs.Total)
	}
	if len(m.VRFs) != 13 {
		t.Errorf("len(VRFs) = %d, want 13", len(m.VRFs))
	}
	if m.Neighbours.Total != 0 {
		t.Errorf("Neighbours.Total = %d, want 0 (the switch has no CDP/LLDP neighbour)", m.Neighbours.Total)
	}
	wantPeer := PeerInfo{
		Name: "bgp-neighbor:203.0.113.6", Address: "203.0.113.6", RemoteASN: "64497",
		ConnectionType: "network.bgp", Local: "LAB-N9K01", State: "Idle", VRF: "default",
	}
	if len(m.Peers) != 1 || m.Peers[0] != wantPeer {
		t.Errorf("Peers = %+v, want %+v", m.Peers, wantPeer)
	}

	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true (Ports.Rows exceeds the threshold)")
	}
}

// TestDocumentationPurposeHasNoPeers: BGP is audit-only data.
func TestDocumentationPurposeHasNoPeers(t *testing.T) {
	m := BuildReportModel(loadFixture(t, docFixture), document.Metadata{}, "deadbeef")
	if len(m.Peers) != 0 || m.Neighbours.Total != 0 {
		t.Errorf("peers = %v, neighbours = %d, want none", m.Peers, m.Neighbours.Total)
	}
	if m.Ports.Total != 65 || m.Interfaces.Total != 32 || m.VLANs.Total != 21 || len(m.VRFs) != 13 {
		t.Errorf("ports/interfaces/VLANs/VRFs = %d/%d/%d/%d, want 65/32/21/13",
			m.Ports.Total, m.Interfaces.Total, m.VLANs.Total, len(m.VRFs))
	}
}

// TestNeighboursAndPeersAreSeparate: a stub reached over a cable is a
// discovered neighbour, one reached over a BGP session is a peer.
func TestNeighboursAndPeersAreSeparate(t *testing.T) {
	m := BuildReportModel(linkedDocument(t), document.Metadata{}, "deadbeef")
	if m.Neighbours.Total != 3 {
		t.Errorf("Neighbours.Total = %d, want 3", m.Neighbours.Total)
	}
	if n := m.Neighbours.Rows[1]; n.RemoteSystem != "LAB-SW02" || n.LocalPort != "Ethernet1/1" || n.DiscoveredVia != "lldp" {
		t.Errorf("Neighbours.Rows[1] = %+v", n)
	}
	if len(m.Peers) != 1 || m.Peers[0].State != "Established" {
		t.Errorf("Peers = %+v, want the one BGP session", m.Peers)
	}
}

func TestBuildReportModelLAGMembersResolveFromContainsEdges(t *testing.T) {
	g := linkedDocument(t)
	m := BuildReportModel(g, document.Metadata{}, "deadbeef")

	var found bool
	for _, l := range m.LAGs {
		if l.Name == "port-channel10" {
			found = true
			if len(l.Members) != 2 || l.Members[0] != "Ethernet1/1" || l.Members[1] != "Ethernet1/2" {
				t.Errorf("port-channel10 members = %v, want Ethernet1/1 and Ethernet1/2", l.Members)
			}
		}
	}
	if !found {
		t.Fatal("fixture sanity: expected a port-channel10 LAG in this fixture")
	}
}

func TestInt64OrAbsent(t *testing.T) {
	if got := int64OrAbsent(nil); got != "(absent)" {
		t.Errorf("int64OrAbsent(nil) = %q, want (absent)", got)
	}
	var zero int64
	if got := int64OrAbsent(&zero); got != "0" {
		t.Errorf("int64OrAbsent(&0) = %q, want \"0\" (a real zero must not read as absent)", got)
	}
}

func TestStringOrAbsentAndLabelOr(t *testing.T) {
	if got := stringOrAbsent(""); got != "(absent)" {
		t.Errorf("stringOrAbsent(\"\") = %q, want (absent)", got)
	}
	if got := stringOrAbsent("x"); got != "x" {
		t.Errorf("stringOrAbsent(x) = %q, want x", got)
	}
	if got := labelOr("", "id-1"); got != "id-1" {
		t.Errorf("labelOr(\"\", id-1) = %q, want id-1", got)
	}
	if got := labelOr("name", "id-1"); got != "name" {
		t.Errorf("labelOr(name, id-1) = %q, want name", got)
	}
}
