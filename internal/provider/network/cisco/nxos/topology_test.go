// This file tests the Cisco NX-OS draw.io topology.

package nxos

import (
	"bytes"
	"context"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

func renderTopology(t *testing.T, g *graph.Graph) string {
	t.Helper()
	var buf bytes.Buffer
	r := NewTopologyRenderer(g, document.Metadata{Timestamp: "2026-11-18T12:00:00Z"}, time.Time{})
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

// TestTopologyRendererOnRealFixture: the golden switch's chassis
// product ID, N9K-C9300v, resolves to its confirmed front panel. The
// switch has no CDP/LLDP neighbour, so no physical edge is drawn (its
// BGP peer is not one), and every one of its ports colors one cage.
func TestTopologyRendererOnRealFixture(t *testing.T) {
	out := renderTopology(t, fixture(t))
	if !strings.HasPrefix(out, "<mxfile") {
		t.Error("output does not start with <mxfile")
	}
	if !strings.HasSuffix(strings.TrimRight(out, "\n"), "</mxfile>") {
		t.Error("output does not end with </mxfile>")
	}
	if !strings.Contains(out, `id="`+panelDiagramID+`"`) {
		t.Error("missing the confirmed-panel diagram id this page is identified by")
	}
	if !strings.Contains(out, "shape=image") || !strings.Contains(out, "image=data:image/svg+xml,") {
		t.Error("panel image cell not found in the output")
	}
	if got := strings.Count(out, "exitPerimeter=0"); got != 0 {
		t.Errorf("exitPerimeter=0 count = %d, want 0 (no physical link in this document)", got)
	}
	if strings.Contains(out, "bgp-neighbor") {
		t.Error("a BGP peer must not be drawn as a physically connected neighbour")
	}
	// 64 Ethernet1/N ports, all inactive, on FrontPhysical and on
	// FrontVLANs.
	art := embeddedPanelSVGs(t, out)
	if got := strings.Count(art, "{fill:"+cageFillInactive+" !important}"); got != 128 {
		t.Errorf("inactive cage count = %d, want 128", got)
	}
	if got := strings.Count(art, "{fill:"+cageFillUnknown+" !important}"); got != 0 {
		t.Errorf("unknown-status cage count = %d, want 0", got)
	}
}

// TestTopologyRendererDrawsNeighboursAndPortChannels covers what the
// golden switch does not have: one l2_switch icon and one edge per
// CDP/LLDP neighbour, anchored on the front or on the rear, and a
// port-channel's VLAN fanned out to its member ports.
func TestTopologyRendererDrawsNeighboursAndPortChannels(t *testing.T) {
	out := renderTopology(t, linkedDocument(t))
	if !strings.Contains(out, "prIcon=l2_switch") {
		t.Error("neighbour nodes did not get the expected Cisco19 l2_switch shape")
	}
	// exitPerimeter=0 only appears on a physical edge's own exit point,
	// where it keeps a point inside the panel image from being
	// re-projected to the image's outer boundary.
	if got := strings.Count(out, "exitPerimeter=0"); got != 3 {
		t.Errorf("exitPerimeter=0 count = %d, want 3 (one per physical edge)", got)
	}
	if !strings.Contains(out, "via port-channel10") {
		t.Error("the port-channel's VLAN membership is not drawn on its member ports")
	}
	if strings.Contains(out, "bgp-neighbor") {
		t.Error("a BGP peer must not be drawn as a physically connected neighbour")
	}
	art := embeddedPanelSVGs(t, out)
	// Two active and one inactive Ethernet1/N port on both front pages,
	// plus the active mgmt0 on the rear.
	if got := strings.Count(art, "{fill:"+cageFillActive+" !important}"); got != 5 {
		t.Errorf("active cage count = %d, want 5", got)
	}
	if got := strings.Count(art, "{fill:"+cageFillInactive+" !important}"); got != 2 {
		t.Errorf("inactive cage count = %d, want 2", got)
	}
}

// embeddedPanelSVGs decodes and concatenates every panel image a
// rendered .drawio file embeds.
func embeddedPanelSVGs(t *testing.T, out string) string {
	t.Helper()
	var b strings.Builder
	for _, m := range regexp.MustCompile(`image=data:image/svg\+xml,([A-Za-z0-9+/=]+);`).FindAllStringSubmatch(out, -1) {
		raw, err := base64.StdEncoding.DecodeString(m[1])
		if err != nil {
			t.Fatalf("decoding embedded panel image: %v", err)
		}
		b.Write(raw)
	}
	return b.String()
}

// TestConfirmedPanelPagesFitOnTheirOwnDeclaredPage is a general
// regression guard: every cell's x+width on every diagram tab must fit
// within that diagram's own declared pageWidth (mxGraph's page-break
// view otherwise tiles a second full page as soon as content crosses
// the boundary, which is what "a single A3 page" looked like "double
// width" the actual bug was footer-generator overflowing by ~85
// units; see emitFooter's own doc comment for the fix).
func TestConfirmedPanelPagesFitOnTheirOwnDeclaredPage(t *testing.T) {
	diagramRe := regexp.MustCompile(`(?s)<diagram id="([^"]+)"[^>]*>.*?pageWidth="(\d+)".*?</diagram>`)
	geomRe := regexp.MustCompile(`<mxGeometry[^>]*\bx="(-?\d+)"[^>]*\bwidth="(\d+)"`)
	for _, tc := range []struct {
		name  string
		g     *graph.Graph
		pages int
	}{
		{"confirmed front, generated rear", fixture(t), 3},
		{"front and rear", linkedDocument(t), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diagrams := diagramRe.FindAllStringSubmatch(renderTopology(t, tc.g), -1)
			if len(diagrams) != tc.pages {
				t.Fatalf("found %d <diagram> blocks, want %d", len(diagrams), tc.pages)
			}
			for _, d := range diagrams {
				id, pageWidth := d[1], atoi(t, d[2])
				for _, geom := range geomRe.FindAllStringSubmatch(d[0], -1) {
					x, w := atoi(t, geom[1]), atoi(t, geom[2])
					if x+w > pageWidth {
						t.Errorf("%s: a cell at x=%d width=%d ends at %d, past pageWidth=%d", id, x, w, x+w, pageWidth)
					}
				}
			}
		})
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("parsing %q as int: %v", s, err)
	}
	return n
}

// TestTopologyRendererFallsBackToHubAndSpokeForUnconfirmedModel proves
// the other half of the dispatch: a switch whose chassis product ID has
// no confirmed illustration stays on the generic page,
// never the confirmed-panel one.
func TestTopologyRendererFallsBackToHubAndSpokeForUnconfirmedModel(t *testing.T) {
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{
					ID: "s1", Type: "network.switch", Name: "LAB-SW421", Provider: document.Provider{Name: ProviderName},
					Extensions: []byte(`{"osiris.cisco":{"inventory":[{"name":"Chassis","product_id":"N9K-C9336C-FX2"}]}}`),
				},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	var buf bytes.Buffer
	r := NewTopologyRenderer(g, document.Metadata{}, time.Time{})
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, panelDiagramID) {
		t.Error("an unconfirmed model rendered the confirmed-panel page")
	}
	if !strings.Contains(out, `id="osirisjson-cisco-nxos-topology"`) {
		t.Error("missing the diagram id this page is identified by")
	}
}

func TestChooseTopologyPageMatchesRenderedPageSize(t *testing.T) {
	g := fixture(t)
	page := ChooseTopologyPage(g)

	var buf bytes.Buffer
	r := NewTopologyRenderer(g, document.Metadata{}, time.Time{})
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := "pageWidth=\"" + strconv.Itoa(page.Width) + "\" pageHeight=\"" + strconv.Itoa(page.Height) + "\""
	if !strings.Contains(buf.String(), want) {
		t.Errorf("ChooseTopologyPage = %+v did not match the page size Render actually emitted", page)
	}
}

func TestTopologyRendererNoNeighbours(t *testing.T) {
	doc := &document.Document{
		Topology: document.Topology{
			Resources: []document.Resource{
				{ID: "s1", Type: "network.switch", Name: "LAB-SW421", Provider: document.Provider{Name: ProviderName}},
			},
		},
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	var buf bytes.Buffer
	r := NewTopologyRenderer(g, document.Metadata{}, time.Time{})
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Count(buf.String(), `edge="1"`) != 0 {
		t.Error("expected no edges for a switch with no discovered neighbours")
	}
}
