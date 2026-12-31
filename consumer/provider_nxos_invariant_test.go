// This file proves the enrichment invariant the project requires of any
// provider enrichment: generic node/edge/resource counts are identical
// with and without enrichment. Cisco NX-OS's topology renderer draws
// its own device-connectivity layout straight from the graph rather
// than the generic topology.Topology model, so mirroring
// provider_apic_invariant_test.go, the proof here is that building and
// rendering the generic model alongside the NX-OS path leaves the
// generic model's own counts untouched: render.go's renderTopology
// always builds that model first, unconditionally, before deciding
// which renderer receives the *graph.Graph.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/nxos"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestNxosEnrichmentPreservesGenericCounts(t *testing.T) {
	const fx = nxosFixture
	raw := fixtureBytes(t, fx)

	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !nxos.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Cisco NX-OS enrichment")
	}

	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	// This exact fixture's known counts (cross-checked against
	// internal/provider/network/cisco/nxos's own report-model test). A
	// hardcoded baseline, not "rebuild and compare to itself", which
	// would only prove the builder is pure - not that enrichment leaves
	// the model alone.
	want := topology.Counts{Nodes: 121, Edges: 579, Groups: 13, Unresolved: 0}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	// Render through the NX-OS topology renderer against the same graph
	// the generic model was built from, then confirm the generic
	// model's own counts still match - proving the renderer never
	// mutates shared input.
	var buf bytes.Buffer
	tr := nxos.NewTopologyRenderer(g, doc.Metadata, time.Time{})
	if err := tr.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Cisco NX-OS topology enrichment ran: got %+v, want %+v", got, want)
	}

	// Same proof end to end through the real facade, so this also
	// exercises the auto-detect wiring itself (consumer/render.go), not
	// just the renderer called directly.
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
	// This fixture's chassis product ID (N9K-C9300v) is a confirmed
	// model (nxos.ConfirmedPanelForModel), so GenerateTopology renders
	// the confirmed front-panel page, not the generic hub-and-spoke one.
	if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-cisco-nxos-panel-front"`)) {
		t.Error("topology artifact does not look like the Cisco NX-OS confirmed-panel renderer's output - auto-detect may not have fired")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco NX-OS switch report")) {
		t.Error("report artifact does not look like the Cisco NX-OS renderer's output - auto-detect may not have fired")
	}
}

// TestNxosAppliesNeverFiresOnMixedOrUnrelatedProviders proves the
// other half of the auto-detect contract end to end through the real
// facade: a mixed-provider or unrelated-provider document never gets
// picked up by Cisco NX-OS's whole-document check.
func TestNxosAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		apicFixture,
		sdwanFixture,
		iosxeFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var report bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &report,
			}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco NX-OS")) {
				t.Errorf("%s: Cisco NX-OS enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
