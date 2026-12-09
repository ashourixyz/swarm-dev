package optimise

import (
	"strings"
	"testing"
	"time"
)

// If SessionWork counts a gap longer than workGap as work, an entry before the window, or a tool
// result, a sidechain's prompt, a meta entry or one Claude Code writes itself as a turn, this goes red.
func TestSessionWork(t *testing.T) {
	ts := func(minutesAgo int) string {
		return testNow.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339Nano)
	}
	user := func(minutesAgo int, extra, content string) string {
		return `{"type":"user","timestamp":"` + ts(minutesAgo) + `"` + extra + `,"message":{"role":"user","content":` + content + `}}`
	}
	asst := func(minutesAgo int) string {
		return `{"type":"assistant","timestamp":"` + ts(minutesAgo) + `","message":{"content":[{"type":"text","text":"ok"}]}}`
	}
	log := []string{
		user(200, "", `"before the window"`), asst(199),
		user(100, "", `"a typed prompt"`), // a turn
		asst(97),                          // 3 min of work
		user(96, "", `[{"type":"tool_result","content":"x"}]`),
		user(95, `,"isSidechain":true`, `"a subagent's prompt"`),
		user(94, `,"isMeta":true`, `"meta"`),
		user(93, "", `"<task-notification> done"`),
		asst(92), // 5 min from 97, a minute at a time: work
		user(60, "", `[{"type":"text","text":"a pasted prompt"}]`), // a turn, after a 32 min wait
		asst(58), // 2 min of work
		`not json "timestamp"`, `{"timestamp":"not a time"}`,
	}
	got := SessionWork(log, testNow.Add(-150*time.Minute))
	if want := (Work{Minutes: 10, Turns: 2, Logs: 1}); got != want {
		t.Errorf("SessionWork: %+v, want %+v", got, want)
	}
	if got := SessionWork(log, testNow); got != (Work{}) {
		t.Errorf("SessionWork with every entry before the window: %+v, want no work and no log", got)
	}
}

// If a lead with no session log in the window reads as a lead that did nothing (0%), or the row shows
// with no log of anyone's to read, this goes red.
func TestLeadShareUnmeasured(t *testing.T) {
	got := lines(Findings(Input{Now: testNow, AgentWork: Work{Minutes: 40, Logs: 2}}))
	want := "1. lead share: no session log of the lead's has an entry in 30 days, so its share of the agents' 40 working min is unknown."
	if got != want {
		t.Errorf("no lead log: %q, want %q", got, want)
	}
	if got := Findings(Input{Now: testNow}); len(got) != 0 {
		t.Errorf("no log at all: %v, want no row", got)
	}
	if !strings.Contains(lines(Findings(Input{Now: testNow, LeadWork: Work{Minutes: 5, Turns: 1, Logs: 1}})),
		"against 0 min for the agents (no agent's session log has an entry in the window): 100%") {
		t.Errorf("no agent log: %q, want the agents' 0 said to be no log", lines(Findings(Input{Now: testNow, LeadWork: Work{Minutes: 5, Turns: 1, Logs: 1}})))
	}
}
