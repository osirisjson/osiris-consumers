// This file writes a draw.io shape library (the <mxlibrary> file
// draw.io opens through File > Open Library) from parsed artwork: one
// image shape per illustration, its connection points on every port
// cage (ConnectionPoints), so a person drawing by hand snaps an edge
// onto the same port centers the generated topology uses.

package artwork

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/render/drawio"
)

// DataURI returns svg as a draw.io image data URI: the base64 payload
// directly after the comma, with no ";base64" marker, since ";" ends a
// draw.io style value (the same form drawio.LogoStyle uses).
func DataURI(svg []byte) string {
	return "data:image/svg+xml," + base64.StdEncoding.EncodeToString(svg)
}

// ImageStyle returns the draw.io style of an image shape showing svg
// with points as its connection points (ConnectionPoints; empty for
// none).
func ImageStyle(svg []byte, points string) string {
	s := "shape=image;verticalLabelPosition=bottom;labelBackgroundColor=default;verticalAlign=top;aspect=fixed;imageAspect=0;editableCssRules=.*;image=" + DataURI(svg) + ";"
	if points != "" {
		s += "points=" + points + ";"
	}
	return s
}

// A LibraryEntry is one shape in a library: Title is the name draw.io
// shows for it, Art the illustration, Width the width it is dropped
// onto a diagram at (its height follows the artwork's own aspect
// ratio), and Texts the labeled text layers to replace, as in
// [Artwork.Render] (for example "" to blank a placeholder serial).
type LibraryEntry struct {
	Title string
	Art   *Artwork
	Width float64
	Texts map[string]string
}

// libraryShape is one <mxlibrary> JSON element, in the field order
// draw.io itself writes.
type libraryShape struct {
	XML    string  `json:"xml"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Aspect string  `json:"aspect"`
	Title  string  `json:"title"`
}

// WriteLibrary writes entries, in the order given, as a draw.io
// library to w. Each shape embeds its artwork exactly as Render
// returns it with no texts or fills (the illustration as drawn, minus
// the editor's own view state), so the same artwork always produces
// the same bytes. A non-empty comment (such as a project, authorship
// and license notice) is written as an XML comment inside <mxlibrary>,
// after the JSON: draw.io reads only the element's text content, which
// excludes comments, so the library loads exactly as without it. comment
// must not contain "--" or end with "-", which an XML comment forbids.
func WriteLibrary(w io.Writer, comment string, entries []LibraryEntry) error {
	if strings.Contains(comment, "--") || strings.HasSuffix(comment, "-") {
		return fmt.Errorf(`writing draw.io library: comment contains "--" or ends with "-"`)
	}
	shapes := make([]libraryShape, len(entries))
	for i, e := range entries {
		if e.Art == nil || e.Width <= 0 {
			return fmt.Errorf("writing draw.io library: entry %q has no artwork or width", e.Title)
		}
		vw, vh := e.Art.Size()
		h := round2(e.Width * vh / vw)
		cell := `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>` +
			`<mxCell id="2" parent="1" style="` + drawio.Attr(ImageStyle(e.Art.Render(e.Texts, nil), e.Art.ConnectionPoints())) + `" value="" vertex="1">` +
			`<mxGeometry width="` + ftoa(e.Width) + `" height="` + ftoa(h) + `" as="geometry"/></mxCell></root></mxGraphModel>`
		shapes[i] = libraryShape{XML: cell, W: e.Width, H: h, Aspect: "fixed", Title: e.Title}
	}

	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(shapes); err != nil {
		return fmt.Errorf("writing draw.io library: %w", err)
	}
	// draw.io reads a library by parsing the file as XML and then its
	// text content as JSON, so the JSON is XML-escaped as a whole, never
	// the other way round.
	text := drawio.Text(string(bytes.TrimRight(body.Bytes(), "\n")))
	if comment != "" {
		text += "\n<!--\n" + comment + "\n-->\n"
	}
	if _, err := io.WriteString(w, "<mxlibrary>"+text+"</mxlibrary>\n"); err != nil {
		return fmt.Errorf("writing draw.io library: %w", err)
	}
	return nil
}

func round2(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 2, 64), 64)
	return r
}

func ftoa(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
