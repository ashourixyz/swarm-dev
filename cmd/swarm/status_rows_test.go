package main

// These tests run the status entry over status_test.go's fixture with panes herdr lists, so its Agents rows
// are drawn. internal/statusagents' tests hold the rows' rules.

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// statusRowsEntry runs the status entry with args on fx, and gives its stdout and its stderr.
func statusRowsEntry(t *testing.T, fx statusTestFx, args ...string) (string, string) {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", boardInRepo: true, agentNameMax: "32",
			env: statusArmsFrameEnv(fx.nextArmsFx), agentKinds: "code docs chore", noAgentStarts: noAgentTestStarts, backlog: "conduct-backlog", backlogSet: true,
			agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv", claudeProjects: fx.root + "/claude/projects",
			settings: []setting{{key: "merge", value: "human"}, {key: "question_minutes", value: "10"}, {key: "queue_minutes", value: "30"}}}}
	if code := statusRun(c, (&statusCmdCatch{}).catch, func(int) {}); code != 0 {
		t.Errorf("status %q exited %d; want 0; stderr:\n%s", args, code, errs.String())
	}
	return out.String(), errs.String()
}

// statusRowsLog is a conductor's session log: a background swarm.sh watch launched, then its turn's end.
const statusRowsLog = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"swarm.sh watch --epic e","run_in_background":true}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"started"}]},"toolUseResult":{"backgroundTaskId":"b1"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}
`

// If status draws its rows without a pane's text, claude's sessions or the session logs, a builder stopped at
// its usage limit reads as working, and so does a conductor that only waits. If it reads an agent list that is
// no JSON as an empty one, a herdr that broke reads as no agent open. Each goes red.
func TestStatusRows(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	closeTestWrite(t, fx.root+"/bin/herdr", strings.Replace(statusTestHerdr, `{"result":{"panes":[]}}`,
		`{"result":{"panes":[{"pane_id":"w:p1"},{"pane_id":"w:p2"}]}}`, 1))
	closeTestWrite(t, fx.root+"/bin/claude", "#!/bin/sh\necho '[{\"sessionId\":\"s1\",\"status\":\"busy\"}]'\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-1", "w:p1 conduct-e\n")
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-09\tconduct\tconduct-e\tclaude\topus\thigh\ts1\n")
	nextArmsWrite(t, fx.root+"/claude/projects/p/s1.jsonl", statusRowsLog)
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[{"name":"conduct-e","agent_status":"done","pane_id":"w:p1"},`+
		`{"name":"a2","agent_status":"working","pane_id":"w:p2"}]}}`)
	nextArmsWrite(t, fx.root+"/pane-w:p2.txt", "⏺ Working on it.\n❯ 1. Stop and wait for limit to reset\n  2. Wait here, then continue automatically\n")
	out, errs := statusRowsEntry(t, fx, "--all")
	for name, row := range map[string]string{
		"on the usage-limit dialog": "\n  a2         usage-limit  [pane w:p2, ",
		"between turns":             "\n  conduct-e  idle: between turns, only its own swarm.sh wait or watch runs  [pane w:p1, ",
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(out, row) {
				t.Errorf("status --all printed\n%s\nstderr:\n%s\nwant a row %q", out, errs, row)
			}
		})
	}
	t.Run("an agent list that is no JSON", func(t *testing.T) {
		nextArmsWrite(t, fx.root+"/agents.json", "not json\n")
		if out, errs := statusRowsEntry(t, fx); !strings.Contains(out, "\n  (herdr gave no agent list)\n") {
			t.Errorf("status printed\n%s\nstderr:\n%s\nwant it to say herdr gave no agent list", out, errs)
		}
	})
}
