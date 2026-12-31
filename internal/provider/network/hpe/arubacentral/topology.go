// This file renders the Aruba Central topology overview page: a
// provenance badge, a snapshot-metadata footer band, one icon node for
// each network.gateway, network.switch, and
// osiris.hpe.arubacentral.accesspoint resource, and a curved edge for
// each connection whose endpoints are, or are owned by, one of those
// three visible types: a neighbor link the document reports between two
// ports is drawn between the port's owning devices, labeled with the
// port names (ownership read from the document, see owner.go).
// It deliberately does not reuse internal/render/drawio swimlane
// layout: that engine nests the group forest as containers, which this
// design replaces with a flat icon grid plus a metadata footer.
//
// Sharing only the lower-level escaping (drawio.Attr) and
// the checked writer keeps the generic renderer's tested layout
// untouched.
//
// This is a self-contained alternate renderer for the whole document,
// selected by Applies (auto-detect, no provider flag, no first-
// resource inference) not a per-node style hook layered onto the
// generic renderer.
//
// Layout: nodes are placed in three fixed columns, left to right:
// network.gateway, network.switch, osiris.hpe.arubacentral.accesspoint,
// each stacked vertically in the model's own sorted order this
// replicate the official HPE Arubacentral web topology composition.
//
// Page size climbs the ISO 216 landscape series from A4 through A0
// (see page.go), then falls back to a custom landscape page above A0;
// content is never scaled or dropped to fit.
package arubacentral

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/topology"
)

// vsxConnectionType is the connection type the document uses to assert
// a VSX pairing between two switches.
const vsxConnectionType = "osiris.hpe.arubacentral.vsx"

// visibleTopologyTypes is every resource type this page draws a node
// for. Everything else (ports, radios, WLANs, tunnel endpoints,
// clients, and any type this package does not recognize) is left off
// this page by design: it stays fully represented in the
// generic topology model, this is a curated device-level view of it.
var visibleTopologyTypes = map[string]bool{
	"network.gateway":                     true,
	"network.switch":                      true,
	"osiris.hpe.arubacentral.accesspoint": true,
}

// acColumnOrder is the fixed left-to-right column order: gateway, then
// switch, then access point.
var acColumnOrder = []string{
	"network.gateway",
	"network.switch",
	"osiris.hpe.arubacentral.accesspoint",
}

// StackedSwitches returns the resource identifiers that participate in
// at least one vsxConnectionType connection or are members of an
// osiris.hpe.arubacentral.stack group: the document's own assertion of
// switch stacking, never an inferred structural guess.
func StackedSwitches(g *graph.Graph) map[string]bool {
	stacked := make(map[string]bool)
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != stackGroupType {
			continue
		}
		for _, m := range grp.Members {
			stacked[m] = true
		}
	}
	for _, e := range g.Edges {
		if e.Type != vsxConnectionType {
			continue
		}
		if e.Source != "" {
			stacked[e.Source] = true
		}
		if e.Target != "" {
			stacked[e.Target] = true
		}
	}
	return stacked
}

// TopologyRenderer renders the Aruba Central topology overview page.
// The zero value is not usable; construct one with NewTopologyRenderer.
type TopologyRenderer struct {
	model    *topology.Topology
	stacked  map[string]bool
	owners   ownerIndex
	g        *graph.Graph
	scope    scopeFields
	metadata document.Metadata
	artifact time.Time
}

// NewTopologyRenderer returns a renderer for model. g supplies the VSX
// stacking assertion (StackedSwitches); md supplies the footer's
// snapshot metadata. artifactTime is stamped into the title the same
// way the generic renderer treats it: the zero time omits the
// generated line.
func NewTopologyRenderer(model *topology.Topology, g *graph.Graph, md document.Metadata, artifactTime time.Time) *TopologyRenderer {
	return &TopologyRenderer{
		model:    model,
		stacked:  StackedSwitches(g),
		owners:   buildOwnerIndex(g),
		g:        g,
		scope:    decodeScope(md.Scope),
		metadata: md,
		artifact: artifactTime.UTC(),
	}
}

// Layout geometry, in mxGraph user units.
const (
	acPageMargin = 40
	acHeaderH    = 80   // space reserved above the device columns for the logo row
	acColGap     = 320  // horizontal spacing between the 3 device columns
	acRowGap     = 100  // vertical spacing between stacked nodes in a column
	acFooterGap  = 40   // gap between the last content row and the footer band
	acFooterRefW = 1654 // width the footer offsets below were tuned against; scaled to whatever page is actually chosen

	acLogoX, acLogoY = 20, 20

	acNodeSize = 40
	acFooterH  = 30
)

// acPlacedNode is one visible-type node at its deterministic column
// position.
type acPlacedNode struct {
	node topology.Node
	x, y int
}

// placeByColumn lays out visible in the fixed column order
// (acColumnOrder), each column stacked vertically in the model own
// sorted order (topology.Build sorts Nodes by ID), so placement stays
// deterministic. contentW/contentH is the bounding box these nodes
// need, before the footer band is added below it.
func placeByColumn(visible []topology.Node) (placed []acPlacedNode, contentW, contentH int) {
	colOf := make(map[string]int, len(acColumnOrder))
	for i, t := range acColumnOrder {
		colOf[t] = i
	}
	rows := make([]int, len(acColumnOrder))
	for _, n := range visible {
		c := colOf[n.Type]
		row := rows[c]
		rows[c]++
		placed = append(placed, acPlacedNode{
			node: n,
			x:    acPageMargin + c*acColGap,
			y:    acHeaderH + row*(acNodeSize+acRowGap),
		})
	}
	maxRows := 0
	for _, rc := range rows {
		if rc > maxRows {
			maxRows = rc
		}
	}
	contentW = acPageMargin + (len(acColumnOrder)-1)*acColGap + acNodeSize + acPageMargin
	contentH = acHeaderH
	if maxRows > 0 {
		contentH += maxRows*acNodeSize + (maxRows-1)*acRowGap
	}
	return placed, contentW, contentH
}

// ChooseTopologyPage returns the page size a TopologyRenderer would
// choose for model the same content-fit computation Render uses,
// exposed as a pure function of the model so a caller (the OSIRIS JSON
// Consumers facade) can report the choice without re-rendering. Mirrors
// internal/render/drawio.ChoosePage's role for the generic renderer.
func ChooseTopologyPage(model *topology.Topology) PageInfo {
	var visible []topology.Node
	for _, n := range model.Nodes {
		if visibleTopologyTypes[n.Type] {
			visible = append(visible, n)
		}
	}
	_, contentW, contentH := placeByColumn(visible)
	return chooseACPage(contentW, contentH+acFooterGap+acFooterH+acPageMargin)
}

// Render writes the draw.io XML to w.
func (r *TopologyRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &acPrinter{w: cw}
	m := r.model

	var visible []topology.Node
	for _, n := range m.Nodes {
		if visibleTopologyTypes[n.Type] {
			visible = append(visible, n)
		}
	}
	placed, contentW, contentH := placeByColumn(visible)
	page := chooseACPage(contentW, contentH+acFooterGap+acFooterH+acPageMargin)

	p.raw(`<mxfile host="osirisjson-consumer https://osirisjson.org/docs/consumers/getting-started/">` + "\n")
	p.raw(`  <diagram id="osirisjson-hpe-arubacentral-topology" name="Topology">` + "\n")
	p.raw(fmt.Sprintf(
		`    <mxGraphModel dx="800" dy="600" grid="1" gridSize="10" guides="1" tooltips="1" connect="0" arrows="1" fold="1" page="1" pageScale="1" pageWidth="%d" pageHeight="%d" math="0" shadow="0">`+"\n",
		page.Width, page.Height))
	p.raw(`      <root>` + "\n")
	p.raw(`        <mxCell id="0" />` + "\n")
	p.raw(`        <mxCell id="1" parent="0" />` + "\n")

	p.cell("logo", "1", drawio.LogoStyle, "", acLogoX, acLogoY, drawio.LogoIntrinsicW, drawio.LogoIntrinsicH)
	r.emitFooter(p, page.Width, page.Height)

	if err := ctx.Err(); err != nil {
		return err
	}

	ids := make(map[string]string, len(placed))
	centers := make(map[string]point, len(placed))
	for i, pl := range placed {
		centers[pl.node.ID] = point{pl.x + acNodeSize/2, pl.y + acNodeSize/2}
		id := "n" + strconv.Itoa(i)
		ids[pl.node.ID] = id
		p.cell(id, "1", r.nodeStyle(pl.node), r.nodeValue(pl.node), pl.x, pl.y, acNodeSize, acNodeSize)
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// A connection is drawn only when both endpoints are, or are
	// owned by, one of the visible types above, and they are two
	// different devices: this page curates to devices only. A
	// "contains" edge (device to port, site to device) never appears
	// here.
	edgeSeq := 0
	parallel := make(map[[2]string]int)
	for _, e := range m.Edges {
		if e.Type == containsType {
			continue
		}
		srcDev, dstDev := r.owners[e.Source], r.owners[e.Target]
		src, srcOK := ids[srcDev]
		dst, dstOK := ids[dstDev]
		if !srcOK || !dstOK || srcDev == dstDev {
			continue
		}
		pair := [2]string{min(srcDev, dstDev), max(srcDev, dstDev)}
		slot := parallel[pair]
		parallel[pair]++
		wp, bent := waypoint(centers, srcDev, dstDev, slot)
		p.edge("e"+strconv.Itoa(edgeSeq), src, dst, edgeStyle(e), r.edgeValue(e, srcDev, dstDev), wp, bent)
		edgeSeq++
		if edgeSeq%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}

	p.raw(`      </root>` + "\n")
	p.raw(`    </mxGraphModel>` + "\n")
	p.raw(`  </diagram>` + "\n")
	p.raw(`</mxfile>` + "\n")

	return cw.Err()
}

// nodeStyle picks the vendor icon for one of the three visible types
// (nodeStyle is only ever called with one of them see
// visibleTopologyTypes). A switch that StackedSwitches names gets the
// stack variant.
func (r *TopologyRenderer) nodeStyle(n topology.Node) string {
	switch n.Type {
	case "network.gateway":
		return iconStyle(gatewayIconDataURI)
	case "network.switch":
		if r.stacked[n.ID] {
			return iconStyle(switchStackIconDataURI)
		}
		return iconStyle(switchIconDataURI)
	case "osiris.hpe.arubacentral.accesspoint":
		return iconStyle(accesspointIconDataURI)
	default:
		// Unreachable given visibleTopologyTypes, but a style string
		// is still required if this ever changes.
		return genericNodeStyle
	}
}

// edgeValue labels a connection drawn between two devices on behalf of
// their ports: the port names the document gives, "source - target",
// a side left out when that end is the device itself. A device-to-
// device connection is labeled with the connection's own name, none
// when the document gives it no name.
func (r *TopologyRenderer) edgeValue(e topology.Edge, srcDev, dstDev string) string {
	end := func(id, dev string) string {
		if id == dev {
			return ""
		}
		if res := r.g.Resources[id]; res != nil && res.Name != "" {
			return res.Name
		}
		return id
	}
	src, dst := end(e.Source, srcDev), end(e.Target, dstDev)
	switch {
	case src == "" && dst == "":
		if c := r.g.Connections[e.ID]; c != nil {
			return drawio.Attr(c.Name)
		}
		return ""
	case src == "":
		return drawio.Attr(dst)
	case dst == "":
		return drawio.Attr(src)
	}
	return drawio.Attr(src + " - " + dst)
}

// nodeValue is the icon label: the resource's own name (or its opaque
// ID when unnamed Node.Label already carries that fallback), shown
// in bold via the style's fontStyle=1, not the value itself.
func (r *TopologyRenderer) nodeValue(n topology.Node) string {
	return drawio.Attr(n.Label)
}

// emitFooter writes the snapshot-metadata band: SITE, the OSIRIS JSON
// credit line, CLUSTER, snapshot timestamp, OSIRIS JSON Producer version, and
// scope purpose, each shown as the document asserts it, "(absent)"
// when the document carried no such field (evidence-state, never
// fabricated). Every offset and width was tuned against acFooterRefW
// and is scaled to the actual chosen page width pageW so the band
// keeps its proportions on every ISO page size, and pageH anchors it
// near the bottom of whichever page was chosen.
func (r *TopologyRenderer) emitFooter(p *acPrinter, pageW, pageH int) {
	site := joinOrAbsent(r.scope.Sites)
	cluster := joinOrAbsent(r.scope.Clusters)
	ts := stringOrAbsent(r.metadata.Timestamp)
	purpose := stringOrAbsent(r.scope.Purpose)
	genVersion := "(absent)"
	if r.metadata.Generator != nil {
		genVersion = stringOrAbsent(r.metadata.Generator.Version)
	}
	footerY := pageH - acPageMargin - acFooterH
	scale := func(ref int) int {
		return int(math.Round(float64(ref) * float64(pageW) / float64(acFooterRefW)))
	}

	// Each label is composed as raw HTML (including its own literal
	// markup) and escaped exactly once, at the end, by drawio.Attr
	// the same single-escape-point convention nodeValue and the
	// generic renderer's titleValue use. Escaping only the dynamic
	// pieces and leaving the surrounding "<b>"/"<div>" tags raw would
	// produce an unescaped "<" inside the XML attribute.
	p.textCell("footer-site", footerTextStyle+"align=right;", drawio.Attr("<b>SITE</b><br>"+site), scale(1160), acLogoY, scale(480), acFooterH)
	p.textCell("footer-osirisjson", footerTextStyle, drawio.Attr("<b>OSIRIS JSON</b><br>This topology was created with OSIRIS JSON. Read more on https://osirisjson.org"), scale(10), footerY, scale(450), acFooterH)
	p.textCell("footer-cluster", footerTextStyle, drawio.Attr("<b>CLUSTER</b><div>"+cluster+"</div>"), scale(720), footerY, scale(360), acFooterH)
	p.textCell("footer-timestamp", footerTextStyle, drawio.Attr("<div><b>Snapshot created on</b></div><div>"+ts+"</div>"), scale(1100), footerY, scale(140), acFooterH)
	p.textCell("footer-scope", footerTextStyle, drawio.Attr("<div><b>Snapshot scope</b></div><div>"+purpose+"</div>"), scale(1260), footerY, scale(140), acFooterH)
	p.textCell("footer-generator", footerTextStyle, drawio.Attr("<div><b>OSIRIS JSON for Aruba Central</b></div><div>"+genVersion+"</div>"), scale(1440), footerY, scale(200), acFooterH)
}

// scopeFields is the subset of "metadata.scope" the footer discloses.
// Decoded best-effort: an absent or malformed field stays zero rather
// than failing the render (validation already gates malformed input;
// this is presentation over an already-validated document).
type scopeFields struct {
	Purpose     string   `json:"purpose"`
	Description string   `json:"description"`
	Providers   []string `json:"providers"`
	Sites       []string `json:"sites"`
	Clusters    []string `json:"clusters"`
}

func decodeScope(raw json.RawMessage) scopeFields {
	var s scopeFields
	if len(raw) == 0 {
		return s
	}
	_ = json.Unmarshal(raw, &s)
	return s
}

func joinOrAbsent(vals []string) string {
	if len(vals) == 0 {
		return "(absent)"
	}
	out := vals[0]
	for _, v := range vals[1:] {
		out += ", " + v
	}
	return out
}

func stringOrAbsent(s string) string {
	if s == "" {
		return "(absent)"
	}
	return s
}

// point is a position in mxGraph user units.
type point struct{ x, y int }

// Edge routing, in mxGraph user units: parallelStep separates
// connections between the same two devices; detourBow moves a line off
// a device it would otherwise run across.
const (
	parallelStep = 80
	detourBow    = 70
)

// waypoint returns the two control points that keep the slot-th
// connection between src and dst apart from the others between them,
// and off any other device the straight line would cross; bent is
// false when the straight line is clear and it is the first connection
// of the pair. Both points sit at the same perpendicular offset, a
// quarter and three quarters along the line, so the curve follows the
// offset and its label (drawn at the path's middle) stays on it.
func waypoint(centers map[string]point, src, dst string, slot int) ([2]point, bool) {
	a, b := centers[src], centers[dst]
	// Orient the pair the same way for both directions, so parallel
	// connections recorded in opposite directions still fan out.
	if src > dst {
		a, b = b, a
	}
	offset := 0
	for id, c := range centers {
		if id != src && id != dst && nearSegment(c, a, b, acNodeSize) {
			offset = detourBow
			break
		}
	}
	// Slots 1, 2, 3, 4... alternate sides: +1, -1, +2, -2 steps.
	if slot > 0 {
		step := (slot + 1) / 2 * parallelStep
		if slot%2 == 0 {
			step = -step
		}
		offset += step
	}
	if offset == 0 {
		return [2]point{}, false
	}
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	l := math.Hypot(dx, dy)
	if l == 0 {
		return [2]point{}, false
	}
	at := func(t float64) point {
		return point{
			int(math.Round(float64(a.x) + t*dx + dy/l*float64(offset))),
			int(math.Round(float64(a.y) + t*dy - dx/l*float64(offset))),
		}
	}
	// The points follow the edge's own direction, so the path runs
	// from its source to its target.
	if src > dst {
		return [2]point{at(0.75), at(0.25)}, true
	}
	return [2]point{at(0.25), at(0.75)}, true
}

// nearSegment reports whether c lies within d of the segment a-b,
// strictly between its ends.
func nearSegment(c, a, b point, d int) bool {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return false
	}
	t := (float64(c.x-a.x)*dx + float64(c.y-a.y)*dy) / l2
	if t <= 0 || t >= 1 {
		return false
	}
	px, py := float64(a.x)+t*dx, float64(a.y)+t*dy
	return math.Hypot(float64(c.x)-px, float64(c.y)-py) < float64(d)
}

// --- draw.io styles --------------------------------------------------

const (
	footerTextStyle  = "text;html=1;whiteSpace=wrap;strokeColor=none;fillColor=none;verticalAlign=middle;rounded=0;align=left;"
	genericNodeStyle = "rounded=0;whiteSpace=wrap;html=1;verticalAlign=middle;align=center;"
)

// iconStyle carries fontStyle=1 so the device name below the icon
// renders bold.
func iconStyle(dataURI string) string {
	return "shape=image;verticalLabelPosition=bottom;labelBackgroundColor=default;verticalAlign=top;aspect=fixed;imageAspect=0;editableCssRules=.*;image=" + dataURI + ";fontStyle=1;"
}

// edgeStyle maps the literal connection direction onto arrow heads,
// mirroring internal/render/drawio's generic edgeStyle (that function
// is unexported to this package's own renderer, drawn separately).
// Every edge on this page is curved: with the flat, swimlane-free icon
// grid, a line bowed through its waypoint (see waypoint) reads better
// than orthogonal right angles and keeps parallel links apart. This
// replicates the visual topology composition of the HPE Aruba
// Networking Central web interface.
func edgeStyle(e topology.Edge) string {
	base := "rounded=0;curved=1;html=1;fontSize=10;labelBackgroundColor=default;"
	switch e.Direction {
	case "reverse":
		base += "endArrow=none;startArrow=block;"
	case "bidirectional":
		base += "endArrow=block;startArrow=block;"
	default:
		base += "endArrow=block;startArrow=none;"
	}
	return base
}

// --- xml printer -----------------------------------------------------

type acPrinter struct {
	w *render.CheckedWriter
}

func (p *acPrinter) raw(s string) { _, _ = p.w.WriteString(s) }

func (p *acPrinter) cell(id, parent, style, value string, x, y, w, h int) {
	p.raw(fmt.Sprintf(
		`        <mxCell id="%s" value="%s" style="%s" vertex="1" parent="%s">`+"\n",
		drawio.Attr(id), value, style, drawio.Attr(parent)))
	p.raw(fmt.Sprintf(`          <mxGeometry x="%d" y="%d" width="%d" height="%d" as="geometry" />`+"\n", x, y, w, h))
	p.raw("        </mxCell>\n")
}

func (p *acPrinter) textCell(id, style, value string, x, y, w, h int) {
	p.cell(id, "1", style, value, x, y, w, h)
}

func (p *acPrinter) edge(id, source, target, style, value string, wp [2]point, bent bool) {
	p.raw(fmt.Sprintf(
		`        <mxCell id="%s" value="%s" style="%s" edge="1" parent="1" source="%s" target="%s">`+"\n",
		drawio.Attr(id), value, style, drawio.Attr(source), drawio.Attr(target)))
	if !bent {
		p.raw(`          <mxGeometry relative="1" as="geometry" />` + "\n")
		p.raw("        </mxCell>\n")
		return
	}
	p.raw(`          <mxGeometry relative="1" as="geometry">` + "\n")
	p.raw(fmt.Sprintf(`            <Array as="points"><mxPoint x="%d" y="%d" /><mxPoint x="%d" y="%d" /></Array>`+"\n",
		wp[0].x, wp[0].y, wp[1].x, wp[1].y))
	p.raw(`          </mxGeometry>` + "\n")
	p.raw("        </mxCell>\n")
}
