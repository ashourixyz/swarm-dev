package stepup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/policy"
)

// Every case's want is what bash's step_up printed, exited with and left, run with the same stubs
// (step_up, step_up_marker, step_up_failed, step_role and die taken from bin/, every other step stubbed
// as each fake here does, findings-3 on s1 unless a case says else, escalate_ladder sonnet,opus,fable).

// stepUpTestPid is the marker's pid.
const stepUpTestPid = 4242

// stepUpTestCase is one step-up and what bash's did.
type stepUpTestCase struct {
	name     string
	in       func(*StepUpInput)
	fake     stepUpTestFake
	agents   string // agents.tsv; empty is a code build of s1 on sonnet
	rc       int
	out, err string
	calls    []string
	files    map[string]string
}

// stepUpTestFake is what the case's fakes do.
type stepUpTestFake struct {
	storyDie, envDie, goalDie string
	untrusted, noGit          bool
	shut                      string // kept, refused, die, stop, stop-kept
	start                     string // die, stop
	markerStop                string // first, closed: a stop while that marker is written
	goalStop                  string // a stop during goal_preflight, which then returns this die ("-" for none)
}

// stepUpTestRun is one fake run: its files, output and the calls its fakes logged.
type stepUpTestRun struct {
	root, briefs string
	out, err     bytes.Buffer
	calls        []string
	stopped      bool // a fake has stopped the step-up
}

func TestStepUp(t *testing.T) {
	const marker = "findings-3 sonnet opus code\npid 4242\n"
	cases := []stepUpTestCase{
		{name: "trigger", in: func(in *StepUpInput) { in.Trigger = "bad" }, rc: 1,
			err: "swarm: step-up: the trigger must be one of findings-3, ci-red-2, stalled, no-pr (swarm.sh step-up <slug> <trigger>)\n"},
		{name: "ladder", in: func(in *StepUpInput) { in.Ladder = "" }, rc: 1,
			err: "swarm: step-up: escalate_ladder is empty (off), so there is no next model; nothing was closed\n"},
		{name: "story", fake: stepUpTestFake{storyDie: "step-up: s1 is kind: lead, which no agent builds; nothing was closed"}, rc: 1,
			err: "swarm: step-up: s1 is kind: lead, which no agent builds; nothing was closed\n"},
		{name: "none", agents: "\n", rc: 1,
			err: "swarm: step-up: s1's newest agents.tsv line is not a build on one of haiku sonnet opus fable (none); nothing was closed\n"},
		{name: "review", agents: "x\treview\ts1\tw\topus\n", rc: 1,
			err: "swarm: step-up: s1's newest agents.tsv line is not a build on one of haiku sonnet opus fable (review opus); nothing was closed\n"},
		{name: "top", agents: "x\tcode\ts1\tw\tfable\n", rc: 1,
			err: "swarm: step-up: s1's builder is on fable, at or above escalate_ladder's top rung, so there is no next model; nothing was closed\n"},
		{name: "verify", agents: "x\tverify\ts1\tw\tsonnet\n", rc: 1,
			err: "swarm: step-up: s1's build is verify, which steps up as verify, a role nothing starts now; nothing was closed\n"},
		{name: "policy", in: func(in *StepUpInput) { in.Policy.MinModel = "x" }, rc: 1,
			err: "swarm: min_model is 'x', not one of haiku sonnet opus fable\nswarm: step-up: swarm.sh policy could not be read (see above); nothing was closed\n"},
		{name: "env", fake: stepUpTestFake{envDie: "env: X is not set here"}, rc: 1, err: "swarm: env: X is not set here\n"},
		{name: "trusted", fake: stepUpTestFake{untrusted: true}, rc: 1, err: "swarm: Claude Code does not trust ROOT/wt yet\n"},
		{name: "goal", fake: stepUpTestFake{goalDie: "goal: refused"}, rc: 1, err: "swarm: goal: refused\n"},
		// Not recorded: bash's signal ends it in the step it cuts, saying nothing and touching no file.
		{name: "goal_stop_die", in: stepUpTestFindings, fake: stepUpTestFake{goalStop: "goal: cut"}, rc: 130},
		{name: "goal_stop", in: stepUpTestFindings, fake: stepUpTestFake{goalStop: "-"}, rc: 130},
		{name: "gitdir", fake: stepUpTestFake{noGit: true}, rc: 128, err: "fatal: not a git repository\n"},
		{name: "findings", in: stepUpTestFindings,
			calls: []string{"shut s1", "start s1 findings-3 sonnet opus code|pid 4242|closed"},
			files: map[string]string{"s1.findings.md": "the findings\n"}},
		{name: "stalled_auto", in: stepUpTestStalled(true, "bg=1 test=0 sign=0"),
			calls: []string{"shut s1", "start s1 stalled sonnet opus code bg=1 test=0 sign=0|pid 4242|closed"}},
		{name: "stalled_auto_bad", in: stepUpTestStalled(true, "bg=2 test=0 sign=0"),
			calls: []string{"stall_reads s1", "shut s1", "start s1 stalled sonnet opus code bg=0 test=1 sign=0|pid 4242|closed"}},
		{name: "stalled_hand", in: stepUpTestStalled(false, "bg=1 test=0 sign=0"),
			calls: []string{"stall_reads s1", "shut s1", "start s1 stalled sonnet opus code bg=0 test=1 sign=0|pid 4242|closed"}},
		{name: "kept", in: stepUpTestFindings, fake: stepUpTestFake{shut: "kept"}, rc: 1, calls: []string{"shut s1"},
			err: "swarm: step-up: s1's builder pane could not be closed, so it may still be working in its worktree; nothing was stepped up\n"},
		{name: "refused", in: stepUpTestFindings, fake: stepUpTestFake{shut: "refused"}, rc: 1, calls: []string{"shut s1"},
			err: "swarm: close: refused\nswarm: step-up: s1's builder pane was not closed (see above), so nothing was stepped up\n"},
		{name: "shut_die", in: stepUpTestFindings, fake: stepUpTestFake{shut: "die"}, rc: 1, calls: []string{"shut s1"},
			err: "swarm: close: herdr failed\n"},
		{name: "shut_stop", fake: stepUpTestFake{shut: "stop"}, rc: 143,
			calls: []string{"shut s1", "event step-up:failed s1 ok (exit 143)", "note s1 exit 143"},
			files: map[string]string{"s1.step-up": marker}},
		// Not recorded: bash's close sets CLOSE_PANE_KEPT only once the binary ends; this is
		// step_up_failed's rule for a stop with the pane kept, a refusal with its marker gone.
		{name: "shut_stop_kept", fake: stepUpTestFake{shut: "stop-kept"}, rc: 143, calls: []string{"shut s1"}},
		// Not recorded: bash's signal lands between two commands, here the marker's write and the start.
		{name: "marker_stop_first", fake: stepUpTestFake{markerStop: "first"}, rc: 143,
			calls: []string{"event step-up:failed s1 ok (exit 143)", "note s1 exit 143"},
			files: map[string]string{"s1.step-up": marker}},
		{name: "marker_stop", fake: stepUpTestFake{markerStop: "closed"}, rc: 143,
			calls: []string{"shut s1", "event step-up:failed s1 ok (exit 143)", "note s1 exit 143"},
			files: map[string]string{"s1.step-up": marker + "closed\n"}},
		{name: "start_die", fake: stepUpTestFake{start: "die"}, rc: 1, err: "swarm: step-up: start failed\n",
			calls: []string{"shut s1", "start s1 findings-3 sonnet opus code|pid 4242|closed",
				"event step-up:failed s1 ok (step-up: start failed)", "note s1 step-up: start failed"},
			files: map[string]string{"s1.step-up": marker + "closed\n"}},
		{name: "start_stop", fake: stepUpTestFake{start: "stop"}, rc: 143,
			calls: []string{"shut s1", "start s1 findings-3 sonnet opus code|pid 4242|closed",
				"event step-up:failed s1 ok (exit 143)", "note s1 exit 143"},
			files: map[string]string{"s1.step-up": marker + "closed\n"}},
		{name: "start_die_auto", in: func(in *StepUpInput) { in.Auto = true }, fake: stepUpTestFake{start: "die"}, rc: 4,
			out: "step-up failed: s1 stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume s1 once the cause is fixed; leave s1 alone: do not close, retry, tell or list it\n",
			err: "swarm: step-up: start failed\n",
			calls: []string{"shut s1", "start s1 findings-3 sonnet opus code|pid 4242|closed",
				"event step-up:failed s1 ok (step-up: start failed)", "note s1 step-up: start failed"},
			files: map[string]string{"s1.step-up": marker + "closed\n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := stepUpTestStep(t, tc)
			stepUpTestEq(t, tc.out, r.out.String(), "stdout")
			stepUpTestEq(t, tc.err, strings.ReplaceAll(r.err.String(), r.root, "ROOT"), "stderr")
			stepUpTestEq(t, tc.calls, r.calls, "calls")
			stepUpTestEq(t, stepUpTestOrNone(tc.files), stepUpTestFiles(t, r.briefs), "briefs")
			if f, ok := tc.files["s1.findings.md"]; ok && f != "" {
				// cp's mode: the source's 0600, never widened by the umask.
				info, err := os.Stat(filepath.Join(r.briefs, "s1.findings.md"))
				stepUpTestMust(t, err)
				stepUpTestEq(t, os.FileMode(0o600), info.Mode().Perm(), "findings mode")
			}
		})
	}
}

// stepUpTestStep runs tc's step-up over a temp root and gives what it did.
func stepUpTestStep(t *testing.T, tc stepUpTestCase) *stepUpTestRun {
	t.Helper()
	r := &stepUpTestRun{root: t.TempDir()}
	r.briefs = filepath.Join(r.root, "briefs")
	agents := tc.agents
	if agents == "" {
		agents = "x\tcode\ts1\tw\tsonnet\n"
	}
	log := filepath.Join(r.root, "agents.tsv")
	stepUpTestMust(t, os.WriteFile(log, []byte(agents), 0o600))
	stepUpTestMust(t, os.WriteFile(filepath.Join(r.root, "f.md"), []byte("the findings\n"), 0o600))
	in := StepUpInput{Slug: "s1", Trigger: "findings-3", Pid: stepUpTestPid, Ladder: "sonnet,opus,fable", Rounds: "3",
		Models: "haiku sonnet opus fable", BuilderRoles: strings.Fields("code code-risky code-sonnet docs chore escalate verify"),
		Policy: policy.Settings{MinModel: "haiku", RiskyEffort: "xhigh"}, AgentsLog: log, Briefs: r.briefs}
	if tc.in != nil {
		tc.in(&in)
	}
	if in.Findings != "" {
		in.Findings = filepath.Join(r.root, in.Findings)
	}
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	rc := StepUp(ctx, r.deps(tc.fake, in.Auto, stop), in)
	stepUpTestEq(t, tc.rc, rc, "status")
	return r
}

// deps is the fakes, each doing what the recording's stub did.
func (r *stepUpTestRun) deps(f stepUpTestFake, auto bool, cancel context.CancelCauseFunc) StepUpDeps {
	s := store.Files{}
	stop := func(cause error) { r.stopped = true; cancel(cause) }
	return StepUpDeps{
		Store:    s,
		Story:    func(string) (string, error) { return r.root, stepUpTestDie(f.storyDie) },
		Worktree: func(string, string) string { return filepath.Join(r.root, "wt") },
		Rank: func(m string) (int, bool) {
			i := strings.Index(" haiku sonnet opus fable ", " "+m+" ")
			return i, i >= 0
		},
		Next: func(m string) (string, bool) {
			next := map[string]string{"haiku": "opus", "sonnet": "opus", "opus": "fable"}[m]
			return next, next != ""
		},
		StoryEnv: func(string) error { return stepUpTestDie(f.envDie) },
		Trusted: func(wt string) error {
			if !f.untrusted {
				return nil
			}
			stepUpLine(&r.err, "swarm: Claude Code does not trust "+wt+" yet")
			return &StepUpExit{Code: 1}
		},
		Goal: func(string, string) error {
			if f.goalStop == "" {
				return stepUpTestDie(f.goalDie)
			}
			stop(errors.New("SIGINT"))
			return stepUpTestDie(strings.TrimPrefix(f.goalStop, "-"))
		},
		GitDir: func(string) error {
			r.after("gitdir")
			if !f.noGit {
				return nil
			}
			stepUpLine(&r.err, "fatal: not a git repository")
			return &StepUpExit{Code: 128}
		},
		StallReads: func(slug string) string { r.calls = append(r.calls, "stall_reads "+slug); return "bg=0 test=1 sign=0" },
		Marker: func(file, first string, pid int, closed bool) error {
			if f.markerStop == map[bool]string{false: "first", true: "closed"}[closed] {
				defer stop(errors.New("SIGTERM"))
			}
			return stepUpTestMarker(file, first, pid, closed)
		},
		Shut:   r.shut(f.shut, stop),
		Start:  r.start(s, f.start, stop),
		Failed: r.failed(s, auto),
		Err:    &r.err,
	}
}

// after logs a call of step once a fake has stopped the step-up, which no case's want holds.
func (r *stepUpTestRun) after(step string) {
	if r.stopped {
		r.calls = append(r.calls, step+" after the stop")
	}
}

// shut is shut_agent's stub: closed, or as the case says.
func (r *stepUpTestRun) shut(how string, stop func(error)) func(context.Context, string) (closeagent.ShutResult, error) {
	return func(_ context.Context, slug string) (closeagent.ShutResult, error) {
		r.after("shut")
		r.calls = append(r.calls, "shut "+slug)
		switch how {
		case "kept":
			return closeagent.ShutKept, nil
		case "refused":
			stepUpLine(&r.err, "swarm: close: refused")
			return closeagent.ShutRefused, nil
		case "die":
			return closeagent.ShutKept, errors.New("close: herdr failed")
		case "stop":
			stop(errors.New("SIGTERM"))
		case "stop-kept":
			stop(errors.New("SIGTERM"))
			return closeagent.ShutKept, nil
		}
		return closeagent.ShutClosed, nil
	}
}

// start is start_rung's stub: it logs the marker it found, then drops it, or fails as the case says.
func (r *stepUpTestRun) start(s store.Files, how string, stop func(error)) func(context.Context, string) error {
	return func(_ context.Context, slug string) error {
		m := filepath.Join(r.briefs, slug+stepUpMarkerSuffix)
		data, err := s.ReadFile(m)
		if err != nil {
			return err
		}
		r.calls = append(r.calls, "start "+slug+" "+strings.ReplaceAll(strings.TrimSuffix(string(data), "\n"), "\n", "|"))
		switch how {
		case "die":
			return errors.New("step-up: start failed")
		case "stop":
			stop(errors.New("SIGTERM"))
			return errors.New("killed")
		}
		return s.Remove(m)
	}
}

// failed is step_up_failed's: a stop inside the close with the pane kept is a refusal, its marker
// and findings gone; else the event and the note, then on the auto path its text and STEP_UP_PARTWAY.
func (r *stepUpTestRun) failed(s store.Files, auto bool) func(StepUpFailure) int {
	return func(f StepUpFailure) int {
		if !f.Closed && f.Kept {
			_ = stepUpRemove(s, filepath.Join(r.briefs, f.Slug+stepUpMarkerSuffix))
			_ = stepUpRemove(s, filepath.Join(r.briefs, f.Slug+stepUpFindingsSuffix))
			return f.Status
		}
		why := f.Why
		if why == "" {
			why = "exit " + strconv.Itoa(f.Status)
		}
		r.calls = append(r.calls, "event step-up:failed "+f.Slug+" ok ("+why+")", "note "+f.Slug+" "+why)
		if !auto {
			return f.Status
		}
		stepUpLine(&r.out, "step-up failed: "+f.Slug+" stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume "+f.Slug+" once the cause is fixed; leave "+f.Slug+" alone: do not close, retry, tell or list it")
		return 4
	}
}

// stepUpTestMarker is step_up_marker's format.
func stepUpTestMarker(file, first string, pid int, closed bool) error {
	data := first + "\npid " + strconv.Itoa(pid) + "\n"
	if closed {
		data += "closed\n"
	}
	return os.WriteFile(file, []byte(data), 0o600)
}

// stepUpTestDie is msg as a die, or nil when empty.
func stepUpTestDie(msg string) error {
	if msg == "" {
		return nil
	}
	return errors.New(msg)
}

// stepUpTestFindings is a findings step-up with its file.
func stepUpTestFindings(in *StepUpInput) { in.Findings = "f.md" }

// stepUpTestStalled is a stalled step-up passed reads, on the auto path or by hand.
func stepUpTestStalled(auto bool, reads string) func(*StepUpInput) {
	return func(in *StepUpInput) { in.Trigger, in.Auto, in.Reads = "stalled", auto, reads }
}

// stepUpTestFiles is each file under the briefs folder and what it holds.
func stepUpTestFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return got
	}
	stepUpTestMust(t, err)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		stepUpTestMust(t, err)
		got[e.Name()] = string(data)
	}
	return got
}

// stepUpTestOrNone is files, or an empty map for none.
func stepUpTestOrNone(files map[string]string) map[string]string {
	if files == nil {
		return map[string]string{}
	}
	return files
}

func TestStepRole(t *testing.T) {
	s := policy.Settings{MinModel: "haiku", RiskyEffort: "xhigh"}
	// bash's step_role for each: escalate on Fable, code-sonnet on Sonnet, code on any other, any other
	// role its own.
	for _, c := range []struct{ role, model, want string }{
		{"code", "opus", "code"}, {"code-sonnet", "opus", "code"}, {"code-risky", "sonnet", "code-sonnet"},
		{"escalate", "opus", "escalate"}, {"code", "fable", "escalate"}, {"docs", "opus", "docs"},
	} {
		got, err := StepRole(c.role, c.model, s)
		stepUpTestMust(t, err)
		stepUpTestEq(t, c.want, got, c.role+" "+c.model)
	}
}

func TestStepRolePolicyFails(t *testing.T) {
	got, err := StepRole("code", "opus", policy.Settings{MinModel: "x"})
	stepUpTestEq(t, "", got)
	stepUpTestEq(t, "min_model is 'x', not one of haiku sonnet opus fable", fmt.Sprint(err), "error")
}

func TestTriggers(t *testing.T) {
	stepUpTestEq(t, []string{"findings-4", "ci-red-2", "stalled", "no-pr"}, Triggers("4"))
	stepUpTestEq(t, "", TriggerError("ci-red-2", "4"))
	stepUpTestEq(t, "step-up: the trigger must be one of findings-4, ci-red-2, stalled, no-pr (swarm.sh step-up <slug> <trigger>)", TriggerError("findings-3", "4"))
}

// stepUpTestEq fails t, naming what, unless got is want.
func stepUpTestEq(t *testing.T, want, got any, what ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s:\nwant %q\ngot  %q", strings.Join(what, " "), want, got)
	}
}

// stepUpTestMust stops t on err.
func stepUpTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
