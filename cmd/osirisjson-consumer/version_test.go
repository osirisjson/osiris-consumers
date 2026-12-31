// This file tests which version the command reports for each kind of
// build.

package main

import (
	"runtime/debug"
	"testing"
)

func TestModuleVersion(t *testing.T) {
	installed := &debug.BuildInfo{Main: debug.Module{Version: "v0.1.1", Sum: "h1:TEST="}}
	local := &debug.BuildInfo{Main: debug.Module{Version: "v0.1.1-0.20260101000000-abcdefabcdef+dirty"}}
	tests := []struct {
		name    string
		stamped string
		info    *debug.BuildInfo
		want    string
	}{
		{"release build", "0.1.1", installed, "0.1.1"},
		{"go install at a version", "dev", installed, "0.1.1"},
		{"local checkout", "dev", local, "dev"},
		{"no build information", "dev", nil, "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := moduleVersion(tt.stamped, tt.info); got != tt.want {
				t.Errorf("moduleVersion = %q, want %q", got, tt.want)
			}
		})
	}
}
