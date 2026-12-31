// This file proves the enrichment invariant for Amazon AWS: generic
// node, edge and group counts are identical with and without
// enrichment, and the facade selects it from the document alone.

package consumer

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/hyperscalers/aws"
	"go.osirisjson.org/consumers/internal/topology"
)

func TestAWSEnrichmentPreservesGenericCounts(t *testing.T) {
	for _, tc := range []struct {
		fx   string
		want topology.Counts
	}{
		{awsFixture, topology.Counts{Nodes: 8, Edges: 7, Groups: 2}},
		{"osiris/hyperscalers/aws/shared-tgw/purpose/golden_audit.json", topology.Counts{Nodes: 6, Edges: 4, Groups: 3}},
		{"osiris/hyperscalers/aws/s3-unverified/purpose/golden_audit.json", topology.Counts{Nodes: 2, Groups: 1}},
	} {
		t.Run(tc.fx, func(t *testing.T) {
			raw := fixtureBytes(t, tc.fx)
			doc, err := document.Parse(raw)
			if err != nil {
				t.Fatalf("parsing: %v", err)
			}
			g, err := graph.Build(context.Background(), doc)
			if err != nil {
				t.Fatalf("indexing: %v", err)
			}
			model, err := topology.Build(context.Background(), doc, g)
			if err != nil {
				t.Fatalf("building the generic topology model: %v", err)
			}
			if got := model.Counts(); got != tc.want {
				t.Fatalf("fixture sanity: generic Counts() = %+v, want %+v", got, tc.want)
			}
			var buf bytes.Buffer
			if err := aws.NewTopologyRenderer(model, g, doc.Metadata, time.Time{}).Render(context.Background(), &buf); err != nil {
				t.Fatalf("Render: %v", err)
			}
			if got := model.Counts(); got != tc.want {
				t.Errorf("generic model counts changed after AWS enrichment: got %+v, want %+v", got, tc.want)
			}
			var topo, report bytes.Buffer
			res, err := GenerateTopology(context.Background(), Request{Input: raw, Output: &topo})
			if err != nil {
				t.Fatalf("GenerateTopology: %v", err)
			}
			if res.Artifact.PageFormat != "A3" {
				t.Errorf("PageFormat = %q, want A3", res.Artifact.PageFormat)
			}
			if _, err := GenerateReport(context.Background(), Request{Input: raw, Output: &report}); err != nil {
				t.Fatalf("GenerateReport: %v", err)
			}
			if !bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-aws-topology"`)) {
				t.Error("the facade did not select the AWS topology")
			}
			if !bytes.HasPrefix(report.Bytes(), []byte("# OSIRIS JSON Amazon AWS report")) {
				t.Error("the facade did not select the AWS report")
			}
		})
	}
}

func TestAWSNeverFiresOnMixedOrUnrelatedProviders(t *testing.T) {
	for _, fx := range []string{"valid/mixed-provider.json", "valid/no-provider.json", azureHubFixture, iosxeFixture} {
		var topo bytes.Buffer
		if _, err := GenerateTopology(context.Background(), Request{
			Input: fixtureBytes(t, fx), Output: &topo,
		}); err != nil {
			t.Fatalf("GenerateTopology: %v", err)
		}
		if bytes.Contains(topo.Bytes(), []byte(`id="osirisjson-aws-topology"`)) {
			t.Errorf("%s: AWS enrichment fired", fx)
		}
	}
}
