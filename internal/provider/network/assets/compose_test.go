// This file tests ComposeFrontPanel and ComposeRearPanel (compose.go):
// chassis body by port count, one cage per port with unique element
// ids, column labels, the management block, the generated rear, and
// rejection of malformed specs.
package assets

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

func spec(n int, c Connector, mgmt bool) PanelSpec {
	var s PanelSpec
	for i := 1; i <= n; i++ {
		s.Ports = append(s.Ports, PanelPort{Key: strconv.Itoa(i), Connector: c})
	}
	if mgmt {
		s.Management = &PanelPort{Key: "management", Connector: ConnectorRJ45}
	}
	return s
}

func compose(t *testing.T, s PanelSpec) (string, *artwork.Artwork) {
	t.Helper()
	svg, err := ComposeFrontPanel(s)
	if err != nil {
		t.Fatalf("ComposeFrontPanel: %v", err)
	}
	art, err := artwork.Parse(svg)
	if err != nil {
		t.Fatalf("parsing composed panel: %v", err)
	}
	return string(svg), art
}

func TestComposeFrontPanelBodyFollowsPortCount(t *testing.T) {
	tests := []struct {
		ports int
		body  Icon
	}{
		{1, SwitchBody1U}, {54, SwitchBody1U},
		{55, SwitchBody2U}, {64, SwitchBody2U},
		{65, SwitchBody4U}, {96, SwitchBody4U},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.ports), func(t *testing.T) {
			_, art := compose(t, spec(tt.ports, ConnectorNeutral, false))
			if w, h := art.Size(); w != tt.body.Width || h != tt.body.Height {
				t.Errorf("body = %vx%v, want %vx%v", w, h, tt.body.Width, tt.body.Height)
			}
		})
	}
}

// TestComposeFrontPanelCages proves every port and the management port
// get exactly one cage, inside the body, that no stencil's own backing
// layer (such as the QSFP stencil's port-bg-cage) becomes a cage, and
// that no element id repeats, since cage colors target #id.
func TestComposeFrontPanelCages(t *testing.T) {
	for _, c := range []Connector{ConnectorNeutral, ConnectorSFP, ConnectorQSFP, ConnectorRJ45} {
		t.Run(strconv.Itoa(int(c)), func(t *testing.T) {
			svg, art := compose(t, spec(6, c, true))
			want := []string{"1", "2", "3", "4", "5", "6", "management"}
			if got := art.CageKeys(); strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("cage keys = %v, want %v", got, want)
			}
			for _, k := range want {
				fx, fy, ok := art.Anchor(k)
				if !ok || fx <= 0 || fx >= 1 || fy <= 0 || fy >= 1 {
					t.Errorf("port %s anchor = (%v, %v, %v), want inside the body", k, fx, fy, ok)
				}
			}
			seen := map[string]bool{}
			for _, m := range regexp.MustCompile(`\sid="([^"]*)"`).FindAllStringSubmatch(svg, -1) {
				if seen[m[1]] {
					t.Errorf("element id %q repeats", m[1])
				}
				seen[m[1]] = true
			}
		})
	}
}

func TestComposeFrontPanelLayout(t *testing.T) {
	svg, art := compose(t, spec(5, ConnectorNeutral, true))
	for _, want := range []string{">1▲▼2</text>", ">3▲▼4</text>", ">5</text>", ">MGMT</text>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("composed panel is missing label %q", want)
		}
	}
	x1, y1, _ := art.Anchor("1")
	x2, y2, _ := art.Anchor("2")
	x3, _, _ := art.Anchor("3")
	xm, _, _ := art.Anchor("management")
	if x1 != x2 || y2 <= y1 {
		t.Errorf("port 2 (%v,%v) is not directly below port 1 (%v,%v)", x2, y2, x1, y1)
	}
	if x3 <= x1 {
		t.Errorf("port 3 x = %v, want right of port 1 x = %v", x3, x1)
	}
	if xm < 0.9 {
		t.Errorf("management x = %v, want at the far right", xm)
	}
	if !art.HasText("chassis-model-label") {
		t.Error("composed panel lost the body's chassis-model-label layer")
	}
}

func TestComposeFrontPanelRejectsBadSpecs(t *testing.T) {
	tests := map[string]PanelSpec{
		"no ports":      {},
		"empty key":     {Ports: []PanelPort{{Key: ""}}},
		"unsafe key":    {Ports: []PanelPort{{Key: `1"/><script>`}}},
		"duplicate key": {Ports: []PanelPort{{Key: "1"}, {Key: "1"}}},
		"mgmt reuses a port key": {
			Ports: []PanelPort{{Key: "1"}}, Management: &PanelPort{Key: "1"},
		},
	}
	for name, s := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ComposeFrontPanel(s); err == nil {
				t.Error("ComposeFrontPanel accepted a malformed spec")
			}
		})
	}
}

func TestComposeFrontPanelIsDeterministic(t *testing.T) {
	a, _ := compose(t, spec(64, ConnectorSFP, true))
	b, _ := compose(t, spec(64, ConnectorSFP, true))
	if a != b {
		t.Error("two compositions of the same spec differ")
	}
}

// TestComposeFrontPanelUsesSharedGroups: 48 SFP and 6 QSFP ports are
// drawn with the shared port groups, every cage and label renumbered
// to its real port, and every gradient reference still resolves.
func TestComposeFrontPanelUsesSharedGroups(t *testing.T) {
	var s PanelSpec
	for i := 1; i <= 54; i++ {
		c := ConnectorSFP
		if i > 48 {
			c = ConnectorQSFP
		}
		s.Ports = append(s.Ports, PanelPort{Key: strconv.Itoa(i), Connector: c})
	}
	svg, art := compose(t, s)
	if got := len(art.CageKeys()); got != 54 {
		t.Errorf("%d cages, want 54", got)
	}
	for _, want := range []string{">17</text>", ">18</text>", ">49</text>", ">54</text>", `inkscape:label="port-49-silkscreen"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("composed panel is missing %q", want)
		}
	}
	if strings.Contains(svg, "▲▼") {
		t.Error("a full SFP/QSFP layout drew a single-stencil column")
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`\sid="([^"]*)"`).FindAllStringSubmatch(svg, -1) {
		ids[m[1]] = true
	}
	refs := regexp.MustCompile(`(?:url\(#|href="#)([^)"]*)`).FindAllStringSubmatch(svg, -1)
	if len(refs) == 0 {
		t.Fatal("no gradient reference found: the group's defs were dropped")
	}
	for _, m := range refs {
		if !ids[m[1]] {
			t.Errorf("reference #%s resolves to nothing", m[1])
		}
	}
	if !strings.Contains(svg, `xmlns:xlink="http://www.w3.org/1999/xlink"`) {
		t.Error("xlink namespace not declared")
	}
	// Ports 1 and 17 are the first columns of two 16-port groups of
	// one run: 17 sits right of 16 by about one column pitch plus the
	// run gap, not by a spread gap.
	x15, _, _ := art.Anchor("15")
	x17, _, _ := art.Anchor("17")
	x13, _, _ := art.Anchor("13")
	w, _ := art.Size()
	if step, pitch := (x17-x15)*w, (x15-x13)*w; step-pitch > composeRunGap+1 {
		t.Errorf("groups of one run sit %v apart, want %v", step-pitch, composeRunGap)
	}
}

// TestComposeFrontPanelMixedColumnUsesSingles: a column whose two
// ports differ, and an odd last port, are drawn with single stencils
// under a label of their own.
func TestComposeFrontPanelMixedColumnUsesSingles(t *testing.T) {
	s := PanelSpec{Ports: []PanelPort{
		{Key: "1", Connector: ConnectorQSFP}, {Key: "2", Connector: ConnectorSFP},
		{Key: "3", Connector: ConnectorSFP}, {Key: "4", Connector: ConnectorSFP},
		{Key: "5", Connector: ConnectorSFP},
	}}
	svg, art := compose(t, s)
	for _, want := range []string{">1▲▼2</text>", ">3</text>", ">4</text>", ">5</text>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("composed panel is missing %q", want)
		}
	}
	if got := strings.Join(art.CageKeys(), ","); got != "1,2,3,4,5" {
		t.Errorf("cage keys = %s", got)
	}
}

// TestRJ45AndSFPCellsShareOneHeight proves the RJ45 and SFP single
// stencils are drawn at one fixed height, the single SFP stencil's own,
// each scaled uniformly so its width keeps its own aspect ratio, and
// that the composed panel draws the RJ45 cell at that scale.
func TestRJ45AndSFPCellsShareOneHeight(t *testing.T) {
	st, err := loadStencils()
	if err != nil {
		t.Fatal(err)
	}
	_, want := st.up[ConnectorSFP].art.Size()
	for _, c := range []struct {
		name     string
		got      stencil
		natW, nh float64
	}{
		{"SFP up", st.up[ConnectorSFP], SFPPort.Width, SFPPort.Height},
		{"RJ45 up", st.up[ConnectorRJ45], RJ45Port.Width, RJ45Port.Height},
		{"RJ45 down", st.down[ConnectorRJ45], RJ45Port.Width, RJ45Port.Height},
	} {
		if c.got.h != want {
			t.Errorf("%s height = %v, want %v", c.name, c.got.h, want)
		}
		if ratio, nat := c.got.w/c.got.h, c.natW/c.nh; ratio-nat > 1e-6 || nat-ratio > 1e-6 {
			t.Errorf("%s aspect = %v, want its own %v (never stretched)", c.name, ratio, nat)
		}
	}
	svg, _ := compose(t, spec(4, ConnectorSFP, true))
	scale := strconv.FormatFloat(st.up[ConnectorRJ45].scale, 'f', -1, 64)
	if !strings.Contains(svg, " scale("+scale+")") {
		t.Errorf("composed panel draws no RJ45 cell at scale %s", scale)
	}
}

// TestComposeRearPanel proves a generated rear is the 1U body with only
// the management cage it is given, inside the body on its right half,
// and the bare body when it is given none.
func TestComposeRearPanel(t *testing.T) {
	for _, c := range []Connector{ConnectorNeutral, ConnectorSFP, ConnectorRJ45} {
		svg, err := ComposeRearPanel(&PanelPort{Key: "management", Connector: c})
		if err != nil {
			t.Fatalf("ComposeRearPanel(%d): %v", c, err)
		}
		art, err := artwork.Parse(svg)
		if err != nil {
			t.Fatalf("parsing rear panel: %v", err)
		}
		if w, h := art.Size(); w != SwitchBody1U.Width || h != SwitchBody1U.Height {
			t.Errorf("rear body = %vx%v, want 1U", w, h)
		}
		if keys := art.CageKeys(); len(keys) != 1 || keys[0] != "management" {
			t.Errorf("rear cages = %v, want [management]", keys)
		}
		if fx, fy, ok := art.Anchor("management"); !ok || fx <= 0.5 || fx >= 1 || fy <= 0 || fy >= 1 {
			t.Errorf("management anchor = %v,%v,%v, want inside the right half", fx, fy, ok)
		}
		if !strings.Contains(string(svg), ">MGMT</text>") {
			t.Error("rear panel has no MGMT label")
		}
	}
	svg, err := ComposeRearPanel(nil)
	if err != nil {
		t.Fatalf("ComposeRearPanel(nil): %v", err)
	}
	art, err := artwork.Parse(svg)
	if err != nil {
		t.Fatalf("parsing bare rear panel: %v", err)
	}
	if keys := art.CageKeys(); len(keys) != 0 {
		t.Errorf("bare rear cages = %v, want none", keys)
	}
	if _, err := ComposeRearPanel(&PanelPort{Key: "bad key"}); err == nil {
		t.Error("ComposeRearPanel accepted an invalid key")
	}
}
