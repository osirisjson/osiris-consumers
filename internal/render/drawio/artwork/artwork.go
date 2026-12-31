// Package artwork reads an OSIRIS JSON hand-drawn device illustration
// (an Inkscape SVG) through its own layer names and renders it for
// draw.io: a per-document copy of the image, the connection points of
// its ports, and a draw.io shape library (library.go).
//
// The layer names (inkscape:label) are the contract between the
// artwork and this package, never an element's auto-generated id or a
// hand-derived coordinate:
//
//   - port-<key>-cage: a port's cage, the connector opening. Its
//     bounding-box center, composed through every ancestor transform,
//     is that port's connection point, and Render can recolor its
//     fill. <key> is whatever the artwork names the port by: a number
//     on a front panel ("1".."54"), a connector name on a rear one
//     ("management", "console"). A number may be zero-padded:
//     "port-01-cage" and "port-1-cage" both name port 1. A cage label
//     used by more than one element (a shared "port-bg-cage" backing
//     shape) names no single port and is ignored.
//   - any other labeled <text>: Render can replace its content (a
//     vendor package decides which labels it fills and how, such as
//     "chassis-model-serial").
//
// A redrawn illustration therefore needs no Go change as long as it
// keeps its labels.
package artwork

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
)

// Namespace URIs of the Inkscape and Sodipodi editor attributes and
// elements.
const (
	inkscapeNS = "http://www.inkscape.org/namespaces/inkscape"        // NOSONAR: XML namespace name, never requested
	sodipodiNS = "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd" // NOSONAR: XML namespace name, never requested
)

var (
	cageLabelRe = regexp.MustCompile(`^port-(.+)-cage$`)
	// cssIDRe is the id shape a cage needs to be addressable by a plain
	// CSS id selector without escaping.
	cssIDRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
)

// An Artwork is one parsed illustration. It is read-only after Parse
// and safe for concurrent use.
type Artwork struct {
	src []byte

	viewX, viewY, viewW, viewH float64

	cages map[string]Cage

	// styleAt is the byte offset just past the root <svg> start tag,
	// where Render inserts its <style>.
	styleAt int

	// texts maps a unique <text> label to its content range in src.
	texts map[string]byteRange

	// editorOnly are the Sodipodi elements (the editor's own view
	// state, such as sodipodi:namedview) Render leaves out.
	editorOnly []byteRange
}

// A Cage is one port-<key>-cage element: its id (the CSS selector
// Render recolors it with) and its center in viewBox units.
type Cage struct {
	ID     string
	CX, CY float64
}

type byteRange struct{ start, end int }

// Parse reads svg. It fails on malformed XML, a missing or invalid
// viewBox, an unsupported transform or path command on a cage, or a
// cage with no plain id: each is a defect in the artwork itself, for a
// test to catch, never something an OSIRIS JSON document can trigger.
func Parse(svg []byte) (*Artwork, error) {
	a := &Artwork{src: svg, cages: map[string]Cage{}, texts: map[string]byteRange{}}
	cageSeen := map[string]int{}
	textSeen := map[string]int{}

	type frame struct {
		m          affine
		textLabel  string
		start      int // byte offset of this element's start tag
		contentAt  int // byte offset just past its start tag
		editorOnly bool
	}
	var stack []frame

	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		before := int(dec.InputOffset())
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parsing artwork: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			parent := identity
			if len(stack) > 0 {
				parent = stack[len(stack)-1].m
			} else {
				if t.Name.Local != "svg" {
					return nil, fmt.Errorf("parsing artwork: root element is <%s>, want <svg>", t.Name.Local)
				}
				if err := a.readViewBox(t); err != nil {
					return nil, err
				}
				a.styleAt = int(dec.InputOffset())
			}
			own, err := parseTransform(attr(t, "", "transform"))
			if err != nil {
				return nil, fmt.Errorf("parsing artwork: %w", err)
			}
			m := parent.mul(own)
			label := attr(t, inkscapeNS, "label")
			f := frame{m: m, start: before, contentAt: int(dec.InputOffset()), editorOnly: t.Name.Space == sodipodiNS}
			if t.Name.Local == "text" && label != "" {
				f.textLabel = label
				textSeen[label]++
			}
			stack = append(stack, f)

			if sm := cageLabelRe.FindStringSubmatch(label); sm != nil {
				key := canonicalKey(sm[1])
				cageSeen[key]++
				minX, minY, maxX, maxY, err := localBBox(t)
				if err != nil {
					return nil, fmt.Errorf("parsing artwork: %s: %w", label, err)
				}
				id := attr(t, "", "id")
				if !cssIDRe.MatchString(id) {
					return nil, fmt.Errorf("parsing artwork: %s: id %q is not a plain CSS identifier", label, id)
				}
				bx0, by0, bx1, by1 := m.bbox(minX, minY, maxX, maxY)
				a.cages[key] = Cage{ID: id, CX: (bx0 + bx1) / 2, CY: (by0 + by1) / 2}
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("parsing artwork: unbalanced end element")
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.textLabel != "" {
				a.texts[top.textLabel] = byteRange{start: top.contentAt, end: before}
			}
			if top.editorOnly && (len(stack) == 0 || !stack[len(stack)-1].editorOnly) {
				a.editorOnly = append(a.editorOnly, byteRange{start: top.start, end: int(dec.InputOffset())})
			}
		}
	}
	for key, n := range cageSeen {
		if n > 1 {
			delete(a.cages, key)
		}
	}
	for label, n := range textSeen {
		if n > 1 {
			delete(a.texts, label)
		}
	}
	if a.viewW <= 0 || a.viewH <= 0 {
		return nil, errors.New("parsing artwork: no root <svg> viewBox")
	}
	return a, nil
}

func (a *Artwork) readViewBox(root xml.StartElement) error {
	fields := strings.FieldsFunc(attr(root, "", "viewBox"), func(r rune) bool { return r == ' ' || r == ',' })
	if len(fields) != 4 {
		return errors.New("parsing artwork: root <svg> has no four-value viewBox")
	}
	var v [4]float64
	for i, f := range fields {
		n, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return fmt.Errorf("parsing artwork: viewBox: %w", err)
		}
		v[i] = n
	}
	a.viewX, a.viewY, a.viewW, a.viewH = v[0], v[1], v[2], v[3]
	if a.viewW <= 0 || a.viewH <= 0 {
		return errors.New("parsing artwork: viewBox has a non-positive size")
	}
	return nil
}

// canonicalKey is the key a cage is stored and looked up under: a
// numeric key without leading zeros, so "port-01-cage" and
// "port-1-cage" name the same port 1; any other key as is.
func canonicalKey(key string) string {
	if n, err := strconv.Atoi(key); err == nil && n >= 0 && strings.TrimLeft(key, "0123456789") == "" {
		return strconv.Itoa(n)
	}
	return key
}

// Size returns the artwork's viewBox width and height.
func (a *Artwork) Size() (w, h float64) { return a.viewW, a.viewH }

// Cage returns the port-<key>-cage the artwork draws, if any.
func (a *Artwork) Cage(key string) (Cage, bool) {
	c, ok := a.cages[canonicalKey(key)]
	return c, ok
}

// HasText reports whether the artwork carries exactly one <text>
// labeled label.
func (a *Artwork) HasText(label string) bool {
	_, ok := a.texts[label]
	return ok
}

// CageKeys returns every cage key, numeric keys first in numeric order,
// then the rest in byte order.
func (a *Artwork) CageKeys() []string {
	keys := make([]string, 0, len(a.cages))
	for k := range a.cages {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ni, ei := strconv.Atoi(keys[i])
		nj, ej := strconv.Atoi(keys[j])
		switch {
		case ei == nil && ej == nil:
			return ni < nj
		case ei == nil:
			return true
		case ej == nil:
			return false
		default:
			return keys[i] < keys[j]
		}
	})
	return keys
}

// Anchor returns the fractional (0..1) position of cage key's center
// within the illustration, or ok=false when the artwork draws no such
// cage.
func (a *Artwork) Anchor(key string) (fx, fy float64, ok bool) {
	c, ok := a.cages[canonicalKey(key)]
	if !ok {
		return 0, 0, false
	}
	return (c.CX - a.viewX) / a.viewW, (c.CY - a.viewY) / a.viewH, true
}

// ConnectionPoints returns a draw.io "points=" style value: the
// sixteen perimeter points draw.io gives a plain shape, then one fixed,
// non-perimeter point at the center of every cage, in CageKeys order,
// so a person editing the diagram can snap an edge onto a real port.
func (a *Artwork) ConnectionPoints() string {
	var b strings.Builder
	b.WriteString("[")
	for i, p := range perimeterPoints {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("[" + fnum(p[0]) + "," + fnum(p[1]) + ",1,0,0]")
	}
	for _, k := range a.CageKeys() {
		fx, fy, _ := a.Anchor(k)
		b.WriteString(",[" + fnum(fx) + "," + fnum(fy) + ",0,0,0]")
	}
	b.WriteString("]")
	return b.String()
}

var perimeterPoints = [][2]float64{
	{0, 0}, {0.25, 0}, {0.5, 0}, {0.75, 0}, {1, 0},
	{1, 0.25}, {1, 0.5}, {1, 0.75},
	{1, 1}, {0.75, 1}, {0.5, 1}, {0.25, 1}, {0, 1},
	{0, 0.75}, {0, 0.5}, {0, 0.25},
}

// fnum formats a 0..1 fraction with at most six decimals.
func fnum(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
}

// Render returns a copy of the artwork with each labeled <text> in
// texts set to its value (XML-escaped, used verbatim: case and any
// "absent" policy belong to the caller) and each cage in fills (cage
// key -> CSS color) recolored through one <style> rule per cage,
// sorted by element id. Labels and keys the artwork does not carry
// are skipped. The editor's own view state (Sodipodi elements) is left
// out; everything else, including the artwork's own metadata, is kept
// byte for byte.
func (a *Artwork) Render(texts, fills map[string]string) []byte {
	type splice struct {
		at   byteRange
		with string
	}
	var edits []splice
	for _, r := range a.editorOnly {
		edits = append(edits, splice{at: r})
	}
	for label, value := range texts {
		if r, ok := a.texts[label]; ok {
			var b strings.Builder
			_ = xml.EscapeText(&b, []byte(value))
			edits = append(edits, splice{at: r, with: b.String()})
		}
	}

	type rule struct{ id, color string }
	var rules []rule
	for key, color := range fills {
		if c, ok := a.cages[canonicalKey(key)]; ok {
			rules = append(rules, rule{id: c.ID, color: color})
		}
	}
	if len(rules) > 0 {
		sort.Slice(rules, func(i, j int) bool { return rules[i].id < rules[j].id })
		var b strings.Builder
		b.WriteString(`<style type="text/css">`)
		for _, r := range rules {
			b.WriteString("#" + r.id + "{fill:" + cssColor(r.color) + " !important}")
		}
		b.WriteString(`</style>`)
		edits = append(edits, splice{at: byteRange{a.styleAt, a.styleAt}, with: b.String()})
	}

	// An insertion (start == end) sorts before a removal starting at the
	// same offset, such as the <style> placed right where an editor-only
	// element begins.
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].at.start != edits[j].at.start {
			return edits[i].at.start < edits[j].at.start
		}
		return edits[i].at.end < edits[j].at.end
	})
	var out bytes.Buffer
	out.Grow(len(a.src) + 64*len(rules))
	pos := 0
	for _, e := range edits {
		if e.at.start < pos {
			continue // nested inside an edit already applied.
		}
		out.Write(a.src[pos:e.at.start])
		out.WriteString(e.with)
		pos = e.at.end
	}
	out.Write(a.src[pos:])
	return out.Bytes()
}

var cssColorRe = regexp.MustCompile(`^(#[0-9A-Fa-f]{3,8}|[A-Za-z]+)$`)

// cssColor passes a hex or named color through and drops anything
// else, so a caller's value can never break out of the style rule.
func cssColor(c string) string {
	if cssColorRe.MatchString(c) {
		return c
	}
	return "inherit"
}

// attr returns start's attribute space:local, or "" when absent.
func attr(start xml.StartElement, space, local string) string {
	for _, at := range start.Attr {
		if at.Name.Space == space && at.Name.Local == local {
			return at.Value
		}
	}
	return ""
}

// localBBox returns a cage element's bounding box in its own user
// space, before its own transform: a <rect> from x/y/width/height, a
// <path> from every point in its d (control points included, a cage
// is a rounded rectangle whose control points never leave its outline
// box), a <circle>/<ellipse> from its center and radii.
func localBBox(el xml.StartElement) (minX, minY, maxX, maxY float64, err error) {
	num := func(name string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSuffix(attr(el, "", name), "px"), 64)
		return v
	}
	switch el.Name.Local {
	case "rect":
		x, y := num("x"), num("y")
		return x, y, x + num("width"), y + num("height"), nil
	case "circle":
		cx, cy, r := num("cx"), num("cy"), num("r")
		return cx - r, cy - r, cx + r, cy + r, nil
	case "ellipse":
		cx, cy, rx, ry := num("cx"), num("cy"), num("rx"), num("ry")
		return cx - rx, cy - ry, cx + rx, cy + ry, nil
	case "path":
		return pathBBox(attr(el, "", "d"))
	default:
		return 0, 0, 0, 0, fmt.Errorf("unsupported cage element <%s>", el.Name.Local)
	}
}

// affine is the SVG matrix(a,b,c,d,e,f):
//
//	x' = a*x + c*y + e
//	y' = b*x + d*y + f
type affine [6]float64

var identity = affine{1, 0, 0, 1, 0, 0}

// mul returns m applied after n (m * n): a point is transformed by n
// first, then by m, the order an SVG parent/child chain composes in.
func (m affine) mul(n affine) affine {
	return affine{
		m[0]*n[0] + m[2]*n[1],
		m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3],
		m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4],
		m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// bbox transforms the box's four corners and returns their bounding
// box, correct under the negative scales an artwork uses to mirror a
// port pair.
func (m affine) bbox(x0, y0, x1, y1 float64) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		x, y := m.apply(p[0], p[1])
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	return minX, minY, maxX, maxY
}

var transformFnRe = regexp.MustCompile(`([a-zA-Z]+)\s*\(([^)]*)\)`)

// parseTransform parses an SVG transform list (matrix, translate,
// scale, rotate, skewX, skewY), composed left to right.
func parseTransform(s string) (affine, error) {
	m := identity
	if strings.TrimSpace(s) == "" {
		return m, nil
	}
	for _, fn := range transformFnRe.FindAllStringSubmatch(s, -1) {
		args, err := parseNumbers(fn[2])
		if err != nil {
			return m, fmt.Errorf("transform %q: %w", s, err)
		}
		var t affine
		switch {
		case fn[1] == "matrix" && len(args) == 6:
			t = affine{args[0], args[1], args[2], args[3], args[4], args[5]}
		case fn[1] == "translate" && len(args) == 1:
			t = affine{1, 0, 0, 1, args[0], 0}
		case fn[1] == "translate" && len(args) == 2:
			t = affine{1, 0, 0, 1, args[0], args[1]}
		case fn[1] == "scale" && len(args) == 1:
			t = affine{args[0], 0, 0, args[0], 0, 0}
		case fn[1] == "scale" && len(args) == 2:
			t = affine{args[0], 0, 0, args[1], 0, 0}
		case fn[1] == "rotate" && (len(args) == 1 || len(args) == 3):
			r := args[0] * math.Pi / 180
			t = affine{math.Cos(r), math.Sin(r), -math.Sin(r), math.Cos(r), 0, 0}
			if len(args) == 3 {
				cx, cy := args[1], args[2]
				t = affine{1, 0, 0, 1, cx, cy}.mul(t).mul(affine{1, 0, 0, 1, -cx, -cy})
			}
		case fn[1] == "skewX" && len(args) == 1:
			t = affine{1, 0, math.Tan(args[0] * math.Pi / 180), 1, 0, 0}
		case fn[1] == "skewY" && len(args) == 1:
			t = affine{1, math.Tan(args[0] * math.Pi / 180), 0, 1, 0, 0}
		default:
			return m, fmt.Errorf("unsupported transform %s(%s)", fn[1], fn[2])
		}
		m = m.mul(t)
	}
	return m, nil
}

// pathBBox returns the bounding box of every absolute point (end and
// control points) a path's d visits. Arcs contribute their end point
// only; no cage outline uses one.
func pathBBox(d string) (minX, minY, maxX, maxY float64, err error) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	add := func(x, y float64) {
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}

	toks, err := pathTokens(d)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	var x, y, startX, startY float64
	var cmd byte
	i := 0
	next := func(n int) ([]float64, error) {
		if i+n > len(toks) {
			return nil, fmt.Errorf("path command %c is missing arguments", cmd)
		}
		out := make([]float64, n)
		for k := range n {
			if toks[i+k].cmd != 0 {
				return nil, fmt.Errorf("path command %c is missing arguments", cmd)
			}
			out[k] = toks[i+k].num
		}
		i += n
		return out, nil
	}
	for i < len(toks) {
		if toks[i].cmd != 0 {
			cmd = toks[i].cmd
			i++
			if cmd == 'Z' || cmd == 'z' {
				x, y = startX, startY
				continue
			}
		} else if cmd == 0 {
			return 0, 0, 0, 0, errors.New("path data does not start with a command")
		}
		rel := cmd >= 'a'
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = x, y
		}
		switch cmd | 0x20 {
		case 'm', 'l', 't':
			a, err := next(2)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			x, y = ox+a[0], oy+a[1]
			if cmd|0x20 == 'm' {
				startX, startY = x, y
				// Further pairs after a moveto are implicit linetos.
				cmd -= 'M' - 'L'
			}
		case 'h':
			a, err := next(1)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			x = ox + a[0]
		case 'v':
			a, err := next(1)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			y = oy + a[0]
		case 'c':
			a, err := next(6)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			add(ox+a[0], oy+a[1])
			add(ox+a[2], oy+a[3])
			x, y = ox+a[4], oy+a[5]
		case 's', 'q':
			a, err := next(4)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			add(ox+a[0], oy+a[1])
			x, y = ox+a[2], oy+a[3]
		case 'a':
			a, err := next(7)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			x, y = ox+a[5], oy+a[6]
		default:
			return 0, 0, 0, 0, fmt.Errorf("unsupported path command %c", cmd)
		}
		add(x, y)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0, errors.New("empty path data")
	}
	return minX, minY, maxX, maxY, nil
}

// pathToken is one path-data command letter (cmd != 0) or number.
type pathToken struct {
	cmd byte
	num float64
}

var pathNumRe = regexp.MustCompile(`^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?`)

func pathTokens(d string) ([]pathToken, error) {
	var out []pathToken
	for i := 0; i < len(d); {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r':
			i++
		case (c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') && c != 'e' && c != 'E':
			out = append(out, pathToken{cmd: c})
			i++
		default:
			m := pathNumRe.FindString(d[i:])
			if m == "" {
				return nil, fmt.Errorf("unexpected %q in path data", c)
			}
			v, err := strconv.ParseFloat(m, 64)
			if err != nil {
				return nil, fmt.Errorf("path data: %w", err)
			}
			out = append(out, pathToken{num: v})
			i += len(m)
		}
	}
	return out, nil
}

// parseNumbers splits a transform's argument list.
func parseNumbers(s string) ([]float64, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' })
	out := make([]float64, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}
