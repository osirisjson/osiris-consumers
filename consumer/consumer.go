// Package consumer is the experimental in-process facade for the OSIRIS
// JSON Consumers capabilities.
//
// Stability: every exported symbol in this package is unstable until
// v1. Names and shapes may change between 0.x releases:
//
//   - content crosses the boundary, never a file path;
//   - every document is validated in process by the OSIRIS JSON SDK,
//     no capability runs without its complete, conforming verdict;
//   - a structured Result is produced before any rendering;
//   - filesystem policy (paths, overwrite, permissions, staging) lives
//     in the CLI and future Desktop adapters, not here;
//   - context is the first argument of every capability;
//   - the generic capabilities need no provider object.
//
// This build implements both MVP  0.x releases capabilities end to end:
// GenerateReport renders the vendor-neutral Markdown inventory brief,
// GenerateTopology renders the vendor-neutral draw.io topology, each
// over the safe path from exact validated input through the generic
// graph index. Rendering goes to Request.Output; a structured Result is
// returned alongside.
package consumer

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/report"
	"go.osirisjson.org/consumers/internal/scope"
	"go.osirisjson.org/sdk/validation"
)

// EngineName names the validation engine every run uses. Its version is
// ValidationReport.EngineVersion.
const EngineName = report.EngineName

// Types a caller needs to name without importing another package.
type (
	// ValidationReport is the OSIRIS JSON SDK's report on the exact
	// input bytes: the verdict, the profile, the counts, the
	// diagnostics, and the engine and schema identities.
	ValidationReport = validation.Report
	// ValidationProfile selects the validation levels a document must
	// pass: "basic", "default", or "strict".
	ValidationProfile = validation.Profile
	// Diagnostic is one OSIRIS JSON SDK finding, carried unchanged.
	Diagnostic = validation.Diagnostic
	// SelectionSummary describes a scoped run: the selectors, the
	// matched groups, what was kept and why, what was excluded, and the
	// deterministic file tag. See Options.Scope.
	SelectionSummary = scope.Selection
)

// A Request is one capability invocation.
type Request struct {
	// Input is the exact document bytes. They are validated by the
	// OSIRIS JSON SDK before anything else happens.
	Input []byte
	// Output is the caller-supplied artifact sink. GenerateReport and
	// GenerateTopology write the rendered artifact here; it must be
	// non-nil for those calls. The library never opens a file: an
	// adapter that wants an on-disk artifact passes a writer over an
	// atomically finalized temp file (see internal/artifact).
	Output io.Writer
	// XLSXOutput is an optional second artifact sink for the report
	// capability's .xlsx companion workbook, a recognized vendor's own
	// resource-table overflow detail, never a second rendering of the
	// same content (contrast Options.OutputFormat, which picks the
	// primary artifact's own format). nil, the default and unchanged
	// from every release before this field existed, means no companion
	// is ever written, even when the recognized vendor's own model
	// would otherwise want one. Ignored by GenerateTopology. The
	// library never opens a file itself, the same rule Output follows.
	XLSXOutput io.Writer
	// Options tune validation and rendering.
	Options Options
	// Progress receives bounded, structured progress events. It may be
	// nil. It must not block.
	Progress func(Progress)
}

// Options configure a Request. The zero Options are valid: the default
// profile and the default size bound.
type Options struct {
	// ValidationProfile is the OSIRIS JSON SDK profile to validate
	// with. Empty selects "default".
	ValidationProfile ValidationProfile
	// MaxInputBytes bounds the accepted input. Zero or less selects
	// document.DefaultMaxInputBytes.
	MaxInputBytes int64

	// ArtifactTime is the timestamp a renderer stamps into the
	// artifact. The zero value means "no timestamp": renderers omit the
	// generated line entirely, so output stays deterministic without a
	// clock. An adapter that wants a real time injects it (the CLI
	// passes time.Now().UTC()); a test injects a fixed instant.
	ArtifactTime time.Time

	// MaxInventoryRows bounds each list section of the Markdown report
	// (resources, connections, groups). Zero or less means unbounded:
	// no row is ever omitted. When set and a section is longer, the
	// report keeps the first N rows in sort order and records an
	// explicit truncation notice carrying the full count. It does not
	// affect the topology.
	MaxInventoryRows int

	// OutputFormat selects the report capability's rendered artifact
	// format: "" or "markdown" (the default, unchanged from every
	// release before this field existed) or "pdf". It has no effect on
	// GenerateTopology. An adapter resolves the chosen output format is
	// an option, resolved by the CLI/Desktop adapter, not a new facade
	// verb per format, the facade never infers it from a file extension
	// or any other signal; the CLI adapter owns that convenience on top
	// of this field.
	// Unrecognized value is treated as "markdown", the same permissive
	// zero-value-is-valid rule every other Options field follows; the
	// CLI adapter validates its own flag before ever reaching here.
	OutputFormat string

	// XLSXCompanionName is the file name, display only, e.g.
	// "report.xlsx", never a path the facade resolves or validates,
	// the report's own "see the companion workbook" text shows when a
	// companion is actually written (Request.XLSXOutput is set and the
	// recognized vendor's model decides one is needed for this
	// document). Empty omits that text even when XLSXOutput is set; the
	// CLI adapter owns deciding the real file name and path, the same
	// division of responsibility OutputFormat's extension inference
	// already established.
	XLSXCompanionName string

	// Scope, when non-nil, narrows every artifact of the run to the
	// selected Microsoft Azure resource groups plus every resource one
	// connection away from them (policy azure-rg, version 2). nil, the
	// default, renders the whole document exactly as before this field
	// existed. A document the Azure enrichment does not handle, or one
	// with no resource group, fails with ErrScopeUnsupported; a
	// selector that matches nothing or is ambiguous fails with
	// ErrScope. The original document is never modified: every model
	// and renderer reads an in-memory subset of it.
	Scope *ScopeOptions
}

// ScopeOptions select part of a document.
type ScopeOptions struct {
	// ResourceGroups are resource-group selectors, each a group
	// identifier, SUBSCRIPTION/NAME (SUBSCRIPTION being the
	// subscription's name or identifier) or NAME, matched exactly and
	// case-sensitively. A NAME present in more than one subscription is
	// ambiguous.
	ResourceGroups []string
}

// Progress is one bounded progress event. It carries no percentage and
// no document content.
type Progress struct {
	Stage    Stage
	Message  string
	Artifact string
}

// Stage names a step of a capability run.
type Stage int

// Progress stages, in the order they occur.
const (
	StageValidating Stage = iota
	StageOpening
	StageIndexing
	StageRendering
	StageFinalizing
)

// String returns a stable lower-case slug for the stage.
func (s Stage) String() string {
	switch s {
	case StageValidating:
		return "validating"
	case StageOpening:
		return "opening"
	case StageIndexing:
		return "indexing"
	case StageRendering:
		return "rendering"
	case StageFinalizing:
		return "finalizing"
	default:
		return fmt.Sprintf("stage(%d)", int(s))
	}
}

// A Result is the structured outcome of a capability run. It is
// populated as far as the run got: on ErrValidationFailed or
// ErrUnsupportedOSIRISJSON it still carries the hash and the validation
// report, so an adapter can show the diagnostics. When the input is not
// well-formed JSON, or is too large, it is the zero value.
type Result struct {
	// InputSHA256 is the lower-case hex SHA-256 of the exact document
	// bytes.
	InputSHA256 string
	// Validation is the OSIRIS JSON SDK report on those bytes.
	Validation ValidationReport
	// Artifact summarises the finalized artifact. It is the zero value
	// in this build.
	Artifact ArtifactSummary
	// XLSXArtifact summarizes the report capability's .xlsx companion
	// workbook, when one was actually written (Request.XLSXOutput was
	// set and the recognized vendor's own model decided a companion was
	// needed for this document). It is the zero value otherwise,
	// including for a document with no recognized vendor, since the
	// companion-workbook concept is vendor enrichment only, never a
	// generic capability. Always the zero value for GenerateTopology.
	XLSXArtifact ArtifactSummary
	// Warnings are the OSIRIS JSON SDK's warnings, unchanged.
	Warnings []Diagnostic
	// GraphAnomalies are structural inconsistencies found while
	// indexing, after validation. They are defensive notes, not
	// OSIRIS JSON SDK diagnostics, and carry no severity grade.
	GraphAnomalies []GraphAnomaly
	// Selection summarizes the scope applied, nil when Options.Scope
	// was nil.
	Selection *SelectionSummary
}

// RelationshipCounts accounts for every selected connection on one
// drawn page: as a line, represented visually without a line (nesting
// or a badge), or not drawn because the page does not show one of its
// endpoint's types. The three always add up to the selected
// connections.
type RelationshipCounts struct {
	Drawn, Represented, NotDrawn int
}

// ArtifactSummary describes a finalized artifact.
type ArtifactSummary struct {
	SHA256 string
	Bytes  int64
	Path   string
	// PageFormat is the draw.io page size the topology renderer chose:
	// an ISO 216 name ("A5" through "A0") or "custom" when the drawing
	// exceeds landscape A0. It is empty for the Markdown report.
	PageFormat string
	// PageWidth and PageHeight are the emitted landscape page dimension
	// in draw.io user units (PageWidth >= PageHeight always). They are
	// zero for the Markdown report. No topology content is ever scaled
	// or dropped to fit the page.
	PageWidth  int
	PageHeight int
	// Notices lists what a converter could not represent natively,
	// each kept verbatim in the artifact rather than dropped: for a
	// PDF, every unsupported Markdown construct. Empty when there is
	// nothing to report.
	Notices []string
	// Relationships is set for a scoped Microsoft Azure topology only.
	Relationships *RelationshipCounts
}

// An AllRequest is one GenerateAll invocation: one input, one shared
// safe path, and one optional sink per artifact. A nil sink skips that
// artifact. Like Request, it carries content and writers, never a
// path; the library never opens a file.
type AllRequest struct {
	// Input is the exact document bytes, with the same contract as
	// Request.Input.
	Input []byte
	// Markdown receives the report as Markdown, vendor-enriched when a
	// vendor is recognized.
	Markdown io.Writer
	// PDF receives the report as PDF, converted from the same Markdown
	// the Markdown sink receives (see GenerateAll).
	PDF io.Writer
	// Topology receives the draw.io topology, vendor-enriched when a
	// vendor is recognized.
	Topology io.Writer
	// XLSX is the optional .xlsx companion sink, with the same rule as
	// Request.XLSXOutput. It is used only when Markdown is non-nil.
	XLSX io.Writer
	// Parts, when non-nil, asks for the artifacts of each part of the
	// document that has its own: today each leaf and spine switch of a
	// Cisco APIC fabric. It is called once per part, in order, after
	// validation and before anything is rendered, and returns that
	// part's sinks; a nil sink skips that artifact. A document without
	// parts never calls it.
	Parts func(Part) PartSinks
	// XLSXNameForScope, when non-nil and Options.Scope is set, is called
	// once after selection and before anything is rendered with the
	// selection's file tag, and returns the .xlsx companion's display
	// name, which replaces Options.XLSXCompanionName. It lets an adapter
	// name scoped artifacts after the tag, which is only known once the
	// selectors are matched.
	XLSXNameForScope func(fileTag string) string
	// Options tune validation and rendering. OutputFormat is ignored.
	Options Options
	// Progress receives bounded, structured progress events. It may be
	// nil. It must not block.
	Progress func(Progress)
}

// A Part is one element of a document that has artifacts of its own.
// Name and ID come from the document and are untrusted text.
type Part struct {
	Kind string // "switch"
	Name string // display name, not necessarily unique
	ID   string // resource identifier
}

// PartSinks receives one part's artifacts. FileName is the base file
// name the adapter gives them, which the main report shows; it is never
// opened.
type PartSinks struct {
	Markdown, PDF, Topology, XLSX io.Writer
	FileName                      string
}

// A PartResult summarizes one part's rendered artifacts; a summary is
// zero when its sink was nil.
type PartResult struct {
	Part                          Part
	Markdown, PDF, Topology, XLSX ArtifactSummary
}

// An AllResult is the structured outcome of a GenerateAll run. Its
// header fields follow the Result contract, including on failure. Each
// artifact summary is the zero value when its sink was nil or, for
// XLSX, when no companion was written.
type AllResult struct {
	InputSHA256    string
	Validation     ValidationReport
	Markdown       ArtifactSummary
	PDF            ArtifactSummary
	Topology       ArtifactSummary
	XLSX           ArtifactSummary
	Parts          []PartResult // in the order AllRequest.Parts was called.
	Warnings       []Diagnostic
	GraphAnomalies []GraphAnomaly
	Selection      *SelectionSummary // nil when Options.Scope was nil.
}

// A GraphAnomaly is a structural inconsistency in a document's own
// references, surfaced after validation.
type GraphAnomaly struct {
	Kind      string
	Subject   string
	Reference string
	Detail    string
}

// Error categories. Callers branch on these with errors.Is; ExitCode
// maps them to CLI exit codes.
var (
	// ErrInvalidInput means the input is not one well-formed JSON value
	// or exceeds the size bound. Maps to exit code 2.
	ErrInvalidInput = errors.New("Invalid input")
	// ErrValidationFailed means the document does not conform to OSIRIS
	// JSON. Maps to exit code 1.
	ErrValidationFailed = errors.New("Document failed OSIRIS JSON validation")
	// ErrNoVerdict means the OSIRIS JSON SDK reached no verdict on the
	// document, for example because it exceeded its budget or the
	// requested profile does not exist. Maps to exit code 2.
	ErrNoVerdict = errors.New("OSIRIS JSON validation reached no verdict")
	// ErrUnsupportedOSIRISJSON means the document conforms but declares
	// an OSIRIS JSON major version this build does not read. Maps to
	// exit code 1.
	ErrUnsupportedOSIRISJSON = errors.New("Unsupported OSIRIS JSON major version")
	// ErrNotImplemented means the requested capability is not part of
	// this build. Both MVP capabilities are implemented; this sentinel
	// is reserved for a capability added to the facade before its
	// renderer exists. Maps to exit code 2.
	ErrNotImplemented = errors.New("Capability is not implemented in this build")
	// ErrNoOutput means a rendering capability was called with a nil
	// Request.Output. Maps to exit code 2.
	ErrNoOutput = errors.New("No artifact output writer supplied")
	// ErrScope means a scope selector matched nothing, was ambiguous,
	// or the selection failed its integrity check. Maps to exit code 2.
	ErrScope = errors.New("Scope selection failed")
	// ErrScopeUnsupported means Options.Scope was set for a document
	// the Microsoft Azure enrichment does not handle, or one with no
	// resource group. Maps to exit code 2.
	ErrScopeUnsupported = errors.New("Resource-group selection applies to Microsoft Azure documents only")
)

// ExitCode maps err to the CLI exit-code contract: 0 for nil, 1 for a
// well-formed document that fails OSIRIS JSON validation, and 2 for
// malformed input, a missing verdict, an unimplemented capability,
// cancellation, or any other operational failure.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrValidationFailed),
		errors.Is(err, ErrUnsupportedOSIRISJSON),
		errors.Is(err, document.ErrUnsupportedMajor):
		return 1
	default:
		return 2
	}
}

// emit delivers one progress event when a sink is present.
func emit(sink func(Progress), stage Stage, msg string) {
	if sink != nil {
		sink(Progress{Stage: stage, Message: msg})
	}
}

// emitRendering delivers one StageRendering event for the named
// artifact when a sink is present.
func emitRendering(sink func(Progress), artifact, msg string) {
	if sink != nil {
		sink(Progress{Stage: StageRendering, Message: msg, Artifact: artifact})
	}
}

// readBytes applies the size bound and returns a private copy of input,
// so validation and parsing see the same bytes whatever the caller does
// with its slice.
func readBytes(input []byte, limit int64) ([]byte, error) {
	b, err := document.Read(bytes.NewReader(input), limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return b, nil
}
