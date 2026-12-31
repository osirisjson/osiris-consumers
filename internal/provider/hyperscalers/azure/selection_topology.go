// This file adds the resource-group selection to the Azure topology
// page: a banner under the title row that states what was selected,
// from what, and how every selected connection appears on the page.
// Without a selection the page is unchanged.

package azure

import (
	"fmt"
	"strings"

	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/scope"
)

// Selection banner geometry, in mxGraph user units.
const (
	bannerH   = 84
	bannerGap = 10
)

// bannerStyle is the selection banner: plain left-aligned text on a
// pale box, so it reads as a disclosure rather than a resource.
const bannerStyle = "text;html=1;align=left;verticalAlign=top;whiteSpace=wrap;fontSize=11;spacingLeft=6;spacingTop=2;strokeColor=#d6b656;fillColor=#fff2cc;"

// RelationshipCounts accounts for every connection of the page's model:
// drawn as a line, represented without a line (a badge or a nesting),
// or not drawn because the page does not show an endpoint's type.
type RelationshipCounts struct {
	Drawn, Represented, NotDrawn int
}

// WithSelection makes r render a selected page: the title says so and a
// banner discloses sel. It returns r.
func (r *TopologyRenderer) WithSelection(sel *scope.Selection) *TopologyRenderer {
	r.selection = sel
	return r
}

// Page returns the page size r renders on.
func (r *TopologyRenderer) Page() PageInfo {
	_, _, _, page := r.layoutTopology(buildHierarchyIndex(r.model))
	return page
}

// RelationshipCounts returns how the last Render showed every
// connection of the model. It is the zero value before Render.
func (r *TopologyRenderer) RelationshipCounts() RelationshipCounts { return r.counts }

// headerHeight is the vertical space above the content: the logo and
// title row, plus the banner on a selected page.
func (r *TopologyRenderer) headerHeight() int {
	if r.selection == nil {
		return headerH
	}
	return headerH + bannerH + bannerGap
}

// emitSelectionBanner writes the banner. It runs after the edges, so
// the relationship counts are final.
func (r *TopologyRenderer) emitSelectionBanner(p *xmlPrinter, pageW int) {
	sel := r.selection
	var lines []string

	groups := make([]string, 0, len(sel.Matched))
	for _, m := range sel.Matched {
		g := escapeHTML(m.Name)
		if m.Qualifier != "" {
			g += " (" + escapeHTML(m.Qualifier) + ")"
		}
		groups = append(groups, g)
	}
	lines = append(lines, fmt.Sprintf("<b>Selected resource groups</b> (policy %s v%d): %s",
		escapeHTML(sel.Policy), sel.PolicyVersion, strings.Join(groups, ", ")))
	if sel.Partial() {
		missing := make([]string, len(sel.Missing))
		for i, s := range sel.Missing {
			missing[i] = `"` + escapeHTML(s) + `"`
		}
		lines = append(lines, "<b>Partial selection:</b> no resource group matched "+strings.Join(missing, ", "))
	}

	ctx := fmt.Sprintf("%d context", sel.Context())
	if len(sel.ContextByRule) > 0 {
		rules := make([]string, len(sel.ContextByRule))
		for i, rc := range sel.ContextByRule {
			rules[i] = fmt.Sprintf("%s %d", rc.Rule, rc.Resources)
		}
		ctx += ": " + strings.Join(rules, ", ")
	}
	lines = append(lines, fmt.Sprintf("Resources: %d of %d in the snapshot (%d in the selected resource groups, %s)",
		sel.Resources.Selected, sel.Resources.Total, sel.Seeds, ctx))

	excluded := "none"
	if len(sel.Excluded) > 0 {
		parts := make([]string, len(sel.Excluded))
		for i, e := range sel.Excluded {
			parts[i] = fmt.Sprintf("%d %s", e.Connections, e.Reason)
		}
		excluded = strings.Join(parts, ", ")
	}
	lines = append(lines, fmt.Sprintf("Connections: %d of %d selected (%d drawn as lines, %d shown by nesting or badges, %d not drawn on this page); excluded: %s",
		sel.Connections.Selected, sel.Connections.Total, r.counts.Drawn, r.counts.Represented, r.counts.NotDrawn, excluded))
	lines = append(lines, fmt.Sprintf("Groups: %d of %d. Lines show relationships recorded in this snapshot, not verified traffic flows.",
		sel.Groups.Selected, sel.Groups.Total))

	w := pageW - pageMargin - pageMarginRight
	p.cell("selection-banner", "1", bannerStyle, drawio.Attr(strings.Join(lines, "<br>")),
		geomRect(rect{pageMargin, pageMargin + headerH, w, bannerH}))
}
