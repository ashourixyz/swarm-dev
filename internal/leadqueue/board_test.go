package leadqueue

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// boardFile holds the fixture board's spec and each case with what flow_lead_queue.py's own
// functions gave over it, recorded once by python3 (the version it names), so the test starts no
// python3 and still holds once the Python is gone.
const boardFile = "testdata/board.json"

// boardRootMark stands for the temp root in a recorded path.
const boardRootMark = "<root>"

// boardSetupBound bounds one git call that builds the fixture.
const boardSetupBound = 30 * time.Second

// boardGitSetup is the git the fixture is built with: no signing and no hooks, so the user's own
// config cannot stop a commit.
var boardGitSetup = []string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
	"-c", "core.hooksPath=/dev/null", "-c", "init.defaultBranch=main"}

// boardRecording is boardFile's shape.
type boardRecording struct {
	Recorded struct{ Python string }
	Board    struct {
		Home     string                  `json:"home"`
		Projects map[string]boardProject `json:"projects"`
	} `json:"board"`
	Cases []boardCase `json:"cases"`
}

// boardProject is one project: its commits, made in a git repo at its root when Git is set, then the
// files, folders and removals left uncommitted. A path that starts ~/ is under the home folder.
type boardProject struct {
	Git     bool              `json:"git"`
	Commits []boardCommit     `json:"commits"`
	Files   map[string]string `json:"files"`
	Dirs    []string          `json:"dirs"`
	Remove  []string          `json:"remove"`
}

// boardCommit is one commit: the files it writes (Hex as hex bytes) and removes.
type boardCommit struct {
	Write  map[string]string `json:"write"`
	Hex    map[string]string `json:"hex"`
	Remove []string          `json:"remove"`
}

// boardCase is one call: Do names the reader, and the rest are its arguments. Want is {"value": v} or
// {"error": str(e)}.
type boardCase struct {
	Name    string          `json:"name"`
	Project string          `json:"project"`
	Do      string          `json:"do"`
	Slug    string          `json:"slug"`
	What    string          `json:"what"`
	HeldBy  bool            `json:"held_by"`
	Kinds   []string        `json:"kinds"`
	Limit   int             `json:"limit"`
	Want    json.RawMessage `json:"want"`
}

// boardStoryCases are the cases the story names, so a re-recording that drops one fails.
var boardStoryCases = []string{
	"a key only in the body is not waiting", "state with a matching @base", "state without @base",
	"CRLF kept", "a costs block list with comments", "an unreadable deleted story is money",
	"a deleted epic is not money", "a story in HEAD only", "a limit of 20",
	"the board, from a config line with a comment", "board_dir with ~", "a git answer that is not UTF-8",
}

func boardLoad(t *testing.T) boardRecording {
	t.Helper()
	raw, err := os.ReadFile(boardFile)
	if err != nil {
		t.Fatal(err)
	}
	var r boardRecording
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// boardAt is rel's path under root: under the home folder for ~/, else under the project.
func boardAt(root, home, project, rel string) string {
	if after, ok := strings.CutPrefix(rel, "~/"); ok {
		return filepath.Join(root, home, after)
	}
	return filepath.Join(root, project, rel)
}

func boardWrite(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func boardRunGit(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), boardSetupBound)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "git", append(slices.Clone(boardGitSetup), args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// boardBuild makes each project under root as the recorder made it.
func boardBuild(t *testing.T, r boardRecording, root string) {
	t.Helper()
	home := r.Board.Home
	for name, p := range r.Board.Projects {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(dir, ".swarm"), 0o755); err != nil {
			t.Fatal(err)
		}
		if p.Git {
			boardRunGit(t, "init", "-q", dir)
		}
		for _, c := range p.Commits {
			for rel, text := range c.Write {
				boardWrite(t, boardAt(root, home, name, rel), []byte(text))
			}
			for rel, hx := range c.Hex {
				b, err := hex.DecodeString(hx)
				if err != nil {
					t.Fatal(err)
				}
				boardWrite(t, boardAt(root, home, name, rel), b)
			}
			for _, rel := range c.Remove {
				if err := os.Remove(boardAt(root, home, name, rel)); err != nil {
					t.Fatal(err)
				}
			}
			boardRunGit(t, "-C", dir, "add", "-A")
			boardRunGit(t, "-C", dir, "commit", "-qm", "step")
		}
		for rel, text := range p.Files {
			boardWrite(t, boardAt(root, home, name, rel), []byte(text))
		}
		for _, rel := range p.Dirs {
			if err := os.MkdirAll(boardAt(root, home, name, rel), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, rel := range p.Remove {
			if err := os.Remove(boardAt(root, home, name, rel)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// boardCall runs one case's reader on b and gives its answer as the recorder wrote it.
func boardCall(t *testing.T, b *Board, c boardCase, root string) (any, error) {
	t.Helper()
	switch c.Do {
	case "dir":
		return strings.Replace(b.Dir(), root, boardRootMark, 1), nil
	case "cfg":
		raw, err := os.ReadFile(filepath.Join(b.Project(), boardConfigFile))
		if err != nil {
			t.Fatal(err)
		}
		return boardConfigValues(raw), nil
	case "still_waiting":
		return b.StillWaiting(c.Slug, c.What)
	case "blocked_now":
		return b.BlockedNow(c.Slug, c.HeldBy)
	case "alert_waiting":
		return b.AlertWaiting(c.Slug, c.Kinds)
	case "story_epic":
		return b.StoryEpic(c.Slug)
	case "stories":
		return b.Stories()
	case "story_text":
		text, ok, err := b.StoryText(c.Slug)
		if !ok {
			return nil, err
		}
		return text, err
	case "is_epic":
		return b.IsEpic(c.Slug)
	case "costs_money": // the Python's bool: an unknown story counted as money
		costs, err := b.CostsMoney(c.Slug)
		return costs != BoardCostsNone, err
	case "agent_name":
		return report.AgentNameCut(c.Slug, c.Limit), nil
	}
	t.Fatalf("case %q: no reader %q", c.Name, c.Do)
	return nil, nil
}

func TestBoardRecordingHoldsTheStoryCases(t *testing.T) {
	r := boardLoad(t)
	var names []string
	for _, c := range r.Cases {
		names = append(names, c.Name)
	}
	for _, want := range boardStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("%s has no case %q", boardFile, want)
		}
	}
}

// If a board read drifts from flow_lead_queue.py's, its case stops matching what python3 recorded
// over the same board, and this goes red. Among them, it goes red when fm takes a key from the
// story's body, reads board-state without its @base or the state from under the board, or keeps a
// CR; when CostsMoney reads a deleted epic as money, a deleted story as none, a later costs: line, or
// a block list's comment; when the config read keeps a comment or Stories skips a dot name; when a
// git answer that is not UTF-8 gives anything but Python's UnicodeDecodeError text; and when
// AgentNameCut ignores its limit or cuts a negative one otherwise than Python's [:limit].
func TestBoardAsPythonRecorded(t *testing.T) {
	r := boardLoad(t)
	t.Logf("recorded with python3 %s", r.Recorded.Python)
	root := t.TempDir()
	boardBuild(t, r, root)
	home := filepath.Join(root, r.Board.Home)
	getenv := func(k string) string {
		if k == boardHome {
			return home
		}
		return ""
	}
	boards := map[string]*Board{}
	for name := range r.Board.Projects {
		events := filepath.Join(root, name, ".swarm", "events.tsv")
		boards[name] = NewBoard(store.Files{}, git.Repo{}, events, getenv)
	}
	for _, c := range r.Cases {
		t.Run(c.Name, func(t *testing.T) {
			b, ok := boards[c.Project]
			if !ok {
				t.Fatalf("no project %q", c.Project)
			}
			v, err := boardCall(t, b, c, root)
			got := map[string]any{"value": v}
			if err != nil {
				got = map[string]any{"error": err.Error()}
			}
			var want any
			if err := json.Unmarshal(c.Want, &want); err != nil {
				t.Fatal(err)
			}
			gotJSON, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var gotAny any
			if err := json.Unmarshal(gotJSON, &gotAny); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotAny, want) {
				t.Errorf("Go gave %s, python3 %s", gotJSON, c.Want)
			}
		})
	}
}

// boardCostsProject writes a project whose config is cfg and whose board has one story per slug in
// stories, with that story's front matter, and gives its Board. The project has no git, so a story it
// lacks is one neither the board nor git has.
func boardCostsProject(t *testing.T, cfg string, stories map[string]string) *Board {
	t.Helper()
	root := t.TempDir()
	boardWrite(t, filepath.Join(root, boardConfigFile), []byte(cfg))
	for slug, front := range stories {
		boardWrite(t, filepath.Join(root, boardDirDefault, boardStories, slug+boardSuffix), []byte("---\n"+front+"\n---\n"))
	}
	return NewBoard(store.Files{}, git.Repo{}, filepath.Join(root, ".swarm", "events.tsv"), func(string) string { return "" })
}

// If the Board stops reading merge_costs, reads it from the wrong key, or keeps a config's first line
// for it in place of its last, a case here goes red.
func TestBoardMergeCostsRead(t *testing.T) {
	for _, c := range []struct{ name, cfg, want string }{
		{"on", "merge = agent\nmerge_costs = on\n", "on"},
		{"off", "merge = agent\nmerge_costs = off\n", "off"},
		{"unset", "merge = agent\n", ""},
		{"a later line wins", "merge_costs = on\nmerge = agent\nmerge_costs = off # back off\n", "off"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := boardCostsProject(t, c.cfg, nil).MergeCosts(); got != c.want {
				t.Errorf("MergeCosts() is %q, want %q", got, c.want)
			}
		})
	}
}

// If CostsMoney reads a story it cannot find as money it read, or as none, the waits can no longer
// keep its review's wait under merge_costs = on, and this goes red.
func TestBoardCostsThreeAnswers(t *testing.T) {
	b := boardCostsProject(t, "merge = agent\n", map[string]string{"cheap": "costs: none", "dear": "costs: money"})
	for slug, want := range map[string]BoardCosts{"cheap": BoardCostsNone, "dear": BoardCostsMoney, "gone": BoardCostsUnknown} {
		if got, err := b.CostsMoney(slug); err != nil || got != want {
			t.Errorf("CostsMoney(%s) is %v (%v), want %v", slug, got, err, want)
		}
	}
}
