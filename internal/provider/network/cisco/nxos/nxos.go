// Package nxos provides Cisco NX-OS (Nexus switch) enrichment over the
// generic OSIRIS JSON graph, and the trigger that decides when a
// document qualifies for it.
//
// NX-OS is one of three sibling packages under
// internal/provider/network/cisco/ (apic, nxos,
// catalyst-sd-wan-manager): these are genuinely different product
// shapes (fabric controller, switch OS, SD-WAN orchestrator) sharing
// only a vendor name, not three flavors of one thing, so each gets its
// own package and its own increment, mirroring
// internal/provider/network/hpe/arubacentral's pattern rather than
// sharing a package with the other two.
//
// Enrichment here never changes resource identity, never removes a
// node or edge, and never turns an absent field into evidence of
// absence.
package nxos

import (
	"sort"

	"go.osirisjson.org/consumers/internal/graph"
)

// ProviderName is the OSIRIS JSON provider.name value this package
// enriches.
const ProviderName = "cisco.nxos"

// Applies reports whether g qualifies for Cisco NX-OS enrichment.
//
// Unlike Cisco APIC and HPE Aruba Central (a strict "every resource
// shares the one provider name" check), the OSIRIS JSON Producer for
// Cisco NX-OS also emits a resource for every CDP/LLDP-discovered
// neighbour it saw devices it observed but does not own or fully
// inventory, under provider.name "unknown" rather than ProviderName
// (OSIRIS JSON's own placeholder for "no attributable provider";
// internal/report already treats "" and "unknown" as the same case).
// That is not a mixed-vendor document: it is one real vendor's own
// snapshot plus its own best-effort discovery stubs, so Applies accepts
// a document whose resources are entirely ProviderName and "unknown"/""
// (with at least one real ProviderName resource), and still refuses
// anything that mixes in a third, genuinely different provider or
// carries no resources at all.
func Applies(g *graph.Graph) bool {
	if len(g.ResourceIDs) == 0 {
		return false
	}
	if _, ok := g.ByProvider[ProviderName]; !ok {
		return false
	}
	for name := range g.ByProvider {
		if name != ProviderName && name != "" && name != "unknown" {
			return false
		}
	}
	return true
}

// isExternallyDiscovered reports whether a resource's provider name
// marks it as one of the stubs described above, rather than a resource
// this NX-OS switch itself owns. A stub is either a CDP/LLDP-discovered
// neighbour or a protocol peer (see externalIDs).
func isExternallyDiscovered(providerName string) bool {
	return providerName == "" || providerName == "unknown"
}

// externalIDs splits the document's stubs, sorted by ID, into
// CDP/LLDP-discovered neighbours and protocol peers. The OSIRIS JSON
// Producer emits the same kind of stub for the remote end of a BGP,
// OSPF, or vPC keepalive session, which says nothing about a cable: a
// stub the document only connects through something other than
// physical.ethernet is a protocol peer, never a discovered neighbour.
func externalIDs(g *graph.Graph) (neighbours, peers []string) {
	for _, id := range g.ResourceIDs {
		r := g.Resources[id]
		if r == nil || !isExternallyDiscovered(r.Provider.Name) {
			continue
		}
		edges := stubEdges(g, id)
		physical := len(edges) == 0
		for _, idx := range edges {
			if g.Edges[idx].Type == "physical.ethernet" {
				physical = true
			}
		}
		if physical {
			neighbours = append(neighbours, id)
		} else {
			peers = append(peers, id)
		}
	}
	sort.Strings(neighbours)
	sort.Strings(peers)
	return neighbours, peers
}

// stubEdges returns the index of every edge naming id at either end, in
// declaration order (a self-edge appears once).
func stubEdges(g *graph.Graph, id string) []int {
	out := append([]int(nil), g.InEdges[id]...)
	for _, idx := range g.OutEdges[id] {
		if g.Edges[idx].Target != id {
			out = append(out, idx)
		}
	}
	sort.Ints(out)
	return out
}
