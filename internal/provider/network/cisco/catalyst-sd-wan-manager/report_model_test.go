// This file tests the Cisco Catalyst SD-WAN Manager report model.

package catalystsdwanmanager

import (
	"path/filepath"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
)

// TestBuildReportModelCounts pins every golden document's own census;
// both purposes of one site describe the same graph.
func TestBuildReportModelCounts(t *testing.T) {
	want := map[string][4]int{ // routers, controllers, ports, site members
		"branch": {2, 1, 5, 5},
		"mxp":    {2, 1, 2, 3},
		"office": {2, 1, 3, 3},
		"lab":    {0, 3, 14, 17},
	}
	for _, rel := range allFixtures {
		t.Run(rel, func(t *testing.T) {
			doc, g := loadFixture(t, rel)
			m := BuildReportModel(g, doc.Metadata, doc.SHA256())
			key := "lab"
			if !strings.HasPrefix(rel, "lab_sdwan/") {
				key, _, _ = strings.Cut(filepath.Base(rel), "_")
			}
			if len(m.Sites) != 1 {
				t.Fatalf("len(Sites) = %d, want 1", len(m.Sites))
			}
			got := [4]int{len(m.Routers), len(m.Controllers), m.Ports.Total, m.Sites[0].Members}
			if got != want[key] {
				t.Errorf("routers/controllers/ports/members = %v, want %v", got, want[key])
			}
			if len(m.Ports.Rows) != m.Ports.Total {
				t.Errorf("len(Ports.Rows) = %d, want %d", len(m.Ports.Rows), m.Ports.Total)
			}
			// Nothing the document carries is left out of the report model.
			if n := len(m.Routers) + len(m.Controllers) + m.Ports.Total; n != len(g.ResourceIDs) {
				t.Errorf("the model covers %d resources, the document has %d", n, len(g.ResourceIDs))
			}
			if m.NeedsXLSXCompanion() {
				t.Error("NeedsXLSXCompanion() = true, want false")
			}
		})
	}
}

// TestBuildReportModelDecodesTheProducerNamespace reads every field the
// model takes from the OSIRIS JSON Producer's extension namespace and
// renamed properties: a wrong key would silently read "(absent)".
func TestBuildReportModelDecodesTheProducerNamespace(t *testing.T) {
	m := BuildReportModel(fixture(t), document.Metadata{}, "deadbeef")

	local, neighbor := m.Routers[0], m.Routers[1]
	if local.Name != "LAB-RTR01" || neighbor.Name != "LAB-RTR02" {
		t.Fatalf("routers = %q, %q", local.Name, neighbor.Name)
	}
	for _, tc := range []struct{ field, got, want string }{
		{"SystemIP", local.SystemIP, "192.0.2.11"},
		{"Health", local.Health, "green"},
		{"StateDescription", local.StateDescription, "All daemons up"},
		{"ChassisNumber", local.ChassisNumber, "C8000V-TST0000011"},
		{"CertificateValidity", local.CertificateValidity, "Valid"},
		{"SiteID", local.SiteID, "100"},
		{"UpSince", local.UpSince, "2026-11-01T08:00:00Z"},
		{"LastUpdate", local.LastUpdate, "2026-11-13T12:00:00Z"},
		{"ConnectedManager", strings.Join(local.ConnectedManager, ","), "192.0.2.2"},
		{"Site", local.Site, "BRANCH-00"},
		{"SiteRole", local.SiteRole, "(absent)"},
		{"Model", local.Model, "vedge-C8000V"},
		{"neighbor Site", neighbor.Site, "OFFICE-00"}, // provider.site: never a group member here
		{"neighbor SiteRole", neighbor.SiteRole, "neighbor"},
		{"neighbor Model", neighbor.Model, "(absent)"},
		{"controller ProviderType", m.Controllers[0].ProviderType, "vsmart"},
		{"controller Site", m.Controllers[0].Site, "MXP"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.field, tc.got, tc.want)
		}
	}

	p := m.Ports.Rows[0]
	for _, tc := range []struct{ field, got, want string }{
		{"Name", p.Name, "GigabitEthernet1"},
		{"DeviceName", p.DeviceName, "LAB-RTR01"},
		{"VPNID", p.VPNID, "0"},
		{"PublicIP", p.PublicIP, "203.0.113.11"},
		{"Color", p.Color, "biz-internet"},
		{"NATType", p.NATType, "A"},
		{"MTU", p.MTU, "1500"},
		{"SpeedMbps", p.SpeedMbps, "1000"},
	} {
		if tc.got != tc.want {
			t.Errorf("port %s = %q, want %q", tc.field, tc.got, tc.want)
		}
	}
	last := m.Ports.Rows[len(m.Ports.Rows)-1]
	if last.DeviceName != "LAB-RTR02" || last.SiteRole != "neighbor" {
		t.Errorf("neighbor port = %+v, want LAB-RTR02's own", last)
	}
	if s := m.Sites[0]; s.Name != "BRANCH-00" || s.Type != "logical.site" || s.Latitude != "45.5433411" {
		t.Errorf("site = %+v", s)
	}
}

// TestDocumentationPurposeOmitsAuditFields: what the OSIRIS JSON
// Producer withholds at documentation purpose reads "(absent)", never a
// stale value.
func TestDocumentationPurposeOmitsAuditFields(t *testing.T) {
	_, g := loadFixture(t, "lab_cross_site/purpose/branch_00_golden_documentation.json")
	m := BuildReportModel(g, document.Metadata{}, "deadbeef")
	r, p := m.Routers[0], m.Ports.Rows[0]
	for field, got := range map[string]string{
		"Serial": r.Serial, "SystemIP": r.SystemIP, "UpSince": r.UpSince,
		"PublicIP": p.PublicIP, "MACAddress": p.MACAddress, "Latitude": m.Sites[0].Latitude,
	} {
		if got != "(absent)" {
			t.Errorf("%s = %q, want (absent)", field, got)
		}
	}
}

func TestBuildReportModelPortStatusBreakdown(t *testing.T) {
	_, g := loadFixture(t, labFixture)
	m := BuildReportModel(g, document.Metadata{}, "deadbeef")
	sum := 0
	for _, kv := range m.Ports.ByStatus {
		sum += kv.Count
	}
	if sum != 14 {
		t.Errorf("ByStatus covers %d interfaces, want 14: %v", sum, m.Ports.ByStatus)
	}
	owners := map[string]int{}
	for _, p := range m.Ports.Rows {
		owners[p.DeviceName]++
	}
	if owners["LAB-MANAGER01"] != 6 || owners["LAB-CONTROLLER01"] != 5 || owners["LAB-VALIDATOR01"] != 3 {
		t.Errorf("interfaces per controller = %v, want 6, 5 and 3", owners)
	}
}

func TestInt64OrAbsent(t *testing.T) {
	if got := int64OrAbsent(nil); got != "(absent)" {
		t.Errorf("int64OrAbsent(nil) = %q, want (absent)", got)
	}
	var zero int64
	if got := int64OrAbsent(&zero); got != "0" {
		t.Errorf("int64OrAbsent(&0) = %q, want \"0\" (a real zero must not read as absent)", got)
	}
}

func TestStringOrAbsentAndLabelOr(t *testing.T) {
	if got := stringOrAbsent(""); got != "(absent)" {
		t.Errorf("stringOrAbsent(\"\") = %q, want (absent)", got)
	}
	if got := stringOrAbsent("x"); got != "x" {
		t.Errorf("stringOrAbsent(x) = %q, want x", got)
	}
	if got := labelOr("", "id-1"); got != "id-1" {
		t.Errorf("labelOr(\"\", id-1) = %q, want id-1", got)
	}
	if got := labelOr("name", "id-1"); got != "name" {
		t.Errorf("labelOr(name, id-1) = %q, want name", got)
	}
}
