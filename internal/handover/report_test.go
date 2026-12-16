package handover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reportFile holds what handover_report (bin/lib/handover.sh) did over each case, recorded once by a
// script that built each tree from its steps (slugsBuild's), put git, gh and herdr stubs on PATH that
// logged each call (git's with its GIT_INDEX_FILE and GIT_LITERAL_PATHSPECS, "-" when unset) and ran
// `bash bin/swarm.sh handover <args>` with SWARM_PROJECT at the tree's proj, TMPDIR at its tmp (or
// the case's tmpdir) and SWARM_DASH_NOW pinned to when. The git stub failed the nth call holding a
// case's fail_git words; gh printed prs (or gh_out) or failed, as herdr printed agents or failed. Only
// git calls under the tree's root are kept: swarm.sh's own run in its checkout. The PR that added it
// shows the script and its run. Paths under the root read <root>, the temp folder <tmp>, and every
// string is latin-1 text. This test starts no bash, so it outlives handover.sh.
const reportFile = "testdata/report/cases.json"

// reportTestBound is the bound the test hands Report: not HANDOVER_WAIT's 60 s, so a call that takes
// another bound than the one given is told apart from it.
const reportTestBound = 59 * time.Second

// reportMainCheckoutBound is retro.MainCheckout's bound for its two git calls.
const reportMainCheckoutBound = 30 * time.Second

// reportTemp is the temp folder's path once the root is <root>, as the recording wrote it.
var reportTemp = regexp.MustCompile(`<root>/tmp/handover\.[A-Za-z0-9]+`)

// reportOutState is what the out folder was after the run: missing, a file, or a folder with its mode
// and what it held, as mainTree reads it.
type reportOutState struct {
	Kind  string            `json:"kind"`
	Mode  fs.FileMode       `json:"mode"`
	Files map[string]string `json:"files"`
	Dirs  []string          `json:"dirs"`
}

// reportCase is one run: the tree, the arguments, the frame's board and board paths, HERDR_ENV, what
// gh, herdr and git did, TMPDIR under the root, the out folder to look at, and what bash did.
type reportCase struct {
	Name       string      `json:"name"`
	Steps      []slugsStep `json:"steps"`
	Args       []string    `json:"args"`
	Board      string      `json:"board"`
	BoardPaths []string    `json:"board_paths"`
	HerdrEnv   string      `json:"herdr_env"`
	Gh         string      `json:"gh"`
	GhOut      *string     `json:"gh_out"`
	Herdr      string      `json:"herdr"`
	FailGit    string      `json:"fail_git"`
	Tmpdir     string      `json:"tmpdir"`
	Out        string      `json:"out"`
	Want       struct {
		Stdout string          `json:"stdout"`
		Stderr string          `json:"stderr"`
		Exit   int             `json:"exit"`
		Calls  [][]string      `json:"calls"`
		Out    *reportOutState `json:"out"`
	} `json:"want"`
}

// reportRecord is reportFile's shape.
type reportRecord struct {
	RecordedWith string            `json:"recorded_with"`
	When         string            `json:"when"`
	GitEnv       map[string]string `json:"git_env"`
	PRs          string            `json:"prs"`
	Agents       string            `json:"agents"`
	Cases        []reportCase      `json:"cases"`
}

// loadReport reads reportFile, failing on a key the shape does not name, an empty table, or a case
// whose exit and output disagree, any of which would let a case pass unchecked.
func loadReport(t *testing.T) reportRecord {
	t.Helper()
	data, err := os.ReadFile(reportFile)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r reportRecord
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: %v", reportFile, err)
	}
	if r.When == "" || len(r.GitEnv) == 0 || len(r.Cases) == 0 {
		t.Fatalf("%s has an empty table", reportFile)
	}
	for _, c := range r.Cases {
		if (c.Want.Exit == 0) != (c.Want.Stdout != "") || (c.Out != "") != (c.Want.Out != nil) {
			t.Fatalf("%s: case %q needs stdout exactly when it exits 0, and an out state exactly when it names one", reportFile, c.Name)
		}
	}
	return r
}

// reportLog is the calls the doubles saw, in order, each as the recording's stubs logged it.
type reportLog struct {
	t     *testing.T
	calls [][]string
}

// reportRepo is the git adapter, logging each call and failing the nth one that holds fail's words,
// as the recording's git stub did. It fails the test on a bound that is not the case's: the bound
// Report is given, retro.MainCheckout's for its two calls, or GitSeconds for KnownSlugs' git log.
type reportRepo struct {
	git.Repo
	log          *reportLog
	fail         string
	matched      int
	mainCheckout int
}

func (g *reportRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	env := map[string]string{"GIT_INDEX_FILE": "-", "GIT_LITERAL_PATHSPECS": "-"}
	for _, kv := range call.Env {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	g.log.calls = append(g.log.calls, append([]string{"git", env["GIT_INDEX_FILE"], env["GIT_LITERAL_PATHSPECS"], "-C", call.Dir}, call.Args...))
	switch {
	case call.Bound == reportTestBound:
	case call.Args[0] == "rev-parse" && call.Bound == reportMainCheckoutBound && g.mainCheckout < 2:
		g.mainCheckout++
	case call.Args[0] == "log" && call.Bound == GitSeconds*time.Second:
	default:
		g.log.t.Errorf("git %q bound %v, want %v", call.Args, call.Bound, reportTestBound)
	}
	if n, words, ok := strings.Cut(g.fail, " "); ok && strings.Contains(" "+strings.Join(call.Args, " ")+" ", " "+words+" ") {
		g.matched++
		if strconv.Itoa(g.matched) == n {
			return iface.GitResult{Code: 1}, nil
		}
	}
	return g.Repo.Run(call)
}

// reportHost is gh: it prints out, or fails as the recording's stub did. It fails the test on a run
// with no deadline, or one past the bound.
type reportHost struct {
	log  *reportLog
	fail bool
	out  string
}

func (h reportHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.log.calls = append(h.log.calls, append([]string{"gh"}, args...))
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > reportTestBound {
		h.log.t.Errorf("gh %q ran with deadline %v (set %v), want one within %v", args, dl, ok, reportTestBound)
	}
	if h.fail {
		return iface.GhResult{Stderr: []byte("gh: down\n"), Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(h.out + "\n")}
}

// reportHerdr is herdr: its agent list prints out, or fails.
type reportHerdr struct {
	iface.AgentRunner
	log  *reportLog
	fail bool
	out  string
}

func (h reportHerdr) Agents(bound time.Duration) ([]byte, error) {
	h.log.calls = append(h.log.calls, []string{"herdr", "agent", "list"})
	if bound != reportTestBound {
		h.log.t.Errorf("herdr agent list bound %v, want %v", bound, reportTestBound)
	}
	if h.fail {
		return nil, errors.New("exit status 1")
	}
	return []byte(h.out + "\n"), nil
}

// reportNorm is s with root as <root> and the temp folder as <tmp>, as the recording wrote them.
func reportNorm(s, root string) string {
	return reportTemp.ReplaceAllString(strings.ReplaceAll(s, root, rootMark), "<tmp>")
}

// reportState is the out folder at path as the recording read it.
func reportState(t *testing.T, path, root string) *reportOutState {
	t.Helper()
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &reportOutState{Kind: "missing"}
	case err != nil:
		t.Fatal(err)
	case !info.IsDir():
		return &reportOutState{Kind: "file"}
	}
	files, dirs := mainTree(t, path, root)
	return &reportOutState{Kind: "dir", Mode: info.Mode().Perm(), Files: files, Dirs: dirs}
}

// reportTools is a line mkdir or mktemp printed on a folder it could not make, in the os's own words
// (mktemp's names its random folder): Report prints none, as the line it stops with says it all.
var reportTools = regexp.MustCompile(`(?m)^(mkdir|mktemp): .*\n`)

// TestReport builds each tree and runs Report over it, comparing what it printed (git's stderr where
// bash let it through, then the error as die gave it), its exit, each git, gh and herdr call, and the
// out folder, with what bash did. If a refusal text or its order moves, the out folder is kept on a
// refusal when Report made it or removed when it did not, its mode is not 0700, the patch leaves out
// an untracked or a deleted board file or takes a file that is not the board's, the board paths are
// used for a board in a repo of its own, a git flag or GIT_INDEX_FILE changes, gh or herdr is asked
// otherwise, or a failure's text in snapshot.md changes, a case goes red.
func TestReport(t *testing.T) {
	r := loadReport(t)
	for k, v := range r.GitEnv {
		t.Setenv(k, v)
	}
	for _, c := range r.Cases {
		t.Run(c.Name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CEILING_DIRECTORIES", root)
			slugsBuild(t, root, c.Steps)
			if c.Tmpdir == "" {
				c.Tmpdir = "tmp"
				if err := os.Mkdir(filepath.Join(root, c.Tmpdir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("TMPDIR", filepath.Join(root, c.Tmpdir))
			args := make([]string, len(c.Args))
			for i, a := range c.Args {
				args[i] = strings.ReplaceAll(a, rootMark, root)
			}
			ghOut := r.PRs
			if c.GhOut != nil {
				ghOut = *c.GhOut
			}
			log := &reportLog{t: t}
			var stderr bytes.Buffer
			line, err := Report(ReportDeps{Repo: &reportRepo{log: log, fail: c.FailGit}, Store: store.Files{},
				Host: reportHost{log: log, fail: c.Gh == "fail", out: ghOut}, Agents: reportHerdr{log: log, fail: c.Herdr == "fail", out: r.Agents},
				Stderr: &stderr, Board: filepath.Join(root, c.Board), Project: filepath.Join(root, "proj"), BoardPaths: c.BoardPaths,
				HerdrEnv: c.HerdrEnv, Bound: reportTestBound, When: r.When}, args)
			stdout, exit := line+"\n", 0
			if err != nil {
				stdout, exit = "", 1
				if copyErr, ok := errors.AsType[*ReportCopyError](err); ok {
					fmt.Fprintf(&stderr, "swarm: _handover: %s\n", copyErr.Err)
				}
				fmt.Fprintf(&stderr, "swarm: %s\n", err)
			}
			if got := reportNorm(stdout, root); got != c.Want.Stdout || exit != c.Want.Exit {
				t.Errorf("Report printed %q and exited %d, bash printed %q and exited %d", got, exit, c.Want.Stdout, c.Want.Exit)
			}
			if got, want := reportNorm(stderr.String(), root), reportTools.ReplaceAllString(c.Want.Stderr, ""); got != want {
				t.Errorf("Report's stderr\n%s\nbash's\n%s", got, want)
			}
			for _, call := range log.calls {
				for i := range call {
					call[i] = reportNorm(call[i], root)
				}
			}
			if !slices.EqualFunc(log.calls, c.Want.Calls, slices.Equal) {
				t.Errorf("Report's calls\n%q\nbash's\n%q", log.calls, c.Want.Calls)
			}
			if c.Out == "" {
				return
			}
			got, want := reportState(t, filepath.Join(root, c.Out), root), c.Want.Out
			if got.Kind != want.Kind || got.Mode != want.Mode || !maps.Equal(got.Files, want.Files) || !slices.Equal(got.Dirs, want.Dirs) {
				t.Errorf("Report left %s\n%+v\nbash left\n%+v", c.Out, *got, *want)
			}
		})
	}
}
