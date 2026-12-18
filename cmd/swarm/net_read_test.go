package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
)

// netReadTestNet is gh's line for a read that timed out on the network, as on 2026-12-05.
const netReadTestNet = `Get "https://api.github.com/repos/o/r/x": read tcp 10.0.0.2:50001->140.82.112.6:443: read: operation timed out`

// netReadTestGhEnv picks what the stub gh does: once (fail on the network on the first call, then
// answer), every (fail on the network every call), http (a 404), ok (answer) or hang.
const netReadTestGhEnv = "NET_READ_TEST_GH"

// netReadTestSHA is the commit the ci_gate form's base mode reads.
const netReadTestSHA = "0123456789abcdef0123456789abcdef01234567"

// netReadTestSetup puts a stub gh first on PATH that logs each call to <root>/gh.log and does as
// netReadTestGhEnv says, an answer with a hint on stderr beside it. A hang starts a child sleep, its
// pid in <root>/children (refsChildren), and sleeps. Naps run at the sleep scale make test sets. It
// gives the root.
func netReadTestSetup(t *testing.T) string {
	t.Helper()
	t.Setenv("SWARM_SLEEP_SCALE", "0.01")
	root := t.TempDir()
	log := strconv.Quote(filepath.Join(root, "gh.log"))
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$" + netReadTestGhEnv + "\" in\n" +
		"  once) [ \"$(grep -c '' " + log + ")\" -gt 1 ] || { echo '" + netReadTestNet + "' >&2; exit 1; } ;;\n" +
		"  every) echo '" + netReadTestNet + "' >&2; exit 1 ;;\n" +
		"  http) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;\n" +
		"  hang) sleep 30 & echo $! >> " + strconv.Quote(filepath.Join(root, refsChildren)) + "; exec sleep 30 ;;\n" +
		"esac\necho answer; echo 'hint: a newer gh' >&2\n"
	if err := os.WriteFile(filepath.Join(root, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root
}

// netReadTestRun runs entry in-process with args, gh doing as gh says, and gives its exit, stdout,
// stderr and how many times gh ran.
func netReadTestRun(t *testing.T, root, gh string, entry func(*call) int, args ...string) (int, string, string, int) {
	t.Helper()
	t.Setenv(netReadTestGhEnv, gh)
	var out, errs bytes.Buffer
	code := entry(&call{args: args, stdout: &out, stderr: &errs, store: store.Files{}})
	return code, out.String(), errs.String(), strings.Count(refsRead(t, filepath.Join(root, "gh.log")), "\n")
}

// netReadTestEntry is the _net-read entry over the real gh adapter, as main runs it.
func netReadTestEntry(c *call) int { return netReadEntry(c, netReadHost) }

// TestNetErrorEntryExits pins _net-error's exits to bash's net_error: 0 for gh's network lines, 1 for
// one that names an HTTP status or has its network word only in a path, and 2 with the usage line on
// stderr for no argument, which every caller reads as no.
func TestNetErrorEntryExits(t *testing.T) {
	cases := []struct {
		line string
		want int
	}{
		{netReadTestNet, 0},
		{"error gh api repos/o/r/commits/x/check-runs: connection reset by peer", 0},
		{"Gateway Timeout (HTTP 504)", 1},
		{"gh: Not Found (HTTP 404) for repos/o/timeout", 1},
		{"Validation Failed (HTTP 422)", 1},
	}
	for _, tc := range cases {
		var out, errs bytes.Buffer
		if code := netErrorEntry(&call{args: []string{tc.line}, stdout: &out, stderr: &errs}); code != tc.want || out.Len()+errs.Len() != 0 {
			t.Errorf("_net-error %q: exit %d, stdout %q, stderr %q; want exit %d and no output", tc.line, code, out.String(), errs.String(), tc.want)
		}
	}
	var errs bytes.Buffer
	if code := netErrorEntry(&call{stdout: &bytes.Buffer{}, stderr: &errs}); code != netErrorUsage || !strings.Contains(errs.String(), "_net-error takes <text>") {
		t.Errorf("_net-error with no argument: exit %d, stderr %q; want %d and the usage line", code, errs.String(), netErrorUsage)
	}
}

// TestNetReadEntryGhForm pins the gh form to bash's net_read: a read that fails on the network once is
// made again and prints the answer, gh's hint on stderr; one that fails so every try prints NetRead's
// line alone and exits 5 after 3 reads; an HTTP error, and a network failure whose exit is not <code>,
// are read once and given back as gh gave them.
func TestNetReadEntryGhForm(t *testing.T) {
	cases := []struct {
		name, gh, code       string
		wantCode, wantReads  int
		wantOut, wantErrPart string
	}{
		{name: "a network failure, then an answer", gh: "once", code: "-", wantCode: 0, wantReads: 2, wantOut: "answer\n", wantErrPart: "hint: a newer gh\n"},
		{name: "a network failure every try", gh: "every", code: "-", wantCode: 5, wantReads: 3,
			wantOut: "the read failed on the network after 3 tries: " + netReadTestNet + "\n"},
		{name: "a 404", gh: "http", code: "-", wantCode: 1, wantReads: 1, wantErrPart: "gh: Not Found (HTTP 404)\n"},
		{name: "a network failure whose exit is not <code>", gh: "every", code: "3", wantCode: 1, wantReads: 1, wantErrPart: netReadTestNet + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := netReadTestSetup(t)
			code, out, errs, reads := netReadTestRun(t, root, tc.gh, netReadTestEntry, "60", tc.code, "gh", "api", "repos/o/r/x")
			if code != tc.wantCode || out != tc.wantOut || errs != tc.wantErrPart || reads != tc.wantReads {
				t.Errorf("exit %d, stdout %q, stderr %q, %d reads; want exit %d, stdout %q, stderr %q, %d reads",
					code, out, errs, reads, tc.wantCode, tc.wantOut, tc.wantErrPart, tc.wantReads)
			}
		})
	}
}

// Each form, its read hung past a 1-second bound, exits 142 near the bound, with nothing on stdout,
// and kills gh's whole group, so the child the hung gh started is gone too, as within's kill of the
// group left none. red_base runs the ci_gate form with BASE_CI_WAIT; merge_gh, the gh form.
func TestNetReadEntryCutsAtTheDeadline(t *testing.T) {
	for _, form := range [][]string{{"gh", "api", "repos/o/r/x"}, {"ci_gate", "base", "o/r", netReadTestSHA}} {
		t.Run(form[0], func(t *testing.T) {
			root := netReadTestSetup(t)
			start := clock.Real()
			code, out, _, _ := netReadTestRun(t, root, "hang", netReadTestEntry, append([]string{"1", "3"}, form...)...)
			took := clock.Real().Sub(start)
			if code != 142 || out != "" || took > refsTestLimit {
				t.Errorf("exit %d, stdout %q after %v; want exit 142 and no stdout within %v", code, out, took, refsTestLimit)
			}
			refsChildrenGone(t, root)
		})
	}
}

// TestNetReadEntryUsage pins a bad call: exit 1, which every caller reads as a failure, the usage line
// on stderr, nothing on stdout and no gh run.
func TestNetReadEntryUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"60", "-"}, {"soon", "-", "gh", "api"}, {"60", "any", "gh", "api"}, {"60", "-", "git", "log"}} {
		root := netReadTestSetup(t)
		code, out, errs, reads := netReadTestRun(t, root, "ok", netReadTestEntry, args...)
		if code != 1 || out != "" || !strings.Contains(errs, netReadUsage) || reads != 0 {
			t.Errorf("_net-read %q: exit %d, stdout %q, stderr %q, %d reads; want exit 1, the usage line on stderr alone", args, code, out, errs, reads)
		}
	}
}

// A TERM sent to the binary alone, while its gh hangs, ends the read at once: the binary exits 143, as
// within did, prints nothing, and gh's group, the hung gh's child in it, is killed with it. If the
// binary died at Go's default, gh, in a group of its own that gets none of the caller's signals, would
// run on. The binary runs as a child of the test, as bash runs it.
func TestNetReadEntryStopKillsGroup(t *testing.T) {
	root := netReadTestSetup(t)
	cmd := exec.Command(os.Args[0], "_net-read", "-", "-", "gh", "api", "repos/o/r/x")
	var out bytes.Buffer
	cmd.Stdout = &out
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(base, runMainEnv+"=1", netReadTestGhEnv+"=hang")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait() // its exit is read from ProcessState
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	refsWaitFor(t, filepath.Join(root, refsChildren), "\n")
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(refsTestLimit):
		t.Fatalf("the binary did not end within %v of the TERM", refsTestLimit)
	}
	if code := cmd.ProcessState.ExitCode(); code != 128+int(syscall.SIGTERM) || out.String() != "" {
		t.Errorf("%s, stdout %q; want exit %d and no output", cmd.ProcessState, out.String(), 128+int(syscall.SIGTERM))
	}
	refsChildrenGone(t, root)
}
