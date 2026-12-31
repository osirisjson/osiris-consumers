// This file builds the format-neutral Cisco IOS-XE report model from
// the generic graph: the device itself, its interfaces, VLANs, VRFs and
// subnets, CDP/LLDP neighbors, BGP/OSPF peers, access lists,
// certificates, and what the device's "osiris.cisco" extension records
// (hardware inventory, transceivers, static routes, boot images, the
// configuration posture captured at the audit purpose, and discovery
// coverage). Every value is read as the document asserts it; a value
// the document does not carry is "(absent)", never derived.
package iosxe

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// xlsxRowThreshold is the row count above which a category moves from
// the Markdown file to the .xlsx companion workbook.
const xlsxRowThreshold = 50

// absent is the evidence-state text for a value the document does not
// carry.
const absent = "(absent)"

// ReportModel is the complete, format-neutral Cisco IOS-XE report.
type ReportModel struct {
	Signature    SignatureInfo
	Device       DeviceInfo
	Interfaces   []InterfaceInfo
	VLANs        []VLANInfo
	VRFs         []VRFInfo
	Subnets      []SubnetInfo
	Neighbours   []NeighbourInfo
	Peers        []PeerInfo
	StaticRoutes []StaticRouteInfo
	ACLs         []ACLInfo
	ACLEntries   []ACLEntryInfo
	Certificates []CertificateInfo
	Inventory    []InventoryInfo
	Transceivers []TransceiverInfo
	// Configuration is every other member of the device's extension,
	// one section per member, flattened to field paths.
	Configuration []ConfigSection
	Coverage      []CoverageInfo
}

// NeedsXLSXCompanion reports whether any listed category exceeds
// xlsxRowThreshold rows. Once true, the workbook carries every
// category in full, one consistent companion file.
func (m ReportModel) NeedsXLSXCompanion() bool {
	for _, n := range []int{
		len(m.Interfaces), len(m.VLANs), len(m.VRFs), len(m.Subnets), len(m.Neighbours), len(m.Peers),
		len(m.StaticRoutes), len(m.ACLs), len(m.ACLEntries), len(m.Certificates), len(m.Inventory),
		len(m.Transceivers),
	} {
		if n > xlsxRowThreshold {
			return true
		}
	}
	return false
}

// SignatureInfo is the document's own provenance.
type SignatureInfo struct {
	InputSHA256                     string
	Timestamp                       string
	GeneratorName, GeneratorVersion string
	GeneratorURL                    string // "" when the render should omit the link.
	ScopeName, ScopeDescription     string
	ScopePurpose                    string
	ScopeProviders                  []string
	ExtraMetadataKeys               []string
}

// DeviceInfo is the router or switch the document describes. Present
// is false when the document carries none.
type DeviceInfo struct {
	Present               bool
	ID, Name, Type, Class string // Class is "Router" or "Switch".
	Model, Manufacturer   string
	Serial, Version       string
	ManagementIP          string
	BootImages            string
	StackMembers          int // chassis rows in the hardware inventory.
	Status                string
}

// InterfaceInfo is one port or logical interface of the device.
type InterfaceInfo struct {
	ID, Name, Type        string
	Kind                  string // "physical" or "logical", from the device's contains connection.
	Status, Admin, Oper   string
	Description           string
	Mode                  string
	SpeedMbps, MTU        string
	IPv4, IPv6            string
	MAC                   string
	VLANs                 string // VLANs the port joins (network.l2), or its own VLAN ID.
	NativeVLAN            string
	VRF                   string
	Parent, Encapsulation string
	Transceiver           string
}

// VLANInfo is one network.vlan resource.
type VLANInfo struct {
	ID, Name, Status string
	Ports            string
}

// VRFInfo is one network.vrf group.
type VRFInfo struct {
	Name, Description  string
	RouteDistinguisher string
	ImportRT, ExportRT string
	Interfaces         string
	Subnets            string
}

// SubnetInfo is one network.subnet resource.
type SubnetInfo struct {
	CIDR, VRF  string
	Interfaces string
}

// NeighbourInfo is one CDP/LLDP neighbor, with the local port its
// physical link starts from.
type NeighbourInfo struct {
	LocalPort                string
	RemoteSystem, RemotePort string
	Platform, ManagementAddr string
	DiscoveredVia            string
	LinkType, PMD            string
}

// PeerInfo is one BGP or OSPF session.
type PeerInfo struct {
	Protocol        string
	RemoteAddress   string
	RemoteASN       string
	RouterID        string
	State, VRF      string
	AddressFamilies string
	LocalInterface  string
	LocalAddress    string
	Area, ProcessID string
	Description     string
}

// StaticRouteInfo is one entry of the extension's static_routes.
type StaticRouteInfo struct {
	VRF, Prefix, NextHop string
	Interface, Name      string
	Metric               string
}

// ACLInfo is one osiris.cisco.acl resource.
type ACLInfo struct {
	Name, Type string
	RuleCount  string
	Bindings   string
}

// ACLEntryInfo is one entry of an access list.
type ACLEntryInfo struct {
	ACL, Sequence, Action string
	Protocol              string
	Source, SourcePort    string
	Destination, DestPort string
	Remark, Flags         string
}

// CertificateInfo is one network.security.certificate resource. The
// validity dates are shown as recorded; nothing is judged against the
// snapshot time.
type CertificateInfo struct {
	Trustpoint, Subject, Issuer string
	Serial                      string
	ValidFrom, ValidTo          string
	KeyType, Usage              string
}

// InventoryInfo is one entry of the extension's hardware inventory.
type InventoryInfo struct {
	Name, Class, Description string
	PartNumber, Serial       string
	HWVersion, FRU           string
}

// TransceiverInfo is one transceiver: attached to a reported port (the
// port's own "transceiver" property) or only listed in the device
// extension at a position no reported port has.
type TransceiverInfo struct {
	Port, PartNumber, PMD string
	Serial, Vendor        string
	Identifier, Connector string
}

// ConfigSection is one member of the device extension, flattened.
type ConfigSection struct {
	Key, Title string
	Rows       []ConfigRow
}

// ConfigRow is one leaf of a ConfigSection: its path below the member
// (for example "servers[1].address") and its value.
type ConfigRow struct {
	Field, Value string
}

// CoverageInfo is one discovery operation the OSIRIS JSON Producer
// recorded.
type CoverageInfo struct {
	Operation, Status, Count string
}

// listedExtensionKeys are the device extension members the report
// shows in their own section; every other member is a ConfigSection.
var listedExtensionKeys = map[string]bool{
	"inventory":     true,
	"transceivers":  true,
	"static_routes": true,
	"boot_images":   true,
	"coverage":      true,
}

// BuildReportModel builds the report over g. md and inputSHA carry the
// document's own provenance into the Signature.
func BuildReportModel(g *graph.Graph, md document.Metadata, inputSHA string) ReportModel {
	dev := deviceID(g)
	ext := deviceExtension(g, dev)
	m := ReportModel{
		Signature: buildSignature(md, inputSHA),
		Device:    buildDevice(g, dev, ext),
	}
	m.Interfaces = buildInterfaces(g, dev)
	m.VLANs = buildVLANs(g)
	m.VRFs = buildVRFs(g)
	m.Subnets = buildSubnets(g)
	m.Neighbours = buildNeighbours(g)
	m.Peers = buildPeers(g)
	m.StaticRoutes = buildStaticRoutes(ext["static_routes"])
	m.ACLs, m.ACLEntries = buildACLs(g)
	m.Certificates = buildCertificates(g)
	m.Inventory = buildInventory(ext["inventory"])
	m.Transceivers = buildTransceivers(m.Interfaces, g, ext["transceivers"])
	m.Configuration = buildConfiguration(ext)
	m.Coverage = buildCoverage(ext["coverage"])
	return m
}

// deviceExtension decodes the device's "osiris.cisco" extension.
func deviceExtension(g *graph.Graph, dev string) map[string]json.RawMessage {
	r := g.Resources[dev]
	if r == nil {
		return nil
	}
	return decodeObject(decodeObject(r.Extensions)[extensionNamespace])
}

func buildSignature(md document.Metadata, inputSHA string) SignatureInfo {
	s := SignatureInfo{InputSHA256: inputSHA, Timestamp: orAbsent(md.Timestamp)}
	if md.Generator != nil {
		s.GeneratorName = orAbsent(md.Generator.Name)
		s.GeneratorVersion = orAbsent(md.Generator.Version)
		s.GeneratorURL = md.Generator.URL
	} else {
		s.GeneratorName, s.GeneratorVersion = absent, absent
	}
	var scope struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Purpose     string   `json:"purpose"`
		Providers   []string `json:"providers"`
	}
	_ = json.Unmarshal(md.Scope, &scope)
	s.ScopeName = orAbsent(scope.Name)
	s.ScopeDescription = orAbsent(scope.Description)
	s.ScopePurpose = orAbsent(scope.Purpose)
	s.ScopeProviders = scope.Providers
	for k := range md.Extra {
		s.ExtraMetadataKeys = append(s.ExtraMetadataKeys, k)
	}
	sort.Strings(s.ExtraMetadataKeys)
	return s
}

func buildDevice(g *graph.Graph, dev string, ext map[string]json.RawMessage) DeviceInfo {
	r := g.Resources[dev]
	if r == nil {
		return DeviceInfo{Name: absent}
	}
	props := decodeObject(r.Properties)
	d := DeviceInfo{
		Present:      true,
		ID:           dev,
		Name:         orAbsent(r.Name),
		Type:         r.Type,
		Class:        "Router",
		Model:        propFirst(props, "model"),
		Manufacturer: prop(props, "manufacturer"),
		Serial:       prop(props, "serial_number"),
		Version:      propFirst(props, "version"),
		ManagementIP: prop(props, "management_ip"),
		BootImages:   joinList(ext["boot_images"]),
		Status:       orAbsent(r.Status),
	}
	if r.Type == switchType {
		d.Class = "Switch"
	}
	if d.Model == absent {
		d.Model = orAbsent(r.Provider.Type)
	}
	if d.Version == absent {
		d.Version = orAbsent(r.Provider.Version)
	}
	for _, item := range decodeObjects(ext["inventory"]) {
		if scalar(item["class"]) == "chassis" {
			d.StackMembers++
		}
	}
	return d
}

// containedBy returns every resource the device contains, with the
// contains connection's kind, in connection declaration order.
func containedBy(g *graph.Graph, dev string) (ids []string, kind map[string]string) {
	kind = make(map[string]string)
	for _, idx := range g.OutEdges[dev] {
		e := g.Edges[idx]
		var k string
		switch e.Type {
		case containsPhysical:
			k = "physical"
		case containsLogical:
			k = "logical"
		default:
			continue
		}
		if _, seen := kind[e.Target]; seen {
			continue
		}
		kind[e.Target] = k
		ids = append(ids, e.Target)
	}
	return ids, kind
}

// buildInterfaces lists the device's ports and logical interfaces:
// every interface-typed resource the device contains, then any other
// interface-typed resource the OSIRIS JSON Producer owns, sorted by
// name within each kind (physical first).
func buildInterfaces(g *graph.Graph, dev string) []InterfaceInfo {
	contained, kind := containedBy(g, dev)
	var ids []string
	seen := make(map[string]bool)
	for _, id := range contained {
		if r := g.Resources[id]; r != nil && interfaceTypes[r.Type] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	for _, id := range g.ResourceIDs {
		r := g.Resources[id]
		if r != nil && !seen[id] && interfaceTypes[r.Type] && !isStub(r.Provider.Name) {
			ids = append(ids, id)
		}
	}
	vrfOf := groupNames(g, vrfGroupType)
	var out []InterfaceInfo
	for _, id := range ids {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		k := kind[id]
		if k == "" {
			k = absent
		}
		vlans := linkedNames(g, id, l2Type, vlanType, vlanLabel)
		if vlans == absent {
			vlans = prop(props, "vlan_id")
		}
		out = append(out, InterfaceInfo{
			ID:            id,
			Name:          orAbsent(r.Name),
			Type:          r.Type,
			Kind:          k,
			Status:        orAbsent(r.Status),
			Admin:         prop(props, "admin_status"),
			Oper:          prop(props, "oper_status"),
			Description:   propFirst(props, "description"),
			Mode:          prop(props, "port_mode"),
			SpeedMbps:     prop(props, "speed_mbps"),
			MTU:           prop(props, "mtu"),
			IPv4:          joinList(props["ipv4_addresses"]),
			IPv6:          joinList(props["ipv6_addresses"]),
			MAC:           prop(props, "mac_address"),
			VLANs:         vlans,
			NativeVLAN:    prop(props, "native_vlan"),
			VRF:           orAbsent(strings.Join(vrfOf[id], ", ")),
			Parent:        prop(props, "parent_interface"),
			Encapsulation: prop(props, "encapsulation"),
			Transceiver:   transceiverText(decodeObject(props["transceiver"])),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "physical"
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// vlanLabel is how a VLAN resource reads in another table: "10
// (LAB-USERS)", or its name when it records no ID.
func vlanLabel(r *document.Resource) string {
	props := decodeObject(r.Properties)
	id := prop(props, "vlan_id")
	if id == absent {
		return orAbsent(r.Name)
	}
	if r.Name == "" {
		return id
	}
	return id + " (" + r.Name + ")"
}

// linkedNames joins the labels of every resource of targetType joined
// to id by a connType connection, in declaration order; "(absent)"
// when there is none.
func linkedNames(g *graph.Graph, id, connType, targetType string, label func(*document.Resource) string) string {
	var names []string
	for _, idx := range edgesOf(g, id) {
		e := g.Edges[idx]
		if e.Type != connType {
			continue
		}
		other := g.Resources[otherEnd(e, id)]
		if other == nil || other.Type != targetType {
			continue
		}
		names = append(names, label(other))
	}
	return orAbsent(strings.Join(names, ", "))
}

// groupNames maps a resource ID to the names of every group of
// groupType listing it, in group declaration order.
func groupNames(g *graph.Graph, groupType string) map[string][]string {
	out := make(map[string][]string)
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != groupType {
			continue
		}
		for _, m := range grp.Members {
			out[m] = append(out[m], orAbsent(grp.Name))
		}
	}
	return out
}

func buildVLANs(g *graph.Graph) []VLANInfo {
	var out []VLANInfo
	for _, id := range g.ByType[vlanType] {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		var ports []string
		for _, idx := range edgesOf(g, id) {
			e := g.Edges[idx]
			if e.Type != l2Type {
				continue
			}
			if other := g.Resources[otherEnd(e, id)]; other != nil {
				ports = append(ports, orAbsent(other.Name))
			}
		}
		out = append(out, VLANInfo{
			ID:     prop(props, "vlan_id"),
			Name:   propOr(props, "vlan_name", r.Name),
			Status: orAbsent(r.Status),
			Ports:  orAbsent(strings.Join(ports, ", ")),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return numericLess(out[i].ID, out[j].ID) })
	return out
}

func buildVRFs(g *graph.Graph) []VRFInfo {
	var out []VRFInfo
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != vrfGroupType {
			continue
		}
		props := decodeObject(grp.Properties)
		var ifaces, subnets []string
		for _, m := range grp.Members {
			r := g.Resources[m]
			switch {
			case r == nil:
			case r.Type == subnetType:
				subnets = append(subnets, propOr(decodeObject(r.Properties), "cidr", r.Name))
			default:
				ifaces = append(ifaces, orAbsent(r.Name))
			}
		}
		out = append(out, VRFInfo{
			Name:               orAbsent(grp.Name),
			Description:        propOr(props, "description", grp.Description),
			RouteDistinguisher: prop(props, "route_distinguisher"),
			ImportRT:           joinOrScalar(props["route_target_import"]),
			ExportRT:           joinOrScalar(props["route_target_export"]),
			Interfaces:         orAbsent(strings.Join(ifaces, ", ")),
			Subnets:            orAbsent(strings.Join(subnets, ", ")),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func buildSubnets(g *graph.Graph) []SubnetInfo {
	var out []SubnetInfo
	for _, id := range g.ByType[subnetType] {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		var ifaces []string
		for _, idx := range edgesOf(g, id) {
			e := g.Edges[idx]
			if e.Type != l3Type {
				continue
			}
			if other := g.Resources[otherEnd(e, id)]; other != nil {
				ifaces = append(ifaces, orAbsent(other.Name))
			}
		}
		out = append(out, SubnetInfo{
			CIDR:       propOr(props, "cidr", r.Name),
			VRF:        prop(props, "vrf"),
			Interfaces: orAbsent(strings.Join(ifaces, ", ")),
		})
	}
	return out
}

func buildNeighbours(g *graph.Graph) []NeighbourInfo {
	ids, _ := stubIDs(g)
	var out []NeighbourInfo
	for _, id := range ids {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		n := NeighbourInfo{
			LocalPort:      absent,
			RemoteSystem:   propOr(props, "remote_system", r.Name),
			RemotePort:     prop(props, "remote_port"),
			Platform:       prop(props, "remote_platform"),
			ManagementAddr: prop(props, "remote_mgmt_addr"),
			DiscoveredVia:  joinOrScalar(props["discovered_via"]),
			LinkType:       absent,
			PMD:            absent,
		}
		for _, idx := range edgesOf(g, id) {
			e := g.Edges[idx]
			if !isPhysicalLink(e.Type) {
				continue
			}
			if local := g.Resources[otherEnd(e, id)]; local != nil {
				n.LocalPort = orAbsent(local.Name)
			}
			n.LinkType = e.Type
			if c := g.Connections[e.ConnectionID]; c != nil {
				n.PMD = prop(decodeObject(c.Properties), "ethernet_pmd")
			}
			break
		}
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LocalPort < out[j].LocalPort })
	return out
}

func buildPeers(g *graph.Graph) []PeerInfo {
	_, ids := stubIDs(g)
	var out []PeerInfo
	for _, id := range ids {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		p := PeerInfo{
			Protocol:        absent,
			RemoteAddress:   prop(props, "remote_address"),
			RemoteASN:       prop(props, "remote_asn"),
			RouterID:        prop(props, "ospf_router_id"),
			State:           absent,
			VRF:             absent,
			AddressFamilies: absent,
			LocalInterface:  absent,
			LocalAddress:    absent,
			Area:            absent,
			ProcessID:       absent,
			Description:     absent,
		}
		for _, idx := range edgesOf(g, id) {
			e := g.Edges[idx]
			p.Protocol = protocolName(e.Type)
			if local := g.Resources[otherEnd(e, id)]; local != nil && interfaceTypes[local.Type] {
				p.LocalInterface = orAbsent(local.Name)
			}
			if c := g.Connections[e.ConnectionID]; c != nil {
				cp := decodeObject(c.Properties)
				p.State = prop(cp, "state")
				p.VRF = prop(cp, "vrf")
				p.AddressFamilies = joinOrScalar(cp["address_families"])
				p.LocalAddress = prop(cp, "local_address")
				p.Area = prop(cp, "area")
				p.ProcessID = prop(cp, "process_id")
				p.Description = prop(cp, "description")
			}
			break
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Protocol != out[j].Protocol {
			return out[i].Protocol < out[j].Protocol
		}
		return out[i].RemoteAddress < out[j].RemoteAddress
	})
	return out
}

// protocolName names a session's protocol from its connection type:
// "network.bgp" reads "BGP"; any other type is shown verbatim.
func protocolName(connType string) string {
	switch connType {
	case bgpType:
		return "BGP"
	case ospfType:
		return "OSPF"
	}
	return orAbsent(connType)
}

func buildStaticRoutes(raw json.RawMessage) []StaticRouteInfo {
	var out []StaticRouteInfo
	for _, r := range decodeObjects(raw) {
		out = append(out, StaticRouteInfo{
			VRF:       prop(r, "vrf"),
			Prefix:    prop(r, "prefix"),
			NextHop:   prop(r, "next_hop"),
			Interface: prop(r, "interface"),
			Name:      prop(r, "name"),
			Metric:    prop(r, "metric"),
		})
	}
	return out
}

func buildACLs(g *graph.Graph) ([]ACLInfo, []ACLEntryInfo) {
	var acls []ACLInfo
	var entries []ACLEntryInfo
	for _, id := range g.ByType[aclType] {
		r := g.Resources[id]
		props := decodeObject(r.Properties)
		var bindings []string
		for _, b := range decodeObjects(props["bindings"]) {
			target := scalar(b["interface"])
			if target == "" {
				target = scalar(b["line"])
			}
			if target == "" {
				target = absent
			}
			if dir := scalar(b["direction"]); dir != "" {
				target += " (" + dir + ")"
			}
			bindings = append(bindings, target)
		}
		name := orAbsent(r.Name)
		acls = append(acls, ACLInfo{
			Name:      name,
			Type:      propOr(props, "acl_type", r.Provider.Type),
			RuleCount: prop(props, "rule_count"),
			Bindings:  orAbsent(strings.Join(bindings, ", ")),
		})
		for _, e := range decodeObjects(props["entries"]) {
			var flags []string
			for _, f := range []string{"established", "log"} {
				if scalar(e[f]) == "true" {
					flags = append(flags, f)
				}
			}
			entries = append(entries, ACLEntryInfo{
				ACL:         name,
				Sequence:    prop(e, "sequence"),
				Action:      prop(e, "action"),
				Protocol:    prop(e, "protocol"),
				Source:      prop(e, "source"),
				SourcePort:  prop(e, "source_port"),
				Destination: prop(e, "destination"),
				DestPort:    prop(e, "destination_port"),
				Remark:      prop(e, "remark"),
				Flags:       orAbsent(strings.Join(flags, ", ")),
			})
		}
	}
	return acls, entries
}

func buildCertificates(g *graph.Graph) []CertificateInfo {
	var out []CertificateInfo
	for _, id := range g.ByType[certificateType] {
		props := decodeObject(g.Resources[id].Properties)
		out = append(out, CertificateInfo{
			Trustpoint: prop(props, "trustpoint"),
			Subject:    prop(props, "subject"),
			Issuer:     prop(props, "issuer"),
			Serial:     prop(props, "serial_number"),
			ValidFrom:  prop(props, "valid_from"),
			ValidTo:    prop(props, "valid_to"),
			KeyType:    prop(props, "key_type"),
			Usage:      prop(props, "usage"),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Trustpoint != out[j].Trustpoint {
			return out[i].Trustpoint < out[j].Trustpoint
		}
		return out[i].Serial < out[j].Serial
	})
	return out
}

func buildInventory(raw json.RawMessage) []InventoryInfo {
	var out []InventoryInfo
	for _, item := range decodeObjects(raw) {
		out = append(out, InventoryInfo{
			Name:        prop(item, "name"),
			Class:       prop(item, "class"),
			Description: prop(item, "description"),
			PartNumber:  prop(item, "part_number"),
			Serial:      prop(item, "serial"),
			HWVersion:   prop(item, "hw_version"),
			FRU:         prop(item, "field_replaceable"),
		})
	}
	return out
}

// buildTransceivers lists every port's own transceiver, then every
// transceiver the extension lists at a position no reported port has.
func buildTransceivers(ifaces []InterfaceInfo, g *graph.Graph, raw json.RawMessage) []TransceiverInfo {
	var out []TransceiverInfo
	for _, ifc := range ifaces {
		t := decodeObject(decodeObject(g.Resources[ifc.ID].Properties)["transceiver"])
		if t == nil {
			continue
		}
		out = append(out, transceiverRow(ifc.Name, t))
	}
	for _, t := range decodeObjects(raw) {
		out = append(out, transceiverRow(prop(t, "name"), t))
	}
	return out
}

func transceiverRow(port string, t map[string]json.RawMessage) TransceiverInfo {
	return TransceiverInfo{
		Port:       port,
		PartNumber: prop(t, "part_number"),
		PMD:        prop(t, "ethernet_pmd"),
		Serial:     prop(t, "serial_number"),
		Vendor:     prop(t, "vendor"),
		Identifier: prop(t, "identifier"),
		Connector:  prop(t, "connector"),
	}
}

// transceiverText is a port's transceiver in one cell: part number and
// media type, "(absent)" when the port records none.
func transceiverText(t map[string]json.RawMessage) string {
	if t == nil {
		return absent
	}
	var parts []string
	for _, k := range []string{"part_number", "ethernet_pmd"} {
		if v := scalar(t[k]); v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "recorded"
	}
	return strings.Join(parts, " ")
}

func buildConfiguration(ext map[string]json.RawMessage) []ConfigSection {
	keys := make([]string, 0, len(ext))
	for k := range ext {
		if !listedExtensionKeys[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []ConfigSection
	for _, k := range keys {
		s := ConfigSection{Key: k, Title: humanize(k)}
		flatten("", ext[k], &s.Rows)
		out = append(out, s)
	}
	return out
}

// flatten appends one row per leaf of raw, its path built from object
// member names (".") and array indexes ("[i]"). An empty object or
// array is one row of its own literal text, so nothing is lost.
func flatten(path string, raw json.RawMessage, rows *[]ConfigRow) {
	field := path
	if field == "" {
		field = "value"
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil && obj != nil {
		if len(obj) == 0 {
			*rows = append(*rows, ConfigRow{Field: field, Value: "{}"})
			return
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := k
			if path != "" {
				p = path + "." + k
			}
			flatten(p, obj[k], rows)
		}
		return
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil && arr != nil {
		if len(arr) == 0 {
			*rows = append(*rows, ConfigRow{Field: field, Value: "[]"})
			return
		}
		scalars := true
		for _, v := range arr {
			if c := strings.TrimSpace(string(v)); strings.HasPrefix(c, "{") || strings.HasPrefix(c, "[") {
				scalars = false
			}
		}
		if scalars {
			*rows = append(*rows, ConfigRow{Field: field, Value: joinList(raw)})
			return
		}
		for i, v := range arr {
			flatten(fmt.Sprintf("%s[%d]", path, i), v, rows)
		}
		return
	}
	value := scalarOrRaw(raw)
	if strings.TrimSpace(string(raw)) == "null" {
		value = "null"
	}
	*rows = append(*rows, ConfigRow{Field: field, Value: value})
}

func buildCoverage(raw json.RawMessage) []CoverageInfo {
	var out []CoverageInfo
	for _, c := range decodeObjects(raw) {
		out = append(out, CoverageInfo{
			Operation: prop(c, "operation"),
			Status:    prop(c, "status"),
			Count:     prop(c, "count"),
		})
	}
	return out
}

// --- value helpers ---------------------------------------------------

func orAbsent(s string) string {
	if s == "" {
		return absent
	}
	return s
}

// decodeObject decodes raw as a JSON object, nil when it is not one.
func decodeObject(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	return obj
}

// decodeObjects decodes raw as a JSON array of objects, skipping any
// element that is not an object.
func decodeObjects(raw json.RawMessage) []map[string]json.RawMessage {
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	var out []map[string]json.RawMessage
	for _, v := range arr {
		if obj := decodeObject(v); obj != nil {
			out = append(out, obj)
		}
	}
	return out
}

// scalar returns a JSON string's text or another scalar's literal; ""
// for an absent value or JSON null.
func scalar(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	return scalarOrRaw(raw)
}

func scalarOrRaw(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// prop returns key's value as text, "(absent)" when the document does
// not carry it.
func prop(props map[string]json.RawMessage, key string) string {
	return orAbsent(scalar(props[key]))
}

// propFirst returns the first of keys present.
func propFirst(props map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		if v := scalar(props[k]); v != "" {
			return v
		}
	}
	return absent
}

// propOr returns key's value, or fallback when the document does not
// carry it ("(absent)" when fallback is empty too).
func propOr(props map[string]json.RawMessage, key, fallback string) string {
	if v := scalar(props[key]); v != "" {
		return v
	}
	return orAbsent(fallback)
}

// joinList joins a JSON array of scalars with ", "; "(absent)" when
// empty or absent. A non-array value is shown as itself.
func joinList(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return absent
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) != nil {
		return scalarOrRaw(raw)
	}
	var parts []string
	for _, v := range arr {
		if s := scalar(v); s != "" {
			parts = append(parts, s)
		}
	}
	return orAbsent(strings.Join(parts, ", "))
}

// joinOrScalar is joinList for a value that may be a list or a single
// scalar.
func joinOrScalar(raw json.RawMessage) string { return joinList(raw) }

// numericLess orders VLAN IDs numerically when both parse, textually
// otherwise.
func numericLess(a, b string) bool {
	var x, y int
	_, ea := fmt.Sscan(a, &x)
	_, eb := fmt.Sscan(b, &y)
	if ea == nil && eb == nil {
		return x < y
	}
	return a < b
}

// acronyms upper-cases whole words of an extension member name.
var acronyms = map[string]string{
	"aaa": "AAA", "dns": "DNS", "snmp": "SNMP", "ntp": "NTP", "ospf": "OSPF", "bgp": "BGP",
	"ip": "IP", "vty": "VTY", "ssh": "SSH", "http": "HTTP", "https": "HTTPS", "acl": "ACL",
}

// humanize turns "management_services" into "Management services".
func humanize(key string) string {
	words := strings.Split(key, "_")
	for i, w := range words {
		if up, ok := acronyms[w]; ok {
			words[i] = up
		} else if i == 0 && w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}
