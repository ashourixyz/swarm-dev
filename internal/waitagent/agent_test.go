package waitagent

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// agentStep is one settle the fake gives: its state and code, and how far it moves the clock.
type agentStep struct {
	status string
	rc     int
	ms     int64
}

// agentFake is every Deps func over scripted reads, recording what Agent wrote and sent. Its reads
// are the outputs bash's wait_agent got in the same cases.
type agentFake struct {
	out, err   strings.Builder
	now        int64
	steps      []agentStep
	settles    []AgentSettle
	sums       []string // PaneSum's reads, one per call; the last repeats
	kinds      [][2]string
	usage      []string // UsageState's reads, one per call; "" is no limit
	sendOK     []bool
	sends      []string
	delivers   int
	deliverBad bool
	prompts    []string
	promptBad  bool
	reason     string
	events     []string
	incidents  []string
	ladderOut  string
	ladderRC   int
	ladders    []string
	expired    bool
	logins     int
	builder    bool
	goal       string
	state      string
	slice      bool
}

// agentPop takes the next of a script, repeating the last.
func agentPop[T any](xs *[]T) T {
	var zero T
	if len(*xs) == 0 {
		return zero
	}
	x := (*xs)[0]
	if len(*xs) > 1 {
		*xs = (*xs)[1:]
	}
	return x
}

func (f *agentFake) deps() AgentDeps {
	if f.goal == "" {
		f.goal = agentGoalOff
	}
	return AgentDeps{
		Out: &f.out, Err: &f.err, StallPollMs: 60000, Goal: f.goal, Began: 1000, Slice: f.slice,
		NowMs: func() int64 { return f.now },
		Sleep: func(ms int64) { f.now += ms },
		Target: func(name string) (string, bool) {
			return "p1", true
		},
		Claim:   func(string) (string, bool) { return "", false },
		StoryOf: func(string) string { return "s1" },
		Settle: func(s AgentSettle) (string, int) {
			f.settles = append(f.settles, s)
			if len(f.steps) == 0 {
				return "settle asked past its script", agentScriptOut
			}
			st := f.steps[0]
			f.steps = f.steps[1:]
			f.now += st.ms
			return st.status, st.rc
		},
		Ends:         func(string, string, string) (string, bool) { return "", false },
		LongestChild: func(string, string) string { return "longest-running: pid 42, 9 min: make (under bash)" },
		Incident: func(name, line, story string, fields []string) {
			f.incidents = append(f.incidents, strings.Join(append([]string{line, story}, fields...), "|"))
		},
		LadderStep: func(story, trigger string, reads []string) (string, int) {
			f.ladders = append(f.ladders, story+" "+trigger+" "+strings.Join(reads, ","))
			return f.ladderOut, f.ladderRC
		},
		ReadState: func(string) string { return f.state },
		Activity:  func(string, string, int64) string { return "activity=none" },
		UsageState: func(string) (string, bool) {
			u := agentPop(&f.usage)
			return u, u != ""
		},
		SendKeys: func(_, keys string) bool {
			f.sends = append(f.sends, keys)
			return agentPop(&f.sendOK)
		},
		UsageEvent:    func(name string) { f.events = append(f.events, "usage-limit "+name) },
		LoginIncident: func(string) { f.logins++ },
		ModelStuck:    func(line string) string { return "stuck: model error (" + line + ")" },
		LoginExpired:  func(string) bool { return f.expired },
		PaneCheck: func(string, string) (string, string) {
			k := agentPop(&f.kinds)
			return k[0], k[1]
		},
		PaneSum:      func(string) string { return agentPop(&f.sums) },
		IsBuilder:    func(string) bool { return f.builder },
		SessionState: func(string) string { return agentIdle },
		Deliver: func(_, _, prompt string) bool {
			f.delivers++
			return !f.deliverBad && prompt == AgentResumeMsg
		},
		Event: func(kind, name string) { f.events = append(f.events, kind+" "+name) },
		NudgeReason: func(string) (string, bool) {
			return f.reason, f.reason != ""
		},
		Prompt: func(_, msg string) bool {
			f.prompts = append(f.prompts, msg)
			return !f.promptBad
		},
	}
}

// run waits on b1 and checks its stdout and exit code.
func (f *agentFake) run(t *testing.T, stall bool, wantOut string, wantRC int) {
	t.Helper()
	rc := Agent(f.deps(), "b1", 3600000, stall)
	if rc != wantRC || f.out.String() != wantOut {
		t.Errorf("Agent = %d with stdout %q; want %d with %q (stderr %q)", rc, f.out.String(), wantRC, wantOut, f.err.String())
	}
	if len(f.steps) != 0 {
		t.Errorf("settle was asked %d times fewer than scripted", len(f.steps))
	}
}

func (f *agentFake) wantErr(t *testing.T, want string) {
	t.Helper()
	if f.err.String() != want {
		t.Errorf("stderr = %q; want %q", f.err.String(), want)
	}
}

func (f *agentFake) wantEvents(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.events, want) {
		t.Errorf("events = %q; want %q", f.events, want)
	}
}

func agentSteps(states ...string) []agentStep {
	var s []agentStep
	for _, st := range states {
		s = append(s, agentStep{status: st})
	}
	return s
}

const agentReason = "story s1 has no PR yet"

// agentScriptOut is the code the fake settle ends on once its script is used up.
const agentScriptOut = 99

func TestAgentIdleWithPR(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle")}
	f.run(t, false, "idle\n", 0)
	f.wantEvents(t)
	f.wantErr(t, "")
}

func TestAgentThreeNudgesThenIdle(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle", "idle", "idle", "idle"), reason: agentReason}
	f.run(t, false, "idle\n", 0)
	if len(f.prompts) != AgentIdleNudges || f.prompts[0] != "From swarm: "+agentReason+". Carry on from where you stopped and finish the story, or say what blocks you." {
		t.Errorf("prompts = %q; want %d nudges", f.prompts, AgentIdleNudges)
	}
	f.wantEvents(t, "nudge b1", "nudge b1", "nudge b1")
	var want string
	for i := 1; i <= 3; i++ {
		want += fmt.Sprintf("swarm: b1: %s; told it to carry on (%d/3)\n", agentReason, i)
	}
	f.wantErr(t, want)
	if f.settles[0].Wake || !f.settles[1].Wake {
		t.Errorf("wake = %v, %v; want false, then true after a nudge", f.settles[0].Wake, f.settles[1].Wake)
	}
}

func TestAgentFailedNudge(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle"), reason: agentReason, promptBad: true}
	f.run(t, false, "idle\n", 0)
	f.wantEvents(t)
	f.wantErr(t, "swarm: b1: "+agentReason+", but the nudge could not be delivered; returning idle\n")
}

func TestAgentGoalOnNoNudge(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle"), reason: agentReason, goal: "on"}
	f.run(t, false, "idle\n", 0)
	if len(f.prompts) != 0 {
		t.Errorf("goal on nudged: %q", f.prompts)
	}
}

// agentResumeErr is the stderr line of the nth resume.
func agentResumeErr(n int) string {
	return fmt.Sprintf("swarm: b1: its turn stopped on an API error; told it to carry on (%d/3)\n", n)
}

// The first resume reads the pane once, for the sum it keeps, as bash's [[ -z "${resumed_sum}" || ...
// ]] read none before it; each later one reads it twice, to compare and to keep. With a read before
// the first resume too, each settle would hold the next sum along, and this goes red.
func TestAgentThreeResumesThenStuck(t *testing.T) {
	f := &agentFake{steps: agentSteps("api error", "api error", "api error", "api error"),
		sums: []string{"a", "b", "b", "c", "c", "d", "d"}}
	f.run(t, false, "stuck: api error\n", AgentStuck)
	if f.delivers != AgentAPIResumes {
		t.Errorf("delivers = %d; want 3, none for the fourth stop", f.delivers)
	}
	f.wantEvents(t, "resume b1", "resume b1", "resume b1")
	f.wantErr(t, agentResumeErr(1)+agentResumeErr(2)+agentResumeErr(3))
	if f.settles[1].ResumedSum != "a" || !f.settles[1].Wake || f.settles[2].ResumedSum != "b" {
		t.Errorf("settles = %+v; want the resumed sums a then b, and wake", f.settles[1:3])
	}
}

func TestAgentOrdinaryTurnResetsResumes(t *testing.T) {
	f := &agentFake{steps: agentSteps("api error", "api error", "idle", "api error", "api error", "api error", "api error"),
		sums:   []string{"a", "b", "b", "c", "d", "d", "e", "e", "f", "f"},
		kinds:  [][2]string{{"", ""}},
		reason: agentReason}
	f.run(t, false, "stuck: api error\n", AgentStuck)
	if f.delivers != 5 {
		t.Errorf("delivers = %d; want 2, then 3 after the ordinary turn", f.delivers)
	}
	if f.settles[3].ResumedSum != "" {
		t.Errorf("the settle after the ordinary turn kept resumed sum %q", f.settles[3].ResumedSum)
	}
	f.wantErr(t, agentResumeErr(1)+agentResumeErr(2)+"swarm: b1: "+agentReason+"; told it to carry on (1/3)\n"+
		agentResumeErr(1)+agentResumeErr(2)+agentResumeErr(3))
}

func TestAgentResumeNotTakenUp(t *testing.T) {
	f := &agentFake{steps: agentSteps("api error", "idle"), sums: []string{"a"},
		kinds: [][2]string{{agentKindAPI, "API Error: 500"}}}
	f.run(t, false, "stuck: api error\n", AgentStuck)
	if f.delivers != 1 {
		t.Errorf("delivers = %d; want 1", f.delivers)
	}
}

func TestAgentResumeNotDelivered(t *testing.T) {
	f := &agentFake{steps: agentSteps("api error"), sums: []string{"a"}, deliverBad: true}
	f.run(t, false, "stuck: api error\n", AgentStuck)
	f.wantEvents(t)
}

func TestAgentGoalOnAPIError(t *testing.T) {
	b := &agentFake{steps: agentSteps("api error"), sums: []string{"a"}, goal: "on", builder: true}
	b.run(t, false, "stuck: api error\n", AgentStuck)
	if b.delivers != 0 {
		t.Errorf("a builder with goal on was resumed")
	}
	c := &agentFake{steps: agentSteps("api error", "idle"), sums: []string{"a", "a", "b"}, goal: "on",
		kinds: [][2]string{{"", ""}}}
	c.run(t, false, "idle\n", 0)
	if c.delivers != 1 {
		t.Errorf("a conductor with goal on: delivers = %d; want 1", c.delivers)
	}
}

func TestAgentModelError(t *testing.T) {
	idle := &agentFake{steps: agentSteps("idle"), kinds: [][2]string{{agentKindModel, "API Error: 404 model ID x"}}}
	idle.run(t, false, "stuck: model error (API Error: 404 model ID x)\n", AgentStuck)
	busy := &agentFake{steps: agentSteps("model error API Error: 400 model identifier y")}
	busy.run(t, false, "stuck: model error (API Error: 400 model identifier y)\n", AgentStuck)
	if idle.delivers+busy.delivers != 0 {
		t.Errorf("a model error was resumed")
	}
}

// An expired login behind a stop on an API error, or on a model error, ends the wait on auth, with
// nothing sent. With either stop's clause gone from the login check, its row goes red.
func TestAgentAuthBeforeResume(t *testing.T) {
	for _, stop := range []string{"api error", "model error API Error: 400 model identifier y"} {
		t.Run(stop, func(t *testing.T) {
			f := &agentFake{steps: agentSteps(stop), sums: []string{"a"}, expired: true}
			f.run(t, false, "auth\n", 0)
			if f.delivers != 0 || f.logins != 1 {
				t.Errorf("delivers = %d, login incidents = %d; want 0 and 1", f.delivers, f.logins)
			}
			f.wantErr(t, "swarm: b1: its login expired (Login expired · Please run /login); only your /login clears it\n")
		})
	}
}

const (
	agentLimitErr = "swarm: b1: on the usage limit; it continues by itself once the limit resets\n"
	agentRetryErr = "swarm: b1: could not answer its usage-limit dialog; trying again\n"
)

func TestAgentUsageDialogAnsweredOnce(t *testing.T) {
	f := &agentFake{steps: agentSteps("usage-limit dialog 2", "usage-limit dialog 2", "idle"), sendOK: []bool{true},
		kinds: [][2]string{{"", ""}}}
	f.run(t, false, "idle\n", 0)
	if !slices.Equal(f.sends, []string{"2"}) {
		t.Errorf("sends = %q; want the option once", f.sends)
	}
	f.wantEvents(t, "usage-limit b1")
	f.wantErr(t, agentLimitErr)
	if f.now != 2*60000 {
		t.Errorf("slept %d ms; want two slices", f.now)
	}
}

func TestAgentUsageSendRetried(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle", "idle", "idle", "idle"), sendOK: []bool{false, true},
		usage: []string{"dialog 2", "dialog 2", "dialog 2", ""}, kinds: [][2]string{{"", ""}}}
	f.run(t, false, "idle\n", 0)
	if !slices.Equal(f.sends, []string{"2", "2"}) {
		t.Errorf("sends = %q; want a failed send, then one that worked", f.sends)
	}
	f.wantEvents(t, "usage-limit b1")
	f.wantErr(t, agentRetryErr+agentLimitErr)
}

func TestAgentUsageWaitingLine(t *testing.T) {
	f := &agentFake{steps: agentSteps("waiting", "idle"), usage: []string{"waiting", "waiting"},
		kinds: [][2]string{{"", ""}}}
	f.run(t, false, "idle\n", 0)
	if len(f.sends) != 0 {
		t.Errorf("the waiting line was sent %q", f.sends)
	}
	f.wantEvents(t, "usage-limit b1")
}

func TestAgentUsageDeadline(t *testing.T) {
	f := &agentFake{steps: []agentStep{{status: "usage-limit waiting", ms: 3600000}}}
	f.run(t, false, "usage-limit\n", 1)
}

const agentHung = "longest-running: pid 42, 9 min: make (under bash)"

func agentStallFake(rc int) *agentFake {
	return &agentFake{steps: agentSteps("stalled: working 45 min with no commit\nbg=0 test=0 sign=clear"),
		ladderOut: "stepped up: s1: sonnet to opus", ladderRC: rc}
}

func TestAgentStallLadderOff(t *testing.T) {
	f := agentStallFake(1)
	f.ladderOut = "step-up: escalate_ladder is off"
	line := "stalled: working 45 min with no commit; " + agentHung
	f.run(t, true, line+"\n", AgentStalled)
	if !slices.Equal(f.incidents, []string{line + "|s1|bg=0|test=0|sign=clear"}) {
		t.Errorf("incidents = %q", f.incidents)
	}
	if !slices.Equal(f.ladders, []string{"s1 stalled bg=0,test=0,sign=clear"}) {
		t.Errorf("ladder steps = %q", f.ladders)
	}
	if f.settles[0].Since != 1000 || f.settles[0].Story != "s1" {
		t.Errorf("settle = %+v; want since 1000 and story s1", f.settles[0])
	}
}

func TestAgentStallSteppedUp(t *testing.T) {
	gone := "; read before the step-up closed its pane, so the PID may be gone: check it with ps first\n"
	f := agentStallFake(0)
	f.run(t, true, "stepped up: s1: sonnet to opus\n"+agentHung+gone, 0)
	p := agentStallFake(agentStepUpPartway)
	p.run(t, true, "stepped up: s1: sonnet to opus\n"+agentHung+gone, 1)
	b := agentStallFake(agentStepUpBusy)
	b.run(t, true, "stepping up: s1: another step-up or a restart of it is running; wait on its builder again\n"+agentHung+"\n", 0)
}

func TestAgentHeld(t *testing.T) {
	f := &agentFake{}
	d := f.deps()
	d.Claim = func(string) (string, bool) { return "already waiting: pid 9", true }
	if rc := Agent(d, "b1", 1000, true); rc != AgentHeld || f.out.String() != "already waiting: pid 9\n" {
		t.Errorf("Agent = %d, %q; want held", rc, f.out.String())
	}
}

func TestAgentEndedOnSettled(t *testing.T) {
	f := &agentFake{steps: agentSteps("idle")}
	d := f.deps()
	d.Ends = func(string, string, string) (string, bool) { return "ended: s1 left the board", true }
	if rc := Agent(d, "b1", 1000, true); rc != AgentEnded || f.out.String() != "ended: s1 left the board\n" {
		t.Errorf("Agent = %d, %q; want ended", rc, f.out.String())
	}
}

func TestAgentTimeout(t *testing.T) {
	blocked := &agentFake{steps: []agentStep{{status: "blocked", rc: 1, ms: 3600000}}}
	blocked.run(t, false, "blocked\n", 1)
	if !slices.Equal(blocked.incidents, []string{"wait-timeout: blocked||activity=none"}) {
		t.Errorf("incidents = %q; want the wait-timeout", blocked.incidents)
	}
	// Settle printed no state, so herdr is asked for one: blocked logs, and working does not.
	herdr := &agentFake{steps: []agentStep{{status: "", rc: 1, ms: 3600000}}, state: "herdr:blocked"}
	herdr.run(t, false, "\n", 1)
	if !slices.Equal(herdr.incidents, []string{"wait-timeout: herdr:blocked||activity=none"}) {
		t.Errorf("incidents = %q; want the wait-timeout with herdr's state", herdr.incidents)
	}
	busy := &agentFake{steps: []agentStep{{status: "", rc: 1, ms: 3600000}}, state: "herdr:working"}
	busy.run(t, false, "\n", 1)
	// The pane's own busy, which settle printed, logs none either.
	pane := &agentFake{steps: []agentStep{{status: "busy", rc: 1, ms: 3600000}}}
	pane.run(t, false, "busy\n", 1)
	slice := &agentFake{steps: []agentStep{{status: "blocked", rc: 1, ms: 3600000}}, slice: true}
	slice.run(t, false, "blocked\n", 1)
	early := &agentFake{steps: []agentStep{{status: "blocked", rc: 2, ms: 10}}}
	early.run(t, false, "blocked\n", 2)
	if len(busy.incidents)+len(pane.incidents)+len(slice.incidents)+len(early.incidents) != 0 {
		t.Errorf("logged %q, %q, %q, %q; want none", busy.incidents, pane.incidents, slice.incidents, early.incidents)
	}
}
