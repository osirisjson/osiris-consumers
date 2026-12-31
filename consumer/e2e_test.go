// End-to-end tests over each OSIRIS JSON Producer's golden documents
// and the documents the OSIRIS JSON SDK must refuse.

package consumer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestEndToEndCleanDocument(t *testing.T) {
	var buf bytes.Buffer
	req := Request{
		Input:  fixtureBytes(t, "valid/mixed-provider.json"),
		Output: &buf,
	}
	res, err := GenerateReport(context.Background(), req)
	if err != nil {
		t.Fatalf("err = %v, want nil after a clean run", err)
	}
	if !strings.HasPrefix(buf.String(), "# OSIRIS JSON inventory brief") {
		t.Errorf("no Markdown brief on stdout")
	}
	if !res.Validation.Conforms || res.Validation.Counts.Errors != 0 {
		t.Errorf("validation report = %+v", res.Validation)
	}
	if res.InputSHA256 == "" || res.InputSHA256 != res.Validation.InputSHA256 {
		t.Errorf("input hash mismatch: result %q report %q", res.InputSHA256, res.Validation.InputSHA256)
	}
	if res.Artifact.Bytes != int64(buf.Len()) || len(res.Artifact.SHA256) != 64 {
		t.Errorf("artifact summary = %+v", res.Artifact)
	}
}

func TestEndToEndValidationErrorExitsOne(t *testing.T) {
	req := Request{
		Input:  fixtureBytes(t, "adversarial/dangling-connection.json"),
		Output: io.Discard,
	}
	_, err := GenerateTopology(context.Background(), req)
	if !errors.Is(err, ErrValidationFailed) {
		t.Fatalf("err = %v, want ErrValidationFailed", err)
	}
	if ExitCode(err) != 1 {
		t.Errorf("ExitCode = %d, want 1", ExitCode(err))
	}
}

func TestEndToEndProducerFixtures(t *testing.T) {
	// The title tells which renderer the facade selected for each OSIRIS
	// JSON Producer: its own enrichment.
	for _, tc := range []struct{ file, title string }{
		{awsFixture, "# OSIRIS JSON Amazon AWS report"},
		{azureHubFixture, "# OSIRIS JSON Microsoft Azure report"},
		{azureSpokeFixture, "# OSIRIS JSON Microsoft Azure report"},
		{apicFixture, "# OSIRIS JSON Cisco APIC report"},
		{iosxeFixture, "# OSIRIS JSON Cisco IOS-XE device report"},
		{nxosFixture, "# OSIRIS JSON Cisco NX-OS switch report"},
		{sdwanFixture, "# OSIRIS JSON Cisco Catalyst SD-WAN Manager report"},
	} {
		f := tc.file
		t.Run(f, func(t *testing.T) {
			var report, topo bytes.Buffer
			res, err := GenerateReport(context.Background(), Request{
				Input:  fixtureBytes(t, f),
				Output: &report,
			})
			if err != nil {
				t.Fatalf("report err = %v, want nil", err)
			}
			if res.Validation.Counts.Errors != 0 || len(res.GraphAnomalies) != 0 {
				t.Errorf("clean OSIRIS JSON Producer snapshot: errors=%d anomalies=%+v",
					res.Validation.Counts.Errors, res.GraphAnomalies)
			}
			if !strings.HasPrefix(report.String(), tc.title) {
				t.Errorf("report title = %q, want %q", strings.SplitN(report.String(), "\n", 2)[0], tc.title)
			}
			if _, err := GenerateTopology(context.Background(), Request{
				Input:  fixtureBytes(t, f),
				Output: &topo,
			}); err != nil {
				t.Fatalf("topology err = %v, want nil", err)
			}
			if !strings.Contains(topo.String(), "</mxfile>") {
				t.Errorf("draw.io output not complete")
			}
		})
	}
}

func TestEndToEndProviderNamespaceMisuseSurfacesCode(t *testing.T) {
	res, err := GenerateReport(context.Background(), Request{
		Input:  fixtureBytes(t, "adversarial/provider-namespace-misuse.json"),
		Output: io.Discard,
	})
	if !errors.Is(err, ErrValidationFailed) || ExitCode(err) != 1 {
		t.Fatalf("err = %v (exit %d), want ErrValidationFailed exit 1", err, ExitCode(err))
	}
	var found bool
	for _, d := range res.Validation.Diagnostics {
		if d.Code == "V-RES-001" {
			found = true
		}
	}
	if !found {
		t.Errorf("V-RES-001 not surfaced on the failed Result: %+v", res.Validation.Diagnostics)
	}
}

func TestEndToEndMalformedJSONExitsTwo(t *testing.T) {
	req := Request{
		Input:  fixtureBytes(t, "adversarial/malformed-json.json"),
		Output: io.Discard,
	}
	_, err := GenerateReport(context.Background(), req)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if ExitCode(err) != 2 {
		t.Errorf("ExitCode = %d, want 2", ExitCode(err))
	}
}
