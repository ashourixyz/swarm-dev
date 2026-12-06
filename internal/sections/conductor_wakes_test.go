package sections

import (
	"fmt"
	"math"
	"slices"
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
// held line and a red step-up together would read as the held one and be held again: this goes red.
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

// Each case is one rule of Delay; if any rule goes, its case goes red.
func TestDelay(t *testing.T) {
	low := map[string]ReasonCount{"watch:no-checks": {Wakes: 20, Acted: 2}} // 10% acted
	const pace = 600.0
	cases := []struct {
		name        string
		reason      string
		floor       int
		counts      map[string]ReasonCount
		pace, since float64
		want        float64
	}{
		{"off holds nothing", "watch:no-checks", 0, low, pace, 100, 0},
		{"below the floor holds what is left of the pace", "watch:no-checks", 25, low, pace, 100, 500},
		{"a first wake for the reason is not held", "watch:no-checks", 25, low, pace, math.Inf(1), 0},
		{"a pace already passed holds nothing", "watch:no-checks", 25, low, pace, 700, 0},
		{"at the floor is not held", "watch:no-checks", 10, low, pace, 100, 0},
		{"too few wakes are not held", "watch:no-checks", 25, map[string]ReasonCount{"watch:no-checks": {Wakes: MinWakeSample - 1}}, pace, 100, 0},
		{"no pace known holds nothing", "watch:no-checks", 25, low, 0, 100, 0},
		{"a reason that needs action is never held", "watch:stepped-up", 100, map[string]ReasonCount{"watch:stepped-up": {Wakes: 50}}, pace, 0, 0},
		{"a finished check, red or green, is never held", "watch:checks-finished", 100, map[string]ReasonCount{"watch:checks-finished": {Wakes: 50}}, pace, 0, 0},
		{"an opened PR, which wants its review agent at once, is never held", "watch:opened", 100, map[string]ReasonCount{"watch:opened": {Wakes: 50}}, pace, 0, 0},
		{"a queued head, likewise, is never held", "watch:queued", 100, map[string]ReasonCount{"watch:queued": {Wakes: 50}}, pace, 0, 0},
		{"a note is never held", wakeNote, 100, map[string]ReasonCount{wakeNote: {Wakes: 50}}, pace, 0, 0},
	}
	for _, c := range cases {
		if got := Delay(c.reason, c.floor, c.counts, c.pace, c.since); got != c.want {
			t.Errorf("%s: Delay = %v, want %v", c.name, got, c.want)
		}
	}
}

// If PaceOf pairs a first-green with the wrong pr-opened, lets a second report of one PR (two watches,
// one url) move its start or count twice, counts a failed review-agent start as a round's start, ends a
// round anywhere but a findings tell or a review-finished, or miscounts the days, the CI and review
// numbers flow prints and Delay spaces to are wrong: this goes red.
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
	}
	p := PaceOf(rows)
	if fmt.Sprint(p.CI) != "[300 540]" || fmt.Sprint(p.Review) != "[600 300]" || p.Opened != 2 || p.Days != 1 {
		t.Errorf("PaceOf = %+v, want CI [300 540], review [600 300], 2 opened, 1 day", p)
	}
	if got := p.CIPace(); got != 300 {
		t.Errorf("CIPace = %v, want 300, the lower median by nearest rank", got)
	}
}

// If addHeld matched a wake-held line to another conductor's wake, to a wake long after it, or to a wake
// of another reason (a conflict that ended the hold), the event-to-action time would count a hold that
// never delayed that wake: this goes red.
func TestAddHeld(t *testing.T) {
	q := "watch:no-checks"
	wakes := []Wake{{Agent: "conduct-e1", At: t0, Reason: q}, {Agent: "conduct-e2", At: t0, Reason: q}, {Agent: "conduct-e1", At: t0.Add(time.Hour), Reason: q}}
	rows := [][]string{{t0.Add(-10 * time.Second).Format(time.RFC3339), heldEvent, "conduct-e1", "-", "ok ~~ reason=watch:no-checks seconds=90"}}
	addHeld(wakes, rows)
	if wakes[0].Held != 90 || wakes[1].Held != 0 || wakes[2].Held != 0 {
		t.Errorf("held = %v %v %v, want 90 0 0", wakes[0].Held, wakes[1].Held, wakes[2].Held)
	}
	other := []Wake{{Agent: "conduct-e1", At: t0, Reason: "watch:conflict"}}
	addHeld(other, rows)
	if other[0].Held != 0 {
		t.Errorf("a conflict that ended a no-checks line's hold got %v held seconds, want 0", other[0].Held)
	}
}

// The replay: twelve no-checks wakes a minute apart (0 to 11), the sixth (5) acting, beside a note. At a
// 25% floor with a 300 s pace, wake 0 is not held (no earlier wake of its reason). Wake 1 is held and
// folds into wake 2, which delivers both at once, so wake 2 is neither held nor folded; so too 3 into 4,
// 5 into 6, 7 into 8 and 9 into 10, and 11 is held with no wake after it. That is 6 held, 5 folded,
// 500 tokens saved, and the acting wake's event-to-action rises by the 60 s to wake 6. The note is never
// held, and the second note, between wakes 1 and 2, ends no hold. If replay stopped holding, stopped
// folding, folded a held wake into a note, folded a delivering wake again, or worstChange stopped
// counting the rise, this goes red.
func TestReplay(t *testing.T) {
	var wakes []Wake
	for i := range 12 {
		w := Wake{Agent: "conduct-e1", At: t0.Add(time.Duration(60*i) * time.Second), Reason: "watch:no-checks", Tokens: 100}
		if i == 5 {
			w.Acted, w.ActAt = true, w.At.Add(5*time.Second)
		}
		wakes = append(wakes, w)
	}
	wakes = append(wakes, Wake{Agent: "conduct-e1", At: t0.Add(30 * time.Second), Reason: wakeNote, Acted: true, ActAt: t0.Add(35 * time.Second)},
		Wake{Agent: "conduct-e1", At: t0.Add(90 * time.Second), Reason: wakeNote}) // between wakes 1 and 2: ends no hold
	r := replay(wakes, Counts(wakes), 25, 300)
	if r.held != 6 || r.merged != 5 || r.saved != 500 {
		t.Errorf("replay held %d, merged %d, saved %v; want 6, 5, 500", r.held, r.merged, r.saved)
	}
	if got := worstChange(wakes, r); got != 60 {
		t.Errorf("worstChange = %v, want 60", got)
	}
	// Three wakes at 0, 60 and 400 s: the second is held to 300 s with nothing to fold into, so the third
	// is 100 s after that delivery, not 340 s after the second wake, and is held too.
	spaced := slices.Clone(wakes[:2])
	spaced = append(spaced, Wake{Agent: "conduct-e1", At: t0.Add(400 * time.Second), Reason: "watch:no-checks"})
	for _, w := range wakes[2:12] { // the counts that put the reason below the floor, out of the way
		w.Agent = "conduct-e2"
		spaced = append(spaced, w)
	}
	if r := replay(spaced, Counts(spaced), 25, 300); r.extra[wakeKey(spaced[1])] != 240 || r.extra[wakeKey(spaced[2])] != 200 {
		t.Errorf("replay held the wakes at 60 and 400 s by %v and %v, want 240 and 200", r.extra[wakeKey(spaced[1])], r.extra[wakeKey(spaced[2])])
	}
	// One epic's two wakes, judged on every conductor's counts as the live floor judges them: held.
	if r := replay(wakes[:2], Counts(wakes), 25, 300); r.held != 1 {
		t.Errorf("an epic's wakes, judged on all conductors' counts, held %d, want 1", r.held)
	}
	if r := replay(wakes, Counts(wakes), 5, 300); r.held != 0 {
		t.Errorf("at a 5%% floor, under the reason's 8%% share, replay held %d, want 0", r.held)
	}
}
