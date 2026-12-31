// This file builds the generated illustrations of a Nexus switch. A
// chassis with no confirmed illustration (panel.go) whose document
// lists its front data ports gets a generated front:
// assets.ComposeFrontPanel assembles a shared chassis body and one
// shared connector stencil per Ethernet1/N port. Any chassis with no
// confirmed rear illustration gets a generated rear:
// assets.ComposeRearPanel draws the shared 1U body with mgmt0 at the
// far right when the document lists it, and nothing it does not list
// (no fan or power supply). Each port's connector stencil is chosen
// from evidence in the document only (panelConnector); a port whose
// connector the document does not prove gets the neutral stencil. The
// chassis label is prefixed with generatedLabelPrefix, so the page never
// passes for a confirmed drawing of the real hardware.
package nxos

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/consumers/internal/provider/network/assets"
	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

// generatedLabelPrefix leads the chassis label of a generated panel.
const generatedLabelPrefix = "GENERATED LAYOUT - "

// generatedPanel returns the generated front illustration for r's
// document, or ok=false when the document lists no Ethernet1/N port to
// draw (the caller then keeps the generic page). err is non-nil only
// when composing or parsing the generated artwork fails.
func (r *TopologyRenderer) generatedPanel() (art *artwork.Artwork, ok bool, err error) {
	transceivers := r.panelTransceivers()
	byNumber := map[int]panelPort{}
	var spec assets.PanelSpec
	for _, p := range r.panelPorts {
		if n, ok := ethernetPortNumber(p.LocalPort); ok {
			byNumber[n] = p
		}
	}
	if len(byNumber) == 0 {
		return nil, false, nil
	}
	numbers := make([]int, 0, len(byNumber))
	for n := range byNumber {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	for _, n := range numbers {
		p := byNumber[n]
		spec.Ports = append(spec.Ports, assets.PanelPort{
			Key: strconv.Itoa(n), Connector: panelConnector(p, transceivers[p.LocalPort]),
		})
	}
	svg, err := assets.ComposeFrontPanel(spec)
	if err != nil {
		return nil, false, fmt.Errorf("generating front panel: %w", err)
	}
	if art, err = artwork.Parse(svg); err != nil {
		return nil, false, fmt.Errorf("generating front panel: %w", err)
	}
	return art, true, nil
}

// generatedRearPanel returns the generated rear illustration for r's
// document: the shared 1U body with mgmt0 as cage "management" (the key
// rearCageKey maps it to) when the document lists a mgmt0 port, its
// connector proven as on a front port (panelConnector), else the bare
// body. err is non-nil only when composing or parsing it fails.
func (r *TopologyRenderer) generatedRearPanel() (*artwork.Artwork, error) {
	var mgmt *assets.PanelPort
	for _, p := range r.panelPorts {
		if p.LocalPort == "mgmt0" {
			mgmt = &assets.PanelPort{Key: "management", Connector: panelConnector(p, r.panelTransceivers()[p.LocalPort])}
		}
	}
	svg, err := assets.ComposeRearPanel(mgmt)
	if err != nil {
		return nil, fmt.Errorf("generating rear panel: %w", err)
	}
	art, err := artwork.Parse(svg)
	if err != nil {
		return nil, fmt.Errorf("generating rear panel: %w", err)
	}
	return art, nil
}

// panelTransceivers maps each local port to this switch's own
// transceiver in its CDP/LLDP link, when the document reports one.
func (r *TopologyRenderer) panelTransceivers() map[string]*panelTransceiver {
	out := map[string]*panelTransceiver{}
	for _, n := range r.panelNeighbours {
		if n.Transceiver != nil && *n.Transceiver != (panelTransceiver{}) {
			out[n.LocalPort] = n.Transceiver
		}
	}
	return out
}

// panelConnector returns the connector stencil the document proves for
// port: QSFP when this switch's own transceiver in the port's link has
// a model or part number starting "QSFP", or when the port runs at 40 or
// 100 Gb/s, speeds only a QSFP cage carries on a Nexus front panel; SFP
// when that transceiver's model or part number starts "SFP" or "GLC-"
// (copper GLC-T modules included, since they too sit in an SFP cage);
// otherwise the neutral stencil, never a guess.
func panelConnector(port panelPort, t *panelTransceiver) assets.Connector {
	if t != nil {
		for _, v := range []string{t.Model, t.PartNumber} {
			v = strings.ToUpper(strings.TrimSpace(v))
			switch {
			case strings.HasPrefix(v, "QSFP"):
				return assets.ConnectorQSFP
			case strings.HasPrefix(v, "SFP"), strings.HasPrefix(v, "GLC-"):
				return assets.ConnectorSFP
			}
		}
	}
	switch port.SpeedMbps {
	case "40000", "100000":
		return assets.ConnectorQSFP
	}
	return assets.ConnectorNeutral
}
