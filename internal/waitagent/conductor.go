package waitagent

import (
	"strings"
	"time"
)

// ConductorPoll is the conductor poll's default: how long a conductor's wait sleeps between two
// reads while the conductor is idle with no report.
const ConductorPoll = 30 * time.Second

// ConductorSliceMs is the conductor slice's default: each wait_agent slice of a wait with no
// deadline, in milliseconds.
const ConductorSliceMs = 3600000

// CommandWait is one wait_agent run, as the bash's arguments and variables set it.
type CommandWait struct {
	Name    string
	Timeout int  // milliseconds
	Stall   bool // wait --stall
	Idle    bool // WAIT_IDLE=idle: a builder's wait --idle
	Stopped bool // WAIT_STOPPED: a conductor's wait --idle, and any other agent's wait with neither --stall nor --idle
	Slice   bool // a slice of a wait with no deadline, which its caller waits again on
}

// CommandResult is what a wait printed on stdout, every line with its newline, and its exit code.
type CommandResult struct {
	Out  string
	Code int
}

// ConductorDeps is what Conductor reads and runs.
type ConductorDeps struct {
	Agent       func(CommandWait) CommandResult // wait_agent
	Report      func(name string) string        // conductor_report: the conductor's report file
	Exists      func(path string) bool          // [[ -f <path> ]]
	TurnStopped func(name string) bool          // turn_stopped
	Now         func() time.Time
	Sleep       func(time.Duration) // clock.Sleep: bash's plain sleep, which no scale reaches
	Poll        time.Duration       // the conductor poll, which the entry reads from its setting
	SliceMs     int                 // the conductor slice, which the entry reads from its setting
}

// Conductor is wait_conductor: a wait on the conductor name, or on a review agent with its findings
// file as report. A conductor is idle whenever it waits on its own builders, so idle (or done) is
// not settled while the report (else conductor_report's file) is missing: it reads again after Poll,
// until the report exists, the agent is waiting, gone or on auth, or the deadline passes. With idle
// (a conductor's wait --idle) an idle or done read also ends it once turn_stopped says its turn is
// over, and its wait_agent runs with WAIT_STOPPED.
// timeoutMs is the whole wait, its deadline counted in whole seconds as bash's SECONDS counts. 0 has
// no deadline: each wait_agent slice is SliceMs, and a slice that ran out with the agent busy,
// unknown or on the usage limit (exit 1) waits again; such a return before the slice ran out is
// herdr's wait failing, and ends it. The result is the last read's line and exit code.
func Conductor(name string, timeoutMs int, report string, idle bool, d ConductorDeps) CommandResult {
	start := d.Now()
	secs := func() int64 { return int64(d.Now().Sub(start) / time.Second) }
	forever := timeoutMs == 0
	deadline := int64(timeoutMs / 1000)
	var status string
	var code int
	for {
		ms := max(int((deadline-secs())*1000), 1000)
		if forever {
			ms = d.SliceMs
		}
		t0 := d.Now()
		r := d.Agent(CommandWait{Name: name, Timeout: ms, Stopped: idle, Slice: forever})
		status, code = strings.TrimRight(r.Out, "\n"), r.Code
		if forever && code == 1 && conductorRanOut(status) && d.Now().Sub(t0) >= time.Duration(ms)*time.Millisecond {
			continue
		}
		if (status != "idle" && status != "done") || d.Exists(conductorReport(name, report, d)) {
			break
		}
		if idle && d.TurnStopped(name) {
			break
		}
		if !forever && secs() >= deadline {
			break
		}
		poll := d.Poll
		if left := time.Duration(deadline-secs()) * time.Second; !forever && poll > left {
			poll = left
		}
		d.Sleep(poll)
	}
	return CommandResult{Out: status + "\n", Code: code}
}

// conductorRanOut reports whether status is a read a slice that ran out ends on with the agent
// still at work: busy, unknown or usage-limit.
func conductorRanOut(status string) bool {
	return status == "busy" || status == "unknown" || status == "usage-limit"
}

// conductorReport is the file whose presence settles an idle read: report, else the conductor's own.
func conductorReport(name, report string, d ConductorDeps) string {
	if report != "" {
		return report
	}
	return d.Report(name)
}
