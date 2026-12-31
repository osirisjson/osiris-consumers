// This file resolves which gateway, switch, or access point owns a
// dependent resource (a port, a radio, a BSSID) in an OSIRIS JSON HPE
// Aruba Central document. The document asserts ownership two ways:
// a literal "contains" connection from the owner (device -> port,
// device -> radio -> BSSID), and a "device_serial" property naming the
// owner's serial, which is the owner's own provider.native_id. Both
// are read verbatim; nothing is derived from a resource's name or ID.

package arubacentral

import "go.osirisjson.org/consumers/internal/graph"

// maxContainsDepth bounds the walk up a "contains" chain, so a cyclic
// document cannot loop. The deepest chain the OSIRIS JSON Producer
// emits is device -> radio -> BSSID.
const maxContainsDepth = 8

// stackGroupType is the group type the document uses to assert that
// switches form one stack.
const stackGroupType = "osiris.hpe.arubacentral.stack"

// ownerIndex maps a resource ID to the ID of the gateway, switch, or
// access point that owns it. A device maps to itself; a resource with
// no asserted owner is absent.
type ownerIndex map[string]string

// buildOwnerIndex resolves every resource's owning device. The first
// device found walking up the "contains" connections wins; a resource
// with no such chain falls back to its "device_serial" property
// matched against a device's provider.native_id.
func buildOwnerIndex(g *graph.Graph) ownerIndex {
	devices := make(map[string]bool)
	bySerial := make(map[string]string)
	for _, t := range acColumnOrder {
		for _, id := range g.ByType[t] {
			devices[id] = true
			if nid := g.Resources[id].Provider.NativeID; nid != "" {
				if _, dup := bySerial[nid]; !dup {
					bySerial[nid] = id
				}
			}
		}
	}
	idx := make(ownerIndex, len(g.ResourceIDs))
	for _, id := range g.ResourceIDs {
		if devices[id] {
			idx[id] = id
			continue
		}
		if owner, ok := containsOwner(g, id, devices); ok {
			idx[id] = owner
			continue
		}
		res := g.Resources[id]
		serial := scalarOrRaw(decodeProps(res.Properties)["device_serial"])
		if serial == "" {
			continue
		}
		if owner, ok := bySerial[serial]; ok {
			idx[id] = owner
		}
	}
	return idx
}

// containsOwner walks the "contains" connections that target id
// upward until it reaches a device.
func containsOwner(g *graph.Graph, id string, devices map[string]bool) (string, bool) {
	cur := id
	for range maxContainsDepth {
		parent := ""
		for _, i := range g.InEdges[cur] {
			e := g.Edges[i]
			if e.Type == containsType && e.Source != cur {
				parent = e.Source
				break
			}
		}
		if parent == "" {
			return "", false
		}
		if devices[parent] {
			return parent, true
		}
		cur = parent
	}
	return "", false
}

// name returns the display name of id's owning device, "(absent)"
// when the document asserts no owner.
func (o ownerIndex) name(g *graph.Graph, id string) string {
	owner, ok := o[id]
	if !ok {
		return "(absent)"
	}
	if res := g.Resources[owner]; res != nil && res.Name != "" {
		return res.Name
	}
	return owner
}

// groupNamesOf returns the names of every group of groupType that
// lists id as a member, in the graph's group order, joined for
// display; "(absent)" when there is none.
func groupNamesOf(g *graph.Graph, id, groupType string) string {
	var names []string
	for _, gid := range g.MemberOfGroups[id] {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != groupType {
			continue
		}
		name := grp.Name
		if name == "" {
			name = gid
		}
		names = append(names, name)
	}
	return joinOrAbsent(names)
}
