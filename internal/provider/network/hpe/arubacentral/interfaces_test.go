// Tests for the interface-detail page model: data-driven port
// collection (one cell per reported network.interface, never a
// hardware-catalog count) and the properties display.

package arubacentral

import (
	"strings"
	"testing"
)

const fixture = "osiris/network/hpe/arubacentral/lab_campus/purpose/mxp/golden_audit.json"

func TestBuildInterfacePageGatewayIsDataDriven(t *testing.T) {
	g := build(t, fixture)
	page := BuildInterfacePage(g, "network.gateway")

	if page.ResourceType != "network.gateway" {
		t.Errorf("ResourceType = %q, want network.gateway", page.ResourceType)
	}
	if len(page.Devices) != 1 {
		t.Fatalf("got %d gateway devices, want 1", len(page.Devices))
	}
	dev := page.Devices[0]
	if dev.ResourceID != "hpe.arubacentral::TST0000021" || dev.Name != "LAB-GW21" {
		t.Errorf("device = %s %q, want hpe.arubacentral::TST0000021 LAB-GW21", dev.ResourceID, dev.Name)
	}
	// The document reports exactly 3 ports for this gateway (GE0/0/0,
	// GE0/0/1, and the LAB-CELL0 uplink), not a hardware-model count.
	if len(dev.Ports) != 3 {
		t.Fatalf("got %d ports, want 3 (data-driven from the document)", len(dev.Ports))
	}

	var p0 *Port
	for i := range dev.Ports {
		if dev.Ports[i].ResourceID == "hpe.arubacentral::TST0000021/port/GE0/0/0" {
			p0 = &dev.Ports[i]
		}
	}
	if p0 == nil {
		t.Fatal("port GE0/0/0 not found")
	}
	if p0.Name != "GE0/0/0" {
		t.Errorf("port Name = %q, want %q", p0.Name, "GE0/0/0")
	}
	if p0.Status == "" {
		t.Error("port Status empty, want the document's verbatim status")
	}
	for _, want := range []string{
		`"admin_state": "Up"`,
		`"health": "Good"`,
		`"port_number": "0/0/0"`,
		`"speed": "1 Gbps"`,
	} {
		if !strings.Contains(p0.PropertiesJSON, want) {
			t.Errorf("PropertiesJSON missing %q; got:\n%s", want, p0.PropertiesJSON)
		}
	}
}

func TestBuildInterfacePageSwitchPortVocabularyDiffersFromGateway(t *testing.T) {
	g := build(t, fixture)
	page := BuildInterfacePage(g, "network.switch")

	if len(page.Devices) != 5 {
		t.Fatalf("got %d switch devices, want 5", len(page.Devices))
	}
	var dev *Device
	for i := range page.Devices {
		if page.Devices[i].ResourceID == "hpe.arubacentral::TST0000004" {
			dev = &page.Devices[i]
		}
	}
	if dev == nil {
		t.Fatal("switch TST0000004 not found")
	}
	// Only three ports are modeled as resources for this switch in
	// the fixture, not its full physical port count.
	if len(dev.Ports) != 3 {
		t.Fatalf("got %d ports, want 3 (data-driven from the document)", len(dev.Ports))
	}
	// A switch port's properties use a different vocabulary than a
	// gateway port's ("admin_status" not "admin_state", plus fields a
	// gateway port never carries), the model must not assume a fixed
	// field set.
	for _, want := range []string{
		`"admin_status": "Up"`,
		`"native_vlan": 1`,
		`"speed_mbps": 1000`,
	} {
		if !strings.Contains(dev.Ports[0].PropertiesJSON, want) {
			t.Errorf("switch port PropertiesJSON missing %q; got:\n%s", want, dev.Ports[0].PropertiesJSON)
		}
	}
}

func TestBuildInterfacePageAbsentTypeYieldsNoDevices(t *testing.T) {
	g := build(t, "valid/no-provider.json")
	page := BuildInterfacePage(g, "no.such.type")
	if len(page.Devices) != 0 {
		t.Fatalf("got %d devices for an absent type, want 0", len(page.Devices))
	}
}
