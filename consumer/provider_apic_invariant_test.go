// This file proves the enrichment invariant the project requires of
// any provider enrichment (see "Adding a provider
// enrichment" in the contributor guidance): generic node/edge/resource
// counts are identical with and without enrichment.
// Cisco APIC's topology renderer draws its own fabric layout straight
// from the graph rather than the generic topology.Topology model, so
// unlike Aruba Central the proof here is that building and rendering
// the generic model alongside the APIC path leaves the generic model's
// own counts untouched - render.go's renderTopology always builds that
// model first, unconditionally, before deciding which renderer receives
// the *graph.Graph.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	apic "go.osirisjson.org/consumers/internal/provider/network/cisco/apic"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestApicEnrichmentPreservesGenericCounts(t *testing.T) {
	const fx = apicFixture
	raw := fixtureBytes(t, fx)

	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !apic.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Cisco APIC enrichment")
	}

	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	// This exact fixture's known counts (cross-checked against
	// internal/graph's own OSIRIS JSON Producer fixture test,
	// TestBuildProducerFixtures):
	// 85 resources, 108 connections, 14 groups. A hardcoded baseline, not
	// "rebuild and compare to itself", which would only prove the
	// builder is pure - not that enrichment leaves the model alone.
	want := topology.Counts{Nodes: 85, Edges: 108, Groups: 14, Unresolved: 0}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	// Render through the APIC topology renderer against the same graph
	// the generic model was built from, then confirm the generic
	// model's own counts still match - proving the renderer never
	// mutates shared input.
	var buf bytes.Buffer
	tr := apic.NewTopologyRenderer(g, doc.Metadata, time.Time{})
	if err := tr.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Cisco APIC topology enrichment ran: got %+v, want %+v", got, want)
	}

	// Same proof end to end through the real facade, so this also
	// exercises the auto-detect wiring itself (consumer/render.go),
	// not just the renderer called directly.
	var topo, report bytes.Buffer
	if _, err := GenerateTopology(context.Background(), Request{
		Input: raw, Output: &topo,
	}); err != nil {
		t.Fatalf("GenerateTopology: %v", err)
	}
	if _, err := GenerateReport(context.Background(), Request{
		Input: raw, Output: &report,
	}); err != nil {
		t.Fatalf("GenerateReport: %v", err)
	}
	if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-cisco-apic-topology"`)) {
		t.Error("topology artifact does not look like the Cisco APIC renderer's output - auto-detect may not have fired")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco APIC report")) {
		t.Error("report artifact does not look like the Cisco APIC renderer's output - auto-detect may not have fired")
	}
}

// TestApicAppliesNeverFiresOnMixedOrUnrelatedProviders proves the
// other half of the auto-detect contract end to end through the real
// facade: a mixed-provider or unrelated-provider document always stays
// on the generic path, never accidentally picked up by Cisco APIC's
// whole-document check.
func TestApicAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		nxosFixture,
		sdwanFixture,
		iosxeFixture,
		azureHubFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var report bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &report,
			}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco APIC report")) {
				t.Errorf("%s: Cisco APIC enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
