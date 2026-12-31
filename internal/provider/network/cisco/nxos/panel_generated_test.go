// This file tests the generated front and rear panels an unconfirmed
// Nexus chassis gets (panel_generated.go): connector stencils chosen
// from document evidence only, the disclosed chassis label, status
// colors, edges anchored to generated cages, mgmt0 on the generated
// rear, and the generic fallback for a switch whose document lists no
// front port.
package nxos

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/network/assets"
)

func TestPanelConnectorEvidence(t *testing.T) {
	tests := []struct {
		name  string
		speed string
		t     *panelTransceiver
		want  assets.Connector
	}{
		{"nothing known", "(absent)", nil, assets.ConnectorNeutral},
		{"10G speed alone proves nothing", "10000", nil, assets.ConnectorNeutral},
		{"25G speed alone proves nothing", "25000", nil, assets.ConnectorNeutral},
		{"40G speed", "40000", nil, assets.ConnectorQSFP},
		{"100G speed", "100000", nil, assets.ConnectorQSFP},
		{"QSFP model", "(absent)", &panelTransceiver{Model: "QSFP-100G-SR4-S"}, assets.ConnectorQSFP},
		{"QSFP part number", "(absent)", &panelTransceiver{PartNumber: " qsfp-40g-sr-bd"}, assets.ConnectorQSFP},
		{"SFP model", "(absent)", &panelTransceiver{Model: "SFP-10G-SR"}, assets.ConnectorSFP},
		{"GLC copper module", "1000", &panelTransceiver{PartNumber: "GLC-TE"}, assets.ConnectorSFP},
		{"transceiver beats speed", "100000", &panelTransceiver{Model: "SFP-25G-SR-S"}, assets.ConnectorSFP},
		{"unrecognized transceiver", "(absent)", &panelTransceiver{Model: "TEST-OPTIC", Vendor: "TEST"}, assets.ConnectorNeutral},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := panelConnector(panelPort{SpeedMbps: tt.speed}, tt.t); got != tt.want {
				t.Errorf("panelConnector = %d, want %d", got, tt.want)
			}
		})
	}
}

// generatedDoc returns a document for an unconfirmed chassis with ports
// Ethernet1/1..n (port 1 active, the rest inactive), mgmt0, and one
// CDP neighbour on Ethernet1/1 whose connection reports a transceiver.
func generatedDoc(n int) *document.Document {
	port := func(id, status, name, props string) document.Resource {
		return document.Resource{ID: id, Type: "network.switch.port", Name: name, Status: status,
			Provider: document.Provider{Name: ProviderName}, Properties: []byte(`{"interface_name":"` + name + `"` + props + `}`)}
	}
	res := []document.Resource{{
		ID: "sw", Type: "network.switch", Name: "LAB-SW01", Provider: document.Provider{Name: ProviderName},
		Properties: []byte(`{"model":"Nexus9000 TEST-48X chassis","serial_number":"TST0000004"}`),
		Extensions: []byte(`{"osiris.cisco":{"inventory":[{"name":"Chassis","product_id":"N9K-TEST-48X"}]}}`),
	}}
	for i := 1; i <= n; i++ {
		status, props := "inactive", ""
		if i == 1 {
			status = "active"
		}
		if i == n {
			props = `,"speed_mbps":100000`
		}
		res = append(res, port("p"+strconv.Itoa(i), status, "Ethernet1/"+strconv.Itoa(i), props))
	}
	res = append(res,
		port("pm", "active", "mgmt0", `,"speed_mbps":1000`),
		document.Resource{ID: "cisco.nxos::TST0000004/neighbor/LAB-SW02.example.com/Eth1/1", Type: "network.switch", Provider: document.Provider{Name: "unknown"}},
	)
	return &document.Document{Topology: document.Topology{
		Resources: res,
		Connections: []document.Connection{{
			ID: "c1", Type: "physical.ethernet", Source: "p1", Target: "cisco.nxos::TST0000004/neighbor/LAB-SW02.example.com/Eth1/1",
			Properties: []byte(`{"discovered_via":["cdp"],"source_transceiver":{"model":"SFP-10G-SR","part_number":"TST-OPTIC-01"}}`),
		}},
	}}
}

func renderDoc(t *testing.T, doc *document.Document) string {
	t.Helper()
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

// TestGeneratedPanelRendersForUnconfirmedModel proves an unconfirmed
// chassis whose document lists its front ports gets the two front panel
// pages on a generated front and the rear page on a generated rear, with
// the disclosed chassis label, its serial left blank (the shared bodies
// draw no serial layer), every front port colored and given a
// connection point, mgmt0 colored on the rear only, and the neighbour's
// edge anchored to its own port's generated cage.
func TestGeneratedPanelRendersForUnconfirmedModel(t *testing.T) {
	out := renderDoc(t, generatedDoc(48))
	if got := strings.Count(out, "<diagram "); got != 3 {
		t.Errorf("diagram pages = %d, want 3 (FrontPhysical, FrontVLANs and Rear)", got)
	}
	for _, id := range []string{panelDiagramID, panelFrontVLANsDiagramID, panelRearDiagramID} {
		if !strings.Contains(out, `id="`+id+`"`) {
			t.Errorf("missing diagram %q", id)
		}
	}
	art := embeddedPanelSVGs(t, out)
	if got := strings.Count(art, ">GENERATED LAYOUT - NEXUS9000 TEST-48X CHASSIS</text>"); got != 3 {
		t.Errorf("disclosed chassis label count = %d, want 3 (one per page)", got)
	}
	if got := strings.Count(art, cageFillActive+" !important}"); got != 2+1 {
		t.Errorf("active cage rules = %d, want 3 (Ethernet1/1 on both front pages, mgmt0 on the rear)", got)
	}
	if got := strings.Count(art, cageFillInactive+" !important}"); got != 47*2 {
		t.Errorf("inactive cage rules = %d, want %d", got, 47*2)
	}

	r := newRendererFor(t, generatedDoc(48))
	front, ok, err := r.generatedPanel()
	if err != nil || !ok {
		t.Fatalf("generatedPanel = ok %v, err %v", ok, err)
	}
	if got := strings.Count(front.ConnectionPoints(), ",0,0,0]"); got != 48 {
		t.Errorf("generated cage connection points = %d, want 48", got)
	}
	if !strings.Contains(out, "points="+front.ConnectionPoints()+";") {
		t.Error("the generated panel image does not carry its cage connection points")
	}
	fx, fy, ok := anchorFunc(front, frontCageKey)("Ethernet1/1")
	if !ok {
		t.Fatal("Ethernet1/1 has no generated cage")
	}
	if fx <= 0 || fx >= 1 || fy <= 0 || fy >= 1 {
		t.Errorf("Ethernet1/1 anchor = (%v, %v), want inside the panel", fx, fy)
	}
	if !strings.Contains(out, "exitX="+fnum(fx)+";exitY="+fnum(fy)+";") {
		t.Error("the neighbour edge is not anchored to Ethernet1/1's generated cage")
	}
}

// TestGeneratedPanelConnectorsFollowEvidence proves the generated SVG
// draws an SFP stencil only on the port whose connection reports an SFP
// transceiver, a QSFP stencil only on the 100G port, and the neutral
// stencil everywhere else.
func TestGeneratedPanelConnectorsFollowEvidence(t *testing.T) {
	r := newRendererFor(t, generatedDoc(48))
	front, _, err := r.generatedPanel()
	if err != nil {
		t.Fatalf("generatedPanel: %v", err)
	}
	svg := string(front.Render(nil, nil))
	for _, tt := range []struct {
		group string
		want  int
	}{
		{`inkscape:label="SFP-00"`, 1},
		{`inkscape:label="QSFP-00"`, 1},
		{`inkscape:label="RJ45-00"`, 0},
		{`inkscape:label="neutral-00"`, 46},
	} {
		if got := strings.Count(svg, tt.group); got != tt.want {
			t.Errorf("%s stencils = %d, want %d", tt.group, got, tt.want)
		}
	}
}

// TestGeneratedRearPanel proves the generated rear draws mgmt0 alone as
// cage "management", with the neutral stencil when nothing proves its
// connector and the SFP stencil when its own link reports an SFP
// transceiver, and is the bare body when the document lists no mgmt0.
func TestGeneratedRearPanel(t *testing.T) {
	tests := []struct {
		name      string
		doc       *document.Document
		wantCages int
		wantGroup string
	}{
		{"mgmt0 with no transceiver", generatedDoc(4), 1, `inkscape:label="neutral-00"`},
		{"mgmt0 with an SFP transceiver", withMgmtOptic(generatedDoc(4)), 1, `inkscape:label="SFP-00"`},
		{"no mgmt0", withoutMgmt(generatedDoc(4)), 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRendererFor(t, tt.doc)
			rear, err := r.generatedRearPanel()
			if err != nil {
				t.Fatalf("generatedRearPanel: %v", err)
			}
			if got := len(rear.CageKeys()); got != tt.wantCages {
				t.Errorf("rear cages = %d, want %d", got, tt.wantCages)
			}
			if tt.wantCages == 0 {
				return
			}
			if key, ok := rearCageKey("mgmt0"); !ok {
				t.Fatal("mgmt0 has no rear cage key")
			} else if _, ok := rear.Cage(key); !ok {
				t.Errorf("generated rear has no port-%s-cage", key)
			}
			if svg := string(rear.Render(nil, nil)); strings.Count(svg, tt.wantGroup) != 1 {
				t.Errorf("rear has %d %s stencils, want 1", strings.Count(svg, tt.wantGroup), tt.wantGroup)
			}
		})
	}
}

// withMgmtOptic adds a CDP neighbour on mgmt0 whose link reports an SFP
// transceiver.
func withMgmtOptic(doc *document.Document) *document.Document {
	nb := "cisco.nxos::TST0000004/neighbor/LAB-OOB01.example.com/Gi1/1"
	doc.Topology.Resources = append(doc.Topology.Resources,
		document.Resource{ID: nb, Type: "network.switch", Provider: document.Provider{Name: "unknown"}})
	doc.Topology.Connections = append(doc.Topology.Connections, document.Connection{
		ID: "cm", Type: "physical.ethernet", Source: "pm", Target: nb,
		Properties: []byte(`{"discovered_via":["cdp"],"source_transceiver":{"model":"GLC-SX-MMD","part_number":"TST-OPTIC-02"}}`),
	})
	return doc
}

// withoutMgmt removes the mgmt0 port.
func withoutMgmt(doc *document.Document) *document.Document {
	res := doc.Topology.Resources[:0]
	for _, r := range doc.Topology.Resources {
		if r.ID != "pm" {
			res = append(res, r)
		}
	}
	doc.Topology.Resources = res
	return doc
}

// TestGeneratedPanelFallsBackWithoutFrontPorts proves a document that
// lists only mgmt0 keeps the generic page rather than an empty panel.
func TestGeneratedPanelFallsBackWithoutFrontPorts(t *testing.T) {
	doc := generatedDoc(0)
	out := renderDoc(t, doc)
	if strings.Contains(out, panelDiagramID) {
		t.Error("a switch with no front port rendered a panel page")
	}
	if !strings.Contains(out, `id="osirisjson-cisco-nxos-topology"`) {
		t.Error("missing the generic page")
	}
}

func TestGeneratedPanelIsDeterministic(t *testing.T) {
	a, b := renderDoc(t, generatedDoc(64)), renderDoc(t, generatedDoc(64))
	if a != b {
		t.Error("two renders of the same document differ")
	}
}

func newRendererFor(t *testing.T, doc *document.Document) *TopologyRenderer {
	t.Helper()
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	return NewTopologyRenderer(g, document.Metadata{}, time.Time{})
}
