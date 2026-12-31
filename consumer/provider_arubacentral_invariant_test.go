// This file proves the enrichment invariant the project requires of
// any provider enrichment (see "Adding a provider
// enrichment" in the contributor guidance): generic node/edge/resource
// counts are identical with and without enrichment. Aruba Central's
// renderers consume the exact same generic topology.Topology model the
// generic renderer would have used - render.go's renderTopology builds
// it unconditionally, before deciding which renderer gets it - so this
// proves both that the model's counts stay a known, fixed value and
// that rendering through Aruba Central's renderer never mutates that
// same model object.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	arubacentral "go.osirisjson.org/consumers/internal/provider/network/hpe/arubacentral"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestArubaCentralEnrichmentPreservesGenericCounts(t *testing.T) {
	const fx = "osiris/network/hpe/arubacentral/lab_campus/purpose/mxp/golden_audit.json"
	raw := fixtureBytes(t, fx)

	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !arubacentral.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Aruba Central enrichment")
	}

	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	// This exact fixture's known counts (the OSIRIS JSON Producer's MXP
	// golden document): 33 resources, 40 connections, 9 groups, nothing
	// unresolved. A hardcoded baseline, not "rebuild and compare to
	// itself", which would only prove the builder is pure - not that
	// enrichment leaves the model alone.
	want := topology.Counts{Nodes: 33, Edges: 40, Groups: 9, Unresolved: 0}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	// Render through the Aruba Central renderer against this exact
	// model object, then confirm the same object still reports the
	// same counts - proving the renderer never mutates its input.
	var buf bytes.Buffer
	tr := arubacentral.NewTopologyRenderer(model, g, doc.Metadata, time.Time{})
	if err := tr.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Aruba Central topology enrichment ran: got %+v, want %+v", got, want)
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
	if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-hpe-arubacentral-topology"`)) {
		t.Error("topology artifact does not look like the Aruba Central renderer's output - auto-detect may not have fired")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON HPE Aruba Central report")) {
		t.Error("report artifact does not look like the Aruba Central renderer's output - auto-detect may not have fired")
	}
}

// TestArubaCentralAppliesNeverFiresOnMixedOrUnrelatedProviders proves
// the other half of the auto-detect contract end to end through the
// real facade: a mixed-provider or unrelated-provider document never
// gets picked up by Aruba Central's whole-document check. It does not
// assert the document falls all the way through to the generic
// report - a single-provider document for a different vendor (Cisco
// APIC, here) correctly gets that vendor's own report once that
// enrichment is wired in, so the only claim this test makes is that it
// is not Aruba Central's report.
func TestArubaCentralAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		apicFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var report bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &report,
			}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON HPE Aruba Central report")) {
				t.Errorf("%s: Aruba Central enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
