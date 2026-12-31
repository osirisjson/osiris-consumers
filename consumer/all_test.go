// Tests for GenerateAll: one validation for the whole artifact set,
// byte-identical artifacts to the single-capability entry points, the
// nil-sink and failed-validation contracts, and the vendor-neutral PDF
// for a recognized vendor's document.

package consumer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const allVendorFixture = nxosFixture

// requireFixture skips the test when the testdata fixture rel is not
// present in this checkout.
func requireFixture(t *testing.T, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join("..", "testdata", rel)); err != nil {
		t.Skipf("fixture %s not present: %v", rel, err)
	}
}

func TestGenerateAllValidatesOnceAndRendersEverySink(t *testing.T) {
	var calls int
	var md, pdfOut, topo bytes.Buffer
	res, err := GenerateAll(context.Background(), AllRequest{
		Input:    fixtureBytes(t, "valid/mixed-provider.json"),
		Markdown: &md,
		PDF:      &pdfOut,
		Topology: &topo,
		Progress: func(p Progress) {
			if p.Stage == StageOpening {
				calls++
			}
		},
	})
	if err != nil {
		t.Fatalf("GenerateAll: %v", err)
	}
	if calls != 1 {
		t.Errorf("validations = %d, want 1", calls)
	}
	tests := []struct {
		name   string
		buf    *bytes.Buffer
		sum    ArtifactSummary
		prefix string
	}{
		{"markdown", &md, res.Markdown, "#"},
		{"pdf", &pdfOut, res.PDF, "%PDF-1.7"},
		{"topology", &topo, res.Topology, "<mxfile "},
	}
	for _, tt := range tests {
		if !bytes.HasPrefix(tt.buf.Bytes(), []byte(tt.prefix)) {
			t.Errorf("%s: output does not start with %q", tt.name, tt.prefix)
		}
		if tt.sum.Bytes != int64(tt.buf.Len()) || tt.sum.SHA256 == "" {
			t.Errorf("%s: summary %+v does not describe %d bytes", tt.name, tt.sum, tt.buf.Len())
		}
	}
	if res.InputSHA256 == "" || !res.Validation.Conforms {
		t.Errorf("result header not populated: %+v", res)
	}
}

// TestGenerateAllMatchesSingleCapabilities confirms GenerateAll renders
// the exact bytes GenerateReport (markdown and pdf) and
// GenerateTopology would, with the zero ArtifactTime keeping every
// artifact deterministic.
func TestGenerateAllMatchesSingleCapabilities(t *testing.T) {
	for _, fx := range []string{allVendorFixture, "valid/mixed-provider.json"} {
		t.Run(fx, func(t *testing.T) {
			requireFixture(t, fx)
			input := fixtureBytes(t, fx)
			var md, pdfOut, topo bytes.Buffer
			if _, err := GenerateAll(context.Background(), AllRequest{
				Input:    input,
				Markdown: &md,
				PDF:      &pdfOut,
				Topology: &topo,
			}); err != nil {
				t.Fatalf("GenerateAll: %v", err)
			}

			single := func(gen func(context.Context, Request) (Result, error), format string) []byte {
				var b bytes.Buffer
				if _, err := gen(context.Background(), Request{
					Input:   input,
					Output:  &b,
					Options: Options{OutputFormat: format},
				}); err != nil {
					t.Fatalf("single capability (%s): %v", format, err)
				}
				return b.Bytes()
			}
			if !bytes.Equal(md.Bytes(), single(GenerateReport, "markdown")) {
				t.Error("markdown differs from GenerateReport")
			}
			if !bytes.Equal(pdfOut.Bytes(), single(GenerateReport, "pdf")) {
				t.Error("pdf differs from GenerateReport with OutputFormat pdf")
			}
			if !bytes.Equal(topo.Bytes(), single(GenerateTopology, "")) {
				t.Error("topology differs from GenerateTopology")
			}
		})
	}
}

func TestGenerateAllNilSinksSkipArtifacts(t *testing.T) {
	var topo bytes.Buffer
	res, err := GenerateAll(context.Background(), AllRequest{
		Input:    fixtureBytes(t, "valid/no-provider.json"),
		Topology: &topo,
	})
	if err != nil {
		t.Fatalf("GenerateAll: %v", err)
	}
	if res.Markdown.SHA256 != "" || res.PDF.SHA256 != "" || res.XLSX.SHA256 != "" || res.Markdown.Bytes+res.PDF.Bytes+res.XLSX.Bytes != 0 {
		t.Errorf("skipped artifacts have non-zero summaries: %+v", res)
	}
	if topo.Len() == 0 || res.Topology.Bytes != int64(topo.Len()) {
		t.Errorf("topology not rendered: %+v", res.Topology)
	}
}

func TestGenerateAllNoSinksRejectedBeforeAnyWork(t *testing.T) {
	called := false
	_, err := GenerateAll(context.Background(), AllRequest{
		Input:    fixtureBytes(t, "valid/no-provider.json"),
		Progress: func(Progress) { called = true },
	})
	if !errors.Is(err, ErrNoOutput) {
		t.Fatalf("err = %v, want ErrNoOutput", err)
	}
	if called {
		t.Error("work started although no sink was supplied")
	}
}

func TestGenerateAllValidationErrorsCarryReport(t *testing.T) {
	var md bytes.Buffer
	res, err := GenerateAll(context.Background(), AllRequest{
		Input:    fixtureBytes(t, "adversarial/duplicate-resource-id.json"),
		Markdown: &md,
	})
	if !errors.Is(err, ErrValidationFailed) || ExitCode(err) != 1 {
		t.Fatalf("err = %v (exit %d), want ErrValidationFailed / exit 1", err, ExitCode(err))
	}
	if res.InputSHA256 == "" || res.Validation.Counts.Errors != 1 {
		t.Errorf("failed-validation result should still carry the report: %+v", res)
	}
	if md.Len() != 0 {
		t.Error("an artifact was rendered for a document that failed validation")
	}
}

// TestGenerateReportPDFForRecognizedVendor confirms OutputFormat "pdf"
// renders a real PDF for a recognized vendor's document: the vendor
// report renderers emit Markdown only, so pdf bypasses them for the
// vendor-neutral baseline.
func TestGenerateReportPDFForRecognizedVendor(t *testing.T) {
	requireFixture(t, allVendorFixture)
	var b bytes.Buffer
	if _, err := GenerateReport(context.Background(), Request{
		Input:   fixtureBytes(t, allVendorFixture),
		Output:  &b,
		Options: Options{OutputFormat: "pdf"},
	}); err != nil {
		t.Fatalf("GenerateReport: %v", err)
	}
	if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-1.7")) {
		t.Errorf("output is not a PDF: %q", b.String()[:min(40, b.Len())])
	}
}
