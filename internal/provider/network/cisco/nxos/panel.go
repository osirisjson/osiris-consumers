// This file maps a Cisco Nexus switch chassis's product ID (see
// icons.go's chassisProductID) to a confirmed, hand-drawn front/rear
// device-panel illustration, the same "fixed, confirmed lookup; an
// unconfirmed model gets nothing rather than a guess" pattern icons.go
// already uses for the Cisco19 prIcon mapping.
//
// A chassis with no confirmed illustration gets a generated front panel
// instead (panel_generated.go); this file only resolves whether a
// confirmed illustration exists for a given model and exposes it.
package nxos

import (
	_ "embed"
	"fmt"
	"strconv"
	"sync"

	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

//go:embed assets/drawio/nexus-9k/C93180YC-FX/osiris-json-cisco-N9K-C93180YC-FX-front.svg
var n9kC93180YCFXFrontSVG []byte

//go:embed assets/drawio/nexus-9k/C93180YC-FX/osiris-json-cisco-N9K-C93180YC-FX-rear.svg
var n9kC93180YCFXRearSVG []byte

//go:embed assets/drawio/nexus-9k/C9300C-GX/osiris-json-cisco-N9K-C9364C-GX-front.svg
var n9kC9364CGXFrontSVG []byte

//go:embed assets/drawio/nexus-9k/C9364C/osiris-json-cisco-N9K-C9364C-front.svg
var n9kC9364CFrontSVG []byte

//go:embed assets/drawio/nexus-9k/C9300v/osiris-json-cisco-N9K-C9300V-front.svg
var n9kC9300vFrontSVG []byte

// ConfirmedPanel is one confirmed model's hand-drawn front and rear
// device-panel illustration, each parsed once (artwork.Parse) so its
// port cages anchor edges and its model/serial text and cage colors
// are rendered per document, rather than an assembly of the shared
// connector/component icons. Rear is nil for a model with no rear
// illustration; its rear page is then generated (generatedRearPanel).
type ConfirmedPanel struct {
	Front, Rear *artwork.Artwork
}

// panelSource is one confirmed model's embedded front/rear SVG pair and
// the product family directory it lives under (assets/drawio/<family>/),
// which also names the draw.io library it is published in (library.go).
// rear is nil for a model with no rear illustration.
type panelSource struct {
	family      string
	front, rear []byte
}

// confirmedPanelSources maps a chassis product ID to its panelSource.
// Adding a model here means adding its own front/rear SVG pair under
// assets/drawio/<family>/<model>/ (see
// internal/provider/network/cisco/nxos/assets/README.md), one entry
// below, and regenerating the library (go generate), never a guessed or
// generated illustration.
var confirmedPanelSources = map[string]panelSource{
	"N9K-C93180YC-FX": {family: "nexus-9k", front: n9kC93180YCFXFrontSVG, rear: n9kC93180YCFXRearSVG},
	"N9K-C9364C-GX":   {family: "nexus-9k", front: n9kC9364CGXFrontSVG},
	"N9K-C9364C":      {family: "nexus-9k", front: n9kC9364CFrontSVG},
	"N9K-C9300v":      {family: "nexus-9k", front: n9kC9300vFrontSVG},
}

// confirmedPanels parses every confirmedPanelSources entry once, on
// first use.
var confirmedPanels = sync.OnceValues(func() (map[string]ConfirmedPanel, error) {
	out := make(map[string]ConfirmedPanel, len(confirmedPanelSources))
	for model, src := range confirmedPanelSources {
		front, err := artwork.Parse(src.front)
		if err != nil {
			return nil, fmt.Errorf("%s front: %w", model, err)
		}
		panel := ConfirmedPanel{Front: front}
		if src.rear != nil {
			if panel.Rear, err = artwork.Parse(src.rear); err != nil {
				return nil, fmt.Errorf("%s rear: %w", model, err)
			}
		}
		out[model] = panel
	}
	return out, nil
})

// Text layers of a confirmed panel's artwork this package fills per
// document (renderArtwork).
const (
	modelLabelLayer  = "chassis-model-label"
	modelSerialLayer = "chassis-model-serial"
)

// anchorFunc adapts art's cage anchors to a panelAnchorFunc over local
// port names, keyOf mapping a port name to its cage key (frontCageKey
// or rearCageKey).
func anchorFunc(art *artwork.Artwork, keyOf func(localPort string) (string, bool)) panelAnchorFunc {
	return func(localPort string) (fx, fy float64, ok bool) {
		key, ok := keyOf(localPort)
		if !ok {
			return 0, 0, false
		}
		return art.Anchor(key)
	}
}

// ConfirmedPanelForModel returns the hand-drawn front/rear illustration
// for productID, or ok=false when no model in confirmedPanelSources
// matches; the caller then falls back to the generic page instead of
// guessing a chassis it has never been shown. err is non-nil only when
// the embedded artwork itself fails to parse.
func ConfirmedPanelForModel(productID string) (panel ConfirmedPanel, ok bool, err error) {
	panels, err := confirmedPanels()
	if err != nil {
		return ConfirmedPanel{}, false, fmt.Errorf("loading confirmed panel artwork: %w", err)
	}
	panel, ok = panels[productID]
	return panel, ok, nil
}

// frontCageKey maps a front-panel port name to its artwork cage key:
// "Ethernet1/N" -> "N" (port-N-cage).
func frontCageKey(localPort string) (string, bool) {
	n, ok := ethernetPortNumber(localPort)
	if !ok {
		return "", false
	}
	return strconv.Itoa(n), true
}

// rearCageKey maps a rear-panel port name to its artwork cage key. Only
// mgmt0 (port-management-cage) is mapped: the rear artwork also draws
// L1, L2, and console cages, but no confirmed OSIRIS JSON interface
// name for them exists yet to match against, so they are left
// unrecognized rather than guessed.
func rearCageKey(localPort string) (string, bool) {
	if localPort == "mgmt0" {
		return "management", true
	}
	return "", false
}

// Rear cage keys of a model that draws mgmt0 twice, once as an RJ45
// copper cage and once as an SFP cage, because the port is cabled
// through either one (such as the N9K-C9364C-GX).
const (
	mgmtRJ45CageKey = "management-rj45"
	mgmtSFPCageKey  = "management-sfp"
)

// rearCageKeyFor returns the rear cage key function for art in a
// document whose CDP/LLDP neighbours are neighbours. On an illustration
// with a single port-management-cage it is rearCageKey. On one with
// separate RJ45 and SFP management cages, mgmt0 resolves to the SFP
// cage only when its own physical.ethernet connection reports a
// source_transceiver, since a transceiver sits only in an SFP cage. No
// confirmed OSIRIS JSON field proves an RJ45 copper link, so without a
// transceiver mgmt0 resolves to neither cage rather than a guessed one.
func rearCageKeyFor(art *artwork.Artwork, neighbours []panelNeighbour) func(localPort string) (string, bool) {
	if _, ok := art.Cage("management"); ok {
		return rearCageKey
	}
	sfp := false
	for _, n := range neighbours {
		if n.LocalPort == "mgmt0" && n.Transceiver != nil && *n.Transceiver != (panelTransceiver{}) {
			sfp = true
		}
	}
	return func(localPort string) (string, bool) {
		if localPort != "mgmt0" || !sfp {
			return "", false
		}
		if _, ok := art.Cage(mgmtSFPCageKey); !ok {
			return "", false
		}
		return mgmtSFPCageKey, true
	}
}
