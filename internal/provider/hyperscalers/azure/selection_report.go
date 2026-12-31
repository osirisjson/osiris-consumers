// This file presents a resource-group selection in the Azure report:
// the partial-selection warning under the title, the Selection section
// of the Markdown (and so of the PDF converted from it), and the
// Selection sheet of the .xlsx companion. A report built without a
// selection has none of them.

package azure

import (
	"fmt"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/render/markdown"
	"go.osirisjson.org/consumers/internal/render/xlsx"
	"go.osirisjson.org/consumers/internal/scope"
)

// reportTOC is azureReportTOC with "Selection" after "Snapshot
// overview" when m has a selection.
func reportTOC(m ReportModel) []string {
	if m.Selection == nil {
		return azureReportTOC
	}
	out := make([]string, 0, len(azureReportTOC)+1)
	for _, h := range azureReportTOC {
		out = append(out, h)
		if h == "Snapshot overview" {
			out = append(out, "Selection")
		}
	}
	return out
}

// partialSelectionWarning states, right under the title, that some
// selectors matched no resource group.
func partialSelectionWarning(p *azureMDPrinter, m ReportModel) {
	sel := m.Selection
	if sel == nil || !sel.Partial() {
		return
	}
	q := make([]string, len(sel.Missing))
	for i, s := range sel.Missing {
		q[i] = `"` + markdown.Text(s) + `"`
	}
	p.linef("**Partial selection:** no resource group matched %s. This report covers only the matched resource groups.",
		strings.Join(q, ", "))
	p.blank()
}

// sectionSelection states what was selected and why: the selectors,
// the matched resource groups, the selected and snapshot counts, the
// context each rule added, the excluded connections, and every context
// resource with the connection that added it.
func sectionSelection(p *azureMDPrinter, m ReportModel) {
	sel := m.Selection
	p.line("## Selection")
	p.blank()
	p.line("The selected resource groups are kept whole. Resources from other resource groups are kept")
	p.line("only as structural context, each through one explicit connection the snapshot records, by")
	p.line("the rules below. A connection is kept only when both of its ends are selected; it keeps its")
	p.line("literal type and direction. Nothing is inferred from names, and no connection is added.")
	p.blank()
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	row := func(field, value string) { p.linef("| %s | %s |", field, value) }
	row("Policy", fmt.Sprintf("%s v%d", markdown.TableCell(sel.Policy), sel.PolicyVersion))
	row("Requested selectors", quotedCells(sel.Normalized))
	groups := make([]string, 0, len(sel.Matched))
	for _, mg := range sel.Matched {
		groups = append(groups, matchedLabel(mg))
	}
	row("Matched resource groups", markdown.TableCell(strings.Join(groups, ", ")))
	if sel.Partial() {
		row("Missing selectors", quotedCells(sel.Missing))
	} else {
		row("Missing selectors", "(none)")
	}
	if len(sel.Hints) > 0 {
		row("Hints", markdown.TableCell(strings.Join(sel.Hints, "; ")))
	}
	row("Resources", fmt.Sprintf("%d of %d in the snapshot: %d in the selected resource groups, %d context",
		sel.Resources.Selected, sel.Resources.Total, sel.Seeds, sel.Context()))
	excluded := "none excluded"
	if len(sel.Excluded) > 0 {
		parts := make([]string, len(sel.Excluded))
		for i, e := range sel.Excluded {
			parts[i] = fmt.Sprintf("%d %s", e.Connections, e.Reason)
		}
		excluded = "excluded: " + strings.Join(parts, ", ")
	}
	row("Connections", fmt.Sprintf("%d of %d in the snapshot; %s", sel.Connections.Selected, sel.Connections.Total, excluded))
	row("Groups", fmt.Sprintf("%d of %d in the snapshot: %s", sel.Groups.Selected, sel.Groups.Total, groupRoleCounts(sel)))
	row("File tag", "`"+sel.FileTag+"`")
	p.blank()
	p.line("The topology page states how many selected connections it draws as lines and how many it")
	p.line("shows by nesting or badges. The Snapshot overview, Hierarchy and Subscriptions sections still")
	p.line("describe the original snapshot boundary.")
	p.blank()
	if p.xlsxFileName != "" {
		p.linef("Every selected resource's role and inclusion evidence are also in the `Selection role` and `Selection evidence` columns of the All resources sheet in `%s`.",
			strings.ReplaceAll(p.xlsxFileName, "`", ""))
		p.blank()
	}

	p.line("### Context by rule")
	p.blank()
	if len(sel.ContextByRule) == 0 {
		p.line("No context resource: the selected resource groups record no relationship these rules follow.")
		p.blank()
	} else {
		p.line("| Rule | Description | Resources |")
		p.line("| --- | --- | --- |")
		for _, rc := range sel.ContextByRule {
			p.linef("| %s | %s | %d |", rc.Rule, markdown.TableCell(ScopeRuleDescriptions[rc.Rule]), rc.Resources)
		}
		p.blank()
	}

	type evRow struct{ name, typ, rg, rule, from string }
	byID := make(map[string]ResourceRow, len(m.AllResources))
	for _, r := range m.AllResources {
		if _, ok := byID[r.ResourceID]; !ok {
			byID[r.ResourceID] = r
		}
	}
	var rows []evRow
	for _, r := range m.AllResources {
		if sel.ResourceRole[r.ResourceID] != scope.RoleContext {
			continue
		}
		for _, e := range sel.Evidence[r.ResourceID] {
			from := e.From
			if f, ok := byID[e.From]; ok {
				from = f.Name
			}
			rows = append(rows, evRow{r.Name, r.Type, r.ResourceGroup, e.Rule, from})
		}
	}
	if len(rows) == 0 {
		return
	}
	p.line("### Context resources")
	p.blank()
	if len(rows) > azureXLSXRowThreshold && p.xlsxFileName != "" {
		p.linef("%d context resource row(s); each resource's rule and connection are in the `Selection role` and",
			len(rows))
		p.linef("`Selection evidence` columns of the All resources sheet in `%s`.", strings.ReplaceAll(p.xlsxFileName, "`", ""))
		p.blank()
		return
	}
	p.line("| Resource | Type | Resource group | Rule | Reached from |")
	p.line("| --- | --- | --- | --- | --- |")
	for _, r := range rows {
		p.linef("| %s | %s | %s | %s | %s |", markdown.TableCell(r.name), markdown.TableCell(r.typ),
			markdown.TableCell(r.rg), r.rule, markdown.TableCell(r.from))
	}
	p.blank()
}

// selectionSheet is the Selection summary as Field/Value rows.
func selectionSheet(m ReportModel) xlsx.Sheet {
	sel := m.Selection
	s := xlsx.Sheet{Name: "Selection", Header: []string{"Field", "Value"}}
	add := func(field, value string) { s.Rows = append(s.Rows, []string{field, value}) }
	add("Policy", fmt.Sprintf("%s v%d", sel.Policy, sel.PolicyVersion))
	for _, r := range sel.Requested {
		add("Requested selector", r)
	}
	for _, r := range sel.Normalized {
		add("Normalized selector", r)
	}
	for _, mg := range sel.Matched {
		add("Matched resource group", matchedLabel(mg)+" ["+mg.ID+"]")
	}
	for _, r := range sel.Missing {
		add("Missing selector", r)
	}
	for _, h := range sel.Hints {
		add("Hint", h)
	}
	add("Resources selected", strconv.Itoa(sel.Resources.Selected))
	add("Resources in snapshot", strconv.Itoa(sel.Resources.Total))
	add("Resources in the selected resource groups", strconv.Itoa(sel.Seeds))
	add("Context resources", strconv.Itoa(sel.Context()))
	for _, rc := range sel.ContextByRule {
		add("Context by rule "+rc.Rule, fmt.Sprintf("%d (%s)", rc.Resources, ScopeRuleDescriptions[rc.Rule]))
	}
	add("Connections selected", strconv.Itoa(sel.Connections.Selected))
	add("Connections in snapshot", strconv.Itoa(sel.Connections.Total))
	for _, e := range sel.Excluded {
		add("Connections excluded: "+e.Reason, strconv.Itoa(e.Connections))
	}
	add("Groups selected", strconv.Itoa(sel.Groups.Selected))
	add("Groups in snapshot", strconv.Itoa(sel.Groups.Total))
	add("File tag", sel.FileTag)
	add("File tag hash input", sel.HashInput)
	return s
}

// evidenceText is a context resource's evidence as one cell: each rule,
// connection and source resource, separated by "; ".
func evidenceText(ev []scope.Evidence) string {
	parts := make([]string, len(ev))
	for i, e := range ev {
		parts[i] = e.Rule + " via " + e.ConnectionID + " from " + e.From
	}
	return strings.Join(parts, "; ")
}

// matchedLabel is a matched resource group as "NAME (SUBSCRIPTION)".
func matchedLabel(mg scope.MatchedGroup) string {
	if mg.Qualifier == "" {
		return mg.Name
	}
	return mg.Name + " (" + mg.Qualifier + ")"
}

// groupRoleCounts counts the kept groups by role, in a fixed order.
func groupRoleCounts(sel *scope.Selection) string {
	n := map[string]int{}
	for _, role := range sel.GroupRole {
		n[role]++
	}
	var parts []string
	for _, role := range []string{scope.GroupMatched, scope.GroupSupporting, scope.GroupAncestor} {
		if n[role] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[role], role))
		}
	}
	return strings.Join(parts, ", ")
}

// quotedCells quotes each value for a Markdown table cell.
func quotedCells(list []string) string {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = `"` + s + `"`
	}
	return markdown.TableCell(strings.Join(q, ", "))
}
