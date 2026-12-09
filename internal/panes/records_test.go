package panes

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// agent is herdr's entry for an agent, decoded from its JSON as a caller decodes herdr's list.
func agent(t *testing.T, text string) pyjson.Object {
	t.Helper()
	v, err := pyjson.Decode([]byte(text))
	a, ok := v.(pyjson.Object)
	if err != nil || !ok {
		t.Fatalf("%s is no JSON object: %v", text, err)
	}
	return a
}

// TestAgentState pins agent_state's order, each want as panes.py gives it. If the -done check moves
// before blocked or working, a retired agent that herdr sees on a prompt or in a turn reads retired,
// and tidy closes its pane: the first two rows go red. If a session no longer outranks herdr, the
// session rows go red.
func TestAgentState(t *testing.T) {
	busy, waiting, idle, gone := &Session{"busy"}, &Session{"waiting"}, &Session{"idle"}, &Session{"gone"}
	cases := []struct {
		agent, name string
		session     *Session
		state       string
		look        bool
	}{
		{`{"agent_status":"working"}`, "build-a-done", nil, Working, false},
		{`{"agent_status":"blocked"}`, "build-a-done2", nil, Waiting, true},
		{`{"agent_status":"idle"}`, "build-a-done", nil, Retired, false},
		{`{"agent_status":"done"}`, "build-a-done", nil, Retired, false},
		{`{}`, "build-a-done", nil, Retired, false},
		{`{"agent_status":"done"}`, "build-a", nil, "done", false},
		{`{"agent_status":""}`, "build-a", nil, Unknown, false},
		{`{"agent_status":5}`, "build-a", nil, notString, false},
		{`{"agent_status":"blocked"}`, "build-a", busy, Working, false},
		{`{"agent_status":"working"}`, "build-a-done", waiting, Waiting, true},
		{`{"agent_status":"working"}`, "build-a", idle, Idle, false},
		{`{"agent_status":"working"}`, "build-a", gone, "gone", true},
	}
	for _, c := range cases {
		state, look := AgentState(agent(t, c.agent), c.name, c.session)
		if state != c.state || look != c.look {
			t.Errorf("AgentState(%s, %q, %v) = %q, %v; want %q, %v", c.agent, c.name, c.session, state, look, c.state, c.look)
		}
	}
	// No agent is Empty, with or without a session; herdr's {} is an agent with no status.
	if state, look := AgentState(nil, "build-a", busy); state != Empty || !look {
		t.Errorf("AgentState(nil, ...) = %q, %v; want %q, true", state, look, Empty)
	}
	if a := agent(t, `{}`); a == nil {
		t.Errorf("pyjson decodes {} as a nil Object, which AgentState reads as no agent")
	}
}

// TestRetiredName pins re.search(r"-done\d*$", name). If the match took ASCII digits alone, or no
// last newline, the true rows past the second go red. If it took any trailing run, the false rows do.
func TestRetiredName(t *testing.T) {
	for name, want := range map[string]bool{
		"x-done": true, "x-done12": true, "x-done٣": true, "x-done\n": true, "x-done3\n": true,
		"x-done\n\n": false, "x-done²": false, "x-donex": false, "done": false, "x-done ": false, "": false,
	} {
		if got := retiredName(name); got != want {
			t.Errorf("retiredName(%q) = %v; want %v", name, got, want)
		}
	}
}

// failingRead is the real store, but its ReadFile fails.
type failingRead struct{ iface.Store }

// errUnreadable is failingRead's read error.
var errUnreadable = errors.New("unreadable")

func (failingRead) ReadFile(string) ([]byte, error) { return nil, errUnreadable }

// TestPaneRecords pins the reads that keep tidy from closing a pane it should not: a pane's first
// record wins, and a *.tmp file and a dot file are never read. If any of those goes, the first check
// goes red. A record file that cannot be read is an error, never a pane with no record.
func TestPaneRecords(t *testing.T) {
	state := t.TempDir()
	for name, data := range map[string]string{
		"t1": "w1:p1 a\nw1:p1 b\n", "t2": "w1:p1 c\nw1:p2\n", "a.tmp": "w1:p3 tmp\n", ".d": "w1:p4 dot\n",
	} {
		if err := os.WriteFile(filepath.Join(state, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keep := map[string]bool{"w1:p1": true, "w1:p2": true, "w1:p3": true, "w1:p4": true}
	got, err := PaneRecords(store.Files{}, state, keep)
	want := []Record{{"t1", "w1:p1", "a"}, {"t2", "w1:p2", noName}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("PaneRecords = %v, %v; want %v, nil", got, err, want)
	}
	if got, err := PaneRecords(failingRead{store.Files{}}, state, keep); !errors.Is(err, errUnreadable) {
		t.Errorf("PaneRecords over a failing read = %v, %v; want the read's error", got, err)
	}
}

// TestPaneWhere pins where a pane sits. If an entry with an empty id answered for a pane with no id,
// or a tab with no label lost its id, the rows go red.
func TestPaneWhere(t *testing.T) {
	l := Labels{
		Workspaces: HerdrLabels(`{"result":{"workspaces":[{"workspace_id":"w1","label":"lead"},{"workspace_id":"","label":"x"}]}}`, "workspaces", workspaceID),
		Tabs:       HerdrLabels(`{"result":{"tabs":[{"tab_id":"w1:t1","label":"build"},{"tab_id":"","label":"x"}]}}`, "tabs", tabID),
	}
	cases := []struct {
		pane    string
		entries []any
		ws, tab string
	}{
		{"w1:p1", []any{agent(t, `{"workspace_id":"w1","tab_id":"w1:t1"}`)}, "lead", "build"},
		{"w1:p1", []any{nil, agent(t, `{"tab_id":"w1:t3"}`)}, "lead", "t1 (w1:t3)"},
		{"w9:p1", []any{}, "-", "t1"},
		{":p1", []any{agent(t, `{"workspace_id":"","tab_id":""}`)}, "-", "t1"},
	}
	for _, c := range cases {
		ws, tab := l.PaneWhere(c.pane, c.entries, "t1")
		if ws != c.ws || tab != c.tab {
			t.Errorf("PaneWhere(%q, %v) = %q, %q; want %q, %q", c.pane, c.entries, ws, tab, c.ws, c.tab)
		}
	}
	if got := HerdrLabels(`{"result":{"tabs":[{"tab_id":"w1:t1","label":"a"},{"tab_id":["x"]}]}}`, "tabs", tabID); len(got) != 0 {
		t.Errorf("HerdrLabels with a list id = %v; want none, as panes.py's dict raises", got)
	}
}

// recordFiles is the state folder TestPaneRecordsFileKinds reads: a file's name, and its bytes. A
// name ending / is a folder, and one starting -> is a symlink to the file the rest names.
var recordFiles = []struct{ name, data string }{
	// Lines with a pane alone, extra words, blank and space-only lines, and a pane not kept.
	{"t1", "w1:p1 build-a\nw1:p2\n\n   \nw1:p3 b extra words\nw9:p9 other\nw1:p2 again\n"},
	// Two records of one pane: t1's comes first by name, and wins.
	{"t2", "w1:p1 later\nw1:p4 build-d\n"},
	// A *.tmp file, which sorts first, and a dot file: both skipped, so t4 gives p6.
	{"a.tmp", "w1:p5 tmp\nw1:p1 tmp\n"},
	{".hidden", "w1:p6 dot\n"},
	{"t4", "w1:p6 seen\n"},
	// A folder, a symlink to a file outside the folder (read), and one to nothing (skipped).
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

// recordKeep is the panes TestPaneRecordsFileKinds keeps: every pane recordFiles names but w9:p9.
var recordKeep = []string{
	"w1:p1", "w1:p2", "w1:p3", "w1:p4", "w1:p5", "w1:p6", "w1:p7", "w1:p8", "w1:p10", "w1:p11", "w1:p12",
	"w1:p13", "w1:p14", "w1:p15", "w1:p16", "w1:p17", "w1:p18", "w1:p19", "w1:p20\x00n20",
	"w1:p\ufffd21", "\ufffdw1:p22", "w1:p23", "w1:p24",
}

// makeState writes recordFiles under root/state, the symlinks' targets beside it, and returns the
// folder's path. The folder sub/ holds a record of its own, which PaneRecords must not read.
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
		case strings.HasSuffix(f.name, "/"):
			must(os.MkdirAll(path, 0o755))
			must(os.WriteFile(filepath.Join(path, "t5"), []byte("w1:p7 nested\n"), 0o644))
		case strings.HasPrefix(f.data, "->"):
			must(os.Symlink(f.data[2:], path))
		default:
			must(os.WriteFile(path, []byte(f.data), 0o644))
		}
	}
	return state
}

// keepSet is panes as PaneRecords' keep.
func keepSet(panes ...string) map[string]bool {
	keep := map[string]bool{}
	for _, p := range panes {
		keep[p] = true
	}
	return keep
}

// TestPaneRecordsFileKinds pins how PaneRecords reads each kind of file and line, each want as
// panes.py's pane_records gave it. If it read a folder, a broken symlink, a *.tmp or a dot file,
// or skipped a symlink to a file, a record appears or goes. If it split words or lines as Go does
// (no \x1c to \x1f, NEL as a word break, \r kept in a line), or replaced a run of bad UTF-8 with one
// U+FFFD, a pane or a name changes. A folder that is empty or missing gives no record and no error.
func TestPaneRecordsFileKinds(t *testing.T) {
	root := t.TempDir()
	state := makeState(t, root)
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	all := []Record{
		{"bad", "w1:p\ufffd21", "n\ufffda"}, {"bad", "\ufffdw1:p22", "x"}, {"bad", "w1:p24", "\ufffd\ufffd\ufffd\ufffdy"},
		{"bad", "w1:p23", "z\ufffd"}, {"cr", "w1:p10", "a"}, {"cr", "w1:p11", "b"}, {"cr", "w1:p12", "c"},
		{"link", "w1:p8", "linked"}, {"seps", "w1:p13", "n13"}, {"seps", "w1:p14", "n14"}, {"seps", "w1:p15", "n15"},
		{"seps", "w1:p16", "n16"}, {"seps", "w1:p17", "n17"}, {"seps", "w1:p18", "n18"}, {"seps", "w1:p19", "n19"},
		{"seps", "w1:p20\x00n20", noName}, {"t1", "w1:p1", "build-a"}, {"t1", "w1:p2", noName}, {"t1", "w1:p3", "b"},
		{"t2", "w1:p4", "build-d"}, {"t4", "w1:p6", "seen"},
	}
	for _, c := range []struct {
		name, state string
		keep        map[string]bool
		want        []Record
	}{
		{"every pane", state, keepSet(recordKeep...), all},
		{"one pane", state, keepSet("w1:p1"), []Record{{"t1", "w1:p1", "build-a"}}},
		{"no pane", state, keepSet(), nil},
		{"an empty folder", filepath.Join(root, "empty"), keepSet(recordKeep...), nil},
		{"a missing folder", filepath.Join(root, "missing"), keepSet(recordKeep...), nil},
	} {
		got, err := PaneRecords(store.Files{}, c.state, c.keep)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: PaneRecords = %q, %v; want %q, nil", c.name, got, err, c.want)
		}
	}
}

// TestHerdrLabelsShapes pins HerdrLabels over each shape of list herdr might give, each want as
// panes.py's herdr_labels gave it. If an entry with a falsy id (missing, "", null, 0, false, [])
// answered, or a later entry of an id stopped winning, or a label that is no string kept its value,
// the first row goes red. If a repeated key kept its first value, NaN or space around the JSON were
// refused, an id that is a list or an object kept the labels read so far, or a list that is not one
// gave labels, a later row does.
func TestHerdrLabelsShapes(t *testing.T) {
	none := map[string]string{}
	for _, c := range []struct {
		key, raw string
		want     map[string]string
	}{
		{"tabs", `{"result":{"tabs":[{"tab_id":"w1:t1","label":"build"},{"tab_id":"w1:t2"},{"tab_id":"w1:t3","label":null},` +
			`{"tab_id":"w1:t4","label":""},{"label":"no id"},{"tab_id":"","label":"empty id"},{"tab_id":null,"label":"null id"},` +
			`{"tab_id":0,"label":"zero"},{"tab_id":false,"label":"false"},{"tab_id":[],"label":"empty list"},` +
			`"not an object",["a list"],null,{"tab_id":"w1:t5","label":0},{"tab_id":"w1:t6","label":[]},` +
			`{"tab_id":"w1:t1","label":"later"}]}}`,
			map[string]string{"w1:t1": "later", "w1:t2": "", "w1:t3": "", "w1:t4": "", "w1:t5": "", "w1:t6": ""}},
		{"tabs", `{"result":{"tabs":[{"tab_id":"w1:t1","tab_id":"w1:t2","label":"repeated key","n":NaN}]}}`,
			map[string]string{"w1:t2": "repeated key"}},
		{"tabs", " \n{\"result\":{\"tabs\":[{\"tab_id\":\"w1:t1\",\"label\":\"café 🙂\"}]}}\n ", map[string]string{"w1:t1": "café 🙂"}},
		{"tabs", `{"result":{"tabs":[{"tab_id":{"k":1},"label":"b"},{"tab_id":"w1:t1","label":"a"}]}}`, none},
		{"workspaces", `{"result":{"workspaces":[{"workspace_id":"w1","label":"swarm: lead"},{"workspace_id":"w2","label":""}]}}`,
			map[string]string{"w1": "swarm: lead", "w2": ""}},
		{"tabs", ``, none}, {"tabs", `not json`, none}, {"tabs", `{`, none}, {"tabs", `[]`, none}, {"tabs", `null`, none},
		{"tabs", `{"result":[]}`, none}, {"tabs", `{"result":{}}`, none}, {"tabs", `{"result":{"workspaces":[]}}`, none},
		{"tabs", `{"result":{"tabs":{}}}`, none}, {"tabs", `{"result":{"tabs":{"tab_id":"x"}}}`, none},
		{"tabs", `{"result":{"tabs":"abc"}}`, none}, {"tabs", `{"result":{"tabs":5}}`, none},
		{"tabs", `{"result":{"tabs":null}}`, none}, {"tabs", `{"result":{"tabs":[]}} trailing`, none},
	} {
		idKey := tabID
		if c.key == "workspaces" {
			idKey = workspaceID
		}
		if got := HerdrLabels(c.raw, c.key, idKey); !reflect.DeepEqual(got, c.want) {
			t.Errorf("HerdrLabels(%q) = %q; want %q", c.raw, got, c.want)
		}
	}
}

// idEntries are the entries TestPaneIDs and TestPaneWhereLists pass, each the JSON of a pane list
// entry and an agent list entry.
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

// entriesOf is entries decoded, as a caller decodes herdr's lists.
func entriesOf(t *testing.T, entries []string) []any {
	t.Helper()
	out := []any{}
	for _, e := range entries {
		v, err := pyjson.Decode([]byte(e))
		if err != nil {
			t.Fatalf("%s is no JSON: %v", e, err)
		}
		out = append(out, v)
	}
	return out
}

// TestPaneIDs pins PaneIDs over each pane id form (with a colon, none, two, a colon first, empty),
// each want as panes.py's pane_ids gave it. If the first entry with an id stopped winning, a falsy or
// a non-object entry answered, or the fallback took the pane id's part after a colon or past its
// first one, a row goes red.
func TestPaneIDs(t *testing.T) {
	panes := []string{"w1:p1", "nocolon", ":p", "a:b:c", ""}
	fallback := [][2]string{{"w1", ""}, {"nocolon", ""}, {"", ""}, {"a", ""}, {"", ""}}
	same := func(ws, tab string) [][2]string {
		return [][2]string{{ws, tab}, {ws, tab}, {ws, tab}, {ws, tab}, {ws, tab}}
	}
	want := [][][2]string{
		same("w1", "w1:t1"), same("w2", "w2:t2"), same("w3", ""),
		{{"w1", "w1:t4"}, {"nocolon", "w1:t4"}, {"", "w1:t4"}, {"a", "w1:t4"}, {"", "w1:t4"}},
		fallback, fallback, fallback, fallback,
	}
	for i, e := range idEntries {
		for j, pane := range panes {
			if ws, tab := PaneIDs(pane, entriesOf(t, e)); ws != want[i][j][0] || tab != want[i][j][1] {
				t.Errorf("PaneIDs(%q, %s) = %q, %q; want %q", pane, e, ws, tab, want[i][j])
			}
		}
	}
}

// TestPaneWhereLists pins PaneWhere for w1:p1 over idEntries and three pairs of herdr lists, each
// want as panes.py's pane_where gave it. If an entry with an empty or a number id answered for the
// pane, an empty workspace label stayed "", or a tab herdr names but gives no label for lost its id
// in brackets, a row goes red. The record is t1, and a record of "-" gives the same with "-" for t1.
func TestPaneWhereLists(t *testing.T) {
	lists := [][2]string{
		{`{"result":{"workspaces":[{"workspace_id":"w1","label":"swarm: lead"},{"workspace_id":"w2","label":""}]}}`,
			`{"result":{"tabs":[{"tab_id":"w1:t1","label":"build-a"},{"tab_id":"w2:t2"}]}}`},
		{`{"result":{"workspaces":[{"workspace_id":"","label":"no id"},{"workspace_id":5,"label":"five"}]}}`,
			`{"result":{"tabs":[{"tab_id":"","label":"no id"},{"tab_id":1,"label":"one"}]}}`},
		{`not json`, `not json`},
	}
	lead := [3][2]string{{"swarm: lead", "t1"}, {"-", "t1"}, {"-", "t1"}}
	want := [][3][2]string{
		{{"swarm: lead", "build-a"}, {"-", "t1 (w1:t1)"}, {"-", "t1 (w1:t1)"}},
		{{"-", "t1 (w2:t2)"}, {"-", "t1 (w2:t2)"}, {"-", "t1 (w2:t2)"}},
		{{"-", "t1"}, {"-", "t1"}, {"-", "t1"}},
		{{"swarm: lead", "t1 (w1:t4)"}, {"-", "t1 (w1:t4)"}, {"-", "t1 (w1:t4)"}},
		lead, lead, lead, lead,
	}
	for i, e := range idEntries {
		for j, l := range lists {
			labels := Labels{Workspaces: HerdrLabels(l[0], "workspaces", workspaceID), Tabs: HerdrLabels(l[1], "tabs", tabID)}
			for _, record := range []string{"t1", noName} {
				w := want[i][j]
				if rest, ok := strings.CutPrefix(w[1], "t1"); ok {
					w[1] = record + rest
				}
				if ws, tab := labels.PaneWhere("w1:p1", entriesOf(t, e), record); ws != w[0] || tab != w[1] {
					t.Errorf("PaneWhere(w1:p1, %s, lists %d, %q) = %q, %q; want %q", e, j, record, ws, tab, w)
				}
			}
		}
	}
}

// The names TestAgentStatuses reads, as panes.py's -done\d*$ splits them: retiredNames match it,
// keptNames do not.
var (
	retiredNames = []string{"build-a-done", "build-a-done2", "build-a-done12", "build-a-done\n", "build-a-done\u0663",
		"build-a-done\uff13", "-done", "x-done-done"}
	keptNames = []string{"build-a", "build-a-done\n\n", "build-a-done\u00b2", "build-a-donex", "done", "build-a-done ", ""}
)

// TestAgentStatuses pins AgentState over each herdr status and each name, with no session, each
// want as panes.py's agent_state gave it. If a falsy status (missing, null, "", 0, false) or
// "unknown" stopped reading Unknown, a status that is no string (a number, true, a list, an object)
// stopped reading "", another string stopped passing through, or a retired name read Retired under
// working or blocked, a row goes red.
func TestAgentStatuses(t *testing.T) {
	for _, c := range []struct {
		agent, state  string
		look, retires bool
	}{
		{`{"agent_status":"working"}`, Working, false, false},
		{`{"agent_status":"blocked"}`, Waiting, true, false},
		{`{"agent_status":"idle"}`, Idle, false, true},
		{`{"agent_status":"done"}`, "done", false, true},
		{`{"name":"x"}`, Unknown, false, true},
		{`{}`, Unknown, false, true},
		{`{"agent_status":null}`, Unknown, false, true},
		{`{"agent_status":""}`, Unknown, false, true},
		{`{"agent_status":0}`, Unknown, false, true},
		{`{"agent_status":false}`, Unknown, false, true},
		{`{"agent_status":"unknown"}`, Unknown, false, true},
		{`{"agent_status":"weird"}`, "weird", false, true},
		{`{"agent_status":"WAITING"}`, Waiting, false, true},
		{`{"agent_status":5}`, notString, false, true},
		{`{"agent_status":true}`, notString, false, true},
		{`{"agent_status":["working"]}`, notString, false, true},
		{`{"agent_status":{"a":1}}`, notString, false, true},
	} {
		a := agent(t, c.agent)
		for _, name := range keptNames {
			if state, look := AgentState(a, name, nil); state != c.state || look != c.look {
				t.Errorf("AgentState(%s, %q) = %q, %v; want %q, %v", c.agent, name, state, look, c.state, c.look)
			}
		}
		for _, name := range retiredNames {
			state, look := AgentState(a, name, nil)
			if want := map[bool]string{true: Retired, false: c.state}[c.retires]; state != want || look != (c.look && !c.retires) {
				t.Errorf("AgentState(%s, %q) = %q, %v; want %q", c.agent, name, state, look, want)
			}
		}
	}
	for _, name := range append(slices.Clone(keptNames), retiredNames...) {
		if state, look := AgentState(nil, name, nil); state != Empty || !look {
			t.Errorf("AgentState(nil, %q) = %q, %v; want %q, true", name, state, look, Empty)
		}
	}
}

// TestAgentSessionWords pins AgentState over each session word, for a working and a done agent and
// a plain and a retired name, each want as panes.py's agent_state gave it. If a word other than
// busy and idle stopped needing a look, or the session stopped outranking herdr and the name, a row
// goes red. With no agent the state is Empty whatever the session says.
func TestAgentSessionWords(t *testing.T) {
	for _, c := range []struct {
		word, state string
		look        bool
	}{
		{"busy", Working, false}, {"waiting", Waiting, true}, {"idle", Idle, false},
		{"unknown", Unknown, true}, {"gone", "gone", true}, {"", "", true},
	} {
		s := &Session{c.word}
		for _, a := range []string{`{"agent_status":"working"}`, `{"agent_status":"done"}`} {
			for _, name := range []string{"build-a", "build-a-done"} {
				if state, look := AgentState(agent(t, a), name, s); state != c.state || look != c.look {
					t.Errorf("AgentState(%s, %q, %q) = %q, %v; want %q, %v", a, name, c.word, state, look, c.state, c.look)
				}
			}
		}
		for _, name := range []string{"build-a", "build-a-done"} {
			if state, look := AgentState(nil, name, s); state != Empty || !look {
				t.Errorf("AgentState(nil, %q, %q) = %q, %v; want %q, true", name, c.word, state, look, Empty)
			}
		}
	}
}

// TestStateWords pins each state's text as panes.py writes it, and the "-" a record with no name
// and a workspace with no label show, since the tests above compare against these constants. If
// one is renamed, the views and callers that match the text see a word they do not know, and this
// goes red.
func TestStateWords(t *testing.T) {
	for got, want := range map[string]string{
		Empty: "EMPTY", Working: "working", Waiting: "WAITING", Idle: "idle", Retired: "retired",
		Unknown: "unknown", notString: "",
	} {
		if got != want {
			t.Errorf("a state reads %q, want %q", got, want)
		}
	}
	if noName != "-" || noLabel != "-" {
		t.Errorf("noName is %q and noLabel %q, want - for both", noName, noLabel)
	}
}
