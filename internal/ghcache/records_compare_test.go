package ghcache

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// recordsScript runs gh_cache.py's record helpers over the cases on stdin, with the cache under
// argv[2] and gh a function that answers from each case's table, and prints one line an op: the
// case, the op, what it gave and the gh calls it made. runs is flow_ci_health's head_runs cache.
const recordsScript = `import json, os, sys
sys.path.insert(0, sys.argv[1])
import gh_cache
root = sys.argv[2]
for case in json.load(sys.stdin):
    os.environ["SWARM_GH_CACHE"] = "" if case["nocache"] else root
    os.environ.pop("SWARM_GH_FRESH", None)
    for rel, body in case["files"] or []:
        p = os.path.join(root, rel)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        if rel.endswith("/"):
            continue
        with open(p, "wb") as f:
            f.write(bytes.fromhex(body))
    table, calls, prs, pages = dict(case["gh"] or []), [], {}, {}
    def gh(*args):
        calls.append(" ".join(args))
        answer = table.get(" ".join(args))
        return None if answer is None else json.loads(answer)
    for op, *a in case["ops"]:
        calls.clear()
        r = ""
        try:
            if op == "answer":
                table[a[0]] = a[1] if len(a) > 1 else None
            elif op == "fresh":
                os.environ["SWARM_GH_FRESH"] = a[0]
            elif op == "pull":
                prs[a[1]] = gh_cache.pull(a[0], a[1], gh)
                r = json.dumps(prs[a[1]])
            elif op == "commits":
                pr = json.loads(a[2]) if len(a) > 2 else prs.get(a[1])
                pages[a[1]] = gh_cache.commits(a[0], a[1], pr, gh)
                r = json.dumps(pages[a[1]])
            elif op == "runs":
                repo, n, branch = a
                pr, got = prs.get(n), pages.get(n)
                shas = [c.get("sha") for page in got if isinstance(page, list) for c in page if isinstance(c, dict)] if isinstance(got, list) else []
                mine = lambda runs: [r for r in runs if isinstance(r, dict) and r.get("headSha") in shas]
                runs = gh_cache.cached(repo, f"runs/{gh_cache.as_of(n, pr)}", lambda: gh("run", "list", "-R", repo, "--branch", branch),
                                       lambda runs: gh_cache.closed(pr) and isinstance(runs, list) and mine(runs) != [] and all(r.get("status") == "completed" for r in mine(runs)),
                                       mine)
                gh_cache.forget(repo, "runs", n, pr)
                r = json.dumps(runs)
            elif op == "forget":
                gh_cache.forget(a[0], a[1], a[2], json.loads(a[3]))
            elif op == "as_of":
                r = gh_cache.as_of(a[0], json.loads(a[1]))
            elif op == "files":
                base = os.path.join(root, a[0])
                r = " ".join(sorted(os.path.relpath(os.path.join(d, f), base) for d, _, fs in os.walk(base) for f in fs if f.endswith(".json")))
            else:
                sys.exit("unknown op " + op)
        except AttributeError:
            r = "error"
        print(case["name"], op, r, "|", "; ".join(calls))
`

// recordsCase is one run of ops over the cache with gh answering from GH (its arguments joined by
// spaces, its JSON; a missing or null answer is a gh that failed). A file whose path ends in / is a
// folder.
type recordsCase struct {
	Name    string      `json:"name"`
	NoCache bool        `json:"nocache"`
	Files   [][2]string `json:"files"`
	GH      [][]any     `json:"gh"`
	Ops     [][]string  `json:"ops"`
}

// The times the cases' PRs move through.
const (
	t1 = "2026-11-01T10:00:00Z"
	t2 = "2026-11-02T10:00:00Z"
	t3 = "2026-11-03T10:00:00Z"
)

// pullJSON is gh's answer for a PR, with members pull drops.
func pullJSON(state, mergedAt, updated, branch string) string {
	return `{"url": "u", "state": "` + state + `", "title": "t", "merged_at": ` + mergedAt + `, "updated_at": "` + updated +
		`", "head": {"ref": "` + branch + `", "sha": "s"}, "base": {"ref": "main", "repo": {}}, "user": {"login": "x"}}`
}

// commitsJSON is gh's slurped pages of one commit, with members commits drops.
func commitsJSON(sha string) string {
	return `[[{"sha": "` + sha + `", "url": "u", "commit": {"message": "m ` + sha + `\nbody", "author": {"name": "x"}, "committer": {"name": "y", "date": "2026-11-02T15:00:00Z"}}, "parents": []}]]`
}

// runsJSON is gh run list's answer: one run on sha with status.
func runsJSON(sha, status string) string {
	return `[{"databaseId": 1, "headSha": "` + sha + `", "status": "` + status + `", "conclusion": "success"}, {"headSha": "other", "status": "queued"}]`
}

func pullArgs(n string) string { return "api repos/o/r/pulls/" + n }
func commitsArgs(n string) string {
	return "api --paginate --slurp repos/o/r/pulls/" + n + "/commits?per_page=100"
}
func runsArgs(branch string) string {
	return "run list -R o/r --branch " + branch
}

// story is gh's three answers for PR n on branch, and the ops that read them as flow does.
func story(n, state, mergedAt, updated, branch, sha, runStatus string) ([][]any, [][]string) {
	return [][]any{
		{pullArgs(n), pullJSON(state, mergedAt, updated, branch)},
		{commitsArgs(n), commitsJSON(sha)},
		{runsArgs(branch), runsJSON(sha, runStatus)},
	}, [][]string{
		op("pull", "o/r", n), op("commits", "o/r", n), op("runs", "o/r", n, branch),
	}
}

// storyCase is tests/gh_cache_test.sh's PRs, read twice: 1 merged, 2 open, 3 merged with its run
// still running until it is done, 4 closed without a merge, and 5 merged with no runs listed.
func storyCase() recordsCase {
	cc := recordsCase{Name: "gh-cache-test-prs"}
	var reads [][]string
	for _, s := range [][]string{
		{"1", "closed", `"` + t1 + `"`, t1, "story/a", "a1", "completed"},
		{"2", "open", "null", t1, "story/b", "b1", "completed"},
		{"3", "closed", `"` + t2 + `"`, t2, "story/c", "c1", "in_progress"},
		{"4", "closed", "null", t2, "story/d", "d1", "completed"},
		{"5", "closed", `"` + t2 + `"`, t2, "story/e", "e1", ""},
	} {
		gh, ops := story(s[0], s[1], s[2], s[3], s[4], s[5], s[6])
		cc.GH = append(cc.GH, gh...)
		reads = append(reads, ops...)
	}
	cc.GH[len(cc.GH)-1][1] = "[]" // gh lists no runs for PR 5
	_, read3 := story("3", "", "", "", "story/c", "", "")
	cc.Ops = append(append(append(cc.Ops, reads...), op("files", "o--r")), reads...)
	cc.Ops = append(cc.Ops, op("answer", runsArgs("story/c"), runsJSON("c1", "completed"))) // its done file
	cc.Ops = append(append(append(cc.Ops, read3...), read3...), op("files", "o--r"))
	return cc
}

// reopenedCase: closed PR 4's records go once it is reopened, and come back under its new
// updated_at once it closes again; merged PR 6 read again under a fresh run drops its old ones.
func reopenedCase() recordsCase {
	gh4, read4 := story("4", "closed", "null", t1, "story/d", "d1", "completed")
	gh6, read6 := story("6", "closed", `"`+t1+`"`, t1, "story/f", "f1", "completed")
	cc := recordsCase{Name: "reopened", GH: append(gh4, gh6...)}
	cc.Ops = append(append(cc.Ops, read4...), op("files", "o--r"), op("answer", pullArgs("4"), pullJSON("open", "null", t2, "story/d")))
	cc.Ops = append(append(cc.Ops, read4...), op("files", "o--r"), op("answer", pullArgs("4"), pullJSON("closed", "null", t3, "story/d")))
	cc.Ops = append(append(append(cc.Ops, read4...), read4...), op("files", "o--r"))
	cc.Ops = append(append(cc.Ops, read6...), op("fresh", "1"), op("answer", pullArgs("6"), pullJSON("closed", `"`+t1+`"`, t2, "story/f")))
	cc.Ops = append(append(cc.Ops, read6...), op("fresh", ""), op("files", "o--r"))
	cc.Ops = append(cc.Ops, read6...)
	return cc
}

var recordsCases = []recordsCase{
	storyCase(),
	reopenedCase(),
	{Name: "damaged", Files: [][2]string{
		file("o--r/pulls/7.json", "{"),
		file("o--r/commits/7-"+t1+".json", "["),
		file("o--r/runs/7-"+t1+".json", ""),
		file("o--r/pulls/8.json", `{"state": "open"}`),
		file("o--r/pulls/9.json", `{"state": "closed", "merged_at": null}`),
		file("o--r/commits/9-"+t1+".json", `{"not": "pages"}`),
	}, GH: [][]any{
		{pullArgs("7"), pullJSON("closed", `"`+t1+`"`, t1, "story/g")},
		{commitsArgs("7"), commitsJSON("g1")},
		{runsArgs("story/g"), runsJSON("g1", "completed")},
		{pullArgs("8"), pullJSON("closed", `"`+t1+`"`, t1, "story/h")},
		{pullArgs("9"), pullJSON("closed", `"`+t1+`"`, t1, "story/i")},
		{commitsArgs("9"), commitsJSON("i1")},
	}, Ops: [][]string{
		op("pull", "o/r", "7"), op("commits", "o/r", "7"), op("runs", "o/r", "7", "story/g"),
		op("pull", "o/r", "8"), op("pull", "o/r", "9"), op("commits", "o/r", "9"),
		op("files", "o--r"),
		op("pull", "o/r", "7"), op("commits", "o/r", "7"), op("runs", "o/r", "7", "story/g"),
	}},
	{Name: "no-dict", GH: [][]any{
		{pullArgs("10"), `[1, 2]`},
		{commitsArgs("10"), commitsJSON("j1")},
		{pullArgs("11"), `"text"`},
		{pullArgs("13"), `{"state": "closed", "merged_at": ""}`},
		{pullArgs("14"), `{"state": "closed", "merged_at": 0, "updated_at": 0}`},
		{commitsArgs("14"), `{"message": "Not Found"}`},
		{pullArgs("15"), `{"state": "closed", "merged_at": "x", "head": null, "base": "", "z": 1}`},
		{commitsArgs("15"), `[[{"sha": "x", "commit": null}, 5, {"commit": {}}, {"sha": "y", "commit": {"message": "m", "tree": 1}, "x": 2}, {"commit": 0}], "junk", [], {"a": 1}]`},
		{pullArgs("16"), `{"state": "closed", "merged_at": true, "head": {}, "base": {"ref": 7}}`},
		{pullArgs("17"), `{"state": "Closed", "merged_at": "x"}`},
	}, Ops: [][]string{
		op("pull", "o/r", "10"), op("commits", "o/r", "10"),
		op("pull", "o/r", "11"),
		op("pull", "o/r", "12"), op("commits", "o/r", "12"), // gh failed
		op("pull", "o/r", "13"), op("pull", "o/r", "14"), op("commits", "o/r", "14"),
		op("pull", "o/r", "15"), op("commits", "o/r", "15"), op("commits", "o/r", "15"),
		op("pull", "o/r", "16"), op("pull", "o/r", "16"),
		op("pull", "o/r", "17"),
		op("files", "o--r"),
	}},
	{Name: "attribute-error", GH: [][]any{
		{pullArgs("20"), `{"state": "closed", "merged_at": "x", "updated_at": "u", "head": "story/x", "base": {"ref": "main"}}`},
		{pullArgs("21"), `{"state": "closed", "merged_at": "x", "head": {"ref": "a"}, "base": [1]}`},
		{commitsArgs("22"), `[[{"sha": "a", "commit": {"message": "m"}}, {"sha": "b", "commit": "msg"}]]`},
		{commitsArgs("23"), `[[{"sha": "a", "commit": [1]}]]`},
		{commitsArgs("24"), `[[{"sha": "a", "commit": {"message": "m", "committer": "c"}}]]`},
		{commitsArgs("25"), `[[{"sha": "a", "commit": {"message": "m", "committer": {"date": 5}}}, {"sha": "b", "commit": {"message": "m", "committer": {}}}]]`},
	}, Ops: [][]string{
		op("pull", "o/r", "20"), op("pull", "o/r", "21"),
		op("commits", "o/r", "22", `{"state": "closed", "updated_at": "u"}`),
		op("commits", "o/r", "23", `{"state": "closed"}`),
		op("commits", "o/r", "24", `{"state": "closed"}`),
		op("commits", "o/r", "25", `{"state": "closed"}`),
		op("files", "o--r"),
	}},
	{Name: "as-of", Ops: [][]string{
		op("as_of", "5", `{"updated_at": "`+t1+`"}`),
		op("as_of", "5", `{"updated_at": 7}`),
		op("as_of", "5", `{"updated_at": 12345678901234567890}`),
		op("as_of", "5", `{"updated_at": true}`),
		op("as_of", "5", `{"updated_at": false}`),
		op("as_of", "5", `{"updated_at": 1.5}`),
		op("as_of", "5", `{"updated_at": -0.0001}`),
		op("as_of", "5", `{"updated_at": 0.00001234}`),
		op("as_of", "5", `{"updated_at": 123456789012345.6}`),
		op("as_of", "5", `{"updated_at": 2.5e300}`),
		op("as_of", "5", `{"updated_at": 1e400}`),
		op("as_of", "5", `{"updated_at": 1e16}`),
		op("as_of", "5", `{"updated_at": 0.0}`),
		op("as_of", "5", `{"updated_at": NaN}`),
		op("as_of", "5", `{"updated_at": -Infinity}`),
		op("as_of", "5", `{"updated_at": ""}`),
		op("as_of", "5", `{"updated_at": []}`),
		op("as_of", "5", `{}`),
		op("as_of", "5", `[1]`),
		op("as_of", "5", `"x"`),
		op("as_of", "5", `null`),
	}},
	{Name: "forget", Files: [][2]string{
		file("o--f/commits/5-a.json", "{}"),
		file("o--f/commits/5-b.json", "{}"),
		file("o--f/commits/5-.json", "{}"),
		file("o--f/commits/50-x.json", "{}"),
		file("o--f/commits/5.json", "{}"),
		file("o--f/commits/5-c.json.tmp", "{}"),
		file("o--f/commits/.5-h.json", "{}"),
		file("o--f/commits/5-dir.json/", ""),
		file("o--f/commits/5-dir.json/5-in.json", "{}"),
		file("o--f/runs/5-a.json", "{}"),
		file("o--[x]/commits/5-a.json", "{}"),
		file("o--[x]/commits/5-b.json", "{}"),
	}, Ops: [][]string{
		op("forget", "o/f", "commits", "5", `[1]`),
		op("forget", "o/f", "commits", "5", `null`),
		op("files", "o--f"),
		op("forget", "o/f", "commits", "5", `{"updated_at": "b"}`),
		op("files", "o--f"),
		op("forget", "o/f", "commits", "5", `{"updated_at": null}`),
		op("files", "o--f"),
		op("forget", "O/[X]", "commits", "5", `{"updated_at": "a"}`),
		op("files", "o--[x]"),
	}},
	{Name: "no-cache", NoCache: true, Files: [][2]string{file("o--n/commits/5-a.json", "{}")}, GH: [][]any{
		{"api repos/o/n/pulls/5", pullJSON("closed", `"`+t1+`"`, "b", "story/n")},
		{"api --paginate --slurp repos/o/n/pulls/5/commits?per_page=100", commitsJSON("n1")},
	}, Ops: [][]string{
		op("pull", "o/n", "5"), op("commits", "o/n", "5"),
		op("forget", "o/n", "commits", "5", `{"updated_at": "b"}`),
		op("files", "o--n"),
	}},
}

// recordsRun is one case's state on the Go side, as recordsScript keeps it.
type recordsRun struct {
	t          *testing.T
	c          Cache
	root       string
	table      map[string]string
	calls      []string
	prs, pages map[string]any
}

// gh answers from the case's table and logs the call.
func (r *recordsRun) gh(args ...string) any {
	call := strings.Join(args, " ")
	r.calls = append(r.calls, call)
	answer, ok := r.table[call]
	if !ok {
		return nil
	}
	return decodeArg(r.t, answer)
}

// shown is json.dumps of what an op gave, or "error" for an error gh_cache.py raises.
func (r *recordsRun) shown(v any, err error) string {
	if err != nil {
		return "error"
	}
	return show(r.t, v)
}

func (r *recordsRun) runs(repo, n, branch string) string {
	pr := r.prs[n]
	var shas []any
	if pages, ok := r.pages[n].([]any); ok {
		for _, page := range pages {
			list, _ := page.([]any)
			for _, item := range list {
				if o, ok := item.(pyjson.Object); ok {
					shas = append(shas, member(o, shaKey))
				}
			}
		}
	}
	mine := func(v any) []any {
		out := []any{}
		for _, run := range v.([]any) {
			if o, ok := run.(pyjson.Object); ok && contains(shas, member(o, "headSha")) {
				out = append(out, o)
			}
		}
		return out
	}
	done := func(v any) bool {
		if _, ok := v.([]any); !ok || !Closed(pr) || len(mine(v)) == 0 {
			return false
		}
		for _, run := range mine(v) {
			if member(run.(pyjson.Object), "status") != "completed" {
				return false
			}
		}
		return true
	}
	at, err := AsOf(n, pr)
	if err != nil {
		return "error"
	}
	got, err := r.c.Cached(Key{repo, "runs/" + at}, func() any { return r.gh("run", "list", "-R", repo, "--branch", branch) },
		done, func(v any) (any, error) { return mine(v), nil })
	r.c.Forget(repo, "runs", n, pr)
	return r.shown(got, err)
}

// contains is Python's `v in list` over the strings and nils the cases hold.
func contains(list []any, v any) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// op runs one op and returns what it gave, as recordsScript's loop does.
func (r *recordsRun) op(o []string) string {
	a := o[1:]
	switch o[0] {
	case "answer":
		if len(a) > 1 {
			r.table[a[0]] = a[1]
		} else {
			delete(r.table, a[0])
		}
	case "fresh":
		r.t.Setenv(freshVar, a[0])
	case "pull":
		got, err := r.c.Pull(a[0], a[1], r.gh)
		r.prs[a[1]] = got
		return r.shown(got, err)
	case "commits":
		pr := r.prs[a[1]]
		if len(a) > 2 {
			pr = decodeArg(r.t, a[2])
		}
		got, err := r.c.Commits(a[0], a[1], pr, r.gh)
		r.pages[a[1]] = got
		return r.shown(got, err)
	case "runs":
		return r.runs(a[0], a[1], a[2])
	case "forget":
		r.c.Forget(a[0], a[1], a[2], decodeArg(r.t, a[3]))
	case "as_of":
		got, err := AsOf(a[0], decodeArg(r.t, a[1]))
		if err != nil {
			return "error"
		}
		return got
	case "files":
		base := filepath.Join(r.root, a[0])
		if _, err := os.Stat(base); err != nil {
			return ""
		}
		return strings.Join(jsonFiles(r.t, base), " ")
	default:
		r.t.Fatalf("unknown op %s", o[0])
	}
	return ""
}

// goRecords runs one case through the Go with the cache under root, and returns its lines.
func goRecords(t *testing.T, c Cache, root string, cc recordsCase) []string {
	base := root
	if cc.NoCache {
		base = ""
	}
	env(t, base, false)
	for _, f := range cc.Files {
		p := filepath.Join(root, f[0])
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f[0], "/") {
			continue
		}
		body, err := hex.DecodeString(f[1])
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := &recordsRun{t: t, c: c, root: root, table: map[string]string{}, prs: map[string]any{}, pages: map[string]any{}}
	for _, g := range cc.GH {
		if s, ok := g[1].(string); ok {
			r.table[g[0].(string)] = s
		}
	}
	var lines []string
	for _, o := range cc.Ops {
		r.calls = nil
		got := r.op(o)
		lines = append(lines, cc.Name+" "+o[0]+" "+got+" | "+strings.Join(r.calls, "; "))
	}
	return lines
}

// runRecordsPython runs recordsScript with the cases on stdin.
func runRecordsPython(t *testing.T, root string, stdin []byte) []string {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pyTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", recordsScript, lib, root)
	cmd.Stdin = strings.NewReader(string(stdin))
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("python3: %v\n%s", err, exit.Stderr)
		}
		t.Fatalf("python3: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

// TestRecordsMatchPython runs gh_cache.py's record helpers and the Go over the same cases and
// scripted gh, each in its own copy of one cache folder: every op gives the same and makes the same
// gh calls, and the two folders hold the same files byte for byte.
func TestRecordsMatchPython(t *testing.T) {
	tmp := t.TempDir()
	pyRoot, goRoot := filepath.Join(tmp, "py"), filepath.Join(tmp, "go")
	c := Cache{Store: store.Files{}}
	var goLines []string
	for _, cc := range recordsCases {
		goLines = append(goLines, goRecords(t, c, goRoot, cc)...)
	}
	stdin, err := json.Marshal(recordsCases)
	if err != nil {
		t.Fatal(err)
	}
	pyLines := runRecordsPython(t, pyRoot, stdin)
	for i := 0; i < len(pyLines) || i < len(goLines); i++ {
		var py, golang string
		if i < len(pyLines) {
			py = pyLines[i]
		}
		if i < len(goLines) {
			golang = goLines[i]
		}
		if py != golang {
			t.Errorf("line %d:\n python: %s\n     go: %s", i+1, py, golang)
		}
	}
	pyFiles, goFiles := tree(t, pyRoot), tree(t, goRoot)
	for rel, body := range pyFiles {
		if got, ok := goFiles[rel]; !ok {
			t.Errorf("%s: gh_cache.py left it, the Go did not:\n%s", rel, body)
		} else if got != body {
			t.Errorf("%s differs:\n python: %q\n     go: %q", rel, body, got)
		}
	}
	for rel, body := range goFiles {
		if _, ok := pyFiles[rel]; !ok {
			t.Errorf("%s: the Go left it, gh_cache.py did not:\n%s", rel, body)
		}
	}
	for _, want := range []string{"o--r/pulls/1.json", "o--r/commits/4-" + t3 + ".json", "o--r/runs/3-" + t2 + ".json"} {
		if _, ok := pyFiles[want]; !ok {
			t.Errorf("gh_cache.py left no %s: the cases no longer write what they test", want)
		}
	}
}

// TestAsOfRefusesAContainer: an updated_at that is a list or an object, which gh_cache.py keys
// with Python's str(), names no record in the Go, so Commits fetches nothing and Forget removes
// nothing.
func TestAsOfRefusesAContainer(t *testing.T) {
	root := t.TempDir()
	env(t, root, false)
	c := Cache{Store: store.Files{}}
	kept := filepath.Join(root, "o--r", "commits", "5-a.json")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, at := range []any{[]any{"a"}, pyjson.Object{{Key: "a", Value: 1}}} {
		pr := pyjson.Object{{Key: stateKey, Value: closedState}, {Key: updatedKey, Value: at}}
		if _, err := AsOf("5", pr); !errors.Is(err, ErrUnkeyable) {
			t.Errorf("AsOf(%v) = %v, want ErrUnkeyable", at, err)
		}
		called := false
		if _, err := c.Commits("o/r", "5", pr, func(...string) any { called = true; return []any{} }); !errors.Is(err, ErrUnkeyable) || called {
			t.Errorf("Commits with updated_at %v: err %v, gh called %v; want ErrUnkeyable and no call", at, err, called)
		}
		c.Forget("o/r", "commits", "5", pr)
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("Forget with updated_at %v removed a record: %v", at, err)
		}
	}
}
