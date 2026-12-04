package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The variables merged_prs' cache reads, and the clock both sides' keep days cut by.
const (
	cacheVar = "SWARM_GH_CACHE"
	freshVar = "SWARM_GH_FRESH"
	nowVar   = "SWARM_DASH_NOW"
)

// mergedNow pins clock.UTCNow and clock.py's utc_now to 2026-12-04T12:00:00Z, so MergedDays cuts the
// cache at 2026-08-06.
const mergedNow = "1796385600"

// mergedPythonSeconds bounds the python3 run: its cases start a few dozen stub gh processes.
const mergedPythonSeconds = 300

// mergedDriver runs report.py's merged_prs over the cases on stdin (mergedCase's fields) and prints,
// for each call, its result, the exception it raised and its stderr. After each call it copies the
// case's cache folder to <snaps>/<call>, for the Go to compare its own with. argv[1] is bin/lib.
const mergedDriver = `
import contextlib, io, json, os, shutil, sys
sys.path.insert(0, sys.argv[1])
import report
out = []
for case in json.load(sys.stdin):
    os.environ["` + stubDirVar + `"] = case["dir"]
    os.environ["` + cacheVar + `"] = case["cache"]
    calls = []
    for i, call in enumerate(case["calls"]):
        os.environ["` + freshVar + `"] = "1" if call["fresh"] else ""
        err, got, raised = io.StringIO(), None, ""
        with contextlib.redirect_stderr(err):
            try:
                got = report.merged_prs(call["urls"], call["start"], call["end"])
            except Exception as e:
                raised = type(e).__name__
        result = None if got is None else {"prs": [[k, *v] for k, v in got[0].items()],
                                           "oldest": {k: None if v is None else str(v) for k, v in got[1].items()}}
        calls.append({"result": json.dumps(result, sort_keys=True), "raised": raised, "stderr": err.getvalue()})
        snap = os.path.join(case["snaps"], str(i))
        if os.path.isdir(case["cache"]):
            shutil.copytree(case["cache"], snap)
        else:
            os.makedirs(snap)
    out.append(calls)
json.dump(out, sys.stdout)
`

// mergedCall is one merged_prs(urls, start, end), with SWARM_GH_FRESH set when Fresh is.
type mergedCall struct {
	URLs  []string `json:"urls"`
	Start string   `json:"start"`
	End   string   `json:"end"`
	Fresh bool     `json:"fresh"`
}

// mergedCase is a run of merged_prs calls against one scripted gh and one cache folder: answers[n] is
// the script gh's nth call runs, across the calls, and seeds are cache files (by path under the
// folder) written before the first call.
type mergedCase struct {
	name    string
	answers []string
	seeds   map[string]string
	Calls   []mergedCall `json:"calls"`
	Dir     string       `json:"dir"`
	Cache   string       `json:"cache"`
	Snaps   string       `json:"snaps"`
}

// callResult is what the driver prints of one call.
type callResult struct {
	Result string `json:"result"`
	Raised string `json:"raised"`
	Stderr string `json:"stderr"`
}

// The windows the cases list. A day is UTC, as gh's merged: search reads it.
const (
	nov1  = "2026-11-01"
	nov20 = "2026-11-20"
	nov25 = "2026-11-25"
)

// answer writes a stub gh's stdout into a file under dir and gives the script that prints it.
func answer(t *testing.T, dir, stdout string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, "answer-*.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(stdout); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return "cat '" + f.Name() + "'"
}

// prJSON is one PR as gh pr list --json url,mergedAt,title,body,files gives it; mergedAt is JSON.
func prJSON(repo string, n int, mergedAt, title string, paths ...string) string {
	files := make([]string, len(paths))
	for i, p := range paths {
		files[i] = fmt.Sprintf(`{"path": %q, "additions": 1}`, p)
	}
	return fmt.Sprintf(`{"url": "https://github.com/%s/pull/%d", "mergedAt": %s, "title": %q, "body": "b%d", "files": [%s]}`,
		repo, n, mergedAt, title, n, strings.Join(files, ", "))
}

// list is a JSON list of PRs.
func list(prs ...string) string { return "[" + strings.Join(prs, ", ") + "]" }

// fullList is GHLimit PRs of repo, #1 to #GHLimit, mergedAt as at(n) gives it (JSON).
func fullList(repo string, at func(n int) string) string {
	prs := make([]string, GHLimit)
	for i := range prs {
		prs[i] = prJSON(repo, i+1, at(i+1), fmt.Sprintf("PR %d", i+1), "f")
	}
	return list(prs...)
}

// quoted is s as a JSON string.
func quoted(s string) string { return `"` + s + `"` }

// mergedCases are the cases, each with its stub's answers written under dir.
func mergedCases(t *testing.T, dir string) []*mergedCase {
	or1 := []string{"https://github.com/O/R/pull/1", "https://github.com/a/b/pull/9", "not a url", "o/r#3"}
	// The 1000 PRs of a cut list: #1 merged 2026-11-10 00:00:00.25 UTC, given at +05:00, the oldest;
	// the rest 12:00 UTC on the 10th to 19th; #2 with a mergedAt that does not parse.
	cut := fullList("o/r", func(n int) string {
		switch n {
		case 1:
			return quoted("2026-11-10T05:00:00.250+05:00")
		case 2:
			return quoted("no time")
		}
		return quoted(fmt.Sprintf("2026-11-%dT12:00:00Z", 10+n%10))
	})
	unread := func(repo string) string { return fullList(repo, func(int) string { return "null" }) }
	return []*mergedCase{
		{name: "cold, warm, a window before the cache's start, and --no-cache",
			answers: []string{
				answer(t, dir, list(
					prJSON("O/R", 1, quoted("2026-11-05T10:00:00Z"), "Fix #2", "b", "a", "a"),
					// gh could not read #7's mergedAt: it is kept, with no day
					`{"url": "https://github.com/O/R/pull/7/files", "mergedAt": null, "title": null, "body": "x", "files": [{}]}`,
					prJSON("O/R", 20, quoted("2020-03-01T00:00:00Z"), "merged in 2020"),
					prJSON("o/r", 4, quoted("2026-11-15T23:30:00-05:00"), "late in the day", "z"),
					prJSON("O/R", 1, quoted("2026-11-05T10:00:00Z"), "Fix #2, listed twice", "c"),
					`{"url": "https://github.com/O/R/pull/8", "mergedAt": "", "files": null}`)),
				answer(t, dir, list()),
				answer(t, dir, list(prJSON("O/R", 10, quoted("2026-11-24T08:00:00Z"), "new"), prJSON("O/R", 4, quoted("2026-11-15T23:30:00-05:00"), "late"))),
				answer(t, dir, list(prJSON("a/b", 9, quoted("2026-11-21T01:00:00+01:00"), "a/b's"))),
				answer(t, dir, list(prJSON("O/R", 20, quoted("2020-03-01T00:00:00Z"), "merged in 2020"))),
				answer(t, dir, list()),
				answer(t, dir, list(prJSON("O/R", 11, quoted("2026-11-23T00:00:00Z"), "fresh"))),
			},
			Calls: []mergedCall{
				{URLs: or1, Start: nov1, End: nov20},
				{URLs: or1, Start: nov1, End: nov25},
				{URLs: or1, Start: "2020-01-01", End: nov25},
				{URLs: or1, Start: nov1, End: nov25, Fresh: true},
			}},
		{name: "a list GHLimit long leaves a hole, searched again next time",
			answers: []string{
				answer(t, dir, cut),
				answer(t, dir, list(prJSON("o/r", 2000, quoted("2026-11-03T00:00:00Z"), "in the hole"))),
				answer(t, dir, list()),
			},
			Calls: []mergedCall{
				{URLs: []string{"https://github.com/o/r/pull/1"}, Start: nov1, End: nov20},
				{URLs: []string{"https://github.com/o/r/pull/1"}, Start: nov1, End: nov25},
				{URLs: []string{"https://github.com/o/r/pull/1"}, Start: nov1, End: nov25},
			}},
		{name: "a list GHLimit long with no mergedAt, by two spellings of one repo",
			answers: []string{answer(t, dir, unread("Q/R")), answer(t, dir, unread("q/r")), answer(t, dir, list())},
			Calls: []mergedCall{
				{URLs: []string{"https://github.com/q/r/pull/2", "https://github.com/Q/R/pull/1"}, Start: nov1, End: nov20},
			}},
		{name: "a hole searched twice in one run raises",
			answers: []string{answer(t, dir, unread("o/r")), answer(t, dir, list())},
			Calls: []mergedCall{
				{URLs: []string{"https://github.com/o/r/pull/1"}, Start: nov1, End: nov20},
				{URLs: []string{"https://github.com/o/r/pull/1"}, Start: nov1, End: nov20},
			}},
		{name: "gh fails on the second repo, and after a hole's search",
			seeds: map[string]string{"c--d/merged.json": `{"from": "2026-11-01", "next": "2026-11-10", "items": {}, "hole": ["2026-11-01", "2026-11-05"]}`},
			answers: []string{
				answer(t, dir, list(prJSON("a/b", 1, quoted("2026-11-02T00:00:00Z"), "kept"))),
				`printf 'HTTP 502: Bad Gateway\n' >&2; exit 1`,
				answer(t, dir, list(prJSON("c/d", 5, quoted("2026-11-04T00:00:00Z"), "in the hole"))),
				`exit 1`,
			},
			Calls: []mergedCall{
				{URLs: []string{"https://github.com/a/b/pull/1", "https://github.com/b/b/pull/1"}, Start: nov1, End: nov20},
				{URLs: []string{"https://github.com/c/d/pull/1"}, Start: nov1, End: nov20},
			}},
		{name: "a cache that is not a listing, and one whose next is no day",
			seeds: map[string]string{
				"e--f/merged.json": `{"from": "2026-11-01", "next": "2026-11-10", "items": {"e/f#1": [1, 2, 3]}}`,
				"g--h/merged.json": `{"from": "2026-11-01", "next": "2026-02-30", "items": {}}`,
			},
			answers: []string{answer(t, dir, list(prJSON("e/f", 2, quoted("2026-11-02T00:00:00Z"), "rebuilt")))},
			Calls: []mergedCall{
				{URLs: []string{"https://github.com/e/f/pull/1"}, Start: nov1, End: nov20},
				{URLs: []string{"https://github.com/g/h/pull/1"}, Start: nov1, End: nov20},
			}},
	}
}

// runMergedDriver runs mergedDriver over cases under python3 -I, with path as PATH.
func runMergedDriver(t *testing.T, cases []*mergedCase, path string) [][]callResult {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), mergedPythonSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", mergedDriver, lib)
	cmd.Env = append(os.Environ(), "PATH="+path, nowVar+"="+mergedNow)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 -I over report.py's merged_prs: %v\n%s", err, stderr.String())
	}
	var got [][]callResult
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("python3's output is not the results: %v\n%s", err, out)
	}
	return got
}

// seed writes c's seeds under root.
func seed(t *testing.T, c *mergedCase, root string) {
	t.Helper()
	for rel, body := range c.seeds {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// cacheTree is every file under root, by its path under root, and its bytes.
func cacheTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && os.IsNotExist(err) {
				return filepath.SkipAll
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// goResult is a MergedPRs answer as the driver prints merged_prs': {"oldest": ..., "prs": ...} with
// its keys sorted, or null when gh failed or it raised.
func goResult(t *testing.T, m Merged, ok bool, err error) callResult {
	t.Helper()
	notes := ""
	for _, n := range m.Notes {
		notes += n + "\n"
	}
	raised := ""
	if err != nil {
		raised = err.Error()
	}
	if !ok || err != nil {
		return callResult{Result: "null", Raised: raised, Stderr: notes}
	}
	prs := make([]any, len(m.PRs))
	for i, pr := range m.PRs {
		files := make([]any, len(pr.Files))
		for j, f := range pr.Files {
			files[j] = f
		}
		prs[i] = []any{pr.Key, pr.MergedAt, pr.Text, files}
	}
	oldest := pyjson.Object{}
	for k, c := range m.Oldest {
		var v any
		if c.Known {
			v = pyDatetime(c.At)
		}
		oldest = append(oldest, pyjson.Member{Key: k, Value: v})
	}
	sortMembers(oldest)
	return callResult{Result: dumps(t, pyjson.Object{{Key: "oldest", Value: oldest}, {Key: "prs", Value: prs}}), Stderr: notes}
}

// sortMembers sorts o's keys as json.dumps(sort_keys=True) does: by code point, which for UTF-8 is
// byte order.
func sortMembers(o pyjson.Object) {
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && o[j].Key < o[j-1].Key; j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
}

// If MergedPRs drifted from report.py's merged_prs, or merged_prs from it, a row here would differ:
// for example MergedPRs not searching a hole again, not keeping a hole after a list GHLimit long,
// dropping a PR whose mergedAt is no date, or searching from next rather than the day before, or
// merged_prs alone doing one of those. Each case runs against its own copy of one scripted gh and its
// own cache folder, once for report.py and once for the Go; each call's result, its stderr and
// whether it raised must match, and so must the gh calls the stub logged and every cache file, byte
// for byte, after each call.
func TestMergedPRsMatchesPython(t *testing.T) {
	path := ghStubPath(t)
	cases := mergedCases(t, t.TempDir())
	py := make([]*mergedCase, len(cases))
	for i, c := range cases {
		pc := *c
		pc.Dir, pc.Cache, pc.Snaps = caseDir(t, c.answers), filepath.Join(t.TempDir(), "cache"), t.TempDir()
		seed(t, &pc, pc.Cache)
		py[i] = &pc
		c.Dir, c.Cache = caseDir(t, c.answers), filepath.Join(t.TempDir(), "cache")
		seed(t, c, c.Cache)
	}
	got := runMergedDriver(t, py, path)

	t.Setenv("PATH", path)
	t.Setenv(nowVar, mergedNow)
	g := &GH{Host: gh.Host{}}
	cache := ghcache.Cache{Store: store.Files{}}
	for i, c := range cases {
		t.Setenv(stubDirVar, c.Dir)
		t.Setenv(cacheVar, c.Cache)
		for j, call := range c.Calls {
			fresh := ""
			if call.Fresh {
				fresh = "1"
			}
			t.Setenv(freshVar, fresh)
			m, ok, err := g.MergedPRs(cache, call.URLs, Window{Start: call.Start, End: call.End})
			want, have := got[i][j], goResult(t, m, ok, err)
			if want.Result != have.Result || want.Stderr != have.Stderr || (want.Raised == "") != (have.Raised == "") {
				t.Errorf("%s, call %d: python3 gives\n%+v\nand the Go\n%+v", c.name, j+1, want, have)
			}
			pyTree, goTree := cacheTree(t, filepath.Join(py[i].Snaps, fmt.Sprint(j))), cacheTree(t, c.Cache)
			for rel, body := range pyTree {
				if goTree[rel] != body {
					t.Errorf("%s, call %d: %s is\n%.400q\nfrom python3 and\n%.400q\nfrom the Go", c.name, j+1, rel, body, goTree[rel])
				}
			}
			for rel := range goTree {
				if _, ok := pyTree[rel]; !ok {
					t.Errorf("%s, call %d: the Go wrote %s, which python3 did not", c.name, j+1, rel)
				}
			}
		}
		if pyCalls, goCalls := callsLog(t, py[i].Dir), callsLog(t, c.Dir); pyCalls != goCalls {
			t.Errorf("%s: merged_prs called gh\n%s\nand the Go\n%s", c.name, pyCalls, goCalls)
		}
	}
}
