// This file builds the per-switch view of a Cisco APIC document: one
// SwitchReport for every leaf and spine the fabric registers. Each is
// read from the document's own relations: the ports the switch
// contains, the physical links naming it, the vPC domains and paths it
// is a member of, and the EPG bindings, L3Out attachments and learned
// endpoints on those paths. A switch that LLDP or CDP merely saw next to
// the fabric is not a fabric node and gets no report.
package apic

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/nxos"
)

// Table is one titled table; every row has one cell per header.
type Table struct {
	Title  string
	Header []string
	Rows   [][]string
}

// SwitchReport is one leaf or spine.
type SwitchReport struct {
	Signature SignatureInfo
	Fabric    string // fabric domain, or "(absent)".
	Node      NodeInfo
	NodeID    string // properties.node_id, or "(absent)".
	Role      string
	// Illustration describes the topology file's panel.
	Illustration string

	Faults, Ports, PortChannels, Links, VPC, Paths, EPGs, L3Outs, Endpoints Table

	device nxos.Device
}

// tables lists every table in report order.
func (s SwitchReport) tables() []Table {
	return []Table{s.Faults, s.Ports, s.PortChannels, s.Links, s.VPC, s.Paths, s.EPGs, s.L3Outs, s.Endpoints}
}

// switchPortProps is the subset of a switch port's fields a
// SwitchReport shows beyond portProperties.
type switchPortProps struct {
	portProperties
	Aggregate   bool   `json:"aggregate"`
	ActivePorts string `json:"active_ports"`
	ChannelMode string `json:"channel_mode"`
	MinLinks    string `json:"min_links"`
}

// values decodes a connection's or resource's properties as text.
func values(raw json.RawMessage) map[string]string {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	out := map[string]string{}
	for k, v := range in {
		switch v := v.(type) {
		case string:
			out[k] = v
		case []any:
			var parts []string
			for _, e := range v {
				if s, ok := e.(string); ok {
					parts = append(parts, s)
				}
			}
			out[k] = strings.Join(parts, ", ")
		}
	}
	return out
}

// ciscoValues decodes a resource's "extensions.osiris.cisco" as text.
func ciscoValues(raw json.RawMessage) map[string]string {
	var e map[string]json.RawMessage
	_ = json.Unmarshal(raw, &e)
	return values(e["osiris.cisco"])
}

// BuildSwitchReports builds one SwitchReport per leaf and spine, in the
// fabric report's own node order.
func BuildSwitchReports(g *graph.Graph, md document.Metadata, inputSHA string) []SwitchReport {
	controllers, pods := buildFabric(g)
	nodes := buildNodes(g, controllers, pods)
	sig, domain := buildSignature(md, inputSHA), fabricDomain(g)
	var out []SwitchReport
	for _, n := range nodes {
		if n.Band == bandController {
			continue
		}
		s := buildSwitch(g, n)
		s.Signature, s.Fabric = sig, domain
		out = append(out, s)
	}
	return out
}

// connProps returns the decoded properties of e's connection.
func connProps(g *graph.Graph, e graph.Edge) map[string]string {
	if c := g.Connections[e.ConnectionID]; c != nil {
		return values(c.Properties)
	}
	return map[string]string{}
}

func nameOf(g *graph.Graph, id string) string {
	if r := g.Resources[id]; r != nil {
		return labelOr(r.Name, id)
	}
	return id
}

// edgesOf returns every edge of type typ with id at either end, in
// declaration order, each once.
func edgesOf(g *graph.Graph, id, typ string) []graph.Edge {
	idx := append(append([]int(nil), g.OutEdges[id]...), g.InEdges[id]...)
	sort.Ints(idx)
	var out []graph.Edge
	for i, n := range idx {
		if (i == 0 || n != idx[i-1]) && g.Edges[n].Type == typ {
			out = append(out, g.Edges[n])
		}
	}
	return out
}

func buildSwitch(g *graph.Graph, n NodeInfo) SwitchReport {
	props := decodeNodeProperties(g.Resources[n.ID].Properties)
	s := SwitchReport{
		Node: n, NodeID: stringOrAbsent(props.NodeID), Role: stringOrAbsent(props.Role),
		Faults: Table{Title: "Faults", Header: []string{"Severity", "Cause", "Description", "Domain", "Lifecycle", "Created", "Last transition"}},
		Ports: Table{Title: "Ports", Header: []string{"Name", "Description", "Status", "Admin status", "Oper status", "Oper qualifier",
			"Speed", "Mode", "Layer", "MTU", "Duplex", "Usage", "Port type", "Port-channel"}},
		PortChannels: Table{Title: "Port-channels", Header: []string{"Name", "Description", "Status", "Admin status", "Channel mode",
			"Min links", "Active ports", "Members"}},
		Links: Table{Title: "Physical links", Header: []string{"Local port", "Remote device", "Remote port", "Remote role", "Discovered by", "Link state"}},
		VPC: Table{Title: "vPC domains", Header: []string{"Domain", "Domain ID", "Config state", "Virtual IP", "Role", "Peer status",
			"Peer status qualifier", "Peer switches"}},
		Paths:     Table{Title: "Paths", Header: []string{"Path", "Type", "Aggregation", "Member", "FEX", "Local oper status", "Remote oper status"}},
		EPGs:      Table{Title: "EPG bindings", Header: []string{"EPG", "Tenant", "Path", "Ports", "Encapsulation", "Mode", "State", "Immediacy"}},
		L3Outs:    Table{Title: "L3Outs", Header: []string{"L3Out", "Tenant", "Attachment", "Node profile", "Router ID", "Interface profile", "Interface type", "Address", "Encapsulation", "Mode"}},
		Endpoints: Table{Title: "Learned endpoints", Header: []string{"Endpoint", "MAC address", "IP addresses", "Path", "Encapsulation"}},
		device: nxos.Device{
			ID: n.ID, Name: n.Name, Model: props.Model, ProductID: props.Model, Serial: props.Serial, Version: props.FirmwareVer,
			ManagementIP: props.OobMgmtAddr, Product: "Cisco APIC",
		},
	}
	for _, f := range decodeCiscoExtensions(g.Resources[n.ID].Extensions).Faults {
		s.Faults.Rows = append(s.Faults.Rows, absentRow(f.Severity, f.Cause, f.Description, f.Domain, f.Lifecycle, f.Created, f.LastTransition))
	}
	sort.SliceStable(s.Faults.Rows, func(i, j int) bool {
		return severityRank(s.Faults.Rows[i][0]) < severityRank(s.Faults.Rows[j][0])
	})

	// Ports and port-channels: what the switch itself contains.
	var ports, aggregates []string
	for _, e := range edgesOf(g, n.ID, "contains") {
		r := g.Resources[e.Target]
		if e.Source != n.ID || r == nil || r.Type != "network.switch.port" {
			continue
		}
		var p switchPortProps
		_ = json.Unmarshal(r.Properties, &p)
		if p.Aggregate {
			aggregates = append(aggregates, r.ID)
		} else {
			ports = append(ports, r.ID)
		}
	}
	portName := func(id string) string {
		var p portProperties
		_ = json.Unmarshal(g.Resources[id].Properties, &p)
		if p.InterfaceName != "" {
			return p.InterfaceName
		}
		return nameOf(g, id)
	}
	byName := func(ids []string) {
		sort.Slice(ids, func(i, j int) bool {
			if a, b := portName(ids[i]), portName(ids[j]); a != b {
				return portLess(a, b)
			}
			return ids[i] < ids[j]
		})
	}
	byName(ports)
	byName(aggregates)
	channelOf := map[string]string{} // port ID -> port-channel name
	members := map[string][]string{} // port-channel ID -> port IDs
	for _, id := range aggregates {
		for _, e := range edgesOf(g, id, "contains") {
			if r := g.Resources[e.Target]; e.Source == id && r != nil && r.Type == "network.switch.port" {
				channelOf[e.Target] = portName(id)
				members[id] = append(members[id], e.Target)
			}
		}
		byName(members[id])
	}
	known := map[string]bool{}
	for _, id := range ports {
		r := g.Resources[id]
		var p switchPortProps
		_ = json.Unmarshal(r.Properties, &p)
		ext := ciscoValues(r.Extensions)
		name := portName(id)
		known[name] = true
		s.Ports.Rows = append(s.Ports.Rows, absentRow(name, r.Description, r.Status, p.AdminStatus, p.OperStatus,
			ext["oper_status_qualifier"], p.Speed, p.PortMode, p.Layer, p.Mtu, p.Duplex, p.Usage, ext["port_type"], channelOf[id]))
		s.device.Ports = append(s.device.Ports, nxos.DevicePort{Name: name, Status: r.Status, Mode: p.PortMode, SpeedMbps: speedMbps(p.Speed)})
	}
	for _, id := range aggregates {
		r := g.Resources[id]
		var p switchPortProps
		_ = json.Unmarshal(r.Properties, &p)
		s.PortChannels.Rows = append(s.PortChannels.Rows, absentRow(portName(id), r.Description, r.Status, p.AdminStatus,
			p.ChannelMode, p.MinLinks, p.ActivePorts, joinNames(members[id], portName)))
	}

	// Physical links, from this switch's own end.
	for _, e := range edgesOf(g, n.ID, "physical.ethernet") {
		c := connProps(g, e)
		remote, local, far := e.Target, c["source_port"], c["target_port"]
		if remote == n.ID {
			remote, local, far = e.Source, c["target_port"], c["source_port"]
		}
		role := "(not a fabric node)"
		if r := g.Resources[remote]; r != nil {
			if v := decodeNodeProperties(r.Properties).Role; v != "" {
				role = v
			}
		}
		s.Links.Rows = append(s.Links.Rows, absentRow(local, nameOf(g, remote), far, role, c["discovered_by"], c["link_state"]))
		if local == "" {
			continue
		}
		// A link names a port the document may not list on its own: the
		// port exists, its status is unknown.
		if !known[local] {
			known[local] = true
			s.device.Ports = append(s.device.Ports, nxos.DevicePort{Name: local})
		}
		label := nameOf(g, remote)
		if far != "" {
			label += " " + far
		}
		s.device.Links = append(s.device.Links, nxos.DeviceLink{Remote: label, LocalPort: local, DiscoveredVia: c["discovered_by"]})
	}
	sort.SliceStable(s.Links.Rows, func(i, j int) bool { return portLess(s.Links.Rows[i][0], s.Links.Rows[j][0]) })
	sort.SliceStable(s.device.Links, func(i, j int) bool { return portLess(s.device.Links[i].LocalPort, s.device.Links[j].LocalPort) })

	for _, e := range edgesOf(g, n.ID, "osiris.cisco.vpc.member") {
		domain := e.Source
		c := connProps(g, e)
		var peers []string
		for _, o := range edgesOf(g, domain, "osiris.cisco.vpc.member") {
			if o.Target != n.ID {
				peers = append(peers, nameOf(g, o.Target))
			}
		}
		sort.Strings(peers)
		var d map[string]string
		if r := g.Resources[domain]; r != nil {
			d = values(r.Properties)
		}
		s.VPC.Rows = append(s.VPC.Rows, absentRow(nameOf(g, domain), d["domain_id"], d["config_state"], d["virtual_ip"],
			c["role"], c["peer_status"], c["peer_status_qualifier"], strings.Join(peers, ", ")))
	}

	s.addPaths(g, n.ID, append(append([]string(nil), ports...), aggregates...), members, portName)
	for _, e := range edgesOf(g, n.ID, "osiris.cisco.l3out.node") {
		c := connProps(g, e)
		s.L3Outs.Rows = append(s.L3Outs.Rows, absentRow(nameOf(g, e.Source), tenantOf(g, e.Source), "node", c["node_profile"],
			c["router_id"], "", "", "", "", ""))
	}
	sortRows(s.L3Outs.Rows)

	ill, err := nxos.NewDeviceRenderer(s.device, document.Metadata{}, time.Time{}).Illustration()
	s.Illustration = illustrationText(ill, err)
	return s
}

// addPaths fills the paths this switch is a member of, through the
// switch itself or one of its ports, and what is bound to them.
func (s *SwitchReport) addPaths(g *graph.Graph, nodeID string, portIDs []string, members map[string][]string, portName func(string) string) {
	var paths []string
	pathPorts := map[string][]string{} // path ID -> front ports on this switch
	via := map[string]string{}         // path ID + port -> port-channel name
	seen := map[string]bool{}
	for _, at := range append([]string{nodeID}, portIDs...) {
		for _, e := range edgesOf(g, at, "osiris.cisco.path.member") {
			if e.Target != at {
				continue
			}
			c := connProps(g, e)
			var d map[string]string
			if r := g.Resources[e.Source]; r != nil {
				d = values(r.Properties)
			}
			member := "(this switch)"
			if at != nodeID {
				member = portName(at)
				if front := members[at]; len(front) > 0 {
					for _, id := range front {
						pathPorts[e.Source] = append(pathPorts[e.Source], portName(id))
						via[e.Source+"\x00"+portName(id)] = member
					}
				} else {
					pathPorts[e.Source] = append(pathPorts[e.Source], member)
				}
			}
			if !seen[e.Source] {
				seen[e.Source] = true
				paths = append(paths, e.Source)
			}
			s.Paths.Rows = append(s.Paths.Rows, absentRow(nameOf(g, e.Source), d["path_type"], d["aggregation"], member,
				c["fex_id"], c["local_oper_status"], c["remote_oper_status"]))
		}
	}
	sortRows(s.Paths.Rows)
	sort.Strings(paths)
	for _, p := range paths {
		badge := func(encap, detail string) {
			if encap == "" {
				return
			}
			for _, port := range pathPorts[p] {
				s.device.Badges = append(s.device.Badges, nxos.DeviceBadge{Port: port, Label: encap, Detail: detail, Via: via[p+"\x00"+port]})
			}
		}
		for _, e := range edgesOf(g, p, "osiris.cisco.epg.path") {
			c := connProps(g, e)
			s.EPGs.Rows = append(s.EPGs.Rows, absentRow(nameOf(g, e.Source), tenantOf(g, e.Source), nameOf(g, p),
				strings.Join(pathPorts[p], ", "), c["encap"], c["mode"], c["state"], c["instr_immediacy"]))
			badge(c["encap"], nameOf(g, e.Source))
		}
		for _, e := range edgesOf(g, p, "osiris.cisco.l3out.path") {
			c := connProps(g, e)
			s.L3Outs.Rows = append(s.L3Outs.Rows, absentRow(nameOf(g, e.Source), tenantOf(g, e.Source), nameOf(g, p), c["node_profile"],
				"", c["interface_profile"], c["interface_type"], c["address"], c["encap"], c["mode"]))
			badge(c["encap"], nameOf(g, e.Source))
		}
		for _, e := range edgesOf(g, p, "osiris.cisco.endpoint.learned") {
			var d map[string]string
			if r := g.Resources[e.Source]; r != nil {
				d = values(r.Properties)
			}
			s.Endpoints.Rows = append(s.Endpoints.Rows, absentRow(nameOf(g, e.Source), d["mac_address"], d["ip_addresses"],
				nameOf(g, p), connProps(g, e)["encap"]))
		}
	}
	sortRows(s.EPGs.Rows)
	sortRows(s.Endpoints.Rows)
}

func tenantOf(g *graph.Graph, id string) string {
	if r := g.Resources[id]; r != nil {
		return tenantFromNativeID(r.Provider.NativeID)
	}
	return ""
}

func absentRow(cells ...string) []string {
	for i, c := range cells {
		cells[i] = stringOrAbsent(c)
	}
	return cells
}

func sortRows(rows [][]string) {
	sort.SliceStable(rows, func(i, j int) bool {
		return strings.Join(rows[i], "\x00") < strings.Join(rows[j], "\x00")
	})
}

func joinNames(ids []string, name func(string) string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = name(id)
	}
	return strings.Join(out, ", ")
}

// portLess orders port names by their numbers ("eth1/2" before
// "eth1/10"), then lexically.
func portLess(a, b string) bool {
	num := func(s string) (prefix string, nums []int) {
		i := strings.IndexAny(s, "0123456789")
		if i < 0 {
			return s, nil
		}
		for _, p := range strings.Split(s[i:], "/") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return s, nil
			}
			nums = append(nums, n)
		}
		return s[:i], nums
	}
	pa, na := num(a)
	pb, nb := num(b)
	if pa != pb {
		return pa < pb
	}
	for i := 0; i < len(na) && i < len(nb); i++ {
		if na[i] != nb[i] {
			return na[i] < nb[i]
		}
	}
	if len(na) != len(nb) {
		return len(na) < len(nb)
	}
	return a < b
}

// speedMbps converts an ACI operational speed ("25G", "100M") to Mb/s,
// or "" for one that is no number ("inherit", "unknown").
func speedMbps(s string) string {
	factor := 1
	num, ok := strings.CutSuffix(s, "G")
	if ok {
		factor = 1000
	} else if num, ok = strings.CutSuffix(s, "M"); !ok {
		return ""
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return ""
	}
	return strconv.Itoa(n * factor)
}

func illustrationText(i nxos.Illustration, err error) string {
	switch {
	case err != nil:
		return "(unavailable)"
	case i == nxos.IllustrationFrontRear:
		return "confirmed illustration of this model, front and rear"
	case i == nxos.IllustrationFront:
		return "confirmed front illustration of this model; generated rear layout of the ports this document lists"
	case i == nxos.IllustrationGenerated:
		return "generated front and rear layout of the ports this document lists; no confirmed illustration of this model"
	}
	return "no front port to draw"
}

// NewSwitchTopologyRenderer returns the renderer of s's own draw.io
// file: front links, front VLAN encapsulations, and the rear (generated
// where no confirmed rear illustration exists).
func NewSwitchTopologyRenderer(s SwitchReport, md document.Metadata, artifactTime time.Time) *nxos.TopologyRenderer {
	return nxos.NewDeviceRenderer(s.device, md, artifactTime)
}
