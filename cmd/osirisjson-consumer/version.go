// This file finds the version of a command that was not stamped at
// build time, such as one built by "go install MODULE@VERSION".

package main

import (
	"runtime/debug"
	"strings"
)

func init() {
	info, _ := debug.ReadBuildInfo()
	version = moduleVersion(version, info)
}

// moduleVersion returns the version to report. A stamped version wins.
// Otherwise it is the module version Go recorded in the binary, without
// its leading "v". Only a module downloaded by version has a checksum,
// so a build from a local checkout keeps the unstamped value.
func moduleVersion(stamped string, info *debug.BuildInfo) string {
	if stamped != "dev" || info == nil || info.Main.Sum == "" {
		return stamped
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}
