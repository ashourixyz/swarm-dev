package idleslots

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/recurring"
)

// boardCases is the file of board fixtures. Each case's steps build a folder with a repo under
// repo/ and the swarm's files under swarm/, and each want is what flow_idle_slots.py's body gave
// over it: its top level up to full(), then board_ref(), story and buildable for each slug in order,
// with the warning it wrote on stderr (its board's path written <board>). They were recorded once
// with python3 (3.14.7 and 3.9.6 gave the same file, 2026-12-08) before the port deletes the .py.
// The PR that added the file shows the run.
const boardCases = "testdata/board.json"

// boardMark stands for the board's path in a recorded warning, since each run's temp dir differs.
const boardMark = "<board>"

// boardStepBound is how long one git step of a fixture may run.
const boardStepBound = 30 * time.Second

// boardGitPins keep the user's and the system's git config out of each fixture, and fix its author.
var boardGitPins = map[string]string{
	"GIT_CONFIG_GLOBAL":   os.DevNull,
	"GIT_CONFIG_NOSYSTEM": "1",
	"GIT_AUTHOR_NAME":     "swarm",
	"GIT_AUTHOR_EMAIL":    "swarm@example.com",
	"GIT_COMMITTER_NAME":  "swarm",
	"GIT_COMMITTER_EMAIL": "swarm@example.com",
}

type boardFile struct {
	Cases []boardCase `json:"cases"`
}

// boardCase is one fixture: its steps, the board folder under repo/, the agent kinds, the ok
// events.tsv lines, agents.tsv's rows, the slugs story is asked for, the names full is asked for,
// and what the Python gave.
type boardCase struct {
	Name    string      `json:"name"`
	Steps   []boardStep `json:"steps"`
	Board   string      `json:"board"`
	Kinds   string      `json:"kinds"`
	Events  []string    `json:"events"`
	Rows    []BoardRow  `json:"rows"`
	Stories []string    `json:"stories"`
	Full    []string    `json:"full"`
	Want    boardWant   `json:"want"`
}

// boardStep writes Text to Write, a path under the case's folder, or runs git in repo/ with Git,
// its author and committer dated Date.
type boardStep struct {
	Write string   `json:"write"`
	Text  string   `json:"text"`
	Git   []string `json:"git"`
	Date  string   `json:"date"`
}

type boardWant struct {
	Ref       *string             `json:"ref"`
	Stories   []map[string]string `json:"stories"`
	Buildable []bool              `json:"buildable"`
	Names     []string            `json:"names"`
	Under     map[string][]string `json:"under"`
	Full      []string            `json:"full"`
	Warning   string              `json:"warning"`
}

// TestBoard builds each fixture and replays the Python's calls through Recorded, Ref, Story,
// Buildable and Full on one Warner, failing when an answer or the warning is not the Python's. If
// Buildable lets a draft epic's or an unlisted kind's story through, Story misses a story a merge
// deleted, Recorded reads history for a short name with no added s or keeps README, Full maps a cut
// two records share, or the warning prints twice, a case goes red. boardExact is the one case no
// Python recorded.
func TestBoard(t *testing.T) {
	raw, err := os.ReadFile(boardCases)
	if err != nil {
		t.Fatal(err)
	}
	var file boardFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for k, v := range boardGitPins {
		t.Setenv(k, v)
	}
	for _, c := range append(file.Cases, boardExact) {
		t.Run(c.Name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CEILING_DIRECTORIES", root)
			boardBuild(t, root, c.Steps)
			var out bytes.Buffer
			b := boardOver(git.Repo{}, root, c.Board, &out)
			got := boardReplay(t, b, root, c)
			got.Warning = strings.ReplaceAll(out.String(), b.Dir, boardMark)
			if !reflect.DeepEqual(got, c.Want) {
				gotJSON, _ := json.Marshal(got)
				wantJSON, _ := json.Marshal(c.Want)
				t.Errorf("got  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}

// boardExactSlug is a slug of exactly 32 characters, so its own name is also herdr's cut of boardExactLong.
const (
	boardExactSlug = "a-merged-story-with-32-character"
	boardExactLong = boardExactSlug + "-and-more"
)

// boardExact is a merged story of boardExactSlug, built with no session log, beside boardExactLong on
// the board. Each full name stays its own: if Full gave the cut to the longer slug, the merged story's
// build would count as the longer one's. The build may still be either's, so Under names both for a
// clash: if it left one out, a story touching only that one's files would not wait.
var boardExact = boardCase{
	Name: "a slug of exactly 32 characters beside a longer one that starts with it",
	Steps: []boardStep{
		{Git: []string{"init", "-q", "-b", "main"}},
		{Write: "repo/stories/" + boardExactSlug + ".md", Text: "---\nstatus: review\n---\n"},
		{Write: "repo/stories/" + boardExactLong + ".md", Text: "---\nstatus: ready\n---\n"},
		{Git: []string{"add", "-A"}},
		{Git: []string{"commit", "-qm", "add"}, Date: "2026-01-01T12:00:00+0000"},
		{Git: []string{"rm", "-q", "stories/" + boardExactSlug + ".md"}},
		{Git: []string{"commit", "-qm", "merge it"}, Date: "2026-01-02T12:00:00+0000"},
	},
	Rows:    []BoardRow{{Slug: boardExactSlug}},
	Stories: []string{boardExactLong},
	Full:    []string{boardExactSlug, boardExactLong},
	Want: boardWant{
		Ref:       new("HEAD"),
		Stories:   []map[string]string{{"status": "ready"}},
		Buildable: []bool{true},
		Names:     []string{boardExactSlug, boardExactLong},
		Under:     map[string][]string{boardExactSlug: {boardExactSlug, boardExactLong}},
		Full:      []string{boardExactSlug, boardExactLong},
	},
}

// boardOver is the Board for a fixture under root, its warnings written to out.
func boardOver(repo iface.Repo, root, board string, out *bytes.Buffer) *Board {
	dir := filepath.Join(root, "repo", board)
	return &Board{
		Store:  store.Files{},
		Repo:   repo,
		Dir:    dir,
		State:  filepath.Join(root, "swarm", "board-state"),
		Warner: &recurring.Warner{Out: out, Board: dir},
	}
}

// boardReplay makes the recorder's calls in its order: Recorded, Ref, then Story and Buildable for
// each slug, then Full for each name. It gives the answers in the recording's shape, without the
// warning.
func boardReplay(t *testing.T, b *Board, root string, c boardCase) boardWant {
	t.Helper()
	var events []BoardEvent
	for _, line := range c.Events {
		f := strings.Split(line, "\t")
		events = append(events, BoardEvent{Command: f[1], Target: f[2]})
	}
	records, err := b.Recorded(filepath.Join(root, "swarm", "briefs"), c.Rows, events)
	if err != nil {
		t.Fatal(err)
	}
	var got boardWant
	ref, err := b.Ref()
	if err != nil {
		t.Fatal(err)
	}
	if ref != "" {
		got.Ref = &ref
	}
	for _, slug := range c.Stories {
		fm, err := b.Story(slug)
		if err != nil {
			t.Fatal(err)
		}
		ok, err := b.Buildable(fm, c.Kinds)
		if err != nil {
			t.Fatal(err)
		}
		got.Stories = append(got.Stories, fm)
		got.Buildable = append(got.Buildable, ok)
	}
	got.Names, got.Under = records.Names, records.Under
	for _, n := range c.Full {
		got.Full = append(got.Full, records.Full(n))
	}
	return got
}

// boardCutRepo is the git adapter with every run marked cut short by its bound, as Repo.Run marks
// a git still going when the bound passes. It checks each call's bound.
type boardCutRepo struct {
	git.Repo
	t *testing.T
}

func (c boardCutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound != recurring.GitSeconds*time.Second {
		c.t.Errorf("git %q bound %v, want %d s", call.Args, call.Bound, recurring.GitSeconds)
	}
	got, err := git.Repo{}.Run(call)
	got.TimedOut = true
	return got, err
}

// TestBoardCutGit replays the HEAD-only case with every git cut short: no ref, a story read from
// the board as before, none for a story only git could find, and one warning naming the first cut,
// the git-dir check. If a cut git gives what it printed, or Git runs with another bound, it goes red.
func TestBoardCutGit(t *testing.T) {
	raw, err := os.ReadFile(boardCases)
	if err != nil {
		t.Fatal(err)
	}
	var file boardFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for k, v := range boardGitPins {
		t.Setenv(k, v)
	}
	c := file.Cases[1]
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	boardBuild(t, root, c.Steps)
	var out bytes.Buffer
	b := boardOver(boardCutRepo{t: t}, root, c.Board, &out)
	got := boardReplay(t, b, root, c)
	want := boardWant{
		Stories:   []map[string]string{{"status": "ready"}, {}},
		Buildable: []bool{true, false},
		Names:     []string{"only"},
		Under:     map[string][]string{"only": {"only"}},
		Full:      []string{"only"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cut git: got %+v, want %+v", got, want)
	}
	wantWarning := fmt.Sprintf("warning: idle_slots: git rev-parse in %s failed (timed out after %d s): what it reads is left out\n", b.Dir, recurring.GitSeconds)
	if out.String() != wantWarning {
		t.Errorf("cut git: warning = %q, want %q", out.String(), wantWarning)
	}
}

// TestBoardWhy pins boardWhy to idle_slots' (stderr.strip().splitlines() or [f"exit {code}"])[0],
// on the rows recurring's TestGitWhy took from Python 3.14.7 by hand (2026-12-08). If boardWhy keeps
// a leading blank line, cuts at a space, splits at fewer breaks than Python or drops the exit code,
// a row goes red.
func TestBoardWhy(t *testing.T) {
	rows := []struct {
		code         int
		stderr, want string
	}{
		{128, "  \n fatal: a\nhint: b\n", "fatal: a"},
		{1, "", "exit 1"},
		{1, " \n\t\x1f", "exit 1"},
		{-9, "", "exit -9"},
		{1, "fatal: a\x1cb", "fatal: a"},
		{1, "fatal: a\rb", "fatal: a"},
		{1, "a\u2028b", "a"},
		{1, "x  \ny", "x  "},
		{1, "\xffbad\n", "�bad"},
	}
	for _, row := range rows {
		if got := boardWhy(row.code, row.stderr); got != row.want {
			t.Errorf("boardWhy(%d, %q) = %q, want %q", row.code, row.stderr, got, row.want)
		}
	}
}

// boardBuild runs a fixture's steps under root, its git steps in root/repo.
func boardBuild(t *testing.T, root string, steps []boardStep) {
	t.Helper()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		if s.Write != "" {
			path := filepath.Join(root, s.Write)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(s.Text), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), boardStepBound)
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, s.Git...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+s.Date, "GIT_COMMITTER_DATE="+s.Date)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("git %q: %v\n%s", s.Git, err, out)
		}
	}
}
