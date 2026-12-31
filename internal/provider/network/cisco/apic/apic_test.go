// Tests for the Cisco APIC enrichment trigger: a whole-document check,
// never a first-resource inference.

package apic

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// The OSIRIS JSON Producer's own golden documents: the complete fabric
// at audit purpose is the reference, the others are its variants.
const (
	fixtureDir     = "osiris/network/cisco/apic/"
	fixture        = fixtureDir + "lab_fabric/purpose/golden_audit.json"
	docFixture     = fixtureDir + "lab_fabric/purpose/golden_documentation.json"
	partialFixture = fixtureDir + "lab_fabric_partial/purpose/golden_audit.json"
)

var allFixtures = []string{
	fixture, docFixture,
	partialFixture, fixtureDir + "lab_fabric_partial/purpose/golden_documentation.json",
}

func build(t *testing.T, rel string) *graph.Graph {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "testdata", rel))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", rel, err)
	}
	doc, err := document.Parse(b)
	if err != nil {
		t.Fatalf("parsing %s: %v", rel, err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing %s: %v", rel, err)
	}
	return g
}

func TestAppliesToAHomogeneousAPICDocument(t *testing.T) {
	for _, rel := range allFixtures {
		if !Applies(build(t, rel)) {
			t.Errorf("%s: Applies = false, want true for an all-cisco.apic document", rel)
		}
	}
}

func TestAppliesRejectsMixedProvider(t *testing.T) {
	g := build(t, "valid/mixed-provider.json")
	if Applies(g) {
		t.Error("Applies = true, want false for a mixed-provider document")
	}
}

func TestAppliesRejectsUnrelatedProvider(t *testing.T) {
	g := build(t, "osiris/network/cisco/nxos/n9k_c9300v/purpose/golden_audit.json")
	if Applies(g) {
		t.Error("Applies = true, want false for an cisco.nxos document")
	}
}

func TestAppliesRejectsEmptyDocument(t *testing.T) {
	g := build(t, "valid/no-provider.json")
	if Applies(g) {
		t.Error("Applies = true, want false when there is nothing to detect a provider from")
	}
}
