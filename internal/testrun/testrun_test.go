package testrun

import (
	"errors"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// psRunner answers Processes with out and err, and records the columns and bound it was asked for.
// Its other methods are the nil interface's, so a call to one panics.
type psRunner struct {
	iface.AgentRunner
	out     string
	err     error
	calls   int
	columns string
	bound   time.Duration
}

func (r *psRunner) Processes(columns string, bound time.Duration) (string, error) {
	r.calls++
	r.columns, r.bound = columns, bound
	return r.out, r.err
}

// paneInfo is herdr pane process-info's answer for a pane whose shell is pid 100.
const paneInfo = `{"result":{"process_info":{"shell_pid":100}}}`

// tree is a ps read: the pane's shell 100 under a terminal 1, a claude 200 under it, then the
// command under test as pid 300, under claude. Another pane's shell 500 sits beside it.
func tree(command string) string {
	return "    1     0 10-00:00:00 /sbin/launchd\n" +
		"  100     1    01:00:00 -zsh\n" +
		"  200   100    01:00:00 claude\n" +
		"  300   200       05:00 " + command + "\n" +
		"  500     1    01:00:00 -bash\n"
}

// If the pattern lost an arm (make's check, gmake, a shell running the script, the script alone, go test) a
// run would read as none; if it took a word that only names a run, grep would hold a stall.
func TestRunningReadsTestRunsUnderThePane(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{"make test", true},
		{"make test JOBS=4", true},
		{"make TESTS=tests/x_test.sh test", true},
		{"gmake check", true},
		{"/usr/bin/make -j4 check", true},
		{"bash scripts/test.sh", true},
		{"/bin/bash -e /repo/scripts/test.sh tests/a_test.sh", true},
		{"scripts/test.sh", true},
		{"/repo/scripts/test.sh", true},
		{"go test", true},
		{"/usr/local/go/bin/go test ./...", true},
		{"go -C /repo test -run TestX ./cmd/swarm", true},
		{"go -C=/repo test ./...", true},
		{"go vet ./...", false},
		{"go tool test2json -t", false},
		{"go run ./cmd/x test", false},
		{"cargo test", false},
		{"grep 'go test' x", false},
		{"grep go test x", false}, // as ps prints it, without the quotes
		{"grep scripts/test.sh", false},
		{"cat test", false},
		{"make tests", false},
		{"make", false},
		{"python3 scripts/test.sh", false},
		{"bash scripts/test.shx", false},
	} {
		r := &psRunner{out: tree(tc.command)}
		if got := Running(paneInfo, r); got != tc.want {
			t.Errorf("Running() with %q under the pane = %v, want %v", tc.command, got, tc.want)
		}
	}
}

// If the walk stopped one parent short of the shell (counting claude's parent as the end), or took any
// ancestor for the shell, a run two levels down, or one in another pane, would read wrong.
func TestRunningWalksToThePanesShellOnly(t *testing.T) {
	ps := tree("make test") + "  600   500       05:00 make test\n"
	if !Under(100, ps) {
		t.Error("Under(100) missed the run two parents below the pane's shell")
	}
	other := tree("sleep 9") + "  600   500       05:00 make test\n"
	if Under(100, other) {
		t.Error("Under(100) took another pane's run for the pane's own")
	}
	if !Under(500, other) {
		t.Error("Under(500) missed the run under its own shell")
	}
	if Under(300, tree("make test")) {
		t.Error("Under(300) took the run for its own shell: the walk starts at the run's parent")
	}
}

// If the walk had no bound, a parent cycle (a ps read taken while pids were reused) would loop for
// good; a parent ps did not list ends it the same way.
func TestRunningEndsOnACycleOrAMissingParent(t *testing.T) {
	cycle := "  300   400  05:00 make test\n  400   300  05:00 sh\n  100     1  01:00 -zsh\n"
	done := make(chan bool, 1)
	go func() { done <- Under(100, cycle) }()
	select {
	case got := <-done:
		if got {
			t.Error("Under() on a parent cycle said a run is under the shell")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Under() did not end on a parent cycle")
	}
	if Under(100, "  300   999  05:00 make test\n  100     1  01:00 -zsh\n") {
		t.Error("Under() on a parent ps did not list said a run is under the shell")
	}
}

// If Running read ps with other columns, or no bound, the fields would shift or a hung ps would hang
// the wait; if it read ps with no shell to walk to, every caller would pay for a read it cannot use.
func TestRunningReadsPsOnceWithItsColumnsAndBound(t *testing.T) {
	r := &psRunner{out: tree("make test")}
	if !Running(paneInfo, r) {
		t.Fatal("Running() missed make test under the pane")
	}
	if r.calls != 1 || r.columns != "pid=,ppid=,etime=,command=" || r.bound != 10*time.Second {
		t.Errorf("Processes was called %d time(s) with %q and %v, want once with pid=,ppid=,etime=,command= and 10s",
			r.calls, r.columns, r.bound)
	}
	for _, info := range []string{"", "not json", `[]`, `{"result":{}}`, `{"result":{"process_info":{}}}`,
		`{"result":{"process_info":{"shell_pid":null}}}`, `{"result":{"process_info":{"shell_pid":"x"}}}`,
		`{"result":{"process_info":{"shell_pid":NaN}}}`, `{"result":{"process_info":{"shell_pid":Infinity}}}`,
		`{"result":"x"}`} {
		r := &psRunner{out: tree("make test")}
		if Running(info, r) || r.calls != 0 {
			t.Errorf("Running(%q) = true or read ps (%d call(s)); want no run and no read", info, r.calls)
		}
	}
}

// int() of the shell pid: a string, a float and a bool read as Python reads them, so a herdr that
// sent its pid as "100" or 100.0 still finds the run.
func TestRunningReadsTheShellPidAsIntDoes(t *testing.T) {
	for _, pid := range []string{`"100"`, `" 100 "`, `100.9`, `"1_00"`} {
		info := `{"result":{"process_info":{"shell_pid":` + pid + `}}}`
		if !Running(info, &psRunner{out: tree("make test")}) {
			t.Errorf("Running() with shell_pid %s missed the run under pid 100", pid)
		}
	}
	// true is int 1, launchd here: the run is under it, as Python's int(True) reads it.
	if !Running(`{"result":{"process_info":{"shell_pid":true}}}`, &psRunner{out: tree("make test")}) {
		t.Error("Running() with shell_pid true missed the run under pid 1")
	}
}

// A ps that fails, or prints bytes that are not UTF-8 (Python's text=True raised on them), is no run.
func TestRunningTakesAFailedOrBadPsReadAsNoRun(t *testing.T) {
	if Running(paneInfo, &psRunner{out: tree("make test"), err: errors.New("ps: exit 1")}) {
		t.Error("Running() on a failed ps read said a run")
	}
	if Running(paneInfo, &psRunner{out: tree("make test \xff")}) {
		t.Error("Running() on a ps read that is not UTF-8 said a run")
	}
}

// Python's white space, not Go's: a \v or a no-break space splits fields and ends a command as \s did,
// and a line split by \x1e (which splitlines ends a line on) is two lines.
func TestUnderReadsWhiteSpaceAsPythonDoes(t *testing.T) {
	if !Under(100, "  300\x1f100\u00a005:00 make\u3000test\u00a0\n") {
		t.Error("Under() missed a run whose fields and words are split by Python's white space")
	}
	if !Under(100, "  1 0 1:00 init\x1e  300 100 05:00 make test\n") {
		t.Error("Under() missed a run on a line splitlines starts at \\x1e")
	}
	if Under(100, "  300 100 05:00 make\x00test\n") {
		t.Error("Under() split a command on a NUL, which is no white space")
	}
}
