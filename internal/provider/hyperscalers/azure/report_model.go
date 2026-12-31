// This file builds the format-neutral Azure report model: the
// document's own provenance (Signature), the management-group/
// subscription hierarchy, a resource-group inventory, and one tracked
// category per confirmed Azure resource type (icons.go's armTypeIcon
// set, expressed here as OSIRIS JSON types) plus a generic fallback
// category for anything unrecognized. Unlike the topology page, this
// report is a complete inventory it does not hide storage.volume or a
// resource group's own container.resourcegroup entry the way the
// curated topology page does; the resource group's own entry is instead
// disclosed via its own summary row, not dropped.
//
// It is read-only over the generic graph, never re-parsing the
// document; see report_render.go for the Markdown emission and
// report_xlsx.go for the .xlsx companion.
package azure

import (
	"sort"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/scope"
)

// resourceGroupType and the two hierarchy types this report reads.
const (
	resourceGroupType   = "logical.resourcegroup"
	managementGroupType = "logical.managementgroup"
	subscriptionType    = "logical.subscription"
	rgResourceType      = "container.resourcegroup"
)

// categoryOrder maps a confirmed OSIRIS JSON resource type (icons.go's
// armTypeIcon set) to its report section label, in emission order.
// "container.resourcegroup" is deliberately absent it is disclosed
// through the resource-group summary table instead of a category row,
// never both and never neither. A type not listed here (including one
// this package has simply not seen in a confirmed document yet) falls
// back to the "Other resources" category, never dropped.
var categoryOrder = []struct{ osirisjsonType, label string }{
	{"compute.vm", "Virtual Machines"},
	{"osiris.azure.storage", "Storage Accounts"},
	{"storage.volume", "Disks"},
	{"network.vpc", "Virtual Networks"},
	{"network.subnet", "Subnets"},
	{"network.security.group", "Network Security Groups"},
	{"osiris.azure.publicip", "Public IP Addresses"},
	{"network.loadbalancer", "Load Balancers"},
	{"network.interface", "Network Interfaces"},
	{"osiris.azure.bastion", "Bastion Hosts"},
	{"osiris.azure.sqlvm", "SQL Virtual Machines"},
}

const otherCategoryLabel = "Other resources"

// azureXLSXRowThreshold is the row count, per enumerable category, that
// triggers the .xlsx companion workbook, same used by other providers
// we set the default value to 50 raw after that the file is generated.
const azureXLSXRowThreshold = 50

// ResourceRow is one resource's disclosed inventory fields, common
// across every tracked category. ResourceGroup is resolved via its
// logical.resourcegroup membership, "(ungrouped)" when the document
// puts it in none. Tags is the resource's own "tags" map verbatim, a
// tag's key is user-defined, not a fixed Azure vocabulary, so it is
// never normalized (no case-folding, no trimming, no renaming): two
// resources spelling a tag differently really do have two different
// tags. A renderer pivots this into one column per distinct key it
// sees across the rows it is about to show, rather than one joined
// "key=value, ..." cell.
type ResourceRow struct {
	Name, ResourceID, Type, ResourceGroup, Region, ARMType, Status, State string
	Subscription                                                          string
	Tags                                                                  map[string]string
	// AddressRange is a subnet's or virtual network's recorded address
	// ranges, joined by ", "; "(absent)" when the document records none,
	// and "" for every other resource type.
	AddressRange string
}

// ConnectionRow is one connection as the document records it, with
// each endpoint's name and type resolved from the document ("(absent)"
// for an endpoint that names no resource).
type ConnectionRow struct {
	ID, Type, Direction, Name, Status, State string
	SourceID, SourceName, SourceType         string
	TargetID, TargetName, TargetType         string
}

// GroupRow is one group of any type: management group, subscription,
// resource group, region, or one this package does not recognize.
// Parent is the parent group's ID ("" at the root), Members and
// Children are the literal member and child counts.
type GroupRow struct {
	ID, Type, Name, ParentID, ParentName string
	Members, Children                    int
	MemberNames                          []string
}

// MemberRow is one literal group membership. MemberType is the member
// resource's type, or "(not a resource)" when the member ID names no
// resource in the document.
type MemberRow struct {
	GroupID, GroupType, GroupName    string
	MemberID, MemberName, MemberType string
}

// RegionCount is the number of resources whose provider.region is
// Region.
type RegionCount struct {
	Region    string
	Resources int
}

// ResourceCategory is one tracked type's full row set.
type ResourceCategory struct {
	Label string
	Rows  []ResourceRow
}

// ResourceGroupRow is one logical.resourcegroup's own summary: its
// fields from the document's own container.resourcegroup resource entry
// when one exists (a document could in principle carry the group
// without it), plus its total member count. Tags is verbatim, same
// no-normalization rule as ResourceRow.Tags.
type ResourceGroupRow struct {
	Name, Region, Status, State string
	Tags                        map[string]string
	ResourceCount               int
}

// SubscriptionRow is one subscription this document scopes or
// references: every entry of the document's own tenant/subscription
// catalog (catalog.go) plus any subscription a resource's
// provider.account names that the catalog does not list. Name, Tenant
// and Coverage are "(absent)" when neither the catalog nor the
// resources assert them, never invented. Resources counts the
// resources in this document whose provider.account is ID.
type SubscriptionRow struct {
	ID, Name, Tenant, Coverage string
	Resources                  int
}

// HierarchyRow is one management-group or subscription group, with its
// immediate parent's name ("(root)" when it has none) a flat table
// avoids needing tree rendering for what is, in every document seen so
// far, at most a handful of levels.
type HierarchyRow struct {
	Kind, Name, Parent string
}

// SignatureInfo is the document's own provenance: the exact input hash
// plus every "metadata" field the document carries. Every string is
// "(absent)" when the document did not carry it, never fabricated.
type SignatureInfo struct {
	InputSHA256                     string
	Timestamp                       string
	GeneratorName, GeneratorVersion string
	GeneratorURL                    string // empty, not "(absent)", when the render should omit the link
	ScopeName                       string // "" (not "(absent)") when absent the report title falls back to a plain title, never a fabricated name
	ScopePurpose                    string
	ScopeProviders                  []string
	ScopeAccounts                   []string
	// ScopeAccountNames is the catalog name of each scope account whose
	// catalog entry has coverage "exported", in ScopeAccounts order; an
	// account the catalog does not name that way contributes nothing.
	ScopeAccountNames []string
	ScopeRegions      []string
	ExtraMetadataKeys []string
}

// Totals is the document's own resource, connection and group count,
// straight from the generic graph.
type Totals struct {
	Resources, Connections, Groups int
}

// ReportModel is the complete, format-neutral Azure report.
type ReportModel struct {
	Signature      SignatureInfo
	Totals         Totals
	Hierarchy      []HierarchyRow
	Subscriptions  []SubscriptionRow
	ResourceGroups []ResourceGroupRow
	Categories     []ResourceCategory
	Other          ResourceCategory
	Regions        []string

	// Evidence collections, complete and in document declaration
	// order: every resource (resource-group entries included), every
	// connection, every group, every literal group membership, and the
	// per-region resource census. The Markdown shows Connections and
	// Groups (moved to the .xlsx companion above the row threshold);
	// the companion carries all five in full.
	AllResources []ResourceRow
	Connections  []ConnectionRow
	Groups       []GroupRow
	Memberships  []MemberRow
	RegionCounts []RegionCount

	// Selection is the resource-group selection this model was built
	// over, nil for the whole document. Set by the caller after
	// BuildReportModel; it adds the Selection section, the Selection
	// sheet and the selection columns, and changes nothing else.
	Selection *scope.Selection
}

// NeedsXLSXCompanion reports whether any tracked category (every
// confirmed category, "Other resources", or the resource-group summary
// itself) exceeds azureXLSXRowThreshold rows.
func (m ReportModel) NeedsXLSXCompanion() bool {
	if len(m.ResourceGroups) > azureXLSXRowThreshold || len(m.Other.Rows) > azureXLSXRowThreshold ||
		len(m.Subscriptions) > azureXLSXRowThreshold || len(m.Connections) > azureXLSXRowThreshold ||
		len(m.Groups) > azureXLSXRowThreshold {
		return true
	}
	for _, c := range m.Categories {
		if len(c.Rows) > azureXLSXRowThreshold {
			return true
		}
	}
	return false
}

// BuildReportModel builds the report over g. md and inputSHA carry the
// document's own provenance into the Signature section.
func BuildReportModel(g *graph.Graph, md document.Metadata, inputSHA string) ReportModel {
	nodeToRG := resourceGroupMembership(g)
	rgNames := resourceGroupNames(g)
	rgEntries := resourceGroupEntries(g, nodeToRG)

	labelFor := make(map[string]string, len(categoryOrder))
	order := make(map[string]int, len(categoryOrder))
	for i, c := range categoryOrder {
		labelFor[c.osirisjsonType] = c.label
		order[c.osirisjsonType] = i
	}
	rowsByType := make(map[string][]ResourceRow, len(categoryOrder))
	var other, all []ResourceRow
	regionSet := make(map[string]bool)
	regionCount := make(map[string]int)

	for _, id := range g.ResourceIDs {
		res := g.Resources[id]
		if res == nil {
			continue
		}
		// Every resource counts toward the regions it records, a
		// resource group's own entry included, even though that entry
		// gets no category row of its own.
		if res.Provider.Region != "" {
			regionSet[res.Provider.Region] = true
			regionCount[res.Provider.Region]++
		}
		row := ResourceRow{
			Name:          nameOrID(res.Name, id),
			ResourceID:    id,
			Type:          stringOrAbsent(res.Type),
			ResourceGroup: rgDisplayName(nodeToRG, rgNames, id),
			Region:        stringOrAbsent(res.Provider.Region),
			ARMType:       stringOrAbsent(res.Provider.Type),
			Status:        stringOrAbsent(res.Status),
			State:         stringOrAbsent(res.State),
			Subscription:  stringOrAbsent(subscriptionOf(res.Provider)),
			Tags:          res.Tags,
		}
		if ranges, ok := addressRanges(res.Type, res.Properties); ok {
			row.AddressRange = stringOrAbsent(addressRangeText(ranges))
		}
		all = append(all, row)
		// A resource group's own entry is folded into its group's row.
		// One no group claims has no such row, so it is listed here.
		if rgID, ok := nodeToRG[id]; ok && rgEntries[rgID] == res {
			continue
		}
		if _, ok := labelFor[res.Type]; ok {
			rowsByType[res.Type] = append(rowsByType[res.Type], row)
			continue
		}
		other = append(other, row)
	}

	var categories []ResourceCategory
	for _, c := range categoryOrder {
		categories = append(categories, ResourceCategory{Label: c.label, Rows: rowsByType[c.osirisjsonType]})
	}

	regions := make([]string, 0, len(regionSet))
	for r := range regionSet {
		regions = append(regions, r)
	}
	sort.Strings(regions)
	regionCounts := make([]RegionCount, 0, len(regions))
	for _, r := range regions {
		regionCounts = append(regionCounts, RegionCount{Region: r, Resources: regionCount[r]})
	}

	return ReportModel{
		Signature:      buildSignature(md, inputSHA),
		Totals:         Totals{Resources: len(g.ResourceIDs), Connections: len(g.ConnectionIDs), Groups: len(g.GroupIDs)},
		Hierarchy:      buildHierarchy(g),
		Subscriptions:  buildSubscriptions(g, decodeCatalog(md)),
		ResourceGroups: buildResourceGroups(g, nodeToRG, rgEntries),
		Categories:     categories,
		Other:          ResourceCategory{Label: otherCategoryLabel, Rows: other},
		Regions:        regions,
		AllResources:   all,
		Connections:    buildConnections(g),
		Groups:         buildGroups(g),
		Memberships:    buildMemberships(g),
		RegionCounts:   regionCounts,
	}
}

// endpoint resolves a connection endpoint's display name and type.
func endpoint(g *graph.Graph, id string) (name, typ string) {
	if res := g.Resources[id]; res != nil {
		return nameOrID(res.Name, id), stringOrAbsent(res.Type)
	}
	return "(absent)", "(absent)"
}

// buildConnections lists every connection in declaration order.
func buildConnections(g *graph.Graph) []ConnectionRow {
	rows := make([]ConnectionRow, 0, len(g.ConnectionIDs))
	for _, id := range g.ConnectionIDs {
		c := g.Connections[id]
		if c == nil {
			continue
		}
		srcName, srcType := endpoint(g, c.Source)
		tgtName, tgtType := endpoint(g, c.Target)
		rows = append(rows, ConnectionRow{
			ID: id, Type: stringOrAbsent(c.Type), Direction: stringOrAbsent(c.Direction),
			Name: stringOrAbsent(c.Name), Status: stringOrAbsent(c.Status), State: stringOrAbsent(c.State),
			SourceID: c.Source, SourceName: srcName, SourceType: srcType,
			TargetID: c.Target, TargetName: tgtName, TargetType: tgtType,
		})
	}
	return rows
}

// buildGroups lists every group in declaration order with its parent
// and literal member and child counts.
func buildGroups(g *graph.Graph) []GroupRow {
	rows := make([]GroupRow, 0, len(g.GroupIDs))
	for _, id := range g.GroupIDs {
		grp := g.Groups[id]
		if grp == nil {
			continue
		}
		row := GroupRow{
			ID: id, Type: stringOrAbsent(grp.Type), Name: nameOrID(grp.Name, id),
			Members: len(g.GroupMembers[id]), Children: len(g.GroupChildren[id]),
		}
		for _, pid := range g.ParentOfGroups[id] {
			if p := g.Groups[pid]; p != nil {
				row.ParentID, row.ParentName = pid, nameOrID(p.Name, pid)
				break
			}
		}
		for _, mid := range g.GroupMembers[id] {
			name, _ := endpoint(g, mid)
			if name == "(absent)" {
				name = mid
			}
			row.MemberNames = append(row.MemberNames, name)
		}
		rows = append(rows, row)
	}
	return rows
}

// buildMemberships lists every literal group membership, group by
// group in declaration order, members in their own literal order.
func buildMemberships(g *graph.Graph) []MemberRow {
	var rows []MemberRow
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil {
			continue
		}
		for _, mid := range g.GroupMembers[gid] {
			row := MemberRow{
				GroupID: gid, GroupType: stringOrAbsent(grp.Type), GroupName: nameOrID(grp.Name, gid),
				MemberID: mid, MemberName: mid, MemberType: "(not a resource)",
			}
			if res := g.Resources[mid]; res != nil {
				row.MemberName, row.MemberType = nameOrID(res.Name, mid), stringOrAbsent(res.Type)
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// resourceGroupMembership maps a resource ID to the ID of the
// logical.resourcegroup group that lists it as a member the same
// "effective container" rule the topology page uses (layout.go's
// buildHierarchyIndex), independently derived here since the report
// works directly over *graph.Graph, never the topology model.
func resourceGroupMembership(g *graph.Graph) map[string]string {
	nodeToRG := make(map[string]string)
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != resourceGroupType {
			continue
		}
		for _, mid := range g.GroupMembers[gid] {
			if _, already := nodeToRG[mid]; !already {
				nodeToRG[mid] = gid
			}
		}
	}
	return nodeToRG
}

// resourceGroupNames maps a logical.resourcegroup group ID to its own
// display name.
func resourceGroupNames(g *graph.Graph) map[string]string {
	names := make(map[string]string)
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != resourceGroupType {
			continue
		}
		names[gid] = nameOrID(grp.Name, gid)
	}
	return names
}

// resourceGroupEntries maps a logical.resourcegroup group ID to the
// container.resourcegroup resource describing that group: the first one
// among the group's members.
func resourceGroupEntries(g *graph.Graph, nodeToRG map[string]string) map[string]*document.Resource {
	entries := make(map[string]*document.Resource)
	for _, id := range g.ResourceIDs {
		res := g.Resources[id]
		if res == nil || res.Type != rgResourceType {
			continue
		}
		if rgID, ok := nodeToRG[id]; ok && entries[rgID] == nil {
			entries[rgID] = res
		}
	}
	return entries
}

// rgDisplayName resolves id's owning resource group's display name, or
// "(ungrouped)" when the document puts it in no resource group.
func rgDisplayName(nodeToRG, rgNames map[string]string, id string) string {
	rgID, ok := nodeToRG[id]
	if !ok {
		return "(ungrouped)"
	}
	if name, ok := rgNames[rgID]; ok {
		return name
	}
	return rgID
}

// buildHierarchy lists every management-group and subscription group,
// each with its immediate parent's own display name.
func buildHierarchy(g *graph.Graph) []HierarchyRow {
	var rows []HierarchyRow
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil {
			continue
		}
		var kind string
		switch grp.Type {
		case managementGroupType:
			kind = "Management Group"
		case subscriptionType:
			kind = "Subscription"
		default:
			continue
		}
		parent := "(root)"
		for _, pid := range g.ParentOfGroups[gid] {
			if p := g.Groups[pid]; p != nil {
				parent = nameOrID(p.Name, pid)
				break
			}
		}
		rows = append(rows, HierarchyRow{Kind: kind, Name: nameOrID(grp.Name, gid), Parent: parent})
	}
	return rows
}

// buildSubscriptions lists every subscription the catalog carries or a
// resource's provider.account names, the exported (scoped) ones first,
// then referenced ones, each group ordered by identifier. A tenant
// shows the catalog's tenant name alongside its identifier when the
// catalog names it; the tenant itself comes from the catalog entry,
// else from a resource of that subscription that asserts
// provider.tenant.
func buildSubscriptions(g *graph.Graph, c azureCatalog) []SubscriptionRow {
	resources := make(map[string]int)
	tenantSeen := make(map[string]string)
	for _, id := range g.ResourceIDs {
		res := g.Resources[id]
		if res == nil {
			continue
		}
		sub := subscriptionOf(res.Provider)
		if sub == "" {
			continue
		}
		resources[sub]++
		if _, ok := tenantSeen[sub]; !ok && res.Provider.Tenant != "" {
			tenantSeen[sub] = res.Provider.Tenant
		}
	}
	ids := make(map[string]bool, len(c.Subscriptions)+len(resources))
	for id := range c.Subscriptions {
		ids[id] = true
	}
	for id := range resources {
		ids[id] = true
	}
	rows := make([]SubscriptionRow, 0, len(ids))
	for id := range ids {
		entry := c.Subscriptions[id]
		row := SubscriptionRow{
			ID:        id,
			Name:      stringOrAbsent(entry.Name),
			Coverage:  stringOrAbsent(entry.Coverage),
			Tenant:    "(absent)",
			Resources: resources[id],
		}
		tenant := entry.TenantID
		if tenant == "" {
			tenant = tenantSeen[id]
		}
		if tenant != "" {
			row.Tenant = tenant
			if name, ok := c.tenantName(tenant); ok {
				row.Tenant = name + " (" + tenant + ")"
			}
		}
		rows = append(rows, row)
	}
	rank := func(coverage string) int {
		switch coverage {
		case coverageExported:
			return 0
		case coverageReferenceOnly:
			return 1
		default:
			return 2
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if ri, rj := rank(rows[i].Coverage), rank(rows[j].Coverage); ri != rj {
			return ri < rj
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

// buildResourceGroups lists every logical.resourcegroup group: its own
// container.resourcegroup resource's disclosed fields when the document
// carries one, plus its total member count (including that same self-
// entry, exactly as the document counts it).
func buildResourceGroups(g *graph.Graph, nodeToRG map[string]string, entries map[string]*document.Resource) []ResourceGroupRow {
	memberCount := make(map[string]int)
	for id, rgID := range nodeToRG {
		_ = id
		memberCount[rgID]++
	}

	var rows []ResourceGroupRow
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil || grp.Type != resourceGroupType {
			continue
		}
		row := ResourceGroupRow{
			Name:          nameOrID(grp.Name, gid),
			ResourceCount: memberCount[gid],
			Region:        "(absent)",
			Status:        "(absent)",
			State:         "(absent)",
		}
		if res := entries[gid]; res != nil {
			row.Region = stringOrAbsent(res.Provider.Region)
			row.Status = stringOrAbsent(res.Status)
			row.State = stringOrAbsent(res.State)
			row.Tags = res.Tags
		}
		rows = append(rows, row)
	}
	return rows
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
	scope := decodeAzureScope(md.Scope)
	s.ScopeName = scope.Name
	s.ScopePurpose = stringOrAbsent(scope.Purpose)
	s.ScopeProviders = scope.Providers
	s.ScopeAccounts = scope.Accounts
	catalog := decodeCatalog(md)
	for _, acc := range scope.Accounts {
		if entry, ok := catalog.Subscriptions[acc]; ok && entry.Coverage == coverageExported && entry.Name != "" {
			s.ScopeAccountNames = append(s.ScopeAccountNames, entry.Name)
		}
	}
	s.ScopeRegions = scope.Regions
	for k := range md.Extra {
		s.ExtraMetadataKeys = append(s.ExtraMetadataKeys, k)
	}
	sort.Strings(s.ExtraMetadataKeys)
	return s
}

// distinctTagKeys returns the sorted union of every key across tagMaps
// the column set a table pivots a set of row's Tags maps into
// (report_render.go, report_xlsx.go). Sorted only for deterministic
// output; a key's own spelling (case, spacing, symbols) is never
// altered, since a tag key is user-defined, not a fixed Azure
// taxonomy.
func distinctTagKeys(tagMaps []map[string]string) []string {
	seen := make(map[string]bool)
	for _, tags := range tagMaps {
		for k := range tags {
			seen[k] = true
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// tagValueOrAbsent returns tags[key], or "(absent)" when tags carries
// no such key evidence-state, never a blank cell that could be
// mistaken for an asserted empty value.
func tagValueOrAbsent(tags map[string]string, key string) string {
	if v, ok := tags[key]; ok {
		return v
	}
	return "(absent)"
}

// nameOrID returns name, or id when the document gave no name
// mirrors topology.Node.Label's own fallback rule.
func nameOrID(name, id string) string {
	if name == "" {
		return id
	}
	return name
}
