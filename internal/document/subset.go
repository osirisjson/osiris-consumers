// This file derives a read-only subset view of a Document: the same
// exact input bytes, hash, version and metadata, with a topology that
// keeps only the resources, connections and groups a caller names.

package document

// A Keep names the topology elements a Subset keeps, by identifier.
// A nil map keeps nothing of that kind.
type Keep struct {
	Resources   map[string]bool
	Connections map[string]bool
	Groups      map[string]bool
}

// Subset returns a view of d whose topology keeps only the elements
// keep names, in their original declaration order. Each kept group's
// Members are filtered to kept resources and its Children to kept
// groups; nothing else in any element changes, and identifiers are kept
// byte-identical.
//
// The subset keeps d's exact input bytes and SHA-256 as provenance, and
// d's version, metadata and unknown top-level and topology members
// unchanged: metadata.scope still describes the original export
// boundary. The subset is an in-memory projection, never a document to
// serialize. d itself is not modified.
func (d *Document) Subset(keep Keep) *Document {
	out := &Document{
		raw:      d.raw,
		sha256:   d.sha256,
		Version:  d.Version,
		Metadata: d.Metadata,
		Extra:    d.Extra,
	}
	out.Topology.Extra = d.Topology.Extra
	for _, r := range d.Topology.Resources {
		if keep.Resources[r.ID] {
			out.Topology.Resources = append(out.Topology.Resources, r)
		}
	}
	for _, c := range d.Topology.Connections {
		if keep.Connections[c.ID] {
			out.Topology.Connections = append(out.Topology.Connections, c)
		}
	}
	for _, g := range d.Topology.Groups {
		if !keep.Groups[g.ID] {
			continue
		}
		g.Members = filterIDs(g.Members, keep.Resources)
		g.Children = filterIDs(g.Children, keep.Groups)
		out.Topology.Groups = append(out.Topology.Groups, g)
	}
	return out
}

// filterIDs returns a new slice of the identifiers in ids that keep
// names, in order. It never aliases ids.
func filterIDs(ids []string, keep map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if keep[id] {
			out = append(out, id)
		}
	}
	return out
}
