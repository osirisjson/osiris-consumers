// Tests for --rg: the scoped every-artifact set named after the
// selection's tag, a single scoped artifact, the JSON envelope's
// selection, partial-selection warnings, and the failures that write
// nothing. The rendering cases need the pinned engine on PATH and skip
// without it.

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const spokeFixture = "osiris/hyperscalers/azure/hub-spoke/spoke/purpose/golden_audit.json"

// scopedName matches a scoped artifact of the spoke fixture.
var scopedName = regexp.MustCompile(`^golden_audit\.rg-rg-lab-spoke-app-[0-9a-f]{8}\.(md|pdf|xlsx|drawio)$`)

func TestRGWritesScopedArtifactSet(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	args := []string{repoFixture(t, spokeFixture), "--rg", "RG-LAB-SPOKE-APP", "--rg", "nope", "--out-dir", dir, "--format", "json"}
	if code := run(args, &out, &errb); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 4 {
		t.Fatalf("wrote %d files, want md, pdf, xlsx and drawio", len(entries))
	}
	for _, e := range entries {
		if !scopedName.MatchString(e.Name()) {
			t.Errorf("unexpected file %s", e.Name())
		}
	}
	if !strings.Contains(errb.String(), `--rg "nope" matched no resource group`) {
		t.Errorf("no partial-selection warning: %q", errb.String())
	}
	var env struct {
		Selection struct {
			FileTag string   `json:"file_tag"`
			Missing []string `json:"missing"`
			Matched []struct {
				Name string `json:"name"`
			} `json:"matched"`
		} `json:"selection"`
		Artifacts []struct {
			Kind          string `json:"kind"`
			Path          string `json:"path"`
			Relationships *struct {
				Drawn int `json:"drawn"`
			} `json:"relationships"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Selection.FileTag == "" || len(env.Selection.Missing) != 1 || env.Selection.Matched[0].Name != "RG-LAB-SPOKE-APP" {
		t.Fatalf("selection = %+v", env.Selection)
	}
	for _, a := range env.Artifacts {
		if !strings.Contains(a.Path, env.Selection.FileTag) {
			t.Errorf("%s does not carry the tag", a.Path)
		}
		if a.Kind == "drawio" && a.Relationships == nil {
			t.Error("the scoped drawio lacks its relationship counts")
		}
	}
	md, _ := os.ReadFile(filepath.Join(dir, strings.TrimSuffix(filepath.Base(env.Artifacts[0].Path), ".md")+".md"))
	if !strings.Contains(string(md), "golden_audit."+env.Selection.FileTag+".xlsx") {
		t.Error("the Markdown does not name the scoped workbook")
	}

	// The same request again is refused without --force: same names.
	errb.Reset()
	if code := run(args[:len(args)-2], &out, &errb); code != 2 || !strings.Contains(errb.String(), "--force") {
		t.Fatalf("rerun exit = %d, stderr = %s", code, errb.String())
	}
}

func TestRGSingleArtifact(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{repoFixture(t, spokeFixture), "--rg", "LAB-SPOKE-SUB/RG-LAB-SPOKE-APP", "-o", "-", "--output-format", "drawio"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `id="selection-banner"`) {
		t.Fatal("the scoped drawio lacks its selection banner")
	}
}

func TestRGFailuresWriteNothing(t *testing.T) {
	for _, tc := range []struct {
		name, fixture, rg, want string
	}{
		{"non-azure", "valid/mixed-provider.json", "x", "--rg selects Microsoft Azure resource groups; this document is provider"},
		{"no match", spokeFixture, "nope", "no selector matches a group"},
		{"case hint", spokeFixture, "rg-lab-spoke-app", `did you mean "RG-LAB-SPOKE-APP"?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var out, errb bytes.Buffer
			if code := run([]string{repoFixture(t, tc.fixture), "--rg", tc.rg, "--out-dir", dir}, &out, &errb); code != 2 {
				t.Fatalf("exit = %d, want 2; stderr = %s", code, errb.String())
			}
			if !strings.Contains(errb.String(), tc.want) {
				t.Errorf("stderr %q lacks %q", errb.String(), tc.want)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("a failed selection wrote %d files", len(entries))
			}
		})
	}
}
