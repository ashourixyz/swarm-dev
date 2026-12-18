package bgtasks

import (
	"errors"
	"strings"
	"testing"
)

// betweenTurnEnd is the assistant entry that ends a turn, after the agent launched its background tasks.
const betweenTurnEnd = `{"type":"assistant","message":{"content":[{"type":"text","text":"waiting on the watch"}],"stop_reason":"end_turn"}}`

// betweenCheckIn is a check-in on background task bw: a notice with no <status>, which ends nothing.
const betweenCheckIn = `{"type":"user","message":{"content":"<task-notification>\n<task-id>bw</task-id>\n</task-notification>"}}`

// betweenWatch is a conductor's log as it ends its turn on its own background swarm.sh watch.
var betweenWatch = []string{
	bashCall("w", 200, "unset SWARM_PROJECT; swarm.sh watch --epic e"),
	launch("w", "bw", 200, "/tmp/x/tasks/bw.output"),
}

// betweenLog is lines then the turn's end.
func betweenLog(lines ...string) []string {
	return append(append([]string{}, lines...), betweenTurnEnd)
}

// If Between stops telling a swarm.sh watch from other work, or herdr's stale idle from a turn the log
// shows under way, a conductor that ended its turn on its own watch reads busy for hours (issue 1502),
// or one mid-turn reads idle and is prompted or closed: one case goes red.
func TestBetweenTurns(t *testing.T) {
	held := map[string]bool{"/tmp/x/tasks/bw.output": true, "/tmp/x/tasks/bm.output": true}
	test := []string{bashCall("m", 5, "make test TESTS=tests/x_test.sh"), launch("m", "bm", 5, "/tmp/x/tasks/bm.output")}
	tests := []struct {
		name   string
		status string
		held   map[string]bool
		lines  []string
		want   bool
	}{
		{"a turn that ended with only a swarm.sh watch live is between turns", "done", held, betweenLog(betweenWatch...), true},
		{"herdr idle reads the same as done", "idle", held, betweenLog(betweenWatch...), true},
		{"herdr working is never between turns", "working", held, betweenLog(betweenWatch...), false},
		{"herdr blocked is never between turns", "blocked", held, betweenLog(betweenWatch...), false},
		{"a live make test keeps it busy", "done", held, betweenLog(test...), false},
		{"a make test beside the watch keeps it busy", "done", held, betweenLog(append(append([]string{}, betweenWatch...), test...)...), false},
		{"a make test whose output file no process holds has ended", "done", map[string]bool{"/tmp/x/tasks/bm.output": false}, betweenLog(test...), true},
		{"a make test hung for hours still keeps it busy", "done", held, betweenLog(bashCall("m", 600, "make test"), launch("m", "bm", 600, "/tmp/x/tasks/bm.output")), false},
		{"a make test notified before the turn ended has ended", "done", held,
			betweenLog(append(append([]string{}, betweenWatch...), bashCall("m", 5, "make test"), launch("m", "bm", 5, ""), notice("bm", "<status>completed</status>"))...), true},
		{"an async subagent keeps it busy", "done", nil, betweenLog(result("a", 5, `{"status":"async_launched","agentId":"ag1"}`)), false},
		{"no live task: the turn's end and herdr's done answer", "done", nil, betweenLog(), true},
		{"a check-in after the turn's end ends nothing", "done", held, append(betweenLog(betweenWatch...), betweenCheckIn), true},
		{"a system entry after the turn's end is passed over", "done", held, append(betweenLog(betweenWatch...), `{"type":"system","subtype":"turn_duration"}`), true},
		{"a prompt after the turn's end is a turn under way, herdr's idle stale", "idle", held,
			append(betweenLog(betweenWatch...), `{"type":"user","message":{"content":"From the lead: go"}}`), false},
		{"a notice that ends a task starts a turn", "done", held, append(betweenLog(betweenWatch...), notice("bw", "<status>completed</status>")), false},
		{"a tool call waiting on its result is a turn under way", "done", held,
			append(append([]string{}, betweenWatch...), `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"f","name":"Bash"}],"stop_reason":"tool_use"}}`), false},
		{"Claude Code's synthetic message ends no turn", "done", held,
			append(append([]string{}, betweenWatch...), `{"type":"assistant","message":{"model":"<synthetic>","stop_reason":"end_turn"}}`), false},
		{"a subagent's turn end is not the agent's", "done", held,
			append(append([]string{}, betweenWatch...), `{"type":"assistant","isSidechain":true,"message":{"stop_reason":"end_turn"}}`), false},
		{"an empty log shows no turn's end", "done", nil, nil, false},
		{"a background swarm.sh merge keeps it busy, as it still waits for CI on main", "done", held,
			betweenLog(bashCall("g", 5, "swarm.sh merge --board https://github.com/o/r/pull/1"), launch("g", "bw", 5, "/tmp/x/tasks/bw.output")), false},
		{"a wait-pr is a wait", "done", held, betweenLog(bashCall("p", 5, "swarm.sh wait-pr --head abc https://github.com/o/r/pull/1"), launch("p", "bw", 5, "/tmp/x/tasks/bw.output")), true},
		{"an attachment's notice that ends a task starts a turn", "done", held,
			append(betweenLog(betweenWatch...), `{"type":"attachment","attachment":{"prompt":"<task-notification><task-id>bw</task-id><status>completed</status></task-notification>"}}`), false},
		{"a prompt queued while it was busy (a queued_command attachment) is a turn under way", "idle", held,
			append(betweenLog(betweenWatch...), `{"type":"attachment","attachment":{"type":"queued_command","prompt":"From the lead: go"}}`), false},
		{"an attachment's check-in ends nothing", "done", held,
			append(betweenLog(betweenWatch...), `{"type":"attachment","attachment":{"prompt":"<task-notification><task-id>bw</task-id></task-notification>"}}`), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Between(tc.lines, tc.status, &heldRunner{held: tc.held})
			if err != nil || got != tc.want {
				t.Fatalf("Between = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
}

// Where Scan gives an error, so does Between, and it is not between turns. If Between swallowed it, a
// log the Python could not read would pass as between turns.
func TestBetweenScanError(t *testing.T) {
	got, err := Between(betweenLog(`{"type":"user","message":"taskId"}`), "done", &heldRunner{})
	if got || !errors.Is(err, ErrNoGet) {
		t.Fatalf("Between = %v, %v; want false, ErrNoGet", got, err)
	}
}

// If Stopped lets a live task through, a conductor's wait --idle returns while the conductor still
// waits on its own watch or test run; if it stops reading the turn's end or herdr's status, it returns
// mid-turn; if it counts an ended task as live, a conductor stopped at an empty prompt holds wait
// --idle for the hour (2026-12-09). One case goes red.
func TestStopped(t *testing.T) {
	held := map[string]bool{"/tmp/x/tasks/bw.output": true}
	tests := []struct {
		name   string
		status string
		held   map[string]bool
		lines  []string
		want   bool
	}{
		{"a turn that ended with no task live has stopped", "done", nil, betweenLog(), true},
		{"herdr idle reads the same as done", "idle", nil, betweenLog(), true},
		{"herdr working has not stopped", "working", nil, betweenLog(), false},
		{"a live swarm.sh watch, which Between lets through, keeps it waiting", "done", held, betweenLog(betweenWatch...), false},
		{"a watch whose output file no process holds has ended", "done", map[string]bool{"/tmp/x/tasks/bw.output": false}, betweenLog(betweenWatch...), true},
		{"a watch notified before the turn ended has ended", "done", held,
			betweenLog(append(append([]string{}, betweenWatch...), notice("bw", "<status>completed</status>"))...), true},
		{"a task with no output file named is live", "done", nil, betweenLog(bashCall("m", 5, "make test"), launch("m", "bm", 5, "")), false},
		{"a prompt after the turn's end is a turn under way", "idle", nil,
			append(betweenLog(), `{"type":"user","message":{"content":"From the lead: go"}}`), false},
		{"an empty log shows no turn's end", "done", nil, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Stopped(tc.lines, tc.status, &heldRunner{held: tc.held})
			if err != nil || got != tc.want {
				t.Fatalf("Stopped = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
}

// BetweenWhy names which of Between's rules fails, so tidy can say why it keeps a pane. If it named a
// merge as another task, or the other way round, or put herdr's status or the turn's end after the
// tasks, a row goes red; if it stopped matching Between, the last check does. If it asked about an
// output file past the first task that keeps the agent busy, the asked check goes red.
func TestBetweenWhy(t *testing.T) {
	held := map[string]bool{"/tmp/x/tasks/bw.output": true, "/tmp/x/tasks/bg.output": true, "/tmp/x/tasks/bm.output": true}
	merge := []string{bashCall("g", 5, "swarm.sh merge https://github.com/o/r/pull/1"), launch("g", "bg", 5, "/tmp/x/tasks/bg.output")}
	test := []string{bashCall("m", 5, "make test"), launch("m", "bm", 5, "/tmp/x/tasks/bm.output")}
	ended := map[string]bool{"/tmp/x/tasks/bg.output": false}
	tests := []struct {
		name, status string
		held         map[string]bool
		lines        []string
		want         string
		asked        []string
	}{
		{"only a watch live", "done", held, betweenLog(betweenWatch...), "", nil},
		{"no task live", "idle", held, betweenLog(), "", nil},
		{"herdr working", "working", held, betweenLog(merge...), BetweenWhyHerdr, nil},
		{"a turn under way", "done", held, append(append([]string{}, merge...), betweenCheckIn), BetweenWhyTurn, nil},
		{"a live merge", "done", held, betweenLog(merge...), BetweenWhyMerge, []string{"/tmp/x/tasks/bg.output"}},
		{"a live make test", "done", held, betweenLog(test...), BetweenWhyTask, []string{"/tmp/x/tasks/bm.output"}},
		{"a watch, then a merge, then a test: the merge is named", "done", held,
			betweenLog(append(append(append([]string{}, betweenWatch...), merge...), test...)...), BetweenWhyMerge, []string{"/tmp/x/tasks/bg.output"}},
		{"a test before a merge: the test is named", "done", held,
			betweenLog(append(append([]string{}, test...), merge...)...), BetweenWhyTask, []string{"/tmp/x/tasks/bm.output"}},
		{"a merge whose output file no process holds has ended", "done", ended, betweenLog(merge...), "", []string{"/tmp/x/tasks/bg.output"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &heldRunner{held: tc.held}
			got, err := BetweenWhy(tc.lines, tc.status, r)
			if err != nil || got != tc.want || strings.Join(r.asked, " ") != strings.Join(tc.asked, " ") {
				t.Fatalf("BetweenWhy = %q, %v, asked %q; want %q, nil, asked %q", got, err, r.asked, tc.want, tc.asked)
			}
			if yes, _ := Between(tc.lines, tc.status, &heldRunner{held: tc.held}); yes != (tc.want == "") {
				t.Fatalf("Between = %v where BetweenWhy = %q", yes, got)
			}
		})
	}
	if _, err := BetweenWhy(betweenLog(`{"type":"user","message":"taskId"}`), "done", &heldRunner{}); !errors.Is(err, ErrNoGet) {
		t.Fatalf("BetweenWhy on a log Scan errors on: %v; want ErrNoGet", err)
	}
}

// If BetweenPast stops letting a tell through a task launched past seconds or more ago, lets one through
// sooner, lets one through mid-turn, or Between starts letting the same old task through (a close would
// kill it), a case goes red.
func TestBetweenPast(t *testing.T) {
	held := map[string]bool{"/tmp/x/tasks/bm.output": true}
	task := func(minutes int) []string {
		return []string{bashCall("m", minutes, "gh pr checks --watch"), launch("m", "bm", minutes, "/tmp/x/tasks/bm.output")}
	}
	const past = 105 * 60
	tests := []struct {
		name               string
		lines              []string
		wantPast, wantBusy bool
	}{
		{"a turn over with a task past stall_minutes: the tell delivers", betweenLog(task(105)...), true, false},
		{"a task under stall_minutes: the tell waits", betweenLog(task(104)...), false, false},
		{"a turn under way with an old task: the tell waits", append(task(600), betweenCheckIn), false, false},
		{"an old task beside a watch: the tell delivers", betweenLog(append(append([]string{}, betweenWatch...), task(600)...)...), true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BetweenPast(tc.lines, "done", &heldRunner{held: held}, now, past)
			if err != nil || got != tc.wantPast {
				t.Fatalf("BetweenPast = %v, %v; want %v, nil", got, err, tc.wantPast)
			}
			if b, err := Between(tc.lines, "done", &heldRunner{held: held}); err != nil || b != tc.wantBusy {
				t.Fatalf("Between = %v, %v; want %v, nil: it keeps any live task busy at any age", b, err, tc.wantBusy)
			}
		})
	}
}
