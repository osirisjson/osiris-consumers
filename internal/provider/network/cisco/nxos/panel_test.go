// This file tests which Cisco Nexus models have a confirmed panel.

package nxos

import (
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

func TestConfirmedPanelForModel(t *testing.T) {
	panel := loadPanel(t)
	for name, art := range map[string]*artwork.Artwork{"Front": panel.Front, "Rear": panel.Rear} {
		// Hand-drawn: within a couple of units of the 1U body size.
		if w, h := art.Size(); abs(w-2964) > 2 || abs(h-274) > 2 {
			t.Errorf("%s viewBox = %vx%v, want about 2964x274", name, w, h)
		}
		if !art.HasText(modelLabelLayer) {
			t.Errorf("%s artwork has no %s text layer", name, modelLabelLayer)
		}
	}
	if !panel.Front.HasText(modelSerialLayer) {
		t.Errorf("Front artwork has no %s text layer", modelSerialLayer)
	}
}

func TestConfirmedPanelForModelRejectsUnconfirmedModel(t *testing.T) {
	for _, model := range []string{
		"N9K-C9336C-FX2", // a real, but not-yet-confirmed, Nexus 9000 model which need a specific SVG illustration saved under /assets folder.
		"WS-C3850-24T-E", // a Catalyst model, not even a Nexus.
		"",               // no model asserted at all.
	} {
		if _, ok, err := ConfirmedPanelForModel(model); err != nil || ok {
			t.Errorf("ConfirmedPanelForModel(%q) = ok, want false: no confirmed illustration exists for this model", model)
		}
	}
}

// TestConfirmedPanelIdentifiesRealFixtureSwitch proves the
// identification path end to end: the OSIRIS JSON Producer's golden
// switch carries the exact chassis product ID confirmedPanels has an
// entry for, so it resolves to the hand-drawn virtual C9300v front
// (which has no rear), not the generic fallback.
func TestConfirmedPanelIdentifiesRealFixtureSwitch(t *testing.T) {
	m := BuildReportModel(fixture(t), document.Metadata{}, "deadbeef")
	if m.Switch.ChassisProductID != "N9K-C9300v" {
		t.Fatalf("fixture sanity: Switch.ChassisProductID = %q, want N9K-C9300v", m.Switch.ChassisProductID)
	}
	panel, ok, err := ConfirmedPanelForModel(m.Switch.ChassisProductID)
	if err != nil || !ok {
		t.Fatalf("chassis product ID %q was not identified as a confirmed panel (err %v)", m.Switch.ChassisProductID, err)
	}
	if panel.Rear != nil {
		t.Error("the virtual C9300v must have no rear illustration")
	}
}

// TestConfirmedPanelFrontAndRearShareGeometry: a confirmed chassis with
// both illustrations draws them at the same size, within the couple of
// units two hand-drawn files may differ by (each page is sized from its
// own artwork).
func TestConfirmedPanelFrontAndRearShareGeometry(t *testing.T) {
	panel := loadPanel(t)
	fw, fh := panel.Front.Size()
	rw, rh := panel.Rear.Size()
	if abs(fw-rw) > 2 || abs(fh-rh) > 2 {
		t.Errorf("front/rear geometry mismatch: front=%vx%v rear=%vx%v", fw, fh, rw, rh)
	}
}
