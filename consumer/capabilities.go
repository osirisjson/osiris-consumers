// This file wires the capability entry points. Each runs the same safe
// path (bounded input, validation by the OSIRIS JSON SDK, loss-aware
// parse, linear generic index), then builds a format-neutral model and
// renders it through a checked, deterministic renderer. GenerateAll
// runs that safe path once and renders every artifact from it.

package consumer

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

// GenerateReport produces the vendor-neutral Markdown brief and
// inventory for a validated OSIRIS JSON document and writes it to
// req.Output.
//
// It runs input, validation, loss-aware parse, and generic indexing,
// builds the format-neutral report model, and renders it as
// deterministic Markdown. The returned Result carries the input hash,
// the validation report, its warnings, structural anomalies, and
// the artifact summary (hash and byte count).
func GenerateReport(ctx context.Context, req Request) (Result, error) {
	return generate(ctx, req, "report")
}

// GenerateTopology produces the vendor-neutral draw.io topology for a
// validated OSIRIS JSON document and writes it to req.Output.
//
// It runs the same safe path as GenerateReport, builds the
// format-neutral topology model (one node per resource, one edge per
// connection, groups represented, generic fallback for unknown types),
// and renders it as deterministic draw.io XML.
func GenerateTopology(ctx context.Context, req Request) (Result, error) {
	return generate(ctx, req, "topology")
}

// generate is the shared safe path. capability is "report" or
// "topology".
func generate(ctx context.Context, req Request, capability string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if req.Output == nil {
		return Result{}, fmt.Errorf("%s: %w", capability, ErrNoOutput)
	}

	full, fullGraph, res, err := prepare(ctx, req.Input, req.Options, req.Progress)
	if err != nil {
		return res, err
	}
	doc, g, sel, err := applyScope(ctx, full, fullGraph, req.Options, req.Progress)
	if err != nil {
		return res, err
	}
	res.Selection = sel

	emit(req.Progress, StageRendering, "rendering the "+capability+" artifact")
	var summary, xlsxSummary ArtifactSummary
	switch capability {
	case "report":
		summary, xlsxSummary, err = renderReport(ctx, req.Output, req.XLSXOutput, doc, g, res.Validation, req.Options, sel)
	case "topology":
		summary, err = renderTopology(ctx, req.Output, doc, g, req.Options, sel)
	default:
		return res, fmt.Errorf("%s: %w", capability, ErrNotImplemented)
	}
	if err != nil {
		return res, fmt.Errorf("%s: %w", capability, err)
	}
	res.Artifact = summary
	res.XLSXArtifact = xlsxSummary

	if summary.PageFormat == "custom" {
		emit(req.Progress, StageRendering, fmt.Sprintf(
			"topology exceeds ISO A0 page size; rendered on a custom %dx%d page; no nodes, edges, or groups omitted",
			summary.PageWidth, summary.PageHeight))
	}

	emit(req.Progress, StageFinalizing, "artifact rendered")
	return res, nil
}

// GenerateAll produces every artifact the report and topology
// capabilities can render for one document, from a single pass over
// the shared safe path: the input is read, validated, parsed, and
// indexed exactly once, and every requested artifact is rendered from
// that same validated view and graph.
//
// Each sink in req is optional; a nil sink skips that artifact. At
// least one of Markdown, PDF, or Topology must be non-nil, otherwise
// GenerateAll fails with ErrNoOutput before any work. The Markdown is
// rendered once and the PDF is converted from those same bytes, so the
// two have the same sections, tables, row limits and notices (the
// Cisco and HPE Aruba Central PDF converts the generic Markdown, see
// reportPlan). The .xlsx companion follows the same
// rule as Request.XLSXOutput: it is written only when a recognized
// vendor's model decides this document needs one, and it requires the
// Markdown sink, whose text is what invites the reader to open it.
// Options.OutputFormat is ignored.
//
// Artifacts render in a fixed order (Markdown with its companion, then
// PDF, then topology, then each part's own set, see AllRequest.Parts)
// and the first render error stops the run; an adapter that stages
// sinks in memory therefore finalizes nothing on failure.
func GenerateAll(ctx context.Context, req AllRequest) (AllResult, error) {
	if err := ctx.Err(); err != nil {
		return AllResult{}, err
	}
	if req.Markdown == nil && req.PDF == nil && req.Topology == nil {
		return AllResult{}, fmt.Errorf("all: %w", ErrNoOutput)
	}

	full, fullGraph, res, err := prepare(ctx, req.Input, req.Options, req.Progress)
	out := AllResult{
		InputSHA256:    res.InputSHA256,
		Validation:     res.Validation,
		Warnings:       res.Warnings,
		GraphAnomalies: res.GraphAnomalies,
	}
	if err != nil {
		return out, err
	}
	doc, g, sel, err := applyScope(ctx, full, fullGraph, req.Options, req.Progress)
	if err != nil {
		return out, err
	}
	out.Selection = sel
	opts := req.Options
	if sel != nil && req.XLSXNameForScope != nil {
		opts.XLSXCompanionName = req.XLSXNameForScope(sel.FileTag)
	}

	var parts []reportPart
	var sinks []PartSinks
	if req.Markdown != nil || req.PDF != nil || req.Parts != nil {
		plan, err := planReport(ctx, doc, g, res.Validation, opts, sel)
		if err != nil {
			return out, fmt.Errorf("report: %w", err)
		}
		if req.Parts != nil && plan.parts != nil {
			parts = plan.parts()
			names := make([]string, len(parts))
			for i, p := range parts {
				sinks = append(sinks, req.Parts(p.part))
				names[i] = sinks[i].FileName
			}
			plan.listParts(names)
		}
		if req.Markdown != nil || req.PDF != nil {
			// The Markdown is rendered once; the PDF converts exactly these
			// bytes (see renderPDF for the vendors whose PDF converts the
			// generic Markdown instead).
			var md bytes.Buffer
			mdSink := io.Writer(&md)
			xlsxSink := io.Writer(nil)
			if req.Markdown != nil {
				emitRendering(req.Progress, "markdown", "rendering the report artifact (markdown)")
				mdSink = io.MultiWriter(req.Markdown, &md)
				xlsxSink = req.XLSX
			}
			mdSum, xlsxSum, err := renderMarkdown(ctx, mdSink, xlsxSink, plan, opts)
			if err != nil {
				return out, fmt.Errorf("report: %w", err)
			}
			if req.Markdown != nil {
				out.Markdown, out.XLSX = mdSum, xlsxSum
			}
			if req.PDF != nil {
				emitRendering(req.Progress, "pdf", "rendering the report artifact (pdf)")
				out.PDF, err = renderPDF(ctx, req.PDF, &md, plan, doc, g, res.Validation, opts, sel)
				if err != nil {
					return out, fmt.Errorf("report: %w", err)
				}
			}
		}
	}
	if req.Topology != nil {
		emitRendering(req.Progress, "topology", "rendering the topology artifact")
		out.Topology, err = renderTopology(ctx, req.Topology, doc, g, opts, sel)
		if err != nil {
			return out, fmt.Errorf("topology: %w", err)
		}
		if out.Topology.PageFormat == "custom" {
			emitRendering(req.Progress, "topology", fmt.Sprintf(
				"topology exceeds ISO A0 page size; rendered on a custom %dx%d page; no nodes, edges, or groups omitted",
				out.Topology.PageWidth, out.Topology.PageHeight))
		}
	}

	for i, p := range parts {
		pr, err := renderPart(ctx, p, sinks[i], i+1, len(parts), doc, opts, req.Progress)
		if err != nil {
			return out, fmt.Errorf("part %d: %w", i+1, err)
		}
		out.Parts = append(out.Parts, pr)
	}

	emit(req.Progress, StageFinalizing, "artifacts rendered")
	return out, nil
}

// prepare runs the shared safe path every capability starts from:
// bounded input, validation by the OSIRIS JSON SDK, loss-aware parse,
// and the linear generic index. It returns the validated document, its
// graph, and the Result header (hash, report, warnings, anomalies).
// On failure the returned Result is populated as far as the run got,
// per the Result contract.
func prepare(ctx context.Context, input []byte, opts Options, progress func(Progress)) (*document.Document, *graph.Graph, Result, error) {
	emit(progress, StageValidating, "reading input")
	input, err := readBytes(input, opts.MaxInputBytes)
	if err != nil {
		return nil, nil, Result{}, err
	}

	doc, rep, err := openDocument(ctx, input, opts.ValidationProfile, progress)
	res := Result{
		InputSHA256: rep.InputSHA256,
		Validation:  rep,
		Warnings:    warningsOf(rep),
	}
	if err != nil {
		return nil, nil, res, err
	}

	emit(progress, StageIndexing, "indexing the generic graph")
	g, err := graph.Build(ctx, doc)
	if err != nil {
		return nil, nil, Result{}, err
	}
	res.GraphAnomalies = exportAnomalies(g.Anomalies)
	return doc, g, res, nil
}

// exportAnomalies converts internal graph anomalies to the public shape.
func exportAnomalies(in []graph.Anomaly) []GraphAnomaly {
	if len(in) == 0 {
		return nil
	}
	out := make([]GraphAnomaly, len(in))
	for i, a := range in {
		out[i] = GraphAnomaly{
			Kind:      a.Kind.String(),
			Subject:   a.Subject,
			Reference: a.Reference,
			Detail:    a.Detail,
		}
	}
	return out
}
