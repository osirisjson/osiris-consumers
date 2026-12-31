// Package scope selects a bounded, referentially complete subset of an
// OSIRIS JSON document: the members of the groups a caller names, plus
// a bounded structural context reached through explicitly listed
// connection types, plus the groups that hold them.
//
// The package is provider-neutral. It knows group types, connection
// types, resource types and directions only through a Policy value; a
// provider adapter supplies the policy (for example the Microsoft Azure
// resource-group policy in internal/provider/hyperscalers/azure). It
// assumes no naming convention and parses no identifier: identifiers
// are opaque and case-sensitive, and selectors match exactly.
//
// Selection never infers or invents anything. A connection is kept
// only when both of its endpoints are kept resources, with its literal
// type, direction and properties; every other connection is excluded
// and counted with exactly one reason. The original document and graph
// are never modified: Select returns an in-memory document.Subset and a
// Selection summary that says what was selected and why.
package scope

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// Errors a selection fails with. Every one means nothing should be
// rendered.
var (
	// ErrNoSelector means the request names no selector.
	ErrNoSelector = errors.New("no selector given")
	// ErrNoMatch means no selector matched a selectable group.
	ErrNoMatch = errors.New("no selector matches a group")
	// ErrAmbiguous means a selector matched more than one group.
	ErrAmbiguous = errors.New("ambiguous selector")
	// ErrIntegrity means the selected topology failed its strict
	// referential-integrity check. It indicates a defect in this
	// package, never in the input.
	ErrIntegrity = errors.New("selected topology fails its integrity check")
)

// End names one end of a literal connection.
type End int

// Connection ends.
const (
	Source End = iota
	Target
)

// A Rule adds the resource at the other end of a connection of type
// ConnType whose Anchor end is already in the step's input set.
// A nil type list means any type; an Exclude list removes types from
// it. Types are literal OSIRIS JSON resource types, never patterns.
type Rule struct {
	// ID and Name identify the rule in evidence and summaries, for
	// example "C1" and "attachment".
	ID, Name string
	// ConnType is the literal connection type the rule follows; empty
	// follows every type.
	ConnType string
	// Fallback rules apply only to the connections no other rule of the
	// same step matched from the same anchor, so a specific rule keeps
	// its own name in the evidence and a fallback catches the rest.
	Fallback bool
	// Anchor is the connection end that must be in the input set.
	Anchor End
	// AnchorTypes and AnchorExcludeTypes constrain the anchor
	// resource's type.
	AnchorTypes, AnchorExcludeTypes []string
	// AddTypes and AddExcludeTypes constrain the added resource's type.
	AddTypes, AddExcludeTypes []string
}

// A Step applies its rules once to a fixed input set: the seeds when
// Seeds is set, plus every resource already kept (a seed or added by an
// earlier step) whose type is in KeptTypes. Resources a step adds are
// never input to the same step; no step repeats.
type Step struct {
	Seeds     bool
	KeptTypes []string
	// ContextOnly limits the KeptTypes input to resources an earlier
	// step added, never the seeds.
	ContextOnly bool
	Rules       []Rule
}

// A Policy is one provider's selection policy.
type Policy struct {
	// Name and Version identify the policy in the summary and the file
	// tag hash, for example Microsoft Azure "azure-rg" and 1.
	Name    string
	Version int
	// GroupType is the literal group type a selector names.
	GroupType string
	// TagPrefix starts the file tag, for example "rg".
	TagPrefix string
	// Qualifiers returns the values a selector may use as QUALIFIER in
	// QUALIFIER/NAME for the selectable group groupID, display value
	// first. It may return nil.
	Qualifiers func(groupID string) []string
	// Steps run in order, once each.
	Steps []Step
	// SupportingGroupTypes are the group types kept, as supporting
	// groups, for every selected resource that is a member of one.
	SupportingGroupTypes []string
}

// A Request is one selection.
type Request struct {
	// Selectors are the caller's selectors as given.
	Selectors []string
	// Options are the result-changing options, as "name=value" text,
	// folded into the file tag hash.
	Options []string
}

// Select applies p to doc and its graph g for req. It returns the
// selected subset of doc and its summary. doc and g are not modified.
func Select(ctx context.Context, doc *document.Document, g *graph.Graph, p Policy, req Request) (*document.Document, *Selection, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	normalized := normalize(req.Selectors)
	if len(normalized) == 0 {
		return nil, nil, ErrNoSelector
	}
	sel := &Selection{
		Policy:        p.Name,
		PolicyVersion: p.Version,
		Requested:     append([]string(nil), req.Selectors...),
		Normalized:    normalized,
		ResourceRole:  map[string]string{},
		Evidence:      map[string][]Evidence{},
		GroupRole:     map[string]string{},
		GroupSnapshot: map[string]GroupCounts{},
	}
	if err := match(g, p, sel); err != nil {
		return nil, nil, err
	}

	pos := make(map[string]int, len(g.ResourceIDs))
	for i, id := range g.ResourceIDs {
		if _, ok := pos[id]; !ok {
			pos[id] = i
		}
	}
	keepRes := map[string]bool{}
	for _, m := range sel.Matched {
		for _, id := range g.GroupMembers[m.ID] {
			if g.Resources[id] != nil && !keepRes[id] {
				keepRes[id] = true
				sel.ResourceRole[id] = RoleSeed
			}
		}
	}
	seeds := sortedByPos(keepRes, pos)
	sel.Seeds = len(seeds)

	for _, st := range p.Steps {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		added := runStep(g, st, seeds, keepRes, pos, sel)
		for id := range added {
			keepRes[id] = true
			sel.ResourceRole[id] = RoleContext
		}
	}
	fallbackRule := map[string]bool{}
	for _, st := range p.Steps {
		for _, r := range st.Rules {
			if r.Fallback {
				fallbackRule[r.ID] = true
			}
		}
	}
	for id, ev := range sel.Evidence {
		sel.Evidence[id] = sortEvidence(dropShadowedFallback(ev, fallbackRule))
	}
	sel.ContextByRule = contextByRule(p, sel)

	keepGroups := keptGroups(g, p, sel, keepRes)
	for id := range keepGroups {
		sel.GroupSnapshot[id] = GroupCounts{Members: len(g.GroupMembers[id]), Children: len(g.GroupChildren[id])}
	}

	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	keepConn := map[string]bool{}
	excluded := map[string]int{}
	for _, c := range doc.Topology.Connections {
		switch {
		case g.Resources[c.Source] == nil || g.Resources[c.Target] == nil:
			excluded[ReasonUnresolved]++
		case keepRes[c.Source] && keepRes[c.Target]:
			keepConn[c.ID] = true
		default:
			excluded[ReasonOutside]++
		}
	}
	for _, reason := range []string{ReasonUnresolved, ReasonOutside} {
		if n := excluded[reason]; n > 0 {
			sel.Excluded = append(sel.Excluded, ReasonCount{Reason: reason, Connections: n})
		}
	}

	sub := doc.Subset(document.Keep{Resources: keepRes, Connections: keepConn, Groups: keepGroups})
	if err := verify(sub, g, keepRes, keepConn, keepGroups); err != nil {
		return nil, nil, err
	}
	sel.Resources = Count{Selected: len(sub.Topology.Resources), Total: len(doc.Topology.Resources)}
	sel.Connections = Count{Selected: len(sub.Topology.Connections), Total: len(doc.Topology.Connections)}
	sel.Groups = Count{Selected: len(sub.Topology.Groups), Total: len(doc.Topology.Groups)}
	sel.HashInput = hashInput(doc.SHA256(), p, sel, req.Options)
	sel.FileTag = fileTag(p.TagPrefix, sel)
	return sub, sel, nil
}

// runStep applies st once and returns the resources it adds. Evidence
// is recorded on sel for every qualifying connection whose other end is
// not a seed, including one already kept by an earlier step.
func runStep(g *graph.Graph, st Step, seeds []string, kept map[string]bool, pos map[string]int, sel *Selection) map[string]bool {
	inSet := map[string]bool{}
	if st.Seeds {
		for _, id := range seeds {
			inSet[id] = true
		}
	}
	if len(st.KeptTypes) > 0 {
		types := setOf(st.KeptTypes)
		for id := range kept {
			if st.ContextOnly && sel.ResourceRole[id] == RoleSeed {
				continue
			}
			if types[g.Resources[id].Type] {
				inSet[id] = true
			}
		}
	}
	added := map[string]bool{}
	for _, id := range sortedByPos(inSet, pos) {
		anchorType := g.Resources[id].Type
		// matched holds the edges a non-fallback rule followed from id.
		matched := map[int]bool{}
		for _, fallback := range []bool{false, true} {
			for _, r := range st.Rules {
				if r.Fallback != fallback || !typeOK(anchorType, r.AnchorTypes, r.AnchorExcludeTypes) {
					continue
				}
				edges := g.OutEdges[id]
				if r.Anchor == Target {
					edges = g.InEdges[id]
				}
				for _, ei := range edges {
					e := g.Edges[ei]
					if r.ConnType != "" && e.Type != r.ConnType {
						continue
					}
					if fallback && matched[ei] {
						continue
					}
					other := e.Target
					if r.Anchor == Target {
						other = e.Source
					}
					res := g.Resources[other]
					if res == nil || sel.ResourceRole[other] == RoleSeed || other == id {
						continue
					}
					if !typeOK(res.Type, r.AddTypes, r.AddExcludeTypes) {
						continue
					}
					if !fallback {
						matched[ei] = true
					}
					sel.Evidence[other] = append(sel.Evidence[other], Evidence{Rule: r.ID, ConnectionID: e.ConnectionID, From: id})
					if !kept[other] {
						added[other] = true
					}
				}
			}
		}
	}
	return added
}

// keptGroups returns the matched groups, the supporting groups of every
// selected resource, and every ancestor of a kept group, recording each
// group's role on sel.
func keptGroups(g *graph.Graph, p Policy, sel *Selection, keepRes map[string]bool) map[string]bool {
	keep := map[string]bool{}
	for _, m := range sel.Matched {
		keep[m.ID] = true
		sel.GroupRole[m.ID] = GroupMatched
	}
	supporting := setOf(p.SupportingGroupTypes)
	for _, id := range g.ResourceIDs {
		if !keepRes[id] {
			continue
		}
		for _, gid := range g.MemberOfGroups[id] {
			grp := g.Groups[gid]
			if grp != nil && supporting[grp.Type] && !keep[gid] {
				keep[gid] = true
				sel.GroupRole[gid] = GroupSupporting
			}
		}
	}
	queue := make([]string, 0, len(keep))
	for _, gid := range g.GroupIDs {
		if keep[gid] {
			queue = append(queue, gid)
		}
	}
	for len(queue) > 0 {
		gid := queue[0]
		queue = queue[1:]
		for _, parent := range g.ParentOfGroups[gid] {
			if g.Groups[parent] != nil && !keep[parent] {
				keep[parent] = true
				sel.GroupRole[parent] = GroupAncestor
				queue = append(queue, parent)
			}
		}
	}
	return keep
}

// verify is the strict integrity check run before any renderer: every
// kept connection's endpoints are kept resources, every kept group
// member is a kept resource, every kept group child and parent is a
// kept group, and every kept identifier exists in the original
// document.
func verify(sub *document.Document, g *graph.Graph, res, conn, groups map[string]bool) error {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrIntegrity}, a...)...)
	}
	for _, r := range sub.Topology.Resources {
		if g.Resources[r.ID] == nil || !res[r.ID] {
			return fail("resource %q", r.ID)
		}
	}
	for _, c := range sub.Topology.Connections {
		if g.Connections[c.ID] == nil || !conn[c.ID] {
			return fail("connection %q", c.ID)
		}
		if !res[c.Source] || !res[c.Target] {
			return fail("connection %q has an endpoint outside the selection", c.ID)
		}
	}
	for _, grp := range sub.Topology.Groups {
		if g.Groups[grp.ID] == nil || !groups[grp.ID] {
			return fail("group %q", grp.ID)
		}
		for _, m := range grp.Members {
			if !res[m] {
				return fail("group %q member %q is not selected", grp.ID, m)
			}
		}
		for _, c := range grp.Children {
			if !groups[c] {
				return fail("group %q child %q is not selected", grp.ID, c)
			}
		}
		for _, parent := range g.ParentOfGroups[grp.ID] {
			if g.Groups[parent] != nil && !groups[parent] {
				return fail("group %q parent %q is not selected", grp.ID, parent)
			}
		}
	}
	return nil
}

// normalize trims each selector, drops empty ones, deduplicates and
// sorts. Case is kept.
func normalize(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// hashInput is the canonical, line-separated text the file tag hashes:
// the source snapshot fingerprint, the policy, the normalized
// selectors, the matched group identifiers, the missing selectors and
// the result-changing options, each list sorted.
func hashInput(sourceSHA string, p Policy, sel *Selection, options []string) string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%s %s\n", k, v) }
	line("source-sha256", sourceSHA)
	line("policy", p.Name+"/"+strconv.Itoa(p.Version))
	for _, s := range sel.Normalized {
		line("selector", s)
	}
	ids := make([]string, 0, len(sel.Matched))
	for _, m := range sel.Matched {
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)
	for _, id := range ids {
		line("matched", id)
	}
	for _, s := range sel.Missing {
		line("missing", s)
	}
	opts := append([]string(nil), options...)
	sort.Strings(opts)
	for _, o := range opts {
		line("option", o)
	}
	return b.String()
}

// maxSlug bounds the file tag's name part, in bytes.
const maxSlug = 48

// fileTag is PREFIX-SLUG-HASH8: the matched group names lower-cased to
// [a-z0-9-] and joined by "-", cut to maxSlug bytes, then the first 8
// hex digits of the SHA-256 of sel.HashInput.
func fileTag(prefix string, sel *Selection) string {
	names := make([]string, 0, len(sel.Matched))
	for _, m := range sel.Matched {
		names = append(names, strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
				return r
			case r >= 'A' && r <= 'Z':
				return r + ('a' - 'A')
			}
			return '-'
		}, m.Name))
	}
	slug := strings.Join(names, "-")
	if len(slug) > maxSlug {
		slug = slug[:maxSlug]
	}
	slug = strings.Trim(slug, "-")
	sum := sha256.Sum256([]byte(sel.HashInput))
	hash8 := hex.EncodeToString(sum[:])[:8]
	if slug == "" {
		return prefix + "-" + hash8
	}
	return prefix + "-" + slug + "-" + hash8
}

// contextByRule counts the distinct context resources each rule added,
// sorted by rule identifier; a resource added through several rules
// counts once under each.
func contextByRule(p Policy, sel *Selection) []RuleCount {
	perRule := map[string]map[string]bool{}
	for id, ev := range sel.Evidence {
		if sel.ResourceRole[id] != RoleContext {
			continue
		}
		for _, e := range ev {
			if perRule[e.Rule] == nil {
				perRule[e.Rule] = map[string]bool{}
			}
			perRule[e.Rule][id] = true
		}
	}
	var out []RuleCount
	seen := map[string]bool{}
	for _, st := range p.Steps {
		for _, r := range st.Rules {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			if n := len(perRule[r.ID]); n > 0 {
				out = append(out, RuleCount{Rule: r.ID, Name: r.Name, Resources: n})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out
}

// dropShadowedFallback removes fallback evidence for a connection that
// a named rule, in any step, also followed from the same resource: the
// named rule describes it better.
func dropShadowedFallback(ev []Evidence, fallback map[string]bool) []Evidence {
	type key struct{ conn, from string }
	named := map[key]bool{}
	for _, e := range ev {
		if !fallback[e.Rule] {
			named[key{e.ConnectionID, e.From}] = true
		}
	}
	out := ev[:0:0]
	for _, e := range ev {
		if fallback[e.Rule] && named[key{e.ConnectionID, e.From}] {
			continue
		}
		out = append(out, e)
	}
	return out
}

func sortEvidence(ev []Evidence) []Evidence {
	sort.Slice(ev, func(i, j int) bool {
		a, b := ev[i], ev[j]
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if a.ConnectionID != b.ConnectionID {
			return a.ConnectionID < b.ConnectionID
		}
		return a.From < b.From
	})
	var out []Evidence
	for _, e := range ev {
		if len(out) == 0 || e != out[len(out)-1] {
			out = append(out, e)
		}
	}
	return out
}

func sortedByPos(set map[string]bool, pos map[string]int) []string {
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return pos[out[i]] < pos[out[j]] })
	return out
}

func setOf(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}

func typeOK(t string, allow, exclude []string) bool {
	if slices.Contains(exclude, t) {
		return false
	}
	return allow == nil || slices.Contains(allow, t)
}
