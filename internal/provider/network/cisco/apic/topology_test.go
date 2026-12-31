// Tests for the Cisco APIC fabric topology renderer: only
// controllers and role-bearing (fabricNode) network.switch resources
// are drawn, grouped into a FABRIC CONTROLLERS swimlane and one
// SPINE POD-N / LEAF POD-N pair of swimlanes per pod, with every edge
// emitted before every container cell.

package apic

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// loadDoc mirrors apic_test.go's build helper but also returns the
// parsed document, whose Metadata a TopologyRenderer needs.
func loadDoc(t *testing.T, rel string) (*document.Document, *graph.Graph) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "testdata", rel))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", rel, err)
	}
	doc, err := document.Parse(b)
	if err != nil {
		t.Fatalf("parsing %s: %v", rel, err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing %s: %v", rel, err)
	}
	return doc, g
}

func TestBuildFabricMatchesTheReferenceFixture(t *testing.T) {
	g := build(t, fixture)
	controllers, pods := buildFabric(g)

	if len(controllers) != 2 {
		t.Errorf("len(controllers) = %d, want 2 (one physical, one virtual)", len(controllers))
	}
	if len(pods) != 2 {
		t.Fatalf("len(pods) = %d, want 2", len(pods))
	}
	if pods[0].Pod != "pod-1" || pods[1].Pod != "pod-2" {
		t.Errorf("pod order = [%q, %q], want [pod-1, pod-2]", pods[0].Pod, pods[1].Pod)
	}
	wantSpines := []int{2, 1}
	wantLeafs := []int{2, 1}
	for i, p := range pods {
		if len(p.Spines) != wantSpines[i] {
			t.Errorf("pods[%d].Spines = %d, want %d", i, len(p.Spines), wantSpines[i])
		}
		if len(p.Leafs) != wantLeafs[i] {
			t.Errorf("pods[%d].Leafs = %d, want %d", i, len(p.Leafs), wantLeafs[i])
		}
	}
}

func TestBuildFabricExcludesRolelessNeighbourSwitches(t *testing.T) {
	g := build(t, fixture)
	_, pods := buildFabric(g)

	total := 0
	for _, p := range pods {
		total += len(p.Spines) + len(p.Leafs)
	}
	// The fixture declares 11 network.switch resources; 5 are
	// externally discovered neighbours with no properties.role and
	// must not appear here.
	if total != 6 {
		t.Errorf("total role-bearing switches = %d, want 6 (11 declared minus 5 role-less neighbours)", total)
	}
}

// TestControllersRequireTheControllerRole: a compute.vm is a controller
// only when its own role says so, never by its type alone.
func TestControllersRequireTheControllerRole(t *testing.T) {
	doc := &document.Document{Topology: document.Topology{Resources: []document.Resource{
		{ID: "v1", Type: "compute.vm", Provider: document.Provider{Name: ProviderName}, Properties: []byte(`{"role":"controller"}`)},
		{ID: "v2", Type: "compute.vm", Provider: document.Provider{Name: ProviderName}},
	}}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if got := controllerIDs(g); len(got) != 1 || got[0] != "v1" {
		t.Errorf("controllerIDs = %v, want [v1]", got)
	}
	if got := BuildReportModel(g, document.Metadata{}, "").OtherTypes; len(got) != 1 || got[0] != (KV{Key: "compute.vm", Count: 1}) {
		t.Errorf("OtherTypes = %v, want the non-controller compute.vm", got)
	}
}

func TestPodFromNativeID(t *testing.T) {
	cases := []struct{ nativeID, want string }{
		{"topology/pod-1/node-1", "pod-1"},
		{"topology/pod-2/node-3", "pod-2"},
		{"external/00:00:5E:00:53:00", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := podFromNativeID(tc.nativeID); got != tc.want {
			t.Errorf("podFromNativeID(%q) = %q, want %q", tc.nativeID, got, tc.want)
		}
	}
}

func renderTopology(t *testing.T, doc *document.Document, g *graph.Graph) string {
	t.Helper()
	r := NewTopologyRenderer(g, doc.Metadata, time.Unix(0, 0))
	var buf bytes.Buffer
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

func TestRenderEmitsEveryExpectedSwimlane(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	out := renderTopology(t, doc, g)

	for _, want := range []string{"FABRIC CONTROLLERS", "SPINE POD-1", "LEAF POD-1", "SPINE POD-2", "LEAF POD-2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain swimlane title %q", want)
		}
	}
}

func TestRenderEmitsEveryEdgeBeforeEveryContainer(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	out := renderTopology(t, doc, g)

	firstEdge := strings.Index(out, `edge="1"`)
	firstContainer := strings.Index(out, "FABRIC CONTROLLERS")
	if firstEdge < 0 {
		t.Fatal("output has no edge cell")
	}
	if firstContainer < 0 {
		t.Fatal("output has no FABRIC CONTROLLERS container")
	}
	if firstEdge > firstContainer {
		t.Error("an edge cell is declared after the first container cell; containers would not render on top")
	}
}

// TestEveryCellStaysOnThePage: content past the declared page makes
// draw.io tile a second page. n pods span n page widths side by side
// and one page height; nothing may reach beyond, or under the footer.
func TestEveryCellStaysOnThePage(t *testing.T) {
	cellRe := regexp.MustCompile(`<mxCell id="([^"]+)"[^>]*parent="1"[^>]*>\s*<mxGeometry x="(-?\d+)" y="(-?\d+)" width="(\d+)" height="(\d+)"`)
	pageRe := regexp.MustCompile(`pageWidth="(\d+)" pageHeight="(\d+)"`)
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	for _, tc := range []struct{ pods, spines, leafs, controllers int }{
		{1, 1, 2, 1}, {1, 2, 13, 3}, {1, 2, 27, 3}, {1, 2, 39, 3}, {1, 13, 1, 20}, {1, 14, 1, 3}, {1, 45, 900, 3},
		{2, 2, 10, 3}, {3, 4, 30, 5}, {1, 2, 5000, 3},
	} {
		doc := &document.Document{}
		add := func(typ, role, nativeID string) {
			doc.Topology.Resources = append(doc.Topology.Resources, document.Resource{
				ID: nativeID, Type: typ, Provider: document.Provider{Name: ProviderName, NativeID: nativeID},
				Properties: []byte(`{"role":"` + role + `"}`),
			})
		}
		for i := 0; i < tc.controllers; i++ {
			add("compute.server", "controller", fmt.Sprintf("topology/pod-1/node-%d", i))
		}
		for p := 1; p <= tc.pods; p++ {
			for i := 0; i < tc.spines; i++ {
				add("network.switch", "spine", fmt.Sprintf("topology/pod-%d/node-s%d", p, i))
			}
			for i := 0; i < tc.leafs; i++ {
				add("network.switch", "leaf", fmt.Sprintf("topology/pod-%d/node-l%d", p, i))
			}
		}
		g, err := graph.Build(context.Background(), doc)
		if err != nil {
			t.Fatal(err)
		}
		out := renderTopology(t, doc, g)
		page := pageRe.FindStringSubmatch(out)
		width, height := num(page[1])*tc.pods, num(page[2])
		cells := cellRe.FindAllStringSubmatch(out, -1)
		if len(cells) < 8 {
			t.Fatalf("%+v: only %d top-level cells found", tc, len(cells))
		}
		footerTop := height
		for _, c := range cells {
			if c[1] == "footer-osirisjson" {
				footerTop = num(c[3])
			}
		}
		for _, c := range cells {
			right, bottom := num(c[2])+num(c[4]), num(c[3])+num(c[5])
			if num(c[2]) < 0 || right > width || bottom > height {
				t.Errorf("%+v: %s ends at %d,%d, past the page %dx%d", tc, c[1], right, bottom, width, height)
			}
			if !strings.HasPrefix(c[1], "footer-") && bottom > footerTop {
				t.Errorf("%+v: %s ends at %d, under the footer at %d", tc, c[1], bottom, footerTop)
			}
		}
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	first := renderTopology(t, doc, g)
	second := renderTopology(t, doc, g)
	if first != second {
		t.Error("Render produced different output across two runs over the same input")
	}
}

func TestRenderRespectsCancellation(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	r := NewTopologyRenderer(g, doc.Metadata, time.Unix(0, 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if err := r.Render(ctx, &buf); err == nil {
		t.Fatal("Render returned nil error on a cancelled context")
	}
}
