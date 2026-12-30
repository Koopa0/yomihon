package main

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
)

// versionCommand prints which yomihon this is. --version asks for the same.
const versionCommand = "version"

// buildVersion is the version the go command recorded when it built this binary:
// the tag of a release, or the commit a build between two of them was made from.
// A build told to record neither is "(devel)".
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}

// runVersion is the command: one line that says which build a report is about.
func runVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		return commandError(stderr, fmt.Errorf("%s takes no arguments", versionCommand))
	}
	if _, err := fmt.Fprintf(stdout, "yomihon %s %s/%s\n", buildVersion(), runtime.GOOS, runtime.GOARCH); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	return 0
}
