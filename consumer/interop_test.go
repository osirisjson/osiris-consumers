// Official-example interoperability suite. The 13 OSIRIS JSON v1.0
// examples are fetched at a pinned commit into testdata/osiris-examples/
// by scripts/fetch_fixtures.sh. OSIRISJSON_EXAMPLES_DIR names another
// copy instead; without either the test skips.
//
// For every example the test requires: validation succeeds,
// both capabilities produce an artifact, and nothing is omitted - the
// report's counts equal the document's own and every resource is named.

package consumer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
)

func examplesDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("OSIRISJSON_EXAMPLES_DIR"); d != "" {
		return d
	}
	sub := filepath.Join("..", "testdata", "osiris-examples", "examples", "v1.0")
	if _, err := os.Stat(sub); err == nil {
		return sub
	}
	t.Skip("no official examples: run scripts/fetch_fixtures.sh or set OSIRISJSON_EXAMPLES_DIR")
	return ""
}

func TestOfficialExamplesInteroperate(t *testing.T) {
	dir := examplesDir(t)

	var files []string
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(p, ".json") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking examples: %v", err)
	}
	if len(files) != 13 {
		t.Fatalf("found %d example documents, want the 13 official examples", len(files))
	}

	for _, f := range files {
		f := f
		t.Run(mustRel(dir, f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			wantR, wantC, wantG := docCounts(t, raw)

			var brief, topo bytes.Buffer
			res, err := GenerateReport(context.Background(), Request{
				Input: raw, Output: &brief,
			})
			if err != nil {
				t.Fatalf("report: %v", err)
			}
			if res.Validation.Counts.Errors != 0 {
				t.Fatalf("example did not validate clean: %d errors", res.Validation.Counts.Errors)
			}
			assertReportComplete(t, brief.String(), raw, wantR, wantC, wantG)

			if _, err := GenerateTopology(context.Background(), Request{
				Input: raw, Output: &topo,
			}); err != nil {
				t.Fatalf("topology: %v", err)
			}
			// One node per resource, one edge per connection: the title
			// cell carries the counts.
			assertTopologyCounts(t, topo.String(), wantR, wantC, wantG)
		})
	}
}

func docCounts(t *testing.T, raw []byte) (resources, connections, groups int) {
	t.Helper()
	var d struct {
		Topology struct {
			Resources   []json.RawMessage `json:"resources"`
			Connections []json.RawMessage `json:"connections"`
			Groups      []json.RawMessage `json:"groups"`
		} `json:"topology"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("counting document elements: %v", err)
	}
	return len(d.Topology.Resources), len(d.Topology.Connections), len(d.Topology.Groups)
}

// assertReportComplete requires the Snapshot overview's counts, which the
// generic and every provider report share, and the name of every resource
// in the report itself: a count alone does not prove a resource is shown.
func assertReportComplete(t *testing.T, brief string, raw []byte, wantR, wantC, wantG int) {
	t.Helper()
	plain := strings.ReplaceAll(brief, `\`, "")
	line := fmt.Sprintf("| Contents | %d resources, %d connections, %d groups |", wantR, wantC, wantG)
	if !strings.Contains(plain, line) {
		t.Errorf("report overview: missing %q", line)
	}
	doc, err := document.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	// The groups section lists member names, so it proves nothing about
	// a resource's own row.
	body, _, _ := strings.Cut(plain, "\n## Groups")
	for _, r := range doc.Topology.Resources {
		name := r.Name
		if name == "" {
			name = r.ID
		}
		if !strings.Contains(body, name) {
			t.Errorf("resource %s (%q) is not in the report", r.ID, name)
		}
	}
}

var titleCountRe = regexp.MustCompile(`(\d+) nodes, (\d+) edges, (\d+) groups`)

func assertTopologyCounts(t *testing.T, xml string, wantR, wantC, wantG int) {
	t.Helper()
	m := titleCountRe.FindStringSubmatch(xml)
	if m == nil {
		t.Fatalf("topology title cell has no count summary")
	}
	gotR, _ := strconv.Atoi(m[1])
	gotC, _ := strconv.Atoi(m[2])
	gotG, _ := strconv.Atoi(m[3])
	if gotR != wantR || gotC != wantC || gotG != wantG {
		t.Errorf("topology counts = %d/%d/%d, want %d/%d/%d (nothing may be omitted)",
			gotR, gotC, gotG, wantR, wantC, wantG)
	}
}

func mustRel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return filepath.Base(p)
}
