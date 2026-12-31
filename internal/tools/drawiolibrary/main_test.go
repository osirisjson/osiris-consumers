// This file builds the draw.io libraries from the repository's own
// artwork, so an SVG that cannot be parsed fails the tests, and checks
// how artwork is discovered.

package main

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// shapes decodes a library the way draw.io does, as XML whose text is
// JSON, and returns each shape's embedded SVG and its number of port
// connection points by title.
func shapes(t *testing.T, lib []byte) (svgs map[string]string, ports map[string]int) {
	t.Helper()
	var doc struct {
		Text string `xml:",chardata"`
	}
	if err := xml.Unmarshal(lib, &doc); err != nil {
		t.Fatalf("library is not XML: %v", err)
	}
	var list []struct{ XML, Title string }
	if err := json.Unmarshal([]byte(doc.Text), &list); err != nil {
		t.Fatalf("library text is not JSON: %v", err)
	}
	image := regexp.MustCompile(`image=data:image/svg\+xml,([A-Za-z0-9+/=]+);`)
	svgs, ports = map[string]string{}, map[string]int{}
	for _, s := range list {
		m := image.FindStringSubmatch(s.XML)
		if m == nil {
			t.Fatalf("%s: shape has no image", s.Title)
		}
		svg, err := base64.StdEncoding.DecodeString(m[1])
		if err != nil {
			t.Fatalf("%s: %v", s.Title, err)
		}
		svgs[s.Title] = string(svg)
		ports[s.Title] = strings.Count(s.XML, ",0,0,0]")
	}
	return svgs, ports
}

// TestRepositoryLibraries builds every library from the committed
// artwork: each SVG becomes one shape, a port cage becomes a connection
// point, and no shape keeps the placeholder serial number.
func TestRepositoryLibraries(t *testing.T) {
	repo := os.DirFS(filepath.Join("..", "..", ".."))
	families, err := findArtwork(repo)
	if err != nil {
		t.Fatal(err)
	}
	serial := regexp.MustCompile(`(?s)inkscape:label="chassis-model-serial"[^>]*>(.*?)</text>`)
	tag := regexp.MustCompile(`<[^>]*>`)
	allPorts := map[string]int{}
	var names []string
	for _, f := range families {
		names = append(names, f.fileName())
		lib, err := f.build(repo)
		if err != nil {
			t.Fatal(err)
		}
		svgs, ports := shapes(t, lib)
		if len(svgs) != len(f.files) {
			t.Errorf("%s: %d shapes, want one for each of %d SVGs", f.fileName(), len(svgs), len(f.files))
		}
		for title, svg := range svgs {
			allPorts[title] = ports[title]
			for _, m := range serial.FindAllStringSubmatch(svg, -1) {
				if text := strings.TrimSpace(tag.ReplaceAllString(m[1], "")); text != "" {
					t.Errorf("%s: serial = %q, want blank", title, text)
				}
			}
		}
	}
	for _, want := range []string{
		"osirisjson-cisco-apic-nexus-9k.xml",
		"osirisjson-cisco-catalyst-sd-wan-manager-catalyst-8200.xml",
		"osirisjson-cisco-nxos-nexus-9k.xml",
	} {
		if !strings.Contains(strings.Join(names, "\n"), want) {
			t.Errorf("no library %s in %v", want, names)
		}
	}
	for title, want := range map[string]int{
		"osiris-json-cisco-N9K-C93180YC-FX-front": 54,
		"osiris-json-cisco-N9K-C93180YC-FX-rear":  4,
		"osiris-json-cisco-N9K-C9300V-front":      64,
		"osiris-json-cisco-N9K-C9364C-front":      66,
		"osiris-json-cisco-N9K-C9364C-GX-front":   64,
		"osiris-json-cisco-N9K-X9732C-EX-front":   36,
	} {
		if got := allPorts[title]; got != want {
			t.Errorf("%s: %d port connection points, want %d", title, got, want)
		}
	}
}

func TestFindArtwork(t *testing.T) {
	svg := &fstest.MapFile{}
	got, err := findArtwork(fstest.MapFS{
		"internal/provider/network/acme/router/assets/drawio/x1/m2/b.svg": svg,
		"internal/provider/network/acme/router/assets/drawio/x1/m1/c.svg": svg,
		"internal/provider/network/acme/switch/assets/drawio/x1/a.svg":    svg,
		"internal/provider/network/acme/router/assets/README.md":          svg,
		"internal/provider/network/assets/drawio/shared/port.svg":         svg,
		"internal/render/brand/assets/logo.svg":                           svg,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].fileName() != "osirisjson-acme-router-x1.xml" || got[1].fileName() != "osirisjson-acme-switch-x1.xml" {
		t.Fatalf("families = %+v", got)
	}
	if f := got[0].files; len(f) != 2 || !strings.HasSuffix(f[0], "/b.svg") || !strings.HasSuffix(f[1], "/c.svg") {
		t.Errorf("files = %v, want b.svg then c.svg", f)
	}
}

func TestFindArtworkRejectsAnSVGOutsideAFamily(t *testing.T) {
	_, err := findArtwork(fstest.MapFS{"internal/provider/network/acme/assets/drawio/a.svg": &fstest.MapFile{}})
	if err == nil {
		t.Error("an SVG with no family directory was accepted")
	}
}

func TestRunReportsTheBrokenFile(t *testing.T) {
	const p = "internal/provider/network/acme/assets/drawio/x1/a.svg"
	err := run(fstest.MapFS{p: &fstest.MapFile{Data: []byte("<svg")}}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("err = %v, want it to name %s", err, p)
	}
}
