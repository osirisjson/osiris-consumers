// This file tests that subnet and virtual-network address ranges are
// shown exactly as the document records them, in the report tables, the
// workbook and the topology page, and never when it records none.

package azure

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
)

func TestAddressRangesInReport(t *testing.T) {
	doc, g := loadGraph(t, azureFixture)
	m := BuildReportModel(g, doc.Metadata, doc.SHA256())
	got := map[string]string{}
	for _, r := range m.AllResources {
		got[r.Name+" "+r.Type] = r.AddressRange
	}
	for key, want := range map[string]string{
		"LAB-SNET-APP network.subnet": "198.51.100.0/26",
		"LAB-SPOKE-VNET network.vpc":  "198.51.100.0/24",
		"LAB-HUB-VNET network.vpc":    "(absent)", // a cross-subscription stub records none
		"LAB-APP01 compute.vm":        "",         // not a network range type
	} {
		if got[key] != want {
			t.Errorf("%s address range = %q, want %q", key, got[key], want)
		}
	}

	var md bytes.Buffer
	if err := NewReportRenderer(m, fixedTime, "").Render(context.Background(), &md); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "| LAB\\-SNET\\-APP | 198\\.51\\.100\\.0\\/26 |") {
		t.Error("the Subnets table lacks the address range column")
	}
	for _, s := range buildXLSXSheets(m) {
		hasRange := slices.Contains(s.Header, "Address range")
		switch s.Name {
		case "Subnets", "Virtual Networks":
			if !hasRange || s.Header[1] != "Address range" {
				t.Errorf("%s header = %v", s.Name, s.Header)
			}
		default:
			if hasRange {
				t.Errorf("%s has an address range column", s.Name)
			}
		}
	}
}

func TestAddressRangesAbsentInDocumentationExport(t *testing.T) {
	doc, g := loadGraph(t, azureDocFixture)
	for _, r := range BuildReportModel(g, doc.Metadata, doc.SHA256()).AllResources {
		if r.Type == "network.subnet" && r.AddressRange != "(absent)" {
			t.Fatalf("%s address range = %q, want (absent)", r.Name, r.AddressRange)
		}
	}
	d, fg, fm := loadFixture(t, azureDocFixture)
	var out bytes.Buffer
	if err := NewTopologyRenderer(fm, fg, d.Metadata, fixedTime).Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `-range"`) {
		t.Fatal("a range line was drawn for a subnet that records none")
	}
}

func TestAddressRangesOnTopology(t *testing.T) {
	doc, g, m := loadFixture(t, azureFixture)
	var out bytes.Buffer
	if err := NewTopologyRenderer(m, g, doc.Metadata, fixedTime).Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{`value="198.51.100.0/26"`, `LAB-SPOKE-VNET (198.51.100.0/24)`} {
		if !strings.Contains(s, want) {
			t.Errorf("topology lacks %q", want)
		}
	}
}
