// This file is the entry point another provider package uses to draw
// one Nexus switch with this package's panel pages: the Cisco APIC
// package, whose document describes every leaf and spine of an ACI
// fabric, all of them Nexus 9000 hardware. The caller reads its own
// document and passes plain values; the illustration lookup, the
// generated layout and the pages are the same ones an NX-OS document
// gets.
package nxos

import (
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/document"
)

// A Device is one switch to draw. Every text is shown as given, except
// that HTML metacharacters are neutralized; an empty one is shown as
// "(absent)" or left out.
type Device struct {
	ID, Name        string
	Model           string // chassis text.
	ProductID       string // exact confirmed-illustration key, e.g. "N9K-C93180YC-FX".
	Serial, Version string
	ManagementIP    string
	Ports           []DevicePort
	Links           []DeviceLink
	Badges          []DeviceBadge
	// Product names the OSIRIS JSON Producer in the footer, e.g. "Cisco
	// APIC".
	Product string
}

// A DevicePort is one front data port ("Ethernet1/N" or "eth1/N") or
// mgmt0. Status is the observed resource status.
type DevicePort struct {
	Name, Status, Mode string
	SpeedMbps          string
}

// A DeviceLink is one physical link: the local port and the remote end
// as it should read.
type DeviceLink struct {
	Remote, LocalPort, DiscoveredVia string
}

// A DeviceBadge is one membership shown next to a port on the VLAN
// page. Via names the port-channel it arrived through, if any.
type DeviceBadge struct {
	Port, Label, Detail, Via string
}

// NewDeviceRenderer returns a renderer of d's panel pages.
func NewDeviceRenderer(d Device, md document.Metadata, artifactTime time.Time) *TopologyRenderer {
	r := &TopologyRenderer{
		switchInfo: switchTopoInfo{
			ID: d.ID, Name: htmlText(stringOrAbsent(d.Name)), Model: htmlText(stringOrAbsent(d.Model)),
			ManagementIP: htmlText(stringOrAbsent(d.ManagementIP)), ChassisProductID: d.ProductID,
			Serial: htmlText(stringOrAbsent(d.Serial)), SoftwareVersion: htmlText(stringOrAbsent(d.Version)),
			present: true,
		},
		metadata: md, scope: decodeNXOSScope(md.Scope), artifact: artifactTime.UTC(), product: d.Product,
	}
	for _, p := range d.Ports {
		r.panelPorts = append(r.panelPorts, panelPort{
			LocalPort: htmlText(p.Name), Status: p.Status, PortMode: htmlText(p.Mode),
			NativeVLAN: stringOrAbsent(""), AccessVLAN: stringOrAbsent(""), SpeedMbps: stringOrAbsent(p.SpeedMbps),
		})
	}
	ports := panelPortsByName(r.panelPorts)
	for _, l := range d.Links {
		local, remote := htmlText(stringOrAbsent(l.LocalPort)), htmlText(l.Remote)
		r.neighbours = append(r.neighbours, topoNeighbour{Label: remote, LocalPort: local})
		r.panelNeighbours = append(r.panelNeighbours, panelNeighbour{
			Label: remote, LocalPort: local, DiscoveredVia: htmlText(stringOrAbsent(l.DiscoveredVia)), Port: ports[local],
		})
	}
	for _, b := range d.Badges {
		label := "<b>" + htmlText(b.Label) + "</b>"
		detail := b.Detail
		if b.Via != "" {
			detail += " via " + b.Via
		}
		if detail != "" {
			label += "<div>" + htmlText(detail) + "</div>"
		}
		r.panelVLANBadges = append(r.panelVLANBadges, panelVLANBadge{LocalPort: htmlText(b.Port), Label: label})
	}
	return r
}

// Page returns the page the renderer's first diagram uses.
func (r *TopologyRenderer) Page() PageInfo {
	if set, ok, err := r.panelSet(); err == nil && ok {
		return chooseConfirmedPanelPage(r.panelNeighbours, anchorFunc(set.front, set.frontKey))
	}
	w, h := r.contentExtent()
	return chooseNXOSPage(w, h+nxosFooterGap+nxosFooterH+nxosFooterMargin)
}

// Illustration says which illustration a Device gets.
type Illustration int

const (
	IllustrationNone      Illustration = iota // no front data port to draw.
	IllustrationGenerated                     // generated front and rear.
	IllustrationFront                         // confirmed front, generated rear.
	IllustrationFrontRear                     // confirmed front and rear.
)

// Illustration returns the illustration r draws.
func (r *TopologyRenderer) Illustration() (Illustration, error) {
	set, ok, err := r.panelSet()
	switch {
	case err != nil || !ok:
		return IllustrationNone, err
	case set.labelPrefix != "":
		return IllustrationGenerated, nil
	case set.rearLabelPrefix != "":
		return IllustrationFront, nil
	}
	return IllustrationFrontRear, nil
}

// htmlText neutralizes the HTML metacharacters of a document string
// used in an html=1 label.
func htmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
