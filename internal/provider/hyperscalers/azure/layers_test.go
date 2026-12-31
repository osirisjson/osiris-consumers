// This file tests the per-connection-type draw.io layers: every line
// sits in the layer named after its connection's literal type, every
// layer holds at least one line, and resources stay on the base layer.

package azure

import (
	"bytes"
	"context"
	"encoding/xml"
	"slices"
	"sort"
	"testing"
)

type mxCell struct {
	ID     string `xml:"id,attr"`
	Value  string `xml:"value,attr"`
	Parent string `xml:"parent,attr"`
	Edge   string `xml:"edge,attr"`
}

func renderCells(t *testing.T, fixture string) ([]mxCell, *TopologyRenderer) {
	t.Helper()
	doc, g, m := loadFixture(t, fixture)
	r := NewTopologyRenderer(m, g, doc.Metadata, fixedTime)
	var out bytes.Buffer
	if err := r.Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cells []mxCell `xml:"diagram>mxGraphModel>root>mxCell"`
	}
	if err := xml.Unmarshal(out.Bytes(), &file); err != nil {
		t.Fatalf("not well-formed XML: %v", err)
	}
	return file.Cells, r
}

func TestEdgesAreLayeredByConnectionType(t *testing.T) {
	cells, r := renderCells(t, hubFixture)
	layers := map[string]string{} // id -> name
	var names []string
	for _, c := range cells {
		if c.Parent == "0" && c.ID != "1" {
			layers[c.ID] = c.Value
			names = append(names, c.Value)
		}
		if c.ID == "1" && c.Value != "Resources" {
			t.Errorf("base layer name = %q", c.Value)
		}
	}
	if !sort.StringsAreSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Fatalf("layer names not sorted and unique: %v", names)
	}
	modelTypes := map[string]bool{}
	for _, e := range r.model.Edges {
		modelTypes[e.Type] = true
	}
	used := map[string]int{}
	edges := 0
	for _, c := range cells {
		switch {
		case c.Edge == "1":
			edges++
			if _, ok := layers[c.Parent]; !ok {
				t.Errorf("edge %s is not in a connection-type layer (parent %q)", c.ID, c.Parent)
			}
			used[c.Parent]++
		case c.Parent != "0" && c.ID != "0":
			if _, ok := layers[c.Parent]; ok {
				t.Errorf("non-edge cell %s placed on a connection layer", c.ID)
			}
		}
	}
	for id, name := range layers {
		if used[id] == 0 {
			t.Errorf("layer %q holds no line", name)
		}
		if !modelTypes[name] {
			t.Errorf("layer %q is not a connection type of the document", name)
		}
	}
	if edges != r.RelationshipCounts().Drawn {
		t.Fatalf("%d edge cells, %d counted as drawn", edges, r.RelationshipCounts().Drawn)
	}
	if !slices.Contains(names, "network.bgp") {
		t.Errorf("the hub's BGP lines have no layer: %v", names)
	}
}
