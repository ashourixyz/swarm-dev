package recurring

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gitCases is the file of git fixtures. Each case's steps build a repo, and each call's want is what
// recurring.py's board_log, board_commits or check_story gave over that repo, recorded once with
// python3 (3.9.6 and 3.14.7 gave the same file, 2026-12-07) before the port deletes the .py. The PR
// that added the file shows the run.
const gitCases = "testdata/git.json"

// stepBound bounds one git call that builds a fixture.
const stepBound = 30 * time.Second

// The git config, names and emails every fixture runs under, as the recording did, so each commit
// is the one recorded and no user or system config changes git's output. The dates are each step's.
var gitPins = map[string]string{
	"GIT_CONFIG_GLOBAL":   os.DevNull,
	"GIT_CONFIG_NOSYSTEM": "1",
	"GIT_AUTHOR_NAME":     "swarm",
	"GIT_AUTHOR_EMAIL":    "swarm@example.com",
	"GIT_COMMITTER_NAME":  "swarm",
	"GIT_COMMITTER_EMAIL": "swarm@example.com",
}

// gitFile is testdata/git.json: the board folder under each case's repo, and the cases.
type gitFile struct {
	Board string    `json:"board"`
	Cases []gitCase `json:"cases"`
}

// gitCase is one fixture repo: the steps that build it and the calls made on its board.
type gitCase struct {
	Name  string    `json:"name"`
	Steps []gitStep `json:"steps"`
	Calls []gitAsk  `json:"calls"`
}

// gitStep writes Text to the repo path Write, or runs git -C <repo> Git with both dates set to Date.
type gitStep struct {
	Write string   `json:"write"`
	Text  string   `json:"text"`
	Git   []string `json:"git"`
	Date  string   `json:"date"`
}

// gitAsk is one call: log (BoardLog with Args), commits (BoardCommits with Args) or check
// (CheckStory for Kind), and the Python's answer as JSON.
type gitAsk struct {
	Op   string          `json:"op"`
	Args []string        `json:"args"`
	Kind string          `json:"kind"`
	Want json.RawMessage `json:"want"`
}

// cutRepo runs git through the adapter and then reports every run as cut short by its bound, keeping
// the code and output git gave. It fails the test on a call whose bound is not GitSeconds. Its other
// methods are the adapter's.
type cutRepo struct {
	git.Repo
	t *testing.T
}

func (c cutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound != GitSeconds*time.Second {
		c.t.Errorf("git %q bound %v, want %d s", call.Args, call.Bound, GitSeconds)
	}
	got, err := git.Repo{}.Run(call)
	got.TimedOut = true
	return got, err
}

// TestBoardGit builds each fixture repo and runs each call on its board through the git adapter,
// failing when the Go's answer is not byte for byte the Python's. A second pass runs the same calls
// with every git cut short, where each answer must be what no git repo gives: "", no commits and no
// check. If BoardLog reads another ref or drops a flag, BoardCommits splits otherwise, CheckStory
// takes another path or kind, or a cut git gives what it printed, a row goes red.
func TestBoardGit(t *testing.T) {
	raw, err := os.ReadFile(gitCases)
	if err != nil {
		t.Fatal(err)
	}
	var file gitFile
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
			for j, ask := range c.Calls {
				if got := answer(t, git.Repo{}, board, ask); !sameJSON(t, got, ask.Want) {
					t.Errorf("call %d %s %q %q = %s, want %s", j, ask.Op, ask.Args, ask.Kind, got, compact(t, ask.Want))
				}
				if got, want := answer(t, cutRepo{t: t}, board, ask), cutWant(ask.Op); !sameJSON(t, got, want) {
					t.Errorf("cut git: call %d %s %q %q = %s, want %s", j, ask.Op, ask.Args, ask.Kind, got, want)
				}
			}
		})
	}
}

// cutWant is what a call gives when every git is cut short: a failing git's answer, as the no git
// repo fixture records it.
func cutWant(op string) json.RawMessage {
	switch op {
	case "log":
		return json.RawMessage(`""`)
	case "commits":
		return json.RawMessage(`[]`)
	}
	return json.RawMessage(`null`)
}

// build makes root and runs the steps in it.
func build(t *testing.T, root string, steps []gitStep) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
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
		ctx, cancel := context.WithTimeout(context.Background(), stepBound)
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, s.Git...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+s.Date, "GIT_COMMITTER_DATE="+s.Date)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("git %q: %v\n%s", s.Git, err, out)
		}
	}
}

// answer runs one call through repo and gives its answer in the recording's JSON shape: log as its
// text, commits as [format, paths] pairs, check as [slug, day] or null.
func answer(t *testing.T, repo iface.Repo, board string, ask gitAsk) json.RawMessage {
	t.Helper()
	var got any
	var err error
	switch ask.Op {
	case "log":
		got, err = BoardLog(repo, board, ask.Args...)
	case "commits":
		var commits []Commit
		commits, err = BoardCommits(repo, board, ask.Args...)
		pairs := []any{}
		for _, c := range commits {
			pairs = append(pairs, []any{c.Format, c.Paths})
		}
		got = pairs
	case "check":
		var check Check
		var ok bool
		check, ok, err = CheckStory(repo, board, ask.Kind)
		if ok {
			got = []string{check.Slug, check.Day.Format(time.DateOnly)}
		}
	default:
		t.Fatalf("unknown op %q", ask.Op)
	}
	if err != nil {
		t.Fatalf("%s: %v", ask.Op, err)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sameJSON reports whether two JSON texts hold the same value, strings compared byte for byte.
func sameJSON(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("want %s: %v", strconv.Quote(string(b)), err)
	}
	return reflect.DeepEqual(x, y)
}

// TestPyStem pins pyStem to Python's os.path.splitext(os.path.basename(p))[0] on each row, run by hand
// (Python 3.14.7, 2026-12-07). If the stem cuts at a leading dot, or at the first dot, a row goes red.
func TestPyStem(t *testing.T) {
	rows := []struct{ path, want string }{
		{"docs/stories/a.md", "a"},
		{"stories/a.b.md", "a.b"},
		{"stories/.md", ".md"},
		{"stories/..md", "..md"},
		{"stories/.a.md", ".a"},
		{"stories/noext", "noext"},
		{"a.", "a"},
		{"stories/tab\there.md", "tab\there"},
	}
	for _, row := range rows {
		if got := pyStem(row.path); got != row.want {
			t.Errorf("pyStem(%q) = %q, want %q", row.path, got, row.want)
		}
	}
}

// compact is the JSON text j on one line, for a failure message.
func compact(t *testing.T, j json.RawMessage) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, j); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
