// This file renders the Cisco NX-OS confirmed-model panel pages: three
// diagram page in one .drawio file (FrontPhysical, FrontVLANs, Rear
// panel_vlans.go), over the switch's front and rear illustrations
// (using real hand-drawn chassis if available under
// confirmedPanels variable in panel.go, else a generated front and
// rear, panel_generated.go). FrontPhysical and Rear each
// color the cage of every network.switch.port resource the
// illustration draws (panel_ports.go), and place one draw.io library
// Cisco19 "l2_switch" icon per CDP/LLDP-discovered neighbour and one
// edge per physical.ethernet connection, anchored to the center of
// that port's cage on whichever illustration actually draws it, never
// a separate synthetic switch icon.
// TopologyRenderer.Render dispatches here when confirmedPanels
// finds an entry for the document's own chassis product ID; a document
// whose model has no confirmed illustration keeps using topology.go's
// generic page.
//
// Page size is content-fit (panel_layout.go, page.go's own ISO-climb-
// then-custom policy), starting from A3 landscape (1654x1169 mxGraph
// user units) and climbing wider only when enough active ports need
// more room than that baseline gives their own neighbour boxes without
// crowding: both illustrations share a 2964x274 aspect ratio that is
// wide and short regardless of page size, so a bigger page only adds
// breathing room around it, never changes whether it fits.
//
// A neighbour's local port is only ever drawn on the one illustration
// that actually places a cage for it: the 48 SFP and 6 QSFP data ports
// live on the front panel (frontCageKey), mgmt0 on the rear panel's
// management block (rearCageKeyFor). A neighbour whose local port neither
// illustration places gets no edge on either page rather than a guessed
// position; report_render.go's own tables still list it in full.
//
// Every anchor is the center of that port's own port-<key>-cage
// element, composed through the artwork's own transform chain when it
// is parsed (artwork.Parse), never a hand-derived constant: a
// redrawn illustration moves its anchors with it. The same parse lets
// each page show the switch's own model and serial on the chassis and
// color every cage by its port's observed status (cageFillForStatus).
package nxos

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

// ethernetPortNumber parses "Ethernet1/N" (NX-OS) or "eth1/N" (the same
// front port as ACI names it) -> N. Only this single-module form is
// recognized; anything else (a different module number, an
// unrecognized interface family) returns ok=false rather than guessing.
func ethernetPortNumber(localPort string) (int, bool) {
	num, ok := strings.CutPrefix(localPort, "Ethernet1/")
	if !ok {
		if num, ok = strings.CutPrefix(localPort, "eth1/"); !ok {
			return 0, false
		}
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// A3 landscape page and confirmed-panel layout geometry, in mxGraph
// user units.
const (
	nxosA3Width  = 1654
	nxosA3Height = 1169

	nxosPanelMarginX = 40 // left/right clearance around the panel image.
)

// panelDiagramID, panelFrontVLANsDiagramID, and panelRearDiagramID are
// this document's three <diagram> ids, distinct from topology.go's
// "osirisjson-cisco-nxos-topology": a confirmed-model
// document never renders the page on the same run, but
// the ids stay distinct so a reader (or a test) can tell which page of
// a given .drawio file is which.
const (
	panelDiagramID           = "osirisjson-cisco-nxos-panel-front"
	panelFrontVLANsDiagramID = "osirisjson-cisco-nxos-panel-front-vlans"
	panelRearDiagramID       = "osirisjson-cisco-nxos-panel-rear"
)

// panelSet is the illustration set the panel pages draw: a confirmed
// model's own front artwork or a generated front (generatedPanel), and
// a confirmed model's own rear artwork or a generated rear
// (generatedRearPanel). frontKey maps a port name to its front cage key.
// labelPrefix and rearLabelPrefix lead the front and rear chassis labels
// (generatedLabelPrefix on a generated illustration, empty on a
// confirmed one).
type panelSet struct {
	front, rear                  *artwork.Artwork
	frontKey                     func(localPort string) (string, bool)
	labelPrefix, rearLabelPrefix string
}

// renderPanelPages writes the panel pages, front physical, front
// VLANs, then rear, as <diagram> tabs in one .drawio file. set is the
// illustration set TopologyRenderer.Render already resolved for this
// document's own chassis.
func (r *TopologyRenderer) renderPanelPages(ctx context.Context, w io.Writer, set panelSet) error {
	cw := render.NewCheckedWriter(w)
	p := &nxosPrinter{w: cw}

	frontAnchor := anchorFunc(set.front, set.frontKey)
	frontIcon := r.renderArtwork(set.front, set.frontKey, set.labelPrefix)

	p.raw(`<mxfile host="osirisjson-consumer https://osirisjson.org/docs/consumers/getting-started/">` + "\n")

	if err := r.renderPanelDiagram(ctx, p, panelDiagramID, "FrontPhysical", frontIcon, frontAnchor); err != nil {
		return err
	}
	if err := r.renderVLANDiagram(ctx, p, panelFrontVLANsDiagramID, "FrontVLANs", frontIcon, frontAnchor); err != nil {
		return err
	}
	rearKey := rearCageKeyFor(set.rear, r.panelNeighbours)
	rearAnchor := anchorFunc(set.rear, rearKey)
	rearIcon := r.renderArtwork(set.rear, rearKey, set.rearLabelPrefix)
	if err := r.renderPanelDiagram(ctx, p, panelRearDiagramID, "Rear", rearIcon, rearAnchor); err != nil {
		return err
	}

	p.raw(`</mxfile>` + "\n")
	return cw.Err()
}

// panelImage is one rendered illustration ready to place: its draw.io
// image style (connection points included) and intrinsic size.
type panelImage struct {
	Style         string
	Width, Height float64
}

// renderArtwork renders art for this document: the chassis model and
// serial text set from the switch's own properties.model and
// properties.serial_number in capital letters (empty when the document
// carries none, never the artwork's own placeholder), the model led by
// labelPrefix (generatedLabelPrefix on a generated panel), and every cage
// keyOf resolves for a network.switch.port resource colored by that
// port's status. The image keeps a connection point on every cage, so
// a person editing the diagram can snap a new edge onto a real port.
func (r *TopologyRenderer) renderArtwork(art *artwork.Artwork, keyOf func(string) (string, bool), labelPrefix string) panelImage {
	fills := map[string]string{}
	for _, port := range r.panelPorts {
		if key, ok := keyOf(port.LocalPort); ok {
			fills[key] = cageFillForStatus(port.Status)
		}
	}
	texts := map[string]string{
		modelLabelLayer:  labelPrefix + strings.ToUpper(presentOrEmpty(r.switchInfo.Model)),
		modelSerialLayer: strings.ToUpper(presentOrEmpty(r.switchInfo.Serial)),
	}
	w, h := art.Size()
	return panelImage{Style: artwork.ImageStyle(art.Render(texts, fills), art.ConnectionPoints()), Width: w, Height: h}
}

// presentOrEmpty maps stringOrAbsent's "(absent)" back to "", so the
// chassis text is left blank rather than printing the marker on the
// artwork.
func presentOrEmpty(s string) string {
	if s == "(absent)" {
		return ""
	}
	return s
}

// panelAnchorFunc resolves a local port name to its fractional position
// on one illustration (anchorFunc).
type panelAnchorFunc func(localPort string) (fx, fy float64, ok bool)

// panelDiagramOpen and panelDiagramClose write the <diagram>/
// <mxGraphModel>/<root> boilerplate every confirmed-panel page shares
// (renderPanelDiagram and renderVLANDiagram), sized to page.
func panelDiagramOpen(p *nxosPrinter, diagramID, name string, page PageInfo) {
	p.raw(`  <diagram id="` + diagramID + `" name="` + name + `">` + "\n")
	p.raw(fmt.Sprintf(
		`    <mxGraphModel dx="800" dy="600" grid="1" gridSize="10" guides="1" tooltips="1" connect="0" arrows="1" fold="1" page="1" pageScale="1" pageWidth="%d" pageHeight="%d" math="0" shadow="0">`+"\n",
		page.Width, page.Height))
	p.raw(`      <root>` + "\n")
	p.raw(`        <mxCell id="0" />` + "\n")
	p.raw(`        <mxCell id="1" parent="0" />` + "\n")
}

func panelDiagramClose(p *nxosPrinter) {
	p.raw(`      </root>` + "\n")
	p.raw(`    </mxGraphModel>` + "\n")
	p.raw(`  </diagram>` + "\n")
}

// emitPanelBase writes the page shell every confirmed-panel diagram
// shares: the logo, the footer band, the switch identity block, and the
// panel illustration itself centered on page, already carrying every
// port's status color in its own cages (renderArtwork).
// Returns the panel image's own cell id and placed geometry, for the
// caller's own page-specific content (physical neighbours, or VLAN
// badges) to anchor against.
func (r *TopologyRenderer) emitPanelBase(ctx context.Context, p *nxosPrinter, page PageInfo, icon panelImage) (panelID string, panelX, panelY, panelW, panelH int, err error) {
	p.cell("logo", "1", drawio.LogoStyle, "", nxosLogoX, nxosLogoY, drawio.LogoIntrinsicW, drawio.LogoIntrinsicH)
	r.emitFooter(p, page.Width, page.Height)
	p.textCell("switch-identity", switchIdentityStyle, drawio.Attr(switchIdentityValue(r.switchInfo)),
		switchIdentityX, switchIdentityY, switchIdentityW, switchIdentityH)

	if err = ctx.Err(); err != nil {
		return "", 0, 0, 0, 0, err
	}

	panelW = page.Width - 2*nxosPanelMarginX
	panelH = int(float64(panelW) * icon.Height / icon.Width)
	panelX = (page.Width - panelW) / 2
	panelY = (page.Height - panelH) / 2

	panelID = "panel-image"
	p.cell(panelID, "1", icon.Style, "", panelX, panelY, panelW, panelH)

	return panelID, panelX, panelY, panelW, panelH, ctx.Err()
}

// renderPanelDiagram writes one physical panel page (front or rear) as
// a single <diagram> tab: emitPanelBase's shared shell, then one
// neighbour icon per CDP/LLDP-discovered neighbour whose local port
// anchor resolves on this illustration (skipping any that belong on
// the other page), placed by placePanelNeighbours, and one edge each,
// anchored to that port's exact position.
func (r *TopologyRenderer) renderPanelDiagram(ctx context.Context, p *nxosPrinter, diagramID, name string, icon panelImage, anchor panelAnchorFunc) error {
	var neighbours []panelNeighbour
	for _, n := range r.panelNeighbours {
		if _, _, ok := anchor(n.LocalPort); ok {
			neighbours = append(neighbours, n)
		}
	}
	page := chooseConfirmedPanelPage(neighbours, anchor)

	panelDiagramOpen(p, diagramID, name, page)

	panelID, panelX, panelY, panelW, panelH, err := r.emitPanelBase(ctx, p, page, icon)
	if err != nil {
		return err
	}

	placements := placePanelNeighbours(neighbours, anchor, panelX, panelY, panelW, panelH)

	ids := make([]string, len(neighbours))
	for i, n := range neighbours {
		id := "n" + strconv.Itoa(i)
		ids[i] = id
		// The stencil itself stays the icon's own true iconIntrinsic
		// square, shape=mxgraph.cisco19.rect fills whatever geometry
		// it is given, so widening its own box to make room for a long
		// label would visibly stretch it, not just widen its label. The
		// label lives in a separate sibling cell instead: panelNeighbourBoxW
		// wide, wrapped, below the icon (placePanelNeighbours already
		// reserves panelNeighbourGap of room for it there), sharing
		// only the icon's own left edge as its own layout slot.
		iconX := placements[i].X + (panelNeighbourBoxW-iconIntrinsic)/2
		p.cell(id, "1", neighbourSwitchStyle, "", iconX, placements[i].Y, iconIntrinsic, iconIntrinsic)
		p.cell(id+"-label", "1", neighbourLabelStyle, drawio.Attr("<b>"+n.Label+"</b>"),
			placements[i].X, placements[i].Y+iconIntrinsic, panelNeighbourBoxW, panelNeighbourLabelH)
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	for i, n := range neighbours {
		fx, fy, _ := anchor(n.LocalPort) // already filtered to ok=true above.

		// entryY follows which side placePanelNeighbours put this
		// neighbour on: a box above the panel is entered from its own
		// bottom edge (entryY=1), a box below it from its own top edge
		// (entryY=0), the edge always approaches from the panel's own
		// side of the box.
		entryY := 1.0
		if !placements[i].Above {
			entryY = 0.0
		}

		// exitPerimeter=0 is load-bearing, not decorative: without it,
		// mxGraph treats exitX/exitY as a hint and re-projects a ray
		// from the panel image's own center through that point out to
		// the image's actual bounding-box edge before connecting, and
		// since the panel is far wider than it is tall (2964x274),
		// nearly every such ray exits through the left or right edge
		// regardless of which port it started at, collapsing every
		// port's fine y-position onto "the side" of the chassis. With
		// exitPerimeter=0 the fixed point is used exactly as given.
		style := panelEdgeStyle + "exitX=" + fnum(fx) + ";exitY=" + fnum(fy) + ";exitDx=0;exitDy=0;exitPerimeter=0;" +
			"entryX=0.5;entryY=" + fnum(entryY) + ";entryDx=0;entryDy=0;"
		p.edge("e"+strconv.Itoa(i), panelID, ids[i], style, drawio.Attr(panelEdgeLabel(n)))
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}

	panelDiagramClose(p)
	return nil
}

// panelEdgeLabel is one physical.ethernet edge's full label: the local
// port name, then its own port mode, VLAN, IP address, and speed
// properties (network.switch.port, never the neighbour, mgmt0 in
// particular carries an IP address and a speed but no port mode or
// VLAN, since it is a management port, not a switched one), then the
// transceiver this switch's own end reports (source_transceiver), then
// the discovery method, every field literally as the document carries
// it, omitting only what that connection or port did not report (never
// a fabricated placeholder line).
func panelEdgeLabel(n panelNeighbour) string {
	var b strings.Builder
	if n.LocalPort != "(absent)" {
		b.WriteString(n.LocalPort)
	}
	if v := n.Port.PortMode; v != "" && v != "(absent)" {
		b.WriteString("<div>" + v + "</div>")
	}
	if v := n.Port.NativeVLAN; v != "" && v != "(absent)" {
		b.WriteString("<div>native vlan " + v + "</div>")
	}
	if v := n.Port.AccessVLAN; v != "" && v != "(absent)" {
		b.WriteString("<div>vlan " + v + "</div>")
	}
	if v := n.Port.IPAddress; v != "" {
		b.WriteString("<div>" + v + "</div>")
	}
	if v := n.Port.SpeedMbps; v != "" && v != "(absent)" {
		b.WriteString("<div>" + v + "Mbps</div>")
	}
	if t := n.Transceiver; t != nil {
		if t.Model != "" {
			b.WriteString("<div>" + t.Model + "</div>")
		}
		if t.PartNumber != "" {
			b.WriteString("<div>" + t.PartNumber + "</div>")
		}
		if t.Vendor != "" {
			b.WriteString("<div>" + t.Vendor)
			if v := n.DiscoveredVia; v != "" && v != "(absent)" {
				b.WriteString("<br><div>discovered_via: " + v + "</div>")
			}
			b.WriteString("</div>")
		}
	} else if v := n.DiscoveredVia; v != "" && v != "(absent)" {
		b.WriteString("<div>discovered_via: " + v + "</div>")
	}
	return b.String()
}

// Switch identity block geometry: a right-aligned text block in the top
// right corner of both panel pages, clear of the logo (top left) and
// never overlapping the panel image or neighbour row below it.
const (
	switchIdentityX, switchIdentityY = 840, 20
	switchIdentityW, switchIdentityH = 800, 60
)

const switchIdentityStyle = "text;html=1;whiteSpace=wrap;strokeColor=none;fillColor=none;align=right;verticalAlign=middle;rounded=0;"

// switchIdentityValue is the switch's own name, model, serial, and
// software version, each straight from the document's own fields
// (report_model.go's SwitchInfo, via switchTopoInfo), "(absent)" where
// the document didn't carry one, never fabricated.
func switchIdentityValue(s switchTopoInfo) string {
	name := stringOrAbsent(s.Name)
	model := stringOrAbsent(s.Model)
	serial := stringOrAbsent(s.Serial)
	version := stringOrAbsent(s.SoftwareVersion)
	return `<font style="font-size: 14px;"><b>` + name + `</b></font>` +
		`<div>` + model + `</div>` +
		`<div>Serial&nbsp;` + serial + `</div>` +
		`<div>Version&nbsp;` + version + `</div>`
}

// neighbourSwitchStyle is the draw.io Cisco19 stencil every
// CDP/LLDP-discovered neighbour gets on the confirmed-panel pages: the
// document's own data never says whether a neighbour is itself acting
// as an L2 or L3 device (CDP/LLDP disclose a chassis and a port, not a
// role), so every neighbour gets the same l2_switch glyph, the most
// common real-world CDP/LLDP neighbour of an access/aggregation switch
// rather than guessing per neighbour. Never fabricate an l3_switch
// distinction this fixture's data does not support.
//
// It carries no label of its own and stays exactly iconIntrinsic
// square: shape=mxgraph.cisco19.rect fills whatever geometry it is
// given rather than letterboxing within it, so widening this cell to
// make room for a long remote system name would visibly stretch the
// icon, not just widen its label. neighbourLabelStyle (below) is a
// separate sibling cell for that instead.
const neighbourSwitchStyle = "sketch=0;shape=mxgraph.cisco19.rect;prIcon=l2_switch;html=1;pointerEvents=1;fillColor=#FAFAFA;strokeColor=#005073;labelBackgroundColor=default;"

// neighbourLabelStyle is a neighbour's own remote system name, in a
// plain wrapped text cell panelNeighbourBoxW wide (see
// placePanelNeighbours) positioned just below its own icon, wide
// enough that a real CDP/LLDP remote system name (e.g.
// "MXP-SW-123.example.com/Eth1/7") wraps to a few short lines
// instead of rendering as one unbroken line. Load-bearing, not
// decorative: an unwrapped line that long, centered near the panel's
// own left edge, extends into negative page coordinates, which
// draw.io then tiles as a second page, doubling the file's own
// apparent page width.
const neighbourLabelStyle = "text;html=1;whiteSpace=wrap;strokeColor=none;fillColor=none;align=center;verticalAlign=top;fontSize=10;"

// panelNeighbourLabelH is neighbourLabelStyle's own nominal box height
// a floor, not a clip: draw.io does not clip html=1 wrapped text to a
// shorter declared height, it simply renders past it, so a label
// needing more lines than this still displays in full.
const panelNeighbourLabelH = 60

// panelEdgeStyle is every confirmed-panel physical connectivity edge: a
// straight line (never orthogonal, the panel's own ports and
// neighbour boxes already line up vertically) with a filled classic
// arrowhead at both ends, since the connection is bidirectional and
// neither end reads as "more of a source" than the other.
const panelEdgeStyle = "rounded=0;html=1;endArrow=classic;startArrow=classic;fontSize=7;startFill=1;endFill=1;"

// fnum formats a 0..1 exitX/exitY fraction for an mxCell style string.
func fnum(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}
