package merge

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// These run bash's merge_lock (bin/lib/merge.sh) in a child beside TakeMergeLock on one lock, so each
// is seen to wait on the other. They have no skip: a merge.sh that defines no merge_lock fails them,
// and merge-switch deletes this file with the bash.

// mergeLockBashLib is the bash merge_lock lives in, from this package's folder.
const mergeLockBashLib = "../../bin/lib/merge.sh"

// mergeLockBashDriver sources merge.sh ($1) for the project $2 and takes o/r's lock on main, waiting
// up to $4 seconds. With $3 hold it prints `held <pid>`, holds the lock until the file $5 is there,
// frees it and prints `freed`; with $3 take it prints `took <the pid file>` and frees it. The look
// and the ends of a run are stubs: a refusal prints `refused: <line>` and exits 1.
const mergeLockBashDriver = `set -euo pipefail
PROJECT_DIR="$2"
source "$1"
declare -F merge_lock > /dev/null || { echo "$1 defines no merge_lock"; exit 3; }
merge_look() { echo "on 100"; }
merge_fail() { echo "refused: $1"; exit 1; }
merge_landed() { echo "landed: $1"; exit 1; }
SWARM_MERGE_LOCK_WAIT="$4"
merge_lock o/r main
case "$3" in
  hold) echo "held $$"; until [[ -e "$5" ]]; do sleep 0.05; done; rm -rf "${MERGE_LOCK}"; echo freed ;;
  take) echo "took $(cat "${MERGE_LOCK}/pid")"; rm -rf "${MERGE_LOCK}" ;;
esac
`

// mergeLockBash is the driver's command for project, under ctx, with the environment cut to PATH so
// no SWARM_ setting of the shell that runs the tests reaches it.
func mergeLockBash(t *testing.T, ctx context.Context, project, mode, wait, done string) *exec.Cmd {
	t.Helper()
	lib, err := filepath.Abs(mergeLockBashLib)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", mergeLockBashDriver, "bash", lib, project, mode, wait, done)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	return cmd
}

// mergeLockBashOpts is a Go take of the same lock as the driver's, as this test process.
func mergeLockBashOpts(project string, wait int, look func() (string, error)) MergeLockOpts {
	return MergeLockOpts{Project: project, Repo: "o/r", Base: "main", Pid: os.Getpid(), Wait: wait, Pidless: MergeLockPidless, Poll: 20, URL: mergeLockURL, Look: look}
}

// If Go's take did not wait on a lock bash holds, or did not take it once bash freed it, a Go merge
// and a bash one would merge into one base at once: red.
func TestMergeLockBashHoldsGoWaits(t *testing.T) {
	project := t.TempDir()
	lock := project + "/.swarm/merge-o-r-main.lock"
	done := project + "/done"
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := mergeLockBash(t, ctx, project, "hold", "0", done)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	lines := bufio.NewScanner(stdout)
	bashPid := strconv.Itoa(cmd.Process.Pid)
	if !lines.Scan() || lines.Text() != "held "+bashPid {
		t.Fatalf("bash's merge_lock: got %q, want %q", lines.Text(), "held "+bashPid)
	}

	var out, errOut bytes.Buffer
	naps, looks := 0, 0
	d := Deps{Store: store.Files{}, Now: time.Now, Stdout: &out, Stderr: &errOut, Sleep: func(time.Duration) {
		naps++
		if naps != 3 {
			return
		}
		// Three naps in, Go has waited on bash's lock; now bash frees it.
		if b, err := os.ReadFile(lock + "/pid"); err != nil || string(b) != bashPid+"\n" {
			t.Errorf("while Go waits, the lock's pid: got %q, %v; want bash's %s", b, err, bashPid)
		}
		mergeLockWrite(t, done, "")
		if !lines.Scan() || lines.Text() != "freed" {
			t.Errorf("bash's free: got %q, want freed", lines.Text())
		}
	}}
	got := TakeMergeLock(d, mergeLockBashOpts(project, 1000, func() (string, error) { looks++; return "on 100", nil }), "")
	if got != (MergeLockTake{Path: lock, Left: "100"}) || naps != 3 || looks != 2 || out.Len() != 0 {
		t.Errorf("Go's take after bash's: got %+v, %d naps, %d looks and %q; want the lock after 3 naps and 2 looks, with no takeover", got, naps, looks, out.String())
	}
	if b, err := os.ReadFile(lock + "/pid"); err != nil || string(b) != strconv.Itoa(os.Getpid())+"\n" {
		t.Errorf("Go's lock's pid: got %q, %v; want %d", b, err, os.Getpid())
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("bash's hold ended with %v", err)
	}
}

// If bash's take and Go's did not read a lock the other holds alike, or refused it in other words, a
// Go merge's lock would not hold a bash one off: red.
func TestMergeLockGoHoldsBashRefuses(t *testing.T) {
	project := t.TempDir()
	lock := project + "/.swarm/merge-o-r-main.lock"
	var out bytes.Buffer
	d := Deps{Store: store.Files{}, Now: time.Now, Sleep: func(time.Duration) {}, Stdout: &out, Stderr: &out}
	held := TakeMergeLock(d, mergeLockBashOpts(project, 0, nil), "")
	if held != (MergeLockTake{Path: lock}) {
		t.Fatalf("Go's take of a free lock: got %+v", held)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	got, err := mergeLockBash(t, ctx, project, "take", "0", "").CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("bash's take of Go's lock: got %q and %v, want a refusal and exit 1", got, err)
	}
	other := mergeLockBashOpts(project, 0, nil)
	other.Pid++
	want := "refused: " + TakeMergeLock(d, other, "").Refusal + "\n"
	if string(got) != want || !strings.Contains(want, "(pid "+strconv.Itoa(os.Getpid())+")") {
		t.Errorf("bash's refusal: got %q, want Go's %q, naming Go's pid %d", got, want, os.Getpid())
	}

	FreeMergeLock(d, held.Path)
	got, err = mergeLockBash(t, ctx, project, "take", "0", "").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(got), "took ") {
		t.Errorf("bash's take once Go freed the lock: got %q and %v, want took", got, err)
	}
}
