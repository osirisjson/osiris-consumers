// This file tests the artwork package on a small synthetic SVG:
// transform composition and path bounding boxes, Render's text and
// cage-color splicing, connection points, and the draw.io library
// round trip (XML, then JSON, then the embedded mxGraphModel).
package artwork

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"strings"
	"testing"
)

const synthetic = `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd" width="200" height="100" viewBox="0 0 200 100"><sodipodi:namedview id="nv" inkscape:zoom="1.5"><inkscape:grid id="g"/></sodipodi:namedview>
  <text id="t1" inkscape:label="chassis-model-label">PLACEHOLDER MODEL</text>
  <text id="t2" inkscape:label="chassis-model-serial">ABCDE12345</text>
  <text id="t3" inkscape:label="twice">a</text>
  <text id="t4" inkscape:label="twice">b</text>
  <g transform="translate(100,0)">
    <g transform="matrix(-1,0,0,-1,50,80)">
      <path id="cage-a" inkscape:label="port-1-cage" d="m 10,10 h 20 c 0,0 0,10 0,20 H 10 z" />
    </g>
    <rect id="cage-b" inkscape:label="port-10-cage" x="0" y="0" width="10" height="10" transform="scale(2) translate(5,10)" />
    <circle id="cage-c" inkscape:label="port-management-cage" cx="-50" cy="50" r="5" />
    <rect id="bg1" inkscape:label="port-bg-cage" x="0" y="0" width="1" height="1" />
    <rect id="bg2" inkscape:label="port-bg-cage" x="5" y="5" width="1" height="1" />
  </g>
</svg>`

func parseSynthetic(t *testing.T) *Artwork {
	t.Helper()
	a, err := Parse([]byte(synthetic))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return a
}

func TestParseComposesTransforms(t *testing.T) {
	a := parseSynthetic(t)
	cases := []struct {
		key    string
		id     string
		cx, cy float64
	}{
		// Local box (10,10)-(30,30), mirrored about (25,40) by the
		// inner matrix -> (20,50)-(40,70), then translated by 100.
		{"1", "cage-a", 130, 60},
		// Local box (0,0)-(10,10), translate(5,10) then scale(2) ->
		// (10,20)-(30,40), then translated by 100.
		{"10", "cage-b", 120, 30},
		{"management", "cage-c", 50, 50},
	}
	for _, c := range cases {
		got, ok := a.Cage(c.key)
		if !ok {
			t.Fatalf("cage %q not found", c.key)
		}
		if got.ID != c.id || math.Abs(got.CX-c.cx) > 1e-9 || math.Abs(got.CY-c.cy) > 1e-9 {
			t.Errorf("cage %q = %+v, want id %s center (%v, %v)", c.key, got, c.id, c.cx, c.cy)
		}
	}
	if _, ok := a.Cage("bg"); ok {
		t.Error("a cage label used twice (port-bg-cage) should not resolve to a port")
	}
	if a.HasText("twice") {
		t.Error("a text label used twice should not be replaceable")
	}
	if got := strings.Join(a.CageKeys(), ","); got != "1,10,management" {
		t.Errorf("CageKeys = %s, want numeric keys in numeric order, then names", got)
	}
	fx, fy, ok := a.Anchor("1")
	if !ok || math.Abs(fx-0.65) > 1e-9 || math.Abs(fy-0.6) > 1e-9 {
		t.Errorf("Anchor(1) = (%v, %v, %v), want (0.65, 0.6, true)", fx, fy, ok)
	}
}

func TestParseRejectsDefects(t *testing.T) {
	const ns = `xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" viewBox="0 0 1 1"`
	for name, svg := range map[string]string{
		"malformed":       `<svg viewBox="0 0 1 1"><g></svg>`,
		"no viewBox":      `<svg><rect/></svg>`,
		"not svg root":    `<html viewBox="0 0 1 1"/>`,
		"bad transform":   `<svg ` + ns + `><rect id="a" inkscape:label="port-1-cage" transform="perspective(2)"/></svg>`,
		"cage without id": `<svg ` + ns + `><rect inkscape:label="port-1-cage"/></svg>`,
		"bad path":        `<svg ` + ns + `><path id="a" inkscape:label="port-1-cage" d="m 1"/></svg>`,
	} {
		if _, err := Parse([]byte(svg)); err == nil {
			t.Errorf("%s: Parse succeeded, want an error", name)
		}
	}
}

func TestRender(t *testing.T) {
	a := parseSynthetic(t)
	svg := string(a.Render(
		map[string]string{"chassis-model-label": "NEXUS <&>", "chassis-model-serial": "TST0000001", "missing": "x"},
		map[string]string{"10": "#b85450", "1": "#82b366", "99": "#ff8000", "management": `red}*{x`},
	))
	for _, want := range []string{
		`inkscape:label="chassis-model-label">NEXUS &lt;&amp;&gt;</text>`,
		`inkscape:label="chassis-model-serial">TST0000001</text>`,
		`<style type="text/css">#cage-a{fill:#82b366 !important}#cage-b{fill:#b85450 !important}#cage-c{fill:inherit !important}</style>`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("rendered artwork is missing %q", want)
		}
	}
	if strings.Contains(svg, "#ff8000") {
		t.Error("a fill for a cage the artwork does not draw was rendered")
	}
	if strings.Contains(svg, "namedview") {
		t.Error("the editor's own view state was not removed")
	}
	assertWellFormed(t, svg)

	plain := string(a.Render(nil, nil))
	if !strings.Contains(plain, "ABCDE12345") || strings.Contains(plain, "<style") || strings.Contains(plain, "namedview") {
		t.Error("Render(nil, nil) should keep the artwork as drawn, minus the editor view state")
	}
}

func TestConnectionPoints(t *testing.T) {
	got := parseSynthetic(t).ConnectionPoints()
	if !strings.HasPrefix(got, "[[0,0,1,0,0],[0.25,0,1,0,0],") {
		t.Errorf("ConnectionPoints does not start with the perimeter points: %s", got)
	}
	if !strings.HasSuffix(got, ",[0.65,0.6,0,0,0],[0.6,0.3,0,0,0],[0.25,0.5,0,0,0]]") {
		t.Errorf("ConnectionPoints does not end with the cage centers in CageKeys order: %s", got)
	}
}

func TestWriteLibraryRoundTrip(t *testing.T) {
	a := parseSynthetic(t)
	var buf bytes.Buffer
	const notice = "OSIRIS JSON test library\nSPDX-License-Identifier: Apache-2.0"
	if err := WriteLibrary(&buf, notice, []LibraryEntry{{Title: "LAB-SW01 front", Art: a, Width: 1000}}); err != nil {
		t.Fatalf("WriteLibrary: %v", err)
	}

	// draw.io: XML first, then the text content as JSON. Text content
	// excludes comments, so the notice never reaches the JSON parser.
	if !strings.HasPrefix(buf.String(), "<mxlibrary>[") {
		t.Error("library does not start with <mxlibrary>[")
	}
	var lib struct {
		XMLName xml.Name `xml:"mxlibrary"`
		Text    string   `xml:",chardata"`
		Comment string   `xml:",comment"`
	}
	if err := xml.Unmarshal(buf.Bytes(), &lib); err != nil {
		t.Fatalf("library is not well-formed XML: %v", err)
	}
	if strings.TrimSpace(lib.Comment) != notice {
		t.Errorf("library comment = %q, want %q", lib.Comment, notice)
	}
	var shapes []struct {
		XML    string  `json:"xml"`
		W      float64 `json:"w"`
		H      float64 `json:"h"`
		Aspect string  `json:"aspect"`
		Title  string  `json:"title"`
	}
	if err := json.Unmarshal([]byte(lib.Text), &shapes); err != nil {
		t.Fatalf("library text is not JSON: %v", err)
	}
	if len(shapes) != 1 || shapes[0].Title != "LAB-SW01 front" || shapes[0].W != 1000 || shapes[0].Aspect != "fixed" {
		t.Fatalf("shapes = %+v", shapes)
	}

	var model struct {
		Cells []struct {
			Style string `xml:"style,attr"`
			Geom  struct {
				W float64 `xml:"width,attr"`
				H float64 `xml:"height,attr"`
			} `xml:"mxGeometry"`
		} `xml:"root>mxCell"`
	}
	if err := xml.Unmarshal([]byte(shapes[0].XML), &model); err != nil {
		t.Fatalf("shape xml is not an mxGraphModel: %v", err)
	}
	cell := model.Cells[len(model.Cells)-1]
	if cell.Geom.W != 1000 || cell.Geom.H != 500 {
		t.Errorf("geometry = %vx%v, want 1000x500 (the artwork's 2:1 aspect)", cell.Geom.W, cell.Geom.H)
	}
	if !strings.Contains(cell.Style, "points="+a.ConnectionPoints()+";") {
		t.Error("shape style does not carry the cage connection points")
	}
	m := regexp.MustCompile(`image=data:image/svg\+xml,([A-Za-z0-9+/=]+);`).FindStringSubmatch(cell.Style)
	if m == nil {
		t.Fatal("shape style has no embedded image")
	}
	img, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil || !bytes.Equal(img, a.Render(nil, nil)) {
		t.Error("embedded image is not the artwork as Render(nil, nil) returns it")
	}

	var again bytes.Buffer
	_ = WriteLibrary(&again, notice, []LibraryEntry{{Title: "LAB-SW01 front", Art: a, Width: 1000}})
	if !bytes.Equal(buf.Bytes(), again.Bytes()) {
		t.Error("WriteLibrary is not deterministic")
	}
}

func TestWriteLibraryRejectsIncompleteEntry(t *testing.T) {
	if err := WriteLibrary(io.Discard, "", []LibraryEntry{{Title: "x"}}); err == nil {
		t.Error("WriteLibrary accepted an entry with no artwork")
	}
}

func TestWriteLibraryRejectsMalformedComment(t *testing.T) {
	entries := []LibraryEntry{{Title: "x", Art: parseSynthetic(t), Width: 100}}
	for _, c := range []string{"a -- b", "ends with -", "-->"} {
		if err := WriteLibrary(io.Discard, c, entries); err == nil {
			t.Errorf("WriteLibrary accepted comment %q", c)
		}
	}
}

func assertWellFormed(t *testing.T, svg string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("rendered artwork is not well-formed XML: %v", err)
		}
	}
}

// TestZeroPaddedCageKeys: "port-01-cage" is port 1, found, anchored and
// colored by either spelling; "port-0-cage" stays 0 and a non-numeric
// key is kept as is.
func TestZeroPaddedCageKeys(t *testing.T) {
	a, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" viewBox="0 0 100 10">` +
		`<rect id="a" inkscape:label="port-01-cage" x="0" y="0" width="10" height="10"/>` +
		`<rect id="b" inkscape:label="port-10-cage" x="20" y="0" width="10" height="10"/>` +
		`<rect id="c" inkscape:label="port-00-cage" x="40" y="0" width="10" height="10"/>` +
		`<rect id="d" inkscape:label="port-mgmt0-cage" x="60" y="0" width="10" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(a.CageKeys(), ","); got != "0,1,10,mgmt0" {
		t.Errorf("CageKeys = %s", got)
	}
	for _, key := range []string{"1", "01", "001"} {
		if fx, _, ok := a.Anchor(key); !ok || fx != 0.05 {
			t.Errorf("Anchor(%q) = %v, %v", key, fx, ok)
		}
	}
	if c, ok := a.Cage("10"); !ok || c.ID != "b" {
		t.Errorf("Cage(10) = %+v, %v", c, ok)
	}
	if !strings.Contains(string(a.Render(nil, map[string]string{"01": "#006600"})), "#a{fill:#006600") {
		t.Error("a zero-padded fill key did not color port 1")
	}
}
