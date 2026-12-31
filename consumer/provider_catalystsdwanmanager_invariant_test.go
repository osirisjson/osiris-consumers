// This file proves the enrichment invariant the project requires of any
// provider enrichment (see "Adding a provider enrichment" in the
// contributor guidance): generic node/edge/resource counts are
// identical with and without enrichment. Cisco Catalyst SD-WAN
// Manager's own confirmed-panel topology renderer draws its own
// per-router layout straight from the graph rather than the generic
// topology.Topology model, so - mirroring
// provider_apic_invariant_test.go and provider_nxos_invariant_test.go -
// the proof here is that building and rendering the generic model
// alongside the Catalyst SD-WAN Manager path leaves the generic model's
// own counts untouched: render.go's renderTopology always builds that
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
	"go.osirisjson.org/consumers/internal/provider/network/cisco/catalyst-sd-wan-manager"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestCatalystSDWANManagerEnrichmentPreservesGenericCounts(t *testing.T) {
	const fx = sdwanFixture
	raw := fixtureBytes(t, fx)

	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !catalystsdwanmanager.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Cisco Catalyst SD-WAN Manager enrichment")
	}
	if catalystsdwanmanager.ConfirmedTopologyApplies(g) {
		t.Fatal("fixture sanity: no router of this document has a confirmed panel")
	}

	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	// This exact fixture's known counts (8 resources, 7 connections, 1
	// group - cross-checked against internal/graph's own OSIRIS JSON
	// Producer fixture test and
	// internal/provider/network/cisco/catalyst-sd-wan-manager's own
	// report-model test).
	want := topology.Counts{Nodes: 8, Edges: 7, Groups: 1, Unresolved: 0}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	// Render through the Catalyst SD-WAN Manager confirmed-panel
	// topology renderer against the same graph the generic model was
	// built from, then confirm the generic model's own counts still
	// match - proving the renderer never mutates shared input.
	var buf bytes.Buffer
	tr := catalystsdwanmanager.NewTopologyRenderer(g, doc.Metadata, time.Time{})
	if err := tr.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Cisco Catalyst SD-WAN Manager topology enrichment ran: got %+v, want %+v", got, want)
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
	// Its routers have no confirmed panel, so GenerateTopology renders
	// the generic page with every resource: the local router, the
	// controller and the router at the other end of the tunnel.
	for _, name := range []string{"LAB-RTR01", "LAB-RTR02", "LAB-CONTROLLER01"} {
		if !bytes.Contains(topo.Bytes(), []byte(name)) {
			t.Errorf("generic topology does not draw %s", name)
		}
	}
	if bytes.Contains(topo.Bytes(), []byte(`id="router-0"`)) {
		t.Error("the confirmed-panel renderer ran for a document without a confirmed router")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco Catalyst SD-WAN Manager report")) {
		t.Error("report artifact does not look like the Cisco Catalyst SD-WAN Manager renderer's output - auto-detect may not have fired")
	}
}

// TestCatalystSDWANManagerAppliesNeverFiresOnMixedOrUnrelatedProviders
// proves the other half of the auto-detect contract end to end through
// the real facade: a mixed-provider or unrelated-provider document
// never gets picked up by Cisco Catalyst SD-WAN Manager's
// whole-document check.
func TestCatalystSDWANManagerAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		nxosFixture,
		apicFixture,
		iosxeFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var report bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &report,
			}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco Catalyst SD-WAN Manager report")) {
				t.Errorf("%s: Cisco Catalyst SD-WAN Manager enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
