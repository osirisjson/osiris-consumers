// This file tests Options.Scope through the facade: the unscoped path
// is untouched, every artifact of a scoped run describes the same
// selection, and unsupported or unmatched selections fail before
// anything is rendered.

package consumer

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	azure "go.osirisjson.org/consumers/internal/provider/hyperscalers/azure"
	"go.osirisjson.org/consumers/internal/topology"
)

func scopedOptions(t *testing.T, raw []byte, rg ...string) Options {
	t.Helper()
	return Options{ArtifactTime: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC), Scope: &ScopeOptions{ResourceGroups: rg}}
}

func TestApplyScopeNilIsIdentity(t *testing.T) {
	raw := fixtureBytes(t, azureSpokeFixture)
	doc, _ := document.Parse(raw)
	g, _ := graph.Build(context.Background(), doc)
	d2, g2, sel, err := applyScope(context.Background(), doc, g, Options{}, nil)
	if err != nil || d2 != doc || g2 != g || sel != nil {
		t.Fatal("an unscoped run must render the original document and graph")
	}
}

func TestScopedArtifactsDescribeTheSameSelection(t *testing.T) {
	raw := fixtureBytes(t, azureSpokeFixture)
	opts := scopedOptions(t, raw, "RG-LAB-SPOKE-APP", "RG-LAB-SPOKE-DATA")

	doc, _ := document.Parse(raw)
	g, _ := graph.Build(context.Background(), doc)
	sub, sg, sel, err := applyScope(context.Background(), doc, g, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Every model of the run sees exactly the selected resource IDs.
	var subIDs []string
	for _, r := range sub.Topology.Resources {
		subIDs = append(subIDs, r.ID)
	}
	model := azure.BuildReportModel(sg, sub.Metadata, sub.SHA256())
	var reportIDs []string
	for _, r := range model.AllResources {
		reportIDs = append(reportIDs, r.ResourceID)
	}
	tm, err := topology.Build(context.Background(), sub, sg)
	if err != nil {
		t.Fatal(err)
	}
	var topoIDs []string
	for _, n := range tm.Nodes {
		topoIDs = append(topoIDs, n.ID)
	}
	slices.Sort(subIDs)
	slices.Sort(reportIDs)
	slices.Sort(topoIDs)
	if !slices.Equal(subIDs, reportIDs) || !slices.Equal(subIDs, topoIDs) {
		t.Fatal("report and topology models disagree on the selected resources")
	}
	if len(tm.Edges) != sel.Connections.Selected || len(model.Connections) != sel.Connections.Selected {
		t.Fatalf("connections: topology %d, report %d, selection %d", len(tm.Edges), len(model.Connections), sel.Connections.Selected)
	}

	var md, pdf, drawio, xlsx bytes.Buffer
	var tag string
	res, err := GenerateAll(context.Background(), AllRequest{
		Input: raw, Markdown: &md, PDF: &pdf, Topology: &drawio, XLSX: &xlsx,
		Options:          opts,
		XLSXNameForScope: func(t string) string { tag = t; return "scoped." + t + ".xlsx" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Selection == nil || res.Selection.FileTag != tag || tag == "" {
		t.Fatalf("selection tag %v, callback tag %q", res.Selection, tag)
	}
	if xlsx.Len() == 0 {
		t.Fatal("a scoped run always writes its workbook")
	}
	contents := "| Contents | 45 of 47 resources, 45 of 46 connections, 7 of 7 groups in the snapshot |"
	if !strings.Contains(md.String(), contents) {
		t.Errorf("Markdown lacks %q", contents)
	}
	if !strings.Contains(drawio.String(), "45 nodes, 45 edges, 7 groups") {
		t.Error("topology title disagrees with the selection")
	}
	rc := res.Topology.Relationships
	if rc == nil || rc.Drawn+rc.Represented+rc.NotDrawn != sel.Connections.Selected {
		t.Fatalf("topology relationship counts %+v do not add up to %d", rc, sel.Connections.Selected)
	}
	if res.InputSHA256 != sub.SHA256() {
		t.Fatal("the scoped run must keep the source fingerprint")
	}
}

func TestScopeFailures(t *testing.T) {
	spoke := fixtureBytes(t, azureSpokeFixture)
	mixed := fixtureBytes(t, "valid/mixed-provider.json")
	for _, tc := range []struct {
		name string
		raw  []byte
		rg   []string
		want error
	}{
		{"non-azure document", mixed, []string{"x"}, ErrScopeUnsupported},
		{"no match", spoke, []string{"nope"}, ErrScope},
		{"empty selector", spoke, []string{" "}, ErrScope},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			_, err := GenerateReport(context.Background(), Request{Input: tc.raw, Output: &out, Options: scopedOptions(t, tc.raw, tc.rg...)})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if ExitCode(err) != 2 {
				t.Fatalf("exit code = %d, want 2", ExitCode(err))
			}
			if out.Len() != 0 {
				t.Fatal("a failed selection must render nothing")
			}
		})
	}
}

func TestScopedTopologyOnly(t *testing.T) {
	raw := fixtureBytes(t, azureHubFixture)
	var out bytes.Buffer
	res, err := GenerateTopology(context.Background(), Request{Input: raw, Output: &out, Options: scopedOptions(t, raw, "RG-LAB-HUB-NVA")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Selection == nil || res.Artifact.Relationships == nil || !strings.Contains(out.String(), `id="selection-banner"`) {
		t.Fatal("a scoped topology carries its selection")
	}
}
