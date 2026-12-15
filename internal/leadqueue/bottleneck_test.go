package leadqueue

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// bnNow is the time every Bottleneck case runs at.
var bnNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// bnAgo is the events.tsv time m minutes before bnNow.
func bnAgo(m int) string { return bnNow.Add(-time.Duration(m) * time.Minute).Format(time.RFC3339) }

// bnEvent is one events.tsv line.
func bnEvent(m int, cmd, target, pane, outcome string) string {
	return strings.Join([]string{bnAgo(m), cmd, target, pane, outcome}, "\t")
}

// bnLog is a session log with one entry every step minutes from first minutes ago to last.
func bnLog(first, last, step int) []string {
	var lines []string
	for m := first; m >= last; m -= step {
		lines = append(lines, fmt.Sprintf(`{"type":"assistant","timestamp":"%s"}`, bnAgo(m)))
	}
	return lines
}

// bnEntry is entry, a session log line's JSON object, with the time m minutes before bnNow.
func bnEntry(m int, entry string) string {
	return `{"timestamp":"` + bnAgo(m) + `",` + entry[1:]
}

// bnAgents is herdr's agent list: the lead in w:lead on session sid-lead, and a conductor in w:c with
// state conductor.
func bnAgents(conductor string) []byte {
	return []byte(`{"result":{"agents":[{"name":"","pane_id":"w:lead","agent_status":"working","agent_session":{"value":"sid-lead"}},` +
		`{"name":"conduct-e1","pane_id":"w:c","agent_status":"` + conductor + `"}]}}`)
}

// bnBusy is a lead busy past the limit: its last turn ended in w:lead 30 minutes ago, the last start
// was 60 minutes ago, and its session wrote an entry every 2 minutes since its turn began, the last
// one 2 minutes ago, with the conductor idle and next on a wait.
func bnBusy() BottleneckInput {
	return BottleneckInput{
		Events: strings.Join([]string{
			bnEvent(60, "story", "s1", "w:c", "ok ~~ version=0.42.0"),
			bnEvent(30, "lead-stop", "-", "w:lead", "allowed ~~ role=lead version=0.42.0"),
		}, "\n") + "\n",
		Agents: bnAgents("idle"),
		Own:    map[string]bool{"w:c": true},
		Log:    bnLog(28, 2, 2),
		Step:   "wait conduct-e1",
		Now:    bnNow,
	}
}

const bnLine = "lead-bottleneck: the lead has worked 30 min since the last start or hand-off; 1 agent idle; nothing startable, exit: " + BottleneckExit

// TestBottleneck goes red if someone drops a part of the line's rule: the lead's working time past the
// limit since the last start, a start (of any agent, by any pane, a restart and an escalate too) that
// resets it, the lead working now with its turn under way, gaps that are the lead waiting, an idle
// agent in this project's panes, and nothing startable.
func TestBottleneck(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*BottleneckInput)
		want string
	}{
		{"a lead busy past the limit, an idle conductor and nothing startable", func(*BottleneckInput) {}, bnLine},
		{"a builder started in the window", func(in *BottleneckInput) {
			in.Events += bnEvent(10, "story", "s2", "w:c", "ok ~~ version=0.42.0") + "\n"
		}, ""},
		{"a survey agent the lead started in the window", func(in *BottleneckInput) {
			in.Events += bnEvent(10, "agent", "task-x", "w:lead", "ok") + "\n"
		}, ""},
		{"a builder restarted in the window", func(in *BottleneckInput) {
			in.Events += bnEvent(10, "restart", "s2", "w:lead", "ok (fresh on opus: no session)") + "\n"
		}, ""},
		{"a builder escalated onto the next model in the window", func(in *BottleneckInput) {
			in.Events += bnEvent(10, "escalate", "s2", "w:lead", "ok (stalled: sonnet -> opus)") + "\n"
		}, ""},
		{"a session log that ends its turn: the lead waits", func(in *BottleneckInput) {
			in.Log = append(in.Log, bnEntry(1, `{"type":"assistant","message":{"model":"claude-opus","stop_reason":"end_turn"}}`))
		}, ""},
		{"background notifications after its turn ended are the lead waiting", func(in *BottleneckInput) {
			in.Events = strings.Replace(in.Events, bnAgo(30), bnAgo(40), 1)
			in.Log = append(bnLog(38, 26, 2), bnEntry(25, `{"type":"assistant","message":{"model":"claude-opus","stop_reason":"end_turn"}}`))
			for m := 24; m >= 0; m -= 3 {
				in.Log = append(in.Log, bnEntry(m, `{"type":"user","message":{"content":"<task-notification> still running"}}`))
			}
		}, ""},
		{"a synthetic message, compaction or meta entry after its turn ended is no work", func(in *BottleneckInput) {
			in.Log = append(bnLog(28, 4, 2), bnEntry(3, `{"type":"assistant","message":{"model":"claude-opus","stop_reason":"end_turn"}}`),
				bnEntry(2, `{"type":"assistant","message":{"model":"<synthetic>","stop_reason":"stop_sequence"}}`),
				bnEntry(1, `{"type":"user","isCompactSummary":true,"message":{"content":[{"type":"tool_result"}]}}`),
				bnEntry(1, `{"type":"assistant","isMeta":true,"message":{"model":"claude-opus"}}`))
		}, ""},
		{"a tool's result is work", func(in *BottleneckInput) {
			in.Log = append(bnLog(28, 6, 2), bnEntry(2, `{"type":"user","message":{"content":[{"type":"tool_result"}]}}`))
		}, bnLine},
		{"a Task subagent's ended message ends no turn of the lead's", func(in *BottleneckInput) {
			in.Log = append(in.Log, bnEntry(1, `{"type":"assistant","isSidechain":true,"message":{"stop_reason":"end_turn"}}`))
		}, "lead-bottleneck: the lead has worked 30 min since the last start or hand-off; 1 agent idle; nothing startable, exit: " + BottleneckExit},
		{"no lead-stop line (lead_stop = off): the pane that ran next is the lead", func(in *BottleneckInput) {
			in.Events = bnEvent(60, "story", "s1", "w:c", "ok") + "\n"
			in.Log = bnLog(30, 2, 2)
			in.Caller = "w:lead"
		}, bnLine},
		{"no lead-stop line and no caller: no lead pane", func(in *BottleneckInput) {
			in.Events = bnEvent(60, "story", "s1", "w:c", "ok") + "\n"
			in.Log = bnLog(30, 2, 2)
		}, ""},
		{"a turn that ended after its last entry: the lead waits", func(in *BottleneckInput) {
			in.Log = bnLog(28, 4, 2)
			in.Events += bnEvent(3, "lead-stop", "-", "w:lead", "allowed ~~ role=lead") + "\n"
		}, ""},
		{"a stop the hook blocked: the turn goes on", func(in *BottleneckInput) {
			in.Log = bnLog(28, 4, 2)
			in.Events += bnEvent(3, "lead-stop", "-", "w:lead", "blocked ~~ role=lead") + "\n"
		}, bnLine},
		{"a start that failed resets nothing", func(in *BottleneckInput) {
			in.Events += bnEvent(10, "review-agent", "s2", "w:c", "no PR on story/s2") + "\n"
		}, bnLine},
		{"a lead that worked under the limit", func(in *BottleneckInput) {
			in.Events = strings.Replace(in.Events, bnAgo(30), bnAgo(15), 1)
			in.Log = bnLog(14, 2, 2)
		}, ""},
		{"a lead whose last activity is past the gap: not working now", func(in *BottleneckInput) {
			in.Log = bnLog(28, 8, 2)
		}, ""},
		{"a gap past bottleneckGap is the lead waiting, not working", func(in *BottleneckInput) {
			// 30 to 20 minutes ago, then 10 to 2: 10 + 8 + 2 to now is 20 min, not past the limit.
			in.Log = append(bnLog(28, 20, 2), bnLog(10, 2, 2)...)
		}, ""},
		{"its pane's events.tsv lines alone, with no session log", func(in *BottleneckInput) {
			in.Log = nil
			for m := 27; m >= 3; m -= 3 {
				in.Events += bnEvent(m, "tell:nudge", "s1", "w:lead", "ok") + "\n"
			}
		}, "lead-bottleneck: the lead has worked 30 min since the last start or hand-off; 1 agent idle; nothing startable, exit: " + BottleneckExit},
		{"another pane's events.tsv lines are not the lead's", func(in *BottleneckInput) {
			in.Log = nil
			for m := 27; m >= 3; m -= 3 {
				in.Events += bnEvent(m, "tell:nudge", "s1", "w:other", "ok") + "\n"
			}
		}, ""},
		{"the conductor working", func(in *BottleneckInput) { in.Agents = bnAgents("working") }, ""},
		{"the conductor done counts as idle", func(in *BottleneckInput) { in.Agents = bnAgents("done") }, bnLine},
		{"an idle agent in another project's pane", func(in *BottleneckInput) { in.Own = map[string]bool{"w:x": true} }, ""},
		{"a step that starts something", func(in *BottleneckInput) { in.Step = "conduct e2" }, ""},
		{"an idle: line naming a ready story", func(in *BottleneckInput) {
			in.Idle = []string{"idle: s3 is ready with no build, exit: swarm.sh story --strict s3"}
		}, ""},
		{"the findings offer is no startable story", func(in *BottleneckInput) {
			in.Idle = []string{`idle: "proj"`, "  deferred finding: 2026-12-01 nit x: y"}
		}, bnLine},
		{"no lead-stop line with role=lead: no lead pane", func(in *BottleneckInput) {
			in.Events = strings.Replace(in.Events, "role=lead", "role=agent", 1)
		}, ""},
	} {
		in := bnBusy()
		c.edit(&in)
		if got := Bottleneck(in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// TestBottleneckLeadSteps goes red if the line shows while next's step is the lead's own work: one
// of bottleneckLeadSteps as the step, or a wait whose also: line names a retro or a release. It goes
// red too if a step that is neither (gate, done, a wait with no such line) keeps the line quiet.
func TestBottleneckLeadSteps(t *testing.T) {
	for _, c := range []struct{ step, want string }{
		{"retro v0.49.0\nv0.49.0 has no done retro file", ""},
		{"release v0.49.0\norigin/main has 3 commit(s) since v0.48.0", ""},
		{"stage v0.50.0\nthe stage ends", ""},
		{"hld h1\nthe planned HLD h1 has no epics left on the board", ""},
		{"collect e1\nthe epic e1 has its report", ""},
		{"escalated s1\ns1 failed on Fable", ""},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working\nalso: retro v0.49.0: v0.49.0 has no done retro file", ""},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working\nalso: release: every one is a fix: cut v0.48.1, a patch", ""},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working\nalso: release v0.49.0: cut it", ""},
		{"gate\nonly you can move the board now:\n  s1 waits on you", bnLine},
		{"done\nnothing left on the board", bnLine},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working", bnLine},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working\nalso: lead l blocks s t", bnLine},
		{"wait conduct-e1\nthe conductor conduct-e1 is still working\n  release-held: not also: release", bnLine},
	} {
		in := bnBusy()
		in.Step = c.step
		if got := Bottleneck(in); got != c.want {
			t.Errorf("step %q:\n got %q\nwant %q", c.step, got, c.want)
		}
	}
}

// TestLeadSession goes red if the lead's session is read from another pane's entry, or a pane with no
// entry gets one.
func TestLeadSession(t *testing.T) {
	agents := bnAgents("idle")
	if got := LeadSession(agents, "w:lead"); got != "sid-lead" {
		t.Errorf("LeadSession(w:lead) = %q, want sid-lead", got)
	}
	if got := LeadSession(agents, "w:c"); got != "" {
		t.Errorf("LeadSession(w:c) = %q, want none: its entry names no session", got)
	}
	if got := LeadSession(agents, "w:gone"); got != "" {
		t.Errorf("LeadSession(w:gone) = %q, want none", got)
	}
}

// bnSuperseded is the superseded session's lead-stop line, logged from its pane w:old a minute ago.
var bnSuperseded = bnEvent(1, "lead-stop", "superseded", "w:old", "allowed ~~ role=lead version=0.48.0")

// TestLeadPaneSuperseded goes red if LeadPane takes a superseded session's lead-stop line as the
// lead's (the first case and the Bottleneck one), or keeps the old lead's pane once its session is
// superseded in place of handing it back to the caller (the second).
func TestLeadPaneSuperseded(t *testing.T) {
	bThenA := bnEvent(30, "lead-stop", "-", "w:lead", "allowed ~~ role=lead") + "\n" + bnSuperseded + "\n"
	if got := LeadPane(bThenA, ""); got != "w:lead" {
		t.Errorf("LeadPane(B's line, then A's superseded one) = %q, want B's w:lead", got)
	}
	aThenA := bnEvent(30, "lead-stop", "plan-epic", "w:old", "blocked ~~ role=lead") + "\n" + bnSuperseded + "\n"
	if got := LeadPane(aThenA, "w:lead"); got != "w:lead" {
		t.Errorf("LeadPane(A's blocked line, then A's superseded one, caller w:lead) = %q, want the caller's w:lead", got)
	}
	in := bnBusy()
	in.Events += bnSuperseded + "\n"
	if got := Bottleneck(in); got != bnLine {
		t.Errorf("Bottleneck with a superseded line after the lead's:\n got %q\nwant %q", got, bnLine)
	}
}
