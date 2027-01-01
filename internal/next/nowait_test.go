package next

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"
)

// The files the tests name, as the wiring hands them in.
const (
	nowaitTestSeen   = "/p/.swarm/lead/seen"
	nowaitTestPid    = "/p/.swarm/lead/pid"
	nowaitTestEvents = "/p/.swarm/events.tsv"
	nowaitTestPane   = "w:1"
	nowaitTestOther  = "w:2"
	nowaitTestPid42  = 42
)

// nowaitTestNow is the tests' fixed time.
var nowaitTestNow = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

// nowaitTestWindow is NoWaitMinutes as a duration.
var nowaitTestWindow = time.Duration(NoWaitMinutes) * time.Minute

// nowaitTestStore is a fake store: files with their bytes and mtimes, a failure per path, and the
// pids that run. It counts its tail reads and the bytes they asked for.
type nowaitTestStore struct {
	files  map[string][]byte
	mtimes map[string]time.Time
	fail   map[string]error
	alive  map[int]bool
	asked  []int64
}

// nowaitTestInfo is a file's stat: its mtime alone.
type nowaitTestInfo struct{ mtime time.Time }

func (i nowaitTestInfo) Name() string       { return "f" }
func (i nowaitTestInfo) Size() int64        { return 0 }
func (i nowaitTestInfo) Mode() fs.FileMode  { return 0o644 }
func (i nowaitTestInfo) ModTime() time.Time { return i.mtime }
func (i nowaitTestInfo) IsDir() bool        { return false }
func (i nowaitTestInfo) Sys() any           { return nil }

func (s *nowaitTestStore) Stat(p string) (fs.FileInfo, error) {
	if err := s.fail[p]; err != nil {
		return nil, err
	}
	if _, ok := s.files[p]; !ok {
		return nil, fs.ErrNotExist
	}
	return nowaitTestInfo{s.mtimes[p]}, nil
}

func (s *nowaitTestStore) ReadFile(p string) ([]byte, error) {
	if err := s.fail[p]; err != nil {
		return nil, err
	}
	b, ok := s.files[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (s *nowaitTestStore) ReadTail(p string, n int64) ([]byte, int64, error) {
	s.asked = append(s.asked, n)
	b, err := s.ReadFile(p)
	if err != nil {
		return nil, 0, err
	}
	size := int64(len(b))
	if n < size {
		return b[size-n:], size, nil
	}
	return b, size, nil
}

func (s *nowaitTestStore) Alive(pid int) bool { return s.alive[pid] }

// nowaitTestEvent is an events.tsv line at age before now, from pane.
func nowaitTestEvent(age time.Duration, kind, pane string) string {
	return nowaitTestNow.Add(-age).Format(time.RFC3339) + "\t" + kind + "\ts\t" + pane + "\tok\n"
}

// nowaitTestCase is one case's board: seen's age (0 for no seen file), events.tsv, the pid file, the
// live pids, ps's answer and the caller's pane.
type nowaitTestCase struct {
	seen   time.Duration
	events string
	pid    string
	alive  bool
	ps     string
	psErr  error
	pane   string
	fail   map[string]error
}

// run is NoWait over the case, with the ps calls it made.
func (c nowaitTestCase) run() (line string, psCalls int, st *nowaitTestStore, err error) {
	st = &nowaitTestStore{files: map[string][]byte{}, mtimes: map[string]time.Time{}, fail: c.fail, alive: map[int]bool{}}
	if c.seen != 0 {
		st.files[nowaitTestSeen] = []byte("\n")
		st.mtimes[nowaitTestSeen] = nowaitTestNow.Add(-c.seen)
	}
	if c.events != "" {
		st.files[nowaitTestEvents] = []byte(c.events)
	}
	if c.pid != "" {
		st.files[nowaitTestPid] = []byte(c.pid)
	}
	st.alive[nowaitTestPid42] = c.alive
	line, err = NoWait(NoWaitDeps{Store: st, SeenFile: nowaitTestSeen, PidFile: nowaitTestPid,
		EventsFile: nowaitTestEvents, Pane: c.pane, Now: nowaitTestNow,
		Command: func(pid int) (string, error) {
			psCalls++
			if pid != nowaitTestPid42 {
				return "", fmt.Errorf("ps of pid %d, want %d", pid, nowaitTestPid42)
			}
			return c.ps, c.psErr
		}})
	return line, psCalls, st, err
}

// nowaitTestLine is the line for an age of whole minutes.
func nowaitTestLine(min int) string {
	return fmt.Sprintf("no-wait: no swarm.sh wait --lead has run for %d min, exit: swarm.sh wait --lead, in the background", min)
}

// If the age check went (a line on any stale-looking board, or never), the pid check went (a line
// beside a running wait --lead), a dead pid were read with ps, or a missing seen file gave the line
// (a lead that never ran wait --lead, which /swarm-dev:swarm starts anyway), a case here goes red. Each case's
// seen file and the caller pane's newest event are the same age unless the case says otherwise.
func TestNoWaitLine(t *testing.T) {
	stale := nowaitTestWindow + time.Second
	fresh := nowaitTestWindow - time.Second
	waitCmd := "bash /plugin/bin/swarm.sh wait --lead"
	for _, c := range []struct {
		name    string
		c       nowaitTestCase
		want    string
		wantPs  int
		wantErr bool
	}{
		{"no pid file, both N min + 1 s old", nowaitTestCase{seen: stale, events: nowaitTestEvent(stale, "merge", nowaitTestPane), pane: nowaitTestPane},
			nowaitTestLine(NoWaitMinutes), 0, false},
		{"no pid file, both N min - 1 s old", nowaitTestCase{seen: fresh, events: nowaitTestEvent(fresh, "merge", nowaitTestPane), pane: nowaitTestPane},
			"", 0, false},
		{"seen N min - 1 s old, the event stale", nowaitTestCase{seen: fresh, events: nowaitTestEvent(stale, "merge", nowaitTestPane), pane: nowaitTestPane},
			"", 0, false},
		{"a live wait --lead", nowaitTestCase{seen: stale, events: nowaitTestEvent(stale, "merge", nowaitTestPane), pane: nowaitTestPane,
			pid: "42\n", alive: true, ps: waitCmd}, "", 1, false},
		{"a live pid running another command", nowaitTestCase{seen: stale, events: nowaitTestEvent(stale, "merge", nowaitTestPane), pane: nowaitTestPane,
			pid: "42\n", alive: true, ps: "vim notes.md"}, nowaitTestLine(NoWaitMinutes), 1, false},
		{"a dead pid", nowaitTestCase{seen: stale, events: nowaitTestEvent(stale, "merge", nowaitTestPane), pane: nowaitTestPane,
			pid: "42\n", alive: false, ps: waitCmd}, nowaitTestLine(NoWaitMinutes), 0, false},
		{"a pid file holding no pid", nowaitTestCase{seen: stale, pane: nowaitTestPane, pid: "x\n", alive: true, ps: waitCmd},
			nowaitTestLine(NoWaitMinutes), 0, false},
		{"no seen file", nowaitTestCase{events: nowaitTestEvent(time.Hour, "merge", nowaitTestPane), pane: nowaitTestPane}, "", 0, false},
		{"a failed ps read", nowaitTestCase{seen: stale, pane: nowaitTestPane, pid: "42\n", alive: true, psErr: errors.New("ps cut at 5 s")},
			"", 1, true},
		{"a failed events read", nowaitTestCase{seen: stale, pane: nowaitTestPane, fail: map[string]error{nowaitTestEvents: errors.New("EIO")}},
			"", 0, true},
		{"a failed seen stat", nowaitTestCase{seen: stale, pane: nowaitTestPane, fail: map[string]error{nowaitTestSeen: errors.New("EACCES")}},
			"", 0, true},
		{"no HERDR_PANE_ID: a fresh event does not count, stale seen gives the line",
			nowaitTestCase{seen: stale, events: nowaitTestEvent(time.Minute, "main-ci", "-"), fail: map[string]error{nowaitTestEvents: errors.New("not read")}},
			nowaitTestLine(NoWaitMinutes), 0, false},
		{"no HERDR_PANE_ID: fresh seen gives none", nowaitTestCase{seen: fresh}, "", 0, false},
		{"the age is seen's, in whole minutes", nowaitTestCase{seen: 47*time.Minute + 59*time.Second, pane: nowaitTestPane},
			nowaitTestLine(47), 0, false},
		// The long-turn case: a merge from the caller's pane ended a minute ago.
		{"seen N + 10 min old, a main-ci line from the caller's pane 1 min old",
			nowaitTestCase{seen: nowaitTestWindow + 10*time.Minute, pane: nowaitTestPane,
				events: nowaitTestEvent(nowaitTestWindow+10*time.Minute, "merge", nowaitTestPane) + nowaitTestEvent(time.Minute, "main-ci", nowaitTestPane)},
			"", 0, false},
		{"seen N + 10 min old, a main-ci line from another pane 1 min old",
			nowaitTestCase{seen: nowaitTestWindow + 10*time.Minute, pane: nowaitTestPane,
				events: nowaitTestEvent(nowaitTestWindow+10*time.Minute, "merge", nowaitTestPane) + nowaitTestEvent(time.Minute, "main-ci", nowaitTestOther)},
			nowaitTestLine(NoWaitMinutes + 10), 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			line, ps, _, err := c.c.run()
			if line != c.want || ps != c.wantPs || (err != nil) != c.wantErr {
				t.Errorf("NoWait = %q, %v, %d ps reads; want %q, error %v, %d ps reads", line, err, ps, c.want, c.wantErr, c.wantPs)
			}
		})
	}
}

// If the events read took the whole file, or stopped before the window's start, a big events.tsv
// would cost each next its whole size, or a pane event just inside the window would be missed: this
// goes red. A pane event 14 min old sits under a full first tail of newer lines from another pane,
// so the read must grow once; one 16 min old sits under them too, but past the window's first line
// older than the cutoff, so the read stops there without reaching it.
func TestNoWaitReadsOnlyTheWindow(t *testing.T) {
	var filler strings.Builder
	for filler.Len() < 2*noWaitTailFirst {
		filler.WriteString(nowaitTestEvent(time.Minute, "lead-woken", nowaitTestOther))
	}
	var old strings.Builder
	for old.Len() < 64*noWaitTailFirst {
		old.WriteString(nowaitTestEvent(2*time.Hour, "story", nowaitTestPane))
	}
	inside := old.String() + nowaitTestEvent(14*time.Minute, "merge", nowaitTestPane) + filler.String()
	c := nowaitTestCase{seen: time.Hour, pane: nowaitTestPane, events: inside}
	line, _, st, err := c.run()
	if line != "" || err != nil {
		t.Errorf("a pane event 14 min old under %d bytes of newer lines: %q, %v; want none", filler.Len(), line, err)
	}
	size := int64(len(inside))
	for _, n := range st.asked {
		if n >= size {
			t.Errorf("a tail read asked for %d bytes of a %d-byte file, want less than the whole", n, size)
		}
	}
	if len(st.asked) < 2 {
		t.Errorf("tail reads %v; want the first tail grown once", st.asked)
	}
	outside := old.String() + nowaitTestEvent(16*time.Minute, "merge", nowaitTestPane) + filler.String()
	c.events = outside
	line, _, st, err = c.run()
	if line != nowaitTestLine(60) || err != nil {
		t.Errorf("a pane event 16 min old: %q, %v; want the line", line, err)
	}
	for _, n := range st.asked {
		if n >= int64(len(outside)) {
			t.Errorf("a tail read asked for %d bytes of a %d-byte file, want less than the whole", n, len(outside))
		}
	}
}

// nowaitTestOwn is next's own events.tsv line for the no-wait: line, at age before now from the caller's
// pane, spelled out as flow reads it.
func nowaitTestOwn(age time.Duration) string {
	return nowaitTestNow.Add(-age).Format(time.RFC3339) + "\tlead-woken\t-\t" + nowaitTestPane + "\tok (no-wait) ~~ version=0.53.0\n"
}

// The event next logs comes from the lead's own pane. If it counted as the lead's work, the line would
// hide itself for the next 15 minutes: this goes red. Another lead-woken line from that pane still counts.
func TestNoWaitLineOutlivesItsOwnEvent(t *testing.T) {
	c := nowaitTestCase{seen: time.Hour, pane: nowaitTestPane, events: nowaitTestOwn(time.Minute)}
	if line, _, _, err := c.run(); line != nowaitTestLine(60) || err != nil {
		t.Errorf("a minute after the line's own event: %q, %v; want the line", line, err)
	}
	c.events = nowaitTestEvent(time.Minute, "lead-woken", nowaitTestPane)
	if line, _, _, err := c.run(); line != "" || err != nil {
		t.Errorf("a minute after another lead-woken line from the pane: %q, %v; want none", line, err)
	}
}

// One event for each stop of the watch: an event since seen's last write is this stop's, and one from
// before it was another's. If the compare with seen went, a second stop would never log.
func TestNoWaitLogged(t *testing.T) {
	for _, c := range []struct {
		name   string
		events string
		want   bool
	}{
		{"no events.tsv", "", false},
		{"this stop's event", nowaitTestOwn(40 * time.Minute), true},
		{"this stop's event under later work", nowaitTestOwn(40*time.Minute) + nowaitTestEvent(20*time.Minute, "merge", nowaitTestPane), true},
		{"an earlier stop's event", nowaitTestOwn(2 * time.Hour), false},
		{"another lead-woken line", nowaitTestEvent(40*time.Minute, "lead-woken", nowaitTestPane), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, st, _ := nowaitTestCase{seen: time.Hour, events: c.events}.run()
			if got, err := NoWaitLogged(st, nowaitTestSeen, nowaitTestEvents); got != c.want || err != nil {
				t.Errorf("NoWaitLogged = %v, %v; want %v", got, err, c.want)
			}
		})
	}
	_, _, st, _ := nowaitTestCase{seen: time.Hour, fail: map[string]error{nowaitTestEvents: errors.New("EIO")}}.run()
	if _, err := NoWaitLogged(st, nowaitTestSeen, nowaitTestEvents); err == nil {
		t.Error("a failed events read gave no error")
	}
}
