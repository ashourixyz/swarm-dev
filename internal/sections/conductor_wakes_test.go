package sections

import (
	"fmt"
	"testing"
	"time"
)

// t0 is the stand-in session's first entry.
var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func at(secs int) string { return t0.Add(time.Duration(secs) * time.Second).Format(time.RFC3339) }

func prompt(secs int, text string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":%q}}`, at(secs), text)
}

// call is an assistant entry with one tool call; stop ends its turn.
func call(secs int, id string, read float64, tool, toolID, input string, stop bool) string {
	reason := "tool_use"
	if stop {
		reason = "end_turn"
	}
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"stop_reason":%q,"usage":{"cache_read_input_tokens":%v},"content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}`,
		at(secs), id, reason, read, toolID, tool, input)
}

func reply(secs int, id string, read float64) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"stop_reason":"end_turn","usage":{"cache_read_input_tokens":%v},"content":[{"type":"text","text":"ok"}]}}`,
		at(secs), id, read)
}

// result is a tool result; task, when not "", is the background task it launched.
func result(secs int, toolID, content, task string) string {
	r := `{}`
	if task != "" {
		r = fmt.Sprintf(`{"backgroundTaskId":%q}`, task)
	}
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"toolUseResult":%s,"message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":%q}]}}`,
		at(secs), r, toolID, content)
}

func ended(secs int, task string) string {
	return prompt(secs, "<task-notification>\n<task-id>"+task+"</task-id>\n<status>completed</status>\n</task-notification>")
}

func bg(cmd string) string { return fmt.Sprintf(`{"command":%q,"run_in_background":true}`, cmd) }

// standIn is a conductor session with seven wakes, counted by hand:
//
//  1. the brief at 0 s: it starts a watch and ends at 10 s. 300 tokens read, no action.
//
//  2. the watch's end at 100 s: it reads the output (checks finished), starts the next watch, ends at
//     130 s. 2000 tokens read (m3 logged twice counts once), no action. That watch names swarm.sh by
//     a quoted path, and runs in the foreground until Claude Code moves it to the background.
//
//  3. that watch's end at 200 s: a PR opened, and at 205 s it starts the review agent. 500 read, acted
//     5 s after the wake. An API error's synthetic record at 301 s ends the turn.
//
//  4. the resume at 350 s, its own wake: it runs the read-only review-yield, ends at 360 s. 70 read, no
//     action.
//
//  5. the lead's note at 400 s: it writes the report at 410 s, through Bash, in a message whose second
//     record, at 412 s, ends the turn. 50 read (m8 once), acted after 10 s.
//
//  6. a scheduled prompt (isMeta) at 600 s, answered at 605 s; an inline subagent's record at 606 s,
//     whose end_turn and tokens are not the conductor's; a long call at 610 s, cut short by an interrupt
//     at 650 s, which ends the turn there: 80 read, no action.
//
//  7. the prompt after the interrupt, at 660 s, its own wake, answered at 670 s: 90 read, no action.
//
// A Task subagent's entry is no wake, nor is a compaction's summary logged while idle, nor a meta
// record nothing answered (at 700 s), and a check-in with no status that nothing answered gives way to
// the task end after it.
func standIn() []string {
	return []string{
		prompt(0, "You are the conductor for the epic docs/epics/e1.md."),
		call(5, "m1", 100, "Bash", "tu1", bg("swarm.sh watch --epic e1"), false),
		result(6, "tu1", "Command running in background with ID: b1. Output is being written to: /tmp/tasks/b1.output", "b1"),
		reply(10, "m2", 200),
		`{"type":"user","isSidechain":true,"timestamp":"` + at(50) + `","message":{"content":"a subagent's prompt"}}`,
		ended(100, "b1"),
		call(101, "m3", 1000, "Read", "tu2", `{"file_path":"/tmp/tasks/b1.output"}`, false),
		call(101, "m3", 1000, "Read", "tu2", `{"file_path":"/tmp/tasks/b1.output"}`, false),
		result(102, "tu2", "     1\tsome/repo #3 story/s1 checks finished on abc1234", ""),
		call(110, "m4", 500, "Bash", "tu3", `{"command":"\"/x/bin/swarm.sh\" watch --epic e1"}`, false),
		result(111, "tu3", "Command running in background with ID: b2.", "b2"),
		reply(130, "m5", 500),
		prompt(150, "<task-notification>\n<task-id>b2</task-id>\n</task-notification>"),
		ended(200, "b2"),
		call(201, "m6", 200, "Bash", "tu4", `{"command":"cat /tmp/tasks/b2.output"}`, false),
		result(202, "tu4", "some/repo #4 story/s2 opened", ""),
		call(205, "m7", 300, "Bash", "tu5", `{"command":"swarm.sh review-agent s2 https://github.com/some/repo/pull/4"}`, false),
		`{"type":"assistant","timestamp":"` + at(301) + `","message":{"id":"m10","model":"<synthetic>","stop_reason":"stop_sequence","content":[{"type":"text","text":"Please run /login"}]}}`,
		prompt(350, "resume"),
		call(355, "m9", 30, "Bash", "tu7", `{"command":"swarm.sh review-yield"}`, false), // read-only: no action
		reply(360, "m11", 40),
		prompt(400, "From swarm: the lead left you a note in /p/.swarm/inbox/conduct-e1.md. Process your inbox now."),
		call(410, "m8", 50, "Bash", "tu6", `{"command":"cat > /p/.swarm/conduct-e1.report.md <<'R'\ndone\nR"}`, true),
		reply(412, "m8", 50), // the same message's next block, logged as a record of its own
		`{"type":"user","isCompactSummary":true,"timestamp":"` + at(500) + `","message":{"content":"This session is being continued..."}}`,
		`{"type":"user","isMeta":true,"timestamp":"` + at(600) + `","message":{"content":"a scheduled check-in"}}`,
		call(605, "m12", 80, "Read", "tu10", `{"file_path":"/tmp/x"}`, false),
		`{"type":"assistant","parent_tool_use_id":"tu9","timestamp":"` + at(606) + `","message":{"id":"x1","stop_reason":"end_turn","usage":{"cache_read_input_tokens":9999},"content":[]}}`,
		call(610, "m13", 0, "Bash", "tu8", `{"command":"sleep 600"}`, false),
		prompt(650, "[Request interrupted by user]"),
		prompt(660, "carry on"),
		reply(670, "m14", 90),
		`{"type":"user","isMeta":true,"timestamp":"` + at(700) + `","message":{"content":"Caveat: local command output follows"}}`,
	}
}

// If ParseWakes miscounts a wake's reason (a quoted swarm.sh path, a call moved to the background),
// its tokens (a message id twice, a subagent's entry), its length, or whether and when it acted, or
// keeps a status-less check-in nothing answered as a wake of its own, or takes a subagent's prompt for
// one, this goes red.
func TestParseWakesMatchesAHandCount(t *testing.T) {
	got := ParseWakes("conduct-e1", standIn())
	want := []struct {
		reason        string
		tokens, secs  float64
		acted         bool
		toAction, end int
	}{
		{wakeStart, 300, 10, false, 0, 10},
		{"watch:checks-finished", 2000, 30, false, 0, 130},
		{"watch:opened", 500, 101, true, 5, 301},
		{wakePrompt, 70, 10, false, 0, 360},
		{wakeNote, 50, 12, true, 10, 412},
		{wakePrompt, 80, 50, false, 0, 650},
		{wakePrompt, 90, 10, false, 0, 670},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d wakes, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		act, ok := g.ToAction()
		if g.Reason != w.reason || g.Tokens != w.tokens || g.Acted != w.acted || g.Ordinal != i+1 || g.Agent != "conduct-e1" {
			t.Errorf("wake %d: got %+v, want reason %s, tokens %v, acted %v", i+1, g, w.reason, w.tokens, w.acted)
		}
		if ok && act != float64(w.toAction) {
			t.Errorf("wake %d: %v s to action, want %d", i+1, act, w.toAction)
		}
		if g.End.Sub(t0).Seconds() != float64(w.end) || g.Seconds() != w.secs {
			t.Errorf("wake %d: ends at %v s after %v s, want %d after %v", i+1, g.End.Sub(t0).Seconds(), g.Seconds(), w.end, w.secs)
		}
	}
}

// If LineReason stops preferring a line that needs action over the first line, a watch that returns a
// no-checks line and a red step-up together reads as a wake that needed nothing: this goes red.
func TestLineReasonPrefersALineThatNeedsAction(t *testing.T) {
	cases := map[string]string{
		"o/r #3 story/s1 checks finished on abc1234":                                     "watch:checks-finished",
		"o/r #5 story/s3 has had no checks for 700s\nstepped up: s1 from sonnet to opus": "watch:stepped-up",
		"o/r #4 story/s2 CONFLICTS with its base":                                        "watch:conflict",
		"queued: o/r #5 story/s3 green 40m with no review on abc1234":                    "watch:queued",
		"epic-done: e1 has no agent work left":                                           "watch:epic-done",
		"something new":                                                                  "watch:other",
		"":                                                                               "watch:unread",
	}
	for out, want := range cases {
		if got := LineReason(cmdWatch, out); got != want {
			t.Errorf("LineReason(watch, %q) = %s, want %s", out, got, want)
		}
	}
	if got := LineReason(cmdWait, "stalled: s1 after 30m"); got != "wait:stalled" {
		t.Errorf("a wait's line reads as %s, want wait:stalled", got)
	}
	if got := LineReason(cmdWaitPR, "head abc1234\npending: 3 checks\nred: test failed on abc1234"); got != "wait-pr:red" {
		t.Errorf("a wait-pr's whole output reads as %s, want its verdict, wait-pr:red", got)
	}
	if got := LineReason(cmdWait, "     1→idle: s1"); got != "wait:idle" {
		t.Errorf("a wait's line as the Read tool shows it, after its number and arrow, reads as %s, want wait:idle", got)
	}
	if got := LineReason(cmdWaitPR, "head abc1234\ngreen: abc1234\n  test (success)\n  lint (success)"); got != "wait-pr:green" {
		t.Errorf("a green wait-pr with its checks under it reads as %s, want wait-pr:green", got)
	}
	// If a wait's kind were any first word again, a chained command's output after the verdict (a
	// tell's line, a sha, a URL) would read as the reason; these go red.
	for out, want := range map[string]string{
		"idle\nconduct-e1: told s1 (nudge)":                                       "wait:idle",
		"stepped up: s1 from sonnet to opus (code), in /w\nlongest-running: none": "wait:stepped",
		"pushed 0123abcd\nhttps://github.com/o/r/pull/1":                          "wait:pushed",
		"a1b2c3d\nswarm: done":                                                    "wait:other",
	} {
		if got := LineReason(cmdWait, out); got != want {
			t.Errorf("LineReason(wait, %q) = %s, want %s", out, got, want)
		}
	}
	if got := LineReason(cmdWaitPR, "head abc1234\npending: 2 checks"); got != "wait-pr:other" {
		t.Errorf("a wait-pr cut short before its verdict reads as %s, want wait-pr:other", got)
	}
	if !acts("Bash", toolInput{Command: "cat > /tmp/n.md <<'END-NOTE'\nmerge main\nEND-NOTE\nswarm.sh tell s1 nudge /tmp/n.md"}) ||
		!acts("Bash", toolInput{Command: "grep -q x <<< \"$out\"\nswarm.sh tell s1 nudge /tmp/n.md"}) {
		t.Errorf("a tell after a heredoc whose delimiter has a hyphen, or after a here-string, is not an action")
	}
	if acts("Bash", toolInput{Command: "git status --short # then swarm.sh story s1"}) ||
		!acts("Bash", toolInput{Command: "echo ${#list} && swarm.sh story s1"}) {
		t.Errorf("a comment that names an action counts as one, or a ${#...} hides a real one")
	}
	if acts("Bash", toolInput{Command: "printf '%s\\n' \"Run swarm.sh story s1 after $(date)\" > /tmp/n.md"}) ||
		!acts("Bash", toolInput{Command: "out=\"$(swarm.sh story \"$s\")\""}) ||
		!acts("Bash", toolInput{Command: "printf 'done\\n' | tee -a /p/.swarm/conduct-e.report.md"}) {
		t.Errorf("prose beside a $(...) counts as an action, a quoted arg ends a substitution's action, or a tee -a into the report is none")
	}
	if !acts("Bash", toolInput{Command: "ps -p 123\n  kill 123"}) || acts("Bash", toolInput{Command: "echo skill 123"}) {
		t.Errorf("a kill on its own line is not an action, or a word that ends in kill is")
	}
	if !acts("Bash", toolInput{Command: "swarm.sh hold s1 clashes with s2"}) || acts("Bash", toolInput{Command: "swarm.sh holds"}) {
		t.Errorf("a hold is not an action, or a word that starts with hold is")
	}
	for _, c := range []string{"printf '%s\\n' 'swarm.sh story --strict s1' > /tmp/n.md", "printf '%s\\n' \"swarm.sh story --strict s1\" > /tmp/n.md", "printf '%s\\n' \"Run swarm.sh story $slug\" > /tmp/n.md",
		"cat > /tmp/n.md <<'EOF'\nrun swarm.sh tell s1 nudge f\nEOF", "cat > /tmp/n.md <<'EOF'\nthen cat > /p/.swarm/conduct-e.report.md\nEOF",
		"printf '%s\\n' 'cat > /p/.swarm/conduct-e.report.md' > /tmp/n.md"} {
		if acts("Bash", toolInput{Command: c}) {
			t.Errorf("text a command only writes counts as an action: %q", c)
		}
	}
	if !acts("Bash", toolInput{Command: "cat > /tmp/n.md <<'EOF'\nmerge main\nEOF\nswarm.sh tell s1 nudge /tmp/n.md"}) {
		t.Errorf("a tell after a heredoc is not an action")
	}
	if !acts("Bash", toolInput{Command: "'/x/bin/swarm.sh' review-agent s1 https://github.com/o/r/pull/1"}) ||
		!acts("Bash", toolInput{Command: "\"/x/bin/swarm.sh\" close s1 --drop"}) ||
		!acts("Bash", toolInput{Command: "out=\"$(swarm.sh story --strict s1)\""}) ||
		!acts("Bash", toolInput{Command: "printf 'done\\n' > '/p/my dir/.swarm/conduct-e.report.md'"}) {
		t.Errorf("an action through swarm.sh's single-quoted path is not an action")
	}
}

// If PaceOf pairs a first-green with the wrong pr-opened, lets a second report of one PR (two watches,
// one url) move its start or count twice, counts a failed review-agent start as a round's start, ends a
// round anywhere review_loops does not (or misses a findings step-up, a tell whose step-up failed
// partway, or a hand-off), or miscounts the days, the CI and review numbers flow prints are wrong:
// this goes red.
func TestPaceOf(t *testing.T) {
	ev := func(secs int, cmd, target, outcome string) []string {
		return []string{at(secs), cmd, target, "-", outcome}
	}
	rows := [][]string{
		ev(0, "pr-opened", "s1", "ok ~~ url=u1"),
		ev(60, "pr-opened", "s2", "ok ~~ url=u2"),
		ev(90, "pr-opened", "s2", "ok ~~ url=u2"), // the same PR, said by a second watch
		ev(300, "first-green", "s1", "ok ~~ sha=a"),
		ev(600, "first-green", "s2", "ok ~~ sha=b"),
		ev(700, "first-green", "s2", "ok ~~ sha=c"), // a later head: no pr-opened left to pair with
		ev(310, "review-agent", "s1", "review-agent: failed"),
		ev(320, "review-agent", "s1", "ok"),
		ev(920, "tell:findings", "s1", "ok ~~ verdict=findings"),
		ev(1000, "review-agent:next", "s1", "ok (round 2)"),
		ev(1050, "tell", "s1", "ok"), // no round's end
		ev(1300, "review-finished", "s1", "ok ~~ round=2 verdict=pass"),
		// s3's rounds end on a findings step-up, a tell whose step-up failed partway, and its hand-off;
		// a step-up a red head set off ends none.
		ev(2000, "review-agent", "s3", "ok"),
		ev(2100, "escalate", "s3", "ok (red-ci: sonnet -> opus)"),
		ev(2200, "escalate", "s3", "ok (findings-2: opus -> fable)"),
		ev(2300, "review-agent", "s3", "ok"),
		ev(2350, "tell:findings", "s3", "tell: s3's opus builder is closed, but the step-up failed partway"),
		ev(2400, "review-agent", "s3", "ok"),
		ev(2450, "review", "s3", "ok (https://github.com/o/r/pull/3)"),
	}
	p := PaceOf(rows)
	if fmt.Sprint(p.CI) != "[300 540]" || fmt.Sprint(p.Review) != "[600 300 200 50 50]" || p.Opened != 2 || p.Days != 1 {
		t.Errorf("PaceOf = %+v, want CI [300 540], review [600 300 200 50 50], 2 opened, 1 day", p)
	}
	if got, _ := Rank(p.CI, median); got != 300 {
		t.Errorf("the median CI = %v, want 300, the lower median by nearest rank", got)
	}
}

// If mergeWaits counted a PR's second row again, a row dated outside the window, or a row with no
// merge wait, the pace's merge_wait_min would be wrong: this goes red.
func TestMergeWaits(t *testing.T) {
	row := func(pr, date, wait string) []Field {
		return []Field{{"pr", pr}, {"date", date}, {mergeWaitColumn, wait}}
	}
	rows := [][]Field{
		row("o/r#1", "2026-12-01", "12"),
		row("o/r#1", "2026-12-01", "40"), // the same PR's second builder row
		row("o/r#2", "2026-12-03", "5"),  // after the window
		row("o/r#3", "2026-11-30", "7"),  // before it
		row("o/r#4", "2026-12-02", ""),   // not merged yet
		row("o/r#5", "2026-12-02", "1.5"),
	}
	if got := fmt.Sprint(mergeWaits(rows, "2026-12-01", "2026-12-02")); got != "[720 90]" {
		t.Errorf("mergeWaits = %s, want [720 90]", got)
	}
}

// If a read of a wait's output with no verdict in it (wait-pr's head and pending: lines, read first)
// closed the wait, the verdict read after it could not name the reason, which would stay
// wait-pr:other: this goes red.
func TestAReadInChunksStillFindsTheVerdict(t *testing.T) {
	lines := []string{
		prompt(0, "the brief"),
		call(5, "m1", 10, "Bash", "tu1", bg("swarm.sh wait-pr --head abc https://github.com/o/r/pull/1"), false),
		result(6, "tu1", "started", "b1"),
		reply(10, "m2", 10),
		ended(100, "b1"),
		call(101, "m3", 10, "Read", "tu2", `{"file_path":"/tmp/tasks/b1.output","limit":2}`, false),
		result(102, "tu2", "     1\thead abc\n     2\tpending: 2 checks", ""),
		call(103, "m4", 10, "Read", "tu3", `{"file_path":"/tmp/tasks/b1.output","offset":3}`, false),
		result(104, "tu3", "     3\tgreen: abc\n     4\t  test (success)", ""),
		reply(110, "m5", 10),
	}
	got := ParseWakes("conduct-e1", lines)
	if len(got) != 2 || got[1].Reason != "wait-pr:green" {
		t.Errorf("got %+v, want a second wake for wait-pr:green", got)
	}
}
