// This file assigns every line on the Azure topology page to a draw.io
// layer named after its connection's literal type, so a reader can hide
// or show one kind of relationship at a time (draw.io's Layers panel)
// on a crowded page. Resources and containers stay on the base
// "Resources" layer. A relationship shown without a line (an NSG badge,
// a VM wrapper, a subnet nested in its VNet) has no line to layer.
package azure

import (
	"sort"
	"strconv"
)

// drawioLayer is one connection-type layer: its cell id and its name,
// the connection type exactly as the document records it.
type drawioLayer struct {
	id, name string
}

// plannedEdge is one line to draw: its layer, endpoint cells, style
// and label.
type plannedEdge struct {
	layer, src, dst, style, label string
}

// placedCells returns the cell id of every container and node the
// layout placed, the cells a line may connect.
func placedCells(roots, boxes []placedGroup, nodes []placedNode) map[string]bool {
	placed := map[string]bool{}
	var walk func(g placedGroup)
	walk = func(g placedGroup) {
		placed[g.id] = true
		for _, n := range g.members {
			placed[n.id] = true
		}
		for _, c := range g.children {
			walk(c)
		}
	}
	for _, g := range roots {
		walk(g)
	}
	for _, g := range boxes {
		walk(g)
	}
	for _, n := range nodes {
		placed[n.id] = true
	}
	return placed
}

// planEdges decides, in model order, which connections are drawn as a
// line (both endpoints placed, not already shown structurally),
// accounts for every connection in r.counts, and returns the lines and
// the layers they use: one per distinct connection type, sorted by
// type, with ids layer-1, layer-2, ... in that order.
func (r *TopologyRenderer) planEdges(idx *hierarchyIndex, placed map[string]bool) ([]plannedEdge, []drawioLayer) {
	r.counts = RelationshipCounts{}
	type drawn struct {
		connType string
		edge     plannedEdge
	}
	var lines []drawn
	types := map[string]bool{}
	for _, e := range r.model.Edges {
		if r.consumedEdgeIDs[e.ID] {
			// Already shown structurally (a boundary badge or a
			// wrapper): a line would show the same relationship twice.
			r.counts.Represented++
			continue
		}
		src, srcOK := idx.cellID[e.Source]
		dst, dstOK := idx.cellID[e.Target]
		if !srcOK || !dstOK || !placed[src] || !placed[dst] {
			// A hidden-type endpoint, or one this page never placed:
			// the edge stays in the generic model, just not drawn here.
			r.counts.NotDrawn++
			continue
		}
		r.counts.Drawn++
		style, label := r.edgeStyleAndLabel(e)
		lines = append(lines, drawn{e.Type, plannedEdge{src: src, dst: dst, style: style, label: label}})
		types[e.Type] = true
	}

	names := make([]string, 0, len(types))
	for t := range types {
		names = append(names, t)
	}
	sort.Strings(names)
	layers := make([]drawioLayer, len(names))
	layerOf := make(map[string]string, len(names))
	for i, t := range names {
		layers[i] = drawioLayer{id: "layer-" + strconv.Itoa(i+1), name: t}
		layerOf[t] = layers[i].id
	}
	edges := make([]plannedEdge, len(lines))
	for i, l := range lines {
		edges[i] = l.edge
		edges[i].layer = layerOf[l.connType]
	}
	return edges, layers
}
