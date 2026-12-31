// This file is the .xlsx companion renderer for the Cisco IOS-XE
// report model: one sheet per listed category, each always in full,
// so the workbook is the same shape whichever category made it
// necessary (NeedsXLSXCompanion). The caller decides whether to write
// it. internal/render/xlsx is a standard-library-only writer.
package iosxe

import (
	"context"
	"io"

	"go.osirisjson.org/consumers/internal/render/xlsx"
)

// XLSXRenderer renders a ReportModel as a multi-sheet workbook. The
// zero value is not usable; construct one with NewXLSXRenderer.
type XLSXRenderer struct {
	model ReportModel
}

// NewXLSXRenderer returns a renderer for model.
func NewXLSXRenderer(model ReportModel) *XLSXRenderer {
	return &XLSXRenderer{model: model}
}

// Render writes the workbook to w.
func (r *XLSXRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return xlsx.Write(w, buildXLSXSheets(r.model))
}

// sheet builds one sheet from n rows.
func sheet(name string, header []string, n int, row func(int) []string) xlsx.Sheet {
	s := xlsx.Sheet{Name: name, Header: header}
	for i := range n {
		s.Rows = append(s.Rows, row(i))
	}
	return s
}

func buildXLSXSheets(m ReportModel) []xlsx.Sheet {
	ifc, vl, vrf, sn := m.Interfaces, m.VLANs, m.VRFs, m.Subnets
	nb, pr, sr := m.Neighbours, m.Peers, m.StaticRoutes
	acl, ace, crt, inv, tr, cov := m.ACLs, m.ACLEntries, m.Certificates, m.Inventory, m.Transceivers, m.Coverage
	var cfg [][]string
	for _, s := range m.Configuration {
		for _, r := range s.Rows {
			cfg = append(cfg, []string{s.Title, r.Field, r.Value})
		}
	}
	return []xlsx.Sheet{
		sheet("Interfaces", []string{"Name", "OSIRIS JSON type", "Kind", "Status", "Admin status", "Oper status", "Description",
			"Mode", "Speed (Mbps)", "MTU", "IPv4", "IPv6", "MAC", "VLANs", "Native VLAN", "VRF", "Parent", "Encapsulation", "Transceiver"},
			len(ifc), func(i int) []string {
				x := ifc[i]
				return []string{x.Name, x.Type, x.Kind, x.Status, x.Admin, x.Oper, x.Description, x.Mode, x.SpeedMbps, x.MTU,
					x.IPv4, x.IPv6, x.MAC, x.VLANs, x.NativeVLAN, x.VRF, x.Parent, x.Encapsulation, x.Transceiver}
			}),
		sheet("VLANs", []string{"VLAN ID", "Name", "Status", "Ports"}, len(vl), func(i int) []string {
			x := vl[i]
			return []string{x.ID, x.Name, x.Status, x.Ports}
		}),
		sheet("VRFs", []string{"VRF", "Description", "Route distinguisher", "Import RT", "Export RT", "Interfaces", "Subnets"},
			len(vrf), func(i int) []string {
				x := vrf[i]
				return []string{x.Name, x.Description, x.RouteDistinguisher, x.ImportRT, x.ExportRT, x.Interfaces, x.Subnets}
			}),
		sheet("Subnets", []string{"Subnet", "VRF", "Interfaces"}, len(sn), func(i int) []string {
			x := sn[i]
			return []string{x.CIDR, x.VRF, x.Interfaces}
		}),
		sheet("Neighbours", []string{"Local port", "Remote system", "Remote port", "Platform", "Management address",
			"Discovered via", "Link type", "Media"}, len(nb), func(i int) []string {
			x := nb[i]
			return []string{x.LocalPort, x.RemoteSystem, x.RemotePort, x.Platform, x.ManagementAddr, x.DiscoveredVia, x.LinkType, x.PMD}
		}),
		sheet("Protocol peers", []string{"Protocol", "Remote address", "Remote AS", "Router ID", "State", "VRF",
			"Address families", "Local interface", "Local address", "Area", "Process", "Description"}, len(pr), func(i int) []string {
			x := pr[i]
			return []string{x.Protocol, x.RemoteAddress, x.RemoteASN, x.RouterID, x.State, x.VRF, x.AddressFamilies,
				x.LocalInterface, x.LocalAddress, x.Area, x.ProcessID, x.Description}
		}),
		sheet("Static routes", []string{"VRF", "Prefix", "Next hop", "Interface", "Name", "Metric"}, len(sr), func(i int) []string {
			x := sr[i]
			return []string{x.VRF, x.Prefix, x.NextHop, x.Interface, x.Name, x.Metric}
		}),
		sheet("Access lists", []string{"Name", "Type", "Rules", "Bound to"}, len(acl), func(i int) []string {
			x := acl[i]
			return []string{x.Name, x.Type, x.RuleCount, x.Bindings}
		}),
		sheet("Access list entries", []string{"Access list", "Sequence", "Action", "Protocol", "Source", "Source port",
			"Destination", "Destination port", "Remark", "Flags"}, len(ace), func(i int) []string {
			x := ace[i]
			return []string{x.ACL, x.Sequence, x.Action, x.Protocol, x.Source, x.SourcePort, x.Destination, x.DestPort, x.Remark, x.Flags}
		}),
		sheet("Certificates", []string{"Trustpoint", "Subject", "Issuer", "Serial", "Valid from", "Valid to", "Key", "Usage"},
			len(crt), func(i int) []string {
				x := crt[i]
				return []string{x.Trustpoint, x.Subject, x.Issuer, x.Serial, x.ValidFrom, x.ValidTo, x.KeyType, x.Usage}
			}),
		sheet("Inventory", []string{"Name", "Class", "Description", "Part number", "Serial", "HW version", "Field replaceable"},
			len(inv), func(i int) []string {
				x := inv[i]
				return []string{x.Name, x.Class, x.Description, x.PartNumber, x.Serial, x.HWVersion, x.FRU}
			}),
		sheet("Transceivers", []string{"Port or position", "Part number", "Media", "Serial", "Vendor", "Identifier", "Connector"},
			len(tr), func(i int) []string {
				x := tr[i]
				return []string{x.Port, x.PartNumber, x.PMD, x.Serial, x.Vendor, x.Identifier, x.Connector}
			}),
		sheet("Configuration", []string{"Section", "Field", "Value"}, len(cfg), func(i int) []string { return cfg[i] }),
		sheet("Coverage", []string{"Operation", "Status", "Records"}, len(cov), func(i int) []string {
			x := cov[i]
			return []string{x.Operation, x.Status, x.Count}
		}),
	}
}
