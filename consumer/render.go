// This file bridges the generic capability models to their renderers.
// It keeps the model-then-render ordering explicit (a structured model
// is always built before a byte is written) and computes the artifact
// hash and size as the bytes stream to the caller's writer.

package consumer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"strings"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
	"go.osirisjson.org/consumers/internal/provider/hyperscalers/aws"
	"go.osirisjson.org/consumers/internal/provider/hyperscalers/azure"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/apic"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/catalyst-sd-wan-manager"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/iosxe"
	"go.osirisjson.org/consumers/internal/provider/network/cisco/nxos"
	"go.osirisjson.org/consumers/internal/provider/network/hpe/arubacentral"
	"go.osirisjson.org/consumers/internal/render"
	"go.osirisjson.org/consumers/internal/render/drawio"
	"go.osirisjson.org/consumers/internal/render/markdown"
	"go.osirisjson.org/consumers/internal/render/pdf"
	"go.osirisjson.org/consumers/internal/report"
	"go.osirisjson.org/consumers/internal/topology"
)

// reportPlan is one document's report: the Markdown renderer to use,
// and the optional .xlsx companion a recognized vendor's model decides
// this document needs.
//
// pdfParity reports whether the PDF converts this same Markdown. It is
// true for the generic report, Microsoft Azure and Amazon AWS, whose
// Markdown (with the .xlsx companion above the row threshold) covers
// every resource, connection and group. The Cisco and HPE Aruba Central
// reports do not list connections and groups, so their PDF converts the
// generic, exhaustive Markdown instead until their own parity and
// evidence coverage are verified.
type reportPlan struct {
	needsXLSX   bool
	newMarkdown func(xlsxName string) render.Renderer
	newXLSX     func() render.Renderer
	pdfParity   bool
	// pdfSection, without PDF parity, is a vendor section the PDF shows
	// before the generic report's "Document" section; nil for none.
	pdfSection func() render.Renderer

	// parts lists the document's parts that have their own artifacts;
	// nil when the vendor has none. listParts tells newMarkdown the
	// adapter's file name of each, in the same order.
	parts     func() []reportPart
	listParts func(fileNames []string)
}

// reportPart is one Part's renderers.
type reportPart struct {
	part        Part
	newMarkdown func() render.Renderer
	newXLSX     func() render.Renderer
	newTopology func() (render.Renderer, nxos.PageInfo)
}

// planReport chooses the report for a document.
//
// An OSIRIS JSON document that declares provider.name like
// "hpe.arubacentral" then (arubacentral.Applies), "cisco.apic"
// (apic.Applies), "cisco.nxos" (nxos.Applies), "cisco.iosxe"
// (iosxe.Applies),
// "cisco.catalystsdwanmanager" (catalystsdwanmanager.Applies), "azure"
// (azure.Applies), or "aws" (aws.Applies), all whole-document checks,
// never a first-resource guess, gets that vendor's report instead of
// the generic one. This is auto-detected from the document's own data,
// never a --provider flag or caller option, per "Generic processing is
// the default; there is no provider selector flag". Anything else,
// including a mixed-provider document, stays fully generic.
func planReport(ctx context.Context, doc *document.Document, g *graph.Graph, rep ValidationReport, opts Options, sel *SelectionSummary) (reportPlan, error) {
	switch {
	case arubacentral.Applies(g):
		model := arubacentral.BuildReportModel(g, doc.Metadata, doc.SHA256())
		return reportPlan{
			needsXLSX:   model.NeedsXLSXCompanion(),
			newMarkdown: func(x string) render.Renderer { return arubacentral.NewReportRenderer(model, opts.ArtifactTime, x) },
			newXLSX:     func() render.Renderer { return arubacentral.NewXLSXRenderer(model) },
		}, nil
	case apic.Applies(g):
		return apicPlan(doc, g, opts), nil
	case nxos.Applies(g):
		model := nxos.BuildReportModel(g, doc.Metadata, doc.SHA256())
		return reportPlan{
			needsXLSX:   model.NeedsXLSXCompanion(),
			newMarkdown: func(x string) render.Renderer { return nxos.NewReportRenderer(model, opts.ArtifactTime, x) },
			newXLSX:     func() render.Renderer { return nxos.NewXLSXRenderer(model) },
		}, nil
	case iosxe.Applies(g):
		model := iosxe.BuildReportModel(g, doc.Metadata, doc.SHA256())
		return reportPlan{
			needsXLSX:   model.NeedsXLSXCompanion(),
			newMarkdown: func(x string) render.Renderer { return iosxe.NewReportRenderer(model, opts.ArtifactTime, x) },
			newXLSX:     func() render.Renderer { return iosxe.NewXLSXRenderer(model) },
		}, nil
	case catalystsdwanmanager.Applies(g):
		model := catalystsdwanmanager.BuildReportModel(g, doc.Metadata, doc.SHA256())
		return reportPlan{
			needsXLSX: model.NeedsXLSXCompanion(),
			newMarkdown: func(x string) render.Renderer {
				return catalystsdwanmanager.NewReportRenderer(model, opts.ArtifactTime, x)
			},
			newXLSX: func() render.Renderer { return catalystsdwanmanager.NewXLSXRenderer(model) },
		}, nil
	case azure.Applies(g):
		model := azure.BuildReportModel(g, doc.Metadata, doc.SHA256())
		model.Selection = sel
		return reportPlan{
			// A scoped run always writes its workbook when the caller
			// wants one: it carries the per-resource selection evidence.
			needsXLSX:   model.NeedsXLSXCompanion() || sel != nil,
			newMarkdown: func(x string) render.Renderer { return azure.NewReportRenderer(model, opts.ArtifactTime, x) },
			newXLSX:     func() render.Renderer { return azure.NewXLSXRenderer(model) },
			pdfParity:   true,
		}, nil
	case aws.Applies(g):
		model := aws.BuildReportModel(g, doc.Metadata, doc.SHA256())
		return reportPlan{
			needsXLSX:   model.NeedsXLSXCompanion(),
			newMarkdown: func(x string) render.Renderer { return aws.NewReportRenderer(model, opts.ArtifactTime, x) },
			newXLSX:     func() render.Renderer { return aws.NewXLSXRenderer(model) },
			pdfParity:   true,
		}, nil
	}
	return genericPlan(ctx, doc, g, rep, opts)
}

// apicPlan is the Cisco APIC report: the fabric report, whose workbook
// is always written when the caller wants one, and one part per leaf
// and spine switch.
func apicPlan(doc *document.Document, g *graph.Graph, opts Options) reportPlan {
	model := apic.BuildReportModel(g, doc.Metadata, doc.SHA256())
	var switches []apic.SwitchReport
	var listed []apic.SwitchArtifact
	return reportPlan{
		needsXLSX: true,
		newMarkdown: func(x string) render.Renderer {
			return apic.NewReportRenderer(model, opts.ArtifactTime, x).WithSwitches(listed)
		},
		newXLSX:    func() render.Renderer { return apic.NewXLSXRenderer(model) },
		pdfSection: func() render.Renderer { return apic.NewSwitchListRenderer(model) },
		parts: func() []reportPart {
			switches = apic.BuildSwitchReports(g, doc.Metadata, doc.SHA256())
			out := make([]reportPart, len(switches))
			for i, s := range switches {
				out[i] = reportPart{
					part:        Part{Kind: "switch", Name: s.Node.Name, ID: s.Node.ID},
					newMarkdown: func() render.Renderer { return apic.NewSwitchRenderer(s, opts.ArtifactTime) },
					newXLSX:     func() render.Renderer { return apic.NewSwitchXLSXRenderer(s) },
					newTopology: func() (render.Renderer, nxos.PageInfo) {
						r := apic.NewSwitchTopologyRenderer(s, doc.Metadata, opts.ArtifactTime)
						return r, r.Page()
					},
				}
			}
			return out
		},
		listParts: func(fileNames []string) {
			for i, f := range fileNames {
				s := switches[i]
				listed = append(listed, apic.SwitchArtifact{
					Name: s.Node.Name, Model: s.Node.Model, Illustration: s.Illustration, Files: f,
				})
			}
		},
	}
}

// renderPart renders one part's artifacts into its sinks. n numbers the
// part in progress events, which carry no document content.
func renderPart(ctx context.Context, p reportPart, sinks PartSinks, n, total int, doc *document.Document, opts Options, progress func(Progress)) (PartResult, error) {
	out := PartResult{Part: p.part}
	span := func(kind string) {
		emitRendering(progress, fmt.Sprintf("%s#%d", kind, n), fmt.Sprintf("rendering part %d of %d (%s)", n, total, kind))
	}
	if sinks.Markdown != nil || sinks.PDF != nil {
		span("markdown")
		var md bytes.Buffer
		w := io.Writer(&md)
		if sinks.Markdown != nil {
			w = io.MultiWriter(sinks.Markdown, &md)
		}
		sum, err := renderThrough(ctx, w, p.newMarkdown())
		if err != nil {
			return out, err
		}
		if sinks.Markdown != nil {
			out.Markdown = sum
		}
		if sinks.PDF != nil {
			span("pdf")
			if out.PDF, err = renderMarkdownPDF(ctx, sinks.PDF, md.String(), doc, opts); err != nil {
				return out, err
			}
		}
	}
	var err error
	if sinks.XLSX != nil {
		span("xlsx")
		if out.XLSX, err = renderThrough(ctx, sinks.XLSX, p.newXLSX()); err != nil {
			return out, err
		}
	}
	if sinks.Topology != nil {
		span("topology")
		r, page := p.newTopology()
		if out.Topology, err = renderThrough(ctx, sinks.Topology, r); err != nil {
			return out, err
		}
		out.Topology.PageFormat, out.Topology.PageWidth, out.Topology.PageHeight = page.Format, page.Width, page.Height
	}
	return out, nil
}

// genericPlan is the vendor-neutral report. It has no companion
// workbook concept: its Markdown is the complete inventory.
func genericPlan(ctx context.Context, doc *document.Document, g *graph.Graph, rep ValidationReport, opts Options) (reportPlan, error) {
	model, err := report.Build(ctx, doc, g, rep, report.Options{MaxRows: opts.MaxInventoryRows})
	if err != nil {
		return reportPlan{}, err
	}
	return reportPlan{
		newMarkdown: func(string) render.Renderer { return markdown.NewReportRenderer(model, opts.ArtifactTime) },
		pdfParity:   true,
	}, nil
}

// renderReport renders the report to w as Markdown, or, when
// opts.OutputFormat is "pdf", as the PDF converted from that Markdown.
//
// xlsxW is the optional .xlsx companion sink (Request.XLSXOutput). A
// companion is written only when the plan's own model decides this
// document needs one; xlsxW being non-nil is necessary, not sufficient.
func renderReport(ctx context.Context, w, xlsxW io.Writer, doc *document.Document, g *graph.Graph, rep ValidationReport, opts Options, sel *SelectionSummary) (ArtifactSummary, ArtifactSummary, error) {
	plan, err := planReport(ctx, doc, g, rep, opts, sel)
	if err != nil {
		return ArtifactSummary{}, ArtifactSummary{}, err
	}
	if opts.OutputFormat != "pdf" {
		return renderMarkdown(ctx, w, xlsxW, plan, opts)
	}
	var md bytes.Buffer
	_, xlsxSum, err := renderMarkdown(ctx, &md, xlsxW, plan, opts)
	if err != nil {
		return ArtifactSummary{}, ArtifactSummary{}, err
	}
	pdfSum, err := renderPDF(ctx, w, &md, plan, doc, g, rep, opts, sel)
	return pdfSum, xlsxSum, err
}

// renderMarkdown writes plan's Markdown to w and, when the plan needs
// one and xlsxW is set, its .xlsx companion.
func renderMarkdown(ctx context.Context, w, xlsxW io.Writer, plan reportPlan, opts Options) (ArtifactSummary, ArtifactSummary, error) {
	xlsxName := ""
	if plan.needsXLSX && xlsxW != nil {
		xlsxName = opts.XLSXCompanionName
	}
	sum, err := renderThrough(ctx, w, plan.newMarkdown(xlsxName))
	if err != nil {
		return ArtifactSummary{}, ArtifactSummary{}, err
	}
	if !plan.needsXLSX || xlsxW == nil {
		return sum, ArtifactSummary{}, nil
	}
	xlsxSum, err := renderThrough(ctx, xlsxW, plan.newXLSX())
	if err != nil {
		return ArtifactSummary{}, ArtifactSummary{}, err
	}
	return sum, xlsxSum, nil
}

// renderPDF converts Markdown to PDF on w: md, the plan's own rendered
// Markdown, when the plan has PDF parity, otherwise the generic report
// Markdown rendered here. Any unsupported Markdown construct is kept
// verbatim in the PDF and reported in the summary's Notices.
func renderPDF(ctx context.Context, w io.Writer, md *bytes.Buffer, plan reportPlan, doc *document.Document, g *graph.Graph, rep ValidationReport, opts Options, sel *SelectionSummary) (ArtifactSummary, error) {
	source := md.String()
	if !plan.pdfParity {
		generic, err := genericPlan(ctx, doc, g, rep, opts)
		if err != nil {
			return ArtifactSummary{}, err
		}
		var buf bytes.Buffer
		if _, err := renderThrough(ctx, &buf, generic.newMarkdown("")); err != nil {
			return ArtifactSummary{}, err
		}
		source = buf.String()
		if plan.pdfSection != nil {
			var section bytes.Buffer
			if _, err := renderThrough(ctx, &section, plan.pdfSection()); err != nil {
				return ArtifactSummary{}, err
			}
			const before = "\n## Document\n"
			if head, tail, ok := strings.Cut(source, before); ok {
				source = head + "\n" + section.String() + before[1:] + tail
			} else {
				source += "\n" + section.String()
			}
		}
	}
	subject := "OSIRIS JSON inventory report"
	if sel != nil {
		subject += " (selected resource groups)"
	}
	return renderMarkdownPDFSubject(ctx, w, source, doc, opts, subject)
}

// renderMarkdownPDF converts source, a rendered Markdown report over
// doc, to PDF on w.
func renderMarkdownPDF(ctx context.Context, w io.Writer, source string, doc *document.Document, opts Options) (ArtifactSummary, error) {
	return renderMarkdownPDFSubject(ctx, w, source, doc, opts, "OSIRIS JSON inventory report")
}

// renderMarkdownPDFSubject is renderMarkdownPDF with the PDF's own
// subject line.
func renderMarkdownPDFSubject(ctx context.Context, w io.Writer, source string, doc *document.Document, opts Options, subject string) (ArtifactSummary, error) {
	// Footer right, top to bottom: the OSIRIS JSON Producer and its
	// version, the input document's SHA-256 fingerprint, then (drawn by
	// the PDF engine) the generation time and page number.
	generator := ""
	if gen := doc.Metadata.Generator; gen != nil {
		generator = strings.TrimSpace(gen.Name + " " + gen.Version)
	}
	footerRight := "SHA-256 " + doc.SHA256()
	if generator != "" {
		footerRight = generator + "\n" + footerRight
	}
	r := pdf.NewMarkdownRenderer(source, pdf.MarkdownOptions{
		Subject:      subject,
		CreationDate: opts.ArtifactTime,
		FooterLeft:   pdf.FooterNotice(opts.ArtifactTime),
		FooterRight:  footerRight,
	})
	sum, err := renderThrough(ctx, w, r)
	if err != nil {
		return ArtifactSummary{}, err
	}
	for _, n := range r.Notices {
		sum.Notices = append(sum.Notices, n.String())
	}
	return sum, nil
}

// renderTopology builds the topology model and renders it as draw.io
// XML to w. The generic topology.Build call runs unconditionally,
// whether or not a vendor enrichment ends up choosing the renderer, the
// enrichment invariant (generic node/edge/resource counts identical
// with and without enrichment; see
// TestArubaCentralEnrichmentPreservesGenericCounts,
// TestApicEnrichmentPreservesGenericCounts, and
// TestNxosEnrichmentPreservesGenericCounts) holds because every path
// starts from the exact same model, never a document re-parse or a
// second, enrichment-specific graph pass. As an example the
// internal/provider Cisco Catalyst SD-WAN Manager only dispatches to
// its own confirmed-panel renderer when every router in the document
// resolves to a confirmed model
// (catalystsdwanmanager.ConfirmedTopologyApplies, a stricter check than
// catalystsdwanmanager.Applies); a document with an unconfirmed router
// model falls all the way through to the plain generic renderer below,
// per "generic first, provider optional": no enrichment is not a
// failure mode. Cisco APIC, Cisco NX-OS, and Cisco Catalyst SD-WAN
// Manager's own topology renderers draw their layouts straight from the
// graph rather than the generic topology.Topology model (their layouts
// do not map onto the generic node/edge shape), but they still consume
// the same *graph.Graph the generic model was built from, and never
// mutate it.
func renderTopology(ctx context.Context, w io.Writer, doc *document.Document, g *graph.Graph, opts Options, sel *SelectionSummary) (ArtifactSummary, error) {
	model, err := topology.Build(ctx, doc, g)
	if err != nil {
		return ArtifactSummary{}, err
	}

	if arubacentral.Applies(g) {
		sum, err := renderThrough(ctx, w, arubacentral.NewTopologyRenderer(model, g, doc.Metadata, opts.ArtifactTime))
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := arubacentral.ChooseTopologyPage(model)
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	if apic.Applies(g) {
		sum, err := renderThrough(ctx, w, apic.NewTopologyRenderer(g, doc.Metadata, opts.ArtifactTime))
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := apic.ChooseTopologyPage(g)
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	if nxos.Applies(g) {
		sum, err := renderThrough(ctx, w, nxos.NewTopologyRenderer(g, doc.Metadata, opts.ArtifactTime))
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := nxos.ChooseTopologyPage(g)
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	if iosxe.Applies(g) {
		r := iosxe.NewTopologyRenderer(g, doc.Metadata, opts.ArtifactTime)
		sum, err := renderThrough(ctx, w, r)
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := r.Page()
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	// catalystsdwanmanager.ConfirmedTopologyApplies, not
	// catalystsdwanmanager.Applies: a Catalyst SD-WAN Manager document
	// with an unconfirmed router model falls all the way through to the
	// plain generic renderer below, never a partial confirmed-panel
	// page for some of its routers.
	if catalystsdwanmanager.ConfirmedTopologyApplies(g) {
		sum, err := renderThrough(ctx, w, catalystsdwanmanager.NewTopologyRenderer(g, doc.Metadata, opts.ArtifactTime))
		if err != nil {
			return ArtifactSummary{}, err
		}
		page, _ := catalystsdwanmanager.ChooseTopologyPage(g)
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	// Microsoft Azure (azure.Applies, whole-document):
	// unlike the vendors above, this reuses the exact generic
	// topology.Topology model and its group-forest swimlane layout
	// only each node's style changes, to a draw.io azure2 icon when its
	// ARM native type is recognized (internal/provider/hyperscalers/
	// azure/icons.go). The generic report stays the renderer for an
	// Azure document until the report side of this enrichment lands.
	if azure.Applies(g) {
		r := azure.NewTopologyRenderer(model, g, doc.Metadata, opts.ArtifactTime)
		if sel != nil {
			r = r.WithSelection(sel)
		}
		sum, err := renderThrough(ctx, w, r)
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := azure.ChooseTopologyPage(model, g)
		if sel != nil {
			page = r.Page()
			rc := r.RelationshipCounts()
			sum.Relationships = &RelationshipCounts{Drawn: rc.Drawn, Represented: rc.Represented, NotDrawn: rc.NotDrawn}
		}
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	// Amazon AWS (aws.Applies, whole-document): every resource is drawn
	// inside its own account, region, VPC and subnet.
	if aws.Applies(g) {
		sum, err := renderThrough(ctx, w, aws.NewTopologyRenderer(model, g, doc.Metadata, opts.ArtifactTime))
		if err != nil {
			return ArtifactSummary{}, err
		}
		page := aws.ChooseTopologyPage(model, g, doc.Metadata)
		sum.PageFormat = page.Format
		sum.PageWidth = page.Width
		sum.PageHeight = page.Height
		return sum, nil
	}

	sum, err := renderThrough(ctx, w, drawio.NewTopologyRenderer(model, opts.ArtifactTime))
	if err != nil {
		return ArtifactSummary{}, err
	}
	page := drawio.ChoosePage(model)
	sum.PageFormat = page.Format
	sum.PageWidth = page.Width
	sum.PageHeight = page.Height
	return sum, nil
}

// renderThrough runs r against w while hashing and counting the bytes.
// It returns the artifact summary on success. A renderer write error or
// a cancelled context propagates unchanged; no partial summary is
// returned.
func renderThrough(ctx context.Context, w io.Writer, r render.Renderer) (ArtifactSummary, error) {
	h := sha256.New()
	cw := &countingHasher{w: w, h: h}
	if err := r.Render(ctx, cw); err != nil {
		return ArtifactSummary{}, err
	}
	if cw.err != nil {
		return ArtifactSummary{}, cw.err
	}
	return ArtifactSummary{
		SHA256: hex.EncodeToString(h.Sum(nil)),
		Bytes:  cw.n,
	}, nil
}

// countingHasher forwards writes to w and a hash, recording the byte
// count and the first write error.
type countingHasher struct {
	w   io.Writer
	h   hash.Hash
	n   int64
	err error
}

// Write implements io.Writer.
func (c *countingHasher) Write(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	_, _ = c.h.Write(p[:n])
	if err != nil {
		c.err = err
	}
	return n, err
}
