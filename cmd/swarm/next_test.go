package main

// These tests cover next.go's own wiring: the board snapshot every reader reads through, the bash
// kinds it parses (beside next_arms_test.go's, which run the arm itself), and the report cache's
// setting. The shell tests drive next, _step and the forms through swarm.sh.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// nextTestWrite writes body to path, making its folder.
func nextTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If next read a board file as it is when a reader asks, not as the snapshot took it at the run's
// start, an edit made during the run (another swarm.sh's board write) would show halfway through one
// next, and the step and the lines after it would read two boards: this goes red. A file the snapshot
// did not take reads as it is now, and one it took that is gone reads as gone. A state file reads as
// it was when the run began, there or not, for its stat and its test too, as the state reader stats it.
func TestNextSnapReadsTheBoardAsItWas(t *testing.T) {
	root := t.TempDir()
	board, project := filepath.Join(root, "proj", "docs"), filepath.Join(root, "proj")
	story := filepath.Join(board, "stories", "a.md")
	state := filepath.Join(project, ".swarm", "board-state", "stories", "a")
	epic := filepath.Join(board, "epics", "e.md")
	nextTestWrite(t, story, "---\nstatus: ready\n---\n")
	nextTestWrite(t, state, "status: review\n")
	nextTestWrite(t, epic, "---\nstatus: active\n---\n")
	gone := filepath.Join(project, ".swarm", "board-state", "epics", "e")
	snap := nextTakeSnap(store.Files{}, board, project)
	nextTestWrite(t, gone, "status: done\n") // a state file another swarm.sh writes during the run
	if _, err := snap.Stat(gone); !errors.Is(err, os.ErrNotExist) || snap.IsFile(gone) {
		t.Errorf("a state file written after the snapshot: Stat %v, IsFile %v; want not there", err, snap.IsFile(gone))
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if fi, err := snap.Stat(state); err != nil || !fi.Mode().IsRegular() || !snap.IsFile(state) {
		t.Errorf("a state file removed after the snapshot: Stat %v, %v; want the file the run began with", fi, err)
	}
	if err := os.Remove(epic); err != nil {
		t.Fatal(err)
	}
	if got, err := snap.ReadFile(epic); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an epic file deleted after the snapshot reads %q, %v; want gone, as board_snap_read leaves it", got, err)
	}
	nextTestWrite(t, epic, "---\nstatus: active\n---\n")
	nextTestWrite(t, story, "---\nstatus: done\n---\n")
	nextTestWrite(t, state, "status: done\n")
	nextTestWrite(t, epic, "---\nstatus: later\n---\n")
	later := filepath.Join(board, "stories", "b.md")
	nextTestWrite(t, later, "---\nstatus: blocked\n---\n")
	for path, want := range map[string]string{
		story: "---\nstatus: ready\n---\n", state: "status: review\n", epic: "---\nstatus: active\n---\n",
		later: "---\nstatus: blocked\n---\n",
	} {
		got, err := snap.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("ReadFile(%s) = %q, %v; want %q", path, got, err, want)
		}
	}
}

// If a kind's answer were read past a record it does not print, or a short or missing one were taken
// for an answer, a broken bash read would pass as a real one (a queued read for another conductor, a
// records read with no yes or no): this goes red.
func TestNextArmsKinds(t *testing.T) {
	queued, err := nextArmsQueuedRead(nextArmsCanned("name\ta\nqueued\tq1\nqueued\tq2\nname\tb\n", 0), []string{"a", "b"})
	if err != nil || len(queued) != 2 || !slices.Equal(queued[0], []string{"q1", "q2"}) || len(queued[1]) != 0 {
		t.Errorf("queued = %q, %v", queued, err)
	}
	records, err := nextArmsRecordsRead(nextArmsCanned("records\tscope-e\tyes\nrecords\tscope-f\tno\n", 0), []string{"scope-e", "scope-f"})
	if err != nil || !slices.Equal(records, []bool{true, false}) {
		t.Errorf("records = %v, %v", records, err)
	}
	costs, err := nextArmsCostsRead(nextArmsCanned("costs\t/a.md\t (costs money)\ncosts\t/b.md\t\n", 0), []string{"/a.md", "/b.md"})
	if err != nil || !slices.Equal(costs, []string{" (costs money)", ""}) {
		t.Errorf("costs = %q, %v", costs, err)
	}
	red, err := nextArmsRedRead(nextArmsCanned("red\tabc\to/r\tmain\tci\nno-agent-exit\t2\nexclude\t:(exclude)docs/\n", 0))
	if err != nil || red.Red == nil || red.Red.Sha != "abc" || red.NoAgentExit != 2 || !slices.Equal(red.Excludes, []string{":(exclude)docs/"}) {
		t.Errorf("red = %+v, %v", red, err)
	}
	refusals := map[string]error{
		"a queued for another name": func() error { _, err := nextArmsQueuedRead(nextArmsCanned("name\tb\n", 0), []string{"a"}); return err }(),
		"a queued line before a name": func() error {
			_, err := nextArmsQueuedRead(nextArmsCanned("queued\tq\nname\ta\n", 0), []string{"a"})
			return err
		}(),
		"a records of maybe": func() error {
			_, err := nextArmsRecordsRead(nextArmsCanned("records\tx\tmaybe\n", 0), []string{"x"})
			return err
		}(),
		"a costs for another file": func() error {
			_, err := nextArmsCostsRead(nextArmsCanned("costs\t/b.md\t\n", 0), []string{"/a.md"})
			return err
		}(),
	}
	for name, err := range refusals {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := nextArmsQueuedRead(nextArmsCanned("", bridgeCutExit), []string{"a"}); !errors.Is(err, errNextArmsCut) {
		t.Errorf("a cut queued: %v; want errNextArmsCut", err)
	}
}

// If the report cache's setting were read another way than bash's REPORT_CACHE_SECONDS (90 unless a
// whole number, 0 off), next would keep answers bash would not, or read every repo again where bash
// kept one: this goes red.
func TestNextReportCacheSetting(t *testing.T) {
	w := &nextWire{c: &call{frame: frame{project: "/p"}}}
	for _, c := range []struct {
		value, age string
		on         bool
	}{
		{"", "90", true}, {"x", "90", true}, {"2.5", "90", true}, {"15", "15", true}, {"0", "0", false}, {"00", "0", false},
	} {
		t.Setenv(nextCacheEnv, c.value)
		dir, age, on := w.reportCache()
		if age != c.age || on != c.on || (on && dir != "/p"+nextCacheDir) {
			t.Errorf("SWARM_REPORT_CACHE_SECONDS=%q: %q %q %v; want age %q on %v", c.value, dir, age, on, c.age, c.on)
		}
	}
}

// If a queued read that gave no answer left the count conduct_ready's cut check reads as it was, or one
// the deadline cut were not named in the skip file, this goes red. The pane and claude reads a start
// rests on are next_agents_test.go's.
func TestNextFailedReadsMoveTheCuts(t *testing.T) {
	skip := filepath.Join(t.TempDir(), "skip")
	w := nextGreenWire(skip, "", 1)
	if n, err := w.cuts(); err != nil || n != 0 {
		t.Fatalf("cuts before = %d, %v; want 0", n, err)
	}
	w.conductorsQueued()
	if n, err := w.cuts(); err != nil || n != 1 {
		t.Errorf("cuts after a failed queued read = %d, %v; want 1", n, err)
	}
	w = nextGreenWire(skip, "", bridgeCutExit)
	w.conductorsQueued()
	if n, err := w.cuts(); err != nil || n != 2 {
		t.Errorf("cuts after a cut queued read = %d, %v; want 2 (its name, and the failed read)", n, err)
	}
	if got, err := os.ReadFile(skip); err != nil || string(got) != "_next-reads queued\n" {
		t.Errorf("skip file = %q, %v; want the cut read named", got, err)
	}
}

// reportwindowFor is a report window far from its deadline whose skip file is skip.
func reportwindowFor(skip string) reportwindow.Window {
	return reportwindow.Window{Seconds: 30, End: "9999999999.000", SkipFile: skip}
}

// If an HLD whose grants: line fails to parse still granted the merge it names, a story under it
// would stay a review agent's to merge under merge = human, where granted_merge granted nothing and
// left it to the user: this goes red. A grants: line that parses grants merge.
func TestNextGrantsThatFailGrantNothing(t *testing.T) {
	for _, c := range []struct {
		grants string
		want   bool
	}{{"[merge, bogus]", false}, {"[merge]", true}} {
		root := t.TempDir()
		nextTestWrite(t, filepath.Join(root, "docs", "hld", "h.md"), "---\nstatus: agreed\ngrants: "+c.grants+"\n---\n\n# h\n")
		nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\nhld: h\n---\n\n# e\n")
		nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nstatus: review\nkind: code\nepic: e\n---\n\n# s\n")
		c0 := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
			frame: frame{project: root, board: filepath.Join(root, "docs")}}
		w, err := newNextWire(c0, nextMode{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := w.holds().NoAgentGranted("s")
		if got != c.want || (c.want && err != nil) {
			t.Errorf("grants: %s: granted %v (%v); want %v", c.grants, got, err, c.want)
		}
	}
}

// If next or _step read origin's tags through anything but the real git in the project, or the stage
// step and the release arm each read them on their own, a tag only this clone has could open a stage
// or name a release that merge --release refuses, and one run could ask origin twice: this goes red.
// The wire is built as nextCmd builds it (its window started after the wire) and as nextStepWork does
// (no window): both hand the stage step and the release arm one read, over git.Repo in the project,
// kept in the real store, bounded by the report's deadline under next and by none of its own under
// _step.
func TestNextOriginTagsWiring(t *testing.T) {
	t.Setenv(nextEnvSeconds, "240")
	for _, tc := range []struct {
		name   string
		window bool
	}{{"next", true}, {"_step", false}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			c0 := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
				frame: frame{project: root, board: filepath.Join(root, "docs"), boardInRepo: true}}
			w, err := newNextWire(c0, nextMode{snap: true})
			if err != nil {
				t.Fatal(err)
			}
			defer w.close(false)
			if tc.window {
				w.startWindow(false)
			}
			st, rd := w.stage().Tags, w.releaseDeps(nil).Tags
			if st == nil || st != rd {
				t.Fatalf("the stage step reads %p and the release arm %p, want one read for both", st, rd)
			}
			if _, real := st.Repo.(git.Repo); !real || st.ProjectDir != root || st.Store != iface.Store(w.base) || st.Clock == nil {
				t.Errorf("the read runs %T in %q over store %T (the real one: %v), want git.Repo in %q over the real store with a clock",
					st.Repo, st.ProjectDir, st.Store, st.Store == iface.Store(w.base), root)
			}
			if end, _ := releaseReadsDeadline(w.window.End); tc.window != !st.End.IsZero() || tc.window && !st.End.Equal(end) {
				t.Errorf("the read's deadline is %v, want the report's (%q) under next and none under _step", st.End, w.window.End)
			}
		})
	}
}
