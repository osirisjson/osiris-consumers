// This file builds and renders the "Switches" table: every
// network.switch of the document, by name, with its own properties as
// the document records them.
package apic

import (
	"context"
	"encoding/json"
	"io"
	"sort"

	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/render"
)

// switchListColumns are the properties the Switches table shows.
var switchListColumns = []struct{ header, key string }{
	{"Address", "address"}, {"Fabric domain", "fabric_domain"}, {"Firmware version", "firmware_version"},
	{"In-band mgmt", "inb_mgmt_addr"}, {"Manufacturer", "manufacturer"}, {"Model", "model"}, {"Node ID", "node_id"},
	{"OOB mgmt", "oob_mgmt_addr"}, {"Pod", "pod"}, {"Role", "role"}, {"Serial", "serial"},
	{"System state", "system_state"}, {"Uptime", "uptime"},
}

// buildSwitchList lists every network.switch: the fabric's own switches
// first, in node's order, then the ones only seen next to it, by ID.
func buildSwitchList(g *graph.Graph, nodes []NodeInfo) Table {
	t := Table{Title: "Switches", Header: []string{"Name"}}
	for _, c := range switchListColumns {
		t.Header = append(t.Header, c.header)
	}
	var ids []string
	seen := map[string]bool{}
	for _, n := range nodes {
		if n.Band != bandController {
			ids, seen[n.ID] = append(ids, n.ID), true
		}
	}
	var others []string
	for _, id := range g.ByType["network.switch"] {
		if !seen[id] {
			others = append(others, id)
		}
	}
	sort.Strings(others)
	for _, id := range append(ids, others...) {
		r := g.Resources[id]
		var props map[string]json.RawMessage
		_ = json.Unmarshal(r.Properties, &props)
		row := []string{labelOr(r.Name, id)}
		for _, c := range switchListColumns {
			v := string(props[c.key])
			var s string
			if json.Unmarshal(props[c.key], &s) == nil {
				v = s // a JSON string; null decodes to "".
			}
			row = append(row, stringOrAbsent(v))
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// SwitchListRenderer renders only the Switches section, for the fabric
// PDF, whose other sections come from the generic report.
type SwitchListRenderer struct{ table Table }

// NewSwitchListRenderer returns a renderer of m's Switches section.
func NewSwitchListRenderer(m ReportModel) *SwitchListRenderer {
	return &SwitchListRenderer{table: m.Switches}
}

// Render writes the section as Markdown to w.
func (r *SwitchListRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p := &apicMDPrinter{w: render.NewCheckedWriter(w)}
	p.switchList(r.table)
	return p.w.Err()
}

func (p *apicMDPrinter) switchList(t Table) {
	p.linef("## %s", t.Title)
	p.blank()
	p.table(t)
}
