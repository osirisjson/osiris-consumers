// This file tests the per-part artifact sets GenerateAll can write
// beside the main one, such as one set per Cisco ACI fabric switch.

package consumer

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// TestPartsRenderThroughTheirOwnSinks: one part per fabric switch, a
// nil sink skipped, progress without any document content.
func TestPartsRenderThroughTheirOwnSinks(t *testing.T) {
	var md bytes.Buffer
	tops, pdfs := map[string]*bytes.Buffer{}, map[string]*bytes.Buffer{}
	res, err := GenerateAll(context.Background(), AllRequest{
		Input: fixtureBytes(t, apicFixture), Markdown: &md,
		Parts: func(p Part) PartSinks {
			tops[p.Name], pdfs[p.Name] = &bytes.Buffer{}, &bytes.Buffer{}
			return PartSinks{Topology: tops[p.Name], PDF: pdfs[p.Name], FileName: "file-" + p.Name}
		},
		Progress: func(p Progress) {
			if strings.Contains(p.Message+p.Artifact, "LAB-") {
				t.Errorf("progress carries a document name: %+v", p)
			}
		},
	})
	if err != nil {
		t.Fatalf("GenerateAll: %v", err)
	}
	if len(res.Parts) != 6 {
		t.Fatalf("parts = %d, want 6", len(res.Parts))
	}
	for _, p := range res.Parts {
		if p.Part.Kind != "switch" || p.Markdown.Bytes != 0 || p.XLSX.Bytes != 0 {
			t.Errorf("part = %+v", p)
		}
		if p.Topology.PageFormat == "" || int64(tops[p.Part.Name].Len()) != p.Topology.Bytes || int64(pdfs[p.Part.Name].Len()) != p.PDF.Bytes {
			t.Errorf("%s: summaries do not match the sinks: %+v", p.Part.Name, p)
		}
		if !strings.Contains(md.String(), "`file-"+p.Part.Name+"`") {
			t.Errorf("the main report does not name %s", p.Part.Name)
		}
	}
}

func TestPartsAreNeverRequestedForADocumentWithoutThem(t *testing.T) {
	for _, fx := range []string{nxosFixture, "valid/mixed-provider.json"} {
		var md bytes.Buffer
		if _, err := GenerateAll(context.Background(), AllRequest{
			Input: fixtureBytes(t, fx), Markdown: &md,
			Parts: func(p Part) PartSinks { t.Errorf("%s: part %+v", fx, p); return PartSinks{} },
		}); err != nil {
			t.Fatal(err)
		}
	}
}

type failingSink struct{}

var errSink = errors.New("sink failed")

func (failingSink) Write([]byte) (int, error) { return 0, errSink }

func TestPartWriteErrorStopsTheRun(t *testing.T) {
	var md bytes.Buffer
	for _, sinks := range []PartSinks{{Markdown: failingSink{}}, {PDF: failingSink{}}, {XLSX: failingSink{}}, {Topology: failingSink{}}} {
		_, err := GenerateAll(context.Background(), AllRequest{
			Input: fixtureBytes(t, apicFixture), Markdown: &md,
			Parts: func(Part) PartSinks { return sinks },
		})
		if !errors.Is(err, errSink) {
			t.Errorf("err = %v, want the sink error", err)
		}
	}
}

// TestFabricPDFListsTheSwitches: the fabric PDF keeps the generic
// report's sections and adds the Switches one before them.
func TestFabricPDFListsTheSwitches(t *testing.T) {
	var buf bytes.Buffer
	if _, err := GenerateReport(context.Background(), Request{
		Input: fixtureBytes(t, apicFixture), Output: &buf, Options: Options{OutputFormat: "pdf"},
	}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(topLevelBookmarks(buf.Bytes()), "|")
	if !strings.HasPrefix(got, "Snapshot overview|Switches|Document|") || strings.Count(got, "Switches") != 1 {
		t.Errorf("sections = %s", got)
	}
}
