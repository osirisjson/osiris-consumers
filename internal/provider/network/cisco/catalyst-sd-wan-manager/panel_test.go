// This file tests which routers have a confirmed panel and when a
// document gets the confirmed-panel topology.

package catalystsdwanmanager

import (
	"context"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

func TestConfirmedPanelForModel(t *testing.T) {
	panel, ok := ConfirmedPanelForModel("vedge-C8200L-1N-4T")
	if !ok {
		t.Fatal("ConfirmedPanelForModel(\"vedge-C8200L-1N-4T\") ok = false, want true")
	}
	if panel.Front.DataURI == "" {
		t.Error("confirmed panel's own Front icon has no data URI")
	}
	if panel.Front.Width != 2964 || panel.Front.Height != 274 {
		t.Errorf("confirmed panel's own Front icon size = %vx%v, want 2964x274", panel.Front.Width, panel.Front.Height)
	}
}

func TestConfirmedPanelForModelRejectsUnconfirmedModel(t *testing.T) {
	if _, ok := ConfirmedPanelForModel("vedge-C8000L"); ok {
		t.Error("ConfirmedPanelForModel(\"vedge-C8000L\") ok = true, want false (not a confirmed model)")
	}
	if _, ok := ConfirmedPanelForModel(""); ok {
		t.Error("ConfirmedPanelForModel(\"\") ok = true, want false")
	}
}

func TestConfirmedTopologyAppliesToConfirmedModel(t *testing.T) {
	if !ConfirmedTopologyApplies(panelDocument(t)) {
		t.Fatal("expected vedge-C8200L-1N-4T to resolve to a confirmed panel")
	}
}

// TestProducerFixturesStayOnTheGenericTopology: none of the OSIRIS JSON
// Producer's golden documents describes a confirmed chassis (virtual
// routers, controllers, or a router only referenced at another site),
// so none may get a panel page that would drop the rest of its graph.
func TestProducerFixturesStayOnTheGenericTopology(t *testing.T) {
	for _, rel := range allFixtures {
		if _, g := loadFixture(t, rel); ConfirmedTopologyApplies(g) {
			t.Errorf("%s: confirmed-panel topology applies, want the generic one", rel)
		}
	}
}

// TestConfirmedTopologyRejectsNeighborRouter: a router referenced at
// another site carries no model, so one next to a confirmed router
// keeps the whole document generic.
func TestConfirmedTopologyRejectsNeighborRouter(t *testing.T) {
	doc := &document.Document{Topology: document.Topology{Resources: []document.Resource{
		{ID: "a", Type: "network.router", Provider: document.Provider{Name: ProviderName},
			Properties: []byte(`{"model":"vedge-C8200L-1N-4T"}`)},
		{ID: "b", Type: "network.router", Provider: document.Provider{Name: ProviderName},
			Extensions: []byte(`{"osiris.cisco.catalystsdwanmanager":{"site_role":"neighbor"}}`)},
	}}}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("indexing: %v", err)
	}
	if ConfirmedTopologyApplies(g) {
		t.Error("a document referencing a neighbor router must stay on the generic topology")
	}
}

func TestConfirmedTopologyAppliesRejectsUnconfirmedModel(t *testing.T) {
	g := fixtureWithModel(t, "vedge-C8000L")
	if ConfirmedTopologyApplies(g) {
		t.Error("ConfirmedTopologyApplies fired on a router model with no confirmed panel")
	}
}
