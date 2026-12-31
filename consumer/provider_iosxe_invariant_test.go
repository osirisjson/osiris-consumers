// This file proves the enrichment invariant for Cisco IOS-XE: building
// and rendering through the IOS-XE path leaves the generic topology
// model's counts untouched, the facade auto-detects the document, and
// the enrichment never fires on another provider's document.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/iosxe"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestIosxeEnrichmentPreservesGenericCounts(t *testing.T) {
	raw := fixtureBytes(t, iosxeFixture)
	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !iosxe.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Cisco IOS-XE enrichment")
	}
	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	// The OSIRIS JSON Producer's c8000v audit golden: 24 resources, 23
	// connections, 2 groups. A hardcoded baseline, not a rebuild.
	want := topology.Counts{Nodes: 24, Edges: 23, Groups: 2, Unresolved: 0}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	var buf bytes.Buffer
	if err := iosxe.NewTopologyRenderer(g, doc.Metadata, time.Time{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var rep bytes.Buffer
	m := iosxe.BuildReportModel(g, doc.Metadata, doc.SHA256())
	if err := iosxe.NewReportRenderer(m, time.Time{}, "").Render(context.Background(), &rep); err != nil {
		t.Fatalf("report Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Cisco IOS-XE enrichment ran: got %+v, want %+v", got, want)
	}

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
	if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-cisco-iosxe-topology"`)) {
		t.Error("topology artifact is not the Cisco IOS-XE renderer's output - auto-detect may not have fired")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco IOS-XE device report")) {
		t.Error("report artifact is not the Cisco IOS-XE renderer's output - auto-detect may not have fired")
	}
}

func TestIosxeAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		apicFixture,
		nxosFixture,
		sdwanFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var report bytes.Buffer
			if _, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &report,
			}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Cisco IOS-XE")) {
				t.Errorf("%s: Cisco IOS-XE enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
