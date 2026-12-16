package waitagent

import (
	"reflect"
	"testing"
	"time"
)

// conductorReportFile is conductor_report's file for conductorName.
const (
	conductorName       = "conduct-e1"
	conductorReportFile = "/p/.swarm/conduct-e1.report.md"
)

// conductorStep is one scripted wait_agent run: what it prints, its exit code, how long it takes,
// and whether the report exists once it returns.
type conductorStep struct {
	out    string
	code   int
	took   time.Duration
	report bool
}

// conductorFake is a clock, a report file and a wait_agent that plays its steps in order, recording
// each call and each sleep.
type conductorFake struct {
	t       *testing.T
	now     time.Time
	steps   []conductorStep
	calls   []CommandWait
	sleeps  []time.Duration
	files   map[string]bool
	file    string // the file a step's report flag writes
	stopped bool   // turn_stopped's answer
	turns   int    // turn_stopped's reads
}

// conductorNew is a fake whose steps write the conductor's report.
func conductorNew(t *testing.T, steps ...conductorStep) *conductorFake {
	return &conductorFake{t: t, now: time.Unix(1_800_000_000, 0), steps: steps, files: map[string]bool{}, file: conductorReportFile}
}

// deps is Conductor's deps over the fake, with the default poll and a slice of a second.
func (f *conductorFake) deps() ConductorDeps {
	return ConductorDeps{
		Agent: func(w CommandWait) CommandResult {
			f.calls = append(f.calls, w)
			if len(f.steps) == 0 {
				f.t.Fatalf("wait_agent called more often than the test scripted: %+v", w)
			}
			s := f.steps[0]
			f.steps = f.steps[1:]
			f.now = f.now.Add(s.took)
			if s.report {
				f.files[f.file] = true
			}
			return CommandResult{Out: s.out + "\n", Code: s.code}
		},
		Report:      func(name string) string { return "/p/.swarm/" + name + ".report.md" },
		Exists:      func(p string) bool { return f.files[p] },
		TurnStopped: func(string) bool { f.turns++; return f.stopped },
		Now:         func() time.Time { return f.now },
		Sleep:       func(d time.Duration) { f.sleeps = append(f.sleeps, d); f.now = f.now.Add(d) },
		Poll:        ConductorPoll,
		SliceMs:     1000,
	}
}

// conductorSame fails t, naming what, unless got is want.
func conductorSame(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got  %#v\n want %#v", what, got, want)
	}
}

// timeouts is each wait_agent call's timeout, in order.
func (f *conductorFake) timeouts() []int {
	var ms []int
	for _, c := range f.calls {
		ms = append(ms, c.Timeout)
	}
	return ms
}

func TestConductorWithItsReport(t *testing.T) {
	f := conductorNew(t, conductorStep{out: "idle", report: true})
	got := Conductor(conductorName, CommandTimeoutMs, "", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "calls", f.calls, []CommandWait{{Name: conductorName, Timeout: CommandTimeoutMs}})
	conductorSame(t, "sleeps", len(f.sleeps), 0)
}

func TestConductorIdleThenItsReport(t *testing.T) {
	f := conductorNew(t, conductorStep{out: "idle", took: time.Second}, conductorStep{out: "done", report: true})
	got := Conductor(conductorName, CommandTimeoutMs, "", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "done\n"})
	// The second slice is what is left of the whole wait, in whole seconds: 3600 - 31.
	conductorSame(t, "slice timeouts", f.timeouts(), []int{CommandTimeoutMs, 3569000})
	conductorSame(t, "sleeps", f.sleeps, []time.Duration{ConductorPoll})
}

// A read that is not idle or done settles the wait, report or not, with its exit code.
func TestConductorEndsOnOtherReads(t *testing.T) {
	for _, s := range []conductorStep{{out: "waiting"}, {out: "gone"}, {out: "auth"}, {out: "busy", code: 1}} {
		f := conductorNew(t, s)
		got := Conductor(conductorName, CommandTimeoutMs, "", false, f.deps())
		conductorSame(t, s.out, got, CommandResult{Out: s.out + "\n", Code: s.code})
		conductorSame(t, s.out+" calls", len(f.calls), 1)
	}
}

// The deadline: each slice is what is left, never under a second, each poll is cut to what is left,
// and an idle read at the deadline ends the wait idle.
func TestConductorDeadline(t *testing.T) {
	f := conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle"}, conductorStep{out: "idle"}, conductorStep{out: "idle"})
	got := Conductor(conductorName, 65000, "", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "slice timeouts", f.timeouts(), []int{65000, 35000, 5000, 1000})
	conductorSame(t, "sleeps", f.sleeps, []time.Duration{30 * time.Second, 30 * time.Second, 5 * time.Second})
}

// A conductor's wait --idle: its wait_agent runs with WAIT_STOPPED, and an idle read with its turn
// over ends the wait with no report; with the turn not over, it polls on.
func TestConductorIdleTurnStopped(t *testing.T) {
	f := conductorNew(t, conductorStep{out: "idle"})
	f.stopped = true
	got := Conductor(conductorName, CommandTimeoutMs, "", true, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "calls", f.calls, []CommandWait{{Name: conductorName, Timeout: CommandTimeoutMs, Stopped: true}})
	conductorSame(t, "sleeps", len(f.sleeps), 0)

	f = conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle", report: true})
	Conductor(conductorName, CommandTimeoutMs, "", true, f.deps())
	conductorSame(t, "turn_stopped reads", f.turns, 1)
	conductorSame(t, "sleeps", f.sleeps, []time.Duration{ConductorPoll})

	// Without --idle, turn_stopped is never read.
	f = conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle", report: true})
	f.stopped = true
	Conductor(conductorName, CommandTimeoutMs, "", false, f.deps())
	conductorSame(t, "turn_stopped reads", f.turns, 0)
}

// A review agent's report is its findings file, not the conductor's.
func TestConductorReportGiven(t *testing.T) {
	// Its findings file there settles it at the first idle read.
	f := conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle"})
	f.files["/p/.swarm/reviews/s.md"] = true
	got := Conductor("review-s", 1000, "/p/.swarm/reviews/s.md", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "calls (the findings file must settle the wait)", len(f.calls), 1)

	// A conductor report under its name does not: it waits to the deadline.
	f = conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle"})
	f.files["/p/.swarm/review-s.report.md"] = true
	got = Conductor("review-s", 1000, "/p/.swarm/reviews/s.md", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "calls (a conductor report must not settle a review agent's wait)", len(f.calls), 2)
}

// --until-report's slices: a slice that ran out with the agent busy waits again at once; one cut
// short (herdr's wait failing) ends the wait with its read and exit code.
func TestConductorSlices(t *testing.T) {
	f := conductorNew(t,
		conductorStep{out: "busy", code: 1, took: time.Second},
		conductorStep{out: "unknown", code: 1, took: time.Second},
		conductorStep{out: "usage-limit", code: 1, took: time.Second},
		conductorStep{out: "busy", code: 1, took: 400 * time.Millisecond})
	got := Conductor(conductorName, 0, "", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "busy\n", Code: 1})
	if len(f.calls) != 4 {
		t.Fatalf("calls: got %d, want 4", len(f.calls))
	}
	for _, c := range f.calls {
		conductorSame(t, "slice call", c, CommandWait{Name: conductorName, Timeout: 1000, Slice: true})
	}
	conductorSame(t, "sleeps", len(f.sleeps), 0)
}

// A slice that ran out on any other read, or with another exit code, ends the wait.
func TestConductorSliceEnds(t *testing.T) {
	for _, s := range []conductorStep{{out: "blocked", code: 1, took: time.Second}, {out: "busy", code: 2, took: time.Second}} {
		f := conductorNew(t, s)
		got := Conductor(conductorName, 0, "", false, f.deps())
		conductorSame(t, "result", got, CommandResult{Out: s.out + "\n", Code: s.code})
	}
}

// With no deadline, an idle conductor with no report sleeps the whole poll each time.
func TestConductorNoDeadlinePolls(t *testing.T) {
	f := conductorNew(t, conductorStep{out: "idle"}, conductorStep{out: "idle"}, conductorStep{out: "idle", report: true})
	got := Conductor(conductorName, 0, "", false, f.deps())
	conductorSame(t, "result", got, CommandResult{Out: "idle\n"})
	conductorSame(t, "sleeps", f.sleeps, []time.Duration{ConductorPoll, ConductorPoll})
}
