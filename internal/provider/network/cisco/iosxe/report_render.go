// This file is the deterministic Markdown renderer for the Cisco
// IOS-XE report model: a Signature table, the device summary, then one
// section per category (interfaces, VLANs, VRFs and subnets, neighbors,
// protocol peers, static routes, access lists, certificates, hardware
// inventory, the device's recorded configuration, and discovery
// coverage). A category above xlsxRowThreshold rows moves to the .xlsx
// companion, with its count kept here. Every dynamic string is escaped
// through internal/render/markdown; the only variable input is the
// injected artifact time.
package iosxe

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/markdown"
)

// reportTOC is every H2 heading the renderer writes, in order.
var reportTOC = []string{
	"Device summary",
	"Interfaces",
	"VLANs",
	"VRFs and subnets",
	"Discovered neighbours",
	"Protocol peers",
	"Static routes",
	"Access lists",
	"Certificates",
	"Hardware inventory",
	"Recorded configuration",
	"Discovery coverage",
	"Out of scope for this report",
}

// ReportRenderer renders a ReportModel as Markdown. The zero value is
// not usable; construct one with NewReportRenderer.
type ReportRenderer struct {
	model        ReportModel
	artifact     time.Time
	xlsxFileName string
}

// NewReportRenderer returns a renderer for model. The zero
// artifactTime omits the "Report generated" row. xlsxFileName is the
// companion workbook's file name for the invite notes, "" for a
// generic phrase.
func NewReportRenderer(model ReportModel, artifactTime time.Time, xlsxFileName string) *ReportRenderer {
	return &ReportRenderer{model: model, artifact: artifactTime.UTC(), xlsxFileName: xlsxFileName}
}

// reportTitle names the device when the document does.
func reportTitle(d DeviceInfo) string {
	const base = "OSIRIS JSON Cisco IOS-XE device report"
	if d.Name == "" || d.Name == absent {
		return base
	}
	return base + " for " + markdown.Text(d.Name)
}

// Render writes the Markdown report to w.
func (r *ReportRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &mdPrinter{w: cw, model: r.model, xlsxFileName: r.xlsxFileName}
	m := r.model

	p.linef("# %s", reportTitle(m.Device))
	p.blank()
	sectionSignature(p, m.Signature, r.artifact)
	p.raw(markdown.TableOfContentsSection(reportTOC))

	for _, section := range []func(*mdPrinter){
		sectionDevice,
		sectionInterfaces,
		sectionVLANs,
		sectionVRFs,
		sectionNeighbours,
		sectionPeers,
		sectionStaticRoutes,
		sectionACLs,
		sectionCertificates,
		sectionInventory,
		sectionConfiguration,
		sectionCoverage,
		sectionOutOfScope,
	} {
		if err := ctx.Err(); err != nil {
			return err
		}
		section(p)
	}
	return cw.Err()
}

func sectionSignature(p *mdPrinter, s SignatureInfo, artifact time.Time) {
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	p.linef("| Document fingerprint (SHA-256) | `%s` |", hexOnly(s.InputSHA256))
	if !artifact.IsZero() {
		p.linef("| Report generated | %s |", artifact.Format(time.RFC3339))
	}
	p.linef("| Snapshot timestamp | %s |", cell(s.Timestamp))
	p.linef("| OSIRIS JSON Producer | %s |", cell(s.GeneratorName))
	p.linef("| OSIRIS JSON Producer version | %s |", cell(s.GeneratorVersion))
	p.linef("| OSIRIS JSON Producer URL | %s |", urlCell(s.GeneratorURL))
	p.linef("| Scope name | %s |", cell(s.ScopeName))
	p.linef("| Scope description | %s |", cell(s.ScopeDescription))
	p.linef("| Scope purpose | %s |", cell(s.ScopePurpose))
	p.linef("| Scope providers | %s |", cell(orAbsent(strings.Join(s.ScopeProviders, ", "))))
	extra := "(none)"
	if len(s.ExtraMetadataKeys) > 0 {
		extra = cell(strings.Join(s.ExtraMetadataKeys, ", "))
	}
	p.linef("| Additional metadata fields | %s |", extra)
	p.blank()
}

func sectionDevice(p *mdPrinter) {
	p.line("## Device summary")
	p.blank()
	d := p.model.Device
	if !d.Present {
		p.line("No `network.router` or `network.switch` resource of `cisco.iosxe` in this document.")
		p.blank()
		return
	}
	rows := [][2]string{
		{"Name", d.Name},
		{"Device class", d.Class},
		{"Model", d.Model},
		{"Manufacturer", d.Manufacturer},
		{"Serial number", d.Serial},
		{"Software version", d.Version},
		{"Management IP", d.ManagementIP},
		{"Status", d.Status},
		{"Boot images", d.BootImages},
	}
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	for _, r := range rows {
		v := cell(r[1])
		if r[0] == "Device class" {
			v = cell(d.Class) + " (`" + strings.ReplaceAll(d.Type, "`", "") + "`)"
		}
		p.linef("| %s | %s |", r[0], v)
	}
	if d.StackMembers > 1 {
		p.linef("| Stack members (inventory chassis rows) | %d |", d.StackMembers)
	}
	p.blank()
}

func sectionInterfaces(p *mdPrinter) {
	rows := p.model.Interfaces
	if !p.intro("Interfaces", len(rows), "interface(s)", "port or interface resources", "interface list") {
		return
	}
	p.table([]string{"Name", "Kind", "Status", "Admin / oper", "Description", "Mode", "Speed (Mbps)", "MTU", "IPv4", "IPv6", "VLANs", "VRF", "Transceiver"},
		len(rows), func(i int) []string {
			x := rows[i]
			name := x.Name
			if x.Parent != absent {
				name += " (on " + x.Parent + ")"
			}
			return []string{name, x.Kind, x.Status, x.Admin + " / " + x.Oper, x.Description, x.Mode, x.SpeedMbps,
				x.MTU, x.IPv4, x.IPv6, x.VLANs, x.VRF, x.Transceiver}
		})
}

func sectionVLANs(p *mdPrinter) {
	rows := p.model.VLANs
	if !p.intro("VLANs", len(rows), "VLAN(s)", "`network.vlan` resources", "VLAN list") {
		return
	}
	p.table([]string{"VLAN ID", "Name", "Status", "Ports"}, len(rows), func(i int) []string {
		x := rows[i]
		return []string{x.ID, x.Name, x.Status, x.Ports}
	})
}

func sectionVRFs(p *mdPrinter) {
	p.line("## VRFs and subnets")
	p.blank()
	vrfs, subnets := p.model.VRFs, p.model.Subnets
	if len(vrfs) == 0 {
		p.line("No `network.vrf` groups in this document.")
		p.blank()
	} else {
		p.linef("%d VRF(s):", len(vrfs))
		p.blank()
		p.table([]string{"VRF", "Description", "Route distinguisher", "Import RT", "Export RT", "Interfaces", "Subnets"},
			len(vrfs), func(i int) []string {
				x := vrfs[i]
				return []string{x.Name, x.Description, x.RouteDistinguisher, x.ImportRT, x.ExportRT, x.Interfaces, x.Subnets}
			})
	}
	switch {
	case len(subnets) == 0:
		p.line("No `network.subnet` resources in this document.")
		p.blank()
	case len(subnets) > xlsxRowThreshold:
		p.linef("%d subnet(s). %s", len(subnets), p.invite("subnet list"))
		p.blank()
	default:
		p.linef("%d subnet(s); the VRF column shows the subnet's own recorded VRF.", len(subnets))
		p.blank()
		p.table([]string{"Subnet", "VRF", "Interfaces"}, len(subnets), func(i int) []string {
			x := subnets[i]
			return []string{x.CIDR, x.VRF, x.Interfaces}
		})
	}
}

func sectionNeighbours(p *mdPrinter) {
	rows := p.model.Neighbours
	if !p.intro("Discovered neighbours", len(rows), "CDP/LLDP neighbour(s)", "CDP/LLDP-discovered neighbours", "neighbour list") {
		return
	}
	p.table([]string{"Local port", "Remote system", "Remote port", "Platform", "Management address", "Discovered via", "Link"},
		len(rows), func(i int) []string {
			x := rows[i]
			link := x.LinkType
			if x.PMD != absent {
				link += " (" + x.PMD + ")"
			}
			return []string{x.LocalPort, x.RemoteSystem, x.RemotePort, x.Platform, x.ManagementAddr, x.DiscoveredVia, link}
		})
}

func sectionPeers(p *mdPrinter) {
	rows := p.model.Peers
	if !p.intro("Protocol peers", len(rows), "BGP/OSPF session(s)", "BGP or OSPF peers", "peer list") {
		return
	}
	p.line("A protocol peer is the remote end of a routing session; it says nothing about a physical link.")
	p.blank()
	p.table([]string{"Protocol", "Remote address", "Remote AS", "Router ID", "State", "VRF", "Address families", "Local interface", "Local address", "Area", "Process", "Description"},
		len(rows), func(i int) []string {
			x := rows[i]
			return []string{x.Protocol, x.RemoteAddress, x.RemoteASN, x.RouterID, x.State, x.VRF, x.AddressFamilies,
				x.LocalInterface, x.LocalAddress, x.Area, x.ProcessID, x.Description}
		})
}

func sectionStaticRoutes(p *mdPrinter) {
	rows := p.model.StaticRoutes
	if !p.intro("Static routes", len(rows), "static route(s)", "static routes recorded in the device extension", "static route list") {
		return
	}
	p.table([]string{"VRF", "Prefix", "Next hop", "Interface", "Name", "Metric"}, len(rows), func(i int) []string {
		x := rows[i]
		return []string{x.VRF, x.Prefix, x.NextHop, x.Interface, x.Name, x.Metric}
	})
}

func sectionACLs(p *mdPrinter) {
	acls, entries := p.model.ACLs, p.model.ACLEntries
	if !p.intro("Access lists", len(acls), "access list(s)", "`osiris.cisco.acl` resources", "access list") {
		return
	}
	p.line("\"Bound to\" lists the bindings recorded on the list itself; a list referenced elsewhere (an SNMP " +
		"community, NTP access group, or VTY access class) shows that reference under Recorded configuration.")
	p.blank()
	p.table([]string{"Name", "Type", "Rules", "Bound to"}, len(acls), func(i int) []string {
		x := acls[i]
		return []string{x.Name, x.Type, x.RuleCount, x.Bindings}
	})
	if len(entries) == 0 {
		return
	}
	if len(entries) > xlsxRowThreshold {
		p.linef("%d access list entries. %s", len(entries), p.invite("access list entry list"))
		p.blank()
		return
	}
	p.line("Entries:")
	p.blank()
	p.table([]string{"Access list", "Seq", "Action", "Protocol", "Source", "Source port", "Destination", "Destination port", "Remark", "Flags"},
		len(entries), func(i int) []string {
			x := entries[i]
			return []string{x.ACL, x.Sequence, x.Action, x.Protocol, x.Source, x.SourcePort, x.Destination, x.DestPort, x.Remark, x.Flags}
		})
}

func sectionCertificates(p *mdPrinter) {
	rows := p.model.Certificates
	if !p.intro("Certificates", len(rows), "certificate(s)", "`network.security.certificate` resources", "certificate list") {
		return
	}
	p.line("Validity dates are shown as recorded; this report does not judge them against the snapshot time.")
	p.blank()
	p.table([]string{"Trustpoint", "Subject", "Issuer", "Serial", "Valid from", "Valid to", "Key", "Usage"}, len(rows), func(i int) []string {
		x := rows[i]
		return []string{x.Trustpoint, x.Subject, x.Issuer, x.Serial, x.ValidFrom, x.ValidTo, x.KeyType, x.Usage}
	})
}

func sectionInventory(p *mdPrinter) {
	inv, tr := p.model.Inventory, p.model.Transceivers
	if !p.intro("Hardware inventory", len(inv), "inventory entry(ies)", "hardware inventory in the device extension", "inventory") {
		return
	}
	p.table([]string{"Name", "Class", "Description", "Part number", "Serial", "HW version", "Field replaceable"}, len(inv), func(i int) []string {
		x := inv[i]
		return []string{x.Name, x.Class, x.Description, x.PartNumber, x.Serial, x.HWVersion, x.FRU}
	})
	if len(tr) == 0 {
		p.line("No transceivers recorded.")
		p.blank()
		return
	}
	if len(tr) > xlsxRowThreshold {
		p.linef("%d transceiver(s). %s", len(tr), p.invite("transceiver list"))
		p.blank()
		return
	}
	p.linef("%d transceiver(s); a position name instead of a port means no reported port has that position.", len(tr))
	p.blank()
	p.table([]string{"Port or position", "Part number", "Media", "Serial", "Vendor", "Identifier", "Connector"}, len(tr), func(i int) []string {
		x := tr[i]
		return []string{x.Port, x.PartNumber, x.PMD, x.Serial, x.Vendor, x.Identifier, x.Connector}
	})
}

// sectionConfiguration lists every other member of the device
// extension: the configuration posture the OSIRIS JSON Producer records
// at the audit purpose (AAA, management services, DNS, SNMP, logging,
// NTP, crypto, ...). Each is shown in full, field by field, as
// recorded.
func sectionConfiguration(p *mdPrinter) {
	p.line("## Recorded configuration")
	p.blank()
	cs := p.model.Configuration
	if len(cs) == 0 {
		p.line("The device extension records no configuration beyond the sections above. " +
			"The OSIRIS JSON Producer records the security and management configuration at the audit purpose only.")
		p.blank()
		return
	}
	p.line("Each subsection is one member of the device's `osiris.cisco` extension, field by field as the " +
		"document records it. It describes configuration, not compliance: nothing here is judged.")
	p.blank()
	for _, s := range cs {
		p.linef("### %s", markdown.Text(s.Title))
		p.blank()
		p.table([]string{"Field", "Value"}, len(s.Rows), func(i int) []string {
			return []string{s.Rows[i].Field, s.Rows[i].Value}
		})
	}
}

func sectionCoverage(p *mdPrinter) {
	rows := p.model.Coverage
	if !p.intro("Discovery coverage", len(rows), "discovery operation(s)", "discovery coverage in the device extension", "coverage list") {
		return
	}
	p.line("An `empty` operation answered with no instances; it is not a failure.")
	p.blank()
	p.table([]string{"Operation", "Status", "Records"}, len(rows), func(i int) []string {
		x := rows[i]
		return []string{x.Operation, x.Status, x.Count}
	})
}

func sectionOutOfScope(p *mdPrinter) {
	p.line("## Out of scope for this report")
	p.blank()
	p.line("This report curates one Cisco IOS-XE device: its interfaces, VLANs, VRFs and subnets, CDP/LLDP " +
		"neighbours, BGP/OSPF peers, static routes, access lists, certificates, hardware inventory and recorded " +
		"configuration. A category larger than " + fmt.Sprint(xlsxRowThreshold) + " rows keeps only its count here " +
		"and is listed in full in the .xlsx companion.")
	p.blank()
	p.line("The generic OSIRIS JSON inventory represents every resource, connection, and group with no semantic " +
		"loss, for anything neither this report nor its spreadsheet covers.")
	p.blank()
	p.line("This is a point-in-time snapshot, not live or historical telemetry: OSIRIS JSON describes topology " +
		"and inventory state, not a monitoring feed.")
	p.blank()
	if u := p.model.Signature.GeneratorURL; u != "" {
		p.line("Coverage may grow in a future release of the OSIRIS JSON Producer for Cisco IOS-XE - see " +
			markdown.Link(u, u) + " for what it currently emits.")
		p.blank()
	}
}

// --- printer ---------------------------------------------------------

type mdPrinter struct {
	w            *render.CheckedWriter
	model        ReportModel
	xlsxFileName string
}

func (p *mdPrinter) line(s string)                 { _, _ = p.w.WriteString(s + "\n") }
func (p *mdPrinter) blank()                        { _, _ = p.w.WriteString("\n") }
func (p *mdPrinter) raw(s string)                  { _, _ = p.w.WriteString(s) }
func (p *mdPrinter) linef(format string, a ...any) { p.line(fmt.Sprintf(format, a...)) }

// intro writes a section heading and its count line, and reports
// whether the caller should write the table: false when there are no
// rows (said explicitly) or too many (moved to the workbook).
func (p *mdPrinter) intro(title string, n int, noun, none, what string) bool {
	p.linef("## %s", title)
	p.blank()
	switch {
	case n == 0:
		p.linef("No %s in this document.", none)
		p.blank()
		return false
	case n > xlsxRowThreshold:
		p.linef("%d %s observed in this snapshot. %s", n, noun, p.invite(what))
		p.blank()
		return false
	}
	p.linef("%d %s observed in this snapshot.", n, noun)
	p.blank()
	return true
}

// invite points the reader at the companion workbook.
func (p *mdPrinter) invite(what string) string {
	file := "the accompanying spreadsheet (same file name, `.xlsx` extension)"
	if p.xlsxFileName != "" {
		file = "`" + strings.ReplaceAll(p.xlsxFileName, "`", "") + "`"
	}
	return "The complete " + what + " is in " + file + "."
}

// table writes a Markdown table with header and n rows from row.
func (p *mdPrinter) table(header []string, n int, row func(int) []string) {
	p.line("| " + strings.Join(header, " | ") + " |")
	p.line(strings.Repeat("| --- ", len(header)) + "|")
	for i := range n {
		cells := row(i)
		for j, c := range cells {
			cells[j] = cell(c)
		}
		p.line("| " + strings.Join(cells, " | ") + " |")
	}
	p.blank()
}

func cell(s string) string { return markdown.TableCell(s) }

func urlCell(u string) string {
	if u == "" {
		return absent
	}
	return markdown.Link(u, u)
}

// hexOnly keeps a malformed hash from injecting Markdown.
func hexOnly(s string) string {
	if s == "" {
		return "(unknown)"
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "(unknown)"
		}
	}
	return s
}
