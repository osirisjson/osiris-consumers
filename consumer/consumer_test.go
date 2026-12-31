// End-to-end tests for the experimental facade: the safe path from
// exact validated input through the generic graph to a rendered
// artifact, the exit-code contract, and the failure paths that must
// never reach a renderer.

package consumer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixtureBytes(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", rel))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", rel, err)
	}
	return b
}

func cleanReq(t *testing.T, rel string) Request {
	return Request{
		Input:  fixtureBytes(t, rel),
		Output: io.Discard,
	}
}

func TestGenerateReportRendersMarkdown(t *testing.T) {
	var buf bytes.Buffer
	req := cleanReq(t, "valid/no-provider.json")
	req.Output = &buf
	res, err := GenerateReport(context.Background(), req)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if !strings.HasPrefix(buf.String(), "# OSIRIS JSON inventory brief\n") {
		t.Errorf("markdown = %q...", buf.String()[:min(80, buf.Len())])
	}
	if len(res.InputSHA256) != 64 {
		t.Errorf("InputSHA256 = %q", res.InputSHA256)
	}
	if !res.Validation.Complete || !res.Validation.Conforms || res.Validation.Profile != "default" {
		t.Errorf("validation report not carried into Result: %+v", res.Validation)
	}
	if res.Artifact.Bytes != int64(buf.Len()) || len(res.Artifact.SHA256) != 64 {
		t.Errorf("artifact summary = %+v (buf %d bytes)", res.Artifact, buf.Len())
	}
	if len(res.GraphAnomalies) != 0 {
		t.Errorf("unexpected anomalies: %+v", res.GraphAnomalies)
	}
}

func TestGenerateTopologyMixedProviderRendersCompleteGraph(t *testing.T) {
	var buf bytes.Buffer
	req := cleanReq(t, "valid/mixed-provider.json")
	req.Output = &buf
	res, err := GenerateTopology(context.Background(), req)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if !strings.Contains(buf.String(), "<mxfile") || !strings.Contains(buf.String(), "</mxfile>") {
		t.Errorf("draw.io output not well framed: %q", buf.String())
	}
	if len(res.GraphAnomalies) != 0 {
		t.Errorf("mixed-provider fixture should be anomaly-free: %+v", res.GraphAnomalies)
	}
}

func TestUnknownFieldsAndLaterMinorAccepted(t *testing.T) {
	_, err := GenerateReport(context.Background(), cleanReq(t, "valid/unknown-fields.json"))
	if err != nil {
		t.Fatalf("err = %v, want nil (forward-compatible doc must not be rejected)", err)
	}
}

func TestNilOutputRejectedBeforeAnyWork(t *testing.T) {
	called := false
	req := Request{
		Input:    fixtureBytes(t, "valid/no-provider.json"),
		Progress: func(Progress) { called = true },
	}
	_, err := GenerateReport(context.Background(), req)
	if !errors.Is(err, ErrNoOutput) {
		t.Fatalf("err = %v, want ErrNoOutput", err)
	}
	if ExitCode(err) != 2 {
		t.Errorf("ExitCode = %d, want 2", ExitCode(err))
	}
	if called {
		t.Errorf("work started despite a nil Output")
	}
}

// TestNonconformingDocumentsAreRefused: every document the OSIRIS JSON
// SDK refuses stops before anything is rendered, with exit code 1 and
// the SDK's own codes on the Result.
func TestNonconformingDocumentsAreRefused(t *testing.T) {
	for _, tc := range []struct{ file, code, pointer string }{
		{"missing-version.json", "V-DOC-002", ""},
		{"bad-semver.json", "V-DOC-003", "/version"},
		{"wrong-major-semver.json", "V-DOC-004", "/version"},
		{"bad-timestamp.json", "V-META-002", "/metadata/timestamp"},
		{"provider-namespace-misuse.json", "V-RES-001", "/topology/resources/0/provider/namespace"},
		{"duplicate-resource-id.json", "V-ID-001", "/topology/resources/1/id"},
		{"dangling-connection.json", "V-REF-002", "/topology/connections/0/target"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			var buf bytes.Buffer
			res, err := GenerateReport(context.Background(), Request{
				Input: fixtureBytes(t, "adversarial/"+tc.file), Output: &buf,
			})
			if !errors.Is(err, ErrValidationFailed) || ExitCode(err) != 1 {
				t.Fatalf("err = %v (exit %d), want ErrValidationFailed exit 1", err, ExitCode(err))
			}
			if buf.Len() != 0 {
				t.Error("an artifact was rendered for a refused document")
			}
			if len(res.InputSHA256) != 64 || len(res.Validation.Diagnostics) == 0 {
				t.Fatalf("Result does not carry the validation report: %+v", res)
			}
			if d := res.Validation.Diagnostics[0]; d.Code != tc.code || d.Pointer != tc.pointer {
				t.Errorf("diagnostic = %s at %q, want %s at %q", d.Code, d.Pointer, tc.code, tc.pointer)
			}
		})
	}
}

func TestInputThatIsNotOneJSONValueExitsTwo(t *testing.T) {
	for name, input := range map[string][]byte{
		"malformed": fixtureBytes(t, "adversarial/malformed-json.json"),
		"trailing":  fixtureBytes(t, "adversarial/trailing-json.json"),
		"empty":     nil,
		"blank":     []byte(" \n\t"),
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			_, err := GenerateTopology(context.Background(), Request{Input: input, Output: &buf})
			if !errors.Is(err, ErrInvalidInput) || ExitCode(err) != 2 {
				t.Fatalf("err = %v (exit %d), want ErrInvalidInput exit 2", err, ExitCode(err))
			}
			if buf.Len() != 0 {
				t.Error("an artifact was rendered")
			}
		})
	}
}

func TestUnknownProfileReachesNoVerdict(t *testing.T) {
	req := cleanReq(t, "valid/no-provider.json")
	req.Options.ValidationProfile = "lenient"
	_, err := GenerateReport(context.Background(), req)
	if !errors.Is(err, ErrNoVerdict) || ExitCode(err) != 2 {
		t.Fatalf("err = %v (exit %d), want ErrNoVerdict exit 2", err, ExitCode(err))
	}
}

// TestInputHashIsTheFileHash: surrounding whitespace is part of the
// input, so the recorded hash equals sha256sum of the file.
func TestInputHashIsTheFileHash(t *testing.T) {
	raw := append(append([]byte("\n "), fixtureBytes(t, "valid/no-provider.json")...), '\n')
	res, err := GenerateReport(context.Background(), Request{Input: raw, Output: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if want := hex.EncodeToString(sum[:]); res.InputSHA256 != want || res.Validation.InputSHA256 != want {
		t.Errorf("hash = %s (report %s), want %s", res.InputSHA256, res.Validation.InputSHA256, want)
	}
}

func TestOversizeInputRejected(t *testing.T) {
	req := Request{
		Input:   fixtureBytes(t, "valid/mixed-provider.json"),
		Output:  io.Discard,
		Options: Options{MaxInputBytes: 64},
	}
	_, err := GenerateReport(context.Background(), req)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput for oversize", err)
	}
}

func TestGraphAnomaliesSurfacedNotFatal(t *testing.T) {
	// The basic profile does not check references, so a document with a
	// dangling one conforms. The artifact still renders; the anomalies
	// ride along on the Result.
	var buf bytes.Buffer
	req := Request{
		Input:   fixtureBytes(t, "adversarial/dangling-connection.json"),
		Output:  &buf,
		Options: Options{ValidationProfile: "basic"},
	}
	res, err := GenerateReport(context.Background(), req)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if len(res.GraphAnomalies) == 0 {
		t.Fatalf("dangling reference not surfaced")
	}
	if res.GraphAnomalies[0].Kind != "dangling-connection-target" {
		t.Errorf("anomaly = %+v", res.GraphAnomalies[0])
	}
	if !strings.Contains(buf.String(), "dangling-connection-target") {
		t.Errorf("anomaly not rendered into the brief")
	}
}

func TestProgressEventsAreEmittedInOrder(t *testing.T) {
	var stages []Stage
	req := cleanReq(t, "valid/no-provider.json")
	req.Progress = func(p Progress) { stages = append(stages, p.Stage) }

	if _, err := GenerateReport(context.Background(), req); err != nil {
		t.Fatalf("err = %v", err)
	}

	want := []Stage{StageValidating, StageValidating, StageOpening, StageIndexing, StageRendering, StageFinalizing}
	if len(stages) != len(want) {
		t.Fatalf("stages = %v, want %v", stages, want)
	}
	for i := range want {
		if stages[i] != want[i] {
			t.Fatalf("stage[%d] = %v, want %v (%v)", i, stages[i], want[i], stages)
		}
	}
}

func TestCancellationStopsThePipeline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := GenerateReport(ctx, cleanReq(t, "valid/mixed-provider.json"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestArtifactTimeAbsentKeepsOutputClockFree(t *testing.T) {
	var withTime, without bytes.Buffer

	req := cleanReq(t, "valid/mixed-provider.json")
	req.Output = &without
	if _, err := GenerateReport(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without.String(), "Generated ") {
		t.Errorf("zero ArtifactTime should not stamp a generated line")
	}

	req2 := cleanReq(t, "valid/mixed-provider.json")
	req2.Output = &withTime
	req2.Options.ArtifactTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := GenerateReport(context.Background(), req2); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withTime.String(), "Generated 2026-01-02T03:04:05Z") {
		t.Errorf("injected ArtifactTime not stamped: %q", firstLine(withTime.String(), 3))
	}
}

// helpers

func firstLine(s string, n int) string {
	parts := strings.SplitN(s, "\n", n+1)
	if len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, "\n")
}
