package panes

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// pythonTimeout bounds the one python3 run, which reads every case.
const pythonTimeout = 2 * time.Minute

// libDir is bin/lib, where panes.py lives, relative to this package's folder.
const libDir = "../../bin/lib"

// pythonPanes reads one JSON case per line on stdin and writes, for each, one JSON line: what
// panes.py's function gave. argv[1] is bin/lib. A label or a tab of None is written as "", the Go's
// word for none, and a state that is no string as "", the Go's notString.
const pythonPanes = `import json, sys
sys.path.insert(0, sys.argv[1])
from panes import agent_state, herdr_labels, pane_ids, pane_records, pane_where

def run(c):
    op = c["op"]
    entries = [json.loads(e) for e in c["entries"] or []]
    if op == "records":
        return [list(r) for r in pane_records(c["state"], set(c["keep"] or []))]
    if op == "labels":
        return {k: v or "" for k, v in herdr_labels(c["raw"], c["key"], c["id_key"]).items()}
    if op == "ids":
        ws, tab = pane_ids(c["pane"], entries)
        return [ws, tab or ""]
    if op == "where":
        labels = (herdr_labels(c["ws"], "workspaces", "workspace_id"), herdr_labels(c["raw"], "tabs", "tab_id"))
        return list(pane_where(c["pane"], entries, labels, c["record"]))
    s = None if c["session"] is None else (c["session"], "")
    st, look = agent_state(json.loads(c["agent"]), c["name"], s)
    return [st if isinstance(st, str) else "", look]

for line in sys.stdin:
    sys.stdout.write(json.dumps(run(json.loads(line))) + "\n")
`

// compareCase is one call, as both sides read it. Op names the function: records, labels, ids,
// where or agent. Entries and Agent hold JSON text, which each side decodes itself.
type compareCase struct {
	Op      string   `json:"op"`
	State   string   `json:"state"`
	Keep    []string `json:"keep"`
	Raw     string   `json:"raw"` // labels' list; where's tab list
	Key     string   `json:"key"`
	IDKey   string   `json:"id_key"`
	Pane    string   `json:"pane"`
	Entries []string `json:"entries"`
	WS      string   `json:"ws"` // where's workspace list
	Record  string   `json:"record"`
	Agent   string   `json:"agent"`
	Name    string   `json:"name"`
	Session *string  `json:"session"`
}

// recordFiles is the state dir the records cases read: a file's name, and its bytes. A name ending
// / is a folder, and one starting -> is a symlink to the file the rest names.
var recordFiles = []struct{ name, data string }{
	// Lines with a pane alone, extra words, blank and space-only lines, and a pane not kept.
	{"t1", "w1:p1 build-a\nw1:p2\n\n   \nw1:p3 b extra words\nw9:p9 other\nw1:p2 again\n"},
	// Two records of one pane: t1's comes first by name, and wins.
	{"t2", "w1:p1 later\nw1:p4 build-d\n"},
	// A *.tmp file, which sorts first, and a dot file: both skipped, so t4 gives p6.
	{"a.tmp", "w1:p5 tmp\nw1:p1 tmp\n"},
	{".hidden", "w1:p6 dot\n"},
	{"t4", "w1:p6 seen\n"},
	// A folder, a symlink to a file outside the dir (read), and one to nothing (skipped).
	{"sub/", ""},
	{"link", "->../outside"},
	{"broken", "->../nothing"},
	// \r and \r\n end a line in text mode, and a last line needs no end.
	{"cr", "w1:p10 a\rw1:p11 b\r\nw1:p12 c"},
	// \x1c to \x1f, NEL, NBSP, U+2028, U+3000, \v and \f split words; NUL does not.
	{"seps", "w1:p13\x1cn13\nw1:p14\x1dn14\x1en\x1f\nw1:p15\u0085n15\nw1:p16\u00a0n16\nw1:p17\u2028n17\n" +
		"w1:p18\u3000n18\nw1:p19\vn19\fx\nw1:p20\x00n20\n"},
	// Bad UTF-8: a bad byte, a cut 3-byte sequence, a lone lead byte, a run of four bad sequences
	// (one U+FFFD each, where strings.ToValidUTF8 gives one for the run), and a cut 4-byte one at the end.
	{"bad", "w1:p\xff21 n\xe2\x82a\n\xc3w1:p22 x\nw1:p24 \xff\xfe\xe2\x82\xe2\x82y\nw1:p23 z\xf0\x9f\x98"},
}

// recordKeep is the panes the records cases keep: every pane recordFiles names but w9:p9.
var recordKeep = []string{
	"w1:p1", "w1:p2", "w1:p3", "w1:p4", "w1:p5", "w1:p6", "w1:p7", "w1:p8", "w1:p10", "w1:p11", "w1:p12",
	"w1:p13", "w1:p14", "w1:p15", "w1:p16", "w1:p17", "w1:p18", "w1:p19", "w1:p20\x00n20",
	"w1:p\ufffd21", "\ufffdw1:p22", "w1:p23", "w1:p24",
}

// makeState writes recordFiles under root/state, the symlinks' targets beside it, and returns the
// dir's path. The folder sub/ holds a record of its own, which no side may read.
func makeState(t *testing.T, root string) string {
	t.Helper()
	state := filepath.Join(root, "state")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(state, 0o755))
	must(os.WriteFile(filepath.Join(root, "outside"), []byte("w1:p8 linked\n"), 0o644))
	for _, f := range recordFiles {
		path := filepath.Join(state, f.name)
		switch {
		case f.name[len(f.name)-1] == '/':
			must(os.MkdirAll(path, 0o755))
			must(os.WriteFile(filepath.Join(path, "t5"), []byte("w1:p7 nested\n"), 0o644))
		case len(f.data) > 2 && f.data[:2] == "->":
			must(os.Symlink(f.data[2:], path))
		default:
			must(os.WriteFile(path, []byte(f.data), 0o644))
		}
	}
	return state
}

// labelLists are herdr lists the labels cases read, as tab lists. Each id is a string or falsy: json.dumps
// would write a number id back as a string key, which the Go never holds, since PaneIDs gives strings
// alone. The where cases take number ids.
var labelLists = []string{
	`{"result":{"tabs":[{"tab_id":"w1:t1","label":"build"},{"tab_id":"w1:t2"},{"tab_id":"w1:t3","label":null},` +
		`{"tab_id":"w1:t4","label":""},{"label":"no id"},{"tab_id":"","label":"empty id"},{"tab_id":null,"label":"null id"},` +
		`{"tab_id":0,"label":"zero"},{"tab_id":false,"label":"false"},{"tab_id":[],"label":"empty list"},` +
		`"not an object",["a list"],null,{"tab_id":"w1:t5","label":0},{"tab_id":"w1:t6","label":[]},` +
		`{"tab_id":"w1:t1","label":"later"}]}}`,
	`{"result":{"tabs":[{"tab_id":"w1:t1","tab_id":"w1:t2","label":"repeated key","n":NaN}]}}`,
	" \n{\"result\":{\"tabs\":[{\"tab_id\":\"w1:t1\",\"label\":\"café 🙂\"}]}}\n ",
	// An id that is a list or an object: panes.py's dict raises, and both read no labels at all.
	`{"result":{"tabs":[{"tab_id":"w1:t1","label":"a"},{"tab_id":["x"],"label":"b"}]}}`,
	`{"result":{"tabs":[{"tab_id":{"k":1},"label":"b"},{"tab_id":"w1:t1","label":"a"}]}}`,
	// Lists herdr did not give, or gave in another shape.
	``, `not json`, `{`, `[]`, `null`, `{"result":[]}`, `{"result":{}}`, `{"result":{"workspaces":[]}}`,
	`{"result":{"tabs":{}}}`, `{"result":{"tabs":{"tab_id":"x"}}}`, `{"result":{"tabs":"abc"}}`,
	`{"result":{"tabs":5}}`, `{"result":{"tabs":null}}`, `{"result":{"tabs":[]}} trailing`,
}

// idEntries are the entries the ids and where cases pass, each the JSON of a pane list entry and an
// agent list entry.
var idEntries = [][]string{
	{`{"pane_id":"w1:p1","workspace_id":"w1","tab_id":"w1:t1"}`, `{"workspace_id":"w8","tab_id":"w8:t9"}`},
	{`{"pane_id":"w1:p1"}`, `{"workspace_id":"w2","tab_id":"w2:t2"}`},
	{`{"workspace_id":"","tab_id":null}`, `{"workspace_id":"w3"}`},
	{`null`, `{"tab_id":"w1:t4"}`},
	{`null`, `null`},
	{},
	{`"a string"`, `["a list"]`, `5`},
	{`{"workspace_id":0,"tab_id":false}`, `{"workspace_id":[],"tab_id":{}}`},
}

// idPanes are the pane ids the ids cases take: with a colon, with none, with two, and empty.
var idPanes = []string{"w1:p1", "nocolon", ":p", "a:b:c", ""}

// whereLists are the workspace and tab lists the where cases read.
var whereLists = [][2]string{
	{`{"result":{"workspaces":[{"workspace_id":"w1","label":"swarm: lead"},{"workspace_id":"w2","label":""}]}}`,
		`{"result":{"tabs":[{"tab_id":"w1:t1","label":"build-a"},{"tab_id":"w2:t2"}]}}`},
	// An entry with an empty or a number id, which must answer for no pane.
	{`{"result":{"workspaces":[{"workspace_id":"","label":"no id"},{"workspace_id":5,"label":"five"}]}}`,
		`{"result":{"tabs":[{"tab_id":"","label":"no id"},{"tab_id":1,"label":"one"}]}}`},
	{`not json`, `not json`},
}

// agentStatuses are herdr entries for one agent, as JSON: each status the scope names, missing, falsy
// and odd ones, and no agent.
var agentStatuses = []string{
	`{"agent_status":"working"}`, `{"agent_status":"blocked"}`, `{"agent_status":"idle"}`,
	`{"agent_status":"done"}`, `{"name":"x"}`, `{}`, `{"agent_status":null}`, `{"agent_status":""}`,
	`{"agent_status":0}`, `{"agent_status":false}`, `{"agent_status":"unknown"}`, `{"agent_status":"weird"}`,
	`{"agent_status":"WAITING"}`, `{"agent_status":5}`, `{"agent_status":true}`, `{"agent_status":["working"]}`,
	`{"agent_status":{"a":1}}`, `null`,
}

// agentNames are the names the agent cases take: -done with digits, Unicode digits, a last newline,
// and near misses.
var agentNames = []string{
	"build-a", "build-a-done", "build-a-done2", "build-a-done12", "build-a-done\n", "build-a-done\n\n",
	"build-a-done\u0663", "build-a-done\uff13", "build-a-done\u00b2", "build-a-donex", "-done", "done",
	"x-done-done", "build-a-done ", "",
}

// sessionWords are the session words the agent cases take, each with a working and a -done agent.
var sessionWords = []string{"busy", "waiting", "idle", "unknown", "gone", ""}

// compareCases builds every case over the state dir under root.
func compareCases(t *testing.T, root string) []compareCase {
	state := makeState(t, root)
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []compareCase{
		{Op: "records", State: state, Keep: recordKeep},
		{Op: "records", State: state, Keep: []string{"w1:p1"}},
		{Op: "records", State: state, Keep: []string{}},
		{Op: "records", State: empty, Keep: recordKeep},
		{Op: "records", State: filepath.Join(root, "missing"), Keep: recordKeep},
	}
	for _, raw := range labelLists {
		cases = append(cases, compareCase{Op: "labels", Raw: raw, Key: "tabs", IDKey: "tab_id"})
	}
	cases = append(cases, compareCase{Op: "labels", Raw: whereLists[0][0], Key: "workspaces", IDKey: "workspace_id"})
	for _, e := range idEntries {
		for _, p := range idPanes {
			cases = append(cases, compareCase{Op: "ids", Pane: p, Entries: e})
		}
		for _, l := range whereLists {
			for _, record := range []string{"t1", "-"} {
				cases = append(cases, compareCase{Op: "where", Pane: "w1:p1", Entries: e, WS: l[0], Raw: l[1], Record: record})
			}
		}
	}
	for _, a := range agentStatuses {
		for _, n := range agentNames {
			cases = append(cases, compareCase{Op: "agent", Agent: a, Name: n})
		}
	}
	for _, w := range sessionWords {
		for _, a := range []string{agentStatuses[0], agentStatuses[3], `null`} {
			for _, n := range []string{"build-a", "build-a-done"} {
				cases = append(cases, compareCase{Op: "agent", Agent: a, Name: n, Session: &w})
			}
		}
	}
	return cases
}

// goRun is what the Go gives for c, in the shape pythonPanes writes.
func goRun(t *testing.T, c compareCase) any {
	entries := make([]any, 0, len(c.Entries))
	for _, e := range c.Entries {
		entries = append(entries, decode(t, e))
	}
	switch c.Op {
	case "records":
		keep := map[string]bool{}
		for _, k := range c.Keep {
			keep[k] = true
		}
		recs, err := PaneRecords(store.Files{}, c.State, keep)
		if err != nil {
			t.Fatalf("PaneRecords(%s): %v", c.State, err)
		}
		out := [][]string{}
		for _, r := range recs {
			out = append(out, []string{r.Tab, r.Pane, r.Name})
		}
		return out
	case "labels":
		return HerdrLabels(c.Raw, c.Key, c.IDKey)
	case "ids":
		ws, tab := PaneIDs(c.Pane, entries)
		return []string{ws, tab}
	case "where":
		l := Labels{Workspaces: HerdrLabels(c.WS, "workspaces", workspaceID), Tabs: HerdrLabels(c.Raw, "tabs", tabID)}
		ws, tab := l.PaneWhere(c.Pane, entries, c.Record)
		return []string{ws, tab}
	}
	var s *Session
	if c.Session != nil {
		s = &Session{Word: *c.Session}
	}
	a, _ := decode(t, c.Agent).(pyjson.Object) // null is nil: no agent
	st, look := AgentState(a, c.Name, s)
	return []any{st, look}
}

// decode is text as pyjson decodes it, failing the test on text that is not JSON.
func decode(t *testing.T, text string) any {
	v, err := pyjson.Decode([]byte(text))
	if err != nil {
		t.Fatalf("a case's JSON %q: %v", text, err)
	}
	return v
}

// TestCompareWithPython runs panes.py's functions and the Go over the same state dir and herdr lists,
// and compares what each gave, case by case. It fails, rather than skips, when python3 cannot run. It
// skips once bin/lib/panes.py is gone, as then there is no Python copy to compare with.
func TestCompareWithPython(t *testing.T) {
	lib, err := filepath.Abs(libDir)
	if err != nil {
		t.Fatalf("bin/lib: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib, "panes.py")); errors.Is(err, fs.ErrNotExist) {
		t.Skip("bin/lib/panes.py is gone, so there is no Python copy to compare the Go with")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("the comparison test needs python3 on PATH: %v", err)
	}
	cases := compareCases(t, t.TempDir())
	var input bytes.Buffer
	for _, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("a case as JSON: %v", err)
		}
		input.Write(append(line, '\n'))
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-c", pythonPanes, lib)
	cmd.Stdin = &input
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 panes.py: %v\n%s", err, stderr.String())
	}
	var lines [][]byte
	for sc := bufio.NewScanner(bytes.NewReader(out)); sc.Scan(); {
		lines = append(lines, append([]byte(nil), sc.Bytes()...))
	}
	if len(lines) != len(cases) {
		t.Fatalf("python3 wrote %d lines for %d cases", len(lines), len(cases))
	}
	for i, c := range cases {
		var py, golang any
		if err := json.Unmarshal(lines[i], &py); err != nil {
			t.Fatalf("case %d: python3's line %q: %v", i, lines[i], err)
		}
		g, err := json.Marshal(goRun(t, c))
		if err != nil {
			t.Fatalf("case %d: the Go's answer as JSON: %v", i, err)
		}
		if err := json.Unmarshal(g, &golang); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if !reflect.DeepEqual(py, golang) {
			c.State = filepath.Base(c.State)
			t.Errorf("case %d %+v:\npython3 %s\nGo      %s", i, c, lines[i], g)
		}
	}
}
