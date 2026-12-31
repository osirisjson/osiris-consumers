// This file tests the provider-neutral selection engine on a small
// synthetic document: selector matching, the bounded step closure,
// group retention, connection accounting, integrity, and the
// deterministic file tag.

package scope

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// testDoc has two subscriptions, each with a resource group named
// "RG-A" (an ambiguous name), and a third group "RG-B" holding a VM and
// a NIC whose subnet, VNet and NSG live in "RG-NET".
const testDoc = `{
  "version": "1.0.0",
  "metadata": {"timestamp": "2026-01-01T00:00:00Z"},
  "topology": {
    "resources": [
      {"id": "vm1", "type": "t.vm", "provider": {"name": "p"}},
      {"id": "nic1", "type": "t.nic", "provider": {"name": "p"}},
      {"id": "nic2", "type": "t.nic", "provider": {"name": "p"}},
      {"id": "snet1", "type": "t.subnet", "provider": {"name": "p"}},
      {"id": "snet2", "type": "t.subnet", "provider": {"name": "p"}},
      {"id": "vnet1", "type": "t.vnet", "provider": {"name": "p"}},
      {"id": "nsg1", "type": "t.nsg", "provider": {"name": "p"}},
      {"id": "peer1", "type": "t.vnet", "provider": {"name": "p"}},
      {"id": "a1", "type": "t.other", "provider": {"name": "p"}},
      {"id": "a2", "type": "t.other", "provider": {"name": "p"}}
    ],
    "connections": [
      {"id": "c-vm-nic", "type": "contains", "source": "vm1", "target": "nic1"},
      {"id": "c-nic-snet", "type": "network", "source": "nic1", "target": "snet1"},
      {"id": "c-nic2-snet", "type": "network", "source": "nic2", "target": "snet1"},
      {"id": "c-vnet-snet1", "type": "contains", "source": "vnet1", "target": "snet1"},
      {"id": "c-vnet-snet2", "type": "contains", "source": "vnet1", "target": "snet2"},
      {"id": "c-snet-nsg", "type": "nsg", "source": "snet1", "target": "nsg1"},
      {"id": "c-peer", "type": "peering", "source": "vnet1", "target": "peer1"},
      {"id": "c-dangling", "type": "network", "source": "vm1", "target": "gone"}
    ],
    "groups": [
      {"id": "sub1", "type": "sub", "name": "SUB-ONE", "children": ["g-a1", "g-b", "g-net"]},
      {"id": "sub2", "type": "sub", "name": "SUB-TWO", "children": ["g-a2"]},
      {"id": "g-a1", "type": "rg", "name": "RG-A", "members": ["a1"]},
      {"id": "g-a2", "type": "rg", "name": "RG-A", "members": ["a2"]},
      {"id": "g-b", "type": "rg", "name": "RG-B", "members": ["vm1", "nic1"]},
      {"id": "g-net", "type": "rg", "name": "RG-NET", "members": ["snet1", "snet2", "vnet1", "nsg1", "nic2", "peer1"]}
    ]
  }
}`

func load(t *testing.T) (*document.Document, *graph.Graph) {
	t.Helper()
	doc, err := document.Parse([]byte(testDoc))
	if err != nil {
		t.Fatal(err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc, g
}

func testPolicy(g *graph.Graph) Policy {
	return Policy{
		Name: "test", Version: 1, GroupType: "rg", TagPrefix: "rg",
		Qualifiers: func(id string) []string {
			for _, p := range g.ParentOfGroups[id] {
				return []string{g.Groups[p].Name, p}
			}
			return nil
		},
		SupportingGroupTypes: []string{"rg"},
		Steps: []Step{
			{Seeds: true, Rules: []Rule{
				{ID: "R1", ConnType: "network", Anchor: Source, AnchorTypes: []string{"t.nic"}, AddTypes: []string{"t.subnet"}},
				{ID: "R3", ConnType: "contains", Anchor: Source, AnchorTypes: []string{"t.vm"}, AddTypes: []string{"t.nic"}},
			}},
			{KeptTypes: []string{"t.subnet"}, Rules: []Rule{
				{ID: "R2", ConnType: "contains", Anchor: Target, AddTypes: []string{"t.vnet"}},
			}},
			{Seeds: true, KeptTypes: []string{"t.subnet"}, Rules: []Rule{
				{ID: "R4", ConnType: "nsg", Anchor: Source},
			}},
		},
	}
}

func ids[T any](list []T, id func(T) string) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = id(x)
	}
	return out
}

func TestSelectBoundedClosure(t *testing.T) {
	doc, g := load(t)
	sub, sel, err := Select(context.Background(), doc, g, testPolicy(g), Request{Selectors: []string{"RG-B"}})
	if err != nil {
		t.Fatal(err)
	}
	gotRes := ids(sub.Topology.Resources, func(r document.Resource) string { return r.ID })
	// Seeds vm1, nic1; R1 adds snet1; R2 adds vnet1 (from the kept
	// subnet only); R4 adds nsg1. Never nic2 (a sibling attachment of
	// the context subnet), snet2 (a sibling subnet of the context VNet)
	// or peer1 (a peered VNet).
	if want := []string{"vm1", "nic1", "snet1", "vnet1", "nsg1"}; !slices.Equal(gotRes, want) {
		t.Fatalf("resources = %v, want %v", gotRes, want)
	}
	gotConn := ids(sub.Topology.Connections, func(c document.Connection) string { return c.ID })
	if want := []string{"c-vm-nic", "c-nic-snet", "c-vnet-snet1", "c-snet-nsg"}; !slices.Equal(gotConn, want) {
		t.Fatalf("connections = %v, want %v", gotConn, want)
	}
	if sel.Seeds != 2 || sel.Context() != 3 {
		t.Fatalf("seeds/context = %d/%d, want 2/3", sel.Seeds, sel.Context())
	}
	if got := sel.Evidence["vnet1"]; len(got) != 1 || got[0] != (Evidence{Rule: "R2", ConnectionID: "c-vnet-snet1", From: "snet1"}) {
		t.Fatalf("vnet1 evidence = %+v", got)
	}
	if len(sel.Evidence["vm1"]) != 0 {
		t.Fatalf("a seed has no evidence, got %+v", sel.Evidence["vm1"])
	}
	// Accounting: every connection lands in exactly one bucket.
	excluded := 0
	for _, e := range sel.Excluded {
		excluded += e.Connections
	}
	if sel.Connections.Selected+excluded != sel.Connections.Total {
		t.Fatalf("selected %d + excluded %d != total %d", sel.Connections.Selected, excluded, sel.Connections.Total)
	}
	if sel.Excluded[0] != (ReasonCount{Reason: ReasonUnresolved, Connections: 1}) {
		t.Fatalf("excluded = %+v", sel.Excluded)
	}
	// Groups: matched g-b, supporting g-net (a context resource's group),
	// ancestor sub1; members filtered to selected resources.
	roles := map[string]string{"g-b": GroupMatched, "g-net": GroupSupporting, "sub1": GroupAncestor}
	for id, role := range roles {
		if sel.GroupRole[id] != role {
			t.Errorf("group %s role = %q, want %q", id, sel.GroupRole[id], role)
		}
	}
	for _, grp := range sub.Topology.Groups {
		switch grp.ID {
		case "g-net":
			if want := []string{"snet1", "vnet1", "nsg1"}; !slices.Equal(grp.Members, want) {
				t.Errorf("g-net members = %v, want %v", grp.Members, want)
			}
		case "sub1":
			if want := []string{"g-b", "g-net"}; !slices.Equal(grp.Children, want) {
				t.Errorf("sub1 children = %v, want %v", grp.Children, want)
			}
		case "sub2", "g-a1", "g-a2":
			t.Errorf("unrelated group %s kept", grp.ID)
		}
	}
	if sel.GroupSnapshot["g-net"] != (GroupCounts{Members: 6}) {
		t.Errorf("g-net snapshot = %+v", sel.GroupSnapshot["g-net"])
	}
	// The original is untouched.
	if len(doc.Topology.Resources) != 10 || len(doc.Topology.Groups[5].Members) != 6 {
		t.Fatal("Select modified the original document")
	}
	if sub.SHA256() != doc.SHA256() {
		t.Fatal("subset lost the source fingerprint")
	}
}

func TestSelectMatching(t *testing.T) {
	doc, g := load(t)
	p := testPolicy(g)
	ctx := context.Background()
	tests := []struct {
		name      string
		selectors []string
		wantErr   error
		matched   []string
		missing   []string
		hint      string
	}{
		{"by id", []string{"g-a2"}, nil, []string{"g-a2"}, nil, ""},
		{"qualified by name", []string{"SUB-TWO/RG-A"}, nil, []string{"g-a2"}, nil, ""},
		{"qualified by id", []string{"sub1/RG-A"}, nil, []string{"g-a1"}, nil, ""},
		{"ambiguous name", []string{"RG-A"}, ErrAmbiguous, nil, nil, ""},
		{"no match", []string{"nope"}, ErrNoMatch, nil, nil, ""},
		{"case only", []string{"rg-b"}, ErrNoMatch, nil, nil, `did you mean "RG-B"?`},
		{"partial", []string{" RG-B ", "nope", "RG-B"}, nil, []string{"g-b"}, []string{"nope"}, ""},
		{"empty", []string{" "}, ErrNoSelector, nil, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, sel, err := Select(ctx, doc, g, p, Request{Selectors: tt.selectors})
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if tt.hint != "" && !strings.Contains(err.Error(), tt.hint) {
					t.Fatalf("err %q lacks hint %q", err, tt.hint)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(sel.Matched, func(m MatchedGroup) string { return m.ID }); !slices.Equal(got, tt.matched) {
				t.Fatalf("matched = %v, want %v", got, tt.matched)
			}
			if !slices.Equal(sel.Missing, tt.missing) {
				t.Fatalf("missing = %v, want %v", sel.Missing, tt.missing)
			}
		})
	}
}

func TestAmbiguousErrorListsCandidates(t *testing.T) {
	doc, g := load(t)
	_, _, err := Select(context.Background(), doc, g, testPolicy(g), Request{Selectors: []string{"RG-A"}})
	for _, want := range []string{"SUB-ONE/RG-A (g-a1)", "SUB-TWO/RG-A (g-a2)"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to list %q", err, want)
		}
	}
}

func TestFileTagDeterministicAndDistinct(t *testing.T) {
	doc, g := load(t)
	p := testPolicy(g)
	tag := func(req Request) string {
		_, sel, err := Select(context.Background(), doc, g, p, req)
		if err != nil {
			t.Fatal(err)
		}
		return sel.FileTag
	}
	a := tag(Request{Selectors: []string{"RG-B", "SUB-ONE/RG-A"}})
	if b := tag(Request{Selectors: []string{"SUB-ONE/RG-A", "RG-B", "RG-B"}}); a != b {
		t.Fatalf("same request, different tags: %s vs %s", a, b)
	}
	if !strings.HasPrefix(a, "rg-rg-a-rg-b-") || len(a) != len("rg-rg-a-rg-b-")+8 {
		t.Fatalf("tag = %q", a)
	}
	distinct := map[string]bool{a: true}
	for _, req := range []Request{
		{Selectors: []string{"SUB-ONE/RG-A"}},
		{Selectors: []string{"SUB-TWO/RG-A"}}, // same name, other subscription
		{Selectors: []string{"RG-B", "SUB-ONE/RG-A"}, Options: []string{"max-rows=5"}},
		{Selectors: []string{"RG-B", "SUB-ONE/RG-A", "nope"}},
	} {
		t2 := tag(req)
		if distinct[t2] {
			t.Fatalf("tag %s collides for %+v", t2, req)
		}
		distinct[t2] = true
	}
}

func TestFileTagCoversSourceFingerprint(t *testing.T) {
	doc, g := load(t)
	other, err := document.Parse([]byte(strings.Replace(testDoc, "2026-01-01", "2026-01-02", 1)))
	if err != nil {
		t.Fatal(err)
	}
	og, _ := graph.Build(context.Background(), other)
	_, s1, _ := Select(context.Background(), doc, g, testPolicy(g), Request{Selectors: []string{"RG-B"}})
	_, s2, _ := Select(context.Background(), other, og, testPolicy(og), Request{Selectors: []string{"RG-B"}})
	if s1.FileTag == s2.FileTag {
		t.Fatal("an updated snapshot must not reuse an earlier selection's tag")
	}
}

func TestSelectHonoursCancellation(t *testing.T) {
	doc, g := load(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Select(ctx, doc, g, testPolicy(g), Request{Selectors: []string{"RG-B"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestVerifyRejectsDanglingSelection(t *testing.T) {
	doc, g := load(t)
	keep := map[string]bool{"vm1": true}
	sub := doc.Subset(document.Keep{Resources: keep, Connections: map[string]bool{"c-vm-nic": true}})
	if err := verify(sub, g, keep, map[string]bool{"c-vm-nic": true}, nil); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v, want ErrIntegrity", err)
	}
}

func TestFallbackRuleCatchesOnlyUnmatchedConnections(t *testing.T) {
	doc, g := load(t)
	p := testPolicy(g)
	p.Steps[0].Rules = append(p.Steps[0].Rules,
		Rule{ID: "R8", Anchor: Source, Fallback: true},
		Rule{ID: "R8", Anchor: Target, Fallback: true})
	_, sel, err := Select(context.Background(), doc, g, p, Request{Selectors: []string{"RG-NET"}})
	if err != nil {
		t.Fatal(err)
	}
	// nic1 -> snet1 is matched by R1 only when nic1 is the anchor; with
	// RG-NET selected, snet1 is the anchor and only the fallback reaches
	// nic1.
	if got := sel.Evidence["nic1"]; len(got) != 1 || got[0].Rule != "R8" || got[0].ConnectionID != "c-nic-snet" {
		t.Fatalf("nic1 evidence = %+v", got)
	}
	// One hop only: vm1 is two hops away (snet1 <- nic1 <- vm1).
	if sel.ResourceRole["vm1"] != "" {
		t.Fatal("the fallback followed a context resource's own connection")
	}

	// A named rule shadows the fallback for the same connection.
	_, sel, err = Select(context.Background(), doc, g, p, Request{Selectors: []string{"RG-B"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range sel.Evidence["snet1"] {
		if e.Rule == "R8" {
			t.Fatalf("snet1 credited to the fallback as well as R1: %+v", sel.Evidence["snet1"])
		}
	}
}
