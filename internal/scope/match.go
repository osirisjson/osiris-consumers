// This file matches selectors to selectable groups: an exact group
// identifier, then QUALIFIER/NAME, then NAME, all exact and
// case-sensitive. Equal names are never assumed to be the same group.

package scope

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.osirisjson.org/consumers/internal/graph"
)

// candidate is one selectable group.
type candidate struct {
	id, name   string
	qualifiers []string
}

// display is the candidate as a fully qualified selector would name it.
func (c candidate) display() string {
	q := "(no qualifier)"
	if len(c.qualifiers) > 0 {
		q = c.qualifiers[0]
	}
	return q + "/" + c.name
}

// match resolves sel.Normalized against the selectable groups of g and
// records Matched, Missing and Hints on sel. It fails when any selector
// is ambiguous, or when none matches.
func match(g *graph.Graph, p Policy, sel *Selection) error {
	var cands []candidate
	byID := map[string]int{}
	for _, id := range g.GroupIDs {
		grp := g.Groups[id]
		if grp == nil || grp.Type != p.GroupType {
			continue
		}
		if _, dup := byID[id]; dup {
			continue
		}
		c := candidate{id: id, name: grp.Name}
		if p.Qualifiers != nil {
			c.qualifiers = p.Qualifiers(id)
		}
		byID[id] = len(cands)
		cands = append(cands, c)
	}

	matched := map[string]*MatchedGroup{}
	var ambiguous []string
	for _, s := range sel.Normalized {
		found := resolve(cands, byID, s)
		switch len(found) {
		case 0:
			sel.Missing = append(sel.Missing, s)
			if h := hint(cands, s); h != "" {
				sel.Hints = append(sel.Hints, h)
			}
		case 1:
			c := found[0]
			m := matched[c.id]
			if m == nil {
				q := ""
				if len(c.qualifiers) > 0 {
					q = c.qualifiers[0]
				}
				m = &MatchedGroup{ID: c.id, Name: c.name, Qualifier: q}
				matched[c.id] = m
			}
			m.Selectors = append(m.Selectors, s)
		default:
			lines := make([]string, 0, len(found))
			for _, c := range found {
				lines = append(lines, fmt.Sprintf("  %s (%s)", c.display(), c.id))
			}
			sort.Strings(lines)
			ambiguous = append(ambiguous, fmt.Sprintf("%q matches %d groups; name one of them as QUALIFIER/NAME or by identifier:\n%s",
				s, len(found), strings.Join(lines, "\n")))
		}
	}
	if len(ambiguous) > 0 {
		return fmt.Errorf("%w: %s", ErrAmbiguous, strings.Join(ambiguous, "\n"))
	}
	if len(matched) == 0 {
		detail := quoteAll(sel.Missing)
		if len(sel.Hints) > 0 {
			detail += "; " + strings.Join(sel.Hints, "; ")
		}
		return fmt.Errorf("%w: %s", ErrNoMatch, detail)
	}
	for _, m := range matched {
		sel.Matched = append(sel.Matched, *m)
	}
	sort.Slice(sel.Matched, func(i, j int) bool {
		a, b := sel.Matched[i], sel.Matched[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return nil
}

// resolve returns the candidates s names: an exact identifier wins,
// then QUALIFIER/NAME, then NAME.
func resolve(cands []candidate, byID map[string]int, s string) []candidate {
	if i, ok := byID[s]; ok {
		return []candidate{cands[i]}
	}
	if i := strings.LastIndex(s, "/"); i > 0 && i < len(s)-1 {
		q, name := s[:i], s[i+1:]
		var out []candidate
		for _, c := range cands {
			if c.name == name && slices.Contains(c.qualifiers, q) {
				out = append(out, c)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var out []candidate
	for _, c := range cands {
		if c.name == s {
			out = append(out, c)
		}
	}
	return out
}

// hint suggests the exact spelling of a selector that differs from a
// group's identifier, name or qualified name only in letter case.
func hint(cands []candidate, s string) string {
	nameCount := map[string]int{}
	for _, c := range cands {
		nameCount[c.name]++
	}
	for _, c := range cands {
		switch {
		case strings.EqualFold(c.id, s):
			return fmt.Sprintf("did you mean %q?", c.id)
		case strings.EqualFold(c.name, s):
			if nameCount[c.name] > 1 {
				return fmt.Sprintf("did you mean %q?", c.display())
			}
			return fmt.Sprintf("did you mean %q?", c.name)
		}
		for _, q := range c.qualifiers {
			if strings.EqualFold(q+"/"+c.name, s) {
				return fmt.Sprintf("did you mean %q?", q+"/"+c.name)
			}
		}
	}
	return ""
}

func quoteAll(list []string) string {
	q := make([]string, len(list))
	for i, s := range list {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, ", ")
}
