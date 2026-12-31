// This file keeps the committed draw.io libraries (library.go) in step
// with the SVGs they are generated from. Regenerate with go generate
// (or go test -run TestDrawioLibrariesUpToDate -update) and review the
// diff.
package nxos

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
)

var updateLibraries = flag.Bool("update", false, "rewrite the draw.io libraries under assets/drawio/")

func TestDrawioLibrariesUpToDate(t *testing.T) {
	for _, family := range drawioLibraryFamilies() {
		t.Run(family, func(t *testing.T) {
			var buf bytes.Buffer
			if err := writeDrawioLibrary(&buf, family); err != nil {
				t.Fatalf("writeDrawioLibrary: %v", err)
			}
			path := drawioLibraryPath(family)
			if *updateLibraries {
				if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
					t.Fatalf("writing %s: %v", path, err)
				}
				return
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading %s (run: go generate ./internal/provider/network/cisco/nxos): %v", path, err)
			}
			if !bytes.Equal(got, buf.Bytes()) {
				t.Errorf("%s does not match its SVGs; run go generate ./internal/provider/network/cisco/nxos and review the diff", path)
			}
		})
	}
}

// TestDrawioLibraryCarriesEveryPort proves the generated library holds
// every confirmed model's shapes, a rear one only where the model has a
// rear illustration, and that each shape gives every uniquely labeled
// port cage a connection point besides the 16 perimeter points every
// shape has.
func TestDrawioLibraryCarriesEveryPort(t *testing.T) {
	var buf bytes.Buffer
	if err := writeDrawioLibrary(&buf, "nexus-9k"); err != nil {
		t.Fatalf("writeDrawioLibrary: %v", err)
	}
	lib := buf.String()
	tests := []struct {
		model               string
		frontPorts, rear    int
		hasRearIllustration bool
	}{
		{"N9K-C93180YC-FX", 54, 4, true},
		{"N9K-C9300v", 64, 0, false},
		{"N9K-C9364C", 66, 0, false},
		{"N9K-C9364C-GX", 64, 0, false},
	}
	panels, err := confirmedPanels()
	if err != nil {
		t.Fatalf("confirmedPanels: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			front := `"title": "osiris-json-cisco-` + tt.model + `-front"`
			rear := `"title": "osiris-json-cisco-` + tt.model + `-rear"`
			if !strings.Contains(lib, front) {
				t.Errorf("library has no %s front shape", tt.model)
			}
			if got := strings.Contains(lib, rear); got != tt.hasRearIllustration {
				t.Errorf("library has a %s rear shape = %v, want %v", tt.model, got, tt.hasRearIllustration)
			}
			p := panels[tt.model]
			if got := strings.Count(p.Front.ConnectionPoints(), ",0,0,0]"); got != tt.frontPorts {
				t.Errorf("front port connection points = %d, want %d", got, tt.frontPorts)
			}
			if p.Rear == nil {
				return
			}
			if got := strings.Count(p.Rear.ConnectionPoints(), ",0,0,0]"); got != tt.rear {
				t.Errorf("rear port connection points = %d, want %d", got, tt.rear)
			}
		})
	}
}

// TestDrawioLibraryBlanksPlaceholderSerial proves no library shape
// carries its artwork's own placeholder serial: every chassis-model-
// serial layer a shape draws is left empty, since a shape dropped from
// the library describes no particular switch.
func TestDrawioLibraryBlanksPlaceholderSerial(t *testing.T) {
	var buf bytes.Buffer
	if err := writeDrawioLibrary(&buf, "nexus-9k"); err != nil {
		t.Fatalf("writeDrawioLibrary: %v", err)
	}
	svgs := embeddedPanelSVGs(t, buf.String())
	serials := regexp.MustCompile(`(?s)inkscape:label="`+modelSerialLayer+`"[^>]*>(.*?)</text>`).FindAllStringSubmatch(svgs, -1)
	if len(serials) != 4 {
		t.Fatalf("serial layers = %d, want 4 (one per front shape)", len(serials))
	}
	tags := regexp.MustCompile(`<[^>]*>`)
	for _, m := range serials {
		if text := strings.TrimSpace(tags.ReplaceAllString(m[1], "")); text != "" {
			t.Errorf("library shape serial = %q, want blank", text)
		}
	}
}
