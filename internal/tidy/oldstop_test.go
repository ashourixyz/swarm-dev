package tidy

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// oldstopTestRead is one ps read's answer.
type oldstopTestRead struct {
	ps  string
	err error
}

// oldstopTestWorld is a fake ps, a fake Procs and a fake sleep that log every call in one order. ps
// answers the reads in turn, the last one again once they run out. refuse is a pid whose signal fails.
type oldstopTestWorld struct {
	iface.Procs // nil: an Alive call would panic
	reads       []oldstopTestRead
	refuse      int
	log         []string
}

// oldstopTestStore is a store that holds the lead file alone, whose second read and each after it is then.
type oldstopTestStore struct {
	iface.Store
	first, then oldleadTestStore
	read        bool
}

func (s *oldstopTestStore) ReadFile(path string) ([]byte, error) {
	if s.read {
		return s.then.ReadFile(path)
	}
	s.read = true
	return s.first.ReadFile(path)
}

func (w *oldstopTestWorld) ps(columns string, bound time.Duration) (string, error) {
	w.log = append(w.log, "ps")
	if columns != oldleadPsColumns || bound != oldleadPsBound {
		w.log = append(w.log, "ps "+columns+" within "+bound.String())
	}
	r := w.reads[0]
	if len(w.reads) > 1 {
		w.reads = w.reads[1:]
	}
	return r.ps, r.err
}

func (w *oldstopTestWorld) Signal(pid int, sig iface.ProcSignal) error {
	name := map[iface.ProcSignal]string{iface.ProcTerm: "TERM", iface.ProcStop: "STOP", iface.ProcKill: "KILL", iface.ProcUsr1: "USR1"}[sig]
	w.log = append(w.log, name+" "+strconv.Itoa(pid))
	if pid == w.refuse {
		return errors.New("operation not permitted")
	}
	return nil
}

func (w *oldstopTestWorld) SignalGroup(pgid int, _ iface.ProcSignal) error {
	w.log = append(w.log, "group "+strconv.Itoa(pgid))
	return nil
}

func (w *oldstopTestWorld) sleep(d time.Duration) { w.log = append(w.log, "sleep "+d.String()) }

// oldstopTestRun is StopOldLeads over a lead file and w: what it printed, and its error.
func oldstopTestRun(st iface.Store, w *oldstopTestWorld) (string, error) {
	var out bytes.Buffer
	err := StopOldLeads(Deps{Store: st, Out: &out, Project: "/p", ProcessesWide: w.ps}, w, w.sleep)
	return out.String(), err
}

// oldstopTestWait is a wait --lead, 101, that a shell, 110, runs under the root of oldleadTestTree.
var oldstopTestWait = oldleadTestPs("110", "100", oldleadTestLater, "/bin/zsh -c run") +
	oldleadTestPs("101", "110", oldleadTestLater, "swarm.sh wait --lead 60000")

const oldstopTestShell = "    keep    110  other  " + oldleadKeepOther + "\n"

// The whole run over a tree with every kind of process: TERM alone, to each target alone, children first,
// with a ps read right before each and one after the wait. If the rule's kept processes, the root, the
// current lead's tree (900, 901) or a shared root's (200 to 202) were signalled, a parent went before its
// child, a read were shared between two signals, or another signal or a group's were sent, this goes red.
func TestStopOldLeadsSignals(t *testing.T) {
	rows := oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("both", "200", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestRoot)
	tree := oldleadTestTree +
		oldleadTestPs("101", "100", oldleadTestLater, "bash /plugin/bin/swarm.sh wait --lead 60000") +
		oldleadTestPs("102", "101", oldleadTestLater, oldleadTestBin) +
		oldleadTestPs("103", "100", oldleadTestLater, "swarm.sh merge https://github.com/o/r/pull/7") +
		oldleadTestPs("104", "103", oldleadTestLater, "sleep 5") +
		oldleadTestPs("105", "100", oldleadTestLater, "swarm.sh watch --epic e") +
		oldleadTestPs("106", "100", oldleadTestLater, "make test") +
		oldleadTestPs("200", "1", oldleadTestRoot, "claude daemon") +
		oldleadTestPs("201", "200", oldleadTestLater, "claude --resume x") +
		oldleadTestPs("202", "200", oldleadTestLater, "swarm.sh wait --lead")
	w := &oldstopTestWorld{reads: []oldstopTestRead{{ps: tree}, {ps: tree}, {ps: tree}, {ps: tree}, {ps: oldleadTestTree}}}
	got, err := oldstopTestRun(oldleadTestStore{text: rows}, w)
	want := oldstopHead + "  session old, pid 100:\n" +
		"    target  102  wait --lead  sent TERM\n    target  101  wait --lead  sent TERM\n" +
		"    keep    104  merge  a running merge\n    keep    103  merge  a running merge\n" +
		"    target  105  watch  sent TERM\n    keep    106  other  not a wait --lead or watch\n" +
		"  session both, pid 200: shared, so nothing under it is listed (another claude runs under it)\n"
	if err != nil || got != want {
		t.Errorf("StopOldLeads: error %v, printed:\n%s\nwant no error and:\n%s", err, got, want)
	}
	if log, want := strings.Join(w.log, ", "), "ps, ps, TERM 102, ps, TERM 101, ps, TERM 105, sleep 2s, ps"; log != want {
		t.Errorf("calls:\n%s\nwant:\n%s", log, want)
	}
}

// A target that the reads before its signal do not show to be the process listed, and still a target, gets
// no signal, and its line says why. If the first read alone decided it, a failed read's text were used, or
// the rule were not run again, 101 would get TERM. rows is the lead file by then, oldleadTestRows when unset.
func TestStopOldLeadsLeaves(t *testing.T) {
	list := oldleadTestTree + oldstopTestWait
	swap := func(from, to string) string {
		if strings.Count(list, from) != 1 {
			t.Fatalf("%q is in the list %d times, want once", from, strings.Count(list, from))
		}
		return strings.Replace(list, from, to, 1)
	}
	for _, c := range []struct {
		name string
		then oldstopTestRead
		why  string
		rows oldleadTestStore
	}{
		{"its start changed: a reused pid", oldstopTestRead{ps: swap("101  110 "+oldleadTestLater, "101  110 Sat Dec 26 11:00:01 2026")}, oldstopChanged, oldleadTestStore{}},
		{"its parent changed", oldstopTestRead{ps: swap("101  110 ", "101  100 ")}, oldstopChanged, oldleadTestStore{}},
		{"its parent's parent changed", oldstopTestRead{ps: swap("110  100 ", "110  1 ")}, oldstopChanged, oldleadTestStore{}},
		{"its parent is another process on the same pid", oldstopTestRead{ps: swap("110  100 "+oldleadTestLater, "110  100 Sat Dec 26 11:00:01 2026")}, oldstopChanged, oldleadTestStore{}},
		{"the root is another process on the same pid", oldstopTestRead{ps: swap("100  50 "+oldleadTestRoot, "100  50 "+oldleadTestLater)}, oldstopChanged, oldleadTestStore{}},
		{"the processes over it form a cycle", oldstopTestRead{ps: swap("110  100 ", "110  101 ")}, oldstopChanged, oldleadTestStore{}},
		{"it became a merge", oldstopTestRead{ps: swap("swarm.sh wait --lead 60000", "swarm.sh merge https://github.com/o/r/pull/7")}, oldstopChanged, oldleadTestStore{}},
		{"a merge started under it", oldstopTestRead{ps: list + oldleadTestPs("102", "101", oldleadTestLater, "swarm.sh merge u")}, oldstopChanged, oldleadTestStore{}},
		{"its parent became a merge", oldstopTestRead{ps: swap("/bin/zsh -c run", "swarm.sh merge u")}, oldstopChanged, oldleadTestStore{}},
		{"another claude started under the root, so it is shared", oldstopTestRead{ps: list + oldleadTestPs("102", "100", oldleadTestLater, "claude --resume x")}, oldstopChanged, oldleadTestStore{}},
		{"the current lead's process is gone, so the root may be its new one", oldstopTestRead{ps: swap("900  1 ", "999  1 ")}, oldstopChanged, oldleadTestStore{}},
		{"its session took the lead back", oldstopTestRead{ps: list}, oldstopChanged,
			oldleadTestStore{text: oldleadTestRows + strings.Replace(oldleadTestRow("old", "100", oldleadTestRoot), leadfile.KindClaim, leadfile.KindTakeBack, 1)}},
		{"it is gone", oldstopTestRead{ps: oldleadTestTree}, oldstopGone, oldleadTestStore{}},
		{"the read fails", oldstopTestRead{ps: list, err: errors.New("exit status 1")}, oldstopBlind, oldleadTestStore{}},
		{"the read times out", oldstopTestRead{ps: list, err: context.DeadlineExceeded}, oldstopBlind, oldleadTestStore{}},
		{"the read prints nothing", oldstopTestRead{}, oldstopBlind, oldleadTestStore{}},
		{"the lead file cannot be read again", oldstopTestRead{ps: list}, oldstopBlind, oldleadTestStore{err: errors.New("cut short")}},
	} {
		w := &oldstopTestWorld{reads: []oldstopTestRead{{ps: list}, c.then}}
		st := &oldstopTestStore{first: oldleadTestStore{text: oldleadTestRows}, then: c.rows}
		if c.rows.text == "" {
			st.then.text = oldleadTestRows
		}
		got, err := oldstopTestRun(st, w)
		want := oldstopHead + "  session old, pid 100:\n    target  101  wait --lead  " + c.why + "\n" + oldstopTestShell
		if err != nil || got != want {
			t.Errorf("%s: error %v, printed:\n%s\nwant no error and:\n%s", c.name, err, got, want)
		}
		if !slices.Equal(w.log, []string{"ps", "ps"}) {
			t.Errorf("%s: calls %q; want two ps reads and no signal", c.name, w.log)
		}
	}
}

// A target under a process whose start ps gives in no known form gets no signal, though nothing changed: two
// starts nobody could read do not say it is one process. If they compared as equal, 101 would get TERM.
func TestStopOldLeadsUnknownStart(t *testing.T) {
	list := oldleadTestTree + strings.Replace(oldstopTestWait, "110  100 "+oldleadTestLater, "110  100 Sa 26 Dez 11:00:00 2026", 1)
	w := &oldstopTestWorld{reads: []oldstopTestRead{{ps: list}}}
	got, err := oldstopTestRun(oldleadTestStore{text: oldleadTestRows}, w)
	want := oldstopHead + "  session old, pid 100:\n    target  101  wait --lead  " + oldstopUnknown + "\n" + oldstopTestShell
	if err != nil || got != want {
		t.Errorf("StopOldLeads: error %v, printed:\n%s\nwant no error and:\n%s", err, got, want)
	}
	if !slices.Equal(w.log, []string{"ps", "ps"}) {
		t.Errorf("calls %q; want two ps reads and no signal", w.log)
	}
}

// What the last read says of a target that got TERM. If a failed read read as an empty one, or a reused
// pid as the target, the line would be wrong. A signal that could not be sent is not called sent.
func TestStopOldLeadsAfter(t *testing.T) {
	list := oldleadTestTree + oldstopTestWait
	for _, c := range []struct {
		name   string
		last   oldstopTestRead
		refuse int
		why    string
	}{
		{"it is gone", oldstopTestRead{ps: oldleadTestTree}, 0, oldstopSent},
		{"it still runs", oldstopTestRead{ps: list}, 0, oldstopRuns},
		{"its pid is another process now", oldstopTestRead{ps: strings.Replace(list, "101  110 "+oldleadTestLater, "101  110 Sat Dec 26 11:00:01 2026", 1)}, 0, oldstopSent},
		{"the read fails", oldstopTestRead{ps: oldleadTestTree, err: errors.New("exit status 1")}, 0, oldstopSentBlind},
		{"the signal is refused", oldstopTestRead{ps: list}, 101, oldstopRefused},
	} {
		w := &oldstopTestWorld{reads: []oldstopTestRead{{ps: list}, {ps: list}, c.last}, refuse: c.refuse}
		got, err := oldstopTestRun(oldleadTestStore{text: oldleadTestRows}, w)
		want := oldstopHead + "  session old, pid 100:\n    target  101  wait --lead  " + c.why + "\n" + oldstopTestShell
		if err != nil || got != want {
			t.Errorf("%s: error %v, printed:\n%s\nwant no error and:\n%s", c.name, err, got, want)
		}
		calls := []string{"ps", "ps", "TERM 101", "sleep 2s", "ps"}
		if c.refuse != 0 {
			calls = calls[:3]
		}
		if !slices.Equal(w.log, calls) {
			t.Errorf("%s: calls %q, want %q", c.name, w.log, calls)
		}
	}
}

// No text of a command line reaches the output, for a target or a kept process. If a line printed the
// command, the token would show.
func TestStopOldLeadsPrintsNoCommandLine(t *testing.T) {
	const secret = " Authorization: token x"
	ps := strings.ReplaceAll(oldleadTestTree, "--resume old", "--resume old"+secret) +
		oldleadTestPs("101", "100", oldleadTestLater, "swarm.sh wait --lead"+secret) +
		oldleadTestPs("102", "100", oldleadTestLater, "curl -H"+secret)
	got, err := oldstopTestRun(oldleadTestStore{text: oldleadTestRows}, &oldstopTestWorld{reads: []oldstopTestRead{{ps: ps}}})
	want := oldstopHead + "  session old, pid 100:\n    target  101  wait --lead  sent TERM, still running\n    keep    102  other  not a wait --lead or watch\n"
	if err != nil || got != want {
		t.Errorf("StopOldLeads: error %v, printed:\n%s\nwant no error and:\n%s", err, got, want)
	}
}

// A lead file or a first ps read that fails is an error with nothing printed or signalled, and nobody
// superseded is one line and no ps read. If a cut-short first read were used, 101 would get TERM.
func TestStopOldLeadsReads(t *testing.T) {
	list, bad := oldleadTestTree+oldstopTestWait, errors.New("cut short")
	for _, c := range []struct {
		name     string
		st       oldleadTestStore
		ps       oldstopTestRead
		out, err string
		reads    int
	}{
		{"nobody superseded", oldleadTestStore{text: oldleadTestRow("new", "900", oldleadTestRoot)}, oldstopTestRead{ps: list}, oldstopNobody, "", 0},
		{"a lead file that fails", oldleadTestStore{err: bad}, oldstopTestRead{ps: list}, "", oldstopNoFile, 0},
		{"a ps cut short", oldleadTestStore{text: oldleadTestRows}, oldstopTestRead{ps: list, err: bad}, "", oldstopNoPs, 1},
		{"a ps that prints nothing", oldleadTestStore{text: oldleadTestRows}, oldstopTestRead{}, "", oldstopNoPs, 1},
	} {
		w := &oldstopTestWorld{reads: []oldstopTestRead{c.ps}}
		got, err := oldstopTestRun(c.st, w)
		said := ""
		if err != nil {
			said = err.Error()
		}
		if got != c.out || said != c.err || len(w.log) != c.reads {
			t.Errorf("%s: printed %q, error %q, calls %q; want %q, %q and %d ps reads", c.name, got, said, w.log, c.out, c.err, c.reads)
		}
	}
}
