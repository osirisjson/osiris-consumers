// This file tests the FrontVLANs grouping (panel_vlans.go): ports with
// exactly the same VLAN badges share one container, whatever order the
// document declared them in, and each container's title packs its
// ports into ranges.
package nxos

import (
	"reflect"
	"testing"
)

// testAnchor resolves every Ethernet1/N port, upper row for odd N.
func testAnchor(port string) (fx, fy float64, ok bool) {
	n, ok := ethernetPortNumber(port)
	if !ok {
		return 0, 0, false
	}
	fy = 0.25
	if n%2 == 0 {
		fy = 0.75
	}
	return float64(n) / 100, fy, true
}

func TestBuildVLANContainersGroupsIdenticalSets(t *testing.T) {
	b := func(port, label string) panelVLANBadge { return panelVLANBadge{LocalPort: port, Label: label} }
	badges := []panelVLANBadge{
		b("Ethernet1/1", "<b>vlan/10</b>"), b("Ethernet1/1", "<b>vlan/20</b>"),
		b("Ethernet1/2", "<b>vlan/20</b>"), b("Ethernet1/2", "<b>vlan/10</b>"), // same set, other order
		b("Ethernet1/10", "<b>vlan/10</b>"), b("Ethernet1/10", "<b>vlan/20</b>"),
		b("Ethernet1/3", "<b>vlan/10</b>"), // a subset is a different set
		b("Ethernet1/4", "<b>vlan/10</b><div>via port-channel1</div>"), b("Ethernet1/4", "<b>vlan/20</b><div>via port-channel1</div>"),
		b("loopback0", "<b>vlan/10</b>"), // no anchor: never placed
	}
	got := buildVLANContainers(badges, testAnchor)
	var ports [][]string
	for _, c := range got {
		ports = append(ports, c.Ports)
	}
	want := [][]string{{"Ethernet1/1", "Ethernet1/2", "Ethernet1/10"}, {"Ethernet1/3"}, {"Ethernet1/4"}}
	if !reflect.DeepEqual(ports, want) {
		t.Fatalf("container ports = %v, want %v", ports, want)
	}
	if l := got[0].Badges; len(l) != 2 || l[0].Label != "<b>vlan/10</b>" || l[1].Label != "<b>vlan/20</b>" {
		t.Errorf("shared badges = %+v, want vlan/10 then vlan/20", l)
	}
	if got[0].Title() != "Ethernet1/1-2, Ethernet1/10 (3 ports)" {
		t.Errorf("title = %q", got[0].Title())
	}
	if got[1].Title() != "Ethernet1/3" {
		t.Errorf("single-port title = %q, want the bare port name", got[1].Title())
	}
}

func TestVLANBadgesSortNumerically(t *testing.T) {
	set := []panelVLANBadge{{Label: "<b>vlan/100</b>"}, {Label: "<b>vlan/20</b>"}, {Label: "<b>vlan/3</b>"}}
	badges := []panelVLANBadge{}
	for _, s := range set {
		badges = append(badges, panelVLANBadge{LocalPort: "Ethernet1/1", Label: s.Label})
	}
	c := buildVLANContainers(badges, testAnchor)[0]
	var labels []string
	for _, b := range c.Badges {
		labels = append(labels, b.Label)
	}
	if want := []string{"<b>vlan/3</b>", "<b>vlan/20</b>", "<b>vlan/100</b>"}; !reflect.DeepEqual(labels, want) {
		t.Errorf("badge order = %v, want %v", labels, want)
	}
}

func TestPanelVLANContainerTitle(t *testing.T) {
	tests := []struct {
		ports []string
		want  string
	}{
		{[]string{"Ethernet1/7"}, "Ethernet1/7"},
		{[]string{"Ethernet1/1", "Ethernet1/2", "Ethernet1/3"}, "Ethernet1/1-3 (3 ports)"},
		{[]string{"Ethernet1/1", "Ethernet1/3", "Ethernet1/4"}, "Ethernet1/1, Ethernet1/3-4 (3 ports)"},
		{[]string{"Ethernet1/9", "mgmt0"}, "Ethernet1/9, mgmt0 (2 ports)"},
	}
	for _, tt := range tests {
		if got := (&panelVLANContainer{Ports: tt.ports}).Title(); got != tt.want {
			t.Errorf("Title(%v) = %q, want %q", tt.ports, got, tt.want)
		}
	}
}
