package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// testRunningPs answers Processes with out and err, and counts its calls.
type testRunningPs struct {
	iface.AgentRunner
	out   string
	err   error
	calls int
}

func (r *testRunningPs) Processes(string, time.Duration) (string, error) {
	r.calls++
	return r.out, r.err
}

// testRunningRun runs the entry with args over runner and gives its exit code, stdout and stderr.
func testRunningRun(runner iface.AgentRunner, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return testRunningCmd(c, runner), out.String(), errs.String()
}

// If the entry turned the answer round, printed it in place of its exit code, or read ps for an info
// with no shell, a row goes red: bash reads only the exit code.
func TestTestRunningExitsOnTheAnswer(t *testing.T) {
	const info = `{"result":{"process_info":{"shell_pid":100}}}`
	ps := "  100 1 01:00 -zsh\n  300 100 05:00 make test\n"
	for _, tc := range []struct {
		name, info, ps string
		err            error
		code, calls    int
	}{
		{"make test under the pane's shell", info, ps, nil, 0, 1},
		{"make test under another shell", `{"result":{"process_info":{"shell_pid":500}}}`, ps, nil, 1, 1},
		{"a ps read that failed", info, ps, errors.New("ps failed"), 1, 1},
		{"no shell_pid", `{"result":{"process_info":{}}}`, ps, nil, 1, 0},
		{"an empty info, as a failed herdr read leaves it", "", ps, nil, 1, 0},
	} {
		r := &testRunningPs{out: tc.ps, err: tc.err}
		code, out, errs := testRunningRun(r, tc.info)
		if code != tc.code || out != "" || errs != "" || r.calls != tc.calls {
			t.Errorf("%s: code %d, stdout %q, stderr %q, %d ps read(s); want %d, nothing, %d read(s)",
				tc.name, code, out, errs, r.calls, tc.code, tc.calls)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage, reading no ps.
func TestTestRunningArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"{}", "extra"}} {
		r := &testRunningPs{}
		code, out, errs := testRunningRun(r, args...)
		// Written out here, not taken from test_running.go, so a change there goes red.
		want := "swarm: _test-running takes <process-info JSON>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want || r.calls != 0 {
			t.Errorf("_test-running %q: code %d, stdout %q, stderr %q, %d read(s); want %d, nothing, %q, none",
				args, code, out, errs, r.calls, exitUsage, want)
		}
	}
}
