package main

import (
	"bytes"
	"strings"
	"testing"
)

// If the entry ran with no shim path, as no wrapper calls it, in place of saying so, this would fail.
// The shim's own cases are cmd/ghshim/shim's.
func TestGhShimEntryUsage(t *testing.T) {
	var stderr bytes.Buffer
	code := run(entries, []string{"_gh-shim"}, &call{stderr: &stderr})
	if code != exitUsage || !strings.Contains(stderr.String(), "takes its own path") {
		t.Errorf("_gh-shim with no args = %d, %q; want %d and the usage line", code, stderr.String(), exitUsage)
	}
}
