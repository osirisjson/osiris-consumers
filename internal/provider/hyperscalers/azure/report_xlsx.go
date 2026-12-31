// This file is the .xlsx companion renderer for the Azure report
// model: one sheet for subscriptions, one for resource groups, one per
// confirmed resource category and one for the "Other resources"
// fallback, the same
// whole-workbook-trigger pattern every other provider report uses
// (Cisco APIC, HPE Aruba Central): the moment any one tracked category
// crosses azureXLSXRowThreshold rows, every category gets a full sheet
// here regardless of its own size, so the companion file is always
// consistent rather than a patchwork of which category happened to be
// large in this particular document.
//
// No third-party dependency: internal/render/xlsx is a minimal,
// standard-library-only .xlsx writer with no styling or autofilter.
package azure

import (
	"context"
	"io"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/render/xlsx"
	"go.osirisjson.org/consumers/internal/scope"
)

// XLSXRenderer renders a ReportModel's resource-group and resource
// categories as a multi-sheet .xlsx workbook.
//
// The zero value is not usable; construct one with NewXLSXRenderer.
type XLSXRenderer struct {
	model ReportModel
}

// NewXLSXRenderer returns a renderer for model.
func NewXLSXRenderer(model ReportModel) *XLSXRenderer {
	return &XLSXRenderer{model: model}
}

// Render writes the .xlsx workbook to w.
func (r *XLSXRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return xlsx.Write(w, buildXLSXSheets(r.model))
}

func buildXLSXSheets(m ReportModel) []xlsx.Sheet {
	var sheets []xlsx.Sheet
	if m.Selection != nil {
		sheets = append(sheets, selectionSheet(m))
	}
	sheets = append(sheets, subscriptionsSheet(m.Subscriptions), resourceGroupsSheet(m.ResourceGroups))
	for _, c := range m.Categories {
		sheets = append(sheets, resourceSheet(c.Label, c.Rows))
	}
	sheets = append(sheets, resourceSheet(otherCategoryLabel, m.Other.Rows))
	// Evidence sheets, appended after every pre-existing sheet: every
	// resource, connection, group and membership by identifier, and the
	// region census, so the workbook alone covers the whole document.
	sheets = append(sheets,
		allResourcesSheet(m.AllResources, m.Selection),
		connectionsSheet(m.Connections),
		groupsSheet(m.Groups, m.Selection),
		membershipsSheet(m.Memberships),
		regionsSheet(m.RegionCounts),
	)
	return sheets
}

// allResourcesSheet lists every resource, resource-group entries
// included, with its identifier; tags as sorted key=value pairs (the
// category sheets carry one column per tag key).
// A scoped workbook adds each resource's selection role and evidence.
func allResourcesSheet(rows []ResourceRow, sel *scope.Selection) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "All resources",
		Header: []string{"ID", "Name", "Type", "ARM Type", "Subscription", "Resource Group", "Region", "Status", "State", "Tags"},
	}
	if sel != nil {
		s.Header = append(s.Header, "Selection role", "Selection evidence")
	}
	for _, r := range rows {
		row := []string{r.ResourceID, r.Name, r.Type, r.ARMType, r.Subscription, r.ResourceGroup,
			r.Region, r.Status, r.State, joinTags(r.Tags)}
		if sel != nil {
			row = append(row, sel.ResourceRole[r.ResourceID], evidenceText(sel.Evidence[r.ResourceID]))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}

func connectionsSheet(rows []ConnectionRow) xlsx.Sheet {
	s := xlsx.Sheet{
		Name: "Connections",
		Header: []string{"ID", "Type", "Direction", "Name", "Status", "State",
			"Source ID", "Source name", "Source type", "Target ID", "Target name", "Target type"},
	}
	for _, c := range rows {
		s.Rows = append(s.Rows, []string{c.ID, c.Type, c.Direction, c.Name, c.Status, c.State,
			c.SourceID, c.SourceName, c.SourceType, c.TargetID, c.TargetName, c.TargetType})
	}
	return s
}

// groupsSheet lists every group. A scoped workbook adds each group's
// selection role and its member and child counts in the snapshot,
// before filtering.
func groupsSheet(rows []GroupRow, sel *scope.Selection) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "Groups",
		Header: []string{"ID", "Type", "Name", "Parent ID", "Parent name", "Members", "Children"},
	}
	if sel != nil {
		s.Header = append(s.Header, "Selection role", "Members in snapshot", "Children in snapshot")
	}
	for _, g := range rows {
		row := []string{g.ID, g.Type, g.Name, g.ParentID, g.ParentName,
			strconv.Itoa(g.Members), strconv.Itoa(g.Children)}
		if sel != nil {
			snap := sel.GroupSnapshot[g.ID]
			row = append(row, sel.GroupRole[g.ID], strconv.Itoa(snap.Members), strconv.Itoa(snap.Children))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}

func membershipsSheet(rows []MemberRow) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "Group members",
		Header: []string{"Group ID", "Group type", "Group name", "Member ID", "Member name", "Member type"},
	}
	for _, r := range rows {
		s.Rows = append(s.Rows, []string{r.GroupID, r.GroupType, r.GroupName, r.MemberID, r.MemberName, r.MemberType})
	}
	return s
}

func regionsSheet(rows []RegionCount) xlsx.Sheet {
	s := xlsx.Sheet{Name: "Regions", Header: []string{"Region", "Resources"}}
	for _, r := range rows {
		s.Rows = append(s.Rows, []string{r.Region, strconv.Itoa(r.Resources)})
	}
	return s
}

// joinTags renders tags as sorted "key=value" pairs joined by "; ".
func joinTags(tags map[string]string) string {
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+tags[k])
	}
	return strings.Join(parts, "; ")
}

// subscriptionsSheet lists every subscription row as the Markdown
// Subscriptions table does.
func subscriptionsSheet(rows []SubscriptionRow) xlsx.Sheet {
	s := xlsx.Sheet{Name: "Subscriptions", Header: []string{"Subscription", "Name", "Tenant", "Coverage", "Resources"}}
	for _, r := range rows {
		s.Rows = append(s.Rows, []string{r.ID, r.Name, r.Tenant, r.Coverage, strconv.Itoa(r.Resources)})
	}
	return s
}

// resourceGroupsSheet pivots row's own Tags maps into one column per
// distinct key seen across them (report_render.go's Markdown table
// does the same pivot; see distinctTagKeys).
func resourceGroupsSheet(rows []ResourceGroupRow) xlsx.Sheet {
	tagMaps := make([]map[string]string, len(rows))
	for i, rg := range rows {
		tagMaps[i] = rg.Tags
	}
	tagKeys := distinctTagKeys(tagMaps)

	s := xlsx.Sheet{
		Name:   "Resource groups",
		Header: append([]string{"Name", "Region", "Status", "State", "Resources"}, tagKeys...),
	}
	for _, rg := range rows {
		row := []string{rg.Name, rg.Region, rg.Status, rg.State, strconv.Itoa(rg.ResourceCount)}
		for _, k := range tagKeys {
			row = append(row, tagValueOrAbsent(rg.Tags, k))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}

// resourceSheet pivots row's own Tags maps the same way
// resourceGroupsSheet does.
func resourceSheet(label string, rows []ResourceRow) xlsx.Sheet {
	tagMaps := make([]map[string]string, len(rows))
	for i, r := range rows {
		tagMaps[i] = r.Tags
	}
	tagKeys := distinctTagKeys(tagMaps)

	withRange := labelShowsAddressRange(label)
	header := []string{"Name"}
	if withRange {
		header = append(header, "Address range")
	}
	s := xlsx.Sheet{
		Name:   label,
		Header: append(append(header, "Resource Group", "Region", "ARM Type", "Status", "State"), tagKeys...),
	}
	for _, r := range rows {
		row := []string{r.Name}
		if withRange {
			row = append(row, r.AddressRange)
		}
		row = append(row, r.ResourceGroup, r.Region, r.ARMType, r.Status, r.State)
		for _, k := range tagKeys {
			row = append(row, tagValueOrAbsent(r.Tags, k))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}
