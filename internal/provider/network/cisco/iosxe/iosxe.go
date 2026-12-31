// Package iosxe provides Cisco IOS-XE (Catalyst switches, ISR and
// Catalyst 8000 routers) enrichment over the generic OSIRIS JSON graph,
// and the trigger that decides when a document qualifies for it.
//
// IOS-XE is a sibling of the apic, nxos and catalyst-sd-wan-manager
// packages under internal/provider/network/cisco/: one device per
// document, like NX-OS, but a different operating system with its own
// port naming, device classes (router or switch), and a configuration
// posture the OSIRIS JSON Producer records at the audit purpose. It
// shares no code with the NX-OS package, whose panel pages are
// Nexus-specific.
//
// Enrichment here never changes resource identity, never removes a
// node or edge, and never turns an absent field into evidence of
// absence.
package iosxe

import (
	"sort"
	"strings"

	"go.osirisjson.org/consumers/internal/graph"
)

// ProviderName is the OSIRIS JSON provider.name value this package
// enriches.
const ProviderName = "cisco.iosxe"

// The OSIRIS JSON types and connection types this package reads.
const (
	routerType = "network.router"
	switchType = "network.switch"

	containsPhysical = "contains.physical"
	containsLogical  = "contains.logical"
	l2Type           = "network.l2"
	l3Type           = "network.l3"
	bgpType          = "network.bgp"
	ospfType         = "network.ospf"

	vlanType        = "network.vlan"
	subnetType      = "network.subnet"
	vrfGroupType    = "network.vrf"
	aclType         = "osiris.cisco.acl"
	certificateType = "network.security.certificate"

	// extensionNamespace is the device's vendor extension.
	extensionNamespace = "osiris.cisco"
)

// interfaceTypes are the resource types a device's ports and logical
// interfaces carry.
var interfaceTypes = map[string]bool{
	"network.router.port":   true,
	"network.switch.port":   true,
	"network.interface":     true,
	"network.interface.lag": true,
}

// Applies reports whether g qualifies for Cisco IOS-XE enrichment.
//
// Like Cisco NX-OS, the OSIRIS JSON Producer also emits a resource for
// every CDP/LLDP neighbor and BGP/OSPF peer it observed, under
// provider.name "unknown": the device's own best-effort discovery
// stubs, not a second vendor. Applies accepts a document whose
// resources are all ProviderName or "unknown"/"" with at least one
// ProviderName resource, and refuses anything that mixes in a third
// provider.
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

// isStub reports whether a resource's provider name marks it as a
// discovery stub rather than something the device owns.
func isStub(providerName string) bool {
	return providerName == "" || providerName == "unknown"
}

// isPhysicalLink reports whether a connection type is a physical link
// ("physical.ethernet", "physical.fiber", ...).
func isPhysicalLink(connType string) bool {
	return strings.HasPrefix(connType, "physical.")
}

// stubIDs splits the document's stubs, sorted by ID, into CDP/LLDP
// neighbors (reached through a physical link) and protocol peers
// (reached only through something else, such as a BGP or OSPF
// session, which says nothing about a cable).
func stubIDs(g *graph.Graph) (neighbours, peers []string) {
	for _, id := range g.ResourceIDs {
		r := g.Resources[id]
		if r == nil || !isStub(r.Provider.Name) {
			continue
		}
		physical := false
		for _, idx := range edgesOf(g, id) {
			if isPhysicalLink(g.Edges[idx].Type) {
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

// edgesOf returns the index of every edge naming id at either end, in
// declaration order (a self-edge appears once).
func edgesOf(g *graph.Graph, id string) []int {
	out := append([]int(nil), g.InEdges[id]...)
	for _, idx := range g.OutEdges[id] {
		if g.Edges[idx].Target != id {
			out = append(out, idx)
		}
	}
	sort.Ints(out)
	return out
}

// deviceID returns the document's router or switch: the first one in
// declaration order owned by ProviderName, "" when there is none.
func deviceID(g *graph.Graph) string {
	for _, id := range g.ResourceIDs {
		r := g.Resources[id]
		if r != nil && r.Provider.Name == ProviderName && (r.Type == routerType || r.Type == switchType) {
			return id
		}
	}
	return ""
}

// otherEnd returns the endpoint of edge e that is not id.
func otherEnd(e graph.Edge, id string) string {
	if e.Source == id {
		return e.Target
	}
	return e.Source
}
