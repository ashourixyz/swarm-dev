package release

// This file holds confirmBinaryName, Files' copy of bin/lib/binary.sh's BINARY_NAME_RE, to the bash's:
// binary_download keeps its copy until bash-retired. It reaches inside the bash, so docs/port/tests.tsv
// lists it, and bash-retired deletes it.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// filesBashSh is the bash that BINARY_NAME_RE lives in, from this package's folder.
const filesBashSh = "../../bin/lib/binary.sh"

// filesBashTimeout bounds the one bash run.
const filesBashTimeout = time.Minute

// filesBashLine is BINARY_NAME_RE's line in filesBashSh, and its single-quoted value.
var filesBashLine = regexp.MustCompile(`(?m)^BINARY_NAME_RE='([^']*)'$`)

// filesBashRunner evals $1, BINARY_NAME_RE's line, then prints Y or N a line for each name after it:
// whether [[ <name> =~ ${BINARY_NAME_RE} ]] matches, as release_files and binary_download match.
const filesBashRunner = `set -euo pipefail
eval "$1"; shift
for n in "$@"; do if [[ "${n}" =~ ${BINARY_NAME_RE} ]]; then echo Y; else echo N; fi; done`

// filesBashNames are the names both regexes are asked about.
var filesBashNames = []string{"", ".x", "-x", "a/b", "a b", "swärm-linux-amd64", "ｓwarm", "swarm-linux-amd64", "SHA256SUMS", "_x", "a.b_c-d"}

// TestFilesBash: confirmBinaryName is BINARY_NAME_RE's text, and bash's [[ =~ ]] with it and Go's
// regexp with confirmBinaryName match the same names. It fails, never skips, when it cannot cut
// BINARY_NAME_RE from binary.sh, so a rename there turns it red. It reads binary.sh with os.ReadFile,
// so go test's cache keys on it.
func TestFilesBash(t *testing.T) {
	src, err := os.ReadFile(filesBashSh)
	if err != nil {
		t.Fatal(err)
	}
	m := filesBashLine.FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s has no line BINARY_NAME_RE='...': Files' copy, confirmBinaryName, has no bash to be held to", filesBashSh)
	}
	if string(m[1]) != confirmBinaryName {
		t.Errorf("BINARY_NAME_RE is %q; confirmBinaryName is %q", m[1], confirmBinaryName)
	}
	ctx, cancel := context.WithTimeout(context.Background(), filesBashTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", filesBashRunner, "_", string(m[0])}, filesBashNames...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(got) != len(filesBashNames) {
		t.Fatalf("bash printed %d lines for %d names: %q\n%s", len(got), len(filesBashNames), out, stderr.String())
	}
	for i, n := range filesBashNames {
		if bash, goes := got[i] == "Y", confirmNameRE.MatchString(n); bash != goes {
			t.Errorf("name %q: bash's BINARY_NAME_RE matches it: %v; confirmBinaryName: %v", n, bash, goes)
		}
	}
}
