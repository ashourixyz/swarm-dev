package leadstart

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/noagent"
)

// restartStore is the disk store with Alive faked: only the pids in alive run.
type restartStore struct {
	store.Files
	alive map[int]bool
}

func (s restartStore) Alive(pid int) bool { return s.alive[pid] }

// restartFixture is one project in a temp dir, a try func that answers try and counts its calls, and a
// start that records each RestartStart and the events.tsv it saw when it ran.
type restartFixture struct {
	deps     RestartDeps
	base     string // .swarm/lead/review-s.restart
	tries    int
	starts   []RestartStart
	seenLogs []string
}

func newRestartFixture(t *testing.T, try noagent.Try, alive map[int]bool) *restartFixture {
	t.Helper()
	t.Setenv("SWARM_FORBID_PROJECT", "")
	t.Setenv("HERDR_PANE_ID", "")
	project := t.TempDir()
	st := restartStore{alive: alive}
	f := &restartFixture{base: project + "/.swarm/lead/review-s.restart"}
	f.deps = RestartDeps{
		Store:  st,
		Events: events.New(st, project, t.TempDir(), &bytes.Buffer{}),
		Now:    func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) },
		Try: func(string) (noagent.Try, error) {
			f.tries++
			return try, nil
		},
		Start: func(s RestartStart) (int, error) {
			f.starts = append(f.starts, s)
			log, _ := os.ReadFile(project + "/" + events.LogFile)
			f.seenLogs = append(f.seenLogs, string(log))
			return 777, nil
		},
		Project:   project,
		Home:      "/plugin",
		PerReview: 3,
	}
	return f
}

func restartThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// restartCheck fails the test with what when ok is false.
func restartCheck(t *testing.T, ok bool, what string) {
	t.Helper()
	if !ok {
		t.Error(what)
	}
}

// restartMust stops the test on a setup error.
func restartMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// restartNone checks a Restart that started nothing: false, no start, and the lock there or gone.
func restartNone(t *testing.T, f *restartFixture, got, lock bool) {
	t.Helper()
	restartCheck(t, !got, "Restart gave true")
	restartCheck(t, len(f.starts) == 0, "something started")
	restartCheck(t, restartThere(f.base+".lock") == lock, "the lock is not as it should be")
}

const restartURL = "https://github.com/o/r/pull/1"

func TestRestartHeldLock(t *testing.T) {
	f := newRestartFixture(t, noagent.Try{Kind: "restart", N: 2}, nil)
	restartMust(t, os.MkdirAll(f.base+".lock", 0o755))

	restartNone(t, f, Restart(f.deps, "s", restartURL, 2), true) // another poll's lock is left to it
	restartCheck(t, f.tries == 0, "a held lock asked a try")
}

func TestRestartLivePid(t *testing.T) {
	f := newRestartFixture(t, noagent.Try{Kind: "restart", N: 2}, map[int]bool{4242: true})
	restartMust(t, os.MkdirAll(f.deps.Project+"/.swarm/lead", 0o755))
	restartMust(t, os.WriteFile(f.base+".pid", []byte("4242\n"), 0o644))

	restartNone(t, f, Restart(f.deps, "s", restartURL, 2), false)
	restartCheck(t, f.tries == 0, "a live restart asked a try")
}

func TestRestartStarts(t *testing.T) {
	f := newRestartFixture(t, noagent.Try{Kind: "restart", N: 2}, map[int]bool{4242: true})
	restartMust(t, os.MkdirAll(f.deps.Project+"/.swarm/lead", 0o755))
	restartMust(t, os.WriteFile(f.base+".pid", []byte("99\n"), 0o644)) // a pid that has ended

	if !Restart(f.deps, "s", restartURL, 2) || len(f.starts) != 1 {
		t.Fatalf("Restart did not start one: %d starts", len(f.starts))
	}
	want := RestartStart{
		Argv: []string{"bash", "/plugin/bin/swarm.sh", "review-agent", "s", restartURL},
		Env:  []string{"SWARM_START_TRY=2", "SWARM_PROJECT=" + f.deps.Project},
		Out:  f.base,
	}
	if !reflect.DeepEqual(f.starts[0], want) {
		t.Errorf("start = %+v, want %+v", f.starts[0], want)
	}
	if line := "2026-12-23T10:00:00Z\treview-agent:restart\ts\t-\tstarted (try 2 of 3)\n"; f.seenLogs[0] != line {
		t.Errorf("events.tsv when the start ran = %q, want the restart line %q first", f.seenLogs[0], line)
	}
	pid, err := os.ReadFile(f.base + ".pid")
	restartMust(t, err)
	restartCheck(t, string(pid) == "777\n", "the pid file holds "+string(pid))
	restartCheck(t, !restartThere(f.base+".lock"), "the lock is left")
}

func TestRestartOtherTry(t *testing.T) {
	for _, try := range []noagent.Try{{Kind: "restart", N: 3}, {Kind: "unclear", N: 2}, {}} {
		t.Run(try.Line(), func(t *testing.T) {
			f := newRestartFixture(t, try, nil)

			restartNone(t, f, Restart(f.deps, "s", restartURL, 2), false)
			restartCheck(t, !restartThere(f.deps.Project+"/"+events.LogFile), "a restart line was logged")
		})
	}
}

func TestRestartTryFails(t *testing.T) {
	f := newRestartFixture(t, noagent.Try{}, nil)
	f.deps.Try = func(string) (noagent.Try, error) { return noagent.Try{Kind: "restart", N: 2}, errors.New("unreadable") }

	restartNone(t, f, Restart(f.deps, "s", restartURL, 2), false)
}

func TestRestartStartFails(t *testing.T) {
	f := newRestartFixture(t, noagent.Try{Kind: "restart", N: 2}, nil)
	f.deps.Start = func(RestartStart) (int, error) { return 0, errors.New("no bash") }

	restartCheck(t, !Restart(f.deps, "s", restartURL, 2), "Restart gave true for a start that failed")
	restartCheck(t, !restartThere(f.base+".pid"), "a pid file was written")
	restartCheck(t, !restartThere(f.base+".lock"), "the lock is left")
}

func TestRestartAlive(t *testing.T) {
	st := restartStore{alive: map[int]bool{12: true}}
	dir := t.TempDir()
	cases := map[string]bool{"12\n": true, "12\n\n": true, "12": true, "13\n": false, " 12\n": false,
		"12\n34\n": false, "": false, "-12\n": false, "99999999999999999999999\n": false}
	for text, want := range cases {
		restartMust(t, os.WriteFile(dir+"/pid", []byte(text), 0o644))
		if got := restartAlive(st, dir+"/pid"); got != want {
			t.Errorf("restartAlive(%q) = %v, want %v", text, got, want)
		}
	}
	restartCheck(t, !restartAlive(st, dir+"/missing"), "a missing pid file reads as alive")
}
