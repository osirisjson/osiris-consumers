// This file implements "INPUT [flags]": flag parsing, the choice
// between every artifact (all.go) and a single one, input acquisition,
// the call into the in-process facade, diagnostic reporting, atomic
// private file output through internal/artifact, and the optional JSON
// result envelope. All filesystem policy lives here, never below the
// facade.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.osirisjson.org/consumers/consumer"
	"go.osirisjson.org/consumers/internal/artifact"
	"go.osirisjson.org/sdk/validation"
)

// Single-artifact formats and the file extensions they are taken from.
const (
	formatMarkdown = "markdown"
	formatPDF      = "pdf"
	formatDrawio   = "drawio"
)

// formatForExt returns the format named by path's extension, or
// formatMarkdown.
func formatForExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return formatPDF
	case ".drawio":
		return formatDrawio
	}
	return formatMarkdown
}

// capabilityFunc is GenerateReport or GenerateTopology.
type capabilityFunc func(context.Context, consumer.Request) (consumer.Result, error)

// runDocument handles "INPUT [flags]": every artifact by default, or
// the one artifact -o, --output-format or --xlsx-companion select.
// Flags may come before or after INPUT.
func runDocument(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("osirisjson-consumer", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors are printed below, help by usage.
	all := fs.Bool("all", false, "")
	outDir := fs.String("out-dir", ".", "")
	out := fs.String("o", "-", "")
	outputFormat := fs.String("output-format", "", "")
	xlsxCompanionFlag := fs.String("xlsx-companion", "", "")
	maxRowsFlag := fs.Int("max-rows", 0, "")
	profile := fs.String("validation-profile", string(validation.ProfileDefault), "")
	force := fs.Bool("force", false, "")
	format := fs.String("format", "text", "")
	quiet := fs.Bool("quiet", false, "")
	verbose := fs.Bool("verbose", false, "")
	var rg stringList
	fs.Var(&rg, "rg", "")

	fail := func(msg string, a ...any) int {
		fmt.Fprintf(stderr, "osirisjson-consumer: "+msg+"\n", a...)
		return 2
	}
	parse := func(args []string) (code int, ok bool) {
		switch err := fs.Parse(args); {
		case errors.Is(err, flag.ErrHelp):
			fmt.Fprint(stdout, usage)
			return 0, false
		case err != nil:
			return fail("%v (see osirisjson-consumer help)", err), false
		}
		return 0, true
	}
	if code, ok := parse(args); !ok {
		return code
	}
	if fs.NArg() == 0 {
		return fail("no INPUT given (see osirisjson-consumer help)")
	}
	inputArg, rest := fs.Arg(0), fs.Args()[1:]
	if inputArg == "report" || inputArg == "topology" {
		if _, err := os.Stat(inputArg); err != nil {
			return fail("there is no %q command: run osirisjson-consumer INPUT [flags]", inputArg)
		}
	}
	if code, ok := parse(rest); !ok {
		return code
	}
	if fs.NArg() != 0 {
		return fail("unexpected extra arguments after INPUT: %v", fs.Args())
	}
	if *format != "text" && *format != "json" {
		return fail("--format must be \"text\" or \"json\"")
	}

	switch validation.Profile(*profile) {
	case validation.ProfileBasic, validation.ProfileDefault, validation.ProfileStrict:
	default:
		return fail("--validation-profile must be \"basic\", \"default\" or \"strict\"")
	}

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	single := []string{"o", "output-format", "xlsx-companion"}
	selected := set["o"] || set["output-format"] || set["xlsx-companion"]
	if *all || (!selected && !set["all"]) {
		for _, f := range single {
			if set[f] {
				return fail("-%s cannot be combined with --all (use --out-dir)", f)
			}
		}
		return runAll(inputArg, allOptions{
			outDir:  *outDir,
			profile: *profile,
			force:   *force,
			format:  *format,
			quiet:   *quiet,
			verbose: *verbose,
			maxRows: *maxRowsFlag,
			rg:      rg,
		}, stdout, stderr)
	}
	if set["out-dir"] {
		return fail("--out-dir writes every artifact and cannot be combined with one artifact's flags")
	}

	toStdout := *out == "-" || *out == ""
	if *format == "json" && toStdout {
		return fail("--format json requires -o FILE; it never mixes with the artifact stream")
	}
	artifactFormat := *outputFormat
	switch artifactFormat {
	case formatMarkdown, formatPDF, formatDrawio:
	case "":
		artifactFormat = formatMarkdown
		if !toStdout {
			artifactFormat = formatForExt(*out)
		}
	default:
		return fail("--output-format must be \"markdown\", \"pdf\" or \"drawio\"")
	}
	maxRows, xlsxCompanion := *maxRowsFlag, *xlsxCompanionFlag
	if artifactFormat == formatDrawio {
		for _, f := range []string{"max-rows", "xlsx-companion"} {
			if set[f] {
				return fail("--%s does not apply to a drawio artifact", f)
			}
		}
	}
	if xlsxCompanion == "-" {
		return fail("--xlsx-companion must be a file path, not \"-\"")
	}
	if xlsxCompanion != "" && !toStdout && xlsxCompanion == *out {
		return fail("--xlsx-companion must name a different file than -o")
	}

	// start times the whole run as the operator experiences it: input
	// read, validation, rendering, and finalization. It feeds
	// only the stderr summary, never an artifact.
	start := time.Now()
	input, err := readInput(inputArg)
	if err != nil {
		fmt.Fprintf(stderr, "osirisjson-consumer: %v\n", err)
		return 2
	}

	// name is the capability recorded in manifests and the envelope.
	name, fn := "report", capabilityFunc(consumer.GenerateReport)
	if artifactFormat == formatDrawio {
		name, fn = "topology", consumer.GenerateTopology
	}

	req := consumer.Request{
		Input: input,
		Options: consumer.Options{
			ValidationProfile: consumer.ValidationProfile(*profile),
			ArtifactTime:      time.Now().UTC(),
			MaxInventoryRows:  maxRows,
			OutputFormat:      reportFormat(artifactFormat),
			Scope:             scopeOptions(rg),
		},
	}
	// xlsxBuf is written to in-memory first, never staged through
	// internal/artifact directly: whether the recognized vendor's model
	// actually needs a companion for this document is only known once
	// fn runs, and internal/artifact.Write always finalizes whatever
	// its callback returned successfully from, staging it eagerly
	// would leave a spurious empty .xlsx file on disk for a document
	// that never needed one. Finalized separately below, only when
	// xlsxBuf actually holds something.
	var xlsxBuf *bytes.Buffer
	if xlsxCompanion != "" {
		req.Options.XLSXCompanionName = filepath.Base(xlsxCompanion)
		xlsxBuf = &bytes.Buffer{}
		req.XLSXOutput = xlsxBuf
	}
	if *verbose {
		req.Progress = func(p consumer.Progress) {
			fmt.Fprintf(stderr, "osirisjson-consumer: [%s] %s\n", p.Stage, p.Message)
		}
	}

	ctx := context.Background()

	var (
		res      consumer.Result
		runErr   error
		manifest artifact.Manifest
		destPath string
	)
	if toStdout {
		req.Output = stdout
		res, runErr = fn(ctx, req)
	} else {
		dir := filepath.Dir(*out)
		base := filepath.Base(*out)
		destPath = *out
		sum := sha256.Sum256(input)
		manifest, runErr = artifact.Write(ctx, artifact.Request{
			Dir:             dir,
			Name:            base,
			Force:           *force,
			InputSHA256:     hex.EncodeToString(sum[:]),
			Capability:      name,
			ConsumerVersion: version,
			EngineName:      consumer.EngineName,
			EngineVersion:   validation.EngineVersion,
			Profile:         *profile,
		}, func(w io.Writer) error {
			req.Output = w
			var e error
			res, e = fn(ctx, req)
			return e
		})
	}

	if runErr != nil {
		reportError(stderr, res, runErr)
		return consumer.ExitCode(runErr)
	}

	var xlsxManifest artifact.Manifest
	if xlsxBuf != nil && xlsxBuf.Len() > 0 {
		sum := sha256.Sum256(input)
		xlsxManifest, err = artifact.Write(ctx, artifact.Request{
			Dir:             filepath.Dir(xlsxCompanion),
			Name:            filepath.Base(xlsxCompanion),
			Force:           *force,
			InputSHA256:     hex.EncodeToString(sum[:]),
			Capability:      name,
			ConsumerVersion: version,
			EngineName:      consumer.EngineName,
			EngineVersion:   validation.EngineVersion,
			Profile:         *profile,
		}, func(w io.Writer) error {
			_, e := w.Write(xlsxBuf.Bytes())
			return e
		})
		if err != nil {
			fmt.Fprintf(stderr, "osirisjson-consumer: writing xlsx companion: %v\n", err)
			return 2
		}
	}

	warnSelection(stderr, res.Selection)
	// Converter notices are warnings: always on standard error, even
	// with --quiet, since they mean the artifact holds content shown
	// verbatim rather than natively.
	for _, n := range res.Artifact.Notices {
		fmt.Fprintf(stderr, "osirisjson-consumer: warning: %s\n", n)
	}

	switch {
	case *format == "json":
		if err := writeEnvelope(stdout, name, res, manifest, destPath, xlsxManifest); err != nil {
			fmt.Fprintf(stderr, "osirisjson-consumer: writing result envelope: %v\n", err)
			return 2
		}
	case !*quiet && !toStdout:
		fmt.Fprintf(stderr, "osirisjson-consumer: wrote %s (%s, %s, sha256 %s)\n", destPath, formatElapsed(time.Since(start)), formatSize(manifest.Bytes), manifest.ArtifactSHA256)
	case !*quiet && toStdout && *verbose:
		fmt.Fprintf(stderr, "osirisjson-consumer: wrote %s to standard output (%s)\n", formatSize(res.Artifact.Bytes), formatElapsed(time.Since(start)))
	}
	// The companion is its own file-system side effect regardless of
	// whether the primary artifact went to stdout or was reported at
	// all above (stdout without --verbose stays silent for the primary
	// by design, but a new file silently appearing on filesystem
	// without notice at all would be worse than one extra line) --quiet
	// still suppresses it, and --format json already carries it in the
	// envelope instead.
	if *format != "json" && !*quiet && xlsxManifest.Path != "" {
		fmt.Fprintf(stderr, "osirisjson-consumer: wrote %s (%s, sha256 %s)\n", xlsxManifest.Path, formatSize(xlsxManifest.Bytes), xlsxManifest.ArtifactSHA256)
	}
	return 0
}

// reportFormat is the facade's report format for artifactFormat; the
// topology ignores it.
func reportFormat(artifactFormat string) string {
	if artifactFormat == formatPDF {
		return formatPDF
	}
	return formatMarkdown
}

// formatSize renders n bytes for the human-readable stderr summary:
// plain bytes below 1 KB, otherwise one decimal in KB, MB, or GB, where
// 1 KB is 1024 bytes. The exact count stays in the --format json
// envelope.
func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, u := range []string{"KB", "MB"} {
		v /= unit
		if v < unit {
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return fmt.Sprintf("%.1f GB", v/unit)
}

// formatElapsed renders d for the human-readable stderr summary:
// milliseconds with two decimals below one second, otherwise seconds
// with two decimals.
func formatElapsed(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

// readInput returns the bytes of arg, which is a file path or "-" for
// standard input.
func readInput(arg string) ([]byte, error) {
	if arg == "-" {
		return io.ReadAll(os.Stdin)
	}
	b, err := os.ReadFile(arg)
	if err != nil {
		return nil, fmt.Errorf("reading input: %w", err)
	}
	return b, nil
}

// reportError prints a human-readable failure to stderr. For a
// validation failure it prints every OSIRIS JSON SDK diagnostic
// unchanged, in the SDK's order.
func reportError(stderr io.Writer, res consumer.Result, err error) {
	if errors.Is(err, consumer.ErrScopeUnsupported) {
		_, detail, _ := strings.Cut(err.Error(), "; ")
		fmt.Fprintf(stderr, "osirisjson-consumer: --rg selects Microsoft Azure resource groups; %s. Run without --rg for the full inventory.\n", detail)
		return
	}
	if errors.Is(err, consumer.ErrValidationFailed) || errors.Is(err, consumer.ErrUnsupportedOSIRISJSON) {
		fmt.Fprintf(stderr, "osirisjson-consumer: document failed OSIRIS JSON validation\n")
		for _, d := range res.Validation.Diagnostics {
			line := d.Code
			if d.Severity != "" {
				line += " " + string(d.Severity)
			}
			if d.Pointer != "" {
				line += " at " + d.Pointer
			}
			fmt.Fprintf(stderr, "  %s: %s\n", line, d.Message)
			for _, rel := range d.Related {
				fmt.Fprintf(stderr, "    related %s: %s\n", rel.Pointer, rel.Message)
			}
		}
		return
	}
	fmt.Fprintf(stderr, "osirisjson-consumer: %v\n", err)
}

// envelope is the --format json result. It carries no document values
// (only counts, hashes, engine identity, and diagnostic metadata),
// except, for a scoped run, the matched resource group's identifiers,
// names and subscriptions, which identify what the artifacts cover.
type envelope struct {
	Capability   string             `json:"capability"`
	InputSHA256  string             `json:"input_sha256"`
	Validation   envelopeValidation `json:"validation"`
	Artifact     envelopeArtifact   `json:"artifact"`
	XLSXArtifact *envelopeArtifact  `json:"xlsx_artifact,omitempty"`
	Selection    *envelopeSelection `json:"selection,omitempty"`
	Warnings     []envelopeDiag     `json:"warnings,omitempty"`
	Anomalies    []envelopeAnomaly  `json:"anomalies,omitempty"`
}

type envelopeValidation struct {
	EngineName    string `json:"engine_name"`
	EngineVersion string `json:"engine_version"`
	Profile       string `json:"profile"`
	SpecVersion   string `json:"spec_version"`
	ErrorCount    int    `json:"error_count"`
	WarningCount  int    `json:"warning_count"`
}

type envelopeArtifact struct {
	Path         string `json:"path,omitempty"`
	Bytes        int64  `json:"bytes"`
	SHA256       string `json:"sha256"`
	PageFormat   string `json:"page_format,omitempty"`
	PageWidth    int    `json:"page_width,omitempty"`
	PageHeight   int    `json:"page_height,omitempty"`
	ExceedsISOA0 bool   `json:"exceeds_iso_a0,omitempty"`
	// Notices lists content a converter kept verbatim rather than
	// representing natively (a PDF's unsupported Markdown constructs).
	Notices []string `json:"notices,omitempty"`
	// Relationships accounts for the selected connections on a scoped
	// Microsoft Azure topology page.
	Relationships *envelopeRelationships `json:"relationships,omitempty"`
}

type envelopeRelationships struct {
	Drawn       int `json:"drawn"`
	Represented int `json:"represented"`
	NotDrawn    int `json:"not_drawn"`
}

type envelopeDiag struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
}

type envelopeAnomaly struct {
	Kind      string `json:"kind"`
	Subject   string `json:"subject,omitempty"`
	Reference string `json:"reference,omitempty"`
}

func writeEnvelope(w io.Writer, name string, res consumer.Result, m artifact.Manifest, destPath string, xlsxM artifact.Manifest) error {
	e := envelope{
		Capability:  name,
		InputSHA256: res.InputSHA256,
		Validation: envelopeValidation{
			EngineName:    consumer.EngineName,
			EngineVersion: res.Validation.EngineVersion,
			Profile:       string(res.Validation.Profile),
			SpecVersion:   res.Validation.Schema.Version,
			ErrorCount:    res.Validation.Counts.Errors,
			WarningCount:  res.Validation.Counts.Warnings,
		},
		Artifact: envelopeArtifact{
			Path:          destPath,
			Bytes:         m.Bytes,
			SHA256:        m.ArtifactSHA256,
			PageFormat:    res.Artifact.PageFormat,
			PageWidth:     res.Artifact.PageWidth,
			PageHeight:    res.Artifact.PageHeight,
			ExceedsISOA0:  res.Artifact.PageFormat == "custom",
			Notices:       res.Artifact.Notices,
			Relationships: relationshipsOf(res.Artifact),
		},
		Selection: selectionOf(res.Selection),
	}
	if xlsxM.Path != "" {
		e.XLSXArtifact = &envelopeArtifact{
			Path:   xlsxM.Path,
			Bytes:  xlsxM.Bytes,
			SHA256: xlsxM.ArtifactSHA256,
		}
	}
	for _, d := range res.Warnings {
		e.Warnings = append(e.Warnings, envelopeDiag{
			Code: d.Code, Severity: string(d.Severity), Path: d.Pointer, Message: d.Message,
		})
	}
	for _, a := range res.GraphAnomalies {
		e.Anomalies = append(e.Anomalies, envelopeAnomaly{
			Kind: a.Kind, Subject: a.Subject, Reference: a.Reference,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(e)
}
