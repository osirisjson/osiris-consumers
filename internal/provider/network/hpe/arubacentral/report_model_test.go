// Tests for the Aruba Central report model: the site header, fleet
// health snapshot, and client connectivity.

package arubacentral

import (
	"encoding/json"
	"strings"
	"testing"
)

// buildReport builds the full report model for rel, fetching the
// graph and the document's metadata/hash the same way a real caller
// would.
func buildReport(t *testing.T, rel string) ReportModel {
	t.Helper()
	g := build(t, rel)
	_, doc := buildModel(t, rel)
	return BuildReportModel(g, doc.Metadata, doc.SHA256())
}

func TestBuildReportModelSite(t *testing.T) {
	site := buildReport(t, fixture).Site

	if !site.Present {
		t.Fatal("Present = false, want true: the fixture has a physical.building site resource")
	}
	if site.Name != "MXP" {
		t.Errorf("Name = %q, want MXP", site.Name)
	}
	if site.Address != "Example" {
		t.Errorf("Address = %q", site.Address)
	}
	if site.City != "MXP" || site.Country != "IT" {
		t.Errorf("City/Country = %q/%q", site.City, site.Country)
	}
	if site.Latitude != "45.5433411" || site.Longitude != "10.2241237" {
		t.Errorf("Latitude/Longitude = %q/%q", site.Latitude, site.Longitude)
	}
	if site.DeviceCount != "9" {
		t.Errorf("DeviceCount = %q, want 9", site.DeviceCount)
	}
	// The fixture's site resource carries no "zipcode" - must disclose
	// (absent), never fabricate one.
	if site.Zipcode != "(absent)" {
		t.Errorf("Zipcode = %q, want (absent)", site.Zipcode)
	}
}

func TestBuildReportModelSiteAbsentWhenNoSuchResource(t *testing.T) {
	site := buildReport(t, "valid/no-provider.json").Site
	if site.Present {
		t.Error("Present = true for a document with no physical.building site resource")
	}
}

func TestBuildReportModelFleetCoversEveryVisibleType(t *testing.T) {
	fleet := buildReport(t, fixture).Fleet

	byName := map[string]DeviceHealth{}
	for _, d := range fleet {
		byName[d.Name] = d
	}
	if len(fleet) != 8 {
		t.Fatalf("got %d fleet entries, want 8 (1 gateway + 5 switches + 2 APs)", len(fleet))
	}

	gw, ok := byName["LAB-GW21"]
	if !ok {
		t.Fatal("gateway LAB-GW21 missing from fleet")
	}
	if gw.Type != "network.gateway" {
		t.Errorf("Type = %q, want network.gateway", gw.Type)
	}
	// provider.model, not provider.type (which holds "GATEWAY").
	if gw.Model != "TEST-9004" {
		t.Errorf("Model = %q, want TEST-9004", gw.Model)
	}
	if gw.FirmwareVersion != "10.6.0.0" {
		t.Errorf("FirmwareVersion = %q, want 10.6.0.0", gw.FirmwareVersion)
	}
	if gw.CPUPercent == "(absent)" || gw.MemPercent == "(absent)" {
		t.Errorf("CPUPercent/MemPercent unexpectedly absent: %q/%q", gw.CPUPercent, gw.MemPercent)
	}
	// The rest of the resource's own "provider" block, not just the
	// health-dashboard fields.
	if gw.NativeID != "TST0000021" {
		t.Errorf("NativeID = %q, want TST0000021", gw.NativeID)
	}
	if gw.ProviderSite != "MXP" {
		t.Errorf("ProviderSite = %q, want MXP", gw.ProviderSite)
	}
	if gw.ProviderSource != "aruba-new-central-api" {
		t.Errorf("ProviderSource = %q, want aruba-new-central-api", gw.ProviderSource)
	}
	// This fixture's devices carry no description, tags, extensions,
	// or unrecognized fields - must disclose that, not omit the rows.
	if gw.Description != "(absent)" {
		t.Errorf("Description = %q, want (absent)", gw.Description)
	}
	if gw.Tags != "(absent)" {
		t.Errorf("Tags = %q, want (absent)", gw.Tags)
	}
	if len(gw.ExtensionKeys) != 0 {
		t.Errorf("ExtensionKeys = %v, want none", gw.ExtensionKeys)
	}
	if len(gw.ExtraKeys) != 0 {
		t.Errorf("ExtraKeys = %v, want none", gw.ExtraKeys)
	}
	sw := byName["LAB-SW01"]
	if sw.TempC != "41.5" {
		t.Errorf("switch TempC = %q, want 41.5 (system_temperature_celsius)", sw.TempC)
	}
}

func TestBuildReportModelClientsResolveConnectedDevice(t *testing.T) {
	clients := buildReport(t, fixture).Clients

	if len(clients) == 0 {
		t.Fatal("got 0 clients, want at least the fixture's known ones")
	}
	byMAC := map[string]ClientInfo{}
	for _, c := range clients {
		byMAC[c.MAC] = c
	}
	// A wired client whose connection targets a switch port: the port
	// resolves to its owning switch.
	wired, ok := byMAC["00:00:5e:00:53:c2"]
	if !ok {
		t.Fatal("client 00:00:5e:00:53:c2 not found")
	}
	if wired.ConnectedToName != "LAB-SW01" {
		t.Errorf("ConnectedToName = %q, want LAB-SW01 (owner of port 1/1/2)", wired.ConnectedToName)
	}
	if wired.Port != "1/1/2" {
		t.Errorf("Port = %q, want 1/1/2", wired.Port)
	}
	// A wireless client whose connection targets the access point.
	wireless, ok := byMAC["00:00:5e:00:53:c1"]
	if !ok {
		t.Fatal("client 00:00:5e:00:53:c1 not found")
	}
	if wireless.ConnectedToName != "LAB-AP11" {
		t.Errorf("ConnectedToName = %q, want LAB-AP11", wireless.ConnectedToName)
	}
	if wireless.OS != "TestOS" {
		t.Errorf("OS = %q, want TestOS", wireless.OS)
	}
}

func TestBuildReportModelClientsEmptyWhenNoneObserved(t *testing.T) {
	clients := buildReport(t, "valid/no-provider.json").Clients
	if len(clients) != 0 {
		t.Errorf("got %d clients, want 0", len(clients))
	}
}

func TestBuildReportModelFleetUptimeIsComputedNotRawSeconds(t *testing.T) {
	fleet := buildReport(t, fixture).Fleet
	var gw DeviceHealth
	for _, d := range fleet {
		if d.Name == "LAB-SW01" {
			gw = d
		}
	}
	if gw.UptimeSeconds != "1d 0h 0m 0s" {
		t.Errorf("UptimeSeconds = %q, want 1d 0h 0m 0s (from the raw 86400 seconds)", gw.UptimeSeconds)
	}
}

func TestBuildReportModelPropertiesUseHumanLabels(t *testing.T) {
	fleet := buildReport(t, fixture).Fleet
	var gw DeviceHealth
	for _, d := range fleet {
		if d.Name == "LAB-SW01" {
			gw = d
		}
	}
	byKey := map[string]PropertyRow{}
	for _, row := range gw.Properties {
		byKey[row.Key] = row
	}
	for key, wantLabel := range map[string]string{
		"cpu_utilization_pct":    "CPU Percentage utilization",
		"mac_address":            "MAC Address",
		"memory_utilization_pct": "RAM Percentage utilization",
		"site_id":                "Site ID",
		"uptime_seconds":         "Uptime",
	} {
		row, ok := byKey[key]
		if !ok {
			t.Errorf("property %q not found", key)
			continue
		}
		if row.Label != wantLabel {
			t.Errorf("Label for %q = %q, want %q", key, row.Label, wantLabel)
		}
	}
	// uptime_seconds inside the generic Properties dump must show the
	// same computed duration as the DeviceHealth.UptimeSeconds field,
	// not the raw seconds count, twice differently.
	if byKey["uptime_seconds"].Value != "1d 0h 0m 0s" {
		t.Errorf("uptime_seconds property Value = %q, want 1d 0h 0m 0s", byKey["uptime_seconds"].Value)
	}
	// An unrecognized key (not in the explicit dictionary) still gets
	// a humanized label, not the raw snake_case key.
	if row, ok := byKey["device_function"]; ok && row.Label != "Device function" {
		t.Errorf(`Label for "device_function" = %q, want "Device function" (generic humanization)`, row.Label)
	}
	// "ip_address" is a sibling of the explicitly-listed "ipv4" this
	// fixture's gateway happens to use instead, the acronym-aware
	// fallback must still capitalize IP as an acronym, not "Ip".
	if row, ok := byKey["ip_address"]; ok && row.Label != "IP address" {
		t.Errorf(`Label for "ip_address" = %q, want "IP address"`, row.Label)
	}
	if row, ok := byKey["mac_range"]; ok && row.Label != "MAC range" {
		t.Errorf(`Label for "mac_range" = %q, want "MAC range"`, row.Label)
	}
}

func TestFormatUptimeSecondsDropsLeadingZeroUnits(t *testing.T) {
	cases := []struct {
		seconds float64
		want    string
	}{
		{43, "43s"},
		{143, "2m 23s"},
		{3661, "1h 1m 1s"},
		{90000, "1d 1h 0m 0s"},
	}
	for _, tc := range cases {
		raw, _ := json.Marshal(tc.seconds)
		got, ok := formatUptimeSeconds(raw)
		if !ok {
			t.Errorf("formatUptimeSeconds(%v) ok = false", tc.seconds)
			continue
		}
		if got != tc.want {
			t.Errorf("formatUptimeSeconds(%v) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

func TestPropertyRowsFlattensNestedObjects(t *testing.T) {
	// The exact shape a real production document reported: a
	// "hardware" property whose value is itself an object, which used
	// to render as one unreadable, fully-escaped JSON blob.
	raw := json.RawMessage(`{
		"hardware": {
			"cpu_health": "Good",
			"fans_health": "Good",
			"fans_total_count": 4,
			"fans_up_count": 4,
			"memory_health": "Good",
			"power_supplies_health": "Good",
			"power_supplies_total_count": 2,
			"power_supplies_up_count": 2,
			"temperature_health": "Good"
		}
	}`)
	rows := propertyRows(raw)

	byKey := map[string]PropertyRow{}
	for _, row := range rows {
		byKey[row.Key] = row
		if strings.ContainsAny(row.Value, "{}") {
			t.Errorf("row %q value %q still looks like a raw JSON object, not flattened", row.Key, row.Value)
		}
	}
	if len(rows) != 9 {
		t.Fatalf("got %d rows, want 9 (one per leaf field of the nested object)", len(rows))
	}
	cpu, ok := byKey["hardware.cpu_health"]
	if !ok {
		t.Fatal(`row "hardware.cpu_health" not found`)
	}
	if cpu.Label != "Hardware - CPU health" {
		t.Errorf("Label = %q, want %q", cpu.Label, "Hardware - CPU health")
	}
	if cpu.Value != "Good" {
		t.Errorf("Value = %q, want Good", cpu.Value)
	}
	count, ok := byKey["hardware.fans_total_count"]
	if !ok || count.Value != "4" {
		t.Errorf("hardware.fans_total_count = %+v, want Value 4", count)
	}
}

func TestNeedsXLSXCompanionFalseUnderThreshold(t *testing.T) {
	m := buildReport(t, fixture) // 8 fleet devices, 2 clients in the reference fixture.
	if m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = true, want false for the small reference fixture")
	}
}

func TestNeedsXLSXCompanionTrueWhenFleetExceedsThreshold(t *testing.T) {
	m := ReportModel{Fleet: make([]DeviceHealth, acXLSXRowThreshold+1)}
	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true when Fleet alone exceeds the threshold")
	}
}

func TestNeedsXLSXCompanionTrueWhenClientsExceedsThreshold(t *testing.T) {
	m := ReportModel{Clients: make([]ClientInfo, acXLSXRowThreshold+1)}
	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true when Clients alone exceeds the threshold")
	}
}

func TestNeedsXLSXCompanionTrueWhenInterfacesExceedsThreshold(t *testing.T) {
	m := ReportModel{Interfaces: make([]InterfaceInfo, acXLSXRowThreshold+1)}
	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true when Interfaces alone exceeds the threshold")
	}
}

func TestNeedsXLSXCompanionTrueWhenBSSIDsExceedsThreshold(t *testing.T) {
	m := ReportModel{BSSIDs: make([]BSSIDInfo, acXLSXRowThreshold+1)}
	if !m.NeedsXLSXCompanion() {
		t.Error("NeedsXLSXCompanion() = false, want true when BSSIDs alone exceeds the threshold")
	}
}

// TestBuildInterfacesResolvesDeviceNameAndFields confirms an
// InterfaceInfo row resolves its owning device's display name via the
// device's "contains" connection and carries the port's own reported
// fields verbatim, from either the switch or the gateway vocabulary.
func TestBuildInterfacesResolvesDeviceNameAndFields(t *testing.T) {
	ifaces := buildReport(t, fixture).Interfaces
	find := func(device, port string) InterfaceInfo {
		t.Helper()
		for _, p := range ifaces {
			if p.Device == device && p.Port == port {
				return p
			}
		}
		t.Fatalf("port %s on %s not found", port, device)
		return InterfaceInfo{}
	}
	gw := find("LAB-GW21", "GE0/0/0")
	if gw.AdminStatus != "Up" || gw.OperStatus != "Up" {
		t.Errorf("gateway port admin/oper = %q/%q, want Up/Up (admin_state/oper_state)", gw.AdminStatus, gw.OperStatus)
	}
	if gw.SpeedMbps != "1 Gbps" {
		t.Errorf("gateway port speed = %q, want 1 Gbps", gw.SpeedMbps)
	}
	if gw.VLANs != "VLAN 10" {
		t.Errorf("gateway port VLANs = %q, want VLAN 10 (network.vlan group member)", gw.VLANs)
	}
	sw := find("LAB-SW01", "1/1/1")
	if sw.SpeedMbps != "1000" || sw.MTU != "1500" {
		t.Errorf("switch port speed/MTU = %q/%q, want 1000/1500", sw.SpeedMbps, sw.MTU)
	}
	// A stack member's port in a LAG group.
	member := find("LAB-SW01-2", "2/1/1")
	if member.LAG != "lag1" {
		t.Errorf("LAG = %q, want lag1 (osiris.hpe.arubacentral.lag group member)", member.LAG)
	}
	// The gateway's cellular uplink is owned through "contains" too.
	find("LAB-GW21", "LAB-CELL0")
}

// TestBuildBSSIDsResolveTheirAccessPoint confirms a BSSID resolves to
// the access point through the radio that contains it.
func TestBuildBSSIDsResolveTheirAccessPoint(t *testing.T) {
	bssids := buildReport(t, fixture).BSSIDs
	if len(bssids) != 1 {
		t.Fatalf("got %d BSSIDs, want 1", len(bssids))
	}
	b := bssids[0]
	if b.Device != "LAB-AP11" || b.WLANName != "LAB-WLAN" || b.RadioNumber != "1" || b.ClientCount != "2" {
		t.Errorf("BSSID = %+v, want LAB-AP11 / LAB-WLAN / radio 1 / 2 clients", b)
	}
}

// TestBuildBSSIDsResolvesDeviceNameAndFields confirms a BSSIDInfo row
// resolves the same way, with RadioNumber/ClientCount disclosed as
// "(absent)" when the document did not report them for that BSSID.
func TestBuildBSSIDsAbsentWhenNoneObserved(t *testing.T) {
	bssids := buildReport(t, "valid/no-provider.json").BSSIDs
	if len(bssids) != 0 {
		t.Errorf("got %d BSSIDs, want 0 for a document with no bssid resources", len(bssids))
	}
}

func TestJoinVLANListJoinsAndFallsBack(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{`["11", "100", "250-252"]`, "11, 100, 250-252"},
		{`[""]`, "(absent)"},
		{`[]`, "(absent)"},
		{``, "(absent)"},
		{`"all"`, "all"},
	}
	for _, tc := range cases {
		got := joinVLANList(json.RawMessage(tc.raw))
		if got != tc.want {
			t.Errorf("joinVLANList(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
