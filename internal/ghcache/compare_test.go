package ghcache

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// pyTimeout bounds the one python3 run the comparison makes.
const pyTimeout = 60 * time.Second

// nowEpoch pins clock.UTCNow and clock.py's utc_now (SWARM_DASH_NOW) to 2026-12-04T12:00:00Z, so
// a save's keep days cut at 2026-11-04 for 30 days.
const nowEpoch = "1796385600"

// cacheScript runs gh_cache.py over the cases on stdin, with the cache under argv[2], and prints
// one line an op: the case, the op and what it gave. It then prints what get reads of each .json
// file under its own folder (py) and the Go's (go, argv[3]).
const cacheScript = `import json, os, sys
sys.path.insert(0, sys.argv[1])
import gh_cache
root, other = sys.argv[2], sys.argv[3]
RULES = {"run": (lambda v: isinstance(v, dict) and isinstance(v.get("createdAt"), str), lambda v: v["createdAt"][:10]),
         "merged": (lambda v: isinstance(v, list) and len(v) == 2 and all(isinstance(x, str) for x in v), lambda v: v[0][:10])}
def env(base, fresh):
    os.environ["SWARM_GH_CACHE"] = base
    if fresh:
        os.environ["SWARM_GH_FRESH"] = "1"
    else:
        os.environ.pop("SWARM_GH_FRESH", None)
for case in json.load(sys.stdin):
    env("" if case["nocache"] else root, case["fresh"])
    for rel, body in case["files"] or []:
        p = os.path.join(root, rel)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "wb") as f:
            f.write(bytes.fromhex(body))
    L, day = None, None
    for op, *a in case["ops"]:
        r = ""
        try:
            if op == "put":
                gh_cache.put(a[0], a[1], json.loads(a[2]))
            elif op == "get":
                r = json.dumps(gh_cache.get(a[0], a[1]))
            elif op == "path":
                p = gh_cache.path(a[0], a[1])
                r = p[len(root):] if root and p.startswith(root) else p
            elif op == "listing":
                valid, day = RULES[a[3]]
                L = gh_cache.Listing(a[0], a[1], a[2], valid)
                r = json.dumps(L.fresh)
            elif op == "since":
                r = L.since(int(a[0]))
            elif op == "hole_in":
                r = json.dumps(L.hole_in(a[0]))
            elif op == "left_out":
                L.left_out(a[0], a[1])
            elif op == "set":
                L.items[a[0]] = json.loads(a[1])
            elif op == "pop":
                L.items.pop(a[0], None)
            elif op == "drop_hole":
                L.state.pop("hole", None)
            elif op == "next":
                r = L.state["next"]
            elif op == "save":
                L.save(a[0], day, int(a[1]) or None)
            elif op == "state":
                r = json.dumps(L.state)
            else:
                sys.exit("unknown op " + op)
        except (ValueError, OverflowError):
            r = "error"
        print(case["name"], op, r)
for tag, base in (("py", root), ("go", other)):
    env(base, False)
    rels = sorted(os.path.relpath(os.path.join(d, f), base) for d, _, fs in os.walk(base) for f in fs if f.endswith(".json"))
    for rel in rels:
        repo, name = rel.split("/", 1)
        print("read", tag, rel, json.dumps(gh_cache.get(repo, name[:-len(".json")])))
`

// cacheCase is one run of ops over the cache: files it writes first (path under the cache, body),
// with no cache (NoCache) or under SWARM_GH_FRESH (Fresh).
type cacheCase struct {
	Name    string      `json:"name"`
	NoCache bool        `json:"nocache"`
	Fresh   bool        `json:"fresh"`
	Files   [][2]string `json:"files"` // path, body in hex
	Ops     [][]string  `json:"ops"`
}

// file is a file a case writes before its ops.
func file(rel, body string) [2]string {
	return [2]string{rel, hex.EncodeToString([]byte(body))}
}

// op is one call: its name and arguments, a JSON value's arguments as JSON text.
func op(name string, args ...string) []string {
	return append([]string{name}, args...)
}

// run is a finished run created on day, as flow_ci_health keeps one.
func run(id int, day string) string {
	return fmt.Sprintf(`{"databaseId": %d, "headSha": "abc%d", "workflowName": "CI", "event": "pull_request", "conclusion": "success", "attempt": 1, "createdAt": "%sT10:00:00Z"}`, id, id, day)
}

// listingFile is a runs listing's file.
func listingFile(rel, from, next, items, extra string) [2]string {
	return file(rel, fmt.Sprintf(`{"from": %q, "next": %q, "items": {%s}%s}`, from, next, items, extra))
}

var cacheCases = []cacheCase{
	{Name: "put-get-path", Ops: [][]string{
		op("put", "o/r", "pulls/1", `{"state": "closed", "merged_at": "2026-11-02T10:00:00Z", "updated_at": null, "head": {"ref": "story/x"}, "base": {"ref": "main"}, "z": [1, 12345678901234567890, -3, true, false, 2.0, "\u00e9 \ud83d\ude42 \u0000 \"q\" \\ /"], "a": {}}`),
		op("get", "o/r", "pulls/1"),
		op("put", "o/r", "commits/1-2026-11-02T10:00:00Z", `[[{"sha": "abc", "commit": {"message": "Fix\nit"}}], []]`),
		op("get", "o/r", "commits/1-2026-11-02T10:00:00Z"),
		op("put", "o/r", "pulls/2", `{"state": "open"}`),
		op("put", "o/r", "pulls/2", `{"state": "closed", "merged_at": "2026-11-03T00:00:00Z"}`),
		op("get", "o/r", "pulls/2"),
		op("get", "o/r", "pulls/404"),
		op("path", "o/r", "pulls/1"),
	}},
	{Name: "closed-never-merged", Ops: [][]string{
		op("put", "o/r", "pulls/9", `{"state": "closed", "merged_at": null, "updated_at": "2026-11-05T00:00:00Z", "head": {"ref": "story/y"}, "base": {"ref": "main"}}`),
		op("get", "o/r", "pulls/9"),
	}},
	{Name: "repo-case", Ops: [][]string{
		op("put", "Owner/Repo", "runs", `{"b": 1, "a": 2}`),
		op("get", "OWNER/repo", "runs"),
		op("path", "Owner/Repo", "runs"),
		op("path", "Ünï/Çase", "x"),
	}},
	{Name: "path-join", Ops: [][]string{
		op("path", "o/r", "a/../b"),
		op("path", "o/r", "x//y"),
		op("path", "a/b/c", "n"),
		op("path", "o/r", "/abs"),
		op("path", "o/r", ""),
	}},
	{Name: "no-cache", NoCache: true, Ops: [][]string{
		op("put", "o/nocache", "x", `{"a": 1}`),
		op("get", "o/nocache", "x"),
		op("path", "o/nocache", "x"),
	}},
	{Name: "fresh", Fresh: true, Files: [][2]string{file("o--fresh/pulls/1.json", `{"old": true}`)}, Ops: [][]string{
		op("get", "o/fresh", "pulls/1"),
		op("put", "o/fresh", "pulls/1", `{"new": true}`),
		op("get", "o/fresh", "pulls/1"),
	}},
	{Name: "damaged", Files: [][2]string{
		file("o--bad/empty.json", ""),
		file("o--bad/brace.json", "{"),
		file("o--bad/bom.json", "\ufeff{}"),
		file("o--bad/latin1.json", "\xff"),
		file("o--bad/trailing.json", "{} x"),
		file("o--bad/dup.json", `{"a": 1, "b": 0, "a": 2}`),
		file("o--bad/pretty.json", "{\n  \"a\" : [ 1 ,2 ]\n}\n"),
	}, Ops: [][]string{
		op("get", "o/bad", "empty"),
		op("get", "o/bad", "brace"),
		op("get", "o/bad", "bom"),
		op("get", "o/bad", "latin1"),
		op("get", "o/bad", "trailing"),
		op("get", "o/bad", "dup"),
		op("get", "o/bad", "pretty"),
	}},
	{Name: "listing-fresh-start", Ops: [][]string{
		op("listing", "o/start", "runs", "2026-11-01", "run"),
		op("state"),
		op("since", "3"),
		op("hole_in", ""),
		op("set", "1", run(1, "2026-11-02")),
		op("set", "2", run(2, "2026-11-20")),
		op("save", "2026-11-20", "30"),
		op("listing", "o/start", "runs", "2026-11-01", "run"),
		op("state"),
	}},
	{Name: "listing-valid-file", Files: [][2]string{listingFile("o--valid/runs.json", "2026-10-01", "2026-11-20",
		`"5": `+run(5, "2026-10-02")+`, "6": `+run(6, "2026-11-19"), `, "extra": [1, {"k": null}]`)}, Ops: [][]string{
		op("listing", "o/valid", "runs", "2026-11-01", "run"),
		op("since", "2"),
		op("next"),
		op("set", "7", run(7, "2026-11-24")),
		op("set", "5", run(5, "2026-10-03")),
		op("pop", "6"),
		op("pop", "404"),
		op("save", "2026-11-25", "0"),
		op("state"),
		op("listing", "o/valid", "runs", "2026-11-01", "run"),
		op("state"),
	}},
	{Name: "listing-starts-after-start", Files: [][2]string{listingFile("o--late/runs.json", "2026-11-10", "2026-11-20", `"1": `+run(1, "2026-11-11"), "")}, Ops: [][]string{
		op("listing", "o/late", "runs", "2026-11-01", "run"),
		op("state"),
		op("save", "2026-11-01", "0"), // a fresh listing saved as it started writes nothing: the old file stays
		op("state"),
	}},
	{Name: "listing-invalid", Files: [][2]string{
		listingFile("o--invalid/item.json", "2026-10-01", "2026-11-20", `"1": {"id": 1}`, ""),
		file("o--invalid/items.json", `{"from": "2026-10-01", "next": "2026-11-20", "items": []}`),
		listingFile("o--invalid/from.json", "2026-1-01", "2026-11-20", "", ""),
		file("o--invalid/next.json", `{"from": "2026-10-01", "next": 20261120, "items": {}}`),
		file("o--invalid/list.json", `[{"from": "2026-10-01", "next": "2026-11-20", "items": {}}]`),
		listingFile("o--invalid/reversed.json", "2026-10-01", "2026-11-20", "", `, "hole": ["2026-11-08", "2026-11-05"]`),
		listingFile("o--invalid/short.json", "2026-10-01", "2026-11-20", "", `, "hole": ["2026-11-05"]`),
		listingFile("o--invalid/notday.json", "2026-10-01", "2026-11-20", "", `, "hole": ["2026-11-05", 7]`),
	}, Ops: [][]string{
		op("listing", "o/invalid", "item", "2026-11-01", "run"),
		op("set", "2", run(2, "2026-11-21")),
		op("save", "2026-11-21", "0"),
		op("listing", "o/invalid", "items", "2026-11-01", "run"),
		op("listing", "o/invalid", "from", "2026-11-01", "run"),
		op("listing", "o/invalid", "next", "2026-11-01", "run"),
		op("listing", "o/invalid", "list", "2026-11-01", "run"),
		op("listing", "o/invalid", "reversed", "2026-11-01", "run"),
		op("listing", "o/invalid", "short", "2026-11-01", "run"),
		op("listing", "o/invalid", "notday", "2026-11-01", "run"),
		op("state"),
	}},
	{Name: "listing-hole", Files: [][2]string{
		listingFile("o--hole/runs.json", "2026-10-01", "2026-11-20", "", `, "hole": ["2026-11-05", "2026-11-08"]`),
		file("o--hole/null.json", `{"hole": null, "from": "2026-10-01", "next": "2026-11-20", "items": {}}`),
	}, Ops: [][]string{
		op("listing", "o/hole", "runs", "2026-11-01", "run"),
		op("hole_in", ""),
		op("hole_in", "2026-11-04"),
		op("hole_in", "2026-11-05"),
		op("listing", "o/hole", "runs", "2026-11-09", "run"),
		op("hole_in", ""),
		op("left_out", "2026-11-03", "2026-11-06"),
		op("hole_in", ""),
		op("left_out", "2026-11-07", "2026-11-12"),
		op("state"),
		op("drop_hole"),
		op("state"),
		op("save", "2026-11-20", "0"),
		op("listing", "o/hole", "null", "2026-11-01", "run"),
		op("hole_in", ""),
		op("left_out", "2026-11-10", "2026-11-11"),
		op("state"),
		op("save", "2026-11-20", "0"),
	}},
	{Name: "listing-keep-days", Files: [][2]string{
		listingFile("o--keep/runs.json", "2026-09-01", "2026-11-20",
			`"1": `+run(1, "2026-10-01")+`, "2": `+run(2, "2026-11-03")+`, "3": `+run(3, "2026-11-04")+`, "4": `+run(4, "2026-11-30"),
			`, "hole": ["2026-09-10", "2026-10-15"]`),
		listingFile("o--keep/early.json", "2026-09-01", "2026-11-20",
			`"1": `+run(1, "2026-10-01")+`, "2": `+run(2, "2026-11-03"), `, "hole": ["2026-09-10", "2026-10-15"]`),
		listingFile("o--keep/hole.json", "2026-09-01", "2026-11-20", `"1": `+run(1, "2026-10-01"), `, "hole": ["2026-09-10", "2026-11-05"]`),
	}, Ops: [][]string{
		op("listing", "o/keep", "runs", "2026-11-10", "run"),
		op("save", "2026-11-30", "30"),
		op("state"),
		op("listing", "o/keep", "early", "2026-10-20", "run"),
		op("save", "2026-11-25", "30"),
		op("state"),
		op("listing", "o/keep", "hole", "2026-11-10", "run"),
		op("save", "2026-11-25", "30"),
		op("state"),
	}},
	{Name: "listing-no-change", Files: [][2]string{
		file("o--same/runs.json", "{\n  \"next\": \"2026-11-20\",\n  \"items\": {\"1\": {\"createdAt\": \"2026-11-19T00:00:00Z\", \"b\": 1, \"a\": 2}},\n  \"from\": \"2026-10-01\"\n}\n"),
	}, Ops: [][]string{
		op("listing", "o/same", "runs", "2026-10-01", "run"),
		op("since", "1"),
		op("hole_in", ""),
		op("save", "2026-11-20", "0"),
		op("save", "2026-11-20", "30"),
		op("set", "1", `{"createdAt": "2026-11-19T00:00:00Z", "a": 2, "b": 1}`), // the same record, its keys reordered
		op("save", "2026-11-20", "0"),
		op("state"), // the file is left as it was, pretty-printed, its keys unsorted
	}},
	{Name: "listing-start-after-next", Files: [][2]string{listingFile("o--after/runs.json", "2026-10-01", "2026-11-05", `"1": `+run(1, "2026-11-04"), "")}, Ops: [][]string{
		op("listing", "o/after", "runs", "2026-11-20", "run"),
		op("since", "2"),
		op("state"),
		op("save", "2026-11-25", "0"),
	}},
	{Name: "listing-cut", Ops: [][]string{ // CUT: a runs listing cut at GitHub's 1000
		op("listing", "o/cut", "runs", "2026-11-28", "run"),
		op("set", "61", run(61, "2026-12-02")),
		op("set", "62", run(62, "2026-12-03")),
		op("left_out", "2026-11-29", "2026-12-01"),
		op("save", "2026-12-03", "30"),
		op("listing", "o/cut", "runs", "2026-11-28", "run"),
		op("hole_in", ""),
		op("left_out", "2026-11-29", "2026-11-30"),
		op("save", "2026-12-03", "30"),
		op("listing", "o/cut", "runs", "2026-11-28", "run"),
		op("hole_in", ""),
		op("set", "60", run(60, "2026-11-30")),
		op("drop_hole"),
		op("save", "2026-12-03", "30"),
		op("state"),
	}},
	{Name: "listing-merged-cut", Ops: [][]string{ // MCUT: a merged-PR search cut at its 1000
		op("listing", "o/mcut", "merged", "2026-11-04", "merged"),
		op("set", "o/mcut#1", `["2026-12-04T09:00:00Z", "story/a"]`),
		op("set", "o/mcut#2", `["2026-11-01T09:00:00Z", "story/b"]`),
		op("left_out", "2026-11-04", "2026-12-04"),
		op("save", "2026-12-04", "30"),
		op("state"),
		op("listing", "o/mcut", "merged", "2026-11-04", "merged"),
		op("hole_in", "2026-12-04"),
		op("set", "o/mcut#3", `[1, 2]`),
		op("save", "2026-12-04", "0"),
		op("listing", "o/mcut", "merged", "2026-11-04", "merged"),
	}},
	{Name: "listing-run-in-progress", Files: [][2]string{listingFile("o--held/runs.json", "2026-10-01", "2026-11-20", `"1": `+run(1, "2026-11-19"), "")}, Ops: [][]string{
		op("listing", "o/held", "runs", "2026-11-01", "run"),
		op("set", "2", run(2, "2026-11-25")),
		op("save", "2026-11-18", "0"), // next held at the day a run still runs
		op("next"),
		op("since", "2"),
		op("save", "2026-09-01", "0"), // never before from
		op("next"),
	}},
	{Name: "listing-bad-days", Files: [][2]string{
		listingFile("o--days/feb.json", "2026-01-01", "2026-02-30", "", ""),
		listingFile("o--days/zero.json", "0000-01-01", "0000-01-01", "", ""),
		listingFile("o--days/arabic.json", "2026-10-01", "\u0662\u0660\u0662\u0666-\u0661\u0661-\u0662\u0660", "", ""),
		listingFile("o--days/first.json", "0001-01-01", "0001-01-02", "", ""),
	}, Ops: [][]string{
		op("listing", "o/days", "feb", "2026-03-01", "run"),
		op("since", "1"),
		op("listing", "o/days", "zero", "2026-03-01", "run"),
		op("since", "1"),
		op("listing", "o/days", "arabic", "2026-11-01", "run"),
		op("since", "1"),
		op("save", "2026-11-30", "0"),
		op("state"),
		op("listing", "o/days", "first", "0001-01-05", "run"),
		op("since", "5"),
		op("state"),
		op("save", "0001-01-06", "800000"),
		op("state"),
	}},
}

// goValid and goDay are the Go side of cacheScript's RULES.
var goValid = map[string]func(any) bool{
	"run": func(v any) bool {
		o, ok := v.(pyjson.Object)
		if !ok {
			return false
		}
		_, ok = member(o, "createdAt").(string)
		return ok
	},
	"merged": func(v any) bool {
		l, ok := v.([]any)
		if !ok || len(l) != 2 {
			return false
		}
		_, ok0 := l[0].(string)
		_, ok1 := l[1].(string)
		return ok0 && ok1
	},
}

var goDay = map[string]func(any) string{
	"run":    func(v any) string { return first10(member(v.(pyjson.Object), "createdAt").(string)) },
	"merged": func(v any) string { return first10(v.([]any)[0].(string)) },
}

// first10 is s[:10] as Python slices a str: by code point.
func first10(s string) string {
	r := []rune(s)
	if len(r) > 10 {
		r = r[:10]
	}
	return string(r)
}

// show is json.dumps(v) as the Go writes it.
func show(t *testing.T, v any) string {
	t.Helper()
	b, err := pyjson.Encode(v)
	if err != nil {
		t.Fatalf("encode %v: %v", v, err)
	}
	return string(b)
}

// decodeArg reads an op's JSON argument.
func decodeArg(t *testing.T, s string) any {
	t.Helper()
	v, err := pyjson.Decode([]byte(s))
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return v
}

// env points the cache at base, fresh or not, as cacheScript's env does.
func env(t *testing.T, base string, fresh bool) {
	t.Setenv(rootVar, base)
	if fresh {
		t.Setenv(freshVar, "1")
	} else {
		t.Setenv(freshVar, "")
	}
}

// goCase runs one case's ops through the Go with the cache under root, and returns its lines.
func goCase(t *testing.T, c Cache, root string, cc cacheCase) []string {
	base := root
	if cc.NoCache {
		base = ""
	}
	env(t, base, cc.Fresh)
	for _, f := range cc.Files {
		body, err := hex.DecodeString(f[1])
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(root, f[0])
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var lines []string
	var l *Listing
	var day func(any) string
	for _, o := range cc.Ops {
		r := goOp(t, c, root, o, &l, &day)
		lines = append(lines, cc.Name+" "+o[0]+" "+r)
	}
	return lines
}

// goOp runs one op, as cacheScript's loop does, and returns what it gave.
func goOp(t *testing.T, c Cache, root string, o []string, l **Listing, day *func(any) string) string {
	a := o[1:]
	switch o[0] {
	case "put":
		c.Put(Key{a[0], a[1]}, decodeArg(t, a[2]))
	case "get":
		return show(t, c.Get(Key{a[0], a[1]}))
	case "path":
		p := Path(Key{a[0], a[1]})
		if Root() != "" && strings.HasPrefix(p, root) {
			return p[len(root):]
		}
		return p
	case "listing":
		*l, *day = c.Listing(Key{a[0], a[1]}, a[2], goValid[a[3]]), goDay[a[3]]
		return show(t, (*l).Fresh)
	case "since":
		got, err := (*l).Since(atoi(t, a[0]))
		if err != nil {
			return "error"
		}
		return got
	case "hole_in":
		if h, ok := (*l).HoleIn(a[0]); ok {
			return show(t, []any{h[0], h[1]})
		}
		return show(t, nil)
	case "left_out":
		(*l).LeftOut(a[0], a[1])
	case "set":
		(*l).SetItem(a[0], decodeArg(t, a[1]))
	case "pop":
		(*l).PopItem(a[0])
	case "drop_hole":
		(*l).DropHole()
	case "next":
		return (*l).Next()
	case "save":
		if (*l).Save(a[0], *day, atoi(t, a[1])) != nil {
			return "error"
		}
	case "state":
		return show(t, (*l).state)
	default:
		t.Fatalf("unknown op %s", o[0])
	}
	return ""
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// jsonFiles lists the .json files under base, relative to it, sorted.
func jsonFiles(t *testing.T, base string) []string {
	var rels []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, fileSuffix) {
			rel, _ := filepath.Rel(base, p)
			rels = append(rels, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(rels)
	return rels
}

// goReads is what the Go's Get reads of each .json file under each folder, as cacheScript prints it.
func goReads(t *testing.T, c Cache, folders [][2]string) []string {
	var lines []string
	for _, f := range folders {
		env(t, f[1], false)
		for _, rel := range jsonFiles(t, f[1]) {
			repo, name, _ := strings.Cut(rel, "/")
			lines = append(lines, "read "+f[0]+" "+rel+" "+show(t, c.Get(Key{repo, strings.TrimSuffix(name, fileSuffix)})))
		}
	}
	return lines
}

// tree maps each file under base, relative to it, to its bytes.
func tree(t *testing.T, base string) map[string]string {
	files := map[string]string{}
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(p)
		rel, _ := filepath.Rel(base, p)
		files[rel] = string(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// runPython runs cacheScript with the cases on stdin.
func runPython(t *testing.T, pyRoot, goRoot string, stdin []byte) []string {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pyTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", cacheScript, lib, pyRoot, goRoot)
	cmd.Stdin = strings.NewReader(string(stdin))
	cmd.Env = append(os.Environ(), "SWARM_DASH_NOW="+nowEpoch)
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

// TestCacheMatchesPython runs gh_cache.py and the Go over the same cases, each in its own copy of
// one cache folder: every op gives the same, the two folders hold the same files byte for byte,
// and each side's Get reads every file of both folders as the other's does.
func TestCacheMatchesPython(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", nowEpoch)
	tmp := t.TempDir()
	pyRoot, goRoot := filepath.Join(tmp, "py"), filepath.Join(tmp, "go")
	c := Cache{Store: store.Files{}}
	var goLines []string
	for _, cc := range cacheCases {
		goLines = append(goLines, goCase(t, c, goRoot, cc)...)
	}
	stdin, err := json.Marshal(cacheCases)
	if err != nil {
		t.Fatal(err)
	}
	pyLines := runPython(t, pyRoot, goRoot, stdin)
	goLines = append(goLines, goReads(t, c, [][2]string{{"py", pyRoot}, {"go", goRoot}})...)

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
			t.Errorf("%s: gh_cache.py wrote it, the Go did not:\n%s", rel, body)
		} else if got != body {
			t.Errorf("%s differs:\n python: %q\n     go: %q", rel, body, got)
		}
	}
	for rel, body := range goFiles {
		if _, ok := pyFiles[rel]; !ok {
			t.Errorf("%s: the Go wrote it, gh_cache.py did not:\n%s", rel, body)
		}
	}
	if len(pyFiles) < len(cacheCases) {
		t.Errorf("gh_cache.py left %d files for %d cases: the cases no longer write what they test", len(pyFiles), len(cacheCases))
	}
}

// TestPutRefusedValue: a value pyjson.Encode refuses writes nothing and leaves the old record, while
// the folder is still made, as gh_cache.py's put makes it before json.dump raises.
func TestPutRefusedValue(t *testing.T) {
	root := t.TempDir()
	env(t, root, false)
	c := Cache{Store: store.Files{}}
	old := Key{"o/r", "pulls/1"}
	c.Put(old, pyjson.Object{{Key: "state", Value: "closed"}})
	c.Put(old, make(chan int))
	if got := show(t, c.Get(old)); got != `{"state": "closed"}` {
		t.Errorf("a refused value replaced the record: %s", got)
	}
	c.Put(Key{"o/r", "new/1"}, 1.5)
	if _, err := os.Stat(filepath.Join(root, "o--r", "new", "1.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a refused value wrote a file: %v", err)
	}
	if info, err := os.Stat(filepath.Join(root, "o--r", "new")); err != nil || !info.IsDir() {
		t.Errorf("Put did not make the folder first: %v", err)
	}
	if got := tree(t, root); len(got) != 1 {
		t.Errorf("files under the cache: %v, want pulls/1.json alone (no temp file left)", got)
	}
}
