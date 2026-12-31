// This file builds the format-neutral Cisco Catalyst SD-WAN Manager
// report model: the document's own signature, every network.router and
// SD-WAN controller this snapshot describes (a Catalyst SD-WAN Manager
// document may carry more than one, unlike Cisco NX-OS's single switch,
// and may carry controllers only), an interface census attributed back
// to its own owning device, and the site groups this fleet belongs to.
// It is read-only over the generic graph, never re-parsing the
// document; see report_render.go for the Markdown emission and
// catalystsdwanmanager.go for the Applies trigger this shares.
package catalystsdwanmanager

import (
	"encoding/json"
	"sort"
	"strconv"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// ReportModel is the complete, format-neutral Cisco Catalyst SD-WAN
// Manager report.
type ReportModel struct {
	Signature   SignatureInfo
	Routers     []RouterInfo
	Controllers []RouterInfo // every osiris.cisco.controller; same fields as a router.
	Ports       PortSummary
	Sites       []SiteInfo
}

// sdwanXLSXRowThreshold is the row count, per enumerable category,
// triggering the .xlsx companion workbook, same used by other providers
// we set the default value to 50 raw after that the file is generated.
const sdwanXLSXRowThreshold = 50

// NeedsXLSXCompanion reports whether any enumerable category (routers,
// controllers, ports) exceeds sdwanXLSXRowThreshold rows.
func (m ReportModel) NeedsXLSXCompanion() bool {
	return len(m.Routers) > sdwanXLSXRowThreshold ||
		len(m.Controllers) > sdwanXLSXRowThreshold ||
		len(m.Ports.Rows) > sdwanXLSXRowThreshold
}

// SignatureInfo is the document's own provenance: the exact input hash
// plus every "metadata" field the document carries. Every string is
// "(absent)" when the document didn't carry it, never fabricated.
// ScopeSites and ScopeClusters are carried by this OSIRIS JSON
// Producer's own "metadata.scope" (the fleet's site codes and the
// Catalyst SD-WAN Manager cluster that manages them) beyond the generic
// name/description/purpose/ providers every OSIRIS JSON Producer's
// scope may carry.
type SignatureInfo struct {
	InputSHA256                     string
	Timestamp                       string
	GeneratorName, GeneratorVersion string
	GeneratorURL                    string // empty, not "(absent)", when the render should omit the link
	ScopeName, ScopeDescription     string
	ScopePurpose                    string
	ScopeProviders                  []string
	ScopeSites, ScopeClusters       []string
	ExtraMetadataKeys               []string
}

// reportScope is the subset of "metadata.scope" the Signature section
// discloses.
type reportScope struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Purpose     string   `json:"purpose"`
	Providers   []string `json:"providers"`
	Sites       []string `json:"sites"`
	Clusters    []string `json:"clusters"`
}

func decodeReportScope(raw json.RawMessage) reportScope {
	var s reportScope
	if len(raw) == 0 {
		return s
	}
	_ = json.Unmarshal(raw, &s)
	return s
}

func buildSignature(md document.Metadata, inputSHA string) SignatureInfo {
	s := SignatureInfo{
		InputSHA256: inputSHA,
		Timestamp:   stringOrAbsent(md.Timestamp),
	}
	if md.Generator != nil {
		s.GeneratorName = stringOrAbsent(md.Generator.Name)
		s.GeneratorVersion = stringOrAbsent(md.Generator.Version)
		s.GeneratorURL = md.Generator.URL
	} else {
		s.GeneratorName = "(absent)"
		s.GeneratorVersion = "(absent)"
	}
	scope := decodeReportScope(md.Scope)
	s.ScopeName = stringOrAbsent(scope.Name)
	s.ScopeDescription = stringOrAbsent(scope.Description)
	s.ScopePurpose = stringOrAbsent(scope.Purpose)
	s.ScopeProviders = scope.Providers
	s.ScopeSites = scope.Sites
	s.ScopeClusters = scope.Clusters
	for k := range md.Extra {
		s.ExtraMetadataKeys = append(s.ExtraMetadataKeys, k)
	}
	sort.Strings(s.ExtraMetadataKeys)
	return s
}

// RouterInfo is one network.router or osiris.cisco.controller resource,
// one of possibly several devices a Catalyst SD-WAN Manager document
// describes for its own site, or (SiteRole "neighbor") references at
// another site.
type RouterInfo struct {
	ID, Name, NativeID          string
	ProviderType                string // provider.type, literal (e.g. "vsmart").
	Model, Manufacturer, Serial string
	SystemIP, SoftwareVersion   string
	SiteRole                    string // "neighbor" for a device at another site, "(absent)" otherwise.
	Status, State               string // resource-level, literal ("active"/"degraded"/... ; "reachable"/...).
	StateDescription            string // extension's own human-readable elaboration on State (e.g. "All daemons up").
	Health                      string
	CertificateValidity         string
	ChassisNumber               string
	SiteID                      string
	UpSince, LastUpdate         string
	ConnectedManager            []string // extension's own "connected_manager" list, the Catalyst SD-WAN Manager controller(s) this router reports being managed by.
	Site                        string   // the name of the group (e.g. a logical.site) this device is a member of, else its provider.site, never the raw numeric SiteID.
}

// routerProperties is the subset of a device resource's properties this
// package reads. ManagementIP is read by the confirmed panel only: the
// OSIRIS JSON Producer carries an overlay system IP as an extension
// instead, which is not a management address.
type routerProperties struct {
	ManagementIP string `json:"management_ip"`
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	SerialNumber string `json:"serial_number"`
	Version      string `json:"version"`
}

// routerExtensions is the subset of a network.router resource's
// "extensions.osiris.cisco.catalystsdwanmanager" object this report reads.
type routerExtensions struct {
	CertificateValidity string   `json:"certificate_validity"`
	ChassisNumber       string   `json:"chassis_number"`
	ConnectedManager    []string `json:"connected_manager"`
	Health              string   `json:"health"`
	LastUpdate          string   `json:"last_update"`
	SiteID              string   `json:"site_id"`
	SiteRole            string   `json:"site_role"`
	StateDescription    string   `json:"state_description"`
	SystemIP            string   `json:"system_ip"`
	UpSince             string   `json:"up_since"`
}

func decodeRouterExtensions(raw json.RawMessage) routerExtensions {
	var e struct {
		Manager routerExtensions `json:"osiris.cisco.catalystsdwanmanager"`
	}
	if len(raw) == 0 {
		return e.Manager
	}
	_ = json.Unmarshal(raw, &e)
	return e.Manager
}

// siteNameFor returns the name of the first (sorted) group routerID is
// a member of (e.g. logical.site "BRANCH-00"), else the resource's own
// provider.site (a device at another site is never a group member), or
// "(absent)" when it has neither. It never returns the raw numeric
// SiteID extension field, which names the same site far less legibly.
func siteNameFor(g *graph.Graph, routerID string) string {
	groups := append([]string(nil), g.MemberOfGroups[routerID]...)
	sort.Strings(groups)
	if len(groups) > 0 {
		if grp := g.Groups[groups[0]]; grp != nil {
			return labelOr(grp.Name, groups[0])
		}
	}
	if r := g.Resources[routerID]; r != nil {
		return stringOrAbsent(r.Provider.Site)
	}
	return "(absent)"
}

// buildDevices reads every resource of type typ under ProviderName
// once, sorted by ID, one RouterInfo per device never assuming exactly
// one the way Cisco NX-OS's single-switch buildSwitch does.
func buildDevices(g *graph.Graph, typ string) []RouterInfo {
	var out []RouterInfo
	for _, id := range sortedByType(g, typ) {
		r := g.Resources[id]
		if r.Provider.Name != ProviderName {
			continue
		}
		var props routerProperties
		_ = json.Unmarshal(r.Properties, &props)
		ext := decodeRouterExtensions(r.Extensions)
		out = append(out, RouterInfo{
			ID: id, Name: labelOr(r.Name, id), NativeID: stringOrAbsent(r.Provider.NativeID),
			ProviderType: stringOrAbsent(r.Provider.Type), SiteRole: stringOrAbsent(ext.SiteRole),
			Model: stringOrAbsent(props.Model), Manufacturer: stringOrAbsent(props.Manufacturer),
			Serial: stringOrAbsent(props.SerialNumber), SystemIP: stringOrAbsent(ext.SystemIP),
			SoftwareVersion: stringOrAbsent(props.Version),
			Status:          stringOrAbsent(r.Status), State: stringOrAbsent(r.State),
			StateDescription: stringOrAbsent(ext.StateDescription),
			Health:           stringOrAbsent(ext.Health), CertificateValidity: stringOrAbsent(ext.CertificateValidity),
			ChassisNumber: stringOrAbsent(ext.ChassisNumber), SiteID: stringOrAbsent(ext.SiteID),
			UpSince: stringOrAbsent(ext.UpSince), LastUpdate: stringOrAbsent(ext.LastUpdate),
			ConnectedManager: ext.ConnectedManager, Site: siteNameFor(g, id),
		})
	}
	return out
}

// PortSummary is the interface census across every device this document
// describes (network.router.port of a router, network.interface of a
// controller): aggregate counts for the Markdown report, plus Rows
// every interface individually, each naming its own owning device.
type PortSummary struct {
	Total         int
	ByAdminStatus []KV
	ByStatus      []KV // resource-level status: active/degraded/inactive/...
	Rows          []PortInfo
}

// PortInfo is one network.router.port or network.interface resource.
// DeviceName is resolved from the document's own "contains" connection
// (source the device, target the port), never inferred from naming.
// PublicIP and PrivateIP come from "properties.ip_addresses" (a
// router.port may carry more than one private address; joined for
// display, never truncated).
type PortInfo struct {
	DeviceName            string
	Name                  string
	Status, AdminStatus   string
	OperStatus            string
	SpeedMbps, MTU, VPNID string
	MACAddress            string
	PublicIP              string
	PrivateIP             []string
	Color, NATType        string
	SiteRole              string // "neighbor" for an interface at another site, "(absent)" otherwise.
}

// portProperties is the subset of a network.router.port resource's
// properties this report reads.
type portProperties struct {
	AdminStatus   string          `json:"admin_status"`
	InterfaceName string          `json:"interface_name"`
	IPAddresses   portIPAddresses `json:"ip_addresses"`
	MACAddress    string          `json:"mac_address"`
	MTU           *int64          `json:"mtu"`
	OperStatus    string          `json:"oper_status"`
	SpeedMbps     *int64          `json:"speed_mbps"`
	VPNID         string          `json:"vpn_id"`
}

type portIPAddresses struct {
	PublicIP  string   `json:"public_ip"`
	PrivateIP []string `json:"private_ip"`
}

// portExtensions is the subset of a network.router.port resource's
// "extensions.osiris.cisco.catalystsdwanmanager" object this report
// reads: the SD-WAN transport color and the NAT type this OSIRIS JSON
// Producer's own vendor extension namespace carries, never a generic
// OSIRIS JSON field.
type portExtensions struct {
	Color    string `json:"color"`
	NATType  string `json:"nat_type"`
	SiteRole string `json:"site_role"`
}

func decodePortExtensions(raw json.RawMessage) portExtensions {
	var e struct {
		Manager portExtensions `json:"osiris.cisco.catalystsdwanmanager"`
	}
	if len(raw) == 0 {
		return e.Manager
	}
	_ = json.Unmarshal(raw, &e)
	return e.Manager
}

// deviceNameFor returns the name of the device that "contains" portID
// (the document's own "contains" connection, source the device, target
// the port), or "(absent)" when no such connection resolves never
// inferred from the port's own native-ID prefix.
func deviceNameFor(g *graph.Graph, portID string) string {
	for _, idx := range g.InEdges[portID] {
		e := g.Edges[idx]
		if e.Type != "contains" {
			continue
		}
		if r, ok := g.Resources[e.Source]; ok {
			return labelOr(r.Name, e.Source)
		}
	}
	return "(absent)"
}

// portTypes are the resource types the port census covers: a router's
// own ports and a controller's own interfaces.
var portTypes = []string{"network.router.port", "network.interface"}

// buildPortSummary reads every portTypes resource under ProviderName
// once, by type then ID, across every device in the document.
func buildPortSummary(g *graph.Graph) PortSummary {
	var s PortSummary
	byAdmin := map[string]int{}
	byStatus := map[string]int{}
	var ids []string
	for _, typ := range portTypes {
		ids = append(ids, sortedByType(g, typ)...)
	}
	for _, id := range ids {
		r := g.Resources[id]
		if r.Provider.Name != ProviderName {
			continue
		}
		var p portProperties
		_ = json.Unmarshal(r.Properties, &p)
		ext := decodePortExtensions(r.Extensions)
		s.Total++
		if p.AdminStatus != "" {
			byAdmin[p.AdminStatus]++
		}
		if r.Status != "" {
			byStatus[r.Status]++
		}
		name := p.InterfaceName
		if name == "" {
			name = labelOr(r.Name, id)
		}
		s.Rows = append(s.Rows, PortInfo{
			DeviceName: deviceNameFor(g, id), Name: name,
			Status: stringOrAbsent(r.Status), AdminStatus: stringOrAbsent(p.AdminStatus),
			OperStatus: stringOrAbsent(p.OperStatus),
			SpeedMbps:  int64OrAbsent(p.SpeedMbps), MTU: int64OrAbsent(p.MTU), VPNID: stringOrAbsent(p.VPNID),
			MACAddress: stringOrAbsent(p.MACAddress), PublicIP: stringOrAbsent(p.IPAddresses.PublicIP),
			PrivateIP: p.IPAddresses.PrivateIP,
			Color:     stringOrAbsent(ext.Color), NATType: stringOrAbsent(ext.NATType),
			SiteRole: stringOrAbsent(ext.SiteRole),
		})
	}
	s.ByAdminStatus = sortedKV(byAdmin)
	s.ByStatus = sortedKV(byStatus)
	return s
}

// SiteInfo is one group this document's devices belong to (this OSIRIS
// JSON Producer's own fixtures use "logical.site", but nothing here
// assumes that type every group is read the same way, literally).
type SiteInfo struct {
	ID, Name, Type      string
	Latitude, Longitude string
	Members             int
}

type siteProperties struct {
	GeoLocation struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	} `json:"geo_location"`
}

// buildSites lists every group in the document, sorted by name then ID,
// with its own geo-location when present and its own member count never
// filtered by group type, since this package does not assume every
// Catalyst SD-WAN Manager document's own site group carries the same
// type its one reviewed fixture happens to use.
func buildSites(g *graph.Graph) []SiteInfo {
	type keyed struct {
		id string
		v  SiteInfo
	}
	var rows []keyed
	for _, id := range g.GroupIDs {
		grp := g.Groups[id]
		if grp == nil {
			continue
		}
		var p siteProperties
		_ = json.Unmarshal(grp.Properties, &p)
		v := SiteInfo{ID: id, Name: labelOr(grp.Name, id), Type: stringOrAbsent(grp.Type), Members: len(grp.Members)}
		v.Latitude, v.Longitude = "(absent)", "(absent)"
		if p.GeoLocation.Latitude != nil {
			v.Latitude = strconv.FormatFloat(*p.GeoLocation.Latitude, 'f', -1, 64)
		}
		if p.GeoLocation.Longitude != nil {
			v.Longitude = strconv.FormatFloat(*p.GeoLocation.Longitude, 'f', -1, 64)
		}
		rows = append(rows, keyed{id: id, v: v})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].v.Name != rows[j].v.Name {
			return rows[i].v.Name < rows[j].v.Name
		}
		return rows[i].id < rows[j].id
	})
	out := make([]SiteInfo, len(rows))
	for i, r := range rows {
		out[i] = r.v
	}
	return out
}

// BuildReportModel builds the report over g. md and inputSHA carry the
// document's own provenance into the Signature section; neither is
// re-derived from g.
func BuildReportModel(g *graph.Graph, md document.Metadata, inputSHA string) ReportModel {
	return ReportModel{
		Signature:   buildSignature(md, inputSHA),
		Routers:     buildDevices(g, "network.router"),
		Controllers: buildDevices(g, "osiris.cisco.controller"),
		Ports:       buildPortSummary(g),
		Sites:       buildSites(g),
	}
}

// KV is one sorted-order key/count pair for a breakdown table.
type KV struct {
	Key   string
	Count int
}

// sortedByType returns g.ByType[typ], copied and sorted by ID, so
// every builder that reads one resource type gets the same
// deterministic order without repeating the copy-then-sort.
func sortedByType(g *graph.Graph, typ string) []string {
	ids := append([]string(nil), g.ByType[typ]...)
	sort.Strings(ids)
	return ids
}

// labelOr returns name, or id when name is empty every resource's
// own display fallback.
func labelOr(name, id string) string {
	if name == "" {
		return id
	}
	return name
}

func stringOrAbsent(s string) string {
	if s == "" {
		return "(absent)"
	}
	return s
}

// int64OrAbsent formats v, or "(absent)" when the document's own
// properties carried no such field distinguished from a genuine 0 by
// v being a nil pointer, never by treating 0 as missing.
func int64OrAbsent(v *int64) string {
	if v == nil {
		return "(absent)"
	}
	return strconv.FormatInt(*v, 10)
}

// sortedKV turns a key-to-count map into a deterministic, key-sorted
// slice.
func sortedKV(m map[string]int) []KV {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KV, len(keys))
	for i, k := range keys {
		out[i] = KV{Key: k, Count: m[k]}
	}
	return out
}
