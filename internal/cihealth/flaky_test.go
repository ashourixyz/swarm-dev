package cihealth

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flakyFile holds the cases, each with what flow_ci_health.py's flaky_tests gave on each pass,
// recorded once by python3 (the version it names) over the same scripted gh and window_runs, and a
// real git repo with the case's origin.
// Since the recording, each commits record a run writes keeps its committer date too, and its
// records were given it by hand: "committer": {"date": null}, as no scripted answer has one.
const flakyFile = "testdata/flaky.json"

// flakyGitBound is how long the test's own git setup calls may run.
const flakyGitBound = 30 * time.Second

// flakyCase is one case: the window's PRs, --epic's slug ("" for none), the project's origin ("" for
// none), FLAKY_SPENT before each pass, each repo's scripted window, gh's scripted answers, and what
// each pass gave. Each pass is a new State, as a new flow run is, over the same cache and the answers
// the passes before it left.
type flakyCase struct {
	Name    string                 `json:"name"`
	URLs    []string               `json:"urls"`
	Epic    string                 `json:"epic"`
	Origin  string                 `json:"origin"`
	Spent   int                    `json:"spent"`
	Windows map[string]flakyWindow `json:"windows"`
	Answers []readsAnswer          `json:"answers"`
	Want    []flakyWant            `json:"want"`
}

// flakyWindow is one repo's scripted window_runs: the lines it adds, the capped gh calls it makes
// first, then its runs and whether they are all of them, or None.
type flakyWindow struct {
	Runs  json.RawMessage `json:"runs"`
	Whole bool            `json:"whole"`
	Calls int             `json:"calls"`
	Lines []string        `json:"lines"`
	None  bool            `json:"none"`
}

// flakyWant is what one pass gave: the rows and lines, or what it raised; each window listed, as
// [repo, created]; the gh calls in order with the seconds each was given; the cache's files after;
// ERROR, LIMIT and FLAKY_SPENT.
type flakyWant struct {
	Rows   [][]string        `json:"rows"`
	Lines  []string          `json:"lines"`
	Raise  *string           `json:"raise"`
	Listed [][]string        `json:"listed"`
	Calls  []readsCall       `json:"calls"`
	Tree   map[string]string `json:"tree"`
	Error  string            `json:"error"`
	Limit  string            `json:"limit"`
	Spent  int               `json:"spent"`
}

// If the flaky files drift from flow_ci_health.py's, a pass's rows, lines, windows listed, gh calls,
// cache files, ERROR, LIMIT or the cap's count stops matching what python3 recorded, and this goes
// red. Among them, it goes red when:
//   - a FAIL or TIMEOUT line counts that a test's output indents or quotes, or one does not count
//     whose time has a BOM before it;
//   - a log is cached whole, cached when gh could not read it, or read again once cached;
//   - Origin keeps the repo's case, takes an origin off github.com, or misses the ssh, git@ or https
//     form with .git;
//   - FlakyTests reads past the cap or the spent limit, or its stop line miscounts what is unread;
//   - FlakyTests reads a run's attempts again that health read in full;
//   - with --epic, a window is listed, or a PR gh could not read still lets the "none" line out;
//   - the rows are not worst first, by runs and then by the latest run.
func TestFlakyAsPythonRecorded(t *testing.T) {
	raw, err := os.ReadFile(flakyFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Python string      `json:"python"`
		Cases  []flakyCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s holds no cases", flakyFile)
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) { flakyRunCase(t, c) })
	}
}

func flakyRunCase(t *testing.T, c flakyCase) {
	root := t.TempDir()
	cache, project := filepath.Join(root, "cache"), filepath.Join(root, "project")
	if err := os.Mkdir(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARM_GH_CACHE", cache)
	t.Setenv("SWARM_GH_FRESH", "")
	repo := git.Repo{}
	flakyGit(t, repo, root, "init", "-q", project)
	if c.Origin != "" {
		flakyGit(t, repo, project, "remote", "add", "origin", c.Origin)
	}
	if len(c.Want) == 0 {
		t.Fatal("the case has no recorded pass")
	}
	host := &readsHost{answers: slices.Clone(c.Answers)}
	for pass, want := range c.Want {
		mark := len(host.calls)
		st := NewState(&report.GH{Host: host, Store: store.Files{}}, store.Files{})
		st.spent = c.Spent
		var listed [][]string
		in := FlakyInput{URLs: c.URLs, Created: ">=2026-11-01", Epic: c.Epic != "", Repo: repo, Project: project,
			Window: flakyScriptedWindow(t, st, c.Windows, &listed)}
		rows, lines, err := st.FlakyTests(in)
		switch {
		case want.Raise != nil:
			if err == nil || err.Error() != *want.Raise {
				t.Errorf("pass %d: error %v, want %q", pass+1, err, *want.Raise)
			}
		case err != nil:
			t.Errorf("pass %d: %v", pass+1, err)
		default:
			if !slices.EqualFunc(rows, want.Rows, slices.Equal) {
				t.Errorf("pass %d: rows\n%q\nwant\n%q", pass+1, rows, want.Rows)
			}
			if !slices.Equal(lines, want.Lines) {
				t.Errorf("pass %d: lines\n%q\nwant\n%q", pass+1, lines, want.Lines)
			}
		}
		if !slices.EqualFunc(listed, want.Listed, slices.Equal) {
			t.Errorf("pass %d: windows listed %q, want %q", pass+1, listed, want.Listed)
		}
		if got := host.calls[mark:]; !slices.EqualFunc(got, want.Calls, readsSameCall) {
			t.Errorf("pass %d: gh calls\n%v\nwant\n%v", pass+1, got, want.Calls)
		}
		if got := readsTree(t, cache); !maps.Equal(got, want.Tree) {
			t.Errorf("pass %d: cache files\n%q\nwant\n%q", pass+1, got, want.Tree)
		}
		if st.GH.Error != want.Error || st.GH.Limit != want.Limit || st.spent != want.Spent {
			t.Errorf("pass %d: ERROR %q, LIMIT %q, FLAKY_SPENT %d; want %q, %q, %d", pass+1,
				st.GH.Error, st.GH.Limit, st.spent, want.Error, want.Limit, want.Spent)
		}
	}
}

// flakyScriptedWindow is the recorder's window_runs: it logs each repo it is asked for into listed,
// adds the repo's lines, makes its capped calls, then gives its runs, freshly decoded. A repo with no
// script gives no runs, all of them.
func flakyScriptedWindow(t *testing.T, st *State, windows map[string]flakyWindow, listed *[][]string) WindowFunc {
	return func(repo, created string, lines *[]string) ([]pyjson.Object, bool, error) {
		*listed = append(*listed, []string{repo, created})
		w, ok := windows[repo]
		if !ok {
			return []pyjson.Object{}, true, nil
		}
		*lines = append(*lines, w.Lines...)
		for range w.Calls {
			if _, err := st.CappedGh("api", "repos/"+repo+"/actions/runs?window"); err != nil {
				return nil, false, err
			}
		}
		if w.None {
			return nil, false, nil
		}
		return readsObjects(t, w.Runs), w.Whole, nil
	}
}

// flakyGit runs git in dir for the case's setup, failing the test on any error.
func flakyGit(t *testing.T, repo iface.Repo, dir string, args ...string) {
	t.Helper()
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: flakyGitBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
}
