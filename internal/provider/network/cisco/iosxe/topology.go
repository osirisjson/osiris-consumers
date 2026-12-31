// This file renders the Cisco IOS-XE device connectivity page: the
// router or switch on the left (a draw.io Cisco19 router or switch
// shape), then, stacked on the right, every CDP/LLDP neighbor joined by
// a solid line for its physical link (labeled local port - remote
// port), and every BGP/OSPF peer joined by a dashed line for its
// session (labeled with the protocol and its recorded state). A peer
// says nothing about a cable, so it is drawn apart from the neighbors
// and never merged with one, even when both name the same address.
//
// Interfaces, VLANs, VRFs, subnets, access lists and certificates stay
// fully represented in the generic topology model and in the report;
// this page is a curated device-level view.
package iosxe

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/drawio"
)

// Layout geometry, in mxGraph user units.
const (
	pageMargin   = 40
	headerH      = 90 // space above the content for the logo row.
	deviceSize   = 50
	colGap       = 420 // from the device's left edge to the remote column.
	boxW, boxH   = 200, 56
	rowGap       = 24
	sectionGap   = 40 // between the neighbors and the peers.
	footerGap    = 40
	footerH      = 30
	footerMargin = 20
	footerRefW   = 1169 // landscape A4 width the footer offsets are tuned against.

	logoX, logoY = 20, 20
)

// remote is one box on the right of the page.
type remote struct {
	label, edgeLabel string
	peer             bool
}

// TopologyRenderer renders the device connectivity page. The zero
// value is not usable; construct one with NewTopologyRenderer.
type TopologyRenderer struct {
	model    ReportModel
	layer3   bool
	md       document.Metadata
	artifact time.Time
}

// NewTopologyRenderer returns a renderer for g. The zero artifactTime
// keeps the output free of any clock reading.
func NewTopologyRenderer(g *graph.Graph, md document.Metadata, artifactTime time.Time) *TopologyRenderer {
	return &TopologyRenderer{
		model:    BuildReportModel(g, md, ""),
		layer3:   routesVLANs(g),
		md:       md,
		artifact: artifactTime.UTC(),
	}
}

// routesVLANs reports whether the document shows the device routing
// between VLANs: a VLAN interface (an interface resource recording a
// "vlan_id" that is not a subinterface) attached to a subnet.
func routesVLANs(g *graph.Graph) bool {
	for _, e := range g.Edges {
		if e.Type != l3Type {
			continue
		}
		for _, end := range []string{e.Source, e.Target} {
			r := g.Resources[end]
			if r == nil || r.Type != "network.interface" || isStub(r.Provider.Name) {
				continue
			}
			props := decodeObject(r.Properties)
			if scalar(props["vlan_id"]) != "" && scalar(props["parent_interface"]) == "" {
				return true
			}
		}
	}
	return false
}

// remotes returns the right-hand boxes: neighbors, then peers.
func (r *TopologyRenderer) remotes() (neighbours, peers []remote) {
	for _, n := range r.model.Neighbours {
		label := "<b>" + htmlText(n.RemoteSystem) + "</b>"
		for _, extra := range []string{n.Platform, n.ManagementAddr} {
			if extra != absent {
				label += "<div>" + htmlText(extra) + "</div>"
			}
		}
		edge := n.LocalPort
		if n.RemotePort != absent {
			edge += " - " + n.RemotePort
		}
		neighbours = append(neighbours, remote{label: label, edgeLabel: htmlText(edge)})
	}
	for _, p := range r.model.Peers {
		label := "<b>" + htmlText(p.Protocol) + " peer " + htmlText(p.RemoteAddress) + "</b>"
		switch {
		case p.RemoteASN != absent:
			label += "<div>AS " + htmlText(p.RemoteASN) + "</div>"
		case p.RouterID != absent:
			label += "<div>Router ID " + htmlText(p.RouterID) + "</div>"
		}
		if p.VRF != absent {
			label += "<div>VRF " + htmlText(p.VRF) + "</div>"
		}
		var edge []string
		if p.LocalInterface != absent {
			edge = append(edge, p.LocalInterface)
		}
		if p.Area != absent {
			edge = append(edge, "area "+p.Area)
		}
		if p.State != absent {
			edge = append(edge, p.State)
		}
		peers = append(peers, remote{label: label, edgeLabel: htmlText(strings.Join(edge, ", ")), peer: true})
	}
	return neighbours, peers
}

// layout places the right-hand boxes and returns their y positions and
// the content box.
func (r *TopologyRenderer) layout() (boxes []remote, ys []int, w, h int) {
	neighbours, peers := r.remotes()
	y := headerH
	for _, n := range neighbours {
		boxes, ys = append(boxes, n), append(ys, y)
		y += boxH + rowGap
	}
	if len(neighbours) > 0 && len(peers) > 0 {
		y += sectionGap - rowGap
	}
	for _, p := range peers {
		boxes, ys = append(boxes, p), append(ys, y)
		y += boxH + rowGap
	}
	h = y
	if len(boxes) > 0 {
		h -= rowGap
	}
	h = max(h, headerH+deviceSize+60)
	w = pageMargin + colGap + boxW + pageMargin
	return boxes, ys, w, h
}

// Page returns the page the renderer uses.
func (r *TopologyRenderer) Page() PageInfo {
	_, _, w, h := r.layout()
	return choosePage(w, h+footerGap+footerH+footerMargin)
}

// ChooseTopologyPage returns the page NewTopologyRenderer(g, ...)
// renders on.
func ChooseTopologyPage(g *graph.Graph, md document.Metadata) PageInfo {
	return NewTopologyRenderer(g, md, time.Time{}).Page()
}

// Render writes the draw.io XML to w.
func (r *TopologyRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &printer{w: cw}
	boxes, ys, _, contentH := r.layout()
	page := r.Page()

	p.raw(`<mxfile host="osirisjson-consumer https://osirisjson.org/docs/consumers/getting-started/">` + "\n")
	p.raw(`  <diagram id="osirisjson-cisco-iosxe-topology" name="Topology">` + "\n")
	p.raw(fmt.Sprintf(
		`    <mxGraphModel dx="800" dy="600" grid="1" gridSize="10" guides="1" tooltips="1" connect="0" arrows="1" fold="1" page="1" pageScale="1" pageWidth="%d" pageHeight="%d" math="0" shadow="0">`+"\n",
		page.Width, page.Height))
	p.raw("      <root>\n")
	p.raw(`        <mxCell id="0" />` + "\n")
	p.raw(`        <mxCell id="1" parent="0" />` + "\n")
	p.cell("logo", drawio.LogoStyle, "", logoX, logoY, drawio.LogoIntrinsicW, drawio.LogoIntrinsicH)
	r.emitFooter(p, page.Width, page.Height)

	if err := ctx.Err(); err != nil {
		return err
	}
	d := r.model.Device
	if d.Present {
		deviceY := headerH + (contentH-headerH-deviceSize)/2
		p.cell("device", r.deviceStyle(), drawio.Attr(r.deviceValue()), pageMargin, deviceY, deviceSize, deviceSize)
	}
	for i, b := range boxes {
		id := "r" + strconv.Itoa(i)
		style := neighbourStyle
		if b.peer {
			style = peerStyle
		}
		p.cell(id, style, drawio.Attr(b.label), pageMargin+colGap, ys[i], boxW, boxH)
		if d.Present {
			es := linkStyle
			if b.peer {
				es = sessionStyle
			}
			p.edge("e"+strconv.Itoa(i), "device", id, es, drawio.Attr(b.edgeLabel))
		}
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}
	p.raw("      </root>\n")
	p.raw("    </mxGraphModel>\n")
	p.raw("  </diagram>\n")
	p.raw("</mxfile>\n")
	return cw.Err()
}

// deviceStyle is the draw.io Cisco19 shape for the device class: the
// Routing WAN "router", or the LAN Switching "l3_switch" when the
// document shows the switch routing VLANs, "l2_switch" otherwise.
func (r *TopologyRenderer) deviceStyle() string {
	icon := "router;perimeter=ellipsePerimeter"
	if r.model.Device.Type == switchType {
		icon = "l2_switch"
		if r.layer3 {
			icon = "l3_switch"
		}
	}
	return "sketch=0;points=[];outlineConnect=0;shape=mxgraph.cisco19.rect;prIcon=" + icon +
		";fillColor=#FAFAFA;strokeColor=#005073;verticalLabelPosition=bottom;html=1;verticalAlign=top;" +
		"aspect=fixed;align=center;fontSize=10;labelBackgroundColor=default;"
}

// deviceValue is the device label: bold name, model, management IP.
func (r *TopologyRenderer) deviceValue() string {
	d := r.model.Device
	v := "<b>" + htmlText(d.Name) + "</b>"
	for _, extra := range []string{d.Model, d.ManagementIP} {
		if extra != absent {
			v += "<div>" + htmlText(extra) + "</div>"
		}
	}
	return v
}

// emitFooter writes the bottom band: the OSIRIS JSON credit, snapshot
// timestamp, scope purpose and OSIRIS JSON Producer version, scaled
// from the landscape A4 reference to the chosen page width.
func (r *TopologyRenderer) emitFooter(p *printer, pageW, pageH int) {
	s := r.model.Signature
	y := pageH - footerMargin - footerH
	scale := func(ref int) int { return ref * pageW / footerRefW }
	p.cell("footer-osirisjson", footerTextStyle, drawio.Attr("<b>OSIRIS JSON</b><br>This topology was created with OSIRIS JSON. Read more on https://osirisjson.org"), scale(10), y, scale(450), footerH)
	p.cell("footer-timestamp", footerTextStyle, drawio.Attr("<div><b>Snapshot created on</b></div><div>"+htmlText(s.Timestamp)+"</div>"), scale(679), y, scale(140), footerH)
	p.cell("footer-scope", footerTextStyle, drawio.Attr("<div><b>Snapshot scope</b></div><div>"+htmlText(s.ScopePurpose)+"</div>"), scale(829), y, scale(120), footerH)
	p.cell("footer-generator", footerTextStyle, drawio.Attr("<div><b>OSIRIS JSON for Cisco IOS-XE</b></div><div>"+htmlText(s.GeneratorVersion)+"</div>"), scale(959), y, scale(200), footerH)
}

// Styles. A neighbor or peer is a device this one only observed, so it
// gets a plain box, never a vendor shape.
const (
	neighbourStyle  = "rounded=1;whiteSpace=wrap;html=1;verticalAlign=middle;align=center;fillColor=#FAFAFA;strokeColor=#666666;fontSize=10;"
	peerStyle       = "rounded=1;whiteSpace=wrap;html=1;verticalAlign=middle;align=center;fillColor=#FFFFFF;strokeColor=#666666;dashed=1;fontSize=10;"
	linkStyle       = "rounded=0;html=1;endArrow=none;startArrow=none;fontSize=9;labelBackgroundColor=default;"
	sessionStyle    = "rounded=0;html=1;endArrow=none;startArrow=none;dashed=1;fontSize=9;labelBackgroundColor=default;"
	footerTextStyle = "text;html=1;whiteSpace=wrap;strokeColor=none;fillColor=none;verticalAlign=middle;rounded=0;align=left;"
)

// htmlText neutralizes the HTML metacharacters of a document string
// used in an html=1 label; drawio.Attr then escapes the whole label
// once for the XML attribute.
func htmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// --- page ------------------------------------------------------------

// PageInfo is the chosen page size, in mxGraph user units: an ISO 216
// landscape format ("A4".."A0") or "custom". Content is never scaled
// or dropped to fit.
type PageInfo struct {
	Format        string
	Width, Height int
}

var isoLandscape = []PageInfo{
	{"A4", 1169, 826},
	{"A3", 1654, 1169},
	{"A2", 2336, 1654},
	{"A1", 3300, 2336},
	{"A0", 4681, 3300},
}

// choosePage returns the smallest landscape ISO page holding a w x h
// content box, or a custom landscape page above A0.
func choosePage(w, h int) PageInfo {
	for _, p := range isoLandscape {
		if w <= p.Width && h <= p.Height {
			return p
		}
	}
	pw := max(w, int(math.Ceil(float64(h)*math.Sqrt2)))
	return PageInfo{Format: "custom", Width: roundUp(pw, 10), Height: roundUp(h, 10)}
}

func roundUp(v, step int) int {
	if r := v % step; r != 0 {
		return v + step - r
	}
	return v
}

// --- xml printer -----------------------------------------------------

type printer struct {
	w *render.CheckedWriter
}

func (p *printer) raw(s string) { _, _ = p.w.WriteString(s) }

func (p *printer) cell(id, style, value string, x, y, w, h int) {
	p.raw(fmt.Sprintf(`        <mxCell id="%s" value="%s" style="%s" vertex="1" parent="1">`+"\n",
		drawio.Attr(id), value, style))
	p.raw(fmt.Sprintf(`          <mxGeometry x="%d" y="%d" width="%d" height="%d" as="geometry" />`+"\n", x, y, w, h))
	p.raw("        </mxCell>\n")
}

func (p *printer) edge(id, source, target, style, label string) {
	p.raw(fmt.Sprintf(`        <mxCell id="%s" value="%s" style="%s" edge="1" parent="1" source="%s" target="%s">`+"\n",
		drawio.Attr(id), label, style, drawio.Attr(source), drawio.Attr(target)))
	p.raw(`          <mxGeometry relative="1" as="geometry" />` + "\n")
	p.raw("        </mxCell>\n")
}
