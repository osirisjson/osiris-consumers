// This file tests the confirmed Cisco Nexus panel pages: port anchors,
// port status, identity text and the rear page.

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
	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

// loadPanel returns the confirmed C93180YC-FX artwork pair.
func loadPanel(t *testing.T) ConfirmedPanel {
	t.Helper()
	panel, ok, err := ConfirmedPanelForModel("N9K-C93180YC-FX")
	if err != nil {
		t.Fatalf("ConfirmedPanelForModel: %v", err)
	}
	if !ok {
		t.Fatal("N9K-C93180YC-FX should resolve to a confirmed panel")
	}
	return panel
}

// TestFrontPanelCageAnchors proves every one of the 54 front data ports
// resolves to its own port-N-cage center, inside the illustration, in
// the chassis's physical layout: odd ports on the upper row, even ports
// directly below them, columns stepping rightward in port order, and
// each QSFP cage's own two ports stacked in one column.
func TestFrontPanelCageAnchors(t *testing.T) {
	anchor := anchorFunc(loadPanel(t).Front, frontCageKey)
	var fx, fy [55]float64
	for n := 1; n <= 54; n++ {
		port := "Ethernet1/" + itoa(n)
		x, y, ok := anchor(port)
		if !ok {
			t.Fatalf("%s did not resolve to a cage on the front artwork", port)
		}
		if x <= 0 || x >= 1 || y <= 0 || y >= 1 {
			t.Errorf("%s anchor (%.4f, %.4f) is outside the illustration", port, x, y)
		}
		fx[n], fy[n] = x, y
	}
	const tol = 1e-3
	for n := 1; n <= 53; n += 2 {
		if abs(fx[n]-fx[n+1]) > tol {
			t.Errorf("ports %d/%d should share one column: x %.4f vs %.4f", n, n+1, fx[n], fx[n+1])
		}
		if fy[n] >= fy[n+1] {
			t.Errorf("port %d should sit above port %d: y %.4f vs %.4f", n, n+1, fy[n], fy[n+1])
		}
		if n > 1 && fx[n] <= fx[n-2] {
			t.Errorf("port %d column (x %.4f) is not right of port %d (x %.4f)", n, fx[n], n-2, fx[n-2])
		}
	}
	for n := 3; n <= 47; n += 2 {
		if abs(fy[n]-fy[1]) > tol || abs(fy[n+1]-fy[2]) > tol {
			t.Errorf("SFP pair %d/%d is off the shared upper/lower rows", n, n+1)
		}
	}
}

func TestFrontPanelAnchorRejectsUnrecognizedPorts(t *testing.T) {
	anchor := anchorFunc(loadPanel(t).Front, frontCageKey)
	for _, port := range []string{"Ethernet1/0", "Ethernet1/55", "Ethernet2/1", "console", "", "loopback0", "mgmt0"} {
		if _, _, ok := anchor(port); ok {
			t.Errorf("front anchor(%q) ok = true, want false", port)
		}
	}
}

// TestRearPanelCageAnchors proves mgmt0 resolves to the rear
// artwork's port-management-cage center, and that L1, L2, and console,
// drawn but not yet matched to a confirmed OSIRIS JSON interface name,
// stay unrecognized.
func TestRearPanelCageAnchors(t *testing.T) {
	rear := loadPanel(t).Rear
	anchor := anchorFunc(rear, rearCageKey)
	fx, fy, ok := anchor("mgmt0")
	if !ok {
		t.Fatal(`rear anchor("mgmt0") ok = false, want true`)
	}
	wantX, wantY, _ := rear.Anchor("management")
	if fx != wantX || fy != wantY {
		t.Errorf(`rear anchor("mgmt0") = (%.4f, %.4f), want port-management-cage (%.4f, %.4f)`, fx, fy, wantX, wantY)
	}
	for _, key := range []string{"L1", "L2", "console"} {
		if _, _, ok := rear.Anchor(key); !ok {
			t.Errorf("rear artwork has no port-%s-cage", key)
		}
	}
	for _, port := range []string{"Ethernet1/1", "L1", "L2", "console", "", "loopback0"} {
		if _, _, ok := anchor(port); ok {
			t.Errorf("rear anchor(%q) ok = true, want false", port)
		}
	}
}

// TestConfirmedPanelTopologyCoversEveryNeighbour: every local port a
// physical.ethernet connection names resolves on exactly one of the
// front and rear illustrations, so renderConfirmedPanelPage never
// drops a real edge and never draws one twice.
func TestConfirmedPanelTopologyCoversEveryNeighbour(t *testing.T) {
	neighbours := buildNeighbours(linkedDocument(t))
	if len(neighbours) != 3 {
		t.Fatalf("len(neighbours) = %d, want 3 (the BGP peer is not one)", len(neighbours))
	}
	panel := loadPanel(t)
	frontAnchor, rearAnchor := anchorFunc(panel.Front, frontCageKey), anchorFunc(panel.Rear, rearCageKey)
	var frontCount, rearCount int
	for _, n := range neighbours {
		_, _, onFront := frontAnchor(n.LocalPort)
		_, _, onRear := rearAnchor(n.LocalPort)
		if onFront {
			frontCount++
		}
		if onRear {
			rearCount++
		}
		if onFront == onRear {
			t.Errorf("neighbour %q's local port %q: onFront=%v onRear=%v, want exactly one true", n.Label, n.LocalPort, onFront, onRear)
		}
	}
	if frontCount != 2 || rearCount != 1 {
		t.Errorf("frontCount=%d rearCount=%d, want 2 and 1", frontCount, rearCount)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// TestConfirmedPanelRendersDocumentIdentityAndPortStatus renders the
// confirmed C93180YC-FX artwork through a synthetic document: the
// chassis text carries the switch's own model and serial in capital
// letters (model front and rear, serial front only), each cage is
// colored by its own port's status, and the panel image carries a
// connection point on every cage.
func TestConfirmedPanelRendersDocumentIdentityAndPortStatus(t *testing.T) {
	port := func(id, status, name string) document.Resource {
		return document.Resource{ID: id, Type: "network.switch.port", Status: status,
			Provider: document.Provider{Name: ProviderName}, Properties: []byte(`{"interface_name":"` + name + `"}`)}
	}
	doc := &document.Document{Topology: document.Topology{Resources: []document.Resource{
		{
			ID: "sw", Type: "network.switch", Name: "LAB-SW01", Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"model":"Nexus9000 C93180YC-FX chassis","serial_number":"tst0000001"}`),
			Extensions: []byte(`{"osiris.cisco":{"inventory":[{"name":"Chassis","product_id":"N9K-C93180YC-FX"}]}}`),
		},
		port("p1", "active", "Ethernet1/1"),
		port("p2", "inactive", "Ethernet1/50"),
		port("p3", "testing", "Ethernet1/7"),
		port("p4", "active", "mgmt0"),
	}}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, `id="m0"`) {
		t.Error("overlay port marker cells are still rendered")
	}

	panel := loadPanel(t)
	cageID := func(art *artwork.Artwork, key string) string {
		c, ok := art.Cage(key)
		if !ok {
			t.Fatalf("artwork has no port-%s-cage", key)
		}
		return c.ID
	}
	art := embeddedPanelSVGs(t, out)
	for _, want := range []string{
		">NEXUS9000 C93180YC-FX CHASSIS</text>",
		">TST0000001</text>",
		"#" + cageID(panel.Front, "1") + "{fill:" + cageFillActive + " !important}",
		"#" + cageID(panel.Front, "50") + "{fill:" + cageFillInactive + " !important}",
		"#" + cageID(panel.Front, "7") + "{fill:" + cageFillUnknown + " !important}",
		"#" + cageID(panel.Rear, "management") + "{fill:" + cageFillActive + " !important}",
	} {
		if !strings.Contains(art, want) {
			t.Errorf("rendered panel artwork is missing %q", want)
		}
	}
	if got := strings.Count(art, ">NEXUS9000 C93180YC-FX CHASSIS</text>"); got != 3 {
		t.Errorf("model text count = %d, want 3 (two front pages and the rear)", got)
	}
	if strings.Contains(art, "ABCDE12345") {
		t.Error("the artwork's own placeholder serial leaked into the output")
	}
	for _, a := range []*artwork.Artwork{panel.Front, panel.Rear} {
		if !strings.Contains(out, "points="+a.ConnectionPoints()+";") {
			t.Error("a panel image does not carry its cage connection points")
		}
	}
}

// TestConfirmedPanelWithoutRearGetsGeneratedRear proves a model
// registered with no rear illustration (the virtual N9K-C9300v) renders
// its two front pages on its confirmed front, colors its front cages,
// and gets a generated rear page whose disclosed label leads the model
// and whose mgmt0 cage is colored.
func TestConfirmedPanelWithoutRearGetsGeneratedRear(t *testing.T) {
	doc := &document.Document{Topology: document.Topology{Resources: []document.Resource{
		{
			ID: "sw", Type: "network.switch", Name: "LAB-SW01", Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"model":"Nexus9000 C9300v Chassis","serial_number":"TST0000002"}`),
			Extensions: []byte(`{"osiris.cisco":{"inventory":[{"name":"Chassis","product_id":"N9K-C9300v"}]}}`),
		},
		{ID: "p1", Type: "network.switch.port", Status: "active", Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"interface_name":"Ethernet1/64"}`)},
		{ID: "p2", Type: "network.switch.port", Status: "active", Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"interface_name":"mgmt0"}`)},
	}}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	var buf bytes.Buffer
	if err := NewTopologyRenderer(g, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if got := strings.Count(out, "<diagram "); got != 3 {
		t.Errorf("diagram pages = %d, want 3 (FrontPhysical, FrontVLANs and Rear)", got)
	}
	if !strings.Contains(out, `id="`+panelRearDiagramID+`"`) {
		t.Error("no generated rear page for a model with no rear illustration")
	}
	panel, ok, err := ConfirmedPanelForModel("N9K-C9300v")
	if err != nil || !ok {
		t.Fatalf("ConfirmedPanelForModel(N9K-C9300v) = ok %v, err %v", ok, err)
	}
	c, ok := panel.Front.Cage("64")
	if !ok {
		t.Fatal("N9K-C9300v front has no port-64-cage")
	}
	art := embeddedPanelSVGs(t, out)
	for _, want := range []string{
		">NEXUS9000 C9300V CHASSIS</text>",
		">GENERATED LAYOUT - NEXUS9000 C9300V CHASSIS</text>",
		"#" + c.ID + "{fill:" + cageFillActive + " !important}",
	} {
		if !strings.Contains(art, want) {
			t.Errorf("rendered panel artwork is missing %q", want)
		}
	}
}

// dualMgmtRearSVG is a minimal rear illustration drawing mgmt0 as both
// an RJ45 and an SFP cage.
const dualMgmtRearSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="100" height="20" viewBox="0 0 100 20">` +
	`<rect id="a" inkscape:label="port-management-rj45-cage" x="10" y="5" width="10" height="10"/>` +
	`<rect id="b" inkscape:label="port-management-sfp-cage" x="30" y="5" width="10" height="10"/></svg>`

// TestRearMgmt0CageFollowsTransceiverEvidence proves that on a rear
// illustration drawing mgmt0 as both an RJ45 and an SFP cage, mgmt0
// anchors on the SFP cage only when its own connection reports a
// transceiver, and on neither cage otherwise.
func TestRearMgmt0CageFollowsTransceiverEvidence(t *testing.T) {
	rear, err := artwork.Parse([]byte(dualMgmtRearSVG))
	if err != nil {
		t.Fatalf("parsing dual-cage rear: %v", err)
	}
	for _, key := range []string{mgmtRJ45CageKey, mgmtSFPCageKey} {
		if _, ok := rear.Cage(key); !ok {
			t.Fatalf("N9K-C9364C-GX rear has no port-%s-cage", key)
		}
	}
	optic := &panelTransceiver{Model: "TEST-SFP-1G", PartNumber: "TST0000003"}
	tests := []struct {
		name       string
		neighbours []panelNeighbour
		wantKey    string
	}{
		{"no neighbour", nil, ""},
		{"neighbour without transceiver", []panelNeighbour{{LocalPort: "mgmt0"}}, ""},
		{"empty transceiver", []panelNeighbour{{LocalPort: "mgmt0", Transceiver: &panelTransceiver{}}}, ""},
		{"transceiver on another port", []panelNeighbour{{LocalPort: "Ethernet1/1", Transceiver: optic}}, ""},
		{"transceiver on mgmt0", []panelNeighbour{{LocalPort: "mgmt0", Transceiver: optic}}, mgmtSFPCageKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keyOf := rearCageKeyFor(rear, tt.neighbours)
			key, ok := keyOf("mgmt0")
			if ok != (tt.wantKey != "") || key != tt.wantKey {
				t.Errorf("mgmt0 cage key = %q, %v; want %q", key, ok, tt.wantKey)
			}
			if _, ok := keyOf("console"); ok {
				t.Error("console resolved to a cage, want unrecognized")
			}
		})
	}
	if key, ok := rearCageKeyFor(loadPanel(t).Rear, nil)("mgmt0"); !ok || key != "management" {
		t.Errorf("single-cage rear: mgmt0 cage key = %q, %v; want %q", key, ok, "management")
	}
}
