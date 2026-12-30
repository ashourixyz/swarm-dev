package statusagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// rowsOf is Report over in with every row shown: its count line, and each other line by its agent's name.
func rowsOf(t *testing.T, in Input) (string, map[string]string) {
	t.Helper()
	in.All = true
	got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in)
	if err != nil {
		t.Fatal(err)
	}
	count, rest, _ := strings.Cut(got, "\n")
	rows := map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(rest, "\n"), "\n") {
		name, text, _ := strings.Cut(strings.TrimSpace(l), " ")
		rows[name] = strings.TrimSpace(text)
	}
	return count, rows
}

// Each state's row text, the session's word over herdr's where agents.tsv records one, then the count
// line, where only idle and done are quiet. If a text changed, a state fell through to another's, an
// older agents.tsv line of a reused name won, or gone, unknown or auth counted as quiet, this goes red.
func TestRowsTextOfEachState(t *testing.T) {
	const idle = "idle: finished, or waiting for its next step"
	cases := []struct {
		name, herdr, sid, session, want string // herdr "": no agent in the pane; session "": not in Claude's list
	}{
		{"never", "", "", "", "EMPTY: no agent started in this pane; close it"},
		{"busy", "done", "s1", `"busy"`, "working"},
		{"idle", "working", "s2", `"idle"`, idle},
		{"waiter", "idle", "s3", `"waiting","waitingFor":"input"`, "WAITING on input: herdr agent read waiter"},
		{"lost", "idle", "s4", "", "gone: session ended"},
		{"odd", "working", "s5", `"compacting"`, "unknown: no session state"},
		{"authed", "idle", "s6", `"idle"`, "auth: its login expired; run /login, then /swarm-dev:swarm tells it to resume"},
		{"re-done", "idle", "", "", "done (retired)"},
		{"cx", "blocked", "-", "", "WAITING on a question: herdr agent read cx"},
		{"mute", "null", "-", "", "unknown"},
		{"other", "starting", "-", "", "starting"},
	}
	var records, agents, log, sessions, live []string
	log = append(log, "2026-10-13\tcode\tidle\tclaude\topus\thigh\ts1") // idle's older line: a busy session
	for _, c := range cases {
		pane := "w:" + c.name
		records, live = append(records, pane+" "+c.name), append(live, pane)
		if c.herdr != "" {
			agents = append(agents, strings.Replace(`{"pane_id":"`+pane+`","name":"`+c.name+`","agent_status":"`+c.herdr+`"}`, `"null"`, "null", 1))
		}
		if c.sid != "" {
			log = append(log, "2026-10-13\tcode\t"+c.name+"\tclaude\topus\thigh\t"+c.sid)
		}
		if c.session != "" {
			sessions = append(sessions, `{"sessionId":"`+c.sid+`","status":`+c.session+`}`)
		}
	}
	in := project(t, strings.Join(records, "\n")+"\n", strings.Join(agents, ","), live...)
	in.Sessions = "[" + strings.Join(sessions, ",") + "]"
	if err := os.WriteFile(in.Log, []byte(strings.Join(log, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	expired, err := os.ReadFile("../../tests/fixtures/login-expired.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(in.Projects, "p"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in.Projects, "p", "s6.jsonl"), expired, 0o600); err != nil {
		t.Fatal(err)
	}
	count, rows := rowsOf(t, in)
	for _, c := range cases {
		if got, _, _ := strings.Cut(rows[c.name], "  ["); got != c.want {
			t.Errorf("%s's row is %q; want %q", c.name, got, c.want)
		}
	}
	if want := "Agents: 9 need a look or are working, 2 idle or done"; count != want {
		t.Errorf("the count line is %q; want %q", count, want)
	}
	in.Sessions = "" // claude could not list
	if _, rows = rowsOf(t, in); !strings.HasPrefix(rows["busy"], "unknown: no session state  [") {
		t.Errorf("with no session list busy's row is %q; want unknown: no session state", rows["busy"])
	}
}

// Two projects under one herdr each have an agent s1, b's listed first: each row ends in its own pane,
// workspace and tab. herdr's agent entry for s3 has neither, so its row takes both from the pane list.
// With the workspace and tab lists failed, the workspace is - and the tab its record's name with its id.
// If a report took any project's s1, dropped the pane list's ids, or lost the fallback, a row goes red.
func TestRowsLabels(t *testing.T) {
	const (
		agents = `{"result":{"agents":[{"name":"s1","agent_status":"working","pane_id":"w2:p1","tab_id":"w2:t1","workspace_id":"w2"},` +
			`{"name":"s1","agent_status":"working","pane_id":"w1:p1","tab_id":"w1:t1","workspace_id":"w1"},` +
			`{"name":"s3","agent_status":"working","pane_id":"w1:p3"}]}}`
		live = `{"result":{"panes":[{"pane_id":"w2:p1","tab_id":"w2:t1","workspace_id":"w2"},{"pane_id":"w1:p1"},` +
			`{"pane_id":"w1:p3","tab_id":"w1:t2","workspace_id":"w1"}]}}`
		workspaces = `{"result":{"workspaces":[{"workspace_id":"w1","label":"a · e1"},{"workspace_id":"w2","label":"b · e2"}]}}`
		tabs       = `{"result":{"tabs":[{"tab_id":"w1:t1","label":"e1"},{"tab_id":"w1:t2","label":"e1-2"},{"tab_id":"w2:t1","label":"e2-2"}]}}`
	)
	a, b := []string{"w1:p1 s1", "w1:p3 s3"}, []string{"w2:p1 s1"}
	for _, c := range []struct {
		name, workspaces, tabs string
		records                []string
		want                   map[string]string
	}{
		{"a", workspaces, tabs, a, map[string]string{"s1": "pane w1:p1, workspace a · e1, tab e1", "s3": "pane w1:p3, workspace a · e1, tab e1-2"}},
		{"b", workspaces, tabs, b, map[string]string{"s1": "pane w2:p1, workspace b · e2, tab e2-2"}},
		{"a with both lists failed", "", "", a, map[string]string{"s1": "pane w1:p1, workspace -, tab t1 (w1:t1)", "s3": "pane w1:p3, workspace -, tab t1 (w1:t2)"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var own []string
			for _, r := range c.records {
				pane, _, _ := strings.Cut(r, " ")
				own = append(own, pane)
			}
			in := project(t, strings.Join(c.records, "\n")+"\n", "", own...)
			if err := os.Rename(filepath.Join(in.State, "ta"), filepath.Join(in.State, "t1")); err != nil {
				t.Fatal(err)
			}
			in.Agents, in.Panes, in.Workspaces, in.Tabs = agents, live, c.workspaces, c.tabs
			_, rows := rowsOf(t, in)
			if len(rows) != len(c.want) {
				t.Errorf("rows %q; want %d", rows, len(c.want))
			}
			for name, want := range c.want {
				if got := rows[name]; got != "working  ["+want+"]" {
					t.Errorf("%s's row is %q; want working  [%s]", name, got, want)
				}
			}
		})
	}
}
