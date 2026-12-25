// Package agentstate decides what hooks/agent-state.sh reports to herdr for one hook event.
// It starts nothing and touches no file: the caller reads the hook's input and the resume file and
// runs herdr with the args it is given.
package agentstate

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// The hook events and the values of source and reason that agent-state.sh acts on.
const (
	eventSessionEnd   = "SessionEnd"
	eventSessionStart = "SessionStart"
	valueClear        = "clear"
)

// The states agent-state.sh takes as its first argument.
const (
	StateWorking = "working"
	StateIdle    = "idle"
	StateBlocked = "blocked"
	StateRelease = "release"
)

// resumeFlag is the resume file's line whose next line is the pane's session.
const resumeFlag = "--resume"

// Kind is what Report decided.
type Kind int

const (
	// Nothing is no report: the hook exits 0 and starts no herdr.
	Nothing Kind = iota
	// Herdr is a report: the hook runs `herdr pane <Args...>`.
	Herdr
	// Shell leaves the event to agent-state.sh's own sh path: a /clear's marker and move, which
	// read and write files, and release.
	Shell
)

// Input is one event as agent-state.sh has it.
type Input struct {
	Fields hookinput.Values // the hook's JSON input, as hookinput.Fields reads it
	Resume string           // the whole content of the resume file the hook names
	Pane   string           // herdr's pane id (HERDR_PANE_ID)
	State  string           // the hook's first argument
	Seq    int64            // the time in nanoseconds, taken before the input was read
}

// Result is Report's decision, with herdr's args (after `pane`) when Kind is Herdr.
type Result struct {
	Kind Kind
	Args []string
}

// Report is agent-state.sh's report path, rule for rule. Nothing when its python3 would fail on the
// input or there is no session_id. Shell for a SessionEnd with reason clear and a SessionStart with
// source clear, whatever the session: the sh path writes, reads or moves the clearing marker. Nothing
// for a session that is not the pane's, the line after the first `--resume` line of the resume file.
// Then Shell for release, and for working, idle and blocked the args
// `report-agent --source swarm --agent claude --state <s> --seq <seq> --agent-session-id <id> <pane> --`
// and each line of the resume file. Any other state is Nothing.
func Report(in Input) Result {
	v := in.Fields
	if v.Fails(hookinput.KeySessionID, hookinput.KeyHookEventName, hookinput.KeySource, hookinput.KeyReason) {
		return Result{Kind: Nothing}
	}
	id := hookinput.ShellRead(v.SessionID)
	event := hookinput.ShellRead(v.HookEventName)
	if id == "" {
		return Result{Kind: Nothing}
	}
	if event == eventSessionEnd && hookinput.ShellRead(v.Reason) == valueClear ||
		event == eventSessionStart && hookinput.ShellRead(v.Source) == valueClear {
		return Result{Kind: Shell}
	}
	if id != idlePaneSession(in.Resume) {
		return Result{Kind: Nothing}
	}
	switch in.State {
	case StateRelease:
		return Result{Kind: Shell}
	case StateWorking, StateIdle, StateBlocked:
		return idleReport(in, id)
	}
	return Result{Kind: Nothing}
}

// idleReport is the report for working, idle and blocked in session id: the args
// `report-agent --source swarm --agent claude --state <s> --seq <seq> --agent-session-id <id> <pane> --`
// and each line of the resume file.
func idleReport(in Input, id string) Result {
	args := []string{"report-agent", "--source", "swarm", "--agent", "claude", "--state", in.State,
		"--seq", strconv.FormatInt(in.Seq, 10), "--agent-session-id", id, in.Pane, "--"}
	return Result{Kind: Herdr, Args: append(args, idleReadLines(in.Resume)...)}
}

// idlePaneSession is what `sed -n '/^--resume$/{n;p;q;}'` prints from resume: the line after the
// first line that is exactly --resume, an unterminated last line included, or empty when there is
// no such line or nothing follows it.
func idlePaneSession(resume string) string {
	lines := strings.Split(resume, "\n")
	if strings.HasSuffix(resume, "\n") {
		lines = lines[:len(lines)-1] // the empty piece after the last LF is no line to sed
	}
	for i, l := range lines {
		if l == resumeFlag {
			if i+1 < len(lines) {
				return lines[i+1]
			}
			return ""
		}
	}
	return ""
}

// idleReadLines is each line `while IFS= read -r a` gives from resume: every line ended by an LF,
// kept whole, so a last line with no LF is dropped.
func idleReadLines(resume string) []string {
	lines := strings.Split(resume, "\n")
	return lines[:len(lines)-1]
}
