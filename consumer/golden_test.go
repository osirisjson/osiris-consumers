// Golden-file tests: the report and topology artifacts for a fixed set
// of in-repo fixtures, rendered with a fixed artifact time and
// engine version, must match the committed bytes under testdata/golden/.
// Run with update to regenerate after an intentional change, then
// review the diff.

package consumer

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/sdk/validation"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden artifacts under testdata/golden/")

// goldenTime is the fixed artifact time stamped into every golden.
var goldenTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// goldenFixtures is the representative subset: no provider, a mixed
// multi-provider document, adversarial injection strings, a document
// with unresolved references, and one neutralised snapshot per active
// OSIRIS JSON Producer.
var goldenFixtures = []string{
	"valid/no-provider.json",
	"valid/mixed-provider.json",
	"valid/unknown-fields.json",
	"rendering/injection-strings.json",
	"adversarial/dangling-connection.json",
	nxosFixture,
}

// goldenProfile is the profile a golden fixture is validated with. The
// dangling reference is a Level 2 error, so only "basic" lets that
// document reach the renderers.
func goldenProfile(fixture string) ValidationProfile {
	if strings.HasPrefix(fixture, "adversarial/") {
		return validation.ProfileBasic
	}
	return validation.ProfileDefault
}

// TestMain pins the engine version the reports print, so the goldens do
// not change with every OSIRIS JSON SDK release.
func TestMain(m *testing.M) {
	validation.EngineVersion = "test"
	os.Exit(m.Run())
}

func TestGoldenArtifacts(t *testing.T) {
	for _, fx := range goldenFixtures {
		fx := fx
		file := goldenFile(fx)
		raw := fixtureBytes(t, fx)

		for _, c := range []struct {
			name string
			ext  string
			fn   capabilityFn
		}{
			{"report", "report.md", GenerateReport},
			{"topology", "topology.drawio", GenerateTopology},
		} {
			t.Run(file+"/"+c.name, func(t *testing.T) {
				var buf bytes.Buffer
				_, err := c.fn(context.Background(), Request{
					Input:  raw,
					Output: &buf,
					Options: Options{
						ArtifactTime:      goldenTime,
						ValidationProfile: goldenProfile(fx),
					},
				})
				if err != nil {
					t.Fatalf("%s: %v", c.name, err)
				}
				dest := filepath.Join("..", "testdata", "golden", file+"."+c.ext)
				if *updateGolden {
					if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(dest, buf.Bytes(), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(dest)
				if err != nil {
					t.Fatalf("reading golden (run: go test ./consumer -run TestGoldenArtifacts -update): %v", err)
				}
				if !bytes.Equal(want, buf.Bytes()) {
					t.Errorf("%s artifact for %s differs from the golden; re-run with -update and review the diff", c.name, fx)
				}
			})
		}
	}
}

// TestGoldenDeterminismAcrossProcesses is the two-fresh-processes check
// in one process: render each fixture twice and require byte identity.
func TestGoldenDeterminismRepeatable(t *testing.T) {
	for _, fx := range goldenFixtures {
		raw := fixtureBytes(t, fx)
		req := func(w *bytes.Buffer) Request {
			return Request{Input: raw, Output: w, Options: Options{ArtifactTime: goldenTime, ValidationProfile: goldenProfile(fx)}}
		}
		var a, b bytes.Buffer
		if _, err := GenerateReport(context.Background(), req(&a)); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateReport(context.Background(), req(&b)); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Bytes(), b.Bytes()) {
			t.Errorf("%s: report not reproducible", fx)
		}
		var c, d bytes.Buffer
		if _, err := GenerateTopology(context.Background(), req(&c)); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateTopology(context.Background(), req(&d)); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(c.Bytes(), d.Bytes()) {
			t.Errorf("%s: topology not reproducible", fx)
		}
	}
}

type capabilityFn func(context.Context, Request) (Result, error)

// goldenFile returns the name, without extension, of the golden files
// that hold fixture's expected artifacts. OSIRIS JSON Producer documents
// share file names (golden_audit.json), so theirs is built from the
// whole path under testdata/osiris/.
func goldenFile(fixture string) string {
	if rel, ok := strings.CutPrefix(fixture, "osiris/"); ok {
		rel = strings.TrimSuffix(rel, path.Ext(rel))
		return strings.ReplaceAll(strings.Replace(rel, "/purpose/", "/", 1), "/", "-")
	}
	base := path.Base(fixture)
	return strings.TrimSuffix(base, path.Ext(base))
}
