package release

// This file runs bin/lib/board.sh's version_gt and stage_of in one bash process over every case in
// testdata/version.json, and compares each answer with the recorded want and with the Go's. So the
// bash copies that next's and merge's loops still call cannot drift from VersionGT and StageOf until
// the ports of next and merge delete them. It reaches inside the bash, so docs/port/tests.tsv lists
// it, and bash-retired deletes it.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// boardSh is the bash that version_gt and stage_of live in, from this package's folder.
const boardSh = "../../bin/lib/board.sh"

// compareFns are the functions the runner defines, each cut from boardSh: from its "<name>() {" line
// to the next line that is "}".
var compareFns = []string{"version_gt", "stage_of"}

// compareTimeout bounds the one bash run over every case.
const compareTimeout = time.Minute

// compareRunner defines the functions from $1 under swarm.sh's set -euo pipefail, prints bash's
// major.minor version, then, for the $2 pairs after them, version_gt's exit status a line, and for
// each argument left, stage_of's output a line. Each version_gt runs in a subshell left of ||, as its
// callers run it in a test: so errexit is off inside it, and set -u ends that subshell alone where a
// field is missing.
const compareRunner = `set -euo pipefail
eval "$1"; n="$2"; shift 2
printf '%s\n' "${BASH_VERSINFO[0]}.${BASH_VERSINFO[1]}"
while ((n > 0)); do
  rc=0; ( version_gt "$1" "$2" ) 2> /dev/null || rc=$?
  printf '%s\n' "${rc}"; shift 2; n=$((n - 1))
done
for v in "$@"; do printf '%s\n' "$(stage_of "${v}")"; done`

// cutBashFunction is name's text in src: from its "<name>() {" line to the next line that is "}".
func cutBashFunction(t *testing.T, src, name string) string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(src, "\n") {
		if out == nil && line != name+"() {" {
			continue
		}
		out = append(out, line)
		if line == "}" {
			return strings.Join(out, "\n") + "\n"
		}
	}
	t.Fatalf("%s has no %s() { ... } block", boardSh, name)
	return ""
}

// TestBashCompare runs bash's version_gt and stage_of over every recorded case. It goes red when
// bash and the Go answer a case differently, or when bash no longer gives the recorded want: a rule
// changed on one side only. A version_gt case whose want holds for one bash version alone is passed
// over on any other, and the log counts them. It reads board.sh with os.ReadFile, so go test's cache
// keys on it.
func TestBashCompare(t *testing.T) {
	src, err := os.ReadFile(boardSh)
	if err != nil {
		t.Fatal(err)
	}
	cases := readVersionCases(t)
	var defs strings.Builder
	for _, fn := range compareFns {
		defs.WriteString(cutBashFunction(t, string(src), fn))
	}
	args := []string{"-c", compareRunner, "_", defs.String(), strconv.Itoa(len(cases.VersionGT))}
	for _, c := range cases.VersionGT {
		args = append(args, c.A, c.B)
	}
	for _, c := range cases.StageOf {
		args = append(args, c.In)
	}
	ctx, cancel := context.WithTimeout(context.Background(), compareTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if want := 1 + len(cases.VersionGT) + len(cases.StageOf); len(lines) != want {
		t.Fatalf("bash printed %d lines for %d cases and its version: %q\n%s", len(lines), want-1, out, stderr.String())
	}
	version, lines := lines[0], lines[1:]
	passed := 0
	for i, c := range cases.VersionGT {
		if c.Bash != "" && c.Bash != version {
			passed++
			continue
		}
		bashGT := lines[i] == "0"
		if goGT := VersionGT(c.A, c.B); bashGT != c.Want || goGT != bashGT {
			t.Errorf("version_gt %q %q (%s): bash exited %s; recorded %v; VersionGT gave %v", c.A, c.B, c.Why, lines[i], c.Want, goGT)
		}
	}
	lines = lines[len(cases.VersionGT):]
	for i, c := range cases.StageOf {
		if goOut := StageOf(c.In); lines[i] != c.Want || goOut != lines[i] {
			t.Errorf("stage_of %q (%s): bash printed %q; recorded %q; StageOf gave %q", c.In, c.Why, lines[i], c.Want, goOut)
		}
	}
	t.Logf("compared bash %s's version_gt on %d cases (%d passed over, recorded for another bash) and stage_of on %d",
		version, len(cases.VersionGT), passed, len(cases.StageOf))
}
