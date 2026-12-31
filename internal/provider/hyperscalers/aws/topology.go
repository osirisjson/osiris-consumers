// This file renders the AWS topology as draw.io (mxGraph) XML from the
// placed scene (layout.go): a title with the generic model's own
// counts, the containers and icons, one line per connection that
// nesting does not already show, and a metadata footer. Cell
// identifiers and geometry come from the model's sorted order, so the
// same document yields the same bytes.
package aws

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/topology"
)

// PageInfo is the chosen page size, in mxGraph user units. Format is an
// ISO 216 name ("A3".."A0"), always landscape, or "custom".
type PageInfo struct {
	Format        string
	Width, Height int
}

// isoLandscape is A3..A0 at draw.io's 100-DPI convention.
var isoLandscape = []PageInfo{
	{"A3", 1654, 1169}, {"A2", 2336, 1654}, {"A1", 3300, 2336}, {"A0", 4681, 3300},
}

const (
	pageMargin = 20
	headerH    = 80
	footerBand = 60
	footerH    = 30
)

// TopologyRenderer renders the AWS topology page.
// The zero value is not usable; construct one with NewTopologyRenderer.
type TopologyRenderer struct {
	model    *topology.Topology
	graph    *graph.Graph
	metadata document.Metadata
	scope    scope
	scene    *scene
	page     PageInfo
}

// NewTopologyRenderer returns a renderer for model and the graph it was
// built from. artifactTime is accepted for consistency with the other
// renderers; this page shows the document's own timestamp only.
func NewTopologyRenderer(model *topology.Topology, g *graph.Graph, md document.Metadata, _ time.Time) *TopologyRenderer {
	s := buildScene(model, g, decodeCatalog(md))
	return &TopologyRenderer{
		model: model, graph: g, metadata: md, scope: decodeScope(md), scene: s, page: choosePage(s.root),
	}
}

// ChooseTopologyPage returns the page a TopologyRenderer for the same
// document uses.
func ChooseTopologyPage(model *topology.Topology, g *graph.Graph, md document.Metadata) PageInfo {
	return choosePage(buildScene(model, g, decodeCatalog(md)).root)
}

// choosePage lays root out for each ISO page in turn and returns the
// first one the content fits, else a page sized to the content as laid
// out for A0.
func choosePage(root *box) PageInfo {
	var w, h int
	for _, p := range isoLandscape {
		w, h = root.place(p.Width-2*pageMargin, pageMargin, headerH)
		if w+2*pageMargin <= p.Width && h+headerH+footerBand <= p.Height {
			return p
		}
	}
	up := func(v int) int { return (v + 9) / 10 * 10 }
	return PageInfo{"custom", up(max(w+2*pageMargin, isoLandscape[0].Width)), up(h + headerH + footerBand)}
}

// Render writes the draw.io XML to w.
func (r *TopologyRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &printer{w: cw}
	p.raw(`<mxfile host="osirisjson-consumer https://osirisjson.org/docs/consumers/getting-started/">` + "\n")
	p.raw(`  <diagram id="osirisjson-aws-topology" name="OSIRIS JSON Amazon AWS topology">` + "\n")
	p.raw(fmt.Sprintf(
		`    <mxGraphModel dx="800" dy="600" grid="1" gridSize="10" guides="1" tooltips="1" connect="0" arrows="1" fold="1" page="1" pageScale="1" pageWidth="%d" pageHeight="%d" math="0" shadow="0">`+"\n",
		r.page.Width, r.page.Height))
	p.raw("      <root>\n        <mxCell id=\"0\" />\n        <mxCell id=\"1\" parent=\"0\" />\n")
	p.cell("logo", "1", drawio.LogoStyle, "", pageMargin, pageMargin, drawio.LogoIntrinsicW, drawio.LogoIntrinsicH)
	c := r.model.Counts()
	p.cell("title", "1", titleStyle, drawio.Attr("<b>"+escapeHTML(r.scope.Name)+"</b><div>"+
		fmt.Sprintf("%d nodes, %d edges, %d groups", c.Nodes, c.Edges, c.Groups)+"</div>"),
		r.page.Width-pageMargin-480, pageMargin, 480, 40)
	r.footer(p)

	n := 0
	var emit func(b *box, id string) error
	emit = func(b *box, id string) error {
		for _, ic := range b.icons {
			p.cell(ic.id, id, ic.style, ic.value, ic.x, ic.y, ic.w, ic.h)
			if n++; n%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
		}
		for _, k := range b.kids {
			p.cell(k.id, id, k.style, drawio.Attr(k.title), k.x, k.y, k.w, k.h)
			if err := emit(k, k.id); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	if err := emit(r.scene.root, "1"); err != nil {
		return err
	}
	for i, e := range r.model.Edges {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if (e.Type == "contains" || e.Type == "network") && r.scene.nested(e) {
			continue
		}
		style, label := r.edge(e)
		p.edge("e"+strconv.Itoa(i), r.scene.cellOf[e.Source], r.scene.cellOf[e.Target], style, drawio.Attr(label))
	}
	p.raw("      </root>\n    </mxGraphModel>\n  </diagram>\n</mxfile>\n")
	return cw.Err()
}

// edgeClass is one confirmed relationship's label and line.
type edgeClass struct{ label, style string }

// Line families. An association records that one resource references
// another; no line asserts that traffic flows.
const (
	lineAttach = "strokeColor=#8C4FFF;strokeWidth=1.5;"
	lineAssoc  = "strokeColor=#7F7F7F;strokeWidth=1.2;dashed=1;dashPattern=1 3;"
	lineSec    = "strokeColor=#DD344C;strokeWidth=1.2;dashed=1;dashPattern=6 4;"
	linePeer   = "strokeColor=#FF3399;strokeWidth=2;dashed=1;"
	linePlain  = "strokeColor=#999999;strokeWidth=1;"
)

// edgeTypes classifies a connection by its own type alone.
var edgeTypes = map[string]edgeClass{
	"osiris.aws.eni.attachment":         {"ENI attachment", "strokeColor=#ED7100;strokeWidth=1.5;"},
	"osiris.aws.routetable.association": {"route table association", lineAssoc},
}

// networkEdges classifies the OSIRIS JSON Producer's "network"
// connections by source and target type. Any other pair keeps the
// literal type.
var networkEdges = map[[2]string]edgeClass{
	{"osiris.aws.transitgateway.attachment", "osiris.aws.transitgateway"}: {"TGW attachment", lineAttach},
	{"osiris.aws.transitgateway.attachment", "network.vpc"}:               {"VPC attachment", lineAttach},
	{"network.vpc", "network.vpc"}:                                        {"VPC peering", linePeer},
	{"network.interface", "network.subnet"}:                               {"subnet attachment", lineAttach},
	{"osiris.aws.gateway.internet", "network.vpc"}:                        {"gateway attachment", lineAttach},
	{"osiris.aws.gateway.vpn", "network.vpc"}:                             {"gateway attachment", lineAttach},
	{"osiris.aws.gateway.nat", "osiris.aws.elasticip"}:                    {"elastic IP", lineAssoc},
	{"osiris.aws.nacl", "network.subnet"}:                                 {"NACL association", lineSec},
	{"network.security.group", "network.interface"}:                       {"security group", lineSec},
	{"network.security.group", "network.security.group"}:                  {"security group reference", lineSec},
	{"osiris.aws.vpc.endpoint", "network.security.group"}:                 {"security group", lineSec},
	{"osiris.aws.vpc.endpoint", "osiris.aws.routetable"}:                  {"route table association", lineAssoc},
	{"osiris.aws.dhcpoptions", "network.vpc"}:                             {"DHCP options", lineAssoc},
	{"osiris.aws.vpn.connection", "osiris.aws.gateway.vpn"}:               {"VPN", lineAttach},
	{"osiris.aws.vpn.connection", "osiris.aws.gateway.customer"}:          {"VPN", lineAttach},
	{"network.loadbalancer", "osiris.aws.targetgroup"}:                    {"target group", lineAssoc},
}

// edge returns e's style and HTML label. Arrowheads follow the
// connection's own direction field only.
func (r *TopologyRenderer) edge(e topology.Edge) (style, label string) {
	typeOf := func(id string) string {
		if res := r.graph.Resources[id]; res != nil {
			return res.Type
		}
		return ""
	}
	c, ok := edgeTypes[e.Type]
	if !ok && e.Type == "network" {
		c, ok = networkEdges[[2]string{typeOf(e.Source), typeOf(e.Target)}]
	}
	if !ok {
		c = edgeClass{e.Label, linePlain}
	}
	label = escapeHTML(c.label)
	if conn := r.graph.Connections[e.ID]; conn != nil {
		props := properties(conn.Properties)
		switch e.Type {
		case "osiris.aws.routetable.association":
			if v, ok := property(props, "association"); ok {
				label += " (" + escapeHTML(v) + ")"
			}
		case "osiris.aws.eni.attachment":
			if v, ok := property(props, "device_index"); ok {
				label += " (device " + escapeHTML(v) + ")"
			}
		}
	}
	start, end := "none", "none"
	switch e.Direction {
	case "forward":
		end = "classic"
	case "reverse":
		start = "classic"
	case "bidirectional":
		start, end = "classic", "classic"
	}
	return "rounded=0;html=1;startArrow=" + start + ";endArrow=" + end +
		";fontSize=8;fontColor=#545B64;labelBackgroundColor=#ffffff;" + c.style, label
}

// footer writes the snapshot-metadata band.
func (r *TopologyRenderer) footer(p *printer) {
	version := absent
	if r.metadata.Generator != nil {
		version = stringOrAbsent(r.metadata.Generator.Version)
	}
	y := r.page.Height - footerBand + 15
	cell := func(id, head, value string, x, w int) {
		p.cell(id, "1", footerStyle, drawio.Attr("<b>"+head+"</b><br>"+escapeHTML(value)), x, y, w, footerH)
	}
	right := r.page.Width - pageMargin
	cell("footer-osirisjson", "OSIRIS JSON", "This topology was created with OSIRIS JSON. Read more on https://osirisjson.org", pageMargin, 649)
	cell("footer-timestamp", "Snapshot created on", stringOrAbsent(r.metadata.Timestamp), right-591, 156)
	cell("footer-scope", "Snapshot scope", stringOrAbsent(r.scope.Purpose), right-395, 116)
	cell("footer-generator", "OSIRIS JSON for Amazon AWS", version, right-239, 239)
}

const (
	titleStyle  = "text;html=1;align=right;verticalAlign=top;whiteSpace=wrap;strokeColor=none;fillColor=none;"
	footerStyle = "text;html=1;whiteSpace=wrap;strokeColor=none;fillColor=none;verticalAlign=middle;rounded=0;align=left;"
)

type printer struct{ w *render.CheckedWriter }

func (p *printer) raw(s string) { _, _ = p.w.WriteString(s) }

func (p *printer) cell(id, parent, style, value string, x, y, w, h int) {
	p.raw(fmt.Sprintf("        <mxCell id=\"%s\" value=\"%s\" style=\"%s\" vertex=\"1\" parent=\"%s\">\n"+
		"          <mxGeometry x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" as=\"geometry\" />\n        </mxCell>\n",
		drawio.Attr(id), value, style, drawio.Attr(parent), x, y, w, h))
}

func (p *printer) edge(id, source, target, style, value string) {
	p.raw(fmt.Sprintf("        <mxCell id=\"%s\" value=\"%s\" style=\"%s\" edge=\"1\" parent=\"1\" source=\"%s\" target=\"%s\">\n"+
		"          <mxGeometry relative=\"1\" as=\"geometry\" />\n        </mxCell>\n",
		drawio.Attr(id), value, style, drawio.Attr(source), drawio.Attr(target)))
}
