package recurring

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// boardLogCases is the file of board log fixtures. Each case's steps build a repo with
// git_test.go's builder, and each want is what flow_holds.py's deleted() or flow_idle_slots.py's
// board_ref, board_log and git gave over that repo, with the warning idle_slots wrote on stderr
// (its board's path written <board>). They were recorded once with python3 (3.14.7 and 3.9.6 gave
// the same file, 2026-12-08) before the port deletes the .py files. The PR that added the file
// shows the run.
const boardLogCases = "testdata/boardlog.json"

// boardMark stands for the board's path in a recorded warning, since each run's temp dir differs.
const boardMark = "<board>"

// boardLogFile is testdata/boardlog.json: the board folder under each case's repo, and the cases.
type boardLogFile struct {
	Board string         `json:"board"`
	Cases []boardLogCase `json:"cases"`
}

// boardLogCase is one fixture repo: its steps, board_ref's answer (null for none), the calls made
// on its board in order, and what idle_slots wrote on stderr over them.
type boardLogCase struct {
	Name    string        `json:"name"`
	Steps   []gitStep     `json:"steps"`
	Ref     *string       `json:"ref"`
	Calls   []boardLogAsk `json:"calls"`
	Warning string        `json:"warning"`
}

// boardLogAsk is one call: holds (deleted(Slug)), or slots (board_log with Args and Paths, or with
// Ref set, idle_slots' git log on that ref with board_log's flags), and the Python's answer as JSON.
type boardLogAsk struct {
	Op    string          `json:"op"`
	Slug  string          `json:"slug"`
	Ref   string          `json:"ref"`
	Args  []string        `json:"args"`
	Paths []string        `json:"paths"`
	Want  json.RawMessage `json:"want"`
}

// pyIsoformat is Python's datetime.isoformat() for a time with whole seconds and a zone.
const pyIsoformat = "2006-01-02T15:04:05-07:00"

// holdsArgs are the arguments flow_holds.py's deleted() gives git log after its ref.
var holdsArgs = []string{"-s", "--diff-filter=D", "-1", "--format=%H %cI"}

// cutWarning is the one warning when every git is cut short: the git-dir check is the first git.
var cutWarning = fmt.Sprintf("warning: idle_slots: git rev-parse in %s failed (timed out after %d s): what it reads is left out\n", boardMark, GitSeconds)

// TestBoardLogAt builds each fixture repo and replays its calls through BoardRef, BoardLogAt and one
// Warner, as the Python's callers make them, failing when a ref, an answer or the warning is not
// byte for byte the Python's. A second pass replays them with every git cut short, where the ref is
// none, each answer is a failing git's and the one warning names the cut. If BoardRef reads HEAD
// over origin/HEAD, BoardLogAt drops or moves a flag or a path, the Warner writes twice or names
// another git, or a cut git gives what it printed, a row goes red.
func TestBoardLogAt(t *testing.T) {
	raw, err := os.ReadFile(boardLogCases)
	if err != nil {
		t.Fatal(err)
	}
	var file boardLogFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for k, v := range gitPins {
		t.Setenv(k, v)
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			parent := t.TempDir()
			t.Setenv("GIT_CEILING_DIRECTORIES", parent)
			root := filepath.Join(parent, "repo")
			build(t, root, c.Steps)
			board := filepath.Join(root, file.Board)

			ref, answers, warning := replay(t, git.Repo{}, board, c.Calls)
			wantRef := ""
			if c.Ref != nil {
				wantRef = *c.Ref
			}
			if ref != wantRef {
				t.Errorf("BoardRef = %q, want %q", ref, wantRef)
			}
			for j, ask := range c.Calls {
				if !sameJSON(t, answers[j], ask.Want) {
					t.Errorf("call %d %s %q %q %q %q = %s, want %s", j, ask.Op, ask.Slug, ask.Ref, ask.Args, ask.Paths, answers[j], compact(t, ask.Want))
				}
			}
			if warning != c.Warning {
				t.Errorf("warning = %q, want %q", warning, c.Warning)
			}

			ref, answers, warning = replay(t, cutRepo{t: t}, board, c.Calls)
			if ref != "" {
				t.Errorf("cut git: BoardRef = %q, want none", ref)
			}
			for j, ask := range c.Calls {
				if want := cutAnswer(ask.Op); !sameJSON(t, answers[j], want) {
					t.Errorf("cut git: call %d %s %q %q = %s, want %s", j, ask.Op, ask.Slug, ask.Args, answers[j], want)
				}
			}
			if warning != cutWarning {
				t.Errorf("cut git: warning = %q, want %q", warning, cutWarning)
			}
		})
	}
}

// cutAnswer is what a call gives when every git is cut short: a failing git's answer.
func cutAnswer(op string) json.RawMessage {
	if op == "holds" {
		return json.RawMessage(`["", null]`)
	}
	return json.RawMessage(`""`)
}

// replay runs BoardRef, hands its error to a Warner as idle_slots' board_ref does, then makes each
// call in order. It gives the ref, each answer in the recording's JSON shape and what the Warner
// wrote, with board's path written boardMark.
func replay(t *testing.T, repo iface.Repo, board string, calls []boardLogAsk) (string, []json.RawMessage, string) {
	t.Helper()
	var out bytes.Buffer
	warner := &Warner{Out: &out, Board: board}
	ref, err := BoardRef(repo, board)
	mustBeGit(t, err)
	warner.Warn(err)
	var answers []json.RawMessage
	for _, ask := range calls {
		var got any
		switch ask.Op {
		case "holds":
			got = holdsDeleted(t, repo, board, ref, ask.Slug)
		case "slots":
			got = slotsLog(t, repo, board, ref, ask, warner)
		default:
			t.Fatalf("unknown op %q", ask.Op)
		}
		text, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		answers = append(answers, text)
	}
	return ref, answers, strings.ReplaceAll(out.String(), board, boardMark)
}

// holdsDeleted is flow_holds.py's deleted(slug) over BoardLogAt: ["", nil] while the story's file is
// on the board or with no ref, else the deleting commit and its time, as [commit, time or nil]. A
// git that fails reads as no output, and holds reads git's output as text=True. The time is parsed
// as holds' when() parses it and written as the recorder wrote it, with isoformat(), so git's Z or
// +00:00 for UTC reads the same.
func holdsDeleted(t *testing.T, repo iface.Repo, board, ref, slug string) []any {
	t.Helper()
	if _, err := os.Stat(filepath.Join(board, "stories", slug+".md")); err == nil || ref == "" {
		return []any{"", nil}
	}
	stdout, _, err := BoardLogAt(repo, board, LogQuery{Ref: ref, Args: holdsArgs, Paths: []string{"./stories/" + slug + ".md"}})
	mustBeGit(t, err)
	text := ""
	if err == nil {
		if text, err = pytext.Strict(stdout); err != nil {
			t.Fatal(err)
		}
	}
	commit, when, _ := strings.Cut(strings.TrimFunc(text, isPySpace), " ")
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return []any{commit, nil}
	}
	return []any{commit, at.Format(pyIsoformat)}
}

// slotsLog is flow_idle_slots.py's board_log over BoardLogAt on the case's ref, or its git log on
// ask's own ref: "" with no ref, and no git run; else git's output, read with bad bytes replaced,
// or "" for a git that fails, whose failure goes to the Warner.
func slotsLog(t *testing.T, repo iface.Repo, board, ref string, ask boardLogAsk, warner *Warner) string {
	t.Helper()
	if ask.Ref != "" {
		ref = ask.Ref
	}
	if ref == "" {
		return ""
	}
	stdout, _, err := BoardLogAt(repo, board, LogQuery{Ref: ref, Args: ask.Args, Paths: ask.Paths})
	mustBeGit(t, err)
	warner.Warn(err)
	if err != nil {
		return ""
	}
	return pytext.Text(stdout, pytext.DecodeReplace)
}

// mustBeGit fails the test on an error that is not git's own failure: a git that could not start.
func mustBeGit(t *testing.T, err error) {
	t.Helper()
	var failed *GitError
	if err != nil && !errors.As(err, &failed) {
		t.Fatal(err)
	}
}

// TestGitWhy pins gitWhy to idle_slots' (stderr.strip().splitlines() or [f"exit {code}"])[0] on each
// row, with stderr decoded as its run does (UTF-8, errors="replace", text mode's newlines), run by
// hand (Python 3.14.7, 2026-12-08). If gitWhy keeps a leading blank line, cuts at a space, splits
// at fewer breaks than Python or drops the exit code, a row goes red.
func TestGitWhy(t *testing.T) {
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
		{1, "a b", "a"},
		{1, "x  \ny", "x  "},
		{1, "\xffbad\n", "�bad"},
	}
	for _, row := range rows {
		if got := gitWhy(row.code, row.stderr); got != row.want {
			t.Errorf("gitWhy(%d, %q) = %q, want %q", row.code, row.stderr, got, row.want)
		}
	}
}

// TestWarnerOnlyGitErrors pins what the Warner takes: no error and a git that could not start write
// nothing and use up no warning, and the first *GitError then writes its line. If Warn writes for
// any error, or a non-git error spends the one warning, it goes red.
func TestWarnerOnlyGitErrors(t *testing.T) {
	var out bytes.Buffer
	warner := &Warner{Out: &out, Board: "b"}
	warner.Warn(nil)
	warner.Warn(errors.New("exec: git: not found"))
	warner.Warn(&GitError{Args: []string{"show", "x"}, Code: 128, Why: "fatal: x"})
	warner.Warn(&GitError{Args: []string{"log"}, Code: 1, Why: "exit 1"})
	if want := "warning: idle_slots: git show in b failed (fatal: x): what it reads is left out\n"; out.String() != want {
		t.Errorf("warnings = %q, want %q", out.String(), want)
	}
}
