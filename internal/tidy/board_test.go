package tidy

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants below are what bash's tidy_board printed over the same fixtures (swarm.sh tidy --board, with
// date pinned to boardTestNow; for TestBoardDepsUnread with the binary's _reader story-deps failing, and
// for TestBoardDecidedUnread with alpha's file unreadable, which awk dies on).

// boardTestNow is the clock every case reads: 2026-06-30 12:00 UTC.
var boardTestNow = time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

const (
	boardTestNowVar    = "SWARM_DASH_NOW"
	boardTestBoardName = "docs"
	boardTestBound     = 30 * time.Second
	boardTestProject   = "<project>"
)

// boardTestStep is one commit of a fixture's history: the files it writes and removes under the board,
// at a fixed author and commit time.
type boardTestStep struct {
	when   string
	write  map[string]string
	remove []string
}

// boardTestItem is a board file: front matter of the pairs given, then a heading and body.
func boardTestItem(body string, pairs ...string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteString(pairs[i] + ": " + pairs[i+1] + "\n")
	}
	b.WriteString("---\n\n# An item\n" + body)
	return b.String()
}

func boardTestStory(status, epic string, more ...string) string {
	return boardTestItem("", append([]string{"kind", "code", "status", status, "epic", epic}, more...)...)
}

var boardTestActive = boardTestItem("", "status", "active")

// boardTestHistory is the git board's history, each commit at a fixed time before boardTestNow:
//   - 05-01 (60 days): the epics and most stories are planned;
//   - 05-11 (50 days): was-here and remade leave the board;
//   - 05-31 (30 days to the second): blocked-30, lost-dep and orphan are planned;
//   - 06-01 (29 days, a second short of 30): blocked-29 is planned and edited is changed.
//
// After it, dirty is changed and not committed, remade is made again and not added, and built's one
// story is deleted and the deletion not committed.
var boardTestHistory = []boardTestStep{
	{when: "2026-05-01T12:00:00Z", write: map[string]string{
		"epics/live.md":          boardTestActive,
		"epics/built.md":         boardTestActive,
		"stories/README.md":      "# Stories\n",
		"stories/old-later.md":   boardTestStory("later", "live"),
		"stories/old-ready.md":   boardTestStory("ready", "live"),
		"stories/edited.md":      boardTestStory("later", "live"),
		"stories/dirty.md":       boardTestStory("later", "live"),
		"stories/remade.md":      boardTestStory("later", "live"),
		"stories/was-here.md":    boardTestStory("ready", "live"),
		"stories/b1.md":          boardTestStory("ready", "built"),
		"stories/all-reasons.md": boardTestStory("later", "missing-too", "depends_on", "[nowhere-too]"),
	}},
	{when: "2026-05-11T12:00:00Z", remove: []string{"stories/was-here.md", "stories/remade.md"}},
	{when: "2026-05-31T12:00:00Z", write: map[string]string{
		"stories/blocked-30.md": boardTestStory("blocked", "live"),
		"stories/lost-dep.md":   boardTestStory("ready", "live", "depends_on", "[nowhere, operator:sign, old-ready, was-here, built]"),
		"stories/orphan.md":     boardTestStory("ready", "missing"),
	}},
	{when: "2026-06-01T12:00:01Z", write: map[string]string{
		"stories/blocked-29.md": boardTestStory("blocked", "live"),
		"stories/edited.md":     boardTestStory("later", "live", "estimate_lines", "40"),
	}},
}

// boardTestGitWant is bash's output over boardTestHistory's board.
const boardTestGitWant = `board: 8 of 12 stories and epics to go through with the user:
  story  all-reasons  later, and unchanged for 60 days; its epic missing-too is not on the board; its depends_on nowhere-too is neither on the board nor in its git history  (last changed 2026-05-01)
  story  blocked-30  blocked, and unchanged for 30 days  (last changed 2026-05-31)
  story  dirty  its epic missing-dirty is not on the board  (last changed 2026-06-30 (uncommitted))
  story  lost-dep  its depends_on nowhere is neither on the board nor in its git history  (last changed 2026-05-31)
  story  old-later  later, and unchanged for 60 days  (last changed 2026-05-01)
  story  orphan  its epic missing is not on the board  (last changed 2026-05-31)
  story  remade  its depends_on nowhere-remade is neither on the board nor in its git history  (last changed 2026-06-30 (uncommitted))
  epic   built  every story of it has left the board, but it is still here: finish it with swarm.sh finish built  (last changed 2026-05-01)
(tidy --board changes nothing. For each line the user drops, take it off the board in a board PR, or with swarm.sh drop <slug> <reason> for an escalated story; a keep needs nothing.)
decided by the lead: none, as no epic on the board has a "Decided by the lead (<day>)" list
`

// boardTestFixture is a fixture's project and board, under a temp root.
type boardTestFixture struct{ project, board string }

func boardTestNew(t *testing.T) boardTestFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := boardTestFixture{project: root + "/proj"}
	f.board = f.project + "/" + boardTestBoardName
	boardTestWrite(t, f.project+"/.claude/swarm/config", "")
	return f
}

// boardTestGitBoard builds boardTestHistory's board, then its uncommitted changes.
func boardTestGitBoard(t *testing.T) boardTestFixture {
	t.Helper()
	f := boardTestNew(t)
	boardTestGit(t, f.project, "", "init", "-q", "-b", "main")
	for _, s := range boardTestHistory {
		for p, text := range s.write {
			boardTestWrite(t, f.board+"/"+p, text)
		}
		for _, p := range s.remove {
			boardTestGit(t, f.project, "", "rm", "-q", boardTestBoardName+"/"+p)
		}
		boardTestGit(t, f.project, "", "add", "-A", boardTestBoardName)
		boardTestGit(t, f.project, s.when, "commit", "-q", "-m", "step")
	}
	boardTestWrite(t, f.board+"/stories/dirty.md", boardTestStory("later", "missing-dirty"))
	boardTestWrite(t, f.board+"/stories/remade.md", boardTestStory("later", "live", "depends_on", "[nowhere-remade]"))
	if err := os.Remove(f.board + "/stories/b1.md"); err != nil {
		t.Fatal(err)
	}
	return f
}

func boardTestWrite(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// boardTestGit runs git in dir with a fixed author and no signing or hooks, at commit time when (none:
// the clock's).
func boardTestGit(t *testing.T, dir, when string, args ...string) {
	t.Helper()
	var env []string
	if when != "" {
		env = []string{"GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when}
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Env: env, Bound: boardTestBound, Args: append([]string{"-c", "user.name=t",
		"-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git %q: %v %+v", args, err, res)
	}
}

// boardTestFailStore is the real store, but a ReadFile of a path in fail fails.
type boardTestFailStore struct {
	store.Files
	fail map[string]bool
}

var errBoardTestRead = errors.New("read refused")

func (s boardTestFailStore) ReadFile(p string) ([]byte, error) {
	if s.fail[p] {
		return nil, errBoardTestRead
	}
	return s.Files.ReadFile(p)
}

// boardTestRun runs Board over the fixture with the pinned clock, reading through st.
func boardTestRun(t *testing.T, f boardTestFixture, st iface.Store) BoardReport {
	t.Helper()
	t.Setenv(boardTestNowVar, strconv.FormatInt(boardTestNow.Unix(), 10))
	return Board(BoardDeps{Reader: frontmatter.Reader{Store: st, Board: f.board, ProjectDir: f.project}, Repo: git.Repo{}})
}

// boardTestOut is want with the fixture's project in place of boardTestProject.
func boardTestOut(f boardTestFixture, want string) string {
	return strings.ReplaceAll(want, boardTestProject, f.project)
}

func TestBoardGit(t *testing.T) {
	f := boardTestGitBoard(t)
	got := boardTestRun(t, f, store.Files{})
	boardTestCheck(t, got, boardTestGitWant)
	if got.Warn != nil {
		t.Errorf("warn: %v", got.Warn)
	}
	boardTestDie(t, got, "")
}

func TestBoardNothing(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/live.md", boardTestActive)
	boardTestWrite(t, f.board+"/stories/s1.md", boardTestStory("later", "live"))
	boardTestGit(t, f.project, "", "init", "-q", "-b", "main")
	boardTestGit(t, f.project, "", "add", "-A")
	boardTestGit(t, f.project, "2026-06-20T12:00:00Z", "commit", "-q", "-m", "plan")
	got := boardTestRun(t, f, store.Files{})
	boardTestCheck(t, got, `board: nothing to go through (2 stories and epics looked at)
decided by the lead: none, as no epic on the board has a "Decided by the lead (<day>)" list
`)
	boardTestDie(t, got, "")
}

func TestBoardOutsideGit(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/live.md", boardTestActive)
	boardTestWrite(t, f.board+"/stories/s1.md", boardTestStory("later", "live", "depends_on", "[gone-dep, operator:sign, live]"))
	got := boardTestRun(t, f, store.Files{})
	boardTestCheck(t, got, boardTestOut(f, `board: <project>/docs has no git history, so no age is judged and every depends_on not on the board reads as gone
board: 1 of 2 stories and epics to go through with the user:
  story  s1  its depends_on gone-dep is neither on the board nor in its git history  (last changed unknown, no git history)
(tidy --board changes nothing. For each line the user drops, take it off the board in a board PR, or with swarm.sh drop <slug> <reason> for an escalated story; a keep needs nothing.)
decided by the lead: none, as no epic on the board has a "Decided by the lead (<day>)" list
`))
	boardTestDie(t, got, "")
}

func TestBoardDepsUnread(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/live.md", boardTestActive)
	boardTestWrite(t, f.board+"/stories/s1.md", boardTestStory("ready", "live", "depends_on", "[gone-dep]"))
	boardTestWrite(t, f.board+"/stories/s2.md", boardTestStory("ready", "missing"))
	got := boardTestRun(t, f, boardTestFailStore{fail: map[string]bool{f.board + "/stories/s1.md": true}})
	boardTestCheck(t, got, boardTestOut(f, `board: <project>/docs has no git history, so no age is judged and every depends_on not on the board reads as gone
board: the stories' depends_on could not be read, so none is judged
board: 1 of 3 stories and epics to go through with the user:
  story  s2  its epic missing is not on the board  (last changed unknown, no git history)
(tidy --board changes nothing. For each line the user drops, take it off the board in a board PR, or with swarm.sh drop <slug> <reason> for an escalated story; a keep needs nothing.)
decided by the lead: none, as no epic on the board has a "Decided by the lead (<day>)" list
`))
	if !errors.Is(got.Warn, errBoardTestRead) {
		t.Errorf("warn: %v, want %v", got.Warn, errBoardTestRead)
	}
	boardTestDie(t, got, "")
}

// boardTestAlpha is an epic with two lists: one of two calls, the first going on over an indented
// line, ended by an empty item whose indented line goes on with nothing; and one ended by a line that
// is neither an item nor goes on with one.
const boardTestAlpha = `---
status: active
---

# Alpha

**Decided by the lead (2026-06-02)** while planning:
- split the reader
  into two stories
- keep the cache
-` + " " + `
  never read
- never read

**Decided by the lead (2026-06-10)**
- drop the old flag
Not an item.
- never read either
`

// boardTestBeta is an epic with one list, whose day is between alpha's two, and a heading whose day is
// not one.
const boardTestBeta = `---
status: active
---

**Decided by the lead (2026-6-5)**
- never read
**Decided by the lead (2026-06-05)**
- port it whole
- and its test
`

func TestBoardDecidedOne(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/alpha.md", boardTestAlpha)
	got := boardTestRun(t, f, store.Files{})
	boardTestCheck(t, got, boardTestOut(f, `board: <project>/docs has no git history, so no age is judged and every depends_on not on the board reads as gone
board: nothing to go through (1 stories and epics looked at)
decided by the lead: 3 calls in 1 epics, newest first, for the user to read; each stands until the user overrules it in its epic:
  2026-06-10  alpha  drop the old flag
  2026-06-02  alpha  split the reader into two stories
  2026-06-02  alpha  keep the cache
`))
	boardTestDie(t, got, "")
}

func TestBoardDecidedTwo(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/alpha.md", boardTestAlpha)
	boardTestWrite(t, f.board+"/epics/beta.md", boardTestBeta)
	boardTestWrite(t, f.board+"/epics/gamma.md", boardTestItem("**Decided by the lead (2026-06-10)**\n- gamma's call\n", "status", "active"))
	got := boardTestRun(t, f, store.Files{})
	boardTestCheck(t, got, boardTestOut(f, `board: <project>/docs has no git history, so no age is judged and every depends_on not on the board reads as gone
board: nothing to go through (3 stories and epics looked at)
decided by the lead: 6 calls in 3 epics, newest first, for the user to read; each stands until the user overrules it in its epic:
  2026-06-10  alpha  drop the old flag
  2026-06-10  gamma  gamma's call
  2026-06-05  beta  port it whole
  2026-06-05  beta  and its test
  2026-06-02  alpha  split the reader into two stories
  2026-06-02  alpha  keep the cache
`))
	boardTestDie(t, got, "")
}

func TestBoardDecidedUnread(t *testing.T) {
	f := boardTestNew(t)
	boardTestWrite(t, f.board+"/epics/alpha.md", boardTestAlpha)
	got := boardTestRun(t, f, boardTestFailStore{fail: map[string]bool{f.board + "/epics/alpha.md": true}})
	boardTestCheck(t, got, boardTestOut(f, `board: <project>/docs has no git history, so no age is judged and every depends_on not on the board reads as gone
board: nothing to go through (1 stories and epics looked at)
`))
	boardTestDie(t, got, boardTestOut(f, "tidy --board: could not read the epics in <project>/docs/epics"))
}

// boardTestCheck fails the test when Board's stdout is not want.
func boardTestCheck(t *testing.T, got BoardReport, want string) {
	t.Helper()
	if got.Out != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got.Out, want)
	}
}

// boardTestDie fails the test when Board's die is not want ("": none).
func boardTestDie(t *testing.T, got BoardReport, want string) {
	t.Helper()
	if got.Die != want {
		t.Errorf("die %q, want %q", got.Die, want)
	}
}
