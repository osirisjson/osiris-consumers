// Tests for the command line itself: version, help, and the usage
// errors, with their exit codes (0 success, 2 usage).
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string // substring, empty means "expect empty"
		wantStderr string // substring, empty means "expect empty"
	}{
		{
			name:       "version",
			args:       []string{"version"},
			wantCode:   0,
			wantStdout: "osirisjson-consumer dev (commit unknown)",
		},
		{
			name:       "help",
			args:       []string{"help"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "help short flag",
			args:       []string{"-h"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "no input",
			args:       nil,
			wantCode:   2,
			wantStderr: "no INPUT given",
		},
		{
			name:       "flags without input",
			args:       []string{"--force"},
			wantCode:   2,
			wantStderr: "no INPUT given",
		},
		{
			name:       "help long flag",
			args:       []string{"--help"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "help after input",
			args:       []string{"doc.json", "-h"},
			wantCode:   0,
			wantStdout: "Usage:",
		},
		{
			name:       "version flag",
			args:       []string{"--version"},
			wantCode:   0,
			wantStdout: "osirisjson-consumer dev",
		},
		{
			name:       "missing document",
			args:       []string{"bogus"},
			wantCode:   2,
			wantStderr: "reading input",
		},
		{
			name:       "two documents",
			args:       []string{"a.json", "b.json"},
			wantCode:   2,
			wantStderr: "unexpected extra arguments",
		},
		{
			name:       "removed command",
			args:       []string{"report", "doc.json"},
			wantCode:   2,
			wantStderr: `there is no "report" command`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if tt.wantStdout == "" {
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want empty", stdout.String())
				}
			} else if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want substring %q", stdout.String(), tt.wantStdout)
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
