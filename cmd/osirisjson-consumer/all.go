// This file implements the default, every-artifact run (--all): one
// validation and one parse of INPUT through consumer.GenerateAll, then
// every artifact (Markdown report, PDF report, draw.io topology, and
// the recognized vendor's .xlsx companion when this document needs one,
// plus the same set for each part that has its own, such as each switch
// of a Cisco APIC fabric) finalized atomically and privately into one
// output directory through internal/artifact.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.osirisjson.org/consumers/consumer"
	"go.osirisjson.org/consumers/internal/artifact"
	"go.osirisjson.org/sdk/validation"
)

// stdinFile is the artifact base name used when INPUT is standard
// input, since there is no file name to derive one from.
const stdinFile = "osirisjson"

// allOptions are the flags an every-artifact run honors.
type allOptions struct {
	outDir  string
	profile string
	force   bool
	format  string
	quiet   bool
	verbose bool
	maxRows int
	// rg are the --rg selectors; empty for the whole document.
	rg []string
}

// allArtifact is one file of the --all set: its kind, its final name
// in the output directory, the in-memory buffer it is rendered to
// before finalization, and the consumer.Progress Artifact name whose
// rendering span it is timed by (empty for the .xlsx companion, which
// renders inside the Markdown span).
type allArtifact struct {
	kind string
	name string
	buf  *bytes.Buffer
	span string
	part string // the part's file name without extension, empty for the main set.
}

// artifactSet returns the four artifacts of file, a file name without
// extension (FILE in the usage text). part is their 1-based part
// number, 0 for the main set.
func artifactSet(file string, part int) []allArtifact {
	suffix, partFile := "", ""
	if part > 0 {
		suffix, partFile = fmt.Sprintf("#%d", part), file
	}
	xlsxSpan := ""
	if part > 0 {
		xlsxSpan = "xlsx" + suffix
	}
	return []allArtifact{
		{kind: "markdown", name: file + ".md", buf: &bytes.Buffer{}, span: "markdown" + suffix, part: partFile},
		{kind: "xlsx", name: file + ".xlsx", buf: &bytes.Buffer{}, span: xlsxSpan, part: partFile},
		{kind: "pdf", name: file + ".pdf", buf: &bytes.Buffer{}, span: "pdf" + suffix, part: partFile},
		{kind: "drawio", name: file + ".drawio", buf: &bytes.Buffer{}, span: "topology" + suffix, part: partFile},
	}
}

// partNamer gives each part a file name: the main file name and the
// part's own name reduced to safe ASCII, numbered when two parts would
// share one. A name that differs only in letter case counts as shared,
// for file systems that ignore it.
type partNamer struct {
	file string
	used map[string]bool
}

// maxPartName bounds the part name taken from the document, in bytes.
const maxPartName = 64

func (n *partNamer) next(p consumer.Part) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '-'
	}, p.Name)
	if len(safe) > maxPartName {
		safe = safe[:maxPartName]
	}
	if safe = strings.Trim(safe, ".-"); safe == "" {
		safe = p.Kind
	}
	base := n.file + "-" + safe
	name := base
	for i := 2; n.used[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	n.used[strings.ToLower(name)] = true
	return name
}

// allFile returns the artifact base name for inputArg: the input file's
// own name without its extension, or stdinFile for standard input.
func allFile(inputArg string) string {
	if inputArg == "-" {
		return stdinFile
	}
	base := filepath.Base(inputArg)
	if file := strings.TrimSuffix(base, filepath.Ext(base)); file != "" {
		return file
	}
	return base
}

// runAll renders every artifact for inputArg in one pass and finalizes
// them into opts.outDir. Every destination is checked before any work,
// so an existing file without --force leaves the directory untouched;
// every artifact is rendered in memory before the first one is
// finalized, so a validation or render failure writes nothing.
func runAll(inputArg string, opts allOptions, stdout, stderr io.Writer) int {
	const name = "all"
	file := allFile(inputArg)
	arts := artifactSet(file, 0)

	fi, err := os.Stat(opts.outDir)
	if err != nil || !fi.IsDir() {
		fmt.Fprintf(stderr, "osirisjson-consumer: --out-dir %q is not an existing directory\n", opts.outDir)
		return 2
	}
	// A scoped run's names carry the selection's file tag, known only
	// once the selectors are matched: they are checked after the run,
	// before the first file is finalized, like the parts below.
	scoped := len(opts.rg) > 0
	if !scoped {
		for _, a := range arts {
			if err := checkDestination(opts.outDir, a.name, opts.force); err != nil {
				fmt.Fprintf(stderr, "osirisjson-consumer: %v\n", err)
				return 2
			}
		}
	}

	// start times the run for the stderr summary only; see runCapability.
	start := time.Now()
	input, err := readInput(inputArg)
	if err != nil {
		fmt.Fprintf(stderr, "osirisjson-consumer: %v\n", err)
		return 2
	}

	req := consumer.AllRequest{
		Input:    input,
		Markdown: arts[0].buf,
		XLSX:     arts[1].buf,
		PDF:      arts[2].buf,
		Topology: arts[3].buf,
		Options: consumer.Options{
			ValidationProfile: consumer.ValidationProfile(opts.profile),
			ArtifactTime:      time.Now().UTC(),
			MaxInventoryRows:  opts.maxRows,
			XLSXCompanionName: arts[1].name,
			Scope:             scopeOptions(opts.rg),
		},
	}
	if scoped {
		// Rename the main set after the tag; the Markdown names the
		// workbook, so this runs before anything is rendered.
		req.XLSXNameForScope = func(tag string) string {
			for i, a := range artifactSet(file+"."+tag, 0) {
				arts[i].name = a.name
			}
			return arts[1].name
		}
	}
	namer := &partNamer{file: file, used: map[string]bool{}}
	parts := 0
	req.Parts = func(p consumer.Part) consumer.PartSinks {
		parts++
		name := namer.next(p)
		set := artifactSet(name, parts)
		arts = append(arts, set...)
		return consumer.PartSinks{
			Markdown: set[0].buf, XLSX: set[1].buf, PDF: set[2].buf, Topology: set[3].buf, FileName: name,
		}
	}
	// The progress sink is always installed so the CLI can time each
	// artifact's own rendering from the facade's per-artifact events;
	// it prints only with --verbose.
	timer := newRenderTimer(start)
	req.Progress = func(p consumer.Progress) {
		timer.observe(p, time.Now())
		if opts.verbose {
			fmt.Fprintf(stderr, "osirisjson-consumer: [%s] %s\n", p.Stage, p.Message)
		}
	}

	ctx := context.Background()
	res, err := consumer.GenerateAll(ctx, req)
	if err != nil {
		reportError(stderr, consumer.Result{Validation: res.Validation}, err)
		return consumer.ExitCode(err)
	}

	// The parts, and a scoped run's names, are only known now: refuse
	// any conflict with their files before the first file of the run is
	// finalized.
	for _, a := range arts {
		if a.part == "" && !scoped {
			continue
		}
		if err := checkDestination(opts.outDir, a.name, opts.force); err != nil {
			fmt.Fprintf(stderr, "osirisjson-consumer: %v\n", err)
			return 2
		}
	}

	sum := sha256.Sum256(input)
	inputSHA := hex.EncodeToString(sum[:])
	var written []artifact.Manifest
	var finalized []allArtifact
	var elapsed []time.Duration
	for _, a := range arts {
		if a.buf.Len() == 0 {
			continue
		}
		writeStart := time.Now()
		m, err := artifact.Write(ctx, artifact.Request{
			Dir:             opts.outDir,
			Name:            a.name,
			Force:           opts.force,
			InputSHA256:     inputSHA,
			Capability:      name,
			ConsumerVersion: version,
			EngineName:      consumer.EngineName,
			EngineVersion:   validation.EngineVersion,
			Profile:         opts.profile,
		}, func(w io.Writer) error {
			_, e := w.Write(a.buf.Bytes())
			return e
		})
		if err != nil {
			fmt.Fprintf(stderr, "osirisjson-consumer: writing %s: %v\n", a.name, err)
			for _, done := range written {
				fmt.Fprintf(stderr, "osirisjson-consumer: already finalized %s\n", done.Path)
			}
			return 2
		}
		written = append(written, m)
		finalized = append(finalized, a)
		elapsed = append(elapsed, timer.rendering[a.span]+time.Since(writeStart))
	}

	warnSelection(stderr, res.Selection)
	// Converter notices are warnings: always on standard error, even
	// with --quiet.
	notices := append([]string(nil), res.PDF.Notices...)
	for _, p := range res.Parts {
		notices = append(notices, p.PDF.Notices...)
	}
	for _, n := range notices {
		fmt.Fprintf(stderr, "osirisjson-consumer: warning: %s\n", n)
	}

	switch {
	case opts.format == "json":
		if err := writeAllEnvelope(stdout, name, res, finalized, written); err != nil {
			fmt.Fprintf(stderr, "osirisjson-consumer: writing result envelope: %v\n", err)
			return 2
		}
	case !opts.quiet:
		fmt.Fprintf(stderr, "osirisjson-consumer: validated and indexed %s in %s\n", inputArg, formatElapsed(timer.prepared))
		for i, m := range written {
			fmt.Fprintf(stderr, "osirisjson-consumer: wrote %s (%s, %s, sha256 %s)\n", m.Path, formatElapsed(elapsed[i]), formatSize(m.Bytes), m.ArtifactSHA256)
		}
	}
	return 0
}

// renderTimer attributes wall-clock time to the phases of one
// GenerateAll run from the facade's progress events, which arrive
// synchronously in order. The clock is read by the caller, here in the
// CLI adapter, never inside the facade or a renderer.
type renderTimer struct {
	start time.Time
	// prepared is the shared time from start (input read) to the first
	// rendering event: validation, parse, and
	// graph index.
	prepared time.Duration
	// rendering is each artifact kind's own render time, from its first
	// rendering event to the next event for a different artifact or the
	// finalizing event. The .xlsx companion renders inside the
	// "markdown" span and has no entry of its own.
	rendering map[string]time.Duration
	cur       string
	curStart  time.Time
}

func newRenderTimer(start time.Time) *renderTimer {
	return &renderTimer{start: start, rendering: map[string]time.Duration{}}
}

// observe records the event p seen at time now.
func (t *renderTimer) observe(p consumer.Progress, now time.Time) {
	if p.Stage >= consumer.StageRendering && t.prepared == 0 {
		t.prepared = now.Sub(t.start)
	}
	if t.cur != "" && p.Artifact != t.cur {
		t.rendering[t.cur] += now.Sub(t.curStart)
		t.cur = ""
	}
	if p.Artifact != "" && p.Artifact != t.cur {
		t.cur, t.curStart = p.Artifact, now
	}
}

// checkDestination refuses a destination internal/artifact would refuse
// later (a symlink, a non-regular file, or an existing file without
// force), so the --all set is never left half-written by a conflict
// discovered only after the first file was finalized.
func checkDestination(dir, name string, force bool) error {
	fi, err := os.Lstat(filepath.Join(dir, name))
	switch {
	case err != nil && os.IsNotExist(err):
		return nil
	case err != nil:
		return fmt.Errorf("inspecting %s: %w", name, err)
	case fi.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%w: %s", artifact.ErrSymlinkDestination, name)
	case !fi.Mode().IsRegular():
		return fmt.Errorf("%w: %s", artifact.ErrNotRegularFile, name)
	case !force:
		return fmt.Errorf("%w: %s (use --force to overwrite)", artifact.ErrOutputExists, name)
	}
	return nil
}

// allEnvelope is the --format json result for --all. Like envelope it
// carries no document values (only counts, hashes, engine identity, and
// diagnostic metadata), except a scoped run's matched resource groups.
type allEnvelope struct {
	Capability  string             `json:"capability"`
	InputSHA256 string             `json:"input_sha256"`
	Validation  envelopeValidation `json:"validation"`
	Artifacts   []allEnvelopeItem  `json:"artifacts"`
	Selection   *envelopeSelection `json:"selection,omitempty"`
	Warnings    []envelopeDiag     `json:"warnings,omitempty"`
	Anomalies   []envelopeAnomaly  `json:"anomalies,omitempty"`
}

type allEnvelopeItem struct {
	Kind string `json:"kind"`
	// Part is the file name, without extension, of the part this
	// artifact belongs to, omitted for the main set.
	Part string `json:"part,omitempty"`
	envelopeArtifact
}

func writeAllEnvelope(w io.Writer, name string, res consumer.AllResult, finalized []allArtifact, written []artifact.Manifest) error {
	e := allEnvelope{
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
	}
	e.Selection = selectionOf(res.Selection)
	partNumber := 0
	lastPart := ""
	for i, m := range written {
		a := finalized[i]
		pdf, topo := res.PDF, res.Topology
		if a.part != "" {
			if a.part != lastPart {
				partNumber, lastPart = partNumber+1, a.part
			}
			pdf, topo = res.Parts[partNumber-1].PDF, res.Parts[partNumber-1].Topology
		}
		item := allEnvelopeItem{
			Kind: a.kind,
			Part: a.part,
			envelopeArtifact: envelopeArtifact{
				Path:   m.Path,
				Bytes:  m.Bytes,
				SHA256: m.ArtifactSHA256,
			},
		}
		if a.kind == "pdf" {
			item.Notices = pdf.Notices
		}
		if a.kind == "drawio" {
			item.PageFormat = topo.PageFormat
			item.PageWidth = topo.PageWidth
			item.PageHeight = topo.PageHeight
			item.ExceedsISOA0 = topo.PageFormat == "custom"
			item.Relationships = relationshipsOf(topo)
		}
		e.Artifacts = append(e.Artifacts, item)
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
