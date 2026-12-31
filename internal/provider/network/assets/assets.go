// Package assets carries the shared, vendor-neutral device-panel
// icons used to assemble a switch's physical front/rear diagram:
// physical connector glyphs (RJ45, SFP and QSFP, each drawn facing up
// and down, a vertical USB port), ready-made groups of SFP and QSFP
// ports with their column labels, chassis components (a fan, a PSU),
// and plain 1U/2U/4U chassis-body backgrounds. None of these depict a
// specific vendor's product, a connector or a rack-unit body looks
// the same regardless of who made the switch so this package lives
// at the network category level (internal/provider/network/), a peer
// of internal/provider/network/cisco/ and .../hpe/, not nested under
// any one vendor.
//
// Every element is self-authored artwork from original vendor appliance
// never copied from a vendor's own branded material).
//
// go:embed requires the embedded files to live in the same directory
// tree as the embedding source file (no ".." patterns), so this
// package, not each vendor package, owns the embed and exports the
// resulting Icon values for vendor packages to import.
package assets

import (
	_ "embed"
	"encoding/base64"
)

//go:embed drawio/shared/single-rj45-port-up.svg
var singleRJ45UpSVG []byte

//go:embed drawio/shared/single-rj45-port-down.svg
var singleRJ45DownSVG []byte

//go:embed drawio/shared/single-sfp-port-up.svg
var singleSFPUpSVG []byte

//go:embed drawio/shared/single-sfp-port-down.svg
var singleSFPDownSVG []byte

//go:embed drawio/shared/single-qsfp-port-up.svg
var singleQSFPUpSVG []byte

//go:embed drawio/shared/single-qsfp-port-down.svg
var singleQSFPDownSVG []byte

//go:embed drawio/shared/single-sfp-port-group-02.svg
var sfpGroup2SVG []byte

//go:embed drawio/shared/single-sfp-port-group-04.svg
var sfpGroup8SVG []byte

//go:embed drawio/shared/single-sfp-port-group-08.svg
var sfpGroup16SVG []byte

//go:embed drawio/shared/single-qsfp-port-group-02.svg
var qsfpGroup2SVG []byte

//go:embed drawio/shared/single-qsfp-port-group-06.svg
var qsfpGroup6SVG []byte

//go:embed drawio/shared/usb-vertical-port.svg
var usbVerticalPortSVG []byte

//go:embed drawio/shared/fan.svg
var fanSVG []byte

//go:embed drawio/shared/PSU.svg
var psuSVG []byte

//go:embed drawio/shared/1u-switch-body.svg
var switchBody1USVG []byte

//go:embed drawio/shared/2u-switch-body.svg
var switchBody2USVG []byte

//go:embed drawio/shared/4u-switch-body.svg
var switchBody4USVG []byte

// Icon is one embedded SVG asset: a draw.io-ready data URI plus the SVG
// own intrinsic width and height, in the same units draw.io places the
// icon at 1:1 scale callers size their mxCell geometry from these,
// not a guessed aspect ratio.
type Icon struct {
	// DataURI is "data:image/svg+xml,<base64>" no ";base64" marker
	// Callers compose it into a full mxCell style string themselves
	// (e.g. "shape=image;...;image=" + DataURI + ";"),
	// since different render contexts need different style flags.
	DataURI       string
	Width, Height float64
}

func newIcon(svg []byte, w, h float64) Icon {
	return Icon{DataURI: "data:image/svg+xml," + base64.StdEncoding.EncodeToString(svg), Width: w, Height: h}
}

// Connector and component icons. Width/Height mirror each SVG's own
// viewBox exactly (checked by assets_test.go).
var (
	RJ45Port        = newIcon(singleRJ45UpSVG, 27.666536, 22.133488)
	SFPPort         = newIcon(singleSFPUpSVG, 84.998245, 60.001972)
	QSFPPort        = newIcon(singleQSFPUpSVG, 145.267, 70.268967)
	USBVerticalPort = newIcon(usbVerticalPortSVG, 11.693983, 23.35417)
	Fan             = newIcon(fanSVG, 309, 209)
	PSU             = newIcon(psuSVG, 594, 209)
	SwitchBody1U    = newIcon(switchBody1USVG, 2964, 274)
	SwitchBody2U    = newIcon(switchBody2USVG, 2964, 544)
	SwitchBody4U    = newIcon(switchBody4USVG, 2968, 1088)
)
