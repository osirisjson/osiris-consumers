// This file applies Options.Scope between the shared safe path and any
// renderer: it selects the requested Microsoft Azure resource groups
// with their bounded structural context, and rebuilds the generic graph
// over that in-memory subset, so every model and renderer of the run
// describes the same selected resources and relationships.

package consumer

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/hyperscalers/azure"
	"go.osirisjson.org/consumers/internal/scope"
)

// applyScope returns doc and g unchanged, with a nil summary, when
// opts.Scope is nil. Otherwise it returns the selected subset of doc,
// a graph built over it, and the selection summary. doc and g are never
// modified.
func applyScope(ctx context.Context, doc *document.Document, g *graph.Graph, opts Options, progress func(Progress)) (*document.Document, *graph.Graph, *SelectionSummary, error) {
	if opts.Scope == nil {
		return doc, g, nil, nil
	}
	if !azure.Applies(g) || !azure.HasResourceGroups(g) {
		return nil, nil, nil, fmt.Errorf("%w; this document is %s", ErrScopeUnsupported, describeProviders(g))
	}
	emit(progress, StageIndexing, "selecting resource groups")
	var options []string
	if opts.MaxInventoryRows > 0 {
		options = append(options, "max-rows="+strconv.Itoa(opts.MaxInventoryRows))
	}
	sub, sel, err := scope.Select(ctx, doc, g, azure.ScopePolicy(g, doc.Metadata), scope.Request{
		Selectors: opts.Scope.ResourceGroups,
		Options:   options,
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}
		return nil, nil, nil, fmt.Errorf("%w: %w", ErrScope, err)
	}
	sg, err := graph.Build(ctx, sub)
	if err != nil {
		return nil, nil, nil, err
	}
	return sub, sg, sel, nil
}

// describeProviders names what g's resources declare, for the
// unsupported-scope message. It carries provider names only, never a
// resource value.
func describeProviders(g *graph.Graph) string {
	if azure.Applies(g) {
		return "Microsoft Azure with no resource group"
	}
	if len(g.ByProvider) == 0 {
		return "a document with no resources"
	}
	names := make([]string, 0, len(g.ByProvider))
	for name := range g.ByProvider {
		names = append(names, strconv.Quote(name))
	}
	sort.Strings(names)
	return "provider " + strings.Join(names, ", ")
}
