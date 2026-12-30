package unblock

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The files under testdata/. project.sh builds the fixture; record.sh ran bash over it and wrote
// expected.tsv, whose rows it describes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/unblock/testdata/record.sh
// The rows of two, held-branch, ep-on-epic and ep-on-both were written by hand after that.
const (
	unblockProjectScript = "testdata/project.sh"
	unblockExpected      = "testdata/expected.tsv"
	unblockSetupBound    = 2 * time.Minute
	unblockWait          = 60 * time.Second // UNBLOCK_WAIT
	unblockBase          = "@base"
)

// The rows' kinds.
const (
	unblockRowExit  = "exit"
	unblockRowOut   = "out"
	unblockRowState = "state"
	unblockRowEvent = "event"
)

// unblockRun is one recorded run: what bash printed, the state it left for each story and the unblock
// events it logged (target TAB outcome).
type unblockRun struct {
	exit   string
	out    []string
	state  map[string]map[string]string
	events []string
}

// unblockReadyAll is board_ready after the walk over the fixture, as bash's board_ready gives it: each
// ready story of an agent kind, with no epic or an active one, and no worktree, in board order. The
// recorded startable lines are bash's own board_ready's, so a slip here shows as a line that differs.
var unblockReadyAll = []Ready{
	{"all-done", noEpic}, {"bl-clash", noEpic}, {"chain-b", noEpic}, {"dep-nopr", noEpic}, {"dep-other", noEpic},
	{"dep-pr", noEpic}, {"ep-held", "ep"}, {"ep-on-both", "ep"}, {"ep-on-epic", "ep"}, {"ep-ready", "ep"}, {"ep-reopen", "ep"},
	{"ep-stacked", "ep"}, {"ep-unblocked", "ep"}, {"held-branch", noEpic}, {"held-gone", noEpic}, {"on-pr", noEpic},
	{"on-review", noEpic}, {"two", noEpic},
}

// unblockLastEvents is last_event for the fixture's stories that the startable lines read: reconcile's
// reopen of ep-reopen, which project.sh logs. Every other story's last event is not a reopen.
var unblockLastEvents = map[string]string{"ep-reopen": reopenedEvent}

// unblockRuns reads expected.tsv.
func unblockRuns(t *testing.T) map[string]*unblockRun {
	t.Helper()
	f, err := os.Open(unblockExpected)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	runs := map[string]*unblockRun{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 3 {
			t.Fatalf("expected.tsv: a short row %q", sc.Text())
		}
		r := runs[cols[0]]
		if r == nil {
			r = &unblockRun{state: map[string]map[string]string{}}
			runs[cols[0]] = r
		}
		switch cols[1] {
		case unblockRowExit:
			r.exit = cols[2]
		case unblockRowOut:
			r.out = append(r.out, unblockUnquote(t, cols[2]))
		case unblockRowState:
			r.state[cols[2]] = unblockStateKeys(unblockUnquote(t, cols[3]))
		case unblockRowEvent:
			r.events = append(r.events, cols[2]+"\t"+cols[3])
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return runs
}

// unblockUnquote reads a field Go-quoted without its quotes.
func unblockUnquote(t *testing.T, s string) string {
	t.Helper()
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("expected.tsv: %q: %v", s, err)
	}
	return v
}

// unblockStateKeys is a state file's keys and values, its <key>@base lines left out: what state_set
// was given, for a key whose value it changed.
func unblockStateKeys(file string) map[string]string {
	keys := map[string]string{}
	for _, l := range strings.Split(file, "\n") {
		k, v, _ := strings.Cut(l, ":")
		if k != "" && !strings.HasSuffix(k, unblockBase) {
			keys[k] = strings.TrimSpace(v)
		}
	}
	return keys
}

// unblockTrace is what one Go run did, in order: "set <slug>", "event <slug>" and "out <line>" entries.
type unblockTrace struct{ steps []string }

func (tr *unblockTrace) Write(p []byte) (int, error) {
	for _, l := range strings.Split(strings.TrimSuffix(string(p), "\n"), "\n") {
		tr.steps = append(tr.steps, "out "+l)
	}
	return len(p), nil
}

// unblockStore is the real store, with each line appended to events.tsv noted in the trace.
type unblockStore struct {
	store.Files
	log   string
	trace *unblockTrace
}

func (s unblockStore) AppendLine(path, line string) error {
	if path == s.log {
		cols := strings.Split(line, "\t")
		s.trace.steps = append(s.trace.steps, "event "+cols[2])
	}
	return s.Files.AppendLine(path, line)
}

// unblockFixture builds project.sh's fixture under a temp folder and gives its root.
func unblockFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), unblockSetupBound)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bash", unblockProjectScript, root).CombinedOutput()
	if err != nil {
		t.Fatalf("project.sh: %v\n%s", err, out)
	}
	return root
}

// unblockCalls is the counting Set double: each call's pairs by story slug. It writes each call's
// pairs to the story's state file as <key>: <value> lines, so a later read sees them, as one from
// state_set's file does.
type unblockCalls struct {
	t     *testing.T
	proj  string
	trace *unblockTrace
	calls map[string][]map[string]string
}

func (c *unblockCalls) set(story string, pairs ...string) error {
	slug := slugOf(story)
	c.trace.steps = append(c.trace.steps, "set "+slug)
	if len(pairs)%2 != 0 {
		c.t.Errorf("Set(%s) got an odd count of pairs %q", slug, pairs)
	}
	kv := map[string]string{}
	var file strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		kv[pairs[i]] = pairs[i+1]
		file.WriteString(pairs[i] + ": " + pairs[i+1] + "\n")
	}
	c.calls[slug] = append(c.calls[slug], kv)
	dir := c.proj + stateFolder
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(dir+"/"+slug, []byte(file.String()), 0o644)
}

// unblockBoard is the fixture's Board, as bash's unblock reads it there: repos_dir the fixture root,
// base_branches unset, stack_on_clash on (project.sh's config).
func unblockBoard(t *testing.T, root string, tr *unblockTrace, calls *unblockCalls) Board {
	t.Helper()
	proj := root + "/proj"
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	st := unblockStore{log: proj + "/" + events.LogFile, trace: tr}
	return Board{
		Reader:       frontmatter.Reader{Store: st, Board: proj + "/docs", ProjectDir: proj},
		Repo:         git.Repo{},
		Host:         gh.Host{},
		ReposDir:     root,
		StackOnClash: true,
		Wait:         unblockWait,
		Out:          tr,
		Events:       events.New(st, proj, checkout, io.Discard),
		Now:          func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) },
		Set:          calls.set,
		WorktreeFor:  func(dir, slug string) string { return filepath.Dir(dir) + "/" + filepath.Base(dir) + "-wt/" + slug },
		BoardReady:   func() ([]Ready, error) { return unblockReadyAll, nil },
		LastEvent:    func(slug string) (string, error) { return unblockLastEvents[slug], nil },
	}
}

// TestUnblock: each recorded bash run, run again through the Go over a fresh fixture, prints the same
// lines in the same order, leaves the same keys and values through one Set call per story, logs the
// same unblock events, and for each story it readies sets, logs, then prints. The runs cover every dep
// done, an open dep with and without an open PR, a dep in another repo, a dep in review with prs:, a
// build already there, held_by with its worktree, with its branch alone and with neither, a hand-step dep,
// gh failing, a dep readied earlier in the walk, two parents with open PRs, and startable for an epic,
// --backlog and a gone epic, with a reopen, a lead hold, a started build, a lead story, a clash and a dep
// that is an open epic, which is no parent to stack on. If the Go readies a story bash leaves, keeps a
// key bash drops, writes in two calls, or drops a bracket bash prints, this goes red.
func TestUnblock(t *testing.T) {
	runs := unblockRuns(t)
	cases := []struct{ name, want string }{
		{"unblock", ""}, {"gh-fail", ""}, {"epic", "ep"}, {"backlog", Backlog}, {"gone", "gone"},
	}
	if len(runs) != len(cases) {
		t.Fatalf("expected.tsv has %d runs, want %d", len(runs), len(cases))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := runs[c.name]
			if rec == nil {
				t.Fatalf("expected.tsv has no run %s", c.name)
			}
			root := unblockFixture(t)
			if c.name == "gh-fail" {
				if err := os.WriteFile(root+"/bin/fail", nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", root+"/bin"+string(os.PathListSeparator)+os.Getenv("PATH"))
			tr := &unblockTrace{}
			calls := &unblockCalls{t: t, proj: root + "/proj", trace: tr, calls: map[string][]map[string]string{}}
			b := unblockBoard(t, root, tr, calls)
			if c.name == "gone" {
				b.BoardReady = func() ([]Ready, error) { t.Error("BoardReady was read for a gone epic"); return nil, nil }
			}
			var err error
			if c.want == "" {
				err = b.Unblock()
			} else {
				err = b.Startable(c.want)
			}
			if got := unblockExit(err); got != rec.exit {
				t.Errorf("exit %s (%v), bash's was %s", got, err, rec.exit)
			}
			unblockCheck(t, root, rec, tr, calls)
		})
	}
}

// unblockExit is the exit code bash's swarm.sh gives for err: 0 for none, 1 for a die.
func unblockExit(err error) string {
	if err != nil {
		return "1"
	}
	return "0"
}

// unblockCheck compares one Go run with bash's.
func unblockCheck(t *testing.T, root string, rec *unblockRun, tr *unblockTrace, calls *unblockCalls) {
	t.Helper()
	var out []string
	for _, s := range tr.steps {
		if l, ok := strings.CutPrefix(s, "out "); ok {
			out = append(out, l)
		}
	}
	if !slices.Equal(out, rec.out) {
		t.Errorf("printed\n%s\nbash printed\n%s", strings.Join(out, "\n"), strings.Join(rec.out, "\n"))
	}
	for slug, want := range rec.state {
		got := calls.calls[slug]
		if len(got) != 1 {
			t.Errorf("Set was called %d times for %s, want 1: %v", len(got), slug, got)
			continue
		}
		if !unblockSameMap(got[0], want) {
			t.Errorf("Set(%s) got %v, bash's state_set left %v", slug, got[0], want)
		}
		unblockOrder(t, tr.steps, slug)
	}
	for slug := range calls.calls {
		if _, ok := rec.state[slug]; !ok {
			t.Errorf("Set was called for %s, which bash left as it was", slug)
		}
	}
	if got := unblockEvents(t, root+"/proj/"+events.LogFile); !slices.Equal(got, rec.events) {
		t.Errorf("logged %q, bash logged %q", got, rec.events)
	}
}

// unblockSameMap reports whether a and b hold the same keys and values.
func unblockSameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// unblockOrder checks that a readied story's Set comes before its event, and its event before its
// ready: line, as bash's unblock does them.
func unblockOrder(t *testing.T, steps []string, slug string) {
	t.Helper()
	set := slices.Index(steps, "set "+slug)
	ev := slices.Index(steps, "event "+slug)
	line := slices.IndexFunc(steps, func(s string) bool {
		return s == "out "+readyPrefix+slug || strings.HasPrefix(s, "out "+readyPrefix+slug+" (")
	})
	if set < 0 || ev < 0 || line < 0 || set > ev || ev > line {
		t.Errorf("%s: set at %d, event at %d, ready line at %d; want each after the one before", slug, set, ev, line)
	}
}

// unblockEvents is the target and outcome, its tail cut, of each unblock line in the events log.
func unblockEvents(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		cols := strings.Split(l, "\t")
		if len(cols) < 5 || cols[1] != eventCommand {
			continue
		}
		outcome, _, _ := strings.Cut(cols[4], events.Sep)
		got = append(got, cols[2]+"\t"+outcome)
	}
	return got
}

// TestSpaced: the reopen bracket's URL gets one space before it, and an empty prs: none, as sed's
// 's/^./ &/' gives them. If the space is dropped or doubled, this goes red.
func TestSpaced(t *testing.T) {
	for in, want := range map[string]string{"https://x/1\n": " https://x/1", "": "", "\n": "", "a\nb\n": " a\n b"} {
		if got := spaced(in); got != want {
			t.Errorf("spaced(%q) = %q, want %q", in, got, want)
		}
	}
}

// If stack_on_clash starts a story stacked when it clashes with more than one running build, with one
// that has no PR yet, or counts no build started in another repo, this goes red: each such story starts
// plain. bl-clash, which clashes with one open PR alone, stacks on it.
func TestClashParentStartsPlain(t *testing.T) {
	root := unblockFixture(t)
	t.Setenv("PATH", root+"/bin"+string(os.PathListSeparator)+os.Getenv("PATH"))
	for slug, front := range map[string]string{
		"cb": "status: ready\ntouches: [lib/b.sh:shared]", "cd": "status: ready\ntouches: [lib/d.sh]",
		"ce": "status: ready\nrepo: other\ntouches: [lib/e.sh:shared part]",
		"pb": "status: review\nprs: https://github.com/o/r/pull/21\ntouches: [lib/b.sh:shared part]",
		"pc": "status: review\nprs: https://github.com/o/r/pull/22\ntouches: [lib/b.sh:shared part]",
		"pd": "status: ready\ntouches: [lib/d.sh]",
		"pe": "status: ready\ntouches: [other: lib/e.sh:shared part]",
		"pf": "status: review\nrepo: other\nprs: https://github.com/o/r/pull/23\ntouches: [lib/e.sh:shared part]",
	} {
		if err := os.WriteFile(root+"/proj/docs/stories/"+slug+".md", []byte("---\nkind: code\n"+front+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, started := range []string{"pd", "pe"} {
		if err := os.Mkdir(root+"/proj-wt/"+started, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b := unblockBoard(t, root, &unblockTrace{}, &unblockCalls{})
	for _, c := range []struct{ name, slug, want string }{
		{"one open PR", "bl-clash", "bl-rev"},
		{"two open PRs", "cb", ""},
		{"a running build with no PR yet", "cd", ""},
		{"one open PR and a build started in another repo", "ce", ""},
	} {
		if got, err := b.ClashParent(b.storyFile(c.slug)); got != c.want || err != nil {
			t.Errorf("%s: ClashParent(%s) = %q, %v; want %q", c.name, c.slug, got, err, c.want)
		}
	}
}

// unblockRepo is git that records the words of each call.
type unblockRepo struct {
	git.Repo
	calls *[]string
}

func (r unblockRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	*r.calls = append(*r.calls, strings.Join(c.Args, " "))
	return r.Repo.Run(c)
}

// If --startable fetches or pulls, this goes red: it reads the board and the refs as reconcile last left
// them. held-wt goes first, as naming the base a story held_by: a parent is moved to does fetch.
func TestStartableNeverFetches(t *testing.T) {
	root := unblockFixture(t)
	t.Setenv("PATH", root+"/bin"+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.Remove(root + "/proj/docs/stories/held-wt.md"); err != nil {
		t.Fatal(err)
	}
	tr := &unblockTrace{}
	b := unblockBoard(t, root, tr, &unblockCalls{t: t, proj: root + "/proj", trace: tr, calls: map[string][]map[string]string{}})
	var calls []string
	b.Repo = unblockRepo{calls: &calls}
	if err := b.Startable(Backlog); err != nil {
		t.Fatal(err)
	}
	if len(calls) == 0 || !slices.Contains(tr.steps, "out startable: bl-clash (stacked on bl-rev)") {
		t.Fatalf("--startable ran git %q and printed %q; want the refs read and bl-clash listed", calls, tr.steps)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "fetch") || strings.HasPrefix(c, "pull") || strings.HasPrefix(c, "remote update") {
			t.Errorf("--startable ran git %s", c)
		}
	}
}

// unblockBoundRepo is git with its answers fixed: the origin's URL, and a branch for any ref asked. It
// keeps each call's words and bound, and with cut answers as a call its bound killed.
type unblockBoundRepo struct {
	iface.Repo
	cut   bool
	calls []string
}

func (r *unblockBoundRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, c.Args[0]+" "+c.Bound.String())
	return iface.GitResult{Stdout: "https://github.com/o/r.git\n", TimedOut: r.cut}, nil
}

// unblockBoundHost is gh, which finds one open PR, or with cut is killed at its bound. left is how long the
// last run had.
type unblockBoundHost struct {
	cut  bool
	left time.Duration
}

func (h *unblockBoundHost) Run(ctx context.Context, _ ...string) iface.GhResult {
	if at, ok := ctx.Deadline(); ok {
		h.left = time.Until(at)
	}
	return iface.GhResult{Stdout: []byte("https://github.com/o/r/pull/1\n"), CutShort: h.cut}
}

// TestUnblockBoundsEachCall: OpenPR's remote get-url and gh pr list and BuildExists' show-ref each run
// under Wait, and one its bound cut reads as one that failed, whatever it had printed: no open PR, no
// branch. If a call loses its bound, a hung one holds unblock for ever; if a cut one is read as an answer,
// a child is stacked on a PR nobody saw. Each goes red.
func TestUnblockBoundsEachCall(t *testing.T) {
	const wait = 7 * time.Second
	for _, c := range []struct {
		name           string
		gitCut, ghCut  bool
		openPR, exists bool
	}{
		{"none is cut", false, false, true, true},
		{"git is cut", true, false, false, false},
		{"gh is cut", false, true, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, host := &unblockBoundRepo{cut: c.gitCut}, &unblockBoundHost{cut: c.ghCut}
			b := Board{Reader: frontmatter.Reader{Store: store.Files{}}, Repo: repo, Host: host, Wait: wait,
				WorktreeFor: func(dir, slug string) string { return dir + "/none/" + slug }}
			dir := t.TempDir()
			if pr, ok := b.OpenPR(dir, "p"); ok != c.openPR {
				t.Errorf("OpenPR = %q, %v; want %v", pr, ok, c.openPR)
			}
			if got := b.BuildExists(dir, "p"); got != c.exists {
				t.Errorf("BuildExists = %v; want %v", got, c.exists)
			}
			for _, call := range repo.calls {
				if !strings.HasSuffix(call, " "+wait.String()) {
					t.Errorf("git %s; want it bounded by %s", call, wait)
				}
			}
			if !slices.Contains(repo.calls, "remote "+wait.String()) || !slices.Contains(repo.calls, "show-ref "+wait.String()) {
				t.Errorf("git ran %q; want remote and show-ref", repo.calls)
			}
			if !c.gitCut && (host.left <= wait-time.Second || host.left > wait) {
				t.Errorf("gh pr list had %s left; want %s", host.left, wait)
			}
		})
	}
}
