// This file tests the Amazon AWS enrichment over the golden documents
// of the OSIRIS JSON Producer for Amazon AWS: detection, placement,
// edge labels and icons.

package aws

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/topology"
)

// The OSIRIS JSON Producer's own golden documents.
const (
	fixtureDir = "osiris/hyperscalers/aws/"
	coreAudit  = fixtureDir + "core-vpc/purpose/golden_audit.json"
	coreDoc    = fixtureDir + "core-vpc/purpose/golden_documentation.json"
	tgwAudit   = fixtureDir + "shared-tgw/purpose/golden_audit.json"
	tgwDoc     = fixtureDir + "shared-tgw/purpose/golden_documentation.json"
	s3Audit    = fixtureDir + "s3-unverified/purpose/golden_audit.json"
	s3Doc      = fixtureDir + "s3-unverified/purpose/golden_documentation.json"
)

var allFixtures = []string{coreAudit, coreDoc, tgwAudit, tgwDoc, s3Audit, s3Doc}

var fixedTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type loaded struct {
	doc   *document.Document
	g     *graph.Graph
	model *topology.Topology
}

func load(t *testing.T, rel string) loaded {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing %s: %v", rel, err)
	}
	return index(t, doc)
}

func index(t *testing.T, doc *document.Document) loaded {
	t.Helper()
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	m, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building topology: %v", err)
	}
	return loaded{doc, g, m}
}

// synthetic builds a document of AWS resources in one account and
// region, for what no golden document covers.
func synthetic(t *testing.T, conns []document.Connection, groups []document.Group, resources ...document.Resource) loaded {
	t.Helper()
	for i := range resources {
		p := &resources[i].Provider
		p.Name = ProviderName
		if p.Account == "" {
			p.Account = "123456789012"
		}
		if p.Region == "" {
			p.Region = "eu-west-1"
		}
	}
	return index(t, &document.Document{Topology: document.Topology{Resources: resources, Connections: conns, Groups: groups}})
}

func (l loaded) report() ReportModel {
	return BuildReportModel(l.g, l.doc.Metadata, "deadbeef")
}

func (l loaded) markdown(t *testing.T, at time.Time, xlsx string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewReportRenderer(l.report(), at, xlsx).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

func (l loaded) drawio(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewTopologyRenderer(l.model, l.g, l.doc.Metadata, fixedTime).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

type cell struct {
	ID     string `xml:"id,attr"`
	Value  string `xml:"value,attr"`
	Style  string `xml:"style,attr"`
	Parent string `xml:"parent,attr"`
	Source string `xml:"source,attr"`
	Target string `xml:"target,attr"`
	Edge   string `xml:"edge,attr"`
	Geo    struct {
		X int `xml:"x,attr"`
		Y int `xml:"y,attr"`
		W int `xml:"width,attr"`
		H int `xml:"height,attr"`
	} `xml:"mxGeometry"`
}

func cells(t *testing.T, out string) []cell {
	t.Helper()
	var f struct {
		Cells []cell `xml:"diagram>mxGraphModel>root>mxCell"`
	}
	if err := xml.Unmarshal([]byte(out), &f); err != nil {
		t.Fatalf("output is not well-formed XML: %v", err)
	}
	return f.Cells
}

func TestApplies(t *testing.T) {
	for _, rel := range allFixtures {
		if !Applies(load(t, rel).g) {
			t.Errorf("%s: Applies = false", rel)
		}
	}
	for _, rel := range []string{
		"valid/mixed-provider.json", "valid/no-provider.json",
		"osiris/hyperscalers/azure/hub-spoke/hub/purpose/golden_audit.json",
	} {
		if Applies(load(t, rel).g) {
			t.Errorf("%s: Applies = true", rel)
		}
	}
	if Applies(index(t, &document.Document{}).g) {
		t.Error("Applies fired on an empty document")
	}
}

// TestEveryResourceIsDrawnAndListedOnce is the completeness contract on
// every golden document: one cell per resource, every connection drawn
// or shown by nesting, and the report listing each resource,
// connection, group and membership exactly once.
func TestEveryResourceIsDrawnAndListedOnce(t *testing.T) {
	for _, rel := range allFixtures {
		t.Run(rel, func(t *testing.T) {
			l := load(t, rel)
			drawn, edges := map[string]int{}, 0
			for _, c := range cells(t, l.drawio(t)) {
				drawn[c.ID]++
				if c.Edge == "1" {
					edges++
				}
			}
			s := buildScene(l.model, l.g, decodeCatalog(l.doc.Metadata))
			nested := 0
			for _, e := range l.model.Edges {
				if (e.Type == "contains" || e.Type == "network") && s.nested(e) {
					nested++
				}
			}
			for _, n := range l.model.Nodes {
				if drawn[s.cellOf[n.ID]] != 1 {
					t.Errorf("%s drawn %d times", n.Label, drawn[s.cellOf[n.ID]])
				}
			}
			if edges+nested != len(l.model.Edges) {
				t.Errorf("%d lines + %d nested != %d connections", edges, nested, len(l.model.Edges))
			}

			m := l.report()
			rows := len(m.Other.Rows)
			for _, c := range m.Categories {
				rows += len(c.Rows)
			}
			members := 0
			for _, grp := range l.doc.Topology.Groups {
				members += len(grp.Members)
			}
			for what, v := range map[string][2]int{
				"category rows": {rows, len(l.g.ResourceIDs)},
				"all resources": {len(m.All.Rows), len(l.g.ResourceIDs)},
				"connections":   {len(m.Connections.Rows), len(l.g.ConnectionIDs)},
				"groups":        {len(m.Groups.Rows), len(l.g.GroupIDs)},
				"memberships":   {len(m.Members.Rows), members},
			} {
				if v[0] != v[1] {
					t.Errorf("%s = %d, want %d", what, v[0], v[1])
				}
			}
			for _, tb := range m.tables() {
				for _, row := range tb.Rows {
					if len(row) != len(tb.Header) {
						t.Errorf("%s: row has %d cells, header %d", tb.Title, len(row), len(tb.Header))
					}
				}
			}
		})
	}
}

// TestPlacementIsTheSameAtBothPurposes: a documentation export withholds
// every property, and its connections and groups must still place each
// resource where the audit export's identifiers do.
func TestPlacementIsTheSameAtBothPurposes(t *testing.T) {
	want := map[string]string{
		"TEST-VM01": "TEST-SUBNET-EXPLICIT", "TEST-ENI-ATTACHED": "TEST-SUBNET-EXPLICIT",
		"TEST-ENI-DETACHED": "TEST-SUBNET-MAIN", "TEST-RTB-MAIN": "TEST-VPC", "TEST-RTB-EXPLICIT": "TEST-VPC",
		"TEST-SUBNET-EXPLICIT": "TEST-VPC", "TEST-SUBNET-MAIN": "TEST-VPC", "TEST-VPC": "Region eu-west-1",
	}
	for _, rel := range []string{coreAudit, coreDoc} {
		l := load(t, rel)
		s := buildScene(l.model, l.g, decodeCatalog(l.doc.Metadata))
		for _, n := range l.model.Nodes {
			got, _, _ := strings.Cut(s.holder[n.ID].title, "<br>")
			if got != want[n.Label] {
				t.Errorf("%s: %s sits in %q, want %q", rel, n.Label, got, want[n.Label])
			}
		}
	}
}

// TestIdentifiersResolveOnlyInTheirOwnAccountAndRegion: the same VPC
// identifier in another region or account is another VPC.
func TestIdentifiersResolveOnlyInTheirOwnAccountAndRegion(t *testing.T) {
	l := synthetic(t, nil, nil,
		document.Resource{ID: "v", Type: "network.vpc", Name: "TEST-VPC", Provider: document.Provider{NativeID: "vpc-1"}},
		document.Resource{ID: "a", Type: "network.security.group", Name: "here", Properties: []byte(`{"vpc_id":"vpc-1"}`)},
		document.Resource{ID: "b", Type: "network.security.group", Name: "region", Properties: []byte(`{"vpc_id":"vpc-1"}`),
			Provider: document.Provider{Region: "eu-central-1"}},
		document.Resource{ID: "c", Type: "network.security.group", Name: "account", Properties: []byte(`{"vpc_id":"vpc-1"}`),
			Provider: document.Provider{Account: "111122223333"}},
	)
	s := buildScene(l.model, l.g, catalog{})
	if s.holder["a"] != s.boxOf["v"] {
		t.Error("a security group of the VPC is not inside it")
	}
	if s.holder["b"] == s.boxOf["v"] || s.holder["c"] == s.boxOf["v"] {
		t.Error("an identifier resolved across regions or accounts")
	}
}

// TestAmbiguousPlacementStaysOutside: a resource whose connections name
// two subnets is inside neither, and both lines are drawn.
func TestAmbiguousPlacementStaysOutside(t *testing.T) {
	l := synthetic(t, []document.Connection{
		{ID: "1", Type: "network", Source: "e", Target: "s1"}, {ID: "2", Type: "network", Source: "e", Target: "s2"},
	}, nil,
		document.Resource{ID: "e", Type: "network.interface", Name: "TEST-ENI"},
		document.Resource{ID: "s1", Type: "network.subnet", Name: "TEST-S1"},
		document.Resource{ID: "s2", Type: "network.subnet", Name: "TEST-S2"})
	s := buildScene(l.model, l.g, catalog{})
	if b := s.holder["e"]; b == s.boxOf["s1"] || b == s.boxOf["s2"] {
		t.Error("an interface connected to two subnets was placed in one")
	}
	if n := strings.Count(l.drawio(t), `edge="1"`); n != 2 {
		t.Errorf("lines = %d, want 2", n)
	}
}

// TestUnresolvedEndpointIsDrawn: a connection to nothing keeps its line.
func TestUnresolvedEndpointIsDrawn(t *testing.T) {
	l := synthetic(t, []document.Connection{{ID: "1", Type: "network", Source: "a", Target: "missing"}}, nil,
		document.Resource{ID: "a", Type: "compute.vm", Name: "TEST-VM"})
	out := l.drawio(t)
	if !strings.Contains(out, "(unresolved)") || strings.Count(out, `edge="1"`) != 1 {
		t.Error("the unresolved endpoint or its line is missing")
	}
}

// TestTransitGatewayPage: a shared gateway sits in its owner's account,
// named only where the catalog names it, and an unread one is marked.
func TestTransitGatewayPage(t *testing.T) {
	l := load(t, tgwAudit)
	byID, label := map[string]cell{}, map[string]int{}
	for _, c := range cells(t, l.drawio(t)) {
		byID[c.ID] = c
		if c.Edge == "1" {
			label[c.Value]++
		}
	}
	if label["TGW attachment"] != 2 || label["VPC attachment"] != 2 {
		t.Errorf("lines = %v", label)
	}
	account := func(prefix string) string {
		for _, c := range byID {
			if strings.HasPrefix(c.Value, prefix) {
				return byID[byID[c.Parent].Parent].Value
			}
		}
		return ""
	}
	for prefix, want := range map[string]string{
		"TEST-TGW-SHARED":                     "AWS account TEST-NETWORK (111122223333)<br>referenced only",
		"tgw-00000000000000002<br>(cross-acc": "AWS account 444455556666<br>referenced only",
		"TEST-VPC-SPOKE":                      "AWS account TEST-PARTICIPANT (123456789012)",
	} {
		if got := account(prefix); got != want {
			t.Errorf("%s is in %q, want %q", prefix, got, want)
		}
	}
}

func TestEdgeLabels(t *testing.T) {
	out := load(t, coreAudit).drawio(t)
	for _, want := range []string{"ENI attachment (device 0)", "route table association (main)", "route table association (explicit)"} {
		if !strings.Contains(out, `value="`+want+`"`) {
			t.Errorf("missing edge label %q", want)
		}
	}
	for _, e := range load(t, coreDoc).model.Edges {
		if e.Type == "osiris.aws.routetable.association" && !strings.Contains(load(t, coreDoc).drawio(t), `value="route table association"`) {
			t.Error("without the property the association kind must not be invented")
		}
	}
}

// TestUnconfirmedRelationshipKeepsItsLiteralType and follows the
// connection's own direction.
func TestUnconfirmedRelationshipKeepsItsLiteralType(t *testing.T) {
	l := synthetic(t, []document.Connection{{ID: "1", Type: "osiris.aws.future", Source: "a", Target: "b", Direction: "reverse"}}, nil,
		document.Resource{ID: "a", Type: "compute.vm"}, document.Resource{ID: "b", Type: "osiris.aws.future.kind"})
	out := l.drawio(t)
	if !strings.Contains(out, `value="osiris.aws.future" style="rounded=0;html=1;startArrow=classic;endArrow=none;`) {
		t.Error("an unconfirmed relationship must keep its literal type and direction")
	}
	if !strings.Contains(out, "[osiris.aws.future.kind]") {
		t.Error("a type with no stencil must show its literal type")
	}
	if m := l.report(); len(m.Other.Rows) != 1 || m.Other.Rows[0][0] != "osiris.aws.future.kind" {
		t.Errorf("Other = %v", m.Other.Rows)
	}
}

func TestIconForNativeTypeAndLoadBalancerKind(t *testing.T) {
	for _, tc := range []struct {
		r    document.Resource
		want string
	}{
		{document.Resource{Type: "application.database", Provider: document.Provider{Type: "AWS::RDS::DBInstance"}}, "rds"},
		{document.Resource{Type: "application.database", Provider: document.Provider{Type: "AWS::DynamoDB::Table"}}, "dynamodb"},
		{document.Resource{Type: "network.loadbalancer", Properties: []byte(`{"type":"application"}`)}, "application_load_balancer"},
		{document.Resource{Type: "network.loadbalancer"}, "elastic_load_balancing"},
		{document.Resource{Type: "network.security.group"}, ""},
	} {
		if got, _ := iconFor(&tc.r); got.name != tc.want {
			t.Errorf("%s %s: icon %q, want %q", tc.r.Type, tc.r.Provider.Type, got.name, tc.want)
		}
	}
}

// TestNothingOverlapsOrLeavesThePage checks the geometry of every golden
// document: siblings never overlap, children stay inside their parent.
func TestNothingOverlapsOrLeavesThePage(t *testing.T) {
	for _, rel := range allFixtures {
		l := load(t, rel)
		page := ChooseTopologyPage(l.model, l.g, l.doc.Metadata)
		all := cells(t, l.drawio(t))
		byID, kids := map[string]cell{}, map[string][]cell{}
		for _, c := range all {
			byID[c.ID] = c
			if c.Edge == "" && c.Geo.W > 0 {
				kids[c.Parent] = append(kids[c.Parent], c)
			}
		}
		for parent, list := range kids {
			w, h := page.Width, page.Height
			if parent != "1" {
				w, h = byID[parent].Geo.W, byID[parent].Geo.H
			}
			for i, a := range list {
				if a.Geo.X < 0 || a.Geo.Y < 0 || a.Geo.X+a.Geo.W > w || a.Geo.Y+a.Geo.H > h {
					t.Errorf("%s: %s leaves its parent %s", rel, a.ID, parent)
				}
				for _, b := range list[i+1:] {
					if a.Geo.X < b.Geo.X+b.Geo.W && b.Geo.X < a.Geo.X+a.Geo.W && a.Geo.Y < b.Geo.Y+b.Geo.H && b.Geo.Y < a.Geo.Y+a.Geo.H {
						t.Errorf("%s: %s overlaps %s", rel, a.ID, b.ID)
					}
				}
			}
		}
	}
}

func TestLargeSceneGetsAPageThatHoldsIt(t *testing.T) {
	var rs []document.Resource
	for i := 0; i < 900; i++ {
		rs = append(rs, document.Resource{ID: "vm" + string(rune('a'+i%26)) + strings.Repeat("x", i/26), Type: "compute.vm"})
	}
	l := synthetic(t, nil, nil, rs...)
	page := ChooseTopologyPage(l.model, l.g, l.doc.Metadata)
	for _, c := range cells(t, l.drawio(t)) {
		if c.Parent == "1" && c.Edge == "" && (c.Geo.X+c.Geo.W > page.Width || c.Geo.Y+c.Geo.H > page.Height) {
			t.Errorf("%s leaves the %s page", c.ID, page.Format)
		}
	}
}

func TestReportContent(t *testing.T) {
	for rel, wants := range map[string][]string{
		coreAudit: {
			"# OSIRIS JSON Amazon AWS report for TEST\\-ACCOUNT\n", "## VPCs", "## Routes",
			"| TEST\\-RTB\\-MAIN | rtb\\-00000000000000001 | 192\\.0\\.2\\.0\\/24 | gateway\\_id\\=local | active |",
			"t3\\.micro", "\\[REDACTED\\]", "| Core collection complete | true |",
		},
		coreDoc:  {"None in this document.", "withholds at this document's purpose"},
		tgwAudit: {"| 111122223333 | TEST\\-NETWORK | reference\\_only | o\\-testorg0001 | 444455556666 | 1 |", "cross\\-account"},
		s3Audit:  {"| \\(unverified\\) | \\(unverified\\) | \\(unverified\\) |", "| Enabled | aws\\:kms | true |"},
	} {
		out := load(t, rel).markdown(t, fixedTime, "")
		for _, w := range wants {
			if !strings.Contains(out, w) {
				t.Errorf("%s: report missing %q", rel, w)
			}
		}
		if strings.Contains(out, "osiris.aws.sdk") || strings.Contains(out, "AmiLaunchIndex") {
			t.Errorf("%s: the raw SDK body must not reach the report", rel)
		}
	}
	// A setting the OSIRIS JSON Producer read is never shown as
	// unverified.
	if got := cellValue(map[string]json.RawMessage{"versioning": json.RawMessage(`"Enabled"`),
		"unverified_settings": json.RawMessage(`["versioning"]`)}, column{"", "versioning", "versioning"}); got != "Enabled" {
		t.Errorf("cellValue = %q", got)
	}
}

// TestLongTablesMoveOnlyToACompanionThatExists: without a companion
// file every row stays in the Markdown.
func TestLongTablesMoveOnlyToACompanionThatExists(t *testing.T) {
	var rs []document.Resource
	for i := 0; i <= xlsxRowThreshold; i++ {
		rs = append(rs, document.Resource{ID: "vm" + strings.Repeat("x", i), Type: "compute.vm", Name: "TEST-VM"})
	}
	l := synthetic(t, nil, nil, rs...)
	if !l.report().NeedsXLSXCompanion() {
		t.Fatal("expected the companion to be needed")
	}
	if n := strings.Count(l.markdown(t, fixedTime, ""), "| TEST\\-VM |"); n != xlsxRowThreshold+1 {
		t.Errorf("without a companion %d rows are listed, want all %d", n, xlsxRowThreshold+1)
	}
	out := l.markdown(t, fixedTime, "aws`.xlsx")
	if strings.Contains(out, "| TEST\\-VM |") || !strings.Contains(out, "51 rows: the complete table is in `aws.xlsx`.") {
		t.Error("with a companion the long table must move to it")
	}
	var buf bytes.Buffer
	if err := NewXLSXRenderer(l.report()).Render(context.Background(), &buf); err != nil || !bytes.HasPrefix(buf.Bytes(), []byte("PK")) {
		t.Errorf("workbook: err %v, %d bytes", err, buf.Len())
	}
}

func TestInjectionSafety(t *testing.T) {
	const bad = `<script>x</script> | a"b`
	l := synthetic(t, nil, nil, document.Resource{ID: "a", Type: "network.vpc", Name: bad,
		Properties: []byte(`{"cidr_block":"<img src=x>"}`), Provider: document.Provider{Account: "<b>", Region: "<i>"}},
		document.Resource{ID: "b", Type: "compute.vm", Name: bad, Properties: []byte(`{"private_ip":"<u>"}`)})
	for _, c := range cells(t, l.drawio(t)) {
		for _, tag := range []string{"<script", "<img", "<b><", "<i>", "<u>"} {
			if strings.Contains(c.Value, tag) && c.ID != "title" {
				t.Errorf("cell %s carries live markup %q", c.ID, tag)
			}
		}
	}
	if out := l.markdown(t, fixedTime, ""); strings.Contains(out, "<script") || strings.Contains(out, "</script> | a") {
		t.Error("report carries an unescaped document string")
	}
}

func TestMalformedMetadataIsTolerated(t *testing.T) {
	l := load(t, coreAudit)
	md := l.doc.Metadata
	md.Extra = map[string]json.RawMessage{"osiris.aws": []byte(`[]`), "coverage": []byte(`1`)}
	m := BuildReportModel(l.g, md, "")
	if m.CoreComplete != absent || len(m.ExportedAccounts) != 0 || len(m.Accounts.Rows) != 1 {
		t.Errorf("model = %q %v %v", m.CoreComplete, m.ExportedAccounts, m.Accounts.Rows)
	}
}

type failWriter struct{}

var errWrite = errors.New("write failed")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestRenderersAreDeterministicCancellableAndReportWriteErrors(t *testing.T) {
	l := load(t, coreAudit)
	drawio1, drawio2 := l.drawio(t), l.drawio(t)
	md1, md2 := l.markdown(t, fixedTime, ""), l.markdown(t, fixedTime, "")
	if drawio1 != drawio2 || md1 != md2 {
		t.Error("two renders differ")
	}
	if strings.Contains(l.markdown(t, time.Time{}, ""), "Report generated") {
		t.Error("a zero artifact time must not be stamped")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	top := NewTopologyRenderer(l.model, l.g, l.doc.Metadata, fixedTime)
	rep := NewReportRenderer(l.report(), fixedTime, "")
	if !errors.Is(top.Render(ctx, &bytes.Buffer{}), context.Canceled) ||
		!errors.Is(rep.Render(ctx, &bytes.Buffer{}), context.Canceled) ||
		!errors.Is(NewXLSXRenderer(l.report()).Render(ctx, &bytes.Buffer{}), context.Canceled) {
		t.Error("cancellation did not propagate")
	}
	if !errors.Is(top.Render(context.Background(), failWriter{}), errWrite) ||
		!errors.Is(rep.Render(context.Background(), failWriter{}), errWrite) {
		t.Error("a write error did not propagate")
	}
}

// TestTypeTableIsConsistent: no duplicate type, label or sheet name.
func TestTypeTableIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, info := range typeTable {
		if seen[info.typ] || seen[info.label] || len(info.label) > 31 {
			t.Errorf("duplicate or too long: %q %q", info.typ, info.label)
		}
		seen[info.typ], seen[info.label] = true, true
	}
}

// TestSideColumnCountsTowardThePage: the referenced account's column is
// part of the extent the page is chosen from.
func TestSideColumnCountsTowardThePage(t *testing.T) {
	root := &box{}
	root.add(&box{id: "a", title: strings.Repeat("x", 100)})
	root.add(&box{id: "b", title: strings.Repeat("x", 60), side: true})
	w, _ := root.place(1600, 0, 0)
	b := root.kids[1]
	if b.x < root.kids[0].w || w != b.x+b.w {
		t.Errorf("extent %d, side column at %d..%d", w, b.x, b.x+b.w)
	}
}
