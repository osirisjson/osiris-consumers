// Tests for the Cisco IOS-XE enrichment, over the OSIRIS JSON
// Producer's own golden documents: a Catalyst 8000V router (c8000v), a
// Catalyst 9300 switch stack (C9300_24T), and an ISR 4451 router
// (isr4451).

package iosxe

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render/markdown"
)

func load(t *testing.T, model, purpose string) (*graph.Graph, *document.Document) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "testdata", "osiris", "network", "cisco", "iosxe",
		model, "purpose", "golden_"+purpose+".json")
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
	return g, doc
}

func reportFor(t *testing.T, model, purpose string) ReportModel {
	t.Helper()
	g, doc := load(t, model, purpose)
	return BuildReportModel(g, doc.Metadata, doc.SHA256())
}

func inline(t *testing.T, raw string) *graph.Graph {
	t.Helper()
	doc, err := document.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	return g
}

func TestAppliesToEveryGolden(t *testing.T) {
	for _, m := range []string{"c8000v", "C9300_24T", "isr4451"} {
		for _, p := range []string{"audit", "documentation"} {
			if g, _ := load(t, m, p); !Applies(g) {
				t.Errorf("%s %s: Applies = false", m, p)
			}
		}
	}
}

func TestAppliesRefusesOtherProviders(t *testing.T) {
	for name, raw := range map[string]string{
		"empty": `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{"resources":[]}}`,
		"stubs only": `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{"resources":[
			{"id":"a","type":"network.interface","provider":{"name":"unknown"}}]}}`,
		"mixed": `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{"resources":[
			{"id":"a","type":"network.router","provider":{"name":"cisco.iosxe"}},
			{"id":"b","type":"network.switch","provider":{"name":"cisco.nxos"}}]}}`,
	} {
		if Applies(inline(t, raw)) {
			t.Errorf("%s: Applies = true", name)
		}
	}
}

func TestRouterReport(t *testing.T) {
	m := reportFor(t, "c8000v", "audit")
	d := m.Device
	if !d.Present || d.Name != "LAB-RTR01" || d.Class != "Router" || d.Model != "C8000V" || d.Serial != "TST0000RTR01" ||
		d.Version != "17.15.4c" || d.ManagementIP != "192.0.2.10" {
		t.Errorf("device = %+v", d)
	}
	if len(m.Interfaces) != 5 {
		t.Fatalf("got %d interfaces, want 5", len(m.Interfaces))
	}
	// Physical first, then logical, each by name.
	var names []string
	for _, i := range m.Interfaces {
		names = append(names, i.Name+"/"+i.Kind)
	}
	if got := strings.Join(names, " "); got != "GigabitEthernet1/physical GigabitEthernet2/physical GigabitEthernet3/physical "+
		"GigabitEthernet2.100/logical Loopback0/logical" {
		t.Errorf("interfaces = %s", got)
	}
	sub := m.Interfaces[3]
	if sub.VRF != "LAB-A" || sub.Parent != "GigabitEthernet2" || sub.VLANs != "100" || sub.Encapsulation != "dot1q" ||
		sub.IPv4 != "198.51.100.129/25" {
		t.Errorf("subinterface = %+v", sub)
	}
	if m.Interfaces[1].IPv6 != "2001:db8:100::1/64" {
		t.Errorf("GigabitEthernet2 IPv6 = %q", m.Interfaces[1].IPv6)
	}

	// LLDP + CDP merged by the OSIRIS JSON Producer: two neighbors, three
	// peers.
	if len(m.Neighbours) != 2 || len(m.Peers) != 3 {
		t.Fatalf("neighbours/peers = %d/%d, want 2/3", len(m.Neighbours), len(m.Peers))
	}
	sw := m.Neighbours[1]
	if sw.LocalPort != "GigabitEthernet2" || sw.RemoteSystem != "LAB-SW01.example.com" || sw.RemotePort != "Gi1/0/24" ||
		sw.DiscoveredVia != "lldp, cdp" || sw.LinkType != "physical.ethernet" {
		t.Errorf("neighbour = %+v", sw)
	}
	ospf := m.Peers[2]
	if ospf.Protocol != "OSPF" || ospf.LocalInterface != "GigabitEthernet2" || ospf.Area != "0" || ospf.State != "full" {
		t.Errorf("OSPF peer = %+v", ospf)
	}
	bgp := m.Peers[1]
	if bgp.Protocol != "BGP" || bgp.RemoteASN != "64513" || bgp.State != "established" ||
		bgp.AddressFamilies != "ipv4-unicast, ipv6-unicast" || bgp.VRF != "default" {
		t.Errorf("BGP peer = %+v", bgp)
	}

	if len(m.VRFs) != 2 || m.VRFs[0].Name != "LAB-A" || m.VRFs[0].RouteDistinguisher != "64512:100" ||
		m.VRFs[0].Subnets != "198.51.100.128/25" || m.VRFs[0].Interfaces != "GigabitEthernet2.100" {
		t.Errorf("VRFs = %+v", m.VRFs)
	}
	if len(m.Subnets) != 4 {
		t.Errorf("got %d subnets, want 4", len(m.Subnets))
	}
	if len(m.StaticRoutes) != 4 || m.StaticRoutes[1].Interface != "Null0" || m.StaticRoutes[2].VRF != "LAB-A" {
		t.Errorf("static routes = %+v", m.StaticRoutes)
	}
	if len(m.ACLs) != 5 || len(m.ACLEntries) != 11 {
		t.Fatalf("ACLs/entries = %d/%d, want 5/11", len(m.ACLs), len(m.ACLEntries))
	}
	if m.ACLs[0].Bindings != "GigabitEthernet2 (in)" || m.ACLs[1].Bindings != "vty 0 4 (in)" {
		t.Errorf("ACL bindings = %q / %q", m.ACLs[0].Bindings, m.ACLs[1].Bindings)
	}
	if len(m.Certificates) != 4 || m.Certificates[0].Trustpoint != "CISCO_IDEVID_SUDI" {
		t.Errorf("certificates = %+v", m.Certificates)
	}
	if len(m.Inventory) != 3 || len(m.Transceivers) != 0 {
		t.Errorf("inventory/transceivers = %d/%d, want 3/0", len(m.Inventory), len(m.Transceivers))
	}

	// Every other extension member is a configuration section.
	var titles []string
	for _, s := range m.Configuration {
		titles = append(titles, s.Title)
	}
	if got := strings.Join(titles, ", "); got != "AAA, Control plane policy, Crypto, DNS, Enable mode, Local accounts, "+
		"Logging, Management services, NTP, OSPF processes, SNMP" {
		t.Errorf("configuration sections = %s", got)
	}
	if len(m.Coverage) != 25 {
		t.Errorf("got %d coverage rows, want 25", len(m.Coverage))
	}
}

func TestDocumentationPurposeHasNoConfiguration(t *testing.T) {
	m := reportFor(t, "c8000v", "documentation")
	if len(m.Configuration) != 0 || len(m.ACLs) != 0 || len(m.Certificates) != 0 || len(m.Peers) != 0 {
		t.Errorf("documentation purpose: configuration/ACLs/certificates/peers = %d/%d/%d/%d, want none",
			len(m.Configuration), len(m.ACLs), len(m.Certificates), len(m.Peers))
	}
}

func TestSwitchReport(t *testing.T) {
	m := reportFor(t, "C9300_24T", "audit")
	if m.Device.Class != "Switch" || m.Device.StackMembers != 2 {
		t.Errorf("device = %+v", m.Device)
	}
	byName := map[string]InterfaceInfo{}
	for _, i := range m.Interfaces {
		byName[i.Name] = i
	}
	trunk := byName["TenGigabitEthernet1/1/1"]
	if trunk.Mode != "trunk" || trunk.NativeVLAN != "99" || trunk.VLANs != "10 (LAB-USERS), 20 (LAB-VOICE), 30 (LAB-PARKED)" ||
		trunk.Transceiver != "SFP-10G-SR 10GBASE-SR" {
		t.Errorf("trunk = %+v", trunk)
	}
	if svi := byName["Vlan10"]; svi.VLANs != "10" || svi.IPv4 != "203.0.113.1/25" {
		t.Errorf("SVI = %+v", svi)
	}
	if len(m.VLANs) != 4 || m.VLANs[0].ID != "1" || m.VLANs[3].Status != "inactive" ||
		m.VLANs[1].Ports != "GigabitEthernet1/0/1, TenGigabitEthernet1/1/1" {
		t.Errorf("VLANs = %+v", m.VLANs)
	}
	// One transceiver on a reported port, one only at a position no
	// reported port has.
	if len(m.Transceivers) != 2 || m.Transceivers[0].Port != "TenGigabitEthernet1/1/1" ||
		m.Transceivers[1].Port != "Transceiver2/1/1" {
		t.Errorf("transceivers = %+v", m.Transceivers)
	}
	fiber := m.Neighbours[1]
	if fiber.LinkType != "physical.fiber" || fiber.PMD != "10GBASE-SR" || fiber.LocalPort != "TenGigabitEthernet1/1/1" {
		t.Errorf("fiber neighbour = %+v", fiber)
	}
	if len(m.Configuration) != 0 {
		t.Errorf("configuration = %+v, want none (no posture fixtures)", m.Configuration)
	}
}

func TestISRReport(t *testing.T) {
	m := reportFor(t, "isr4451", "audit")
	if m.Device.BootImages != "bootflash:lab-isr4400-universalk9.bin" || m.Device.Model != "ISR4451-X/K9" {
		t.Errorf("device = %+v", m.Device)
	}
	var lag InterfaceInfo
	for _, i := range m.Interfaces {
		if i.Name == "Port-channel1" {
			lag = i
		}
	}
	if lag.Type != "network.interface.lag" || lag.Kind != "logical" {
		t.Errorf("port-channel = %+v", lag)
	}
	if len(m.VRFs) != 2 || m.VRFs[1].Name != "MGMT" || m.VRFs[1].Interfaces != absent {
		t.Errorf("VRFs = %+v", m.VRFs)
	}
}

func TestFlattenKeepsEveryLeaf(t *testing.T) {
	var rows []ConfigRow
	flatten("", []byte(`{"b":[{"x":1},{"y":[]}],"a":["p","q"],"c":{},"d":null}`), &rows)
	var got []string
	for _, r := range rows {
		got = append(got, r.Field+"="+r.Value)
	}
	if s := strings.Join(got, " "); s != "a=p, q b[0].x=1 b[1].y=[] c={} d=null" {
		t.Errorf("flatten = %s", s)
	}
}

func TestNeedsXLSXCompanion(t *testing.T) {
	if reportFor(t, "c8000v", "audit").NeedsXLSXCompanion() {
		t.Error("small golden needs a companion")
	}
	if !(ReportModel{ACLEntries: make([]ACLEntryInfo, xlsxRowThreshold+1)}).NeedsXLSXCompanion() {
		t.Error("51 ACL entries do not need a companion")
	}
}

func renderReport(t *testing.T, m ReportModel, xlsxName string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewReportRenderer(m, time.Time{}, xlsxName).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

func TestReportMarkdown(t *testing.T) {
	out := renderReport(t, reportFor(t, "c8000v", "audit"), "")
	for _, want := range []string{
		"# OSIRIS JSON Cisco IOS-XE device report for LAB\\-RTR01\n",
		"| Scope description | Cisco IOS\\-XE device LAB\\-RTR01",
		"## " + markdown.TOCHeading,
		"| Device class | Router (`network.router`) |",
		"| GigabitEthernet2 | LAB\\-SW01\\.example\\.com | Gi1\\/0\\/24 |",
		"| OSPF | 198\\.51\\.100\\.2 |",
		"### AAA",
		"| new\\_model | true |",
		"](https://docs.osirisjson.org/osiris-producers/network/cisco)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q", want)
		}
	}
	// The OSIRIS JSON Producer replaces every credential with this
	// placeholder; it must never reach a document, so it must never reach
	// a report.
	if strings.Contains(out, "changeme") {
		t.Error("report contains the credential placeholder")
	}
	if out != renderReport(t, reportFor(t, "c8000v", "audit"), "") {
		t.Error("report is not deterministic")
	}
}

func TestReportMovesLargeCategoriesToTheWorkbook(t *testing.T) {
	m := reportFor(t, "c8000v", "audit")
	for range xlsxRowThreshold {
		m.ACLEntries = append(m.ACLEntries, m.ACLEntries[0])
	}
	out := renderReport(t, m, "dev.xlsx")
	if !strings.Contains(out, "61 access list entries. The complete access list entry list is in `dev.xlsx`.") {
		t.Error("missing the workbook invite for 61 ACL entries")
	}
	if strings.Contains(out, "\nEntries:\n") {
		t.Error("ACL entries still listed in Markdown above the threshold")
	}
}

func TestReportWithNoDevice(t *testing.T) {
	g := inline(t, `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{"resources":[
		{"id":"p","type":"network.router.port","name":"Gi1","provider":{"name":"cisco.iosxe"}}]}}`)
	m := BuildReportModel(g, document.Metadata{}, "")
	out := renderReport(t, m, "")
	if !strings.HasPrefix(out, "# OSIRIS JSON Cisco IOS-XE device report\n") ||
		!strings.Contains(out, "No `network.router` or `network.switch` resource") {
		t.Errorf("report without a device:\n%s", out[:min(len(out), 400)])
	}
	// The orphan port is still listed.
	if len(m.Interfaces) != 1 || m.Interfaces[0].Kind != absent {
		t.Errorf("interfaces = %+v", m.Interfaces)
	}
}

func TestXLSXHasEverySheet(t *testing.T) {
	sheets := buildXLSXSheets(reportFor(t, "c8000v", "audit"))
	var names []string
	for _, s := range sheets {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "Interfaces,VLANs,VRFs,Subnets,Neighbours,Protocol peers,Static routes,"+
		"Access lists,Access list entries,Certificates,Inventory,Transceivers,Configuration,Coverage" {
		t.Errorf("sheets = %s", got)
	}
	var buf bytes.Buffer
	if err := NewXLSXRenderer(reportFor(t, "c8000v", "audit")).Render(context.Background(), &buf); err != nil || buf.Len() == 0 {
		t.Errorf("xlsx Render: %v (%d bytes)", err, buf.Len())
	}
}

func renderTopology(t *testing.T, model, purpose string) string {
	t.Helper()
	g, doc := load(t, model, purpose)
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, doc.Metadata, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if err := xml.Unmarshal(buf.Bytes(), new(struct{})); err != nil {
		t.Fatalf("draw.io output is not well-formed XML: %v", err)
	}
	return buf.String()
}

func TestTopologyRouter(t *testing.T) {
	out := renderTopology(t, "c8000v", "audit")
	if !strings.Contains(out, "prIcon=router;") {
		t.Error("router shape missing")
	}
	if got := strings.Count(out, `edge="1"`); got != 5 {
		t.Errorf("got %d edges, want 5 (2 neighbours + 3 peers)", got)
	}
	if got := strings.Count(out, "dashed=1;fontSize=9"); got != 3 {
		t.Errorf("got %d dashed session lines, want 3", got)
	}
	for _, want := range []string{"GigabitEthernet2 - Gi1/0/24", "GigabitEthernet2, area 0, full", "OSIRIS JSON for Cisco IOS-XE"} {
		if !strings.Contains(out, want) {
			t.Errorf("topology missing %q", want)
		}
	}
	if out != renderTopology(t, "c8000v", "audit") {
		t.Error("topology is not deterministic")
	}
}

func TestTopologySwitchIcon(t *testing.T) {
	// The C9300 routes VLAN 10 through its SVI: a layer 3 switch.
	if out := renderTopology(t, "C9300_24T", "audit"); !strings.Contains(out, "prIcon=l3_switch;") {
		t.Error("C9300 should get the l3_switch shape")
	}
	g := inline(t, `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{"resources":[
		{"id":"sw","type":"network.switch","name":"LAB-SW02","provider":{"name":"cisco.iosxe"}}]}}`)
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "prIcon=l2_switch;") {
		t.Error("a switch with no routed SVI should get the l2_switch shape")
	}
}

func TestTopologyEscapesDocumentStrings(t *testing.T) {
	g := inline(t, `{"version":"1.0.0","metadata":{"timestamp":"2026-01-15T10:00:00Z"},"topology":{
		"resources":[
			{"id":"r","type":"network.router","name":"<b>x</b>&\"","provider":{"name":"cisco.iosxe"}},
			{"id":"p","type":"network.router.port","name":"Gi1","provider":{"name":"cisco.iosxe"}},
			{"id":"n","type":"network.interface","provider":{"name":"unknown"},"properties":{"remote_system":"<script>"}}],
		"connections":[
			{"id":"c1","type":"contains.physical","source":"r","target":"p"},
			{"id":"c2","type":"physical.ethernet","source":"p","target":"n"}]}}`)
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(buf.Bytes(), new(struct{})); err != nil {
		t.Fatalf("not well-formed: %v", err)
	}
	if strings.Contains(buf.String(), "<script>") || strings.Contains(buf.String(), "&lt;script&gt;</b>") {
		t.Error("document string reached the label unescaped")
	}
}

func TestPageFitsContent(t *testing.T) {
	if p := choosePage(1000, 700); p.Format != "A4" {
		t.Errorf("small content = %+v, want A4", p)
	}
	if p := choosePage(5000, 4000); p.Format != "custom" || p.Width < 5657 || p.Height < 4000 {
		t.Errorf("large content = %+v", p)
	}
	g, doc := load(t, "c8000v", "audit")
	if got, want := ChooseTopologyPage(g, doc.Metadata), NewTopologyRenderer(g, doc.Metadata, time.Time{}).Page(); got != want {
		t.Errorf("ChooseTopologyPage = %+v, renderer = %+v", got, want)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRenderersPropagateErrorsAndCancellation(t *testing.T) {
	g, doc := load(t, "c8000v", "audit")
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, err := range map[string]error{
		"report write":    NewReportRenderer(m, time.Time{}, "").Render(context.Background(), failWriter{}),
		"topology write":  NewTopologyRenderer(g, doc.Metadata, time.Time{}).Render(context.Background(), failWriter{}),
		"report cancel":   NewReportRenderer(m, time.Time{}, "").Render(ctx, &bytes.Buffer{}),
		"topology cancel": NewTopologyRenderer(g, doc.Metadata, time.Time{}).Render(ctx, &bytes.Buffer{}),
		"xlsx cancel":     NewXLSXRenderer(m).Render(ctx, &bytes.Buffer{}),
	} {
		if err == nil {
			t.Errorf("%s: err = nil", name)
		}
	}
}
