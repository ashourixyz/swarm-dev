package unblockscan

// This file builds the board of tests/diff_fixtures_unblock_scan.sh (unblock_scan_board), scans it,
// then runs bin/swarm.sh unblock on it with a binary that has no _unblock-scan, so bash decides by its
// own loop, and checks that the two agree. It drives swarm.sh from outside, as a user runs it.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// compareTimeout bounds each bash run: the slowest, unblock on a Mac under load, takes minutes.
const compareTimeout = 10 * time.Minute

// readyPrefix starts each line unblock prints for a story it readies.
const readyPrefix = "ready: "

// builtBinary is where bin/swarm.sh builds the binary in a git checkout, bin/lib/binary.sh's
// BINARY_BUILD_PATH under the checkout.
const builtBinary = "swarm"

// noScan is a stand-in binary that refuses _unblock-scan with a usage exit, as one built before that
// entry would, and runs the real one at %s for every other entry: each state write unblock makes takes
// its lock through _board-lock.
const noScan = "#!/bin/sh\n[ \"$1\" != _unblock-scan ] || exit 2\nexec '%s' \"$@\"\n"

// bashEnv is the test's environment without any SWARM_, SWARMDEV_ or HERDR_ setting, so the run
// reaches only the fixture project, never the herdr the test runs in (lead_rename would label its
// workspace), with SWARM_PROJECT naming the project and extra after.
func bashEnv(project string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "SWARMDEV_") && !strings.HasPrefix(kv, "HERDR_") {
			env = append(env, kv)
		}
	}
	return append(append(env, "SWARM_PROJECT="+project), extra...)
}

// runBash runs bash with args in dir under env and returns its stdout, failing the test on an error.
func runBash(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), compareTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	cmd.Dir, cmd.Env = dir, env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash %q: %v\n%s", args, err, errb.String())
	}
	return out.String()
}

// TestBashCompare: Scan's rows are the stories bash's own unblock loop readies, and the ones it asks
// stacked_on about. If the Go leaves out a story bash readies, or names one bash would skip before
// stacked_on, this goes red.
func TestBashCompare(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj := root + "/proj"
	fixtures := filepath.Join(checkout, "tests", "diff_fixtures_unblock_scan.sh")
	runBash(t, root, bashEnv(proj), "-c", `set -euo pipefail; source "$1"; unblock_scan_board "$2"`, "_", fixtures, proj)
	swarm := filepath.Join(checkout, "bin", "swarm.sh")
	r := frontmatter.Reader{Store: store.Files{}, Board: proj + "/docs", ProjectDir: proj}
	rows, err := Scan(Board{Reader: r, Planned: graph.Graph{Reader: r, Repo: git.Repo{}}.EpicPlanned})
	if err != nil {
		t.Fatal(err)
	}
	// A ported entry, so the checkout's binary is built (binary_path) before the stand-in runs it: a
	// list file, for which _union-file exits 0.
	runBash(t, proj, bashEnv(proj), swarm, "_union-file", "docs/port/names.tsv")
	real := filepath.Join(checkout, builtBinary)
	if strings.Contains(real, "'") {
		t.Skipf("the checkout's path %s holds a quote, which the stand-in cannot", real)
	}
	stand := root + "/no-scan"
	if err := os.WriteFile(stand, []byte(fmt.Sprintf(noScan, real)), 0o755); err != nil {
		t.Fatal(err)
	}
	out := runBash(t, proj, bashEnv(proj, "SWARMDEV_BIN="+stand), swarm, "unblock")
	var readied []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if slug, ok := strings.CutPrefix(l, readyPrefix); ok {
			slug, _, _ = strings.Cut(slug, " ")
			readied = append(readied, slug)
		}
	}
	var plain, stack []string
	for _, r := range rows {
		if r.Open == "" {
			plain = append(plain, r.Slug)
		} else {
			stack = append(stack, r.Slug)
		}
	}
	// The board has stories of both kinds, so neither check below passes on an empty list.
	if len(plain) == 0 || len(stack) == 0 {
		t.Fatalf("the fixture board gave rows %q: want rows with and without open deps", rows)
	}
	for _, s := range plain {
		if !slices.Contains(readied, s) {
			t.Errorf("Scan names %s with no open dep, and bash did not ready it (bash printed %q)", s, out)
		}
	}
	for _, s := range readied {
		if !slices.Contains(plain, s) && !slices.Contains(stack, s) {
			t.Errorf("bash readied %s, which Scan left out (rows %q)", s, rows)
		}
	}
	want := []string{"afteronly", "free", "held", "hist", "split-closed", "stacked", "stacked-gone"}
	slices.Sort(readied)
	if !slices.Equal(readied, want) {
		t.Errorf("bash readied %q, want %q: the fixture board no longer covers each rule", readied, want)
	}
}
