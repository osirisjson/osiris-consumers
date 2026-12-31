// This file builds the format-neutral AWS report model: provenance, the
// accounts the snapshot exports or references, what the OSIRIS JSON
// Producer records about its own collection, one category per resource
// type with that type's own columns, routes, connections, groups and
// regions. It is read-only over the generic graph and lists every
// resource, connection and group exactly once.
package aws

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// xlsxRowThreshold is the row count of any one table that triggers the
// .xlsx companion workbook, the same as every other provider report.
const xlsxRowThreshold = 50

// Table is one titled report table; every row has one cell per header.
type Table struct {
	Title  string
	Header []string
	Rows   [][]string
}

// ReportModel is the complete, format-neutral AWS report.
type ReportModel struct {
	InputSHA256      string
	Timestamp        string
	Generator        *document.Generator
	Scope            scope
	ExtraMetadata    []string
	Resources        int
	ConnectionCount  int
	GroupCount       int
	ExportedAccounts []string // catalog titles of the exported accounts.
	CoreComplete     string   // metadata.osiris.aws.coverage.core_complete, or "(absent)".
	Unverified       []string // services whose pagination the OSIRIS JSON Producer did not verify.
	NotSucceeded     []string // services attempted with no success recorded.

	Accounts    Table
	CoreCalls   Table
	Categories  []Table // one per resource type present, typeTable order.
	Other       Table   // every type typeTable does not list.
	Routes      Table
	Connections Table
	Groups      Table
	Members     Table // every literal group membership.
	Regions     Table
	All         Table // every resource by identifier.
}

// tables lists every table in workbook order.
func (m ReportModel) tables() []Table {
	out := append([]Table{m.Accounts, m.CoreCalls}, m.Categories...)
	return append(out, m.Other, m.Routes, m.All, m.Connections, m.Groups, m.Members, m.Regions)
}

// NeedsXLSXCompanion reports whether any table the Markdown shows has
// more than xlsxRowThreshold rows.
func (m ReportModel) NeedsXLSXCompanion() bool {
	shown := append([]Table{m.Accounts, m.CoreCalls, m.Other, m.Routes, m.Connections, m.Groups, m.Regions}, m.Categories...)
	for _, t := range shown {
		if len(t.Rows) > xlsxRowThreshold {
			return true
		}
	}
	return false
}

// BuildReportModel builds the report over g. md and inputSHA carry the
// document's own provenance.
func BuildReportModel(g *graph.Graph, md document.Metadata, inputSHA string) ReportModel {
	cat, services := decodeCatalog(md), decodeServiceCoverage(md)
	m := ReportModel{
		InputSHA256: inputSHA, Timestamp: stringOrAbsent(md.Timestamp), Generator: md.Generator, Scope: decodeScope(md),
		Resources: len(g.ResourceIDs), ConnectionCount: len(g.ConnectionIDs), GroupCount: len(g.GroupIDs),
		CoreComplete: absent, Unverified: cat.Coverage.UnverifiedPagination,
		Accounts: buildAccounts(g, cat), CoreCalls: buildCoreCalls(cat),
		Routes: buildRoutes(g), Connections: buildConnections(g), Groups: buildGroups(g),
		Members: buildMembers(g), Regions: buildRegions(g), All: buildAll(g),
	}
	if v := cat.Coverage.CoreComplete; v != nil {
		m.CoreComplete = strconv.FormatBool(*v)
	}
	ok := map[string]bool{}
	for _, s := range services.Succeeded {
		ok[s] = true
	}
	for _, s := range services.Attempted {
		if !ok[s] {
			m.NotSucceeded = append(m.NotSucceeded, s)
		}
	}
	for k := range md.Extra {
		m.ExtraMetadata = append(m.ExtraMetadata, k)
	}
	sort.Strings(m.ExtraMetadata)
	for _, id := range sortedKeys(cat.Accounts) {
		if cat.Accounts[id].Coverage == coverageExported {
			m.ExportedAccounts = append(m.ExportedAccounts, cat.accountTitle(id))
		}
	}
	m.Categories, m.Other = buildCategories(g)
	return m
}

func sortedKeys[V any](in map[string]V) []string {
	out := make([]string, 0, len(in))
	for k := range in {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// buildAccounts lists every catalog account and every account a
// resource names, exported ones first.
func buildAccounts(g *graph.Graph, cat catalog) Table {
	t := Table{Title: "Accounts", Header: []string{"Account", "Name", "Coverage", "Organization", "Organization management account", "Resources"}}
	counts := map[string]int{}
	for id := range cat.Accounts {
		counts[id] = 0
	}
	for _, id := range g.ResourceIDs {
		if r := g.Resources[id]; r != nil && r.Provider.Account != "" {
			counts[r.Provider.Account]++
		}
	}
	ids := sortedKeys(counts)
	sort.SliceStable(ids, func(i, j int) bool {
		return cat.Accounts[ids[i]].Coverage == coverageExported && cat.Accounts[ids[j]].Coverage != coverageExported
	})
	for _, id := range ids {
		a := cat.Accounts[id]
		mgmt := ""
		if a.OrganizationID != "" {
			mgmt = cat.Organizations[a.OrganizationID].ManagementAccountID
		}
		t.Rows = append(t.Rows, []string{id, stringOrAbsent(a.Name), stringOrAbsent(a.Coverage),
			stringOrAbsent(a.OrganizationID), stringOrAbsent(mgmt), strconv.Itoa(counts[id])})
	}
	return t
}

func buildCoreCalls(cat catalog) Table {
	t := Table{Title: "Core operations", Header: []string{"Service", "Operation", "Outcome", "Pages", "Items"}}
	num := func(v *int) string {
		if v == nil {
			return absent
		}
		return strconv.Itoa(*v)
	}
	for _, o := range cat.Coverage.CoreOperations {
		t.Rows = append(t.Rows, []string{stringOrAbsent(o.Service), stringOrAbsent(o.Operation),
			stringOrAbsent(o.Outcome), num(o.Pages), num(o.Items)})
	}
	return t
}

// buildCategories lists every resource in its own type's table, and
// those of an unknown type in other.
func buildCategories(g *graph.Graph) (cats []Table, other Table) {
	other = Table{Title: "Other resources", Header: []string{"Type", "Name", "Native ID", "Account", "Region", "AWS type", "Status", "State", "Tags"}}
	for _, info := range typeTable {
		ids := append([]string(nil), g.ByType[info.typ]...)
		if len(ids) == 0 {
			continue
		}
		sort.Strings(ids)
		t := Table{Title: info.label, Header: []string{"Name", "Native ID", "Account", "Region", "Zone", "Status", "State"}}
		for _, c := range info.columns {
			t.Header = append(t.Header, c.header)
		}
		t.Header = append(t.Header, "Tags")
		for _, id := range ids {
			r := g.Resources[id]
			p := r.Provider
			row := []string{nameOrID(r.Name, id), stringOrAbsent(p.NativeID), stringOrAbsent(p.Account),
				stringOrAbsent(p.Region), stringOrAbsent(p.Zone), stringOrAbsent(r.Status), stringOrAbsent(r.State)}
			props := properties(r.Properties)
			for _, c := range info.columns {
				row = append(row, cellValue(props, c))
			}
			t.Rows = append(t.Rows, append(row, joinTags(r.Tags)))
		}
		cats = append(cats, t)
	}
	for _, typ := range sortedKeys(g.ByType) {
		if _, known := knownTypes[typ]; known {
			continue
		}
		ids := append([]string(nil), g.ByType[typ]...)
		sort.Strings(ids)
		for _, id := range ids {
			r := g.Resources[id]
			p := r.Provider
			other.Rows = append(other.Rows, []string{stringOrAbsent(typ), nameOrID(r.Name, id), stringOrAbsent(p.NativeID),
				stringOrAbsent(p.Account), stringOrAbsent(p.Region), stringOrAbsent(p.Type),
				stringOrAbsent(r.Status), stringOrAbsent(r.State), joinTags(r.Tags)})
		}
	}
	return cats, other
}

// buildRoutes lists every route of every route table. Target is every
// member of the route other than its destination and state, as
// "key=value": the OSIRIS JSON Producer names the target by its own
// kind.
func buildRoutes(g *graph.Graph) Table {
	t := Table{Title: "Routes", Header: []string{"Route table", "Native ID", "Destination", "Target", "State"}}
	ids := append([]string(nil), g.ByType["osiris.aws.routetable"]...)
	sort.Strings(ids)
	for _, id := range ids {
		r := g.Resources[id]
		var routes []map[string]json.RawMessage
		_ = json.Unmarshal(properties(r.Properties)["routes"], &routes)
		for _, route := range routes {
			get := func(k string) string {
				v, _ := property(route, k)
				return stringOrAbsent(v)
			}
			var target []string
			for _, k := range sortedKeys(route) {
				if v, ok := property(route, k); ok && k != "destination" && k != "state" {
					target = append(target, k+"="+v)
				}
			}
			t.Rows = append(t.Rows, []string{nameOrID(r.Name, id), stringOrAbsent(r.Provider.NativeID),
				get("destination"), stringOrAbsent(strings.Join(target, ", ")), get("state")})
		}
	}
	return t
}

// endpoint resolves a connection endpoint's display name and type.
func endpoint(g *graph.Graph, id string) (name, typ string) {
	if r := g.Resources[id]; r != nil {
		return nameOrID(r.Name, id), stringOrAbsent(r.Type)
	}
	return id, "(not a resource)"
}

func buildConnections(g *graph.Graph) Table {
	t := Table{Title: "Connections", Header: []string{"Type", "Source", "Source type", "Target", "Target type",
		"Direction", "Status", "State", "Properties", "ID", "Source ID", "Target ID"}}
	for _, id := range g.ConnectionIDs {
		c := g.Connections[id]
		if c == nil {
			continue
		}
		src, srcType := endpoint(g, c.Source)
		dst, dstType := endpoint(g, c.Target)
		props := properties(c.Properties)
		var kv []string
		for _, k := range sortedKeys(props) {
			if v, ok := property(props, k); ok {
				kv = append(kv, k+"="+v)
			}
		}
		t.Rows = append(t.Rows, []string{stringOrAbsent(c.Type), src, srcType, dst, dstType, stringOrAbsent(c.Direction),
			stringOrAbsent(c.Status), stringOrAbsent(c.State), stringOrAbsent(strings.Join(kv, ", ")), id, c.Source, c.Target})
	}
	return t
}

func buildGroups(g *graph.Graph) Table {
	t := Table{Title: "Groups", Header: []string{"Name", "Type", "Parent", "Members", "Children", "Member names", "ID"}}
	for _, id := range g.GroupIDs {
		grp := g.Groups[id]
		if grp == nil {
			continue
		}
		parent := "(root)"
		for _, pid := range g.ParentOfGroups[id] {
			if p := g.Groups[pid]; p != nil {
				parent = nameOrID(p.Name, pid)
				break
			}
		}
		names := "(none)"
		if members := g.GroupMembers[id]; len(members) > 0 {
			list := make([]string, len(members))
			for i, mid := range members {
				list[i], _ = endpoint(g, mid)
			}
			names = strings.Join(list, ", ")
		}
		t.Rows = append(t.Rows, []string{nameOrID(grp.Name, id), stringOrAbsent(grp.Type), parent,
			strconv.Itoa(len(g.GroupMembers[id])), strconv.Itoa(len(g.GroupChildren[id])), names, id})
	}
	return t
}

func buildMembers(g *graph.Graph) Table {
	t := Table{Title: "Group members", Header: []string{"Group", "Group type", "Group ID", "Member", "Member type", "Member ID"}}
	for _, gid := range g.GroupIDs {
		grp := g.Groups[gid]
		if grp == nil {
			continue
		}
		for _, mid := range g.GroupMembers[gid] {
			name, typ := endpoint(g, mid)
			t.Rows = append(t.Rows, []string{nameOrID(grp.Name, gid), stringOrAbsent(grp.Type), gid, name, typ, mid})
		}
	}
	return t
}

func buildRegions(g *graph.Graph) Table {
	t := Table{Title: "Regions", Header: []string{"Region", "Resources"}}
	counts := map[string]int{}
	for _, id := range g.ResourceIDs {
		if r := g.Resources[id]; r != nil {
			counts[stringOrAbsent(r.Provider.Region)]++
		}
	}
	for _, k := range sortedKeys(counts) {
		t.Rows = append(t.Rows, []string{k, strconv.Itoa(counts[k])})
	}
	return t
}

func buildAll(g *graph.Graph) Table {
	t := Table{Title: "All resources", Header: []string{"ID", "Name", "Type", "AWS type", "Native ID", "Account", "Region",
		"Zone", "Status", "State", "Description", "Tags"}}
	for _, id := range g.ResourceIDs {
		r := g.Resources[id]
		if r == nil {
			continue
		}
		p := r.Provider
		t.Rows = append(t.Rows, []string{id, nameOrID(r.Name, id), stringOrAbsent(r.Type), stringOrAbsent(p.Type),
			stringOrAbsent(p.NativeID), stringOrAbsent(p.Account), stringOrAbsent(p.Region), stringOrAbsent(p.Zone),
			stringOrAbsent(r.Status), stringOrAbsent(r.State), stringOrAbsent(r.Description), joinTags(r.Tags)})
	}
	return t
}

// joinTags renders tags as sorted "key=value" pairs, keys verbatim.
func joinTags(tags map[string]string) string {
	if len(tags) == 0 {
		return "(none)"
	}
	parts := make([]string, 0, len(tags))
	for _, k := range sortedKeys(tags) {
		parts = append(parts, k+"="+tags[k])
	}
	return strings.Join(parts, "; ")
}
