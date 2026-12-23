package waitagent

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/stall"
)

// The exit codes Agent ends with, as bash's wait_agent returns them.
const (
	// AgentStalled is WAIT_STALLED: a wait --stall whose agent stalled, with the ladder off.
	AgentStalled = 3
	// AgentStuck is WAIT_STUCK: any wait that prints `stuck: ...`.
	AgentStuck = 4
	// AgentEnded is WAIT_ENDED: a wait --stall whose agent was closed or retired, or whose story left
	// the board.
	AgentEnded = 6
	// AgentHeld is WAIT_HELD: another wait --stall on the same agent, from the same pane, still runs.
	AgentHeld = 7
)

// The ladder step's exit codes (bin/lib/lifecycle.sh STEP_UP_PARTWAY and STEP_UP_BUSY).
const (
	agentStepUpPartway = 4
	agentStepUpBusy    = 5
)

const (
	// AgentIdleNudges is IDLE_NUDGES: how many times one wait nudges an idle builder.
	AgentIdleNudges = 3
	// AgentAPIResumes is API_RESUMES: how many API-error stops in a row one wait resumes.
	AgentAPIResumes = 3
	// AgentResumeMsg is API_RESUME_MSG, the prompt a resume sends.
	AgentResumeMsg = "Your last turn stopped on an API error; carry on where you stopped."
)

// The states and lines Agent reads and prints.
const (
	agentIdle        = "idle"
	agentAPIError    = "api error"
	agentModelError  = "model error"
	agentUsageLimit  = "usage-limit"
	agentDialog      = "dialog"
	agentPushed      = "pushed "
	agentStalledLine = "stalled:"
	agentStuckLine   = "stuck:"
	agentStuckAPI    = "stuck: api error"
	agentAuth        = "auth"
	agentGoalOff     = "off"
	agentKindModel   = "model-error"
	agentKindAPI     = "api-error"
	agentHungPID     = "longest-running: pid "
	agentTrigger     = "stalled"
	agentMsPerSecond = 1000
)

// agentSettled is the start of a state the --stall check reads wait_ends after.
var agentSettled = regexp.MustCompile(`^(idle|waiting|gone)`)

// agentIdleOrWaiting is the start of a state the usage-limit read is asked on.
var agentIdleOrWaiting = regexp.MustCompile(`^(idle|waiting)`)

// AgentSettle is what one settle call is given.
type AgentSettle struct {
	Target     string
	Name       string
	Timeout    int64  // the whole wait, in ms
	Since      int64  // when the wait began (epoch), on a wait --stall; else 0
	Story      string // WAIT_STORY: the story a wait --stall's agent builds, read as the wait began
	Wake       bool   // a nudge or resume was just sent
	ResumedSum string // the pane's checksum at the last resume (wait_agent's resumed_sum), or empty
}

// AgentDeps is every read and write Agent makes, each named for the bash it stands for. A func that
// returns a string returns what bash's $(...) holds: its output with the trailing newlines cut.
type AgentDeps struct {
	Out, Err io.Writer
	// NowMs is now_ms; Sleep is sleep_ms.
	NowMs func() int64
	Sleep func(ms int64)
	// Began is when the wait began (epoch), as a test may pin it; 0 reads the clock.
	Began int64
	// Slice is set when the caller waits in slices: it waits again, so a timeout logs no incident.
	Slice bool
	// StallPollMs is STALL_POLL_MS; Goal is the goal setting (CFG_goal).
	StallPollMs int64
	Goal        string
	// Target is own_target: the agent's pane, false (having said why) when it is not this project's.
	Target func(name string) (string, bool)
	// Claim is wait_claim: on a wait --stall, the `already waiting: ...` line and true when another
	// wait holds the agent.
	Claim func(name string) (string, bool)
	// StoryOf is stall_py story: the story the agent builds, empty when none.
	StoryOf func(name string) string
	// Settle is settle: the state it ended on and its exit code.
	Settle func(s AgentSettle) (string, int)
	// Ends is wait_ends: the line a wait --stall ends on, false while it waits on.
	Ends func(name, target, story string) (string, bool)
	// LongestChild is longest_child.
	LongestChild func(name, target string) string
	// Incident is record_incident: its line, its story (empty for none) and its key=value fields.
	Incident func(name, line, story string, fields []string)
	// LadderStep is ladder_step <story> <trigger>, with the stall's reads for its escalate line: its line and code.
	LadderStep func(story, trigger string, reads []string) (string, int)
	// ReadState is read_state; Activity is wait_activity (empty when the agent made progress).
	ReadState func(name string) string
	Activity  func(name, target string, began int64) string
	// UsageState is usage_state: `dialog <option>` or `waiting`, false when the pane is on no limit.
	UsageState func(target string) (string, bool)
	// SendKeys is herdr pane send-keys under its bound: true when herdr took the keys.
	SendKeys func(target, keys string) bool
	// UsageEvent, LoginIncident and ModelStuck are the rules' usage_event, login_incident and
	// model_stuck.
	UsageEvent    func(name string)
	LoginIncident func(name string)
	ModelStuck    func(line string) string
	// LoginExpired is login_expired.
	LoginExpired func(name string) bool
	// PaneCheck is pane_check <name> <target>: the stop's kind and line, both empty for none.
	PaneCheck func(name, target string) (kind, line string)
	// PaneSum is pane_sum.
	PaneSum func(target string) string
	// IsBuilder is is_builder; SessionState is session_state.
	IsBuilder    func(name string) bool
	SessionState func(name string) string
	// Deliver is deliver_prompt <name> <prompt> <target> once: true when herdr took it.
	Deliver func(name, target, prompt string) bool
	// Event is record_event <kind> <name>.
	Event func(kind, name string)
	// NudgeReason is nudge_reason: why an idle builder has not settled, false when it has.
	NudgeReason func(name string) (string, bool)
	// Prompt is herdr agent prompt in its once form: true when herdr took it.
	Prompt func(target, msg string) bool
}

// agentWait is one wait_agent's state across its loop.
type agentWait struct {
	d        AgentDeps
	name     string
	target   string
	timeout  int64
	deadline int64
	began    int64
	stall    bool
	story    string
	nudges   int
	resumes  int
	wake     bool
	answered bool
	limited  bool
	resumed  string
}

// Agent is bash's wait_agent <name> <timeout-ms> [--stall]: wait until the agent settles, print its
// state and return the wait's exit code. On the way it ends a wait --past on `pushed <sha>`, handles
// a stall (the ladder step or AgentStalled), answers the usage limit, says an expired login (auth),
// ends a model error stuck, resumes an API-error stop up to AgentAPIResumes in a row, and nudges an
// idle builder up to AgentIdleNudges times.
func Agent(d AgentDeps, name string, timeout int64, stall bool) int {
	w := &agentWait{d: d, name: name, timeout: timeout, stall: stall}
	w.deadline = d.NowMs() + timeout
	w.began = d.Began
	if w.began == 0 {
		w.began = d.NowMs() / agentMsPerSecond
	}
	target, ok := d.Target(name)
	if !ok {
		return 1
	}
	w.target = target
	if stall {
		if line, held := d.Claim(name); held {
			w.say(line)
			return AgentHeld
		}
		w.story = d.StoryOf(name)
	}
	return w.loop()
}

// loop is wait_agent's while loop: each pass settles once and acts on the state.
func (w *agentWait) loop() int {
	d := w.d
	for {
		t0 := d.NowMs()
		status, rc := d.Settle(w.settleArgs())
		if strings.HasPrefix(status, agentPushed) {
			w.say(status)
			return 0
		}
		if w.stall && rc == 0 && agentSettled.MatchString(status) {
			if out, ok := d.Ends(w.name, w.target, w.story); ok && strings.HasPrefix(out, stall.WaitEndsPrefix) {
				status = out
			}
		}
		if strings.HasPrefix(status, stall.WaitEndsPrefix) {
			w.say(status)
			return AgentEnded
		}
		if strings.HasPrefix(status, agentStalledLine) {
			return w.stalled(status)
		}
		if strings.HasPrefix(status, agentStuckLine) {
			w.say(status)
			return AgentStuck
		}
		if rc != 0 {
			w.timedOut(status, t0)
			w.say(status)
			return rc
		}
		if code, done, again := w.pass(status); done {
			return code
		} else if !again {
			w.say(status)
			return 0
		}
	}
}

// pass acts on a state settle ended on with 0: the usage limit, an expired login, a model or API
// error, an idle builder's nudge. again says wait on; done says it ended with code, its line printed.
func (w *agentWait) pass(status string) (code int, done, again bool) {
	if lim := w.usageLimit(status); lim != "" {
		return w.limitWait(lim)
	}
	w.limited, w.answered = false, false
	if (status == agentIdle || status == agentAPIError || strings.HasPrefix(status, agentModelError)) && w.d.LoginExpired(w.name) {
		w.warn("swarm: %s: its login expired (Login expired · Please run /login); only your /login clears it\n", w.name)
		w.d.LoginIncident(w.name)
		w.say(agentAuth)
		return 0, true, false
	}
	kind, line := "", ""
	if status == agentIdle {
		kind, line = w.d.PaneCheck(w.name, w.target)
	}
	if strings.HasPrefix(status, agentModelError) {
		kind, line = agentKindModel, strings.TrimPrefix(strings.TrimPrefix(status, agentModelError), " ")
	}
	if kind == agentKindModel {
		w.say(w.d.ModelStuck(line))
		return AgentStuck, true, false
	}
	if status == agentAPIError || kind == agentKindAPI {
		return w.resume()
	}
	w.resumes, w.resumed = 0, ""
	return 0, false, w.nudge(status)
}

// settleArgs is the settle call for the next pass.
func (w *agentWait) settleArgs() AgentSettle {
	s := AgentSettle{Target: w.target, Name: w.name, Timeout: w.timeout, Story: w.story, Wake: w.wake, ResumedSum: w.resumed}
	if w.stall {
		s.Since = w.began
	}
	return s
}

// stalled ends a wait --stall on a stall: the line with longest_child's, its incident, then the
// ladder step, or AgentStalled with the ladder off.
func (w *agentWait) stalled(status string) int {
	d := w.d
	var reads []string
	if first, rest, ok := strings.Cut(status, "\n"); ok {
		status = first
		reads = strings.Fields(strings.SplitN(rest, "\n", 2)[0])
	}
	hung := d.LongestChild(w.name, w.target)
	if hung != "" {
		status += "; " + hung
	}
	story := d.StoryOf(w.name)
	d.Incident(w.name, status, story, reads)
	out, rc := d.LadderStep(story, agentTrigger, reads)
	if rc == agentStepUpBusy {
		out = "stepping up: " + story + ": another step-up or a restart of it is running; wait on its builder again"
	}
	if rc != 0 && rc != agentStepUpPartway && rc != agentStepUpBusy {
		w.say(status)
		return AgentStalled
	}
	w.say(out)
	if rc != agentStepUpBusy && strings.HasPrefix(hung, agentHungPID) {
		w.say(hung + "; read before the step-up closed its pane, so the PID may be gone: check it with ps first")
	} else {
		w.say(hung)
	}
	if rc == agentStepUpPartway {
		return 1
	}
	return 0
}

// timedOut logs a wait-timeout incident when settle ran the whole timeout out on an agent not working,
// unless the caller waits again (Slice).
func (w *agentWait) timedOut(status string, t0 int64) {
	d := w.d
	if d.Slice || d.NowMs()-t0 < w.timeout {
		return
	}
	seen := status
	if seen == "" {
		seen = d.ReadState(w.name)
	}
	if seen == "busy" || seen == "herdr:working" {
		return
	}
	var fields []string
	if act := d.Activity(w.name, w.target, w.began); act != "" {
		fields = []string{act}
	}
	d.Incident(w.name, "wait-timeout: "+seen, "", fields)
}

// usageLimit is the pane's usage-limit state: settle's when it ended on it, else, idle or waiting, a
// read here (an idle session under the waiting line is idle); empty for none.
func (w *agentWait) usageLimit(status string) string {
	if strings.HasPrefix(status, agentUsageLimit) {
		return strings.TrimPrefix(status, agentUsageLimit+" ") // as ${status#usage-limit }: bare usage-limit stays whole
	}
	if !agentIdleOrWaiting.MatchString(status) {
		return ""
	}
	lim, ok := w.d.UsageState(w.target)
	if ok && (strings.HasPrefix(lim, agentDialog) || status != agentIdle) {
		return lim
	}
	return ""
}

// limitWait answers the usage-limit dialog once herdr takes the key, logs one usage-limit event for
// the limit, and waits a slice, or ends usage-limit at the deadline.
func (w *agentWait) limitWait(lim string) (int, bool, bool) {
	d := w.d
	switch {
	case !strings.HasPrefix(lim, agentDialog):
		w.answered = false
	case !w.answered:
		if d.SendKeys(w.target, strings.TrimPrefix(lim, agentDialog+" ")) {
			w.answered = true
		} else {
			w.warn("swarm: %s: could not answer its usage-limit dialog; trying again\n", w.name)
		}
	}
	if !w.limited {
		d.UsageEvent(w.name)
		w.warn("swarm: %s: on the usage limit; it continues by itself once the limit resets\n", w.name)
	}
	w.limited = true
	left := w.deadline - d.NowMs()
	if left <= 0 {
		w.say(agentUsageLimit)
		return 1, true, false
	}
	d.Sleep(min(left, d.StallPollMs))
	return 0, false, true
}

// resume sends an API-error stop a resume, up to AgentAPIResumes in a row; the next stop, a resume
// not taken up, a builder with goal on or a resume herdr did not take is `stuck: api error`.
func (w *agentWait) resume() (int, bool, bool) {
	d := w.d
	// As bash's [[ -z "${resumed_sum}" || "$(pane_sum)" != ... ]]: no read of the pane before the first resume.
	if w.resumed != "" && d.PaneSum(w.target) == w.resumed {
		w.say(agentStuckAPI)
		return AgentStuck, true, false
	}
	w.resumed = d.PaneSum(w.target)
	if (d.Goal != agentGoalOff && d.IsBuilder(w.name)) || w.resumes >= AgentAPIResumes || !d.Deliver(w.name, w.target, AgentResumeMsg) {
		w.say(agentStuckAPI)
		return AgentStuck, true, false
	}
	w.resumes++
	w.wake = true
	d.Event("resume", w.name)
	w.warn("swarm: %s: its turn stopped on an API error; told it to carry on (%d/%d)\n", w.name, w.resumes, AgentAPIResumes)
	return 0, false, true
}

// nudge tells an idle Claude builder with goal off why it has not settled, up to AgentIdleNudges
// times, and says whether to wait on.
func (w *agentWait) nudge(status string) bool {
	d := w.d
	if status != agentIdle || w.nudges >= AgentIdleNudges || d.SessionState(w.name) != agentIdle {
		return false
	}
	if d.Goal != agentGoalOff {
		return false
	}
	reason, ok := d.NudgeReason(w.name)
	if !ok {
		return false
	}
	msg := "From swarm: " + reason + ". Carry on from where you stopped and finish the story, or say what blocks you."
	if !d.Prompt(w.target, msg) {
		w.warn("swarm: %s: %s, but the nudge could not be delivered; returning %s\n", w.name, reason, status)
		return false
	}
	w.nudges++
	w.wake = true
	d.Event("nudge", w.name)
	w.warn("swarm: %s: %s; told it to carry on (%d/%d)\n", w.name, reason, w.nudges, AgentIdleNudges)
	return true
}

// say prints a line on stdout, as bash's echo; a failed write is no reason to stop the wait.
func (w *agentWait) say(line string) { _, _ = fmt.Fprintln(w.d.Out, line) }

// warn prints a line on stderr, as bash's echo >&2.
func (w *agentWait) warn(format string, a ...any) { _, _ = fmt.Fprintf(w.d.Err, format, a...) }
