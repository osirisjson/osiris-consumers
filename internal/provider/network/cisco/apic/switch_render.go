// This file renders one SwitchReport as Markdown and as an .xlsx
// workbook. The Markdown is always complete: the workbook holds the
// same tables for sorting and filtering, never rows of its own.
package apic

import (
	"context"
	"io"
	"strings"
	"time"

	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/markdown"
	"go.osirisjson.org/consumers/internal/render/xlsx"
)

// SwitchRenderer renders a SwitchReport as Markdown.
// The zero value is not usable; construct one with NewSwitchRenderer.
type SwitchRenderer struct {
	report   SwitchReport
	artifact time.Time
}

// NewSwitchRenderer returns a renderer for s. The zero artifactTime
// omits the "Report generated" row.
func NewSwitchRenderer(s SwitchReport, artifactTime time.Time) *SwitchRenderer {
	return &SwitchRenderer{report: s, artifact: artifactTime.UTC()}
}

// Render writes the Markdown report to w.
func (r *SwitchRenderer) Render(ctx context.Context, w io.Writer) error {
	cw := render.NewCheckedWriter(w)
	p := &apicMDPrinter{w: cw}
	s := r.report
	p.linef("# OSIRIS JSON Cisco ACI switch report for %s", markdown.Text(s.Node.Name))
	p.blank()
	sectionSignature(p, ReportModel{Signature: s.Signature}, r.artifact)

	toc := []string{"Switch summary"}
	for _, t := range s.tables() {
		toc = append(toc, t.Title)
	}
	p.raw(markdown.TableOfContentsSection(append(toc, "Out of scope for this report")))

	p.line("## Switch summary")
	p.blank()
	p.line("| Field | Value |")
	p.line("| --- | --- |")
	n := s.Node
	for _, f := range [][2]string{
		{"Fabric domain", s.Fabric}, {"Name", n.Name}, {"Role", s.Role}, {"Pod", podLabel(n.Pod)}, {"Node ID", s.NodeID},
		{"Model", n.Model}, {"Serial", n.Serial}, {"Firmware", n.Firmware}, {"OOB mgmt", n.OobMgmtAddr},
		{"In-band mgmt", n.InbMgmtAddr}, {"State", n.SystemState}, {"Uptime", n.Uptime}, {"Native ID", n.NativeID},
		{"Topology illustration", s.Illustration},
	} {
		p.linef("| %s | %s |", f[0], markdown.TableCell(f[1]))
	}
	p.blank()

	for _, t := range s.tables() {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.linef("## %s", t.Title)
		p.blank()
		p.table(t)
	}

	p.line("## Out of scope for this report")
	p.blank()
	p.line("This report shows one switch of the fabric as the document records it: its ports, links and the policy " +
		"attached to them. An unused port may not be listed: the OSIRIS JSON Producer keeps it at audit purpose only. A port a " +
		"link names but the document does not list on its own is drawn with an unknown status. Fabric-wide policy is in the " +
		"fabric report. Values are a point-in-time snapshot, not live telemetry.")
	p.blank()
	return cw.Err()
}

// table writes t in full.
func (p *apicMDPrinter) table(t Table) {
	if len(t.Rows) == 0 {
		p.line("None in this document.")
		p.blank()
		return
	}
	p.line("| " + strings.Join(t.Header, " | ") + " |")
	p.line("|" + strings.Repeat(" --- |", len(t.Header)))
	for _, row := range t.Rows {
		cells := make([]string, len(row))
		for i, c := range row {
			cells[i] = markdown.TableCell(c)
		}
		p.line("| " + strings.Join(cells, " | ") + " |")
	}
	p.blank()
}

// SwitchXLSXRenderer renders a SwitchReport as a workbook, one sheet
// per table. The zero value is not usable; construct one with
// NewSwitchXLSXRenderer.
type SwitchXLSXRenderer struct{ report SwitchReport }

// NewSwitchXLSXRenderer returns a workbook renderer for s.
func NewSwitchXLSXRenderer(s SwitchReport) *SwitchXLSXRenderer { return &SwitchXLSXRenderer{report: s} }

// Render writes the workbook to w.
func (r *SwitchXLSXRenderer) Render(ctx context.Context, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var sheets []xlsx.Sheet
	for _, t := range r.report.tables() {
		sheets = append(sheets, xlsx.Sheet{Name: t.Title, Header: t.Header, Rows: t.Rows})
	}
	return xlsx.Write(w, sheets)
}
