// This file adapts the repeatable --rg flag to the facade's
// Options.Scope, and presents a selection on standard error and in the
// --format json envelope.

package main

import (
	"fmt"
	"io"
	"strings"

	"go.osirisjson.org/consumers/consumer"
)

// stringList is a repeatable string flag.
type stringList []string

// String implements flag.Value.
func (l *stringList) String() string { return strings.Join(*l, ",") }

// Set implements flag.Value: each use of the flag adds one value.
func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// scopeOptions returns the facade scope for the --rg selectors, nil
// when there are none.
func scopeOptions(rg []string) *consumer.ScopeOptions {
	if len(rg) == 0 {
		return nil
	}
	return &consumer.ScopeOptions{ResourceGroups: append([]string(nil), rg...)}
}

// warnSelection prints one warning per selector that matched nothing,
// with any "did you mean" hint. Like converter notices these always go
// to standard error, even with --quiet: the artifacts cover less than
// was asked for.
func warnSelection(stderr io.Writer, sel *consumer.SelectionSummary) {
	if sel == nil {
		return
	}
	for _, s := range sel.Missing {
		fmt.Fprintf(stderr, "osirisjson-consumer: warning: --rg %q matched no resource group; the artifacts cover only the matched ones\n", s)
	}
	for _, h := range sel.Hints {
		fmt.Fprintf(stderr, "osirisjson-consumer: warning: %s\n", h)
	}
}

// envelopeSelection is the selection in the --format json envelope.
type envelopeSelection struct {
	Policy        string                `json:"policy"`
	PolicyVersion int                   `json:"policy_version"`
	Requested     []string              `json:"requested"`
	Normalized    []string              `json:"normalized"`
	Matched       []envelopeMatched     `json:"matched"`
	Missing       []string              `json:"missing,omitempty"`
	Hints         []string              `json:"hints,omitempty"`
	Seeds         int                   `json:"seeds"`
	Context       int                   `json:"context"`
	ContextByRule []envelopeRuleCount   `json:"context_by_rule,omitempty"`
	Resources     envelopeCount         `json:"resources"`
	Connections   envelopeCount         `json:"connections"`
	Groups        envelopeCount         `json:"groups"`
	Excluded      []envelopeReasonCount `json:"excluded,omitempty"`
	FileTag       string                `json:"file_tag"`
	HashInput     string                `json:"file_tag_hash_input"`
}

type envelopeMatched struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Subscription string `json:"subscription,omitempty"`
}

type envelopeRuleCount struct {
	Rule      string `json:"rule"`
	Resources int    `json:"resources"`
}

type envelopeCount struct {
	Selected int `json:"selected"`
	Total    int `json:"total"`
}

type envelopeReasonCount struct {
	Reason      string `json:"reason"`
	Connections int    `json:"connections"`
}

// selectionOf converts a selection summary for the envelope, nil when
// the run was not scoped.
func selectionOf(sel *consumer.SelectionSummary) *envelopeSelection {
	if sel == nil {
		return nil
	}
	e := &envelopeSelection{
		Policy:        sel.Policy,
		PolicyVersion: sel.PolicyVersion,
		Requested:     sel.Requested,
		Normalized:    sel.Normalized,
		Missing:       sel.Missing,
		Hints:         sel.Hints,
		Seeds:         sel.Seeds,
		Context:       sel.Context(),
		Resources:     envelopeCount(sel.Resources),
		Connections:   envelopeCount(sel.Connections),
		Groups:        envelopeCount(sel.Groups),
		FileTag:       sel.FileTag,
		HashInput:     sel.HashInput,
	}
	for _, m := range sel.Matched {
		e.Matched = append(e.Matched, envelopeMatched{ID: m.ID, Name: m.Name, Subscription: m.Qualifier})
	}
	for _, rc := range sel.ContextByRule {
		e.ContextByRule = append(e.ContextByRule, envelopeRuleCount{Rule: rc.Rule, Resources: rc.Resources})
	}
	for _, x := range sel.Excluded {
		e.Excluded = append(e.Excluded, envelopeReasonCount{Reason: x.Reason, Connections: x.Connections})
	}
	return e
}

// relationshipsOf converts a topology's relationship accounting for
// the envelope, nil when it has none.
func relationshipsOf(a consumer.ArtifactSummary) *envelopeRelationships {
	if a.Relationships == nil {
		return nil
	}
	return &envelopeRelationships{Drawn: a.Relationships.Drawn, Represented: a.Relationships.Represented, NotDrawn: a.Relationships.NotDrawn}
}
