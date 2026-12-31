// This file places the AWS topology: account -> region -> VPC -> subnet
// containers and the resource icons inside them. A resource's account
// and region are its own provider fields. A subnet sits in the VPC that
// a "contains" connection or its own vpc_id names. Any other resource
// sits in the subnet or VPC its own subnet_id or vpc_id names or, since
// a documentation-purpose export withholds properties, the one its
// connections or its VPC group membership name. Nothing is placed by
// name.
package aws

import (
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/topology"
)

// Layout geometry, in mxGraph user units.
const (
	boxPad      = 20
	boxHeader   = 50
	boxGap      = 30
	boxMinW     = 180
	boxMinH     = 100
	slotW       = 150 // icon pitch: room for a wrapped label
	slotH       = 150
	slotLastH   = 110 // the last row: icon and label, no row gap
	slotStagger = 60
	plainW      = 120 // a type with no stencil
	plainH      = 40
	charW       = 7 // approximate title character width
	titlePad    = 50
)

// icon is one resource drawn as a leaf.
type icon struct {
	id, style, value string
	w, h             int
	x, y             int
}

// box is one container.
type box struct {
	id, style, title string // title is HTML, "<br>" between lines.
	x, y, w, h       int
	icons            []*icon
	kids             []*box
	parent           *box
	side             bool // stacked in a column right of its siblings.
}

// add makes k a child container of b.
func (b *box) add(k *box) {
	k.parent = b
	b.kids = append(b.kids, k)
}

// titleWidth approximates the width b's longest title line needs.
func (b *box) titleWidth() int {
	w := 0
	for _, line := range strings.Split(b.title, "<br>") {
		if n := len([]rune(line))*charW + titlePad; n > w {
			w = n
		}
	}
	return w
}

// layout places b's content within maxW and sets b's size. It can be
// called again with another width.
func (b *box) layout(maxW int) {
	w, h := b.place(maxW-2*boxPad, boxPad, boxHeader)
	b.w = max(w+2*boxPad, boxMinW, min(b.titleWidth(), maxW))
	b.h = max(h+boxHeader+boxPad, boxMinH)
}

// place lays icons out as a grid, then child containers in wrapping
// rows below them, from (x0, y0), and returns the extent used.
func (b *box) place(innerW, x0, y0 int) (w, h int) {
	if n := len(b.icons); n > 0 {
		cols := 1
		for cols*cols < 2*n && cols < n {
			cols++
		}
		cols = max(1, min(cols, innerW/slotW))
		for i, ic := range b.icons {
			// Odd columns sit lower, so a line between two icons of one
			// row does not run through the icons between them.
			ic.x = x0 + (i%cols)*slotW + (slotW-ic.w)/2
			ic.y = y0 + (i/cols)*slotH + (i%cols%2)*slotStagger
		}
		w = min(n, cols) * slotW
		h = ((n+cols-1)/cols-1)*slotH + slotLastH
		if cols > 1 {
			h += slotStagger
		}
	}
	if len(b.kids) == 0 {
		return w, h
	}
	if h > 0 {
		h += boxGap / 2
	}
	var main, side []*box
	for _, k := range b.kids {
		if k.side {
			side = append(side, k)
		} else {
			main = append(main, k)
		}
	}
	if len(main) == 0 {
		main, side = side, nil
	}
	sideW, sideH := 0, 0
	for _, k := range side {
		k.layout(innerW / 3)
		sideW = max(sideW, k.w)
	}
	if sideW > 0 {
		innerW -= sideW + 2*boxGap
	}
	top := h
	x, rowH := 0, 0
	for _, k := range main {
		k.layout(innerW)
		if x > 0 && x+k.w > innerW {
			x, h, rowH = 0, h+rowH+boxGap, 0
		}
		k.x, k.y = x0+x, y0+h
		x += k.w
		w = max(w, x)
		x += boxGap
		rowH = max(rowH, k.h)
	}
	h += rowH
	if sideW > 0 {
		for _, k := range side {
			k.x, k.y = x0+w+2*boxGap, y0+top+sideH
			sideH += k.h + boxGap
		}
		w += 2*boxGap + sideW
		h = max(h, top+sideH-boxGap)
	}
	return w, h
}

// scene is the placed topology: root is a virtual container with no
// cell of its own.
type scene struct {
	root   *box
	cellOf map[string]string // resource or unresolved endpoint ID -> cell ID
	holder map[string]*box   // resource ID -> the container it sits in
	boxOf  map[string]*box   // resource ID -> its own container (VPC, subnet)
}

// Container styles: draw.io's own aws4 group shapes. A subnet uses a
// neutral box, since the library only has public and private subnet
// groups and the document does not assert which one a subnet is.
const (
	groupBase    = "sketch=0;outlineConnect=0;gradientColor=none;html=1;whiteSpace=wrap;fontSize=11;container=1;collapsible=0;recursiveResize=0;pointerEvents=0;verticalAlign=top;align=left;spacingLeft=30;fillColor=none;"
	accountStyle = groupBase + "shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_account;strokeColor=#CD2264;fontColor=#CD2264;dashed=0;"
	foreignStyle = groupBase + "shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_account;strokeColor=#CD2264;fontColor=#CD2264;dashed=1;"
	regionStyle  = groupBase + "shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_region;strokeColor=#00A4A6;fontColor=#147EBA;dashed=1;"
	vpcStyle     = groupBase + "shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_vpc2;strokeColor=#8C4FFF;fontColor=#5A30B5;dashed=0;"
	subnetStyle  = "rounded=0;html=1;whiteSpace=wrap;fontSize=10;container=1;collapsible=0;recursiveResize=0;pointerEvents=0;verticalAlign=top;align=left;spacingLeft=8;fillColor=#F7F8F8;strokeColor=#5A6C86;fontColor=#5A6C86;"
	plainStyle   = "rounded=0;whiteSpace=wrap;html=1;verticalAlign=middle;align=center;fontSize=9;fillColor=#ffffff;strokeColor=#5A6C86;fontColor=#232F3E;"
	ghostStyle   = "rounded=0;whiteSpace=wrap;html=1;verticalAlign=middle;align=center;fontSize=9;fillColor=#ffffff;strokeColor=#999999;fontColor=#666666;dashed=1;"
)

// buildScene assigns every node of model to its container. Every node
// is drawn: nothing is hidden from this page.
func buildScene(model *topology.Topology, g *graph.Graph, cat catalog) *scene {
	s := &scene{
		root: &box{}, cellOf: map[string]string{}, holder: map[string]*box{}, boxOf: map[string]*box{},
	}
	for i, n := range model.Nodes {
		s.cellOf[n.ID] = "n" + strconv.Itoa(i)
	}

	// Accounts and regions. Exported accounts come first.
	type place struct{ account, region string }
	accounts := map[string]bool{}
	for _, n := range model.Nodes {
		if r := g.Resources[n.ID]; r != nil && r.Provider.Account != "" {
			accounts[r.Provider.Account] = true
		}
	}
	ids := make([]string, 0, len(accounts))
	for id := range accounts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := cat.Accounts[ids[i]].Coverage == coverageExported, cat.Accounts[ids[j]].Coverage == coverageExported
		if a != b {
			return a
		}
		return ids[i] < ids[j]
	})
	accountBox := map[string]*box{"": s.root}
	for i, id := range ids {
		b := &box{id: "account" + strconv.Itoa(i), style: accountStyle, title: "AWS account " + escapeHTML(cat.accountTitle(id))}
		if cat.Accounts[id].Coverage == coverageReferenceOnly {
			b.style, b.side = foreignStyle, true
			b.title += "<br>referenced only"
		}
		s.root.add(b)
		accountBox[id] = b
	}
	regionBox := map[place]*box{}
	var places []place
	for _, n := range model.Nodes {
		if r := g.Resources[n.ID]; r != nil && r.Provider.Region != "" {
			p := place{r.Provider.Account, r.Provider.Region}
			if regionBox[p] == nil {
				regionBox[p] = &box{}
				places = append(places, p)
			}
		}
	}
	sort.Slice(places, func(i, j int) bool {
		if places[i].account != places[j].account {
			return places[i].account < places[j].account
		}
		return places[i].region < places[j].region
	})
	for i, p := range places {
		b := regionBox[p]
		*b = box{id: "region" + strconv.Itoa(i), style: regionStyle, title: "Region " + escapeHTML(p.region)}
		accountBox[p.account].add(b)
	}
	home := func(id string) *box {
		r := g.Resources[id]
		if r == nil {
			return s.root
		}
		if b := regionBox[place{r.Provider.Account, r.Provider.Region}]; b != nil {
			return b
		}
		return accountBox[r.Provider.Account]
	}

	// VPCs, then the subnets inside them.
	vpcs, subnets := nativeIndex(g, "network.vpc"), nativeIndex(g, "network.subnet")
	container := func(n topology.Node, parent *box, style string) {
		b := &box{id: s.cellOf[n.ID], style: style, title: containerTitle(n, g)}
		parent.add(b)
		s.boxOf[n.ID], s.holder[n.ID] = b, parent
	}
	for _, n := range model.Nodes {
		if n.Type == "network.vpc" {
			container(n, home(n.ID), vpcStyle)
		}
	}
	containedIn := map[string]string{}
	for _, e := range model.Edges {
		if e.Type == "contains" && s.boxOf[e.Source] != nil && containedIn[e.Target] == "" {
			containedIn[e.Target] = e.Source
		}
	}
	for _, n := range model.Nodes {
		if n.Type != "network.subnet" {
			continue
		}
		parent := s.boxOf[containedIn[n.ID]]
		if r := g.Resources[n.ID]; parent == nil && r != nil {
			parent = s.boxOf[reference(r, "vpc_id", vpcs)]
		}
		if parent == nil {
			parent = home(n.ID)
		}
		container(n, parent, subnetStyle)
	}

	// Everything else.
	inSubnet := subnetPlacement(model, g, s, subnets)
	inVPC := vpcPlacement(model, g, s, vpcs)
	for _, n := range model.Nodes {
		if s.boxOf[n.ID] != nil {
			continue
		}
		parent := home(n.ID)
		if b := s.boxOf[inSubnet[n.ID]]; b != nil {
			parent = b
		} else if b := s.boxOf[inVPC[n.ID]]; b != nil {
			parent = b
		}
		r := g.Resources[n.ID]
		ic := &icon{id: s.cellOf[n.ID], style: plainStyle, w: plainW, h: plainH, value: drawio.Attr(escapeHTML(n.Label))}
		if r != nil {
			ic.value = drawio.Attr(nodeLabel(n, g))
			if st, ok := iconFor(r); ok {
				ic.style = st.style()
				ic.w, ic.h = st.size()
			}
		}
		parent.icons = append(parent.icons, ic)
		s.holder[n.ID] = parent
	}

	// An endpoint that names no resource gets a placeholder, so no
	// connection is dropped.
	for i, id := range model.Unresolved {
		s.cellOf[id] = "u" + strconv.Itoa(i)
		s.root.icons = append(s.root.icons, &icon{id: s.cellOf[id], style: ghostStyle, w: plainW, h: plainH,
			value: drawio.Attr(escapeHTML(id) + "<br>(unresolved)")})
	}
	return s
}

// only returns the single value of set, or "" when it has none or more
// than one: a resource in several subnets is inside none of them.
func only(set map[string]bool) string {
	if len(set) != 1 {
		return ""
	}
	for v := range set {
		return v
	}
	return ""
}

// targets maps each source of type srcTypes to the distinct targets of
// type dstType its connections of type conn name.
func targets(model *topology.Topology, g *graph.Graph, conn, dstType string, srcTypes ...string) map[string]map[string]bool {
	want := map[string]bool{}
	for _, t := range srcTypes {
		want[t] = true
	}
	out := map[string]map[string]bool{}
	for _, e := range model.Edges {
		src, dst := g.Resources[e.Source], g.Resources[e.Target]
		if e.Type != conn || src == nil || dst == nil || !want[src.Type] || dst.Type != dstType {
			continue
		}
		if out[e.Source] == nil {
			out[e.Source] = map[string]bool{}
		}
		out[e.Source][e.Target] = true
	}
	return out
}

// subnetPlacement maps each resource to the subnet it sits in: the one
// its subnet_id names, else the only one its own subnet connection
// names, else, for an instance, the only one its attached network
// interfaces sit in.
func subnetPlacement(model *topology.Topology, g *graph.Graph, s *scene, subnets map[nativeKey]string) map[string]string {
	out := map[string]string{}
	for _, n := range model.Nodes {
		if r := g.Resources[n.ID]; r != nil && s.boxOf[n.ID] == nil {
			if id := reference(r, "subnet_id", subnets); id != "" {
				out[n.ID] = id
			}
		}
	}
	for id, set := range targets(model, g, "network", "network.subnet", "network.interface", "osiris.aws.gateway.nat") {
		if out[id] == "" {
			out[id] = only(set)
		}
	}
	for id, enis := range targets(model, g, "osiris.aws.eni.attachment", "network.interface", "compute.vm") {
		if out[id] != "" {
			continue
		}
		set := map[string]bool{}
		for eni := range enis {
			set[out[eni]] = true
		}
		out[id] = only(set)
	}
	return out
}

// vpcPlacement maps each resource to the VPC it sits in: the one its
// vpc_id names, else the one its VPC group stands for (the VPC that
// contains the group's own subnets), else the only one a gateway's own
// connection names.
func vpcPlacement(model *topology.Topology, g *graph.Graph, s *scene, vpcs map[nativeKey]string) map[string]string {
	out := map[string]string{}
	for _, n := range model.Nodes {
		if r := g.Resources[n.ID]; r != nil && s.boxOf[n.ID] == nil {
			if id := reference(r, "vpc_id", vpcs); id != "" {
				out[n.ID] = id
			}
		}
	}
	vpcOf := map[*box]string{}
	for _, n := range model.Nodes {
		if n.Type == "network.vpc" {
			vpcOf[s.boxOf[n.ID]] = n.ID
		}
	}
	for _, grp := range model.Groups {
		if grp.Type != "network.vpc" {
			continue
		}
		set := map[string]bool{}
		for _, id := range grp.MemberNodeIDs {
			if vpc := vpcOf[s.holder[id]]; vpc != "" {
				set[vpc] = true
			}
		}
		vpc := only(set)
		for _, id := range grp.MemberNodeIDs {
			if out[id] == "" {
				out[id] = vpc
			}
		}
	}
	for id, set := range targets(model, g, "network", "network.vpc", "osiris.aws.gateway.internet", "osiris.aws.gateway.vpn") {
		if out[id] == "" {
			out[id] = only(set)
		}
	}
	return out
}

// containerTitle is a VPC or subnet title: name, CIDR and zone.
func containerTitle(n topology.Node, g *graph.Graph) string {
	title := escapeHTML(n.Label)
	r := g.Resources[n.ID]
	if r == nil {
		return title
	}
	var parts []string
	if v, ok := property(properties(r.Properties), "cidr_block"); ok {
		parts = append(parts, escapeHTML(v))
	}
	if r.Provider.Zone != "" {
		parts = append(parts, escapeHTML(r.Provider.Zone))
	}
	if r.State == stateCrossAccount {
		parts = append(parts, "("+stateCrossAccount+")")
	}
	if len(parts) > 0 {
		title += "<br>" + strings.Join(parts, " - ")
	}
	return title
}

// nodeLabel is a leaf's label: its name and labelProperties lines.
func nodeLabel(n topology.Node, g *graph.Graph) string {
	label := escapeHTML(n.Label)
	r := g.Resources[n.ID]
	props := properties(r.Properties)
	for _, k := range labelProperties[n.Type] {
		if v, ok := property(props, k); ok {
			label += "<br>" + escapeHTML(v)
		}
	}
	if knownTypes[n.Type].icon.name == "" {
		label += "<br>[" + escapeHTML(n.Type) + "]"
	}
	if r.State == stateCrossAccount {
		label += "<br>(" + stateCrossAccount + ")"
	}
	return label
}

// nested reports whether an edge is already shown by nesting: one
// endpoint is a container that encloses the other.
func (s *scene) nested(e topology.Edge) bool {
	return s.encloses(e.Source, e.Target) || s.encloses(e.Target, e.Source)
}

func (s *scene) encloses(outer, inner string) bool {
	o := s.boxOf[outer]
	if o == nil || outer == inner {
		return false
	}
	for b := s.holder[inner]; b != nil; b = b.parent {
		if b == o {
			return true
		}
	}
	return false
}

// escapeHTML escapes the HTML metacharacters of a document string before
// it is composed into an html=1 label.
func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
