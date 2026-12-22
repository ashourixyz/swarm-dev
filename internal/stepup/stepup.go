// Package stepup is swarm.sh step-up's rules: hand a story's build to escalate_ladder's next model.
// stepup.go holds step_up itself (bin/lib/lifecycle.sh), its triggers and step_role (bin/swarm.sh).
// Nothing runs it yet: the rules other files and packages own (the story check, the ladder, the
// marker, the failed step-up, the close, the stalled reads and the rung's start) come in as funcs.
package stepup

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// stepUpRedHeads is STEP_UP_RED_HEADS: the CI-red heads that step a build up.
const stepUpRedHeads = "2"

// The roles and trigger step_up reads by name.
const (
	stepUpEscalate   = "escalate"
	stepUpCodeSonnet = "code-sonnet"
	stepUpCode       = "code"
	stepUpCodeRisky  = "code-risky"
	stepUpStalled    = "stalled"
)

// The files beside a story's brief: the marker and the findings a findings step-up pastes.
const (
	stepUpMarkerSuffix   = ".step-up"
	stepUpFindingsSuffix = ".findings.md"
)

// stepUpDie starts a die's line on stderr, as bash's die does.
const stepUpDie = "swarm: "

// stepUpReadsRE is the form of the stalled reads a _step-up may be passed.
var stepUpReadsRE = regexp.MustCompile(`^bg=[01] test=[01] sign=[01]$`)

// stepUpSignals is the exit status past 128 for each stop stopContext names as its cause
// (cmd/swarm/signals.go), the same number on every system swarm-dev runs on.
var stepUpSignals = map[string]int{"SIGHUP": 1, "SIGINT": 2, "SIGTERM": 15}

// StepUpExit is a stop that is no die: step_up exits with Code, its words already said on stderr (a
// refusal require_trusted printed, git's own error).
type StepUpExit struct{ Code int }

// Error names the code.
func (e *StepUpExit) Error() string { return "exit " + strconv.Itoa(e.Code) }

// Triggers is STEP_UP_TRIGGERS, with rounds as step_up_findings: why a build is handed up the ladder.
func Triggers(rounds string) []string {
	return []string{"findings-" + rounds, "ci-red-" + stepUpRedHeads, stepUpStalled, "no-pr"}
}

// TriggerError is step_up's refusal of a trigger that is not one of Triggers, or "" when it is one.
func TriggerError(trigger, rounds string) string {
	t := Triggers(rounds)
	if slices.Contains(t, trigger) {
		return ""
	}
	return "step-up: the trigger must be one of " + strings.Join(t, ", ") + " (swarm.sh step-up <slug> <trigger>)"
}

// StepRole is step_role: the role a step-up from a build of role starts on model. escalate on
// escalate's model; a code build (code, code-sonnet, code-risky) code-sonnet on code-sonnet's model
// and code on any other; any other its own role. Its error is a policy read's.
func StepRole(role, model string, s policy.Settings) (string, error) {
	m, err := stepUpModel(stepUpEscalate, s)
	if err != nil {
		return "", err
	}
	if model == m {
		return stepUpEscalate, nil
	}
	if role != stepUpCode && role != stepUpCodeSonnet && role != stepUpCodeRisky {
		return role, nil
	}
	if m, err = stepUpModel(stepUpCodeSonnet, s); err != nil {
		return "", err
	}
	if model == m {
		return stepUpCodeSonnet, nil
	}
	return stepUpCode, nil
}

// stepUpModel is the model on role's policy line, its second word.
func stepUpModel(role string, s policy.Settings) (string, error) {
	line, err := policy.Line(role, s)
	if err != nil {
		return "", err
	}
	if w := strings.Fields(line); len(w) > 1 {
		return w[1], nil
	}
	return "", nil
}

// StepUpFailure is what Failed is given once the marker is written: the status the step-up ends
// with, the die's first line (empty when none was said, as on a stop), and whether the old builder
// was closed and whether its pane was kept open, which together make a stop inside the close a
// refusal (step_up_failed's rule).
type StepUpFailure struct {
	Slug, Why    string
	Status       int
	Closed, Kept bool
}

// StepUpDeps is what StepUp reads and acts through. Each func's error is a die, its text bash's
// without "swarm: ", or a *StepUpExit when the func said its words itself.
//
// Story is step_up_story, giving the repo dir; Worktree is worktree_for. Rank says a model is one of
// LADDER_MODELS (model_rank); Next is ladder_next. StoryEnv is story_env's refusal of an env: name;
// Trusted require_trusted; Goal goal_preflight; GitDir git rev-parse --git-dir in the worktree.
// StallReads is stall_reads for the slug's agent, read fresh. Marker is step_up_marker. Shut is
// shut_agent, whose plain error is a die with the pane kept (close_end's 5). Start is start_rung.
// Failed is step_up_failed, giving the status the step-up exits with. Err is stderr.
type StepUpDeps struct {
	Store      iface.Store
	Story      func(slug string) (src string, err error)
	Worktree   func(src, slug string) string
	Rank       func(model string) (int, bool)
	Next       func(model string) (string, bool)
	StoryEnv   func(slug string) error
	Trusted    func(wt string) error
	Goal       func(slug, src string) error
	GitDir     func(wt string) error
	StallReads func(slug string) string
	Marker     func(file, first string, pid int, closed bool) error
	Shut       func(ctx context.Context, slug string) (closeagent.ShutResult, error)
	Start      func(ctx context.Context, slug string) error
	Failed     func(f StepUpFailure) int
	Err        io.Writer
}

// StepUpInput is one step-up: swarm.sh step-up <slug> <trigger> [findings], or _step-up with Auto.
// Reads is the stalled reads the wiring was passed, taken only on the auto path.
// Pid is the dispatching swarm.sh's, for the marker. Ladder is escalate_ladder, Rounds
// step_up_findings, Models LADDER_MODELS as a message names them, BuilderRoles BUILDER_ROLES.
// AgentsLog is agents.tsv's path and Briefs .swarm/briefs.
type StepUpInput struct {
	Slug, Trigger, Findings string
	Auto                    bool
	Reads                   string
	Pid                     int
	Ladder, Rounds, Models  string
	BuilderRoles            []string
	Policy                  policy.Settings
	AgentsLog, Briefs       string
}

// stepUpRun is one step-up: what it was given and what it found on the way.
type stepUpRun struct {
	ctx                         context.Context
	d                           StepUpDeps
	in                          StepUpInput
	brief                       string
	src, wt, from, to, role, ln string
}

// StepUp is step_up, giving its exit status: every refusal before the close in bash's order, with
// nothing closed; the findings copied beside the brief; the marker; the old builder shut (a kept or
// refused pane refuses, marker and findings gone); the marker again with closed; the rung started.
// From the marker on, a failure, or a stop (ctx ended with a signal's name as its cause), goes to
// Failed, as bash's EXIT trap does; a stop before it exits 128 + the signal's number, before the
// findings are touched.
func StepUp(ctx context.Context, d StepUpDeps, in StepUpInput) int {
	r := &stepUpRun{ctx: ctx, d: d, in: in, brief: filepath.Join(in.Briefs, in.Slug)}
	if code, done := r.before(r.refusals()); done {
		return code
	}
	if code, done := r.before(r.prepare()); done {
		return code
	}
	if err := d.Marker(r.brief+stepUpMarkerSuffix, r.ln, in.Pid, false); err != nil {
		return r.say(err)
	}
	return r.close()
}

// before ends a step-up before its marker: on a stop, with 128 + the signal's number and nothing said,
// as bash's signal ends it whatever the step it cut; else on err, said.
func (r *stepUpRun) before(err error) (int, bool) {
	if code, stopped := stepUpStopped(r.ctx); stopped {
		return code, true
	}
	if err != nil {
		return r.say(err), true
	}
	return 0, false
}

// refusals is every refusal before the findings are copied, in step_up's order. A stop between two
// steps ends them, nil, for before to say: as bash's signal, it runs no step after the one it cut.
func (r *stepUpRun) refusals() error {
	in := r.in
	steps := []func() error{
		func() error { return stepUpRefuse(TriggerError(in.Trigger, in.Rounds)) },
		func() error {
			if in.Ladder == "" {
				return stepUpRefuse("step-up: escalate_ladder is empty (off), so there is no next model; nothing was closed")
			}
			return nil
		},
		r.story,
		r.build,
		func() error { return r.d.StoryEnv(in.Slug) },
		func() error { return r.d.Trusted(r.wt) },
		func() error { return r.d.Goal(in.Slug, r.src) },
		func() error { return r.d.GitDir(r.wt) },
	}
	for _, step := range steps {
		if _, stopped := stepUpStopped(r.ctx); stopped {
			return nil
		}
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// stepUpRefuse is msg as a die, or nil when empty.
func stepUpRefuse(msg string) error {
	if msg == "" {
		return nil
	}
	return errors.New(msg)
}

// story is step_up_story, then the story's worktree.
func (r *stepUpRun) story() error {
	src, err := r.d.Story(r.in.Slug)
	if err != nil {
		return err
	}
	r.src, r.wt = src, r.d.Worktree(src, r.in.Slug)
	return nil
}

// build checks the newest agents.tsv line is a build on a ladder model below the top rung, and picks
// the rung's model and role, which policy must know.
func (r *stepUpRun) build() error {
	slug := r.in.Slug
	last := stepUpNewest(r.d.Store, r.in.AgentsLog, report.AgentName(slug))
	fromrole, from, _ := strings.Cut(strings.TrimSpace(last), " ")
	r.from = strings.TrimSpace(from)
	_, ranked := r.d.Rank(r.from)
	if fromrole == "" || !slices.Contains(r.in.BuilderRoles, fromrole) || !ranked {
		if last == "" {
			last = "none"
		}
		return errors.New("step-up: " + slug + "'s newest agents.tsv line is not a build on one of " + r.in.Models + " (" + last + "); nothing was closed")
	}
	to, ok := r.d.Next(r.from)
	if !ok {
		return errors.New("step-up: " + slug + "'s builder is on " + r.from + ", at or above escalate_ladder's top rung, so there is no next model; nothing was closed")
	}
	r.to = to
	role, err := StepRole(fromrole, to, r.in.Policy)
	if err != nil {
		// step_role's read said why on stderr, as binary_run policy dies.
		stepUpLine(r.d.Err, stepUpDie+err.Error())
		return errors.New("step-up: swarm.sh policy could not be read (see above); nothing was closed")
	}
	r.role = role
	if _, err := policy.Line(role, r.in.Policy); err != nil {
		return errors.New("step-up: " + slug + "'s build is " + fromrole + ", which steps up as " + role + ", a role nothing starts now; nothing was closed")
	}
	return nil
}

// stepUpNewest is `<role> <model>` from the last agents.tsv line for agent name, or "" when none (or
// the log cannot be read).
func stepUpNewest(s iface.Store, path, name string) string {
	data, err := s.ReadFile(path)
	if err != nil {
		return ""
	}
	last := ""
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, "\t")
		if len(f) > 2 && f[2] == name {
			last = f[1] + " "
			if len(f) > 4 {
				last += f[4] // outcome-scan: ok agents.tsv, whose fifth field is the model
			}
		}
	}
	return last
}

// prepare copies the findings beside the brief (first: a marker is left only by a step-up that got
// as far as closing the builder) and makes the marker's first line, with a stalled one's reads.
func (r *stepUpRun) prepare() error {
	s := r.d.Store
	if err := s.MkdirAll(r.in.Briefs); err != nil {
		return err
	}
	findings := r.brief + stepUpFindingsSuffix
	if err := stepUpRemove(s, findings); err != nil {
		return err
	}
	if r.in.Findings != "" {
		if err := stepUpCopy(s, r.in.Findings, findings); err != nil {
			return err
		}
	}
	r.ln = r.in.Trigger + " " + r.from + " " + r.to + " " + r.role
	if reads := r.reads(); reads != "" {
		r.ln += " " + reads
	}
	return nil
}

// stepUpCopy is cp src dest for a dest that is not there: dest gets src's mode less the umask.
func stepUpCopy(s iface.Store, src, dest string) error {
	info, err := s.Stat(src)
	if err != nil {
		return errors.New("step-up: the findings file " + src + " could not be read: " + err.Error())
	}
	data, err := s.ReadFile(src)
	if err != nil {
		return errors.New("step-up: the findings file " + src + " could not be read: " + err.Error())
	}
	return s.WriteFilePerm(dest, data, info.Mode().Perm())
}

// reads is a stalled step-up's bg= test= sign=: as passed on the auto path, in its form; else fresh.
func (r *stepUpRun) reads() string {
	if r.in.Trigger != stepUpStalled {
		return ""
	}
	if r.in.Auto && stepUpReadsRE.MatchString(r.in.Reads) {
		return r.in.Reads
	}
	return r.d.StallReads(r.in.Slug)
}

// close shuts the old builder, marks it closed and starts the rung; from here each failure or stop
// goes to Failed.
func (r *stepUpRun) close() int {
	if code, stopped := stepUpStopped(r.ctx); stopped {
		// While the marker was written: nothing is closed yet, and the trap is set.
		return r.failed(code, "", false, false)
	}
	shut, err := r.d.Shut(r.ctx, r.in.Slug)
	kept := stepUpKept(shut, err)
	if code, stopped := stepUpStopped(r.ctx); stopped {
		return r.failed(code, "", false, kept)
	}
	if err != nil {
		return r.failed(r.say(err), stepUpWhy(err), false, kept)
	}
	if kept {
		return r.kept(shut)
	}
	if err := r.d.Marker(r.brief+stepUpMarkerSuffix, r.ln, r.in.Pid, true); err != nil {
		return r.failedErr(err)
	}
	if code, stopped := stepUpStopped(r.ctx); stopped {
		return r.failed(code, "", true, false)
	}
	err = r.d.Start(r.ctx, r.in.Slug)
	if code, stopped := stepUpStopped(r.ctx); stopped {
		return r.failed(code, "", true, false)
	}
	if err != nil {
		return r.failedErr(err)
	}
	return 0
}

// stepUpKept is whether Shut left the pane open: kept or refused, or a die of the close's (a plain
// error); a *StepUpExit is a close that stopped with the pane not known to be open (close_end's other
// codes, which leave CLOSE_PANE_KEPT unset).
func stepUpKept(shut closeagent.ShutResult, err error) bool {
	var exit *StepUpExit
	if err != nil {
		return !errors.As(err, &exit)
	}
	return shut != closeagent.ShutClosed
}

// kept is the refusal of a pane the close kept open, or refused: the old builder may still be
// working in the worktree, so no second one starts there. Nothing changed, so marker and findings go.
func (r *stepUpRun) kept(shut closeagent.ShutResult) int {
	for _, f := range []string{r.brief + stepUpMarkerSuffix, r.brief + stepUpFindingsSuffix} {
		if err := stepUpRemove(r.d.Store, f); err != nil {
			return r.say(err)
		}
	}
	slug := r.in.Slug
	if shut == closeagent.ShutRefused {
		return r.say(errors.New("step-up: " + slug + "'s builder pane was not closed (see above), so nothing was stepped up"))
	}
	return r.say(errors.New("step-up: " + slug + "'s builder pane could not be closed, so it may still be working in its worktree; nothing was stepped up"))
}

// failedErr is a failure after the close: said, then Failed.
func (r *stepUpRun) failedErr(err error) int {
	return r.failed(r.say(err), stepUpWhy(err), true, false)
}

// failed hands the failure to Failed and gives its status.
func (r *stepUpRun) failed(status int, why string, closed, kept bool) int {
	return r.d.Failed(StepUpFailure{Slug: r.in.Slug, Why: why, Status: status, Closed: closed, Kept: kept})
}

// say says err as a die, unless it is a *StepUpExit, whose words are said, and gives its status.
func (r *stepUpRun) say(err error) int {
	var exit *StepUpExit
	if errors.As(err, &exit) {
		return exit.Code
	}
	stepUpLine(r.d.Err, stepUpDie+err.Error())
	return 1
}

// stepUpWhy is the first line of a die's text, which bash's DIE_FILE keeps; "" for a *StepUpExit.
func stepUpWhy(err error) string {
	var exit *StepUpExit
	if errors.As(err, &exit) {
		return ""
	}
	why, _, _ := strings.Cut(err.Error(), "\n")
	return why
}

// stepUpStopped is 128 + the signal's number when ctx ended on a stop.
func stepUpStopped(ctx context.Context) (int, bool) {
	if ctx.Err() == nil {
		return 0, false
	}
	cause := context.Cause(ctx)
	if cause == nil {
		return 0, false
	}
	n, ok := stepUpSignals[cause.Error()]
	return 128 + n, ok
}

// stepUpRemove is rm -f.
func stepUpRemove(s iface.Store, path string) error {
	if err := s.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// stepUpLine writes line and a newline to w; a stderr that fails to take it changes nothing.
func stepUpLine(w io.Writer, line string) { _, _ = io.WriteString(w, line+"\n") }
