// This file tests the report and draw.io page each Cisco ACI fabric
// switch gets of its own.

package apic

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

func switchReports(t *testing.T, rel string) map[string]SwitchReport {
	t.Helper()
	doc, g := loadDoc(t, rel)
	out := map[string]SwitchReport{}
	for _, s := range BuildSwitchReports(g, doc.Metadata, doc.SHA256()) {
		out[s.Node.Name] = s
	}
	return out
}

func drawSwitch(t *testing.T, s SwitchReport) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewSwitchTopologyRenderer(s, document.Metadata{}, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

// TestOneReportPerLeafAndSpine: every role-bearing switch of every
// golden fabric, and no controller or off-fabric neighbour.
func TestOneReportPerLeafAndSpine(t *testing.T) {
	for _, rel := range allFixtures {
		doc, g := loadDoc(t, rel)
		m := BuildReportModel(g, doc.Metadata, doc.SHA256())
		got := BuildSwitchReports(g, doc.Metadata, doc.SHA256())
		if len(got) != m.Fabric.Spines+m.Fabric.Leafs {
			t.Errorf("%s: %d switch reports, want %d", rel, len(got), m.Fabric.Spines+m.Fabric.Leafs)
		}
		ports := 0
		for _, s := range got {
			if s.Role != "leaf" && s.Role != "spine" {
				t.Errorf("%s: %s has role %q", rel, s.Node.Name, s.Role)
			}
			ports += len(s.Ports.Rows) + len(s.PortChannels.Rows)
			for _, tb := range s.tables() {
				for _, row := range tb.Rows {
					if len(row) != len(tb.Header) {
						t.Errorf("%s %s: row has %d cells, header %d", s.Node.Name, tb.Title, len(row), len(tb.Header))
					}
				}
			}
		}
		// Every port of the fabric belongs to exactly one switch report.
		if ports != m.Ports.Total {
			t.Errorf("%s: switch reports list %d ports, the fabric has %d", rel, ports, m.Ports.Total)
		}
	}
}

func TestLeafReportFollowsTheDocumentRelations(t *testing.T) {
	s := switchReports(t, fixture)["LAB-LEAF1"]
	rows := func(tb Table) string {
		var b strings.Builder
		for _, r := range tb.Rows {
			b.WriteString(strings.Join(r, "|") + "\n")
		}
		return b.String()
	}
	for _, tc := range []struct {
		table Table
		n     int
		want  string
	}{
		{s.Faults, 1, "minor|interface-physical-down|"},
		{s.Ports, 9, "eth1/10|(absent)|active|up|up|(absent)|25G|trunk|Layer2|9216|full|epg|leaf|po1"},
		{s.PortChannels, 2, "po1|Database server bond|active|up|active|1|2|eth1/10, eth1/11"},
		{s.Links, 4, "eth1/51|LAB-SPINE1|eth1/3|spine|fabricLink|ok"},
		{s.VPC, 1, "LAB-VPC-111-112|10|deployed|192.0.2.250/32|primary|up|success|LAB-LEAF2"},
		{s.Paths, 5, "LAB-VPC-FEX|fex|node|(this switch)|150|"},
		{s.EPGs, 4, "epg_Db|tn_Example|LAB-PC-DB|eth1/10, eth1/11|vlan-200|regular|formed|(absent)"},
		{s.L3Outs, 5, "l3out_Dev|tn_Example|eth1/30|LAB-BL-DEV|(absent)|LAB-BL-DEV-RTD|sub-interface|198.51.100.253/30|vlan-302|"},
		{s.Endpoints, 3, "00:00:5E:00:53:22|00:00:5e:00:53:22|(absent)|LAB-VPC-1|vlan-200"},
	} {
		if len(tc.table.Rows) != tc.n || !strings.Contains(rows(tc.table), tc.want) {
			t.Errorf("%s: %d rows, want %d containing %q:\n%s", tc.table.Title, len(tc.table.Rows), tc.n, tc.want, rows(tc.table))
		}
	}
	// Numeric port order, and the link seen from the far end.
	if s.Ports.Rows[1][0] != "eth1/10" || s.Ports.Rows[3][0] != "eth1/20" {
		t.Errorf("port order = %v, %v", s.Ports.Rows[1][0], s.Ports.Rows[3][0])
	}
	spine := switchReports(t, fixture)["LAB-SPINE1"]
	if !strings.Contains(rows(spine.Links), "eth1/3|LAB-LEAF1|eth1/51|leaf|") {
		t.Errorf("spine links:\n%s", rows(spine.Links))
	}
	// Endpoints are audit-only data.
	if n := len(switchReports(t, docFixture)["LAB-LEAF1"].Endpoints.Rows); n != 0 {
		t.Errorf("documentation purpose lists %d endpoints", n)
	}
}

// TestUnconfirmedModelGetsAGeneratedFrontAndRear: no golden switch
// model has an illustration, and a similar model's one MUST NOT be
// borrowed.
func TestUnconfirmedModelGetsAGeneratedFrontAndRear(t *testing.T) {
	for name, s := range switchReports(t, fixture) {
		out := drawSwitch(t, s)
		if n := strings.Count(out, "<diagram "); n != 3 {
			t.Errorf("%s: %d pages, want front links, front VLANs and rear", name, n)
		}
		if !strings.HasPrefix(s.Illustration, "generated front and rear layout") {
			t.Errorf("%s: illustration = %q", name, s.Illustration)
		}
		if !strings.Contains(out, "OSIRIS JSON for Cisco APIC") {
			t.Errorf("%s: footer does not name the OSIRIS JSON Producer for Cisco APIC", name)
		}
		if n := strings.Count(out, "exitPerimeter=0"); n != len(s.Links.Rows) {
			t.Errorf("%s: %d links drawn, want %d", name, n, len(s.Links.Rows))
		}
	}
	if out := drawSwitch(t, switchReports(t, fixture)["LAB-LEAF1"]); !strings.Contains(out, "vlan-200") || !strings.Contains(out, "epg_Db via po1") {
		t.Error("the VLAN page does not show the EPG binding through its port-channel")
	}
}

// TestConfirmedModelGetsFrontAndRear: the same leaf as a chassis that
// has a confirmed front and rear illustration.
func TestConfirmedModelGetsFrontAndRear(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	r := g.Resources["cisco.apic::topology/pod-1/node-111"]
	r.Properties = bytes.Replace(r.Properties, []byte("N9K-C93180YC-FX3"), []byte("N9K-C93180YC-FX"), 1)
	for _, s := range BuildSwitchReports(g, doc.Metadata, "") {
		if s.Node.Name != "LAB-LEAF1" {
			continue
		}
		if s.Illustration != "confirmed illustration of this model, front and rear" {
			t.Errorf("illustration = %q", s.Illustration)
		}
		out := drawSwitch(t, s)
		var pages []string
		for _, m := range regexp.MustCompile(`<diagram id="[^"]*" name="([^"]*)"`).FindAllStringSubmatch(out, -1) {
			pages = append(pages, m[1])
		}
		if strings.Join(pages, ",") != "FrontPhysical,FrontVLANs,Rear" {
			t.Errorf("pages = %v", pages)
		}
		if n := strings.Count(out, "exitPerimeter=0"); n != 4 {
			t.Errorf("%d links drawn, want 4: eth1/N must anchor on the confirmed cages", n)
		}
	}
}

// TestLinkToAnUnlistedPortIsDrawn: LAB-LEAF2 has neighbours on eth1/46
// and eth1/48, ports the document does not list on their own.
func TestLinkToAnUnlistedPortIsDrawn(t *testing.T) {
	s := switchReports(t, fixture)["LAB-LEAF2"]
	for _, row := range s.Ports.Rows {
		if row[0] == "eth1/46" || row[0] == "eth1/48" {
			t.Fatalf("fixture sanity: %s is listed", row[0])
		}
	}
	for _, p := range s.device.Ports {
		if (p.Name == "eth1/46" || p.Name == "eth1/48") && p.Status != "" {
			t.Errorf("%s has status %q, want unknown", p.Name, p.Status)
		}
	}
	if n := strings.Count(drawSwitch(t, s), "exitPerimeter=0"); n != len(s.Links.Rows) || n != 6 {
		t.Errorf("%d links drawn, %d listed, want 6", n, len(s.Links.Rows))
	}
}

func TestSwitchRenderers(t *testing.T) {
	s := switchReports(t, fixture)["LAB-LEAF1"]
	render := func(at time.Time) string {
		var buf bytes.Buffer
		if err := NewSwitchRenderer(s, at).Render(context.Background(), &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	out := render(time.Unix(0, 0))
	if !strings.HasPrefix(out, "# OSIRIS JSON Cisco ACI switch report for LAB\\-LEAF1\n") || out != render(time.Unix(0, 0)) {
		t.Error("unexpected title, or two renders differ")
	}
	if strings.Contains(render(time.Time{}), "Report generated") {
		t.Error("a zero artifact time must not be stamped")
	}
	for _, tb := range s.tables() {
		if !strings.Contains(out, "## "+tb.Title+"\n") {
			t.Errorf("missing section %q", tb.Title)
		}
	}
	var book bytes.Buffer
	if err := NewSwitchXLSXRenderer(s).Render(context.Background(), &book); err != nil || !bytes.HasPrefix(book.Bytes(), []byte("PK")) {
		t.Errorf("workbook: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(NewSwitchRenderer(s, time.Time{}).Render(ctx, &book), context.Canceled) ||
		!errors.Is(NewSwitchXLSXRenderer(s).Render(ctx, &book), context.Canceled) ||
		!errors.Is(NewSwitchTopologyRenderer(s, document.Metadata{}, time.Time{}).Render(ctx, &book), context.Canceled) {
		t.Error("cancellation did not propagate")
	}
}

func TestSwitchInjectionSafety(t *testing.T) {
	const bad = `<script>x</script>|`
	doc := &document.Document{Topology: document.Topology{
		Resources: []document.Resource{
			{ID: "s", Type: "network.switch", Name: bad, Provider: document.Provider{Name: ProviderName}, Properties: []byte(`{"role":"leaf","model":"<b>"}`)},
			{ID: "p", Type: "network.switch.port", Name: "eth1/1", Provider: document.Provider{Name: ProviderName}},
			{ID: "n", Type: "network.switch", Name: bad, Provider: document.Provider{Name: ProviderName}},
		},
		Connections: []document.Connection{
			{ID: "1", Type: "contains", Source: "s", Target: "p"},
			{ID: "2", Type: "physical.ethernet", Source: "n", Target: "s", Properties: []byte(`{"target_port":"eth1/1","discovered_by":"<i>"}`)},
		},
	}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	s := BuildSwitchReports(g, document.Metadata{}, "")[0]
	out := drawSwitch(t, s)
	for _, tag := range []string{"&lt;script", "&lt;i&gt;"} { // one escape level: live markup once draw.io decodes it
		if strings.Contains(out, tag) {
			t.Errorf("live markup %q in the drawing", tag)
		}
	}
	var buf bytes.Buffer
	_ = NewSwitchRenderer(s, time.Time{}).Render(context.Background(), &buf)
	if strings.Contains(buf.String(), "<script") {
		t.Error("live markup in the report")
	}
}

func TestPortLessAndSpeed(t *testing.T) {
	for _, tc := range []struct{ a, b string }{{"eth1/2", "eth1/10"}, {"eth1/2", "eth1/2/1"}, {"eth1/9", "po1"}, {"po2", "po10"}} {
		if !portLess(tc.a, tc.b) || portLess(tc.b, tc.a) {
			t.Errorf("%s must sort before %s", tc.a, tc.b)
		}
	}
	for in, want := range map[string]string{"25G": "25000", "100G": "100000", "100M": "100", "inherit": "", "": "", "xG": ""} {
		if got := speedMbps(in); got != want {
			t.Errorf("speedMbps(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFabricReportListsTheSwitchArtifacts, and says so when none exist.
func TestFabricReportListsTheSwitchArtifacts(t *testing.T) {
	doc, g := loadDoc(t, fixture)
	m := BuildReportModel(g, doc.Metadata, "")
	var buf bytes.Buffer
	r := NewReportRenderer(m, time.Time{}, "fabric.xlsx").WithSwitches([]SwitchArtifact{{Name: "LAB-LEAF1", Model: "M", Illustration: "I", Files: "x-LAB-`|LEAF1"}})
	if err := r.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "| LAB\\-LEAF1 | M | I | `x-LAB-LEAF1` |") {
		t.Error("switch artifact row missing")
	}
	if !strings.Contains(buf.String(), "port list is also available in `fabric.xlsx`") {
		t.Error("a named workbook must be referred to whatever the model's size")
	}
	if !strings.Contains(renderReport(t, m), "No per-switch artifacts were written with this report.") {
		t.Error("without switch artifacts the section must say so")
	}
}
