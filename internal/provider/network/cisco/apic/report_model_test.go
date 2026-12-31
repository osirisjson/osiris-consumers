// Tests for the Cisco APIC report model.

package apic

import (
	"strings"
	"testing"
)

func TestBuildReportModelFabricSummaryMatchesFixture(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	f := m.Fabric

	cases := []struct {
		name string
		got  int
		want int
	}{
		{"Pods", f.Pods, 2},
		{"Controllers", f.Controllers, 2},
		{"Spines", f.Spines, 3},
		{"Leafs", f.Leafs, 3},
		{"Neighbours", f.Neighbours, 5},
		{"Tenants", f.Tenants, 4},
		{"VRFs", f.VRFs, 3},
		{"EPGs", f.EPGs, 3},
		{"BridgeDomains", f.BridgeDomains, 2},
		{"Subnets", f.Subnets, 3},
		{"L3Outs", f.L3Outs, 2},
		{"Ports", f.Ports, 24},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("Fabric.%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestBuildReportModelNodesOrdering(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	if want := 2 + 3 + 3; len(m.Nodes) != want {
		t.Fatalf("len(Nodes) = %d, want %d (controllers + spines + leafs)", len(m.Nodes), want)
	}
	for i := 0; i < 2; i++ {
		if m.Nodes[i].Band != bandController {
			t.Errorf("Nodes[%d].Band = %v, want bandController", i, m.Nodes[i].Band)
		}
	}
	// Every controller sorts before every spine/leaf, and every pod-1
	// node sorts before every pod-2 node within its own band grouping
	// (see buildNodes: controllers, then each pod's spines then leafs,
	// in ascending pod order).
	seenPods := map[string]bool{}
	lastPod := ""
	for _, n := range m.Nodes[2:] {
		if n.Pod != lastPod && seenPods[n.Pod] {
			t.Fatalf("pod %q reappeared out of order after %q", n.Pod, lastPod)
		}
		seenPods[n.Pod] = true
		lastPod = n.Pod
	}
}

func TestBuildTenantsRollupSumsMatchFabricSummary(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	vrfs, epgs := 0, 0
	for _, tn := range m.Tenants {
		vrfs += tn.VRFs
		epgs += tn.EPGs
	}
	if vrfs != m.Fabric.VRFs {
		t.Errorf("sum of Tenants[].VRFs = %d, want Fabric.VRFs = %d", vrfs, m.Fabric.VRFs)
	}
	if epgs != m.Fabric.EPGs {
		t.Errorf("sum of Tenants[].EPGs = %d, want Fabric.EPGs = %d", epgs, m.Fabric.EPGs)
	}
}

func TestBuildFaultsMatchesFixtureTotalAndSeverityOrder(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	// One fault each on a leaf (its port's fault, recorded on the node),
	// on another leaf, and on a tenant group; a cleared one is not
	// emitted.
	want := []FaultRecord{
		{Node: "LAB-LEAF2", Severity: "major", Cause: "equipment-psu-missing"},
		{Node: "LAB-LEAF1", Severity: "minor", Cause: "interface-physical-down"},
		{Node: "tenant tn_Example", Severity: "warning", Cause: "config-error"},
	}
	if len(m.Faults) != len(want) {
		t.Fatalf("len(Faults) = %d, want %d", len(m.Faults), len(want))
	}
	for i, w := range want {
		if f := m.Faults[i]; f.Node != w.Node || f.Severity != w.Severity || f.Cause != w.Cause {
			t.Errorf("Faults[%d] = %s/%s/%s, want %s/%s/%s", i, f.Node, f.Severity, f.Cause, w.Node, w.Severity, w.Cause)
		}
	}

	lastRank := -1
	for i, f := range m.Faults {
		if r := severityRank(f.Severity); r < lastRank {
			t.Fatalf("Faults[%d] severity %q sorts before a higher-ranked fault - not critical-first", i, f.Severity)
		} else {
			lastRank = r
		}
	}
}

func TestBuildReportModelEnumerableListsMatchFixtureCounts(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	cases := []struct {
		name string
		got  int
		want int
	}{
		{"VRFs", len(m.VRFs), 3},
		{"EPGs", len(m.EPGs), 3},
		{"BridgeDomains", len(m.BridgeDomains), 2},
		{"Subnets", len(m.Subnets), 3},
		{"Ports.Rows", len(m.Ports.Rows), 24},
		{"Neighbours.Rows", len(m.Neighbours.Rows), 5},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("len(%s) = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

// largeModel is the reference fixture's model with enough synthetic
// faults to cross the companion threshold: no OSIRIS JSON Producer
// golden document is that large.
func largeModel(t *testing.T) ReportModel {
	t.Helper()
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if m.NeedsXLSXCompanion() {
		t.Fatal("fixture sanity: the reference fixture stays under the threshold")
	}
	for i := len(m.Faults); i <= apicXLSXRowThreshold; i++ {
		m.Faults = append(m.Faults, FaultRecord{Node: "LAB-LEAF1", Severity: "warning", Cause: "config-error"})
	}
	if !m.NeedsXLSXCompanion() {
		t.Fatal("expected the enlarged model to need the companion")
	}
	return m
}

// TestEveryResourceTypeIsAcknowledged: across every golden document,
// the sections plus the "Other resources" census account for exactly
// the document's own resources.
func TestEveryResourceTypeIsAcknowledged(t *testing.T) {
	for _, rel := range allFixtures {
		t.Run(rel, func(t *testing.T) {
			doc, g := loadDoc(t, rel)
			m := BuildReportModel(g, doc.Metadata, doc.SHA256())
			f := m.Fabric
			total := f.Controllers + f.Spines + f.Leafs + f.Neighbours + f.Ports + f.BridgeDomains + f.Subnets + f.L3Outs
			for _, kv := range m.OtherTypes {
				total += kv.Count
			}
			if total != len(g.ResourceIDs) {
				t.Errorf("the report accounts for %d resources, the document has %d", total, len(g.ResourceIDs))
			}
		})
	}
}

// TestPartialFabric: the OSIRIS JSON Producer could not read faults,
// LLDP, or filters. The report shows none of them and invents nothing.
func TestPartialFabric(t *testing.T) {
	doc, g := loadDoc(t, partialFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	if len(m.Faults) != 0 {
		t.Errorf("Faults = %v, want none", m.Faults)
	}
	if m.Fabric.Neighbours != 1 || m.Neighbours.Rows[0].ChassisID != "(absent)" {
		t.Errorf("neighbours = %+v, want the one CDP neighbour, with no chassis ID", m.Neighbours.Rows)
	}
	for _, kv := range m.OtherTypes {
		if kv.Key == "osiris.cisco.policy.filter" {
			t.Errorf("OtherTypes counts filters the document does not carry: %v", kv)
		}
	}
}

// TestNeighbourIdentity: an off-fabric neighbour is listed with every
// identity the document asserts; a CDP-only one has no chassis ID.
func TestNeighbourIdentity(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	rows := BuildReportModel(g, doc.Metadata, doc.SHA256()).Neighbours.Rows
	cdp := NeighbourInfo{
		Name: "LAB-EXT-SW3", Model: "N9K-C93180YC-FX", Serial: "TST0000903", ManagementIP: "(absent)",
		ChassisID: "(absent)", DiscoveredBy: "cdp", ConnectedToNode: "LAB-LEAF2", ConnectedToPort: "eth1/46",
	}
	both := NeighbourInfo{
		Name: "LAB-EXT-SW1.example.com", Model: "N9K-C93180YC-FX", Serial: "TST0000900", ManagementIP: "198.51.100.200",
		ChassisID: "00:00:5E:00:53:A1", DiscoveredBy: "cdp,lldp", ConnectedToNode: "LAB-LEAF1", ConnectedToPort: "eth1/48",
	}
	if rows[0] != cdp {
		t.Errorf("Rows[0] = %+v, want %+v", rows[0], cdp)
	}
	if rows[1] != both {
		t.Errorf("Rows[1] = %+v, want %+v", rows[1], both)
	}
}

func TestNeedsXLSXCompanionFalseUnderThreshold(t *testing.T) {
	m := ReportModel{
		Faults:  make([]FaultRecord, 10),
		Tenants: make([]TenantInfo, 10),
		VRFs:    make([]GroupRollup, 10),
		EPGs:    make([]GroupRollup, 10),
	}
	m.BridgeDomains = make([]BridgeDomainInfo, 10)
	m.Subnets = make([]SubnetInfo, 10)
	m.Ports.Rows = make([]PortInfo, 10)
	m.Neighbours.Rows = make([]NeighbourInfo, 10)
	if m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = true, want false when every category is under the threshold")
	}
}

func TestNeedsXLSXCompanionTrueWhenAnyCategoryExceedsThreshold(t *testing.T) {
	m := ReportModel{Faults: make([]FaultRecord, apicXLSXRowThreshold+1)}
	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true when Faults alone exceeds the threshold")
	}
}

func TestBuildGroupMembersMatchesFixtureAndStripsProviderPrefix(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())

	if len(m.VRFMembers) != 4 {
		t.Errorf("len(VRFMembers) = %d, want 4", len(m.VRFMembers))
	}
	if len(m.EPGMembers) != 9 {
		t.Errorf("len(EPGMembers) = %d, want 9", len(m.EPGMembers))
	}
	for _, vm := range m.VRFMembers {
		if strings.Contains(vm.Member, "::") {
			t.Errorf("VRF member %q still carries its provider prefix", vm.Member)
		}
	}
	for _, em := range m.EPGMembers {
		if strings.Contains(em.Member, "::") {
			t.Errorf("EPG member %q still carries its provider prefix", em.Member)
		}
	}
}

func TestStripProviderPrefix(t *testing.T) {
	cases := []struct{ id, want string }{
		{"cisco.apic::uni/tn-infra/BD-ave-ctrl", "uni/tn-infra/BD-ave-ctrl"},
		{"no-prefix-here", "no-prefix-here"},
	}
	for _, tc := range cases {
		if got := stripProviderPrefix(tc.id); got != tc.want {
			t.Errorf("stripProviderPrefix(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestBuildGroupRollupsResolveOwningTenant(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	for _, vrf := range m.VRFs {
		if vrf.Tenant == "(absent)" || vrf.Tenant == "" {
			t.Errorf("VRF %q has no resolved tenant", vrf.Name)
		}
	}
	for _, epg := range m.EPGs {
		if epg.Tenant == "(absent)" || epg.Tenant == "" {
			t.Errorf("EPG %q has no resolved tenant", epg.Name)
		}
	}
}

func TestFaultCountsTotal(t *testing.T) {
	f := FaultCounts{Critical: 1, Major: 2, Minor: 3, Warning: 4}
	if got := f.Total(); got != 10 {
		t.Errorf("Total() = %d, want 10", got)
	}
}

func TestPodLabel(t *testing.T) {
	cases := []struct{ pod, want string }{
		{"pod-1", "1"},
		{"pod-12", "12"},
		{"", "(unknown)"},
	}
	for _, tc := range cases {
		if got := podLabel(tc.pod); got != tc.want {
			t.Errorf("podLabel(%q) = %q, want %q", tc.pod, got, tc.want)
		}
	}
}

// TestSwitchListShowsEverySwitchWithItsOwnProperties: every
// network.switch of each golden document once, fabric nodes first, each
// cell the document's own value.
func TestSwitchListShowsEverySwitchWithItsOwnProperties(t *testing.T) {
	for _, rel := range allFixtures {
		doc, g := loadDoc(t, rel)
		sw := BuildReportModel(g, doc.Metadata, "").Switches
		if len(sw.Rows) != len(g.ByType["network.switch"]) {
			t.Errorf("%s: %d rows, want %d", rel, len(sw.Rows), len(g.ByType["network.switch"]))
		}
		for _, row := range sw.Rows {
			if len(row) != len(sw.Header) {
				t.Errorf("%s: row has %d cells, header %d", rel, len(row), len(sw.Header))
			}
		}
	}
	doc, g := loadDoc(t, fixture)
	sw := BuildReportModel(g, doc.Metadata, "").Switches
	var leaf string
	for _, row := range sw.Rows {
		if row[0] == "LAB-LEAF1" {
			leaf = strings.Join(row, "|")
		}
	}
	want := "LAB-LEAF1|192.0.2.111|MXP|n9000-16.0(5h)|(absent)|Cisco|N9K-C93180YC-FX3|111|198.51.100.111|1|leaf|TST0000111|in-service|10:02:03:04.000"
	if leaf != want {
		t.Errorf("LAB-LEAF1 = %q, want %q", leaf, want)
	}
	if first, last := sw.Rows[0], sw.Rows[len(sw.Rows)-1]; first[10] != "spine" || last[10] != "(absent)" {
		t.Errorf("first role %q, last role %q: fabric switches come first", first[10], last[10])
	}
}
