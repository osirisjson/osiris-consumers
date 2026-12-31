// This file is the deterministic Markdown renderer for the Cisco
// Catalyst SD-WAN Manager report model: a Signature table, one router
// summary per edge router this snapshot describes, its SD-WAN
// controllers, an interface census, and the site groups the fleet
// belongs to. Every dynamic string is escaped through
// internal/render/markdown's destination-aware helpers; the only
// variable input is the injected artifact time.
package catalystsdwanmanager

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/markdown"
)

// sdwanReportTOC is every H2 heading this renderer writes, in
// emission order (see markdown.TableOfContent's doc comment).
// Signature has no heading of its own and so is not listed here.
var sdwanReportTOC = []string{
	"Routers",
	"Controllers",
	"Ports",
	"Sites",
	"Out of scope for this report",
}

const sdwanReportTitle = "OSIRIS JSON Cisco Catalyst SD-WAN Manager report"

// ReportRenderer renders a ReportModel as Markdown.
// The zero value is not usable; construct one with NewReportRenderer.
type ReportRenderer struct {
	model        ReportModel
	artifact     time.Time
	xlsxFileName string
}

// NewReportRenderer returns a renderer for model. artifactTime is this
// render's own generation time, distinct from the document's own
// metadata.timestamp (which appears in the Signature section
// regardless); the zero time omits the "Report generated" row.
// xlsxFileName is the .xlsx companion's own file name (not a path),
// named literally in the invite note wherever NeedsXLSXCompanion is
// true; pass "" when the caller has no companion file name yet (e.g. a
// test), and the note falls back to a generic phrase instead.
func NewReportRenderer(model ReportModel, artifactTime time.Time, xlsxFileName string) *ReportRenderer {
	return &ReportRenderer{model: model, artifact: artifactTime.UTC(), xlsxFileName: xlsxFileName}
}

// Render writes the Markdown report to w.
func (r *ReportRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &sdwanMDPrinter{w: cw, xlsxFileName: r.xlsxFileName}

	p.linef("# %s", sdwanReportTitle)
	p.blank()

	if err := ctx.Err(); err != nil {
		return err
	}
	sectionSignature(p, r.model, r.artifact)

	p.raw(markdown.TableOfContentsSection(sdwanReportTOC))

	for _, section := range []func(*sdwanMDPrinter, ReportModel, time.Time){
		sectionRouters,
		sectionControllers,
		sectionPorts,
		sectionSites,
		sectionOutOfScope,
	} {
		if err := ctx.Err(); err != nil {
			return err
		}
		section(p, r.model, r.artifact)
	}

	return cw.Err()
}

// sectionSignature is the document's own provenance, as a table.
func sectionSignature(p *sdwanMDPrinter, m ReportModel, artifact time.Time) {
	s := m.Signature
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	p.linef("| Document fingerprint (SHA-256) | `%s` |", hexOnlySHA(s.InputSHA256))
	if !artifact.IsZero() {
		p.linef("| Report generated | %s |", artifact.Format(time.RFC3339))
	}
	p.linef("| Snapshot timestamp | %s |", markdown.TableCell(s.Timestamp))
	p.linef("| OSIRIS JSON Producer | %s |", markdown.TableCell(s.GeneratorName))
	p.linef("| OSIRIS JSON Producer version | %s |", markdown.TableCell(s.GeneratorVersion))
	p.linef("| OSIRIS JSON Producer URL | %s |", generatorURLCell(s.GeneratorURL))
	p.linef("| Scope name | %s |", markdown.TableCell(s.ScopeName))
	p.linef("| Scope description | %s |", markdown.TableCell(s.ScopeDescription))
	p.linef("| Scope purpose | %s |", markdown.TableCell(s.ScopePurpose))
	p.linef("| Scope providers | %s |", joinOrAbsentCell(s.ScopeProviders))
	p.linef("| Scope sites | %s |", joinOrAbsentCell(s.ScopeSites))
	p.linef("| Scope clusters | %s |", joinOrAbsentCell(s.ScopeClusters))
	extra := "(none)"
	if len(s.ExtraMetadataKeys) > 0 {
		extra = joinOrAbsentCell(s.ExtraMetadataKeys)
	}
	p.linef("| Additional metadata fields | %s |", extra)
	p.blank()
}

func generatorURLCell(url string) string {
	if url == "" {
		return "(absent)"
	}
	return markdown.Link(url, url)
}

func joinOrAbsentCell(vals []string) string {
	if len(vals) == 0 {
		return "(absent)"
	}
	out := vals[0]
	for _, v := range vals[1:] {
		out += ", " + v
	}
	return markdown.TableCell(out)
}

// hexOnlySHA mirrors internal/render/markdown's own hexOnly: a
// malformed hash can never inject Markdown through the header.
func hexOnlySHA(s string) string {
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

// xlsxInviteNote returns the line inviting the reader to the .xlsx
// companion for what, or "" when m does not need one
// (NeedsXLSXCompanion). Names p.xlsxFileName literally when the caller
// supplied one; falls back to a generic phrase when it did not.
func xlsxInviteNote(p *sdwanMDPrinter, m ReportModel, what string) string {
	if !m.NeedsXLSXCompanion() {
		return ""
	}
	file := "the accompanying spreadsheet (same file name, `.xlsx` extension)"
	if p.xlsxFileName != "" {
		safe := strings.ReplaceAll(p.xlsxFileName, "`", "")
		file = "`" + safe + "`"
	}
	return "The complete " + what + " is also available in " + file + " for easier sorting and filtering."
}

// sectionRouters lists every network.router this document describes
// individually a Catalyst SD-WAN Manager document's own router count
// stays bounded by real site fleet size.
func sectionRouters(p *sdwanMDPrinter, m ReportModel, _ time.Time) {
	p.line("## Routers")
	p.blank()
	if len(m.Routers) == 0 {
		p.line("No `network.router` resources in this document.")
		p.blank()
		return
	}
	if note := xlsxInviteNote(p, m, "router list"); note != "" {
		p.line(note)
		p.blank()
	}
	p.line("| Name | Site | Site role | Model | Chassis number | Serial | System IP | Software version | Status | State | Health | Connected manager |")
	p.line("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
	for _, r := range m.Routers {
		p.linef("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |",
			markdown.TableCell(r.Name), markdown.TableCell(r.Site), markdown.TableCell(r.SiteRole),
			markdown.TableCell(r.Model), markdown.TableCell(r.ChassisNumber), markdown.TableCell(r.Serial),
			markdown.TableCell(r.SystemIP), markdown.TableCell(r.SoftwareVersion),
			markdown.TableCell(r.Status), markdown.TableCell(r.State), markdown.TableCell(r.Health),
			joinOrAbsentCell(r.ConnectedManager))
	}
	p.blank()
}

// sectionControllers lists every osiris.cisco.controller this document
// describes, the SD-WAN manager, controllers and validators, with the
// OSIRIS JSON Producer's own provider.type telling them apart.
func sectionControllers(p *sdwanMDPrinter, m ReportModel, _ time.Time) {
	p.line("## Controllers")
	p.blank()
	if len(m.Controllers) == 0 {
		p.line("No `osiris.cisco.controller` resources in this document.")
		p.blank()
		return
	}
	if note := xlsxInviteNote(p, m, "controller list"); note != "" {
		p.line(note)
		p.blank()
	}
	p.line("| Name | Provider type | Site | Site role | Model | Serial | System IP | Software version | Status | State | Health |")
	p.line("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
	for _, c := range m.Controllers {
		p.linef("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |",
			markdown.TableCell(c.Name), markdown.TableCell(c.ProviderType), markdown.TableCell(c.Site),
			markdown.TableCell(c.SiteRole), markdown.TableCell(c.Model), markdown.TableCell(c.Serial),
			markdown.TableCell(c.SystemIP), markdown.TableCell(c.SoftwareVersion),
			markdown.TableCell(c.Status), markdown.TableCell(c.State), markdown.TableCell(c.Health))
	}
	p.blank()
}

// sectionPorts lists every interface individually (each row naming
// its own owning device) when the document carries a manageable number
// of them; above sdwanXLSXRowThreshold it collapses to an aggregate-
// only shape, with the full per-port table moved to the .xlsx
// companion.
func sectionPorts(p *sdwanMDPrinter, m ReportModel, _ time.Time) {
	p.line("## Ports")
	p.blank()
	pt := m.Ports
	if pt.Total == 0 {
		p.line("No `network.router.port` or `network.interface` resources in this document.")
		p.blank()
		return
	}
	p.linef("%d port(s) observed in this snapshot, across %d router(s) and %d controller(s).",
		pt.Total, len(m.Routers), len(m.Controllers))
	p.blank()
	if pt.Total > sdwanXLSXRowThreshold {
		if note := xlsxInviteNote(p, m, "port list"); note != "" {
			p.line(note)
			p.blank()
		}
		if len(pt.ByStatus) > 0 {
			p.line("By status:")
			p.blank()
			p.line("| Status | Count |")
			p.line("| --- | --: |")
			for _, kv := range pt.ByStatus {
				p.linef("| %s | %d |", markdown.TableCell(kv.Key), kv.Count)
			}
			p.blank()
		}
		if len(pt.ByAdminStatus) > 0 {
			p.line("By admin status:")
			p.blank()
			p.line("| Admin status | Count |")
			p.line("| --- | --: |")
			for _, kv := range pt.ByAdminStatus {
				p.linef("| %s | %d |", markdown.TableCell(kv.Key), kv.Count)
			}
			p.blank()
		}
		return
	}
	p.line("| Device | Name | Site role | Status | Admin status | Oper status | Speed (Mbps) | MTU | MAC address | VPN ID | Public IP | Private IP | Color | NAT type |")
	p.line("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
	for _, port := range pt.Rows {
		p.linef("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |",
			markdown.TableCell(port.DeviceName), markdown.TableCell(port.Name),
			markdown.TableCell(port.SiteRole), markdown.TableCell(port.Status),
			markdown.TableCell(port.AdminStatus), markdown.TableCell(port.OperStatus), markdown.TableCell(port.SpeedMbps),
			markdown.TableCell(port.MTU), markdown.TableCell(port.MACAddress), markdown.TableCell(port.VPNID),
			markdown.TableCell(port.PublicIP), joinOrAbsentCell(port.PrivateIP),
			markdown.TableCell(port.Color), markdown.TableCell(port.NATType))
	}
	p.blank()
}

func sectionSites(p *sdwanMDPrinter, m ReportModel, _ time.Time) {
	p.line("## Sites")
	p.blank()
	if len(m.Sites) == 0 {
		p.line("No groups in this document.")
		p.blank()
		return
	}
	p.line("| Name | Type | Latitude | Longitude | Members |")
	p.line("| --- | --- | --- | --- | --: |")
	for _, s := range m.Sites {
		p.linef("| %s | %s | %s | %s | %d |",
			markdown.TableCell(s.Name), markdown.TableCell(s.Type), markdown.TableCell(s.Latitude),
			markdown.TableCell(s.Longitude), s.Members)
	}
	p.blank()
}

// ciscoSDWANDocsURL is this OSIRIS JSON Producer's own OSIRIS JSON
// documentation page.
const ciscoSDWANDocsURL = "https://docs.osirisjson.org/osiris-producers/network/cisco"

// sectionOutOfScope explains what this curated report does not show,
// and why.
func sectionOutOfScope(p *sdwanMDPrinter, m ReportModel, _ time.Time) {
	p.line("## Out of scope for this report")
	p.blank()
	p.line("This report curates every router and SD-WAN controller this document describes and their own interface " +
		"census, plus the site groups they belong to. A device whose site role is \"neighbor\" belongs to another " +
		"site: this snapshot references it but does not inventory it. Above a certain size, the port census moves to aggregate counts only in " +
		"this Markdown file.")
	p.blank()
	if m.NeedsXLSXCompanion() {
		p.line("This document's inventory is large enough that the complete per-item lists live in the " +
			"accompanying .xlsx spreadsheet instead (see the invite notes in the sections above), not in this " +
			"Markdown file.")
	} else {
		p.line("This document's inventory stayed small enough that no .xlsx companion was needed for this " +
			"snapshot; a larger inventory would carry one, with the complete per-item lists moved there instead " +
			"of this Markdown file.")
	}
	p.blank()
	p.line("Either way, the generic OSIRIS JSON inventory (the format-neutral path of OSIRIS JSON Consumers) represents " +
		"every resource, connection, and group with no semantic loss, for anything neither this report nor its " +
		"spreadsheet covers. In particular, this report does not yet curate SD-WAN overlay state (tunnel health, " +
		"OMP peerings, control connections, or policy) beyond what an interface's own properties and " +
		"extensions carry the generic inventory still represents any such resource this OSIRIS JSON Producer emits, this " +
		"curated report simply has not been extended to summarize it yet.")
	p.blank()
	p.line("This is a point-in-time snapshot, not live or historical telemetry: OSIRIS JSON describes topology " +
		"and inventory state, not a monitoring feed.")
	p.blank()
	p.line("Coverage may grow in a future release of the OSIRIS JSON Producer for Cisco Catalyst SD-WAN Manager, see " +
		markdown.Link(ciscoSDWANDocsURL, ciscoSDWANDocsURL) + " for what it currently emits.")
	p.blank()
}

// printer
type sdwanMDPrinter struct {
	w            *render.CheckedWriter
	xlsxFileName string
}

func (p *sdwanMDPrinter) line(s string) { _, _ = p.w.WriteString(s + "\n") }
func (p *sdwanMDPrinter) blank()        { _, _ = p.w.WriteString("\n") }
func (p *sdwanMDPrinter) raw(s string)  { _, _ = p.w.WriteString(s) }
func (p *sdwanMDPrinter) linef(format string, a ...any) {
	_, _ = p.w.WriteString(fmt.Sprintf(format, a...) + "\n")
}
