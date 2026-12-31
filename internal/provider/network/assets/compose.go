// This file composes a generated front-panel illustration for a switch
// with no confirmed, hand-drawn artwork of its own: one of the shared
// 1U/2U/4U chassis bodies, picked by data-port count, filled with the
// shared port artwork. Runs of SFP or QSFP columns use the shared port
// groups (16, 8 or 2 SFP ports; 6 or 2 QSFP ports), every cage and
// column label renumbered to the real port. A column that no group
// fits (an odd last port, two different connectors, an RJ45 port, or a
// port whose connector the document does not prove) gets one single
// stencil per port, the top one drawn "up" and the bottom one "down",
// under a column label of its own. An optional management port sits
// alone at the far right under a "MGMT" label. The result follows the
// same layer contract as confirmed artwork (port-<key>-cage,
// chassis-model-label), so artwork.Parse anchors and colors it exactly
// like a hand-drawn one. ComposeRearPanel builds the matching generated
// rear: the shared 1U body with only the management port.
package assets

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

// A Connector is the connector stencil a generated panel draws for one
// port.
type Connector int

const (
	// ConnectorNeutral is the neutral cage, drawn whenever the document
	// does not prove the port's connector type.
	ConnectorNeutral Connector = iota
	ConnectorSFP
	ConnectorQSFP
	ConnectorRJ45
)

// A PanelPort is one port of a generated panel. Key names its cage
// (port-<Key>-cage) and is the text its column label shows; it must
// match ^[A-Za-z0-9_]+$ and be unique within the panel.
type PanelPort struct {
	Key       string
	Connector Connector
}

// A PanelSpec describes a generated front panel. Ports are the data
// ports in panel order: each column holds two of them, the first on
// top. Management, when non-nil, is drawn alone at the far right under
// a "MGMT" label.
type PanelSpec struct {
	Ports      []PanelPort
	Management *PanelPort
}

// Data-port thresholds for the chassis body: up to maxPorts1U ports
// fit a 1U body, up to maxPorts2U a 2U body, anything more a 4U body.
const (
	maxPorts1U = 54
	maxPorts2U = 64
)

// Generated layout geometry, in body user units before scaling.
const (
	composeMarginX   = 60 // left and right clearance inside the body.
	composeMarginTop = 24 // clearance above the first band.
	composeMarginBot = 48 // clearance kept free for chassis-model-label.
	composeGap       = 20 // minimum gap between two runs of a band.
	composeRunGap    = 10 // gap between two groups cut from one run.
	composeMaxGap    = 40 // widest gap pieces spread to on a roomy body.
	composeBandGap   = 28 // gap between two stacked bands.
	composeMgmtGap   = 80 // minimum gap before the management block.
	composeMgmtLabel = "MGMT"
	// composeDigitEm is the width of one label digit in em, used to
	// keep a renumbered top-port label ending where the artwork's own
	// label ended, left of the column's arrows.
	composeDigitEm = 0.6
)

// neutralCageSVG is the cage of a port whose connector the document
// does not prove: a plain plate the size of an SFP cage, no connector
// detail, so it never passes for a known connector.
const neutralCageSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="85" height="60" viewBox="0 0 85 60">` +
	`<g id="neutral" inkscape:label="neutral-00"><rect id="neutral-cage" inkscape:label="port-00-cage" x="2" y="2" width="81" height="56" rx="3" fill="#8f9597" stroke="#505050" stroke-width="1"/></g></svg>`

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// A stencil is one shared SVG reduced to its drawing: the root's
// drawable children and defs (metadata, title, desc and editor
// elements dropped), its size, and its cages.
type stencil struct {
	body string
	w, h float64
	art  *artwork.Artwork
	// cols is the number of two-port columns a group draws; 0 for a
	// single-port stencil.
	cols int
	// scale is the uniform factor the stencil is drawn at; w and h are
	// its size after scaling. 0 means 1.
	scale float64
}

// fitHeight returns st drawn uniformly scaled to height h: its width
// follows its own aspect ratio, never stretched.
func (st stencil) fitHeight(h float64) stencil {
	f := h / st.h
	st.scale, st.w, st.h = f, st.w*f, h
	return st
}

// stencils holds every stencil a composition uses.
type stencils struct {
	up, down map[Connector]stencil
	groups   map[Connector][]stencil // widest first
	// column is the two-port SFP group, whose cage centers place the
	// cells of a column built from single stencils.
	column     stencil
	labelStyle string
}

func loadStencils() (*stencils, error) {
	s := &stencils{up: map[Connector]stencil{}, down: map[Connector]stencil{}, groups: map[Connector][]stencil{}}
	singles := []struct {
		c        Connector
		up, down []byte
	}{
		{ConnectorSFP, singleSFPUpSVG, singleSFPDownSVG},
		{ConnectorQSFP, singleQSFPUpSVG, singleQSFPDownSVG},
		{ConnectorRJ45, singleRJ45UpSVG, singleRJ45DownSVG},
		{ConnectorNeutral, []byte(neutralCageSVG), []byte(neutralCageSVG)},
	}
	for _, x := range singles {
		up, err := loadStencil(x.up)
		if err != nil {
			return nil, fmt.Errorf("connector stencil %d: %w", x.c, err)
		}
		down, err := loadStencil(x.down)
		if err != nil {
			return nil, fmt.Errorf("connector stencil %d: %w", x.c, err)
		}
		s.up[x.c], s.down[x.c] = up, down
	}
	// RJ45 and SFP cells share one fixed height, the single SFP
	// stencil's own: the RJ45 artwork is drawn at another scale.
	cellH := s.up[ConnectorSFP].h
	for _, c := range []Connector{ConnectorSFP, ConnectorRJ45} {
		s.up[c], s.down[c] = s.up[c].fitHeight(cellH), s.down[c].fitHeight(cellH)
	}
	groups := []struct {
		c   Connector
		src []byte
	}{
		{ConnectorSFP, sfpGroup16SVG}, {ConnectorSFP, sfpGroup8SVG}, {ConnectorSFP, sfpGroup2SVG},
		{ConnectorQSFP, qsfpGroup6SVG}, {ConnectorQSFP, qsfpGroup2SVG},
	}
	for _, g := range groups {
		st, err := loadStencil(g.src)
		if err != nil {
			return nil, fmt.Errorf("port group stencil: %w", err)
		}
		if st.cols == 0 {
			return nil, errors.New("port group stencil: no port-01-cage layer")
		}
		s.groups[g.c] = append(s.groups[g.c], st)
	}
	for _, gs := range s.groups {
		sort.SliceStable(gs, func(i, j int) bool { return gs[i].cols > gs[j].cols })
	}
	s.column = s.groups[ConnectorSFP][len(s.groups[ConnectorSFP])-1]
	if s.column.cols != 1 {
		return nil, errors.New("port group stencil: no two-port SFP group")
	}
	style, err := labelTextStyle([]byte(s.column.body))
	if err != nil {
		return nil, fmt.Errorf("port group stencil: %w", err)
	}
	s.labelStyle = style
	return s, nil
}

// A column is two vertically stacked ports; bottom is nil for an odd
// last port.
type column struct {
	top, bottom *PanelPort
}

// groupable returns the connector a shared group can draw this column
// with, or ok=false when it needs single stencils.
func (c column) groupable() (Connector, bool) {
	if c.bottom == nil || c.top.Connector != c.bottom.Connector {
		return 0, false
	}
	switch c.top.Connector {
	case ConnectorSFP, ConnectorQSFP:
		return c.top.Connector, true
	}
	return 0, false
}

// A piece is one horizontal unit of a band: a shared group drawing
// len(cols) columns, or (group nil) a run of columns built from single
// stencils.
type piece struct {
	group *stencil
	cols  []column
	w, h  float64
	// run numbers the run a piece was cut from; two pieces of one run
	// sit composeRunGap apart, two runs at least composeGap apart.
	run int
}

// gapBefore is the minimum gap before pieces[i], and whether it
// spreads (runs do, groups of one run do not).
func gapBefore(pieces []piece, i int) (float64, bool) {
	if pieces[i].run == pieces[i-1].run {
		return composeRunGap, false
	}
	return composeGap, true
}

// ComposeFrontPanel returns the SVG of a generated front panel for
// spec. It fails when spec has no data port, when a key is invalid or
// repeated, or when an embedded stencil cannot be read.
func ComposeFrontPanel(spec PanelSpec) ([]byte, error) {
	if len(spec.Ports) == 0 {
		return nil, errors.New("composing generated panel: no data port")
	}
	seen := map[string]bool{}
	all := append([]PanelPort(nil), spec.Ports...)
	if spec.Management != nil {
		all = append(all, *spec.Management)
	}
	for _, p := range all {
		if !keyPattern.MatchString(p.Key) {
			return nil, fmt.Errorf("composing generated panel: invalid port key %q", p.Key)
		}
		if seen[p.Key] {
			return nil, fmt.Errorf("composing generated panel: duplicate port key %q", p.Key)
		}
		seen[p.Key] = true
	}

	bodySVG, bands := switchBody1USVG, 1
	switch n := len(spec.Ports); {
	case n > maxPorts2U:
		bodySVG, bands = switchBody4USVG, 4
	case n > maxPorts1U:
		bodySVG, bands = switchBody2USVG, 2
	}
	body, err := artwork.Parse(bodySVG)
	if err != nil {
		return nil, fmt.Errorf("composing generated panel: chassis body: %w", err)
	}
	bodyW, bodyH := body.Size()
	st, err := loadStencils()
	if err != nil {
		return nil, fmt.Errorf("composing generated panel: %w", err)
	}

	// Columns fill band by band: column c of band b holds ports
	// 2*(c*bands+b) and the one after it, so each column of the top
	// band is followed by the same column of the band below it, the
	// way a multi-band switch numbers its ports.
	bandCols := make([][]column, bands)
	for i := 0; i < len(spec.Ports); i += 2 {
		c := column{top: &spec.Ports[i]}
		if i+1 < len(spec.Ports) {
			c.bottom = &spec.Ports[i+1]
		}
		b := (i / 2) % bands
		bandCols[b] = append(bandCols[b], c)
	}
	bandPieces := make([][]piece, bands)
	bandW := make([]float64, bands)
	bandH := 0.0
	for b, cols := range bandCols {
		bandPieces[b] = st.pieces(cols)
		for i, p := range bandPieces[b] {
			bandW[b] += p.w
			if i > 0 {
				g, _ := gapBefore(bandPieces[b], i)
				bandW[b] += g
			}
			bandH = math.Max(bandH, p.h)
		}
	}
	var mgmt stencil
	if spec.Management != nil {
		mgmt = st.up[spec.Management.Connector]
		bandW[0] += composeMgmtGap + mgmt.w
	}
	natW := 0.0
	for _, w := range bandW {
		natW = math.Max(natW, w)
	}
	natH := float64(bands)*bandH + float64(bands-1)*composeBandGap

	availW := bodyW - 2*composeMarginX
	availH := bodyH - composeMarginTop - composeMarginBot
	scale := math.Min(1, math.Min(availW/natW, availH/natH))
	originX := float64(composeMarginX)
	originY := composeMarginTop + (availH-natH*scale)/2
	spanW := availW / scale

	var out bytes.Buffer
	fmt.Fprintf(&out, `<g id="generated-ports" inkscape:label="generated-ports" transform="translate(%s,%s) scale(%s)">`+"\n",
		num(originX), num(originY), num(scale))
	n := 0
	for b, pieces := range bandPieces {
		// Spare width spreads the pieces apart up to composeMaxGap;
		// the top band's width already counts the management block,
		// which keeps its own place at the far right.
		spreads := 0
		for i := 1; i < len(pieces); i++ {
			if _, ok := gapBefore(pieces, i); ok {
				spreads++
			}
		}
		extra := 0.0
		if spreads > 0 {
			extra = math.Min(composeMaxGap-composeGap, (spanW-bandW[b])/float64(spreads))
		}
		x, y := 0.0, float64(b)*(bandH+composeBandGap)
		for i, p := range pieces {
			if i > 0 {
				g, ok := gapBefore(pieces, i)
				if ok {
					g += extra
				}
				x += g
			}
			n++
			prefix := "gp" + strconv.Itoa(n) + "-"
			if p.group != nil {
				keys := map[string]string{}
				for i, c := range p.cols {
					keys[strconv.Itoa(2*i+1)] = c.top.Key
					keys[strconv.Itoa(2*i+2)] = c.bottom.Key
				}
				fmt.Fprintf(&out, `<g transform="translate(%s,%s)">`, num(x), num(y))
				out.WriteString(p.group.instance(prefix, keys))
				out.WriteString("</g>\n")
			} else {
				st.writeColumns(&out, prefix, p.cols, x, y)
			}
			x += p.w
		}
	}
	if spec.Management != nil {
		n++
		st.writeManagement(&out, "gp"+strconv.Itoa(n)+"-", mgmt, spec.Management.Key, spanW)
	}
	out.WriteString("</g>\n")

	return insertAtRootEnd(bodySVG, out.Bytes())
}

// writeManagement draws a management port as stencil mgmt, keyed key,
// at the right end of a band spanW wide, under a "MGMT" label.
func (s *stencils) writeManagement(out *bytes.Buffer, prefix string, mgmt stencil, key string, spanW float64) {
	x := spanW - mgmt.w
	s.writeCell(out, prefix, mgmt, key, x, mgmt.w, s.cellCY(true))
	s.writeLabel(out, prefix+"label", composeMgmtLabel, x+mgmt.w/2)
}

// ComposeRearPanel returns the SVG of a generated rear panel: the
// shared 1U chassis body with, when mgmt is non-nil, that management
// port at the far right under a "MGMT" label, drawn as on a generated
// front. It draws no fan, power supply or other component, since a
// caller passes only ports its document lists. It fails when mgmt's key
// is invalid or an embedded stencil cannot be read.
func ComposeRearPanel(mgmt *PanelPort) ([]byte, error) {
	var out bytes.Buffer
	if mgmt != nil {
		if !keyPattern.MatchString(mgmt.Key) {
			return nil, fmt.Errorf("composing generated rear panel: invalid port key %q", mgmt.Key)
		}
		body, err := artwork.Parse(switchBody1USVG)
		if err != nil {
			return nil, fmt.Errorf("composing generated rear panel: chassis body: %w", err)
		}
		bodyW, bodyH := body.Size()
		st, err := loadStencils()
		if err != nil {
			return nil, fmt.Errorf("composing generated rear panel: %w", err)
		}
		availH := bodyH - composeMarginTop - composeMarginBot
		originY := composeMarginTop + (availH-st.column.h)/2
		fmt.Fprintf(&out, `<g id="generated-ports" inkscape:label="generated-ports" transform="translate(%s,%s)">`+"\n",
			num(composeMarginX), num(originY))
		st.writeManagement(&out, "gp1-", st.up[mgmt.Connector], mgmt.Key, bodyW-2*composeMarginX)
		out.WriteString("</g>\n")
	}
	return insertAtRootEnd(switchBody1USVG, out.Bytes())
}

// pieces splits a band's columns into pieces: each run of columns one
// connector's groups can draw is cut into the widest groups that fit,
// and every other run becomes one piece of single-stencil columns.
func (s *stencils) pieces(cols []column) []piece {
	var out []piece
	var loose []column
	run := 0
	flush := func() {
		if len(loose) > 0 {
			run++
			p := piece{cols: loose, run: run}
			for _, c := range loose {
				p.w += s.columnWidth(c)
			}
			p.h = s.column.h
			out = append(out, p)
			loose = nil
		}
	}
	for i := 0; i < len(cols); {
		conn, ok := cols[i].groupable()
		if !ok {
			loose = append(loose, cols[i])
			i++
			continue
		}
		end := i
		for end < len(cols) {
			if c, ok := cols[end].groupable(); !ok || c != conn {
				break
			}
			end++
		}
		flush()
		run++
		for i < end {
			for gi := range s.groups[conn] {
				g := &s.groups[conn][gi]
				if g.cols <= end-i {
					out = append(out, piece{group: g, cols: cols[i : i+g.cols], w: g.w, h: g.h, run: run})
					i += g.cols
					break
				}
			}
		}
	}
	flush()
	return out
}

// columnWidth is the width a single-stencil column takes: the
// two-port group's own pitch, or its widest stencil when wider.
func (s *stencils) columnWidth(c column) float64 {
	w := math.Max(s.column.w, s.up[c.top.Connector].w)
	if c.bottom != nil {
		w = math.Max(w, s.down[c.bottom.Connector].w)
	}
	return w
}

// cellCY is the vertical center of a column's top (or bottom) cell,
// taken from the two-port SFP group's own cages.
func (s *stencils) cellCY(top bool) float64 {
	key := "2"
	if top {
		key = "1"
	}
	_, fy, _ := s.column.art.Anchor(key)
	return fy * s.column.h
}

func (s *stencils) writeColumns(out *bytes.Buffer, prefix string, cols []column, x, y float64) {
	fmt.Fprintf(out, `<g transform="translate(%s,%s)">`+"\n", num(x), num(y))
	cx := 0.0
	for i, c := range cols {
		w := s.columnWidth(c)
		p := prefix + strconv.Itoa(i) + "-"
		s.writeCell(out, p+"t-", s.up[c.top.Connector], c.top.Key, cx, w, s.cellCY(true))
		text := c.top.Key
		if c.bottom != nil {
			s.writeCell(out, p+"b-", s.down[c.bottom.Connector], c.bottom.Key, cx, w, s.cellCY(false))
			text += "▲▼" + c.bottom.Key
		}
		s.writeLabel(out, p+"label", text, cx+w/2)
		cx += w
	}
	out.WriteString("</g>\n")
}

// writeCell draws stencil st as port key, at its own scale, centered
// in a slot of width slotW starting at x, its center at height cy.
func (s *stencils) writeCell(out *bytes.Buffer, prefix string, st stencil, key string, x, slotW, cy float64) {
	tr := "translate(" + num(x+(slotW-st.w)/2) + "," + num(cy-st.h/2) + ")"
	if st.scale != 0 && st.scale != 1 {
		tr += " scale(" + strconv.FormatFloat(st.scale, 'f', -1, 64) + ")"
	}
	fmt.Fprintf(out, `<g transform="%s">`, tr)
	out.WriteString(st.instance(prefix, map[string]string{"0": key}))
	out.WriteString("</g>\n")
}

// writeLabel writes a column label centered on cx, on the baseline the
// shared groups use for their own labels.
func (s *stencils) writeLabel(out *bytes.Buffer, id, text string, cx float64) {
	fmt.Fprintf(out, `<text id="%s" x="%s" y="10" style="%s">%s</text>`+"\n", id, num(cx), s.labelStyle, xmlText(text))
}

var (
	idAttr    = regexp.MustCompile(`(\s)id="([^"]*)"`)
	idRef     = regexp.MustCompile(`(url\(#|href="#)([^)"]*)`)
	labelAttr = regexp.MustCompile(`inkscape:label="([^"]*)"`)
	portLabel = regexp.MustCompile(`^port-([0-9]+)-(.+)$`)
	textElem  = regexp.MustCompile(`(?s)<text\b([^>]*)>(.*?)</text>`)
	attrOf    = func(name string) *regexp.Regexp { return regexp.MustCompile(`(\s` + name + `=")([^"]*)"`) }
	xAttr     = attrOf("x")
	styleAttr = attrOf("style")
	tspanSty  = regexp.MustCompile(`<tspan\b[^>]*\sstyle="([^"]*)"`)
	fontSize  = regexp.MustCompile(`font-size:([0-9.]+)px`)
)

// instance returns s's drawing with every id, and every reference to
// one, prefixed by prefix, so repeated copies never share one (cage
// colors target #id). keys maps the stencil's own port numbers ("0"
// for a single stencil, "1".."2N" for a group) to the panel's port
// keys: every port-<n>- layer is renamed port-<key>-, and every label
// text named <n> shows key. A port-<n>- layer with no key, and any
// other port-*-cage layer (such as a backing plate), is renamed
// stencil-*, so it never becomes a cage of the composed panel.
func (s stencil) instance(prefix string, keys map[string]string) string {
	b := textElem.ReplaceAllStringFunc(s.body, func(m string) string {
		sm := textElem.FindStringSubmatch(m)
		lm := labelAttr.FindStringSubmatch(sm[1])
		if lm == nil {
			return m
		}
		n, err := strconv.Atoi(lm[1])
		key, ok := keys[strconv.Itoa(n)]
		if err != nil || !ok {
			return m
		}
		return relabel(sm[1], sm[2], key, n%2 == 1)
	})
	b = idAttr.ReplaceAllString(b, `${1}id="`+prefix+`${2}"`)
	b = idRef.ReplaceAllString(b, `${1}`+prefix+`${2}`)
	return labelAttr.ReplaceAllStringFunc(b, func(m string) string {
		v := labelAttr.FindStringSubmatch(m)[1]
		if pm := portLabel.FindStringSubmatch(v); pm != nil {
			n, _ := strconv.Atoi(pm[1])
			if key, ok := keys[strconv.Itoa(n)]; ok {
				v = "port-" + key + "-" + pm[2]
			} else {
				v = "stencil-" + strings.TrimPrefix(v, "port-")
			}
		} else if strings.HasPrefix(v, "port-") && strings.HasSuffix(v, "-cage") {
			v = "stencil-" + strings.TrimPrefix(v, "port-")
		}
		return `inkscape:label="` + v + `"`
	})
}

// relabel rewrites one group label text to show key. A top port's
// label sits left of the column's arrows, so it is right-aligned where
// the artwork's own text ended; a bottom port's label keeps its start.
func relabel(attrs, inner, key string, top bool) string {
	style := ""
	if m := styleAttr.FindStringSubmatch(attrs); m != nil {
		style = strings.TrimSuffix(m[2], ";")
	}
	if m := tspanSty.FindStringSubmatch(inner); m != nil {
		style += ";" + strings.TrimSuffix(m[1], ";")
	}
	if top {
		style += ";text-anchor:end"
		if xm := xAttr.FindStringSubmatch(attrs); xm != nil {
			x, err := strconv.ParseFloat(xm[2], 64)
			fs := 14.0
			if fm := fontSize.FindStringSubmatch(style); fm != nil {
				fs, _ = strconv.ParseFloat(fm[1], 64)
			}
			if err == nil {
				// The original text is plain digits ("1", "01").
				digits := len(strings.TrimLeft(strings.TrimSpace(stripTags(inner)), "0"))
				if digits == 0 {
					digits = 1
				}
				attrs = xAttr.ReplaceAllString(attrs, `${1}`+num(x+float64(digits)*composeDigitEm*fs)+`"`)
			}
		}
	} else {
		style += ";text-anchor:start"
	}
	attrs = styleAttr.ReplaceAllString(attrs, `${1}`+xmlAttr(style)+`"`)
	attrs = labelAttr.ReplaceAllString(attrs, `inkscape:label="label-`+key+`"`)
	return "<text" + attrs + ">" + xmlText(key) + "</text>"
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string { return tagRe.ReplaceAllString(s, "") }

// dropped lists the root children a stencil never contributes to a
// composed panel.
var dropped = map[string]bool{"metadata": true, "title": true, "desc": true}

// loadStencil reads src's size, cages and contributed root children.
func loadStencil(src []byte) (stencil, error) {
	art, err := artwork.Parse(src)
	if err != nil {
		return stencil{}, err
	}
	w, h := art.Size()
	st := stencil{w: w, h: h, art: art}
	if _, ok := art.Cage("0"); !ok {
		if _, ok := art.Cage("1"); !ok {
			return stencil{}, errors.New("no port-00-cage or port-01-cage layer")
		}
		for n := 1; ; n += 2 {
			_, top := art.Cage(strconv.Itoa(n))
			_, bottom := art.Cage(strconv.Itoa(n + 1))
			if !top || !bottom {
				break
			}
			st.cols++
		}
	}
	d := xml.NewDecoder(bytes.NewReader(src))
	var body strings.Builder
	depth := 0
	for {
		before := d.InputOffset()
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return stencil{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 && t.Name.Space == svgNS && !dropped[t.Name.Local] {
				if err := d.Skip(); err != nil {
					return stencil{}, err
				}
				body.Write(src[before:d.InputOffset()])
				body.WriteByte('\n')
				depth--
			}
		case xml.EndElement:
			depth--
		}
	}
	st.body = body.String()
	return st, nil
}

const svgNS = "http://www.w3.org/2000/svg"

// labelTextStyle returns the merged style of the first label text in
// src (the text element's own style and its tspan's), centered with
// text-anchor:middle so a generated column label is centered on its
// column whatever its width.
func labelTextStyle(src []byte) (string, error) {
	m := textElem.FindSubmatch(src)
	if m == nil {
		return "", errors.New("no <text> element")
	}
	style := ""
	if sm := styleAttr.FindSubmatch(m[1]); sm != nil {
		style = strings.TrimSuffix(string(sm[2]), ";")
	}
	if tm := tspanSty.FindSubmatch(m[2]); tm != nil {
		style += ";" + strings.TrimSuffix(string(tm[1]), ";")
	}
	return xmlAttr(style + ";text-anchor:middle"), nil
}

// insertAtRootEnd returns body with ports inserted before its closing
// </svg>, the xlink namespace declared on the root when the body lacks
// it (the shared groups reference their gradients through xlink:href),
// and checks the result parses as artwork.
func insertAtRootEnd(body, ports []byte) ([]byte, error) {
	at, err := rootEndOffset(body)
	if err != nil {
		return nil, fmt.Errorf("composing generated panel: chassis body: %w", err)
	}
	composed := make([]byte, 0, len(body)+len(ports)+64)
	head := body[:at]
	if !bytes.Contains(head, []byte("xmlns:xlink=")) {
		i := bytes.Index(head, []byte("<svg"))
		if i < 0 {
			return nil, errors.New("composing generated panel: chassis body: no <svg> root")
		}
		i += len("<svg")
		composed = append(composed, head[:i]...)
		composed = append(composed, ` xmlns:xlink="http://www.w3.org/1999/xlink"`...)
		composed = append(composed, head[i:]...)
	} else {
		composed = append(composed, head...)
	}
	composed = append(composed, ports...)
	composed = append(composed, body[at:]...)
	if _, err := artwork.Parse(composed); err != nil {
		return nil, fmt.Errorf("composing generated panel: %w", err)
	}
	return composed, nil
}

// rootEndOffset returns the byte offset of src's closing </svg> tag.
func rootEndOffset(src []byte) (int, error) {
	d := xml.NewDecoder(bytes.NewReader(src))
	depth := 0
	for {
		before := d.InputOffset()
		tok, err := d.Token()
		if err != nil {
			return 0, fmt.Errorf("finding root end: %w", err)
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return int(before), nil
			}
		}
	}
}

// num formats v for an SVG attribute: at most three decimals, no
// trailing zeros.
func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func xmlAttr(s string) string {
	return strings.NewReplacer(`&`, "&amp;", `<`, "&lt;", `"`, "&quot;").Replace(s)
}
