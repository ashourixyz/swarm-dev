package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// whereTestAgents is herdr's agent list: another project's s1 first, then this project's s1.
const whereTestAgents = `{"result":{"agents":[{"name":"s1","pane_id":"w2:p1"},` +
	`{"name":"s1","pane_id":"w1:p1","workspace_id":"w1","tab_id":"w1:t1"}]}}`

// whereTestHerdr answers where's four lists from lists, a missing one failing, and logs each read
// with its bound.
type whereTestHerdr struct {
	lists map[string]string
	reads *[]string
}

func (h whereTestHerdr) read(list string, bound time.Duration) ([]byte, error) {
	*h.reads = append(*h.reads, list+" "+bound.String())
	v, ok := h.lists[list]
	if !ok {
		return nil, errors.New("herdr " + list + " list failed")
	}
	return []byte(v), nil
}
func (h whereTestHerdr) Agents(b time.Duration) ([]byte, error)     { return h.read("agent", b) }
func (h whereTestHerdr) Panes(b time.Duration) ([]byte, error)      { return h.read("pane", b) }
func (h whereTestHerdr) Workspaces(b time.Duration) ([]byte, error) { return h.read("workspace", b) }
func (h whereTestHerdr) Tabs(b time.Duration) ([]byte, error)       { return h.read("tab", b) }

// whereTestOwn is a `_next-reads report` arm that prints an own record for each pane and exits code.
func whereTestOwn(code int, panes ...string) nextArmsRunner {
	return func(stdout io.Writer, args ...string) int {
		if !slices.Equal(args, []string{nextArmsReportKind}) {
			return 9
		}
		for _, p := range panes {
			_, _ = io.WriteString(stdout, nextArmsOwn+"\t"+p+"\n")
		}
		return code
	}
}

// whereTestRun runs whereRun with args in a project whose tab record t1 holds w1:p1, and gives the
// exit code, stdout, stderr and the herdr reads it made.
func whereTestRun(t *testing.T, lists map[string]string, own nextArmsRunner, env map[string]string, args ...string) (int, string, string, []string) {
	t.Helper()
	root := t.TempDir()
	state := filepath.Join(root, ".swarm", "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "t1"), []byte("w1:p1 s1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	var reads []string
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: root}}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	code := whereRun(c, whereTestHerdr{lists: lists, reads: &reads}, own, lookup)
	return code, out.String(), errs.String(), reads
}

// whereTestLists is every list herdr gives: the agents, w1:p1's pane, w1's workspace and tab labels.
func whereTestLists() map[string]string {
	return map[string]string{
		"agent":     whereTestAgents,
		"pane":      `{"result":{"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1","workspace_id":"w1"}]}}`,
		"workspace": `{"result":{"workspaces":[{"workspace_id":"w1","label":"proj · e1"}]}}`,
		"tab":       `{"result":{"tabs":[{"tab_id":"w1:t1","label":"e1"}]}}`,
	}
}

// TestWhereLine pins where's line for this project's agent, its name cut as agent_name cuts it, and its
// reads: the agent list, then the pane, workspace and tab lists, each once and under 10 s. If where
// prints the name as given, S1 prints S1. If it takes another project's agent of the name, the pane is
// w2:p1. If it reads a list twice, or out of order, the reads differ.
func TestWhereLine(t *testing.T) {
	code, out, errs, reads := whereTestRun(t, whereTestLists(), whereTestOwn(0, "w1:p1"), nil, "S1")
	if code != 0 || out != "s1: pane w1:p1, workspace proj · e1, tab e1\n" || errs != "" {
		t.Errorf("where S1 = %d, %q, %q; want 0 and s1's line", code, out, errs)
	}
	want := []string{"agent 10s", "pane 10s", "workspace 10s", "tab 10s"}
	if !slices.Equal(reads, want) {
		t.Errorf("where's reads = %q; want %q", reads, want)
	}
}

// TestWhereNameBytes pins the cut per byte, as bash's agent_name names an agent when it starts it: é is
// two bytes, so Café1 is caf--1. If where cuts per code point (report.AgentName), it looks for caf-1
// and finds no agent.
func TestWhereNameBytes(t *testing.T) {
	lists := whereTestLists()
	lists["agent"] = `{"result":{"agents":[{"name":"caf--1","pane_id":"w1:p1","tab_id":"w1:t1"}]}}`
	code, out, errs, _ := whereTestRun(t, lists, whereTestOwn(0, "w1:p1"), nil, "Café1")
	if code != 0 || out != "caf--1: pane w1:p1, workspace proj · e1, tab e1\n" {
		t.Errorf("where Café1 = %d, %q, %q; want 0 and caf--1's line", code, out, errs)
	}
}

// TestWhereFailedLists pins a pane, workspace and tab list herdr did not give: each reads as empty, so
// the workspace is - and the tab its record's name with the agent list's tab id. If where fails on one
// of them, it exits 1.
func TestWhereFailedLists(t *testing.T) {
	lists := map[string]string{"agent": whereTestAgents}
	code, out, _, _ := whereTestRun(t, lists, whereTestOwn(0, "w1:p1"), nil, "s1")
	if code != 0 || out != "s1: pane w1:p1, workspace -, tab t1 (w1:t1)\n" {
		t.Errorf("where with only the agent list = %d, %q; want 0 and the record's tab", code, out)
	}
}

// TestWhereBound pins SWARM_WHERE_HERDR_WAIT: a whole number of at least 1 sets every read's bound, and
// anything else leaves 10 s. If where ignores it, the 3 reads 10 s. If it takes 0, a leading zero or a
// word, those read under it.
func TestWhereBound(t *testing.T) {
	for v, want := range map[string]string{"3": "3s", "12": "12s", "0": "10s", "03": "10s", "x": "10s", "-1": "10s", "": "10s"} {
		_, _, _, reads := whereTestRun(t, whereTestLists(), whereTestOwn(0, "w1:p1"),
			map[string]string{whereWaitEnv: v}, "s1")
		if len(reads) != 4 || reads[0] != "agent "+want || reads[3] != "tab "+want {
			t.Errorf("SWARM_WHERE_HERDR_WAIT=%q: reads %q; want each under %s", v, reads, want)
		}
	}
}

// TestWhereFails pins where's dies, each with exit 1 after reading the agent list alone: if where
// reads another list before it knows the agent is this project's, the reads differ; if it takes own
// panes that could not be read as none, the own case says no agent called s1.
func TestWhereFails(t *testing.T) {
	notObjects := map[string]string{"agent": `{"result":{"agents":[7]}}`}
	cases := []struct {
		name  string
		lists map[string]string
		own   nextArmsRunner
		args  []string
		want  string
		reads int
	}{
		{"no agent", whereTestLists(), whereTestOwn(0, "w1:p1"), nil, "swarm: where: " + whereUsage, 0},
		{"two agents", whereTestLists(), whereTestOwn(0, "w1:p1"), []string{"a", "b"}, "swarm: where: " + whereUsage, 0},
		{"no agent list", map[string]string{}, whereTestOwn(0, "w1:p1"), []string{"s1"}, "swarm: where: herdr gave no agent list", 1},
		{"not JSON", map[string]string{"agent": "nope"}, whereTestOwn(0, "w1:p1"), []string{"s1"},
			"swarm: where: herdr gave an agent list that is not JSON", 1},
		{"another project's", whereTestLists(), whereTestOwn(0, "w9:p9"), []string{"s1"},
			"swarm: where: herdr lists no agent called s1 in this project's panes", 1},
		{"no list of objects", notObjects, whereTestOwn(0, "w1:p1"), []string{"s1"},
			"swarm: where: herdr gave a list swarm.sh could not read", 1},
		{"own unread", whereTestLists(), whereTestOwn(1, "w1:p1"), []string{"s1"},
			"swarm: where: " + whereOwnUnset + "_next-reads report exited 1", 1},
	}
	for _, tc := range cases {
		code, out, errs, reads := whereTestRun(t, tc.lists, tc.own, nil, tc.args...)
		if code != 1 || out != "" || errs != tc.want+"\n" || len(reads) != tc.reads {
			t.Errorf("%s: where = %d, %q, %q, reads %q; want 1, nothing, %q and %d read(s)",
				tc.name, code, out, errs, reads, tc.want, tc.reads)
		}
	}
}
