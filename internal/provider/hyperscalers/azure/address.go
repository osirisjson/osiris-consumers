// This file reads the address ranges the OSIRIS JSON Producer for
// Microsoft Azure records on a subnet ("properties.address_prefixes")
// and on a virtual network ("properties.address_space"), for the report
// tables and the topology page. A range is shown exactly as recorded; a
// document that does not record one (for example a
// documentation-purpose export, whose properties are null) shows none,
// never a range derived from anything else.
package azure

import (
	"encoding/json"
	"strings"

	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/topology"
)

// addressRangeH is the height of a subnet's address-range line.
const addressRangeH = 14

// addressRangeStyle is a subnet's address-range line: small centered
// text, no box.
const addressRangeStyle = "text;html=1;align=center;verticalAlign=middle;whiteSpace=wrap;fontSize=9;fontColor=#333333;strokeColor=none;fillColor=none;"

// vnetValue is a virtual network container's title: its name, then its
// recorded address space in parentheses when the document records one.
func (r *TopologyRenderer) vnetValue(vnet topology.Node) string {
	label := escapeHTML(vnet.Label)
	if ranges := r.addressRange[vnet.ID]; ranges != "" {
		label += " (" + escapeHTML(ranges) + ")"
	}
	return drawio.Attr(label + r.extraLabel[vnet.ID])
}

// subnetRangeLine is a subnet container's recorded address range, as a
// small line under its header (the NSG badges keep the bottom-left
// corner); ok is false when the document records none.
func (r *TopologyRenderer) subnetRangeLine(subnetID, cellID string) (placedNode, bool) {
	ranges := r.addressRange[subnetID]
	if ranges == "" {
		return placedNode{}, false
	}
	return placedNode{
		id:     cellID + "-range",
		value:  drawio.Attr(escapeHTML(ranges)),
		style:  addressRangeStyle,
		geom:   rect{0, startSize + 2, subnetMinW, addressRangeH},
		parent: cellID,
	}, true
}

// addressRangeKey is the properties member holding each type's ranges.
var addressRangeKey = map[string]string{
	subnetType: "address_prefixes",
	vnetType:   "address_space",
}

// addressRanges returns the ranges recorded for a resource of
// osirisjsonType with properties raw, in document order, and whether the
// type is one that records them at all. Non-string entries are skipped.
func addressRanges(osirisjsonType string, raw json.RawMessage) (ranges []string, applies bool) {
	key, ok := addressRangeKey[osirisjsonType]
	if !ok {
		return nil, false
	}
	props := decodeAzureProperties(raw)
	var list []json.RawMessage
	if err := json.Unmarshal(props[key], &list); err != nil {
		return nil, true
	}
	for _, v := range list {
		var s string
		if json.Unmarshal(v, &s) == nil && s != "" {
			ranges = append(ranges, s)
		}
	}
	return ranges, true
}

// addressRangeText joins ranges for display, "" when there are none.
func addressRangeText(ranges []string) string { return strings.Join(ranges, ", ") }

// labelShowsAddressRange reports whether the report category label is
// the subnet or virtual-network category, whose tables carry an
// "Address range" column.
func labelShowsAddressRange(label string) bool {
	for _, c := range categoryOrder {
		if c.label == label {
			_, ok := addressRangeKey[c.osirisjsonType]
			return ok
		}
	}
	return false
}
