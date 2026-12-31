// Package aws provides Amazon AWS enrichment over the generic OSIRIS
// JSON graph: a curated report, an account / region / VPC / subnet
// topology with draw.io AWS iconography, and the trigger that decides
// when a document qualifies for them.
//
// Enrichment here never changes resource identity, never removes a
// node or edge, and never turns an absent field into evidence of
// absence. Every placement on the topology page follows a connection
// or an identifier property the document itself carries, never a name.
package aws

import (
	"encoding/json"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// ProviderName is the OSIRIS JSON provider.name value this package
// enriches.
const ProviderName = "aws"

// stateCrossAccount is the state of a resource the document references
// in another account but could not read.
const stateCrossAccount = "cross-account"

// Applies reports whether g qualifies for AWS enrichment: every
// resource in the document declares ProviderName. This is a
// whole-document check, never a first-resource inference: a
// mixed-provider document, an unrecognized one, or one with no
// resources at all does not qualify and stays on the generic path.
func Applies(g *graph.Graph) bool {
	if len(g.ResourceIDs) == 0 || len(g.ByProvider) != 1 {
		return false
	}
	_, ok := g.ByProvider[ProviderName]
	return ok
}

// properties decodes a resource's or connection's raw "properties"
// best-effort: malformed or absent yields nil, never an error.
func properties(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	_ = json.Unmarshal(raw, &obj)
	return obj
}

// property returns key's display text and whether props carries it with
// a value: a string as is, an array of strings joined by ", ", any
// other value as its own JSON. A JSON null reads as not carried.
func property(props map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := props[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, s != ""
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, ", "), len(list) > 0
	}
	return string(raw), true
}

// nativeKey identifies a resource by its own account, region and native
// identifier: the identifier properties such as vpc_id name a resource
// only within one account and region.
type nativeKey struct{ account, region, id string }

// nativeIndex maps every resource of type typ by nativeKey.
func nativeIndex(g *graph.Graph, typ string) map[nativeKey]string {
	out := map[nativeKey]string{}
	for _, id := range g.ByType[typ] {
		if r := g.Resources[id]; r != nil && r.Provider.NativeID != "" {
			k := nativeKey{r.Provider.Account, r.Provider.Region, r.Provider.NativeID}
			if _, dup := out[k]; !dup {
				out[k] = id
			}
		}
	}
	return out
}

// reference resolves the identifier property key of r (such as vpc_id)
// in index, within r's own account and region, or returns "".
func reference(r *document.Resource, key string, index map[nativeKey]string) string {
	id, ok := property(properties(r.Properties), key)
	if !ok {
		return ""
	}
	return index[nativeKey{r.Provider.Account, r.Provider.Region, id}]
}

func nameOrID(name, id string) string {
	if name == "" {
		return id
	}
	return name
}

const absent = "(absent)"

func stringOrAbsent(s string) string {
	if s == "" {
		return absent
	}
	return s
}
