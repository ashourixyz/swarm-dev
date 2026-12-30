package closeagent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// keepTestURL is the PR the kept builds have open, and keepTestToday the date the close runs on.
const (
	keepTestURL    = "https://github.com/o/r/pull/1"
	keepTestToday  = "2026-12-19"
	keepTestFin    = "https://github.com/o/r/pull/9"
	keepTestOrigin = "https://github.com/o/r"
)

// keepFake answers each rule KeepDeps calls as its fields say, and logs each call in order.
type keepFake struct {
	calls     []string
	green     int
	passed    []string
	held      string
	stateErr  error
	kept      bool
	refused   bool
	shutErr   error
	session   string
	herdr     string
	listed    bool
	stopped   bool
	between   bool
	epic      string
	origin    string // "" for a project with none
	originErr error
	gh        iface.GhResult
}

func (f *keepFake) log(format string, a ...any) { f.calls = append(f.calls, fmt.Sprintf(format, a...)) }

// Run is the fake gh: it logs its args and answers f.gh.
func (f *keepFake) Run(_ context.Context, args ...string) iface.GhResult {
	f.log("gh %s", strings.Join(args, " "))
	return f.gh
}

// keepTestStory writes story slug under dir's docs board with the front-matter lines given.
func keepTestStory(t *testing.T, dir, slug string, fm ...string) {
	t.Helper()
	path := filepath.Join(dir, "docs", "stories", slug+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\n"+strings.Join(append(fm, ""), "\n")+"---\n\n# "+slug+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// deps is KeepDeps over f and dir's docs board, with merge as given.
func (f *keepFake) deps(dir, merge string, out, errOut *bytes.Buffer) KeepDeps {
	lock := func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }
	r := frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(dir, "docs"), ProjectDir: dir}
	return KeepDeps{
		Writer: frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true},
		Money:  graph.MoneyBoard{Reader: r, Merge: merge, Open: func(string) (bool, error) { return false, nil }},
		Today:  keepTestToday,
		HeadsGreen: func(urls []string) int {
			f.log("green %s", strings.Join(urls, " "))
			return f.green
		},
		ReviewPass: func(s, h string) bool { f.log("pass? %s %s", s, h); return slices.Contains(f.passed, h) },
		ReviewState: func(file, kept string, urls []string) (string, error) {
			f.log("state %s|%s|%s", filepath.Base(file), kept, strings.Join(urls, " "))
			return f.held, f.stateErr
		},
		Shut:        func(s string) (bool, bool, error) { f.log("shut %s", s); return f.kept, f.refused, f.shutErr },
		Record:      func(c, s, o string) { f.log("event %s %s %s", c, s, o) },
		Session:     func(n string) string { f.log("session %s", n); return f.session },
		Herdr:       func(n string) (string, bool) { f.log("herdr %s", n); return f.herdr, f.listed },
		APIStopped:  func(n string) bool { f.log("api-stopped? %s", n); return f.stopped },
		Between:     func(n, st string) bool { f.log("between? %s %s", n, st); return f.between },
		Epic:        func(n string) string { f.log("epic %s", n); return f.epic },
		Merge:       merge,
		BoardInRepo: true,
		Origin:      func() (string, error) { f.log("origin"); return f.origin, f.originErr },
		Gh:          f,
		Out:         out,
		Err:         errOut,
	}
}

// keepTestFM is the story's front-matter value for key, as fm reads it.
func keepTestFM(t *testing.T, d KeepDeps, slug, key string) string {
	t.Helper()
	out, _, err := d.Writer.FM(d.Writer.Board+"/stories/"+slug+".md", key)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(string(out), "\n")
}

// TestKeep holds keep_build's flow, each line as bash prints it (cmd/swarm/moved_close_test.go's kept, held and
// not closed: lines). Each names what goes red.
func TestKeep(t *testing.T) {
	inReview := "is in review with its PR " + keepTestURL + ", its branch story/s1 and its worktree, and nothing was counted or cleared; it is not offered to merge until swarm.sh review s1 " + keepTestURL + " marks it reviewed. "
	for _, tc := range []struct {
		name  string
		cause string
		heads []string
		fake  keepFake
		calls []string
		out   string
	}{
		// If Keep drops a passed check or review into the note, this goes red.
		{"green and reviewed: in review, no note", "", []string{"aaa"}, keepFake{passed: []string{"aaa"}},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close|" + keepTestURL, "shut s1",
				"event kept s1 ok (" + keepTestURL + ")"},
			"kept: s1 " + inReview + "swarm.sh close s1 --drop closes the PR and sends the story back to ready\n"},
		// If Keep reads a red head as green, or skips the cause, this goes red.
		{"red and not reviewed, with a cause", "stalled", []string{"aaa"}, keepFake{green: 1},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close stalled (not green, not reviewed)|" + keepTestURL, "shut s1",
				"event kept s1 ok (" + keepTestURL + "; not green, not reviewed)"},
			"kept (not green, not reviewed): s1 " + inReview + "swarm.sh close s1 stalled --drop closes the PR and sends the story back to ready\n"},
		// If Keep asks review_pass of a head gh did not give, or reads unread checks as red, this goes red.
		{"checks not read, and a head gh did not give", "", []string{"-"}, keepFake{green: 2, passed: []string{"-"}},
			[]string{"green " + keepTestURL, "state s1.md|" + keepTestToday + " close (checks not read, not reviewed)|" + keepTestURL, "shut s1",
				"event kept s1 ok (" + keepTestURL + "; checks not read, not reviewed)"},
			"kept (checks not read, not reviewed): s1 " + inReview + "swarm.sh close s1 --drop closes the PR and sends the story back to ready\n"},
		// If Keep drops the held line, this goes red: the story reads as in review.
		{"held under a parent that costs nothing", "", []string{"aaa"}, keepFake{passed: []string{"aaa"}, held: "hp2"},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close|" + keepTestURL, "shut s1",
				"event kept s1 ok (" + keepTestURL + ")"},
			"kept: s1's PR " + keepTestURL + ", its branch story/s1 and its worktree stay, and nothing was counted or cleared; held: it waits for hp2 to merge, as review holds it. swarm.sh close s1 --drop closes the PR and clears the build\n"},
		// If Keep stops asking money_walk of the held parents, this goes red: no (costs money).
		{"held under a parent that costs money", "met", []string{"aaa"}, keepFake{passed: []string{"aaa"}, held: "hp3"},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close met|" + keepTestURL, "shut s1",
				"event kept s1 ok (" + keepTestURL + ")"},
			"kept: s1's PR " + keepTestURL + ", its branch story/s1 and its worktree stay, and nothing was counted or cleared; held: it waits for hp3 (costs money) to merge, as review holds it. swarm.sh close s1 met --drop closes the PR and clears the build\n"},
		// If Keep logs the kept event or prints a kept line for a kept pane, this goes red.
		{"the pane kept: back to ready, not closed:", "", []string{"aaa"}, keepFake{passed: []string{"aaa"}, held: "hp2", kept: true},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close|" + keepTestURL, "shut s1"},
			strings.ReplaceAll(keepNotClosed, keepNamePlaceholder, "s1") + "\n"},
		// If Keep says not closed: for a refused close, whose refusal said why, this goes red.
		{"the pane refused: back to ready, nothing said", "", []string{"aaa"}, keepFake{passed: []string{"aaa"}, kept: true, refused: true},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close|" + keepTestURL, "shut s1"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			keepTestStory(t, dir, "s1", "status: in-progress", "prs: "+keepTestURL, "held_by: hp2", "kept: x")
			keepTestStory(t, dir, "hp2", "status: in-progress")
			keepTestStory(t, dir, "hp3", "status: in-progress", "costs: money")
			var out, errOut bytes.Buffer
			d := tc.fake.deps(dir, "human", &out, &errOut)
			if err := d.Keep("s1", tc.cause, []string{keepTestURL}, tc.heads); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(tc.fake.calls, tc.calls) {
				t.Errorf("calls:\n got %q\nwant %q", tc.fake.calls, tc.calls)
			}
			if out.String() != tc.out {
				t.Errorf("out:\n got %q\nwant %q", out.String(), tc.out)
			}
			if errOut.Len() > 0 {
				t.Errorf("stderr: %q", errOut.String())
			}
			// The state Keep itself writes: back to ready with no prs:, held_by: or kept: only for a kept pane.
			want := "in-progress|" + keepTestURL + "|hp2|x"
			if tc.fake.kept {
				want = "ready|||"
			}
			got := strings.Join([]string{keepTestFM(t, d, "s1", "status"), keepTestFM(t, d, "s1", "prs"),
				keepTestFM(t, d, "s1", "held_by"), keepTestFM(t, d, "s1", "kept")}, "|")
			if got != want {
				t.Errorf("state: got %q, want %q", got, want)
			}
		})
	}
}

// TestKeepStops holds keep_build's dies: review_state's leaves the builder open, close_panes' is the
// close's. If Keep shuts before review_state is written, or goes on past either, this goes red.
func TestKeepStops(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fake  keepFake
		calls []string
	}{
		{"review_state dies: the builder is not shut", keepFake{stateErr: errors.New("review: state")},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close (not reviewed)|" + keepTestURL}},
		{"shut_agent dies: nothing logged", keepFake{shutErr: errors.New("close_panes: died")},
			[]string{"green " + keepTestURL, "pass? s1 aaa", "state s1.md|" + keepTestToday + " close (not reviewed)|" + keepTestURL, "shut s1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			keepTestStory(t, dir, "s1", "status: in-progress")
			var out, errOut bytes.Buffer
			want := errors.Join(tc.fake.stateErr, tc.fake.shutErr)
			if err := tc.fake.deps(dir, "human", &out, &errOut).Keep("s1", "", []string{keepTestURL}, []string{"aaa"}); err == nil || err.Error() != want.Error() {
				t.Fatalf("err: got %v, want %v", err, want)
			}
			if !slices.Equal(tc.fake.calls, tc.calls) || out.Len() > 0 {
				t.Errorf("calls %q, out %q", tc.fake.calls, out.String())
			}
		})
	}
}

// TestBackToReady holds back_to_ready: a story in review goes back to ready with no prs: or kept:;
// one in any other state is left as it is. If BackToReady stops checking the status, or clears less,
// this goes red.
func TestBackToReady(t *testing.T) {
	for _, tc := range []struct{ status, want string }{
		{"review", "ready||"},
		{"blocked", "blocked|" + keepTestURL + "|x"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			dir := t.TempDir()
			keepTestStory(t, dir, "s1", "status: "+tc.status, "prs: "+keepTestURL, "kept: x")
			var f keepFake
			var out, errOut bytes.Buffer
			d := f.deps(dir, "human", &out, &errOut)
			if err := d.BackToReady("s1"); err != nil {
				t.Fatal(err)
			}
			got := keepTestFM(t, d, "s1", "status") + "|" + keepTestFM(t, d, "s1", "prs") + "|" + keepTestFM(t, d, "s1", "kept")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestBusy holds conductor_busy's states, each with the reads it makes: herdr's list only when the
// session says herdr or gone, or busy for between_turns (tests/conductor_close_test.sh's lines). Each
// names what goes red.
func TestBusy(t *testing.T) {
	const n = "conduct-e"
	long := "conduct-" + strings.Repeat("x", 30)
	cut := long[:CutLen]
	for _, tc := range []struct {
		name  string
		agent string
		fake  keepFake
		why   string
		busy  bool
		calls []string
	}{
		// If Busy reads herdr for a session that answers, this goes red.
		{"idle: passes, herdr not read", n, keepFake{session: "idle"}, "", false, []string{"session " + n}},
		// If Busy stops reading between_turns, or reads it as passing when another task is live, this goes red.
		{"busy with another task live: is working", n, keepFake{session: "busy", herdr: "done"}, keepWhyWorking, true,
			[]string{"session " + n, "api-stopped? " + n, "herdr " + n, "between? " + n + " done"}},
		// If Busy drops the between-turns rule, this goes red: a conductor between turns is refused.
		{"busy with only its waits live: passes", n, keepFake{session: "busy", herdr: "idle", between: true}, "", false,
			[]string{"session " + n, "api-stopped? " + n, "herdr " + n, "between? " + n + " idle"}},
		// If Busy drops the api_stopped rule, this goes red.
		{"busy, stopped on an API error: passes", n, keepFake{session: "busy", stopped: true}, "", false,
			[]string{"session " + n, "api-stopped? " + n}},
		// If Busy lets a waiting conductor through, or loses its waitingFor, this goes red.
		{"waiting: refused, naming it", n, keepFake{session: "waiting: permission"}, "is waiting: permission, not idle", true,
			[]string{"session " + n}},
		// If Busy lets an unknown state through (fail open), this goes red.
		{"unknown: refused", n, keepFake{session: "unknown"}, keepWhyNoSession, true, []string{"session " + n}},
		// If Busy reads a session herdr answers for as idle, this goes red.
		{"herdr working: refused", n, keepFake{session: "herdr", herdr: "working", listed: true}, keepWhyWorking, true,
			[]string{"session " + n, "herdr " + n}},
		{"gone, herdr working: refused", n, keepFake{session: "gone", herdr: "working", listed: true}, keepWhyWorking, true,
			[]string{"session " + n, "herdr " + n}},
		// If Busy stops reading herdr for a gone session, this goes red.
		{"gone, herdr done: passes", n, keepFake{session: "gone", herdr: "done", listed: true}, "", false,
			[]string{"session " + n, "herdr " + n}},
		{"herdr idle: passes", n, keepFake{session: "herdr", herdr: "idle", listed: true}, "", false,
			[]string{"session " + n, "herdr " + n}},
		{"herdr blocked: refused, naming it", n, keepFake{session: "herdr", herdr: "blocked", listed: true}, "is blocked, not idle", true,
			[]string{"session " + n, "herdr " + n}},
		// If Busy reads no agent in herdr's list as busy, this goes red.
		{"no agent in a list herdr gave: passes", n, keepFake{session: "herdr", listed: true}, "", false,
			[]string{"session " + n, "herdr " + n}},
		// If Busy reads no list from herdr as no agent, this goes red.
		{"herdr gave no list: refused", n, keepFake{session: "gone"}, keepWhyNoHerdr, true,
			[]string{"session " + n, "herdr " + n}},
		// If Busy asks the session of the full name, which herdr and Claude Code hold cut, this goes red.
		{"a long name is read under its cut", long, keepFake{session: "busy"}, keepWhyWorking, true,
			[]string{"session " + cut, "api-stopped? " + cut, "herdr " + cut, "between? " + cut + " "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			why, busy := tc.fake.deps(t.TempDir(), "human", &out, &errOut).Busy(tc.agent)
			if why != tc.why || busy != tc.busy {
				t.Errorf("got (%q, %t), want (%q, %t)", why, busy, tc.why, tc.busy)
			}
			if !slices.Equal(tc.fake.calls, tc.calls) {
				t.Errorf("calls:\n got %q\nwant %q", tc.fake.calls, tc.calls)
			}
		})
	}
}

// TestBusyFinish holds conductor_busy's Finish PR read: with merge = agent only, gh is asked for the
// PRs on board/finish-<epic>, and an open one, or a list gh could not give, is busy. Each names what
// goes red.
func TestBusyFinish(t *testing.T) {
	const n = "conduct-e"
	list := []string{"session " + n, "epic " + n, "origin",
		"gh pr list -R " + keepTestOrigin + " --head board/finish-e --state all --json url,state,headRefName"}
	fin := func(state, head string) string {
		return `[{"url":"` + keepTestFin + `","state":"` + state + `","headRefName":"` + head + `"}]`
	}
	readWhy := "could not have its Finish PR read (gh could not list the PRs on board/finish-e), so whether a swarm.sh merge --board of it still runs in its pane is not known"
	for _, tc := range []struct {
		name  string
		merge string
		fake  keepFake
		why   string
		busy  bool
		calls []string
	}{
		// If Busy asks gh under merge = human, this goes red.
		{"merge = human: gh not asked", "human", keepFake{session: "idle", epic: "e"}, "", false, []string{"session " + n}},
		// If Busy lets a close kill a running merge --board, this goes red.
		{"Finish PR open: refused", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Stdout: []byte(fin("OPEN", "board/finish-e"))}},
			"has its Finish PR " + keepTestFin + " open, and the swarm.sh merge --board that lands it may be running in its pane", true, list},
		// If Busy reads a closed or merged Finish PR as open, this goes red.
		{"Finish PR closed: passes", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Stdout: []byte(fin("MERGED", "board/finish-e"))}},
			"", false, list},
		// If Busy stops checking the head gh gave, this goes red.
		{"an open PR on another head: passes", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Stdout: []byte(fin("OPEN", "board/finish-e2"))}},
			"", false, list},
		// If Busy reads a failed gh as no PR (fail open), this goes red.
		{"gh failing: refused", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Exit: 1}}, readWhy, true, list},
		{"gh cut short: refused", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Exit: -1, CutShort: true}}, readWhy, true, list},
		{"gh not JSON: refused", "agent", keepFake{session: "idle", epic: "e", origin: keepTestOrigin, gh: iface.GhResult{Stdout: []byte("oops")}}, readWhy, true, list},
		// If Busy asks gh for the backlog conductor, or with no origin, this goes red.
		{"the backlog conductor: gh not asked", "agent", keepFake{session: "idle", epic: "backlog"}, "", false,
			[]string{"session " + n, "epic " + n}},
		{"no origin: gh not asked", "agent", keepFake{session: "idle", epic: "e"}, "", false,
			[]string{"session " + n, "epic " + n, "origin"}},
		// If Busy reads an origin git could not read as no Finish PR (fail open), this goes red.
		{"the origin unread: refused", "agent", keepFake{session: "idle", epic: "e", originErr: errors.New("git timed out")},
			"could not have its Finish PR read (git could not read the project's origin, for the PRs on board/finish-e), so whether a swarm.sh merge --board of it still runs in its pane is not known", true,
			[]string{"session " + n, "epic " + n, "origin"}},
		// If Busy asks gh before the state passes, this goes red.
		{"a working conductor: gh not asked", "agent", keepFake{session: "unknown", epic: "e"}, keepWhyNoSession, true,
			[]string{"session " + n}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			why, busy := tc.fake.deps(t.TempDir(), tc.merge, &out, &errOut).Busy(n)
			if why != tc.why || busy != tc.busy {
				t.Errorf("got (%q, %t), want (%q, %t)", why, busy, tc.why, tc.busy)
			}
			if !slices.Equal(tc.fake.calls, tc.calls) {
				t.Errorf("calls:\n got %q\nwant %q", tc.fake.calls, tc.calls)
			}
		})
	}
	// A board outside the project's repo opens no Finish PR. If Busy stops checking it, this goes red.
	t.Run("a board outside the repo: gh not asked", func(t *testing.T) {
		var out, errOut bytes.Buffer
		f := keepFake{session: "idle", epic: "e"}
		d := f.deps(t.TempDir(), "agent", &out, &errOut)
		d.BoardInRepo = false
		if why, busy := d.Busy(n); busy || why != "" || !slices.Equal(f.calls, []string{"session " + n, "epic " + n}) {
			t.Errorf("got (%q, %t), calls %q", why, busy, f.calls)
		}
	})
}
