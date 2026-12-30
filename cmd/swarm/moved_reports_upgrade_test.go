package main

// The cases tests/upgrade_reads_test.sh held: upgrade's reads of Claude Code's list, herdr's list and an
// agent's pane cannot hold it for long, and it starts no more processes with more agents or stories.
// Each runs bin/swarm.sh's upgrade on upgrade_test.go's fixture.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// movedReportsUpgradeReadMs bounds each read where a stub hangs: far under the stub's 40 seconds.
const movedReportsUpgradeReadMs = "SWARM_UPGRADE_READ_MS=2000"

// movedReportsUpgradeOut is one upgrade's exit code, output and lines, and herdr.log after it.
type movedReportsUpgradeOut struct {
	code     int
	out, log string
	lines    []string
}

// movedReportsUpgradeRun runs upgrade e on the fixture after setup, its reads bounded and env added.
func movedReportsUpgradeRun(t *testing.T, setup func(*testing.T, *upgradeEntryTestFx), env ...string) (upgradeEntryTestFx, movedReportsUpgradeOut) {
	t.Helper()
	f := upgradeEntryTestSetup(t, setup)
	f.env = append(append(f.env, movedReportsUpgradeReadMs), env...)
	rc, out := f.run(t, "e")
	return f, movedReportsUpgradeOut{code: rc, out: out, log: f.log(), lines: strings.Split(strings.TrimRight(out, "\n"), "\n")}
}

// movedReportsUpgradeWant is what a run must leave: its exit code; a last line that matches tally; one
// line for each of want, at least one for cut, a line each cut read says, as a loaded machine can have
// more reads cut, and none for absent; and moved: lines for exactly the agents moved.
type movedReportsUpgradeWant struct {
	code         int
	tally, cut   string
	want, absent []string
	moved        []string
}

// check fails unless the run left what w says and each hung stub was ended before it woke. version is
// the one moved to.
func (o movedReportsUpgradeOut) check(t *testing.T, version string, w movedReportsUpgradeWant) {
	t.Helper()
	count := func(re string) int {
		n := 0
		for _, l := range o.lines {
			if regexp.MustCompile("^" + re + "$").MatchString(l) { // loose-match: ok each re is a literal of this file's
				n++
			}
		}
		return n
	}
	if last := o.lines[len(o.lines)-1]; o.code != w.code || !regexp.MustCompile("^"+w.tally+"$").MatchString(last) { // loose-match: ok tally is a literal of this file's
		t.Errorf("exit %d, last line %q; want %d, %q", o.code, last, w.code, w.tally)
	}
	if w.cut != "" && count(w.cut) == 0 {
		t.Errorf("no line matches %q", w.cut)
	}
	for _, re := range w.want {
		if n := count(re); n != 1 {
			t.Errorf("%d lines match %q; want 1", n, re)
		}
	}
	for _, re := range w.absent {
		if n := count(re); n != 0 {
			t.Errorf("%d lines match %q; want none", n, re)
		}
	}
	var got []string
	for _, l := range o.lines {
		if a, ok := strings.CutPrefix(l, "moved: "); ok {
			got = append(got, a)
		}
	}
	slices.Sort(got)
	var moved []string
	for _, a := range w.moved {
		moved = append(moved, a+": 0.21.0 to "+version)
	}
	if !slices.Equal(got, moved) {
		t.Errorf("moved: lines %q; want %q", got, moved)
	}
	if strings.Contains(o.log, "woke") {
		t.Error("a hung read ran on to its end; want it cut at its deadline")
	}
	if t.Failed() {
		t.Logf("the output:\n%s\nherdr.log:\n%s", o.out, o.log)
	}
}

// movedReportsUpgradeWhy is why an agent whose state read never answers is left.
const movedReportsUpgradeWhy = `its state read gave no answer [0-9]+ times in a row, over [0-9]+s`

// A read that hangs, and a state that never comes. If a read had no deadline, its stub would wake; if a
// cut were silent, its line would go. If will move: waited for Claude Code's list, it would follow the
// cut's line. If the bound on an agent that never answers were gone, it would hold the others, a review
// agent its builder, or a conductor its builders, to the end of the run's wait (90 s), as busy.
func TestMovedReportsUpgradeHungReads(t *testing.T) {
	t.Parallel()
	const cut, longWait = " did not answer within 2s, so ", "SWARM_UPGRADE_WAIT_MS=90000"
	three := []string{"b1", "b2", "conduct-e"}
	all := func(cut string, want ...string) movedReportsUpgradeWant {
		return movedReportsUpgradeWant{tally: `upgrade done: 3 moved, 0 left \(exit 0\)`, moved: three, cut: cut, want: want}
	}
	file := func(name, body string) func(*testing.T, *upgradeEntryTestFx) {
		return func(t *testing.T, f *upgradeEntryTestFx) { f.put(t, name, body) }
	}
	silent := func(session string) func(*testing.T, *upgradeEntryTestFx) { // Claude Code gives no status for it
		return func(t *testing.T, f *upgradeEntryTestFx) { f.session(t, session, "") }
	}
	for _, tc := range []struct {
		name, env string
		setup     func(*testing.T, *upgradeEntryTestFx)
		want      movedReportsUpgradeWant
		more      func(t *testing.T, f upgradeEntryTestFx, o movedReportsUpgradeOut)
	}{
		{name: "Claude Code's list hangs at the closed check", setup: file("claudehang", "1"),
			want: all("", "will move: conduct-e b1 b2", "claude agents --json"+cut+"the closed check skips no agent for a gone session",
				"Claude Code's list of its sessions did not answer within 2s before the first round, so the closed check skipped no agent for a gone session"),
			more: func(t *testing.T, _ upgradeEntryTestFx, o movedReportsUpgradeOut) {
				if strings.Index(o.out, "will move: ") > strings.Index(o.out, "claude agents --json") {
					t.Error("will move: follows the cut's line; want it first")
				}
				if !strings.Contains(o.log, "claude 1\n") {
					t.Error("Claude Code's list was not read, so no read hung")
				}
			}},
		{name: "Claude Code's list hangs on a round's read", setup: file("claudehang", "2"),
			want: all("claude agents --json" + cut + "this read of an agent's state is unknown")},
		{name: "herdr's list hangs at the first read", setup: file("listhang", ""),
			want: all("herdr agent list"+cut+"this read of it failed", "will move: not known, as herdr's agent list could not be read before the first round")},
		{name: "three done agents are each logged as they move", setup: file("status", "done"), want: all(""),
			more: func(t *testing.T, f upgradeEntryTestFx, o movedReportsUpgradeOut) {
				at, sum := strings.Index(o.out, "moved: conduct-e"), strings.Index(o.out, "conduct-e: 0.21.0 -> "+f.v)
				if at < 0 || at > sum {
					t.Errorf("conduct-e's moved: line is at %d and its summary at %d; want the moved: line first", at, sum)
				}
			}},
		{name: "an agent whose state never answers is left, and the rest move", setup: silent("s2"), env: longWait,
			want: movedReportsUpgradeWant{code: 1, tally: `upgrade done: 2 moved, 1 left \(exit 1\)`, moved: []string{"b1", "conduct-e"},
				want:   []string{`not moved: b2 \(` + movedReportsUpgradeWhy + `\)`, "b2: left on 0.21.0: " + movedReportsUpgradeWhy},
				absent: []string{".*still busy at the end of the wait.*"}}},
		{name: "a review agent left for no answer holds its builder no longer", env: longWait,
			setup: func(t *testing.T, f *upgradeEntryTestFx) {
				f.versions(t, upgradeFixtureOld, "review-b1")
				f.add(t, "my proj/.swarm/agents.tsv", "2026-10-22\treview\treview-b1\tclaude\tsonnet\thigh\tsr\n")
				f.edit(t, "claude.json", "}]", `},{"sessionId":"sr","status":""}]`)
			},
			want: movedReportsUpgradeWant{code: 1, tally: `upgrade done: 3 moved, 1 left \(exit 1\)`, moved: three,
				want: []string{`not moved: review-b1 \(` + movedReportsUpgradeWhy + `\)`}, absent: []string{".*its review agent review-b1 stayed busy.*"}}},
		{name: "a conductor whose state never answers is left unpaused, its builders with it", setup: silent("sc"), env: longWait,
			want: movedReportsUpgradeWant{code: 1, tally: `upgrade done: 0 moved, 3 left \(exit 1\)`,
				want: []string{`not moved: conduct-e \(` + movedReportsUpgradeWhy + `\)`, "b1: left on 0.21.0: its conductor's state read gave no answer",
					"b2: left on 0.21.0: its conductor's state read gave no answer"}},
			more: func(t *testing.T, f upgradeEntryTestFx, _ movedReportsUpgradeOut) {
				if _, err := os.Stat(f.p + "/.swarm/inbox/conduct-e.upgrade"); err == nil {
					t.Error("conduct-e's pause marker is still there; want it lifted")
				}
				if b, _ := os.ReadFile(f.p + "/.swarm/inbox/conduct-e.md"); strings.Count(string(b), "could not read your state") != 1 {
					t.Errorf("conduct-e's inbox holds %q; want it told once that its state could not be read", b)
				}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var env []string
			if tc.env != "" {
				env = []string{tc.env}
			}
			began := time.Now()
			f, o := movedReportsUpgradeRun(t, tc.setup, env...)
			o.check(t, f.v, tc.want)
			if took := time.Since(began); tc.env == longWait && took > 80*time.Second {
				t.Errorf("the run took %v; want it over well inside its 90 s wait", took)
			}
			if tc.more != nil {
				tc.more(t, f, o)
			}
		})
	}
}

// b2 reads busy, so its pane is read for an API error stop, and that read hangs. If it had no deadline,
// the stub would wake; if a cut read ended the rounds, no second pane read would come, or the run would
// not move b2 once it is idle.
func TestMovedReportsUpgradeHungPaneRead(t *testing.T) {
	t.Parallel()
	f := upgradeEntryTestSetup(t, func(t *testing.T, f *upgradeEntryTestFx) {
		f.session(t, "s2", "busy")
		f.put(t, "readhang", "")
	})
	f.env = append(f.env, movedReportsUpgradeReadMs)
	r := f.start(t, "e")
	for end := time.Now().Add(time.Minute); strings.Count("\n"+f.log(), "\nagent read ") < 2; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no second pane read in a minute; herdr.log:\n%s", f.log())
		}
	}
	tellMust(t, os.Remove(filepath.Join(f.h, "readhang")))
	list, err := os.ReadFile(filepath.Join(f.h, "claude.json"))
	tellMust(t, err)
	idle := filepath.Join(f.h, "claude.idle")
	tellMust(t, os.WriteFile(idle, []byte(strings.Replace(string(list), "busy", "idle", 1)), 0o644))
	tellMust(t, os.Rename(idle, filepath.Join(f.h, "claude.json")))
	rc, out := r.wait(t, upgradeEntryTestRun)
	o := movedReportsUpgradeOut{code: rc, out: out, log: f.log(), lines: strings.Split(strings.TrimRight(out, "\n"), "\n")}
	o.check(t, f.v, movedReportsUpgradeWant{tally: `upgrade done: 3 moved, 0 left \(exit 0\)`, moved: []string{"b1", "b2", "conduct-e"}})
}

// movedReportsUpgradeShims puts a shim before each program upgrade could start, the binary too, which logs
// "proc <name>" in herdr's log and runs it; and it sets every agent on this version, so the run moves none.
func movedReportsUpgradeShims(t *testing.T, f *upgradeEntryTestFx) {
	t.Helper()
	for _, p := range strings.Fields("python3 awk tr sed grep cat cut sort head tail wc perl cksum basename dirname mktemp") {
		if at, err := exec.LookPath(p); err == nil {
			f.stub(t, "shim/"+p, `echo "proc `+p+`" >> "$H/herdr.log"`+"\nexec \""+at+"\" \"$@\"\n")
		}
	}
	f.stub(t, "shim/swarm", `echo "proc swarm $1" >> "$H/herdr.log"`+"\nexec \""+os.Args[0]+"\" \"$@\"\n")
	f.pathFirst("shim")
	f.versions(t, f.v, "conduct-e", "b1", "b2", "x1")
	f.env = append(f.env, "SWARMDEV_BIN="+f.h+"/shim/swarm")
}

// movedReportsUpgradeCount runs upgrade behind the shims after setup, with no read's deadline near, and
// gives its output and herdr.log's lines.
func movedReportsUpgradeCount(t *testing.T, setup func(*testing.T, *upgradeEntryTestFx)) (string, []string) {
	t.Helper()
	f := upgradeEntryTestSetup(t, func(t *testing.T, f *upgradeEntryTestFx) {
		movedReportsUpgradeShims(t, f)
		setup(t, f)
	})
	f.env = append(f.env, "SWARM_UPGRADE_READ_MS=60000")
	rc, out := f.run(t)
	if last := upgradeEntryTestLast(out); rc != 0 || last != "upgrade done: 0 moved, 0 left (exit 0)" {
		t.Errorf("exit %d, last line %q; want 0 and nothing moved, in:\n%s", rc, last, out)
	}
	return out, strings.Split(f.log(), "\n")
}

// movedReportsUpgradeProcs is how many of lines are a shim's.
func movedReportsUpgradeProcs(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "proc ") {
			n++
		}
	}
	return n
}

// If the closed check started a process per agent, its window, from Claude Code's read to herdr's next
// list, would hold more with 9 more agents than with 1. If looking up each closed agent's story read the
// board per story, the run would start more with 30 more stories than with none. A run that logged no
// process at all would prove neither.
func TestMovedReportsUpgradeStartsNoMoreProcesses(t *testing.T) {
	t.Parallel()
	agents := func(t *testing.T, n int) int {
		_, log := movedReportsUpgradeCount(t, func(t *testing.T, f *upgradeEntryTestFx) {
			for i := range n {
				a := "a" + strconv.Itoa(i+1)
				f.agent(t, "many", "code", a, "w:"+a, "s"+a)
				f.versions(t, f.v, a)
			}
		})
		from := slices.Index(log, "claude 1")
		if from < 0 {
			t.Fatalf("Claude Code's list was not read:\n%s", strings.Join(log, "\n"))
		}
		to := slices.IndexFunc(log[from:], func(l string) bool { return strings.HasPrefix(l, "agent list") })
		if to < 0 {
			t.Fatalf("herdr's list was not read after Claude Code's:\n%s", strings.Join(log, "\n"))
		}
		if movedReportsUpgradeProcs(log) == 0 {
			t.Error("no shim logged a process, so the count proves nothing")
		}
		return movedReportsUpgradeProcs(log[from : from+to])
	}
	// Three closed builders: tab records whose panes herdr lists in none.
	stories := func(t *testing.T, n int) int {
		out, log := movedReportsUpgradeCount(t, func(t *testing.T, f *upgradeEntryTestFx) {
			for _, i := range []string{"1", "2", "3"} {
				f.add(t, "my proj/.swarm/agents.tsv", "2026-10-20\tcode\tgone"+i+"\tclaude\tsonnet\thigh\tsg"+i+"\n")
				f.add(t, "my proj/.swarm/state/many", "w:g"+i+" gone"+i+"\n")
			}
			for i := range n {
				f.story(t, "z"+strconv.Itoa(i+1), "epic: e\n")
			}
		})
		if !strings.Contains(out, "skipped (closed): gone1 gone2 gone3\n") {
			t.Errorf("no line skips the three closed builders in:\n%s", out)
		}
		return movedReportsUpgradeProcs(log)
	}
	for _, tc := range []struct {
		name      string
		count     func(*testing.T, int) int
		few, lots int
		most      int // how many more processes lots may start: under one an agent, or one a story
	}{{"agents", agents, 1, 9, 7}, {"stories", stories, 0, 30, 9}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			few, lots := tc.count(t, tc.few), tc.count(t, tc.lots)
			t.Logf("%d processes with %d more %s, %d with %d", few, tc.few, tc.name, lots, tc.lots)
			if lots-few > tc.most {
				t.Errorf("%d processes with %d more %s and %d with %d; want at most %d more", few, tc.few, tc.name, lots, tc.lots, tc.most)
			}
		})
	}
}

// The count above reads herdr.log up to a line that begins "agent list", so the fixture's herdr stub must
// write each line whole. If it wrote one in parts, a line another process appends beside it would land
// inside it, and a line here is neither: the appends run for as long as the stub is called.
func TestMovedReportsUpgradeHerdrStubLogsWholeLines(t *testing.T) {
	t.Parallel()
	const calls = 100
	f := upgradeEntryTestSetup(t, nil)
	path := filepath.Join(f.h, "herdr.log")
	stop, done := make(chan struct{}), make(chan error, 1)
	go func() {
		log, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		for err == nil {
			select {
			case <-stop:
				done <- log.Close()
				return
			default:
				_, err = log.WriteString("proc x\n")
				time.Sleep(10 * time.Microsecond)
			}
		}
		done <- err
	}()
	for range calls {
		cmd := exec.Command(filepath.Join(f.h, "bin", "herdr"), "agent", "list")
		cmd.Env = f.env
		if err := cmd.Run(); err != nil {
			t.Errorf("the herdr stub: %v", err)
			break
		}
	}
	close(stop)
	tellMust(t, <-done)
	whole := 0
	for _, l := range strings.Split(strings.TrimSuffix(f.log(), "\n"), "\n") {
		if l == "agent list " {
			whole++
		} else if l != "proc x" {
			t.Fatalf("herdr.log has the line %q; want each call's line whole", l)
		}
	}
	if whole < calls {
		t.Errorf("herdr.log has %d whole agent list lines; want %d", whole, calls)
	}
}
