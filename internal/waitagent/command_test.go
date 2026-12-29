package waitagent

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// commandSha is a full sha for --past.
const commandSha = "0123456789abcdef0123456789abcdef01234567"

// commandMaxWaits is more wait_agent runs than any test here makes.
const commandMaxWaits = 10

// commandFake records every read and wait Command makes: the past_target and role reads, and each
// wait_agent run, which answers with out and code (or the next of steps, when set).
type commandFake struct {
	t      *testing.T
	calls  []string
	waits  []CommandWait
	roles  map[string]string
	files  map[string]bool
	out    string
	code   int
	steps  []CommandResult
	past   error
	now    time.Time
	sleeps []time.Duration
}

// commandNew is a fake whose wait_agent prints out and exits code.
func commandNew(t *testing.T, out string, code int) *commandFake {
	return &commandFake{t: t, out: out, code: code, roles: map[string]string{}, files: map[string]bool{}, now: time.Unix(1_800_000_000, 0)}
}

// deps is Command's deps over the fake.
func (f *commandFake) deps() CommandDeps {
	return CommandDeps{
		ConductorDeps: ConductorDeps{
			Agent: func(w CommandWait) CommandResult {
				f.calls = append(f.calls, "agent "+w.Name)
				f.waits = append(f.waits, w)
				if len(f.waits) > commandMaxWaits {
					f.t.Fatalf("wait_agent ran %d times: a wait that should have ended loops", len(f.waits))
				}
				if len(f.steps) > 0 {
					r := f.steps[0]
					f.steps = f.steps[1:]
					return r
				}
				return CommandResult{Out: f.out, Code: f.code}
			},
			Report:      func(name string) string { return "/p/.swarm/" + name + ".report.md" },
			Exists:      func(p string) bool { f.calls = append(f.calls, "exists "+p); return f.files[p] },
			TurnStopped: func(n string) bool { f.calls = append(f.calls, "turn "+n); return false },
			Now:         func() time.Time { return f.now },
			Sleep:       func(d time.Duration) { f.sleeps = append(f.sleeps, d); f.now = f.now.Add(d) },
			Poll:        ConductorPoll,
			SliceMs:     ConductorSliceMs,
		},
		Past: func(slug, sha, name string) error {
			f.calls = append(f.calls, "past "+slug+" "+sha+" "+name)
			return f.past
		},
		Role: func(name string) string {
			f.calls = append(f.calls, "role "+name)
			return f.roles[name]
		},
		Reviews: "/p/.swarm/reviews",
	}
}

// commandRun is Command over args inside herdr.
func (f *commandFake) run(args ...string) (CommandOutcome, error) {
	return Command(args, "1", f.deps())
}

// commandSame fails t, naming what, unless got is want.
func commandSame(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got  %#v\n want %#v", what, got, want)
	}
}

// commandRefused fails t unless err is a refusal whose text is want, with nothing printed.
func commandRefused(t *testing.T, o CommandOutcome, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("not refused: %+v, want %q", o, want)
	}
	commandSame(t, "refusal", err.Error(), want)
	commandSame(t, "outcome", o, CommandOutcome{})
}

// Each flag order reaches wait_agent with the same settings, and --past runs past_target with the
// full slug, the sha and the cut name before the wait.
func TestCommandFlagOrders(t *testing.T) {
	long := "story-with-a-name-well-past-thirty-two"
	for _, args := range [][]string{
		{"--stall", "--idle", "--past", commandSha, long, "500"},
		{"--idle", "--stall", "--past", commandSha, long, "500"},
		{"--past", commandSha, "--stall", "--idle", long, "500"},
		{"--idle", "--past", commandSha, "--stall", long, "500"},
	} {
		f := commandNew(t, "idle\n", 0)
		o, err := f.run(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		cut := "story-with-a-name-well-past-thir"
		commandSame(t, strings.Join(args, " "), o, CommandOutcome{Out: "idle\n"})
		commandSame(t, strings.Join(args, " ")+" calls", f.calls, []string{"past " + long + " " + commandSha + " " + cut, "agent " + cut})
		commandSame(t, strings.Join(args, " ")+" wait", f.waits, []CommandWait{{Name: cut, Timeout: 500, Stall: true, Idle: true}})
	}
}

// With no timeout, or an empty one, the wait takes an hour. A plain wait asks turn_stopped.
func TestCommandDefaultTimeout(t *testing.T) {
	for _, args := range [][]string{{"s1"}, {"s1", ""}} {
		f := commandNew(t, "idle\n", 0)
		if _, err := f.run(args...); err != nil {
			t.Fatal(err)
		}
		commandSame(t, "wait", f.waits, []CommandWait{{Name: "s1", Timeout: CommandTimeoutMs, Stopped: true}})
	}
}

// Each refusal's text, as bash's wait_command printed it after "swarm: " (exit 1), with nothing waited on.
func TestCommandRefusals(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--idle", "--past", "x", "--until-report", "y"}, "wait [--stall] --past <sha> <slug> waits on a builder; it takes no --until-report"},
		{[]string{"--past", "x", "--until-report", "a", "--lead"}, "wait [--stall] --past <sha> <slug> waits on a builder; it takes no --lead"},
		{[]string{"--until-report", "conduct-e-done2"}, "wait --until-report waits only on a conductor (conduct-<epic>), not conduct-e-done2"},
		{[]string{"--until-report", "conduct-e-done"}, "wait --until-report waits only on a conductor (conduct-<epic>), not conduct-e-done"},
		{[]string{"--until-report", "Review-Some-Very-Long-Name-That-Gets-Cut-Here"}, "wait --until-report waits only on a conductor (conduct-<epic>), not review-some-very-long-name-that-"},
		{[]string{}, commandUsage + ": no agent name"},
		{[]string{"--idle"}, commandUsage + ": no agent name"},
		{[]string{"--stall", "--past"}, commandUsage + ": no agent name"},
		{[]string{""}, commandUsage + ": no agent name"},
		{[]string{"s1", "10s"}, commandUsage + ": the timeout is a whole number of milliseconds, not '10s'"},
	} {
		f := commandNew(t, "idle\n", 0)
		o, err := f.run(c.args...)
		commandRefused(t, o, err, c.want)
		for _, call := range f.calls {
			if strings.HasPrefix(call, "agent ") {
				t.Errorf("%v: waited (%s)", c.args, call)
			}
		}
	}
}

// past_target's refusal ends the command before any wait.
func TestCommandPastRefused(t *testing.T) {
	f := commandNew(t, "idle\n", 0)
	f.past = errors.New("wait [--stall] --past <sha> <slug> waits on a builder, not the conductor conduct-e1")
	o, err := f.run("--past", commandSha, "conduct-e1")
	commandRefused(t, o, err, f.past.Error())
	commandSame(t, "calls", f.calls, []string{"past conduct-e1 " + commandSha + " conduct-e1"})
}

// HERDR_ENV unset or 0 is refused before any agent is looked up: no read or wait runs, and a
// missing name is not reached.
func TestCommandOutsideHerdr(t *testing.T) {
	for _, env := range []string{"", "0"} {
		for _, args := range [][]string{{}, {"s1"}, {"--past", commandSha, "s1"}, {"review-s1"}, {"--until-report", "conduct-e1"}} {
			f := commandNew(t, "idle\n", 0)
			f.roles["review-s1"] = "review"
			o, err := Command(args, env, f.deps())
			if !errors.Is(err, ErrCommandOutsideHerdr) {
				t.Errorf("HERDR_ENV=%q %v: got %v, want ErrCommandOutsideHerdr", env, args, err)
			}
			commandSame(t, "outcome", o, CommandOutcome{})
			commandSame(t, "calls", len(f.calls), 0)
		}
	}
}

// --past with --until-report is refused before HERDR_ENV is read.
func TestCommandPastUntilBeforeHerdr(t *testing.T) {
	f := commandNew(t, "idle\n", 0)
	o, err := Command([]string{"--until-report", "x", "--past", "y"}, "", f.deps())
	commandRefused(t, o, err, "wait [--stall] --past <sha> <slug> waits on a builder; it takes no --until-report")
}

// A live conductor is waited on with its report: its wait_agent runs with no --stall, and its
// timeout is the whole wait's.
func TestCommandConductor(t *testing.T) {
	f := commandNew(t, "idle\n", 0)
	f.files["/p/.swarm/conduct-e1.report.md"] = true
	o, err := f.run("--stall", "conduct-e1", "7000")
	if err != nil {
		t.Fatal(err)
	}
	commandSame(t, "outcome", o, CommandOutcome{Out: "idle\n"})
	commandSame(t, "waits", f.waits, []CommandWait{{Name: "conduct-e1", Timeout: 7000}})

	// --idle on a conductor is its WAIT_STOPPED wait, not a builder's: waiting is no WAIT_NOT_IDLE.
	f = commandNew(t, "waiting\n", 0)
	o, _ = f.run("--idle", "conduct-e1")
	commandSame(t, "idle outcome", o, CommandOutcome{Out: "waiting\n"})
	commandSame(t, "idle waits", f.waits, []CommandWait{{Name: "conduct-e1", Timeout: CommandTimeoutMs, Stopped: true}})
}

// --until-report waits with no deadline, its timeout argument unread, a slice at a time.
func TestCommandUntilReport(t *testing.T) {
	// The fake's clock stands still, so a busy slice is one cut short, which ends the wait.
	f := commandNew(t, "busy\n", 1)
	o, err := f.run("--until-report", "conduct-e1", "junk")
	if err != nil {
		t.Fatal(err)
	}
	commandSame(t, "outcome", o, CommandOutcome{Out: "busy\n", Code: 1})
	commandSame(t, "waits", f.waits, []CommandWait{{Name: "conduct-e1", Timeout: ConductorSliceMs, Slice: true}})
}

// A retired conductor's name (-done<n>) is no conductor: it is waited on as any other agent.
func TestCommandRetiredConductor(t *testing.T) {
	f := commandNew(t, "idle\n", 0)
	if _, err := f.run("conduct-e1-done2"); err != nil {
		t.Fatal(err)
	}
	commandSame(t, "waits", f.waits, []CommandWait{{Name: "conduct-e1-done2", Timeout: CommandTimeoutMs, Stopped: true}})
}

// A builder whose slug starts conduct- is a builder by its recorded role: it is waited on with its
// --stall and --past, not as a conductor, and --until-report refuses it.
func TestCommandConductSlugBuilder(t *testing.T) {
	f := commandNew(t, "pushed x\n", 0)
	f.roles["conduct-x"] = "code"
	o, err := f.run("--stall", "--past", commandSha, "conduct-x", "1000")
	if err != nil {
		t.Fatal(err)
	}
	commandSame(t, "outcome", o, CommandOutcome{Out: "pushed x\n"})
	commandSame(t, "waits", f.waits, []CommandWait{{Name: "conduct-x", Timeout: 1000, Stall: true}})

	o, err = f.run("--until-report", "conduct-x")
	commandRefused(t, o, err, "wait --until-report waits only on a conductor (conduct-<epic>), not conduct-x")
}

// A review agent idle at the timeout without its findings file fails with its line; with the
// file it is idle and 0. The file is named from the full slug, the agent by the cut name.
func TestCommandReviewAgent(t *testing.T) {
	slug := "review-a-story-slug-long-enough-to-be-cut"
	n := "review-a-story-slug-long-enough-"
	f := commandNew(t, "idle\n", 0)
	f.roles[n] = "review"
	o, err := f.run(slug, "1000")
	if err != nil {
		t.Fatal(err)
	}
	file := "/p/.swarm/reviews/a-story-slug-long-enough-to-be-cut.md"
	commandSame(t, "outcome", o, CommandOutcome{Out: "idle\n", Err: "swarm: " + n + ": idle with no findings file (" + file + ") at the timeout\n", Code: 1})
	commandSame(t, "waits", f.waits[0], CommandWait{Name: n, Timeout: 1000})

	f = commandNew(t, "idle\n", 0)
	f.roles[n] = "review"
	f.files[file] = true
	o, _ = f.run(slug, "1000")
	commandSame(t, "with findings", o, CommandOutcome{Out: "idle\n"})

	// Any other end is passed on as it is.
	f = commandNew(t, "busy\n", 1)
	f.roles[n] = "review"
	o, _ = f.run(slug, "1000")
	commandSame(t, "busy", o, CommandOutcome{Out: "busy\n", Code: 1})
}

// A builder whose slug starts review- is a builder by its recorded role: no findings form.
func TestCommandReviewSlugBuilder(t *testing.T) {
	f := commandNew(t, "idle\n", 0)
	f.roles["review-cache"] = "builder"
	o, err := f.run("review-cache", "1000")
	if err != nil {
		t.Fatal(err)
	}
	commandSame(t, "outcome", o, CommandOutcome{Out: "idle\n"})
	commandSame(t, "calls", f.calls, []string{"role review-cache", "agent review-cache"})
}

// --idle on a builder: a 0 on anything but idle or done is WAIT_NOT_IDLE (5), its lines printed;
// idle and done stay 0; a failed wait keeps its code.
func TestCommandIdle(t *testing.T) {
	for _, c := range []struct {
		out  string
		code int
		want CommandOutcome
	}{
		{"waiting\n", 0, CommandOutcome{Out: "waiting\n", Code: CommandNotIdle}},
		{"auth\n", 0, CommandOutcome{Out: "auth\n", Code: CommandNotIdle}},
		{"idle\n", 0, CommandOutcome{Out: "idle\n"}},
		{"done\n", 0, CommandOutcome{Out: "done\n"}},
		{"stepping up: s1: to opus\nlongest-running: none\n", 0, CommandOutcome{Out: "stepping up: s1: to opus\nlongest-running: none\n", Code: CommandNotIdle}},
		{"stuck: api error\n", 4, CommandOutcome{Out: "stuck: api error\n", Code: 4}},
		{"", 1, CommandOutcome{Code: 1}},
	} {
		f := commandNew(t, c.out, c.code)
		o, err := f.run("--idle", "s1")
		if err != nil {
			t.Fatal(err)
		}
		commandSame(t, c.out, o, c.want)
		commandSame(t, "wait", f.waits, []CommandWait{{Name: "s1", Timeout: CommandTimeoutMs, Idle: true}})
	}

	// Without --idle, waiting is a 0 like any other.
	f := commandNew(t, "waiting\n", 0)
	o, _ := f.run("s1")
	commandSame(t, "no --idle", o, CommandOutcome{Out: "waiting\n"})
}
