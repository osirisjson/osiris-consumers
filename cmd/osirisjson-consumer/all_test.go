// Tests for the every-artifact run (--all): the full artifact set in
// one run, the pre-flight destination check that leaves the directory
// untouched, the JSON envelope on standard output, and the flag
// combinations --all refuses. The rendering cases need the pinned
// engine on PATH and skip without it.

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.osirisjson.org/consumers/consumer"
)

// checkPrivate fails unless the file is readable and writable by its
// owner only. Windows has no such mode bits, so it is not checked there.
func checkPrivate(t *testing.T, name string, fi fs.FileInfo) {
	t.Helper()
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("%s mode = %v, want 0600", name, fi.Mode().Perm())
	}
}

func TestReportAllWritesEveryArtifact(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	code := run([]string{repoFixture(t, "valid/mixed-provider.json"), "--all", "--out-dir", dir}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("--all must not write to stdout without --format json: %q", out.String())
	}
	tests := []struct {
		name   string
		prefix string
	}{
		{"mixed-provider.md", "# OSIRIS JSON inventory brief"},
		{"mixed-provider.pdf", "%PDF-1.7"},
		{"mixed-provider.drawio", "<mxfile "},
	}
	for _, tt := range tests {
		p := filepath.Join(dir, tt.name)
		fi, err := os.Stat(p)
		if err != nil {
			t.Errorf("%s not written: %v", tt.name, err)
			continue
		}
		checkPrivate(t, tt.name, fi)
		b, _ := os.ReadFile(p)
		if !bytes.HasPrefix(b, []byte(tt.prefix)) {
			t.Errorf("%s does not start with %q", tt.name, tt.prefix)
		}
		if !strings.Contains(errb.String(), "wrote "+p) {
			t.Errorf("no success line for %s on stderr: %q", tt.name, errb.String())
		}
	}
	// No recognized vendor: the companion workbook is never written.
	if _, err := os.Stat(filepath.Join(dir, "mixed-provider.xlsx")); err == nil {
		t.Error("an .xlsx companion was written for a document with no recognized vendor")
	}
}

// TestReportAllRefusesExistingFileBeforeAnyWrite confirms one
// conflicting destination leaves the whole directory untouched, and
// --force then replaces it.
func TestReportAllRefusesExistingFileBeforeAnyWrite(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "mixed-provider.drawio")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{repoFixture(t, "valid/mixed-provider.json"), "--all", "--out-dir", dir}

	var out, errb bytes.Buffer
	if code := run(args, &out, &errb); code != 2 {
		t.Fatalf("exit = %d, want 2; stderr = %s", code, errb.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("directory changed on refusal: %d entries", len(entries))
	}
	if b, _ := os.ReadFile(existing); string(b) != "keep" {
		t.Error("existing file was modified without --force")
	}

	errb.Reset()
	if code := run(append(args, "--force"), &out, &errb); code != 0 {
		t.Fatalf("--force exit = %d, stderr = %s", code, errb.String())
	}
	if b, _ := os.ReadFile(existing); !bytes.HasPrefix(b, []byte("<mxfile ")) {
		t.Error("--force did not replace the existing file")
	}
}

func TestReportAllJSONEnvelopeOnStdout(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	code := run([]string{repoFixture(t, "valid/mixed-provider.json"), "--all", "--out-dir", dir, "--format", "json"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	var env allEnvelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout is not the JSON envelope: %v", err)
	}
	var kinds []string
	for _, a := range env.Artifacts {
		kinds = append(kinds, a.Kind)
		if a.Path == "" || a.SHA256 == "" || a.Bytes == 0 {
			t.Errorf("incomplete artifact entry: %+v", a)
		}
	}
	if got := strings.Join(kinds, ","); got != "markdown,pdf,drawio" {
		t.Errorf("artifact kinds = %s, want markdown,pdf,drawio", got)
	}
	if env.Capability != "all" || env.InputSHA256 == "" || env.Validation.EngineName == "" {
		t.Errorf("envelope header not populated: %+v", env)
	}
}

func TestReportAllRejectsConflictingFlags(t *testing.T) {
	input := repoFixture(t, "valid/mixed-provider.json")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"with -o", []string{"--all", "-o", "x.md"}, "-o cannot be combined with --all"},
		{"with --output-format", []string{"--all", "--output-format", "pdf"}, "-output-format cannot be combined with --all"},
		{"with --xlsx-companion", []string{"--all", "--xlsx-companion", "x.xlsx"}, "-xlsx-companion cannot be combined with --all"},
		{"--out-dir with one artifact", []string{"--out-dir", ".", "-o", "x.md"}, "--out-dir writes every artifact"},
		{"missing out-dir", []string{"--all", "--out-dir", filepath.Join(t.TempDir(), "absent")}, "is not an existing directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := run(append([]string{input}, tt.args...), &out, &errb)
			if code != 2 {
				t.Fatalf("exit = %d, want 2", code)
			}
			if !strings.Contains(errb.String(), tt.want) {
				t.Errorf("stderr = %q, want it to contain %q", errb.String(), tt.want)
			}
		})
	}
}

// TestEveryArtifactIsTheDefault: no flag, or only flags that do not
// select one artifact, writes the whole set.
func TestEveryArtifactIsTheDefault(t *testing.T) {
	input := repoFixture(t, "valid/mixed-provider.json")
	list := func(dir string) string {
		entries, _ := os.ReadDir(dir)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return strings.Join(names, " ")
	}
	const want = "mixed-provider.drawio mixed-provider.md mixed-provider.pdf"

	dir := t.TempDir()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := run([]string{input}, &out, &errb); code != 0 || out.Len() != 0 {
		t.Fatalf("exit = %d, stdout = %q, stderr = %s", code, out.String(), errb.String())
	}
	if got := list(dir); got != want {
		t.Errorf("no flag wrote %q, want %q", got, want)
	}
	if code := run([]string{input}, &out, &errb); code != 2 {
		t.Errorf("a second run must refuse the existing files, exit = %d", code)
	}
	if code := run([]string{input, "--force", "--quiet"}, &out, &errb); code != 0 {
		t.Errorf("--force alone: exit = %d", code)
	}
	other := t.TempDir()
	if code := run([]string{"--out-dir", other, input}, &out, &errb); code != 0 || list(other) != want {
		t.Errorf("--out-dir alone: exit = %d, wrote %q", code, list(other))
	}
}

func TestAllFile(t *testing.T) {
	tests := []struct{ in, want string }{
		{"-", stdinFile},
		{"/tmp/sw.json", "sw"},
		{"dir/fabric.v2.json", "fabric.v2"},
		{"noext", "noext"},
		{".json", ".json"},
	}
	for _, tt := range tests {
		if got := allFile(tt.in); got != tt.want {
			t.Errorf("allFile(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestRenderTimerAttributesPerArtifact feeds the GenerateAll event
// sequence at fixed instants and checks the shared preparation span and
// each artifact's own rendering span.
func TestRenderTimerAttributesPerArtifact(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	timer := newRenderTimer(t0)
	events := []struct {
		ms int
		p  consumer.Progress
	}{
		{0, consumer.Progress{Stage: consumer.StageValidating}},
		{400, consumer.Progress{Stage: consumer.StageOpening}},
		{450, consumer.Progress{Stage: consumer.StageIndexing}},
		{500, consumer.Progress{Stage: consumer.StageRendering, Artifact: "markdown"}},
		{520, consumer.Progress{Stage: consumer.StageRendering, Artifact: "pdf"}},
		{600, consumer.Progress{Stage: consumer.StageRendering, Artifact: "topology"}},
		{610, consumer.Progress{Stage: consumer.StageRendering, Artifact: "topology"}},
		{630, consumer.Progress{Stage: consumer.StageFinalizing}},
	}
	for _, e := range events {
		timer.observe(e.p, at(e.ms))
	}
	if timer.prepared != 500*time.Millisecond {
		t.Errorf("prepared = %v, want 500ms", timer.prepared)
	}
	want := map[string]time.Duration{
		"markdown": 20 * time.Millisecond,
		"pdf":      80 * time.Millisecond,
		"topology": 30 * time.Millisecond,
	}
	for kind, d := range want {
		if got := timer.rendering[kind]; got != d {
			t.Errorf("rendering[%s] = %v, want %v", kind, got, d)
		}
	}
	if _, ok := timer.rendering["xlsx"]; ok {
		t.Error("xlsx renders inside the markdown span and must have no entry of its own")
	}
}

const apicFixture = "osiris/network/cisco/apic/lab_fabric/purpose/golden_audit.json"

// TestReportAllWritesOneSetPerSwitch: the fabric set and one set per
// leaf and spine, each private, listed by the fabric report and in the
// envelope under its own part.
func TestReportAllWritesOneSetPerSwitch(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	if code := run([]string{repoFixture(t, apicFixture), "--all", "--out-dir", dir, "--format", "json"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 28 {
		t.Errorf("%d files, want 4 for the fabric and 4 for each of 6 switches", len(entries))
	}
	md, _ := os.ReadFile(filepath.Join(dir, "golden_audit.md"))
	for _, sw := range []string{"SPINE1", "SPINE2", "SPINE3", "LEAF1", "LEAF2", "LEAF3"} {
		file := "golden_audit-LAB-" + sw
		for _, ext := range []string{".md", ".pdf", ".xlsx", ".drawio"} {
			fi, err := os.Stat(filepath.Join(dir, file+ext))
			if err != nil {
				t.Errorf("%s%s: %v", file, ext, err)
				continue
			}
			if fi.Size() == 0 {
				t.Errorf("%s%s is empty", file, ext)
			}
			checkPrivate(t, file+ext, fi)
		}
		if !bytes.Contains(md, []byte("`"+file+"`")) {
			t.Errorf("the fabric report does not list %s", file)
		}
	}
	var env allEnvelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	parts := map[string]int{}
	for _, a := range env.Artifacts {
		parts[a.Part]++
		if a.Kind == "drawio" && a.PageFormat == "" {
			t.Errorf("%s has no page format", a.Path)
		}
	}
	if len(parts) != 7 || parts[""] != 4 || parts["golden_audit-LAB-LEAF1"] != 4 {
		t.Errorf("parts = %v", parts)
	}
}

// TestReportAllRefusesAnExistingSwitchFile: the switches are known only
// after parsing, and a conflict on one of their files still leaves the
// directory untouched.
func TestReportAllRefusesAnExistingSwitchFile(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "golden_audit-LAB-LEAF3.drawio")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{repoFixture(t, apicFixture), "--all", "--out-dir", dir}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	entries, _ := os.ReadDir(dir)
	if b, _ := os.ReadFile(existing); len(entries) != 1 || string(b) != "keep" {
		t.Errorf("directory changed on refusal: %d entries", len(entries))
	}
}

// TestPartNamerIsSafeAndUnique: a document name can never leave the
// output directory, hide a file, or overwrite another part's.
func TestPartNamerIsSafeAndUnique(t *testing.T) {
	n := &partNamer{file: "f", used: map[string]bool{}}
	for _, tc := range []struct{ in, want string }{
		{"LAB-LEAF1", "f-LAB-LEAF1"},
		{"lab-leaf1", "f-lab-leaf1-2"},
		{"LAB-LEAF1", "f-LAB-LEAF1-3"},
		{"../../etc/passwd", "f-etc-passwd"},
		{"a\\b:c\x00", "f-a-b-c"},
		{"..", "f-switch"},
		{"", "f-switch-2"},
		{strings.Repeat("x", 300), "f-" + strings.Repeat("x", maxPartName)},
	} {
		if got := n.next(consumer.Part{Kind: "switch", Name: tc.in}); got != tc.want {
			t.Errorf("next(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
