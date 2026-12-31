// This file proves the enrichment invariant the project requires of
// any provider enrichment: generic node/edge/resource counts are
// identical with and without enrichment. Azure's topology renderer
// consumes the exact same generic topology.Topology model the generic
// renderer would have used - render.go's renderTopology builds it
// unconditionally, before deciding which renderer gets it - so this
// proves both that the model's counts stay a known, fixed value and
// that rendering through Azure's renderer never mutates that same model
// object. Azure's report (report_model.go/report_render.go) is a
// complete inventory over the same graph, never the generic report
// see TestAzureEnrichmentPreservesGenericCounts's own check that
// GenerateReport returns Azure's own report title.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	azure "go.osirisjson.org/consumers/internal/provider/hyperscalers/azure"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestAzureEnrichmentPreservesGenericCounts(t *testing.T) {
	for _, tc := range []struct {
		fx   string
		want topology.Counts
	}{
		// Spoke subscription: private endpoints, App Service, SQL.
		{azureSpokeFixture, topology.Counts{Nodes: 47, Edges: 46, Groups: 7}},
		// Hub subscription: ExpressRoute, Route Server, routing intent
		// and cross-subscription stubs, including hidden-type resources
		// (disk, Log Analytics) the page curates off but still counts.
		{azureHubFixture, topology.Counts{Nodes: 54, Edges: 61, Groups: 7}},
	} {
		t.Run(tc.fx, func(t *testing.T) { checkAzureEnrichmentPreservesCounts(t, tc.fx, tc.want) })
	}
}

func checkAzureEnrichmentPreservesCounts(t *testing.T, fx string, want topology.Counts) {
	t.Helper()
	raw := fixtureBytes(t, fx)

	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if !azure.Applies(g) {
		t.Fatal("fixture sanity: expected this document to trigger Azure enrichment")
	}

	model, err := topology.Build(context.Background(), doc, g)
	if err != nil {
		t.Fatalf("building the generic topology model: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v (this test's baseline is stale)", got, want)
	}

	var buf bytes.Buffer
	tr := azure.NewTopologyRenderer(model, g, doc.Metadata, time.Time{})
	if err := tr.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := model.Counts(); got != want {
		t.Errorf("generic model counts changed after Azure topology enrichment ran: got %+v, want %+v", got, want)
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
	if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-azure-topology"`)) {
		t.Error("topology artifact does not look like the Azure renderer's output - auto-detect may not have fired")
	}
	if !bytes.Contains(topo.Bytes(), []byte("img/lib/azure2/compute/Virtual_Machine.svg")) {
		t.Error("topology artifact does not reference the expected azure2 icon path for the fixture's VM")
	}
	if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Microsoft Azure report")) {
		t.Error("report artifact does not look like Azure's own report renderer's output - auto-detect may not have fired")
	}
}

// TestAzureAppliesNeverFiresOnMixedOrUnrelatedProviders proves the
// other half of the auto-detect contract end to end through the real
// facade: a mixed-provider or unrelated-provider document never gets
// picked up by Azure's whole-document check.
func TestAzureAppliesNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{
		"valid/mixed-provider.json",
		"valid/no-provider.json",
		awsFixture,
		apicFixture,
	} {
		t.Run(fx, func(t *testing.T) {
			var topo bytes.Buffer
			if _, err := GenerateTopology(context.Background(), Request{
				Input: fixtureBytes(t, fx), Output: &topo,
			}); err != nil {
				t.Fatalf("GenerateTopology: %v", err)
			}
			if bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-azure-topology"`)) {
				t.Errorf("%s: Azure enrichment fired on a document that should not trigger it", fx)
			}
		})
	}
}
