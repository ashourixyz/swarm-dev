package main

// status's question: row under Waiting on you, read from the files wait --lead keeps, over status_test.go's
// fixture. The row's rules are internal/questionwaits'.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// statusQuestionSession is the session the agent on a prompt has on record.
const statusQuestionSession = "22222222-3333-4444-5555-666666666666"

// statusQuestionWork is an entry of the agent's own work at 2026-12-01 <hour>:00 UTC, as its session log holds it.
func statusQuestionWork(hour int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-12-01T%02d:00:00Z","message":{"model":"claude-opus","content":[]}}`+"\n", hour)
}

// If status looked for wait --lead's record of stops or its lines anywhere but where the poll keeps them, an
// agent whose question waits on the user would not be under Waiting on you, or would lose the exit its prompt:
// line named; if it did not read the agent's session log, an answered one would stay there: this goes red.
func TestStatusQuestion(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	const exit = "exit: the user answers it in pane w:p1, and turns manual mode off there"
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[{"name":"a1","agent_status":"blocked","pane_id":"w:p1"}]}}`)
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tconduct\ta1\tclaude\topus\thigh\t"+statusQuestionSession+"\n")
	log := fx.root + "/claude/projects/p/" + statusQuestionSession + ".jsonl"
	nextArmsWrite(t, log, statusQuestionWork(10))
	worked := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Unix()
	now := clock.Real().Unix()
	nextArmsWrite(t, fx.proj+"/.swarm/lead/stuck", fmt.Sprintf("a1\tw:p1\tblocked:%d\tprompt\t%d\t%d\n", worked, now, now-11*60))
	nextArmsWrite(t, fx.proj+"/.swarm/lead/seen", "prompt: a1 (prompt) waiting 10 min, "+exit+"\n")
	if r, want := fx.run(t), "\nWaiting on you\n  question: a1 waiting 11 min, "+exit+"\n"; !strings.Contains(r.out, want) {
		t.Errorf("status of an agent 11 minutes on a prompt printed\n%s\nwant in it\n%s", r.out, want)
	}
	nextArmsWrite(t, log, statusQuestionWork(10)+statusQuestionWork(11))
	if r := fx.run(t); strings.Contains(r.out, "question:") {
		t.Errorf("status of an agent that worked since its prompt printed\n%s\nwant no question: row", r.out)
	}
}
