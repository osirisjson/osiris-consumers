// This file is the validation boundary. The OSIRIS JSON SDK decides
// whether the input is a conforming OSIRIS JSON document; this package
// implements no validation rule of its own and offers no way around the
// SDK's verdict.

package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/sdk/validation"
)

// sdkEngine returns the OSIRIS JSON SDK engine, built on first use and
// shared by every run of the process. The engine is immutable and safe
// for concurrent use.
var sdkEngine = sync.OnceValues(func() (*validation.Engine, error) {
	return validation.New(validation.Config{})
})

// openDocument validates input with the OSIRIS JSON SDK under profile
// (empty selects the default profile) and parses the same bytes into
// the read-only view. The document is non-nil only when the error is
// nil, which requires a complete, conforming report.
//
// The report is returned whenever the engine reached one, including
// with ErrValidationFailed, so an adapter can show its diagnostics.
func openDocument(ctx context.Context, input []byte, profile validation.Profile, progress func(Progress)) (*document.Document, ValidationReport, error) {
	engine, err := sdkEngine()
	if err != nil {
		return nil, ValidationReport{}, fmt.Errorf("%w: %w", ErrNoVerdict, err)
	}

	emit(progress, StageValidating, "validating with the OSIRIS JSON SDK")
	rep, err := engine.Validate(ctx, input, validation.Options{Profile: profile})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ValidationReport{}, ctx.Err()
		}
		var syntax *validation.SyntaxError
		if errors.As(err, &syntax) {
			return nil, ValidationReport{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		return nil, ValidationReport{}, fmt.Errorf("%w: %w", ErrNoVerdict, err)
	}
	if !rep.Complete {
		return nil, rep, ErrNoVerdict
	}
	if !rep.Conforms {
		return nil, rep, fmt.Errorf("%w (%d errors)", ErrValidationFailed, rep.Counts.Errors)
	}

	emit(progress, StageOpening, "parsing the validated document")
	doc, err := document.Parse(input)
	if err != nil {
		if errors.Is(err, document.ErrUnsupportedMajor) {
			return nil, rep, fmt.Errorf("%w: %w", ErrUnsupportedOSIRISJSON, err)
		}
		return nil, rep, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return doc, rep, nil
}

// warningsOf returns the warning diagnostics of a report.
func warningsOf(rep ValidationReport) []Diagnostic {
	var out []Diagnostic
	for _, d := range rep.Diagnostics {
		if d.Severity == validation.SeverityWarning {
			out = append(out, d)
		}
	}
	return out
}
