// Command osirisjson-consumer is the CLI adapter for the OSIRIS JSON
// Consumers capabilities.
//
// It reads an OSIRIS JSON 1.x document, validates it with the OSIRIS
// JSON SDK, and produces deterministic, vendor-neutral output: a report
// as Markdown inventory brief (the default) or a PDF, optionally with a
// recognized vendor's .xlsx companion workbook, or a draw.io topology.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"go.osirisjson.org/consumers/consumer"
	"go.osirisjson.org/sdk/validation"
)

// Build metadata.
// The zero values below are what an unstamped local build reports.
var (
	version = "dev"
	commit  = "unknown"
)

const usage = `osirisjson-consumer - read and process a valid OSIRIS JSON document

Usage:
	osirisjson-consumer INPUT [flags]
	osirisjson-consumer version
	osirisjson-consumer help

With no flag that selects one artifact (-o, --output-format,
--xlsx-companion) every artifact is written, as with --all.

Flags:
	--all                    validate and parse INPUT once and write every artifact
	                         into --out-dir: FILE.md, FILE.pdf, FILE.drawio, and
	                         FILE.xlsx when this document needs one. FILE is INPUT's
	                         file name without its extension ("osirisjson" for "-").
	                         A Cisco APIC document also gets one such set per leaf
	                         and spine switch, named FILE-SWITCH. This is the
	                         default; it cannot be combined with -o,
	                         --output-format, or --xlsx-companion. With --format
	                         json the result envelope goes to standard output.
	--out-dir DIR            output directory for every artifact (default "."). Every
	                         destination is checked before anything is written: an
	                         existing file is refused without --force.
	-o FILE|-                write one artifact instead, to FILE or, with "-", to
	                         standard output
	--output-format markdown|pdf|drawio
	                         the one artifact to write (default "markdown"); taken
	                         from the -o FILE extension (.md, .pdf, .drawio) when
	                         omitted. The pdf is converted from the report's own
	                         markdown, so both have the same sections, tables and row
	                         limits (the Cisco and HPE Aruba Central pdf uses the
	                         generic markdown).
	--xlsx-companion FILE    with one markdown or pdf artifact, also write the
	                         recognized vendor's .xlsx companion workbook to FILE,
	                         only when this document needs one. FILE must differ
	                         from -o and cannot be "-".
	--rg SELECTOR            Microsoft Azure only, repeatable: limit every artifact to
	                         these resource groups plus every resource one connection
	                         away from them, of any type and in either direction
	                         (each drawn inside its own resource group), and the
	                         virtual network and associations of every kept subnet.
	                         A resource reached that way keeps the subnet and virtual
	                         network it is attached to, and is not followed further.
	                         SELECTOR is a group identifier, SUBSCRIPTION/NAME or NAME,
	                         matched exactly; a NAME found in several subscriptions
	                         must be qualified. Every artifact states the selection.
	                         The every-artifact files are named
	                         FILE.rg-<names>-<hash>.{md,pdf,xlsx,drawio}, and the .xlsx
	                         is always written. A selector that matches nothing is a
	                         warning; when none matches the run fails (exit 2).
	--max-rows N             bound each report table to N rows with an explicit notice
	--validation-profile basic|default|strict
	                         OSIRIS JSON SDK validation profile (default "default")
	--force                  overwrite an existing regular file (never a symlink)
	--format text|json       result envelope format on success (default "text");
	                         with one artifact, "json" requires -o FILE and never
	                         mixes with the artifact
	--quiet                  suppress the success summary on standard error
	--verbose                print bounded progress events to standard error

INPUT is a file path or "-" for standard input. Diagnostics and progress
go to standard error.
Exit codes: 0 success, 1 document fails OSIRIS JSON validation, 2 usage,
malformed input, output conflict, I/O failure.
`

func main() {
	info, _ := debug.ReadBuildInfo()
	version = moduleVersion(version, info)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one invocation and returns the process exit code. It
// takes its output sinks explicitly so it can be exercised in tests
// without touching the real standard streams.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "osirisjson-consumer: no INPUT given")
		fmt.Fprint(stderr, usage)
		return 2
	}

	switch args[0] {
	case "version", "--version":
		fmt.Fprintf(stdout, "osirisjson-consumer %s (commit %s)\n", version, commit)
		fmt.Fprintf(stdout, "%s %s\n", consumer.EngineName, validation.EngineVersion)
		return 0
	case "help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	return runDocument(args, stdout, stderr)
}
