// This file defines the Selection summary: what a selection matched,
// what it kept and why, and what it excluded, format-neutral and
// carrying no rendering assumption.

package scope

// Resource roles.
const (
	// RoleSeed is a member of a matched group.
	RoleSeed = "seed"
	// RoleContext is a resource a policy rule added.
	RoleContext = "context"
)

// Group roles.
const (
	// GroupMatched is a group a selector named.
	GroupMatched = "matched"
	// GroupSupporting is a group of a selected resource whose type is
	// one of the policy's supporting group types.
	GroupSupporting = "supporting"
	// GroupAncestor is a parent, at any depth, of a kept group.
	GroupAncestor = "ancestor"
)

// Reasons a connection is excluded, in the order they are tested.
const (
	// ReasonUnresolved is a connection with an endpoint that names no
	// resource in the document.
	ReasonUnresolved = "unresolved endpoint"
	// ReasonOutside is a connection with an endpoint outside the
	// selection.
	ReasonOutside = "outside selection"
)

// A Selection summarizes one selection. Every list is sorted.
type Selection struct {
	// Policy and PolicyVersion identify the policy applied.
	Policy        string
	PolicyVersion int
	// Requested are the selectors as given; Normalized are the trimmed,
	// deduplicated, sorted selectors matching ran on.
	Requested  []string
	Normalized []string
	// Matched are the matched groups, sorted by name then identifier.
	Matched []MatchedGroup
	// Missing are the normalized selectors that matched nothing.
	Missing []string
	// Hints are "did you mean" suggestions for missing selectors that
	// differ from a group only in letter case. They are never applied.
	Hints []string
	// Seeds is the number of distinct member resources of the matched
	// groups.
	Seeds int
	// ContextByRule counts the context resources each rule added.
	ContextByRule []RuleCount
	// Resources, Connections and Groups are the selected and snapshot
	// counts, per declared entry.
	Resources, Connections, Groups Count
	// Excluded counts the excluded connections by reason.
	Excluded []ReasonCount
	// FileTag is the deterministic artifact name tag,
	// PREFIX-SLUG-HASH8; HashInput is the exact text its hash covers.
	FileTag   string
	HashInput string

	// ResourceRole is RoleSeed or RoleContext for every selected
	// resource identifier.
	ResourceRole map[string]string
	// Evidence lists, for every context resource, each connection a
	// rule followed to it, sorted.
	Evidence map[string][]Evidence
	// GroupRole is GroupMatched, GroupSupporting or GroupAncestor for
	// every kept group identifier.
	GroupRole map[string]string
	// GroupSnapshot is every kept group's member and child count in the
	// original snapshot, before filtering.
	GroupSnapshot map[string]GroupCounts
}

// Partial reports whether some selectors matched nothing.
func (s *Selection) Partial() bool { return len(s.Missing) > 0 }

// Context is the number of distinct context resources.
func (s *Selection) Context() int {
	n := 0
	for _, role := range s.ResourceRole {
		if role == RoleContext {
			n++
		}
	}
	return n
}

// A MatchedGroup is one group a selector named.
type MatchedGroup struct {
	ID, Name string
	// Qualifier is the policy's display qualifier for the group (for
	// Microsoft Azure, its subscription), empty when it has none.
	Qualifier string
	// Selectors are the normalized selectors that matched it.
	Selectors []string
}

// Evidence is one connection a rule followed from a kept resource to a
// context resource.
type Evidence struct {
	Rule         string
	ConnectionID string
	From         string
}

// A RuleCount is the number of context resources one rule added.
type RuleCount struct {
	Rule, Name string
	Resources  int
}

// A Count is a selected count and its snapshot total.
type Count struct {
	Selected, Total int
}

// A ReasonCount is the number of connections excluded for one reason.
type ReasonCount struct {
	Reason      string
	Connections int
}

// GroupCounts is a group's member and child count in the snapshot.
type GroupCounts struct {
	Members, Children int
}
