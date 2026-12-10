package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tidyState writes a tab record folder with one file per tab, each holding its lines, and returns it.
func tidyState(t *testing.T, tabs map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range tabs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// tidyLists is herdr's agent list holding agents, and its pane list holding a pane for each id.
func tidyLists(agents string, ids ...string) (string, string) {
	ps := make([]string, len(ids))
	for i, id := range ids {
		ps[i] = `{"pane_id":"` + id + `"}`
	}
	return `{"result":{"agents":[` + agents + `]}}`, `{"result":{"panes":[` + strings.Join(ps, ",") + `]}}`
}

// tidyRun runs _tidy-panes <state> <me> with own as the project's panes and the two lists on stdin,
// as tidy_panes hands them over.
func tidyRun(t *testing.T, own, state, agents, panes, me string) result {
	t.Helper()
	t.Setenv(envOwn, own)
	return runFixture(t, handoff("", ""), agents+stdinListsSep+panes, "_tidy-panes", state, me)
}

// The panes tidy lists, and the ones it must never list. If the -done check moved before herdr's
// working or blocked, w:4 or w:5 would be listed. If herdr's done read as retired, w:7 would be. If
// the pane list or own_panes stopped bounding the list, w:8 or w:9 would be, and if the pane tidy
// runs in were not kept, w:1 would be. If herdr's empty name stopped falling back to the record's,
// w:6's row would name no one. Any of these turns the output red.
func TestTidyPanesLists(t *testing.T) {
	state := tidyState(t, map[string]string{
		"ta":      "w:1 lead\nw:2 tb\nw:3 tc\nw:4 td\n",
		"tb":      "w:5 te\nw:6 tf-done\nw:7 tg\nw:8 th\nw:2 again\n",
		".hidden": "w:10 x\n",
		"tc.tmp":  "w:11 x\n",
	})
	agents, panes := tidyLists(`{"pane_id":"w:3","name":"tc-done","agent_status":"idle"},`+
		`{"pane_id":"w:4","name":"td-done","agent_status":"working"},`+
		`{"pane_id":"w:5","name":"te-done2","agent_status":"blocked"},`+
		`{"pane_id":"w:6","name":"","agent_status":"idle"},`+
		`{"pane_id":"w:7","name":"tg","agent_status":"done"},`+
		`{"pane_id":"w:12","name":"tz-done","agent_status":"idle"}`,
		"w:1", "w:2", "w:3", "w:4", "w:5", "w:6", "w:7", "w:9", "w:10", "w:11", "w:12")
	got := tidyRun(t, "w:1 w:2 w:3 w:4 w:5 w:6 w:7 w:8 w:9 w:10 w:11", state, agents, panes, "w:1")
	want := "w:2\ttb\tempty: no agent started\tta\n" +
		"w:3\ttc-done\tretired\tta\n" +
		"w:6\ttf-done\tretired\ttb\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("_tidy-panes: code %d, stdout %q, stderr %q, writes %v; want 0, %q, nothing, none",
			got.code, got.stdout, got.stderr, got.writes, want)
	}
}

// Lists tidy_panes.py raised on, so tidy closes nothing and dies. If a bad list read as an empty one,
// or as no agents, the run would exit 0 and list w:2 or nothing, and a row goes red. The lists it
// read as no entries (an empty object or string under result) list w:2 as empty.
func TestTidyPanesBadLists(t *testing.T) {
	state := tidyState(t, map[string]string{"ta": "w:2 tb\n"})
	_, livePanes := tidyLists("", "w:2")
	goodAgents, _ := tidyLists("")
	for _, c := range []struct {
		name, agents, panes, why string
	}{
		{"agents not JSON", "herdr: no server", livePanes, "herdr's agent list: "},
		{"agents with no result.agents", `{"result":{}}`, livePanes, "herdr's agent list has no result.agents"},
		{"agents a list at the top", `[]`, livePanes, "herdr's agent list has no result.agents"},
		{"agents null", `{"result":{"agents":null}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"agents an object with keys", `{"result":{"agents":{"a":1}}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"agents a string", `{"result":{"agents":"x"}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"an agent that is no object", `{"result":{"agents":["w:2"]}}`, livePanes, "herdr's agent list holds an agent that is no object"},
		{"an agent's pane_id a list", `{"result":{"agents":[{"pane_id":[]}]}}`, livePanes, "herdr's agent list holds a pane_id that is a list or an object"},
		{"panes not JSON", goodAgents, "", "herdr's pane list: "},
		{"panes null", goodAgents, `{"result":{"panes":null}}`, "herdr's pane list has no list under result.panes"},
		{"a pane with no pane_id", goodAgents, `{"result":{"panes":[{}]}}`, "herdr's pane list holds a pane with no pane_id"},
		{"a pane that is no object", goodAgents, `{"result":{"panes":["w:2"]}}`, "herdr's pane list holds a pane that is no object"},
		{"a pane_id an object", goodAgents, `{"result":{"panes":[{"pane_id":{}}]}}`, "herdr's pane list holds a pane_id that is a list or an object"},
	} {
		got := tidyRun(t, "w:2", state, c.agents, c.panes, "w:1")
		if prefix := "swarm: _tidy-panes: " + c.why; got.code != 1 || got.stdout != "" ||
			!strings.HasPrefix(got.stderr, prefix) || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, nothing, one line starting %q",
				c.name, got.code, got.stdout, got.stderr, prefix)
		}
	}
	for _, empty := range []string{`{}`, `""`} {
		agents := `{"result":{"agents":` + empty + `}}`
		panes := `{"result":{"panes":[{"pane_id":"w:2"},{"pane_id":7},{"pane_id":null}]}}`
		got := tidyRun(t, "w:2", state, agents, panes, "w:1")
		if want := "w:2\ttb\tempty: no agent started\tta\n"; got.code != 0 || got.stdout != want {
			t.Errorf("agents %s: code %d, stdout %q, stderr %q; want 0 and %q", empty, got.code, got.stdout, got.stderr, want)
		}
	}
}

// An agent's name and status as tidy_panes.py read them: a falsy name falls back to the record's, and
// a truthy name that is no string fails, unless herdr has the agent working or blocked, where the
// Python returned before it read the name. A status that is a list or an object that is not empty
// fails, unless the name is retired. If the fallback or either failure went, a row goes red, and
// if a number or an empty list failed too, so does its row.
func TestTidyPanesAgentName(t *testing.T) {
	state := tidyState(t, map[string]string{"ta": "w:2 tb-done\n"})
	for _, c := range []struct {
		name, status string
		code         int
		stdout       string
	}{
		{"null", `"idle"`, 0, "w:2\ttb-done\tretired\tta\n"},
		{"0", `"idle"`, 0, "w:2\ttb-done\tretired\tta\n"},
		{"false", `"idle"`, 0, "w:2\ttb-done\tretired\tta\n"},
		{"[]", `"idle"`, 0, "w:2\ttb-done\tretired\tta\n"},
		{"5", `"idle"`, 1, ""},
		{"true", `"idle"`, 1, ""},
		{`["x"]`, `"idle"`, 1, ""},
		{"5", `"working"`, 0, ""},
		{"5", `"blocked"`, 0, ""},
		// The status as tidy_panes.py's dict lookup took it: a list or an object that is not empty
		// raised, unless the name read retired first; a number, true or an empty list did not.
		{`"tb"`, `{"state":"idle"}`, 1, ""},
		{`"tb"`, `["idle"]`, 1, ""},
		{`"tb-done"`, `{"state":"idle"}`, 0, "w:2\ttb-done\tretired\tta\n"},
		{`"tb"`, `7`, 0, ""},
		{`"tb"`, `true`, 0, ""},
		{`"tb"`, `[]`, 0, ""},
	} {
		agents, panes := tidyLists(`{"pane_id":"w:2","name":`+c.name+`,"agent_status":`+c.status+`}`, "w:2")
		got := tidyRun(t, "w:2", state, agents, panes, "")
		if got.code != c.code || got.stdout != c.stdout {
			t.Errorf("name %s, status %s: code %d, stdout %q, stderr %q; want %d and %q",
				c.name, c.status, got.code, got.stdout, got.stderr, c.code, c.stdout)
		}
	}
}

// If the entry ran with a wrong number of arguments, or with no panes handed over, it must stop in
// one line rather than guess: dropping either check, or listing a pane in its place, goes red.
func TestTidyPanesRefusals(t *testing.T) {
	t.Setenv(envOwn, "w:2")
	for _, args := range [][]string{{}, {"/s"}, {"/s", "{}", "{}", "w:1"}} {
		got := runFixture(t, handoff("", ""), "{}\x00{}", append([]string{"_tidy-panes"}, args...)...)
		// Written out here, not taken from tidy_panes.go, so a change there goes red.
		want := "swarm: _tidy-panes takes <state> <me>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_tidy-panes %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
	state := tidyState(t, map[string]string{"ta": "w:2 tb\n"})
	agents, panes := tidyLists("", "w:2")
	if err := os.Unsetenv(envOwn); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, handoff("", ""), agents+stdinListsSep+panes, "_tidy-panes", state, "w:1")
	want := "swarm: _tidy-panes: SWARM_OWN is not set, so this project's panes are not known\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Errorf("_tidy-panes with no panes handed over: code %d, stdout %q, stderr %q; want 1, nothing, %q",
			got.code, got.stdout, got.stderr, want)
	}
	// A stdin that holds one list, or three, is no pair to read, so tidy closes nothing: if the entry
	// took the first part as the agents and went on, it would list w:2 and exit 0.
	t.Setenv(envOwn, "w:2")
	for _, in := range []string{agents, agents + stdinListsSep + panes + stdinListsSep + panes} {
		got = runFixture(t, handoff("", ""), in, "_tidy-panes", state, "w:1")
		if prefix := "swarm: _tidy-panes: stdin held "; got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, prefix) {
			t.Errorf("_tidy-panes with stdin %q: code %d, stdout %q, stderr %q; want 1, nothing, a line starting %q",
				in, got.code, got.stdout, got.stderr, prefix)
		}
	}
}
