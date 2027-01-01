package work

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	movedTestBound = 30 * time.Second
	movedTestStart = 1700000000 // minute 0 of every fixture
	movedTestNew   = 600        // the minute of the event a case makes the newest
	movedTestNow   = 1000       // the minute the fixtures are read at
)

// movedTestAt is the time of a fixture's minute.
func movedTestAt(minute int) time.Time { return time.Unix(movedTestStart+int64(minute)*60, 0) }

func movedTestClock() time.Time { return movedTestAt(movedTestNow) }

// movedTestRepo answers for-each-ref and log with set text, or fails as its err says.
type movedTestRepo struct {
	iface.Repo
	refs, log string
	err       error
}

func (r movedTestRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	if r.err != nil {
		return iface.GitResult{}, r.err
	}
	if c.Args[0] == "for-each-ref" {
		return iface.GitResult{Stdout: r.refs}, nil
	}
	return iface.GitResult{Stdout: r.log}, nil
}

// movedTestStore is a store whose every read gives text, or err.
type movedTestStore struct {
	iface.Store
	text string
	err  error
}

func (s movedTestStore) ReadFile(string) ([]byte, error) { return []byte(s.text), s.err }

// movedTestLine is an events.tsv line for target at a minute.
func movedTestLine(minute int, kind, target, outcome string) string {
	return movedTestAt(minute).UTC().Format(time.RFC3339) + "\t" + kind + "\t" + target + "\tw:1\t" + outcome + "\n"
}

// movedTestFacts is every source of story s, by the minute each event is at.
type movedTestFacts struct {
	commit, board, logMerge, logReview  int
	opened, head, review, check, merged int
	edit, session                       int
	tests, background                   bool
	gitErr, logErr, prErr, builderErr   error
	extra                               string // more lines of events.tsv
}

// movedTestBase has every event, each older than movedTestNew.
func movedTestBase() movedTestFacts {
	return movedTestFacts{commit: 1, board: 2, logMerge: 3, logReview: 4, opened: 5, head: 6, review: 7, check: 8, merged: 9, edit: 10, session: 11}
}

// movement is story s's last movement over every source.
func (f movedTestFacts) movement() Movement {
	r := MovedReads{Bound: movedTestBound, Now: movedTestClock,
		Repo: movedTestRepo{err: f.gitErr,
			refs: fmt.Sprintf("refs/heads/story/s %d\n", movedTestAt(f.commit).Unix()),
			log:  fmt.Sprintf("\x00%d\n\n--- stories/s.md\n+++ stories/s.md\n@@ -1 +1 @@\n-a\n+b\n", movedTestAt(f.board).Unix())},
		Store: movedTestStore{err: f.logErr, text: movedTestLine(f.logMerge, "merge", "s", "ok ~~ version=1") +
			movedTestLine(f.logReview, "review-finished", "s", "ok ~~ round=1 verdict=pass head=a") + f.extra}}
	pr := MovedPR{Opened: movedTestAt(f.opened), Head: movedTestAt(f.head), Review: movedTestAt(f.review), Check: movedTestAt(f.check), Merged: movedTestAt(f.merged)}
	if f.prErr != nil {
		pr = MovedPR{Unread: f.prErr.Error()}
	}
	at := func(minute int) func() (time.Time, error) {
		return func() (time.Time, error) {
			if f.builderErr != nil {
				return time.Time{}, f.builderErr
			}
			return movedTestAt(minute), nil
		}
	}
	on := func(b bool) func() (bool, error) { return func() (bool, error) { return b, f.builderErr } }
	builder := MovedBuilder{Edits: at(f.edit), Session: at(f.session), Tests: on(f.tests), Background: on(f.background)}
	return Last(r.Branches("/repo", "main", nil).Of("s"), r.Board("/repo/board").Of(MovedStory+"s"), r.Events("events.tsv").Of("s"),
		pr.Movement(movedTestClock()), builder.Movement(movedTestClock))
}

// If one of the events that count was left out, or named as another, the case in which it alone is the
// newest would give an older event or the wrong name: it goes red.
func TestWorkMovedEachEvent(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range []struct {
		name, event string
		set         func(f *movedTestFacts)
		minute      int
	}{
		{"a commit", MovedCommit, func(f *movedTestFacts) { f.commit = movedTestNew }, movedTestNew},
		{"a PR opened", MovedOpened, func(f *movedTestFacts) { f.opened = movedTestNew }, movedTestNew},
		{"a PR's new head", MovedHead, func(f *movedTestFacts) { f.head = movedTestNew }, movedTestNew},
		{"a review on GitHub", MovedReview, func(f *movedTestFacts) { f.review = movedTestNew }, movedTestNew},
		{"a review finished in the log", MovedReview, func(f *movedTestFacts) { f.logReview = movedTestNew }, movedTestNew},
		{"a check's result", MovedCheck, func(f *movedTestFacts) { f.check = movedTestNew }, movedTestNew},
		{"a merge by hand", MovedMerge, func(f *movedTestFacts) { f.merged = movedTestNew }, movedTestNew},
		{"a merge in the log", MovedMerge, func(f *movedTestFacts) { f.logMerge = movedTestNew }, movedTestNew},
		{"a board commit", MovedBoard, func(f *movedTestFacts) { f.board = movedTestNew }, movedTestNew},
		{"an edit", MovedActivity, func(f *movedTestFacts) { f.edit = movedTestNew }, movedTestNew},
		{"the session's own work", MovedActivity, func(f *movedTestFacts) { f.session = movedTestNew }, movedTestNew},
		{"a test run", MovedActivity, func(f *movedTestFacts) { f.tests = true }, movedTestNow},
		{"a background task", MovedActivity, func(f *movedTestFacts) { f.background = true }, movedTestNow},
	} {
		covered[c.event] = true
		f := movedTestBase()
		c.set(&f)
		movedTestIs(t, c.name, f.movement(), c.event, c.minute)
	}
	for _, e := range MovedEvents {
		if !covered[e] {
			t.Errorf("no case makes %q the newest", e)
		}
	}
}

// movedTestIs fails the test unless m is event at a minute with nothing unread.
func movedTestIs(t *testing.T, name string, m Movement, event string, minute int) {
	t.Helper()
	if want := movedTestAt(minute).UTC().Format(time.RFC3339) + " " + event; m.String() != want {
		t.Errorf("%s: got %q, want %q", name, m, want)
	}
}

// movedTestNone fails the test unless m has no time and nothing unread.
func movedTestNone(t *testing.T, name string, m Movement) {
	t.Helper()
	if want := "not known: no counted event was found"; m.String() != want {
		t.Errorf("%s: got %q, want %q", name, m, want)
	}
}

// movedTestKinds is every word docs/reference-logs.md could mean as an events.tsv kind: each code span of
// The audit log's text that starts with such a word. A word that is no kind only adds a line nothing counts.
func movedTestKinds(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../../docs/reference-logs.md")
	if err != nil {
		t.Fatal(err)
	}
	_, text, ok := strings.Cut(string(b), "**The audit log.**")
	text, _, end := strings.Cut(text, "The outcome field can end in a tail")
	if !ok || !end {
		t.Fatal("docs/reference-logs.md has no audit log text where this test reads it")
	}
	var kinds []string
	for _, m := range regexp.MustCompile("`(?:swarm\\.sh )?([a-z][a-z-]*(?::[a-z-]+)?)(?:[ `])").FindAllStringSubmatch(text, -1) {
		if !slices.Contains(kinds, m[1]) {
			kinds = append(kinds, m[1])
		}
	}
	for _, k := range []string{"tell", "tell:nudge", "tell:note", "nudge", "resume", "resend", "incident", "review", "review-agent",
		"review-agent:next", "hold", "intervene", "lead-woken", "pane-closed", "base-accepted", "main-ci", "reconcile", "unblock", "step-up", "story"} {
		if !slices.Contains(kinds, k) {
			t.Errorf("the kinds read from docs/reference-logs.md lack %q: %q", k, kinds)
		}
	}
	return kinds
}

// If any line of events.tsv but an ok merge or an ok review-finished counted, as stall.SignTime counts an
// agent's own, a note or a report would make quiet work look alive: it goes red.
func TestWorkMovedIgnores(t *testing.T) {
	f := movedTestBase()
	want := f.movement()
	for _, k := range movedTestKinds(t) {
		if k == "merge" || k == "review-finished" {
			continue
		}
		f.extra += movedTestLine(movedTestNew, k, "s", "ok") + movedTestLine(movedTestNew, k, "s", "ok (round 2) ~~ round=2")
	}
	for _, o := range []string{"held: a PR ~~ hold=money", "base-merged b from a", "unconfirmed (OPEN)", "dequeued (failed_checks): test",
		"protected path: bin/x, merged under merge_protected = on", "merged elsewhere", "interrupted", "failed (exit 1)"} {
		f.extra += movedTestLine(movedTestNew, "merge", "s", o) + movedTestLine(movedTestNew, "review-finished", "s", o)
	}
	f.extra += movedTestLine(movedTestNew, "merge", "another", "ok") + strings.TrimSuffix(movedTestLine(movedTestNew, "merge", "s", "ok"), "\n") + "\ta sixth column\n"
	if got := f.movement(); got.String() != want.String() {
		t.Errorf("the lines that do not count moved it from %q to %q", want, got)
	}
}

// If swarm.sh review run again on one head counted as a review, each run would move the story, and if a
// review of a new head did not, a finished round would be lost: it goes red.
func TestWorkMovedReviewOnce(t *testing.T) {
	first := movedTestLine(10, "review-finished", "s", "ok ~~ round=1 verdict=pass head=a version=1")
	for _, c := range []struct {
		name, more string
		minute     int
	}{
		{"the same round and head", movedTestLine(20, "review-finished", "s", "ok ~~ round=1 verdict=pass head=a version=2"), 10},
		{"a new head", movedTestLine(20, "review-finished", "s", "ok ~~ round=1 verdict=pass head=b version=1"), 20},
		{"a new round", movedTestLine(20, "review-finished", "s", "ok ~~ round=2 verdict=decline-only head=a version=1"), 20},
		{"an older version's two lines, with no head", movedTestLine(20, "review-finished", "s", "ok ~~ round=3 verdict=pass") +
			movedTestLine(30, "review-finished", "s", "ok ~~ round=3 verdict=pass"), 20},
	} {
		r := MovedReads{Store: movedTestStore{text: first + c.more}, Now: movedTestClock}
		movedTestIs(t, c.name, r.Events("events.tsv").Of("s"), MovedReview, c.minute)
	}
}

// If a source that failed said nothing, or hid the newest time another gave, or an item with no time read
// as an old one or as zero, a person would take work for quiet that no one looked at: it goes red.
func TestWorkMovedUnread(t *testing.T) {
	gone := errors.New("gone wrong")
	for _, c := range []struct {
		name string
		set  func(f *movedTestFacts)
		want string
	}{
		{"git", func(f *movedTestFacts) { f.gitErr = gone }, "2023-11-14T22:24:20Z builder's tool activity, at least; not read: " +
			"the story branches in /repo: git could not run: gone wrong; the board's commits: git could not run: gone wrong"},
		{"events.tsv", func(f *movedTestFacts) { f.logErr = gone }, "2023-11-14T22:24:20Z builder's tool activity, at least; not read: events.tsv: gone wrong"},
		{"the PR", func(f *movedTestFacts) { f.prErr = gone }, "2023-11-14T22:24:20Z builder's tool activity, at least; not read: gone wrong"},
		{"the builder", func(f *movedTestFacts) { f.builderErr = gone }, "2023-11-14T22:22:20Z merge, at least; not read: " +
			"the builder, its worktree's edits: gone wrong; the builder, its session: gone wrong; " +
			"the builder, its pane's tests: gone wrong; the builder, its background tasks: gone wrong"},
		{"a log line with no time", func(f *movedTestFacts) { f.extra = "soon\tmerge\ts\tw:1\tok\n" },
			`2023-11-14T22:24:20Z builder's tool activity, at least; not read: events.tsv: a merge line's time is "soon"`},
		{"a log line from a wrong clock", func(f *movedTestFacts) { f.extra = movedTestLine(movedTestNow+1, "merge", "s", "ok") },
			"2023-11-14T22:24:20Z builder's tool activity, at least; not read: a merge is dated 2023-11-15T14:54:20Z, after now"},
		{"all of them", func(f *movedTestFacts) { f.gitErr, f.logErr, f.prErr, f.builderErr = gone, gone, gone, gone }, "not known: " +
			"the story branches in /repo: git could not run: gone wrong; the board's commits: git could not run: gone wrong; events.tsv: gone wrong; gone wrong; " +
			"the builder, its worktree's edits: gone wrong; the builder, its session: gone wrong; " +
			"the builder, its pane's tests: gone wrong; the builder, its background tasks: gone wrong"},
	} {
		f := movedTestBase()
		c.set(&f)
		if got := f.movement().String(); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	none := MovedReads{Store: movedTestStore{err: fs.ErrNotExist}, Now: movedTestClock}
	movedTestNone(t, "a project with no log yet", none.Events("events.tsv").Of("s"))
	same := Movement{Unread: []string{"one reason"}}
	if got := Last(same, same).String(); got != "not known: one reason" {
		t.Errorf("one reason of two stories reads %q", got)
	}
}

// movedTestGit runs git in dir with its dates at a minute and no user config, and gives its output.
func movedTestGit(t *testing.T, dir string, minute int, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), movedTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	date := fmt.Sprintf("@%d +0000", movedTestAt(minute).Unix())
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// movedTestOrigin makes a repo on main with one commit at minute 1, and origin/main on it. Each later
// "push" of a branch is an update-ref of its origin ref.
func movedTestOrigin(t *testing.T) (string, MovedReads) {
	t.Helper()
	dir := t.TempDir()
	movedTestGit(t, dir, 1, "init", "-q", "-b", "main")
	movedTestGit(t, dir, 1, "commit", "-q", "--allow-empty", "-m", "base")
	movedTestGit(t, dir, 1, "update-ref", "refs/remotes/origin/main", "main")
	return dir, MovedReads{Repo: git.Repo{}, Store: store.Files{}, Bound: movedTestBound, Now: movedTestClock}
}

// If a new branch's tip counted, each start of a story would date it by the base's last commit, which is
// another story's: it goes red. The base moves on, and a local base behind origin's changes nothing.
func TestWorkMovedNewBranch(t *testing.T) {
	dir, r := movedTestOrigin(t)
	branches := func() MovedSource { return r.Branches(dir, "main", nil) }
	movedTestGit(t, dir, 2, "branch", "story/new")
	movedTestNone(t, "a branch just made", branches().Of("new"))

	movedTestGit(t, dir, 3, "checkout", "-q", "--detach")
	movedTestGit(t, dir, 3, "commit", "-q", "--allow-empty", "-m", "the base moves on")
	movedTestGit(t, dir, 3, "update-ref", "refs/remotes/origin/main", "HEAD")
	movedTestNone(t, "once the base moved on", branches().Of("new"))

	movedTestGit(t, dir, 4, "branch", "story/later")
	movedTestNone(t, "a branch off origin's base, the local one behind it", branches().Of("later"))

	movedTestGit(t, dir, 5, "checkout", "-q", "story/new")
	movedTestGit(t, dir, 5, "commit", "-q", "--allow-empty", "-m", "work")
	movedTestIs(t, "its own commit", branches().Of("new"), MovedCommit, 5)
	movedTestGit(t, dir, 6, "commit", "-q", "--allow-empty", "-m", "pushed from elsewhere")
	movedTestGit(t, dir, 6, "update-ref", "refs/remotes/origin/story/new", "HEAD")
	movedTestGit(t, dir, 6, "reset", "-q", "--hard", "HEAD~1")
	movedTestIs(t, "a newer commit on origin alone", branches().Of("new"), MovedCommit, 6)

	got := r.Branches(dir, "gone", nil).Of("new")
	if !got.At.IsZero() || !strings.Contains(got.String(), "not known: the story branches in "+dir+": git exited ") {
		t.Errorf("with no such base on origin it gives %q", got)
	}
}

// If a stacked story's parent lent it its commits, a child no one works on would move with its parent: it
// goes red. The parent moves on after the child starts, and the child's own commit then counts.
func TestWorkMovedStackedBranch(t *testing.T) {
	dir, r := movedTestOrigin(t)
	child := func() Movement {
		return r.Branches(dir, "main", map[string][]string{"child": {"parent", "merged-long-ago"}, "no-branch": {"parent"}}).Of("child")
	}
	movedTestGit(t, dir, 2, "checkout", "-q", "-b", "story/parent")
	movedTestGit(t, dir, 2, "commit", "-q", "--allow-empty", "-m", "the parent's")
	movedTestGit(t, dir, 3, "branch", "story/child")
	movedTestNone(t, "a child just made", child())
	movedTestGit(t, dir, 4, "commit", "-q", "--allow-empty", "-m", "the parent's next")
	movedTestNone(t, "once the parent moved on", child())
	movedTestGit(t, dir, 5, "update-ref", "refs/remotes/origin/story/parent", "story/parent")
	movedTestGit(t, dir, 5, "checkout", "-q", "--detach", "main")
	movedTestGit(t, dir, 5, "branch", "-q", "-D", "story/parent")
	movedTestNone(t, "with the parent on origin alone", child())
	movedTestGit(t, dir, 6, "checkout", "-q", "story/child")
	movedTestGit(t, dir, 6, "commit", "-q", "--allow-empty", "-m", "the child's")
	movedTestIs(t, "its own commit", child(), MovedCommit, 6)
}

// movedTestItem writes a board item's file under dir, with its front matter and a body, and commits it.
func movedTestItem(t *testing.T, dir string, minute int, name, front string) {
	t.Helper()
	p := filepath.Join(dir, "docs", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	// The body's "-- " and "++ " lines are diff lines "--- " and "+++ ", and its epic: is no front matter.
	if err := os.WriteFile(p, []byte("---\n"+front+"---\n\n-- stories/other.md\n++ stories/other.md\nepic: in-the-body\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	movedTestGit(t, dir, minute, "add", "-A")
	movedTestGit(t, dir, minute, "commit", "-q", "-m", name)
}

// If a story that left the board did not move its epic, an epic would look quiet on the day its last
// story merged: it goes red. So do a story added to it, its own file, and an open story's movement; a
// change to a story file that is there before and after moves that story, and the epic through it alone.
func TestWorkMovedEpic(t *testing.T) {
	dir, r := movedTestOrigin(t)
	board := func() MovedSource { return r.Board(filepath.Join(dir, "docs")) }
	movedTestItem(t, dir, 10, "epics/e.md", "status: active\n")
	movedTestItem(t, dir, 11, "epics/other.md", "status: active\n")
	movedTestIs(t, "its own file", board().Of(MovedEpic+"e"), MovedBoard, 10)
	movedTestItem(t, dir, 12, "stories/s.md", "epic: e\nstatus: ready\n")
	movedTestIs(t, "a story added", board().Of(MovedEpic+"e"), MovedBoard, 12)
	movedTestItem(t, dir, 13, "stories/s.md", "epic: e\nstatus: review\n")
	movedTestIs(t, "a story changed", board().Of(MovedStory+"s"), MovedBoard, 13)
	movedTestIs(t, "the epic's own key, a story changed", board().Of(MovedEpic+"e"), MovedBoard, 12)
	movedTestIs(t, "the epic with its open story", Last(board().Of(MovedEpic+"e"), board().Of(MovedStory+"s")), MovedBoard, 13)
	movedTestItem(t, dir, 14, "stories/e.md", "epic: other\n")
	movedTestIs(t, "an epic beside a story of its name", board().Of(MovedEpic+"e"), MovedBoard, 12)

	movedTestGit(t, dir, 20, "rm", "-q", "docs/stories/s.md")
	movedTestGit(t, dir, 20, "commit", "-q", "-m", "s merged")
	movedTestIs(t, "a story gone", board().Of(MovedEpic+"e"), MovedBoard, 20)
	movedTestIs(t, "another epic", board().Of(MovedEpic+"other"), MovedBoard, 14)
	movedTestNone(t, "an epic: in a story's body", board().Of(MovedEpic+"in-the-body"))
	movedTestNone(t, "a file a body names", board().Of(MovedStory+"other"))
}

// If a git run that did not end or failed gave its part of an answer, the rest would be missing with
// nothing said: it goes red.
func TestWorkMovedGitFails(t *testing.T) {
	for _, c := range []struct {
		res  iface.GitResult
		want string
	}{
		{iface.GitResult{Stdout: "refs/heads/story/s 1700000000\n", TimedOut: true}, "git did not end within 30s"},
		{iface.GitResult{Stdout: "refs/heads/story/s 1700000000\n", Code: 128, Stderr: "fatal: no\nmore\n"}, "git exited 128: fatal: no"},
	} {
		r := MovedReads{Repo: movedTestResult{res: c.res}, Bound: movedTestBound, Now: movedTestClock}
		if got, want := r.Branches("/repo", "main", nil).Of("s").String(), "not known: the story branches in /repo: "+c.want; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// movedTestResult is a repo whose every git run gives res.
type movedTestResult struct {
	iface.Repo
	res iface.GitResult
}

func (r movedTestResult) Run(iface.GitCall) (iface.GitResult, error) { return r.res, nil }
