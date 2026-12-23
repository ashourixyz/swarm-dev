// This file holds codex_review (bin/swarm.sh): Review, the whole of `swarm.sh codex-review <base>`.
// It runs codex through iface.Codex, stops it with Stop, reads its log with Limit, Unreachable, Asked
// and Findings, decides each step with After, and hands codex's place to Fallback.

package codexreview

import (
	"context"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The defaults of codex-review's seams, in whole seconds: ReviewGraceSeconds is CODEX_GRACE, how long
// a TERMed codex has before what is left of it is KILLed, and how long the copy of its output may run
// on once it has exited; ReviewRetrySeconds is CODEX_RETRY_SECONDS, how long it waits after codex's
// rate limit before it runs codex once more.
const (
	ReviewGraceSeconds = 3
	ReviewRetrySeconds = 60
)

// reviewUnreachableGrace is CODEX_UNREACHABLE_GRACE: how long codex's output must look unreachable
// before codex is stopped. Not at once: on Azure Foundry codex prints five reconnect lines before its
// rate-limit line, and a codex stopped at its third would never reach the rate limit's retry.
const reviewUnreachableGrace = 15 * time.Second

// reviewPollSeconds is the poll's step before the sleep scale, as bash's `scaled 1`.
const reviewPollSeconds = 1

// The words Review reads and writes.
const (
	reviewOff      = "off"           // the codex setting that starts no codex
	reviewDir      = "swarm-codex.*" // the run's folder under TMPDIR, as mktemp -d's swarm-codex.XXXXXX
	reviewLog      = "log"           // codex's output in that folder
	reviewTarget   = "codex-"        // the incident, retry and reap lines' target, before the story or base
	reviewIncident = "incident"      // record_event's command for an incident
	reviewRetry    = "codex-retry"   // its command for the retry
	reviewReap     = "reap"          // its command for the timeout
	reviewStories  = "/stories/"     // the board's stories folder
	reviewSlugKey  = "slug="         // agent_fields' slug field
	reviewNoCodex  = 127             // the exit of a codex that could not start, as bash's for a command not found
	reviewSkipped  = "codex=" + AfterSkipped
)

// reviewSafeArgs is CODEX_SAFE_ARGS: the settings every codex run gets, so it never stops to ask for
// approval and cannot reach the internet. codex's exec review command takes no -s or -a, only -c;
// codex 0.164.0's --strict-config rejects an unknown -c key by name, and accepts each of these.
// Approvals never, the read-only sandbox, whose commands have no network, and web search off.
var reviewSafeArgs = []string{"-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`, "-c", `web_search="disabled"`}

var (
	reviewPR    = regexp.MustCompile(`^https://github\.com/[^/[:space:]]+/[^/[:space:]]+/pull/[0-9]+$`)
	reviewSlug  = regexp.MustCompile(`^[a-z0-9-]+$`)
	reviewWhole = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// ReviewInput is what codex-review was given and the settings and variables it reads. Each seam is the
// variable's value as set, "" for unset.
type ReviewInput struct {
	Base  string // the base codex reviews against, origin/<Base>
	PR    string // SWARM_PR: the story's PR URL, whose declined findings the prompt lists
	Story string // SWARM_STORY: the story's slug, whose prompt codex reviews against
	Agent string // SWARM_AGENT: the agent running codex-review, whose role the lines carry
	// Seconds, Grace, Retry and MinSeconds are SWARM_CODEX_SECONDS, SWARM_CODEX_GRACE,
	// SWARM_CODEX_RETRY_SECONDS and SWARM_FALLBACK_MIN_SECONDS.
	Seconds, Grace, Retry, MinSeconds string
	Codex                             string // the codex setting
	Minutes                           int    // the codex_minutes setting
	Model                             string // the fallback_reviewer setting
	Project, Board                    string // PROJECT_DIR and BOARD
	Tmp                               string // the folder the run's own folder goes in: TMPDIR, or /tmp
	Pid                               int    // this process's pid, for the tail's temp file
	HerdrEnv, Cwd                     string // HERDR_ENV and the checkout codex reviews, where the fallback starts
	NameMax                           int    // AGENT_NAME_MAX
}

// ReviewDeps is what Review reads and runs.
type ReviewDeps struct {
	Store iface.Store
	Codex iface.Codex
	Procs StopProcs
	// Fields is agent_fields <agent> <story>: its line, "slug=<slug> role=<role>" with a field it cannot
	// know left out.
	Fields func(agent, story string) string
	// FM is fm <file> <key> as $(...) gives it: the story's risk: and touches:.
	FM func(file, key string) []byte
	// Declines is the findings log's bytes for the prompt's declined findings, nil for one that is
	// missing or cannot be read (after its own line on stderr).
	Declines func() []byte
	// Event is record_event <command> <target> <outcome> [field...]: a log that cannot be written fails nothing.
	Event    func(command, target, outcome string, fields ...string)
	Fallback FallbackDeps
	Now      func() time.Time
	// Sleep sleeps d, or less when ctx ends first.
	Sleep    func(ctx context.Context, d time.Duration)
	Out, Err io.Writer
}

// ReviewEnd is how Review ends codex-review: its own event fields (nil for none), the stderr line it ends
// on ("" for none), whether that line is a die (main logs its first line as the outcome), what it prints
// on stdout last, and its exit.
type ReviewEnd struct {
	Fields  []string
	Message string
	Die     bool
	Out     string
	Exit    int
}

// reviewRun is one Review as it goes.
type reviewRun struct {
	ctx      context.Context
	d        ReviewDeps
	in       ReviewInput
	fields   []string // the lines' slug= and role=
	target   string   // codex-<story or base>
	prompt   string   // the story prompt, "" for --base
	budget   int      // the seconds codex has, both runs together
	grace    time.Duration
	retry    int
	min      int
	log      string
	deadline time.Time
}

// Review is codex_review: codex's review of the cwd against origin/<Base>, or with Story against that
// story's prompt (Prompt), with codex's output on Out and in a log in a folder of the run's own. It
// refuses a PR that is no PR URL, a Story that is no slug, a story with no file and one with no Done
// when item, and with codex = off starts nothing. codex gets codex_minutes (Seconds overrides it) for
// all its runs together: one past it is stopped (Stop) and logged as reaped, one whose output has looked
// unreachable for reviewUnreachableGrace is stopped too, and After decides the rest: the incident line,
// the rate limit's one retry after Retry seconds, the fallback (Fallback) in what is left, or the end.
// After the timeout the fallback gets a whole codex_minutes of its own. A stop (ctx) stops codex, the
// retry's wait or the fallback, and ends FallbackStopped with no fields. The incident, retry and reap
// lines go through Event, target codex-<story or base>, with agent_fields' slug= (none without Story)
// and role=; the end's fields carry them too, with codex= and, for a run that reviewed, findings=.
func Review(ctx context.Context, d ReviewDeps, in ReviewInput) ReviewEnd {
	switch {
	case in.Base == "":
		return reviewDie("usage: swarm.sh codex-review <base>")
	case in.PR != "" && !reviewPR.MatchString(in.PR):
		return reviewDie("SWARM_PR: not a PR URL '" + in.PR + "'")
	case in.Story != "" && !reviewSlug.MatchString(in.Story):
		return reviewDie("SWARM_STORY: bad slug '" + in.Story + "'")
	}
	r := &reviewRun{ctx: ctx, d: d, in: in, target: reviewTarget + in.Base, fields: reviewFields(d.Fields(in.Agent, in.Story), in.Story)}
	if in.Story != "" {
		r.target = reviewTarget + in.Story
	}
	if in.Codex == reviewOff {
		return ReviewEnd{Fields: r.end("codex=" + reviewOff), Out: "codex skipped: off\n"}
	}
	args, end, ok := r.args()
	if !ok {
		return end
	}
	r.budget = in.Minutes * 60
	r.budget = reviewSeam(in.Seconds, r.budget)
	r.grace = time.Duration(reviewSeam(in.Grace, ReviewGraceSeconds)) * time.Second
	r.retry = reviewSeam(in.Retry, ReviewRetrySeconds)
	r.min = FallbackMinSeconds
	if n, err := strconv.Atoi(in.MinSeconds); err == nil {
		r.min = n
	}
	dir, err := d.Store.MkdirTemp(in.Tmp, reviewDir)
	if err != nil {
		return ReviewEnd{Message: "mktemp: cannot make a folder in " + in.Tmp + ": " + err.Error(), Exit: 1}
	}
	defer func() { _ = d.Store.RemoveAll(dir) }()
	r.log = filepath.Join(dir, reviewLog)
	return r.runs(args)
}

// reviewDie is a die before codex starts: no fields, exit 1.
func reviewDie(msg string) ReviewEnd { return ReviewEnd{Message: msg, Die: true, Exit: 1} }

// reviewFields is agent_fields' line as words, less slug= when there is no story: with no SWARM_STORY,
// role= alone, never a slug read from the agent's name.
func reviewFields(line, story string) []string {
	var out []string
	for _, f := range strings.Fields(line) {
		if story == "" && strings.HasPrefix(f, reviewSlugKey) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// reviewSeam is a seam's whole number of seconds (^[1-9][0-9]*$), or def for any other value, as
// codex_review ignored one it could not take into arithmetic.
func reviewSeam(v string, def int) int {
	if !reviewWhole.MatchString(v) {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// end is the end's fields: the lines' slug= and role=, then more.
func (r *reviewRun) end(more ...string) []string {
	return append(append([]string{}, r.fields...), more...)
}

// args is codex's arguments: exec review and the safe settings, then --base origin/<base>, or the
// story's prompt, which it keeps; false with the die for a story it cannot review against.
func (r *reviewRun) args() ([]string, ReviewEnd, bool) {
	args := append([]string{"exec", "review"}, reviewSafeArgs...)
	if r.in.Story == "" {
		return append(args, "--base", "origin/"+r.in.Base), ReviewEnd{}, true
	}
	story := r.in.Board + reviewStories + r.in.Story + fallbackExt
	if !r.d.Store.IsFile(story) {
		return nil, reviewDie("SWARM_STORY=" + r.in.Story + ": no story file " + story), false
	}
	text, err := r.d.Store.ReadFile(story)
	if err != nil {
		_, _ = io.WriteString(r.d.Err, fallbackSwarm+"cannot read "+story+": "+err.Error()+"\n")
	}
	in := PromptInput{Base: r.in.Base, Text: text, Risk: r.d.FM(story, "risk"), Touches: r.d.FM(story, "touches"), PR: r.in.PR}
	if in.PR != "" {
		in.Findings = r.d.Declines()
	}
	prompt, ok := Prompt(in)
	if !ok {
		return nil, reviewDie("SWARM_STORY=" + r.in.Story + ": " + story + " has no **Done when** with an item under it"), false
	}
	r.prompt = prompt
	return append(args, prompt), ReviewEnd{}, true
}

// reviewStopped is the end of a run a stop cut short.
func reviewStopped() ReviewEnd { return ReviewEnd{Exit: FallbackStopped} }

// runs runs codex, and once more after a first rate limit, against one deadline, and ends as After,
// the timeout or a stop says.
func (r *reviewRun) runs(args []string) ReviewEnd {
	r.deadline = r.d.Now().Add(time.Duration(r.budget) * time.Second)
	for try := 1; ; try++ {
		rc, kind, end, done := r.run(args)
		if done {
			return end
		}
		left := r.left()
		a := r.afterRun(rc, kind, left, try > 1)
		st := After(a)
		if st.KeepTail {
			r.keepTail(rc)
		}
		if st.Incident != "" {
			r.d.Event(reviewIncident, r.target, st.Incident, r.fields...)
		}
		switch {
		case st.Retry:
			if !r.retryWait() {
				return reviewStopped()
			}
			continue
		case st.Fallback:
			return r.fallback(FallbackRun{Left: left, Exit: rc, Kind: a.Limit})
		}
		if r.ctx.Err() != nil {
			return reviewStopped()
		}
		return ReviewEnd{Fields: r.end(st.End...), Message: st.Message, Die: st.Die, Exit: st.Exit}
	}
}

// run is one run of codex: its exit and the unreachable kind when the poll stopped it for that. done
// ends Review with end: on the timeout, a stop, or a codex that did not start.
func (r *reviewRun) run(args []string) (rc int, kind string, end ReviewEnd, done bool) {
	_ = r.d.Store.Remove(r.log) // each run's log made new, so no child of the first run writes into the second's
	run, err := r.d.Codex.StartCodex(iface.CodexStart{Args: args, Log: r.log, Out: r.d.Out, Grace: r.grace})
	if err != nil {
		// As bash's background job for a codex not on PATH: a line on stderr, and the exit a missing command gives.
		_, _ = io.WriteString(r.d.Err, fallbackSwarm+"could not start codex: "+err.Error()+"\n")
		return reviewNoCodex, "", ReviewEnd{}, false
	}
	stop := StopRun{Pid: run.Pid(), Exited: run.Exited, Wait: func() { run.Wait() }}
	unreachable := r.poll(run)
	switch {
	case r.ctx.Err() != nil:
		r.stop(stop)
		return 0, "", reviewStopped(), true
	case !run.Exited() && !unreachable:
		return 0, "", r.timedOut(stop), true
	case !run.Exited():
		r.stop(stop)
		return 1, AfterUnreachable, ReviewEnd{}, false
	}
	if unreachable {
		kind = AfterUnreachable
	}
	return run.Wait(), kind, ReviewEnd{}, false
}

// poll waits while codex runs, through the deadline, until a stop, or until codex's output has looked
// unreachable for reviewUnreachableGrace, which it says. Each step is the scaled second, cut short once
// codex has exited and its output has been copied (Wait), so a quick codex is not held for a step.
func (r *reviewRun) poll(run iface.CodexRun) bool {
	step, err := clock.Scaled(reviewPollSeconds)
	if err != nil {
		step = reviewPollSeconds * time.Second
	}
	exited, cancel := context.WithCancel(r.ctx)
	defer cancel()
	go func() {
		run.Wait()
		cancel()
	}()
	var stuck time.Time
	for r.ctx.Err() == nil && !run.Exited() {
		now := r.d.Now()
		if now.After(r.deadline) {
			return false
		}
		switch {
		case !Unreachable(r.d.Store, r.log):
			stuck = time.Time{}
		case stuck.IsZero():
			stuck = now
		case now.Sub(stuck) >= reviewUnreachableGrace:
			return true
		}
		r.d.Sleep(exited, step)
	}
	return false
}

// stop is Stop on the run, its grace's sleeps on the real clock, since it runs after a stop too.
func (r *reviewRun) stop(run StopRun) {
	Stop(r.d.Procs, run, r.grace, StopClock{Now: r.d.Now,
		Sleep: func(d time.Duration) { r.d.Sleep(context.Background(), d) }})
}

// timedOut stops codex past the deadline, logs the reap line, and ends skipped, or with the fallback
// in a whole codex_minutes of its own, since codex used all of the first.
func (r *reviewRun) timedOut(run StopRun) ReviewEnd {
	r.stop(run)
	r.d.Event(reviewReap, r.target, "timed out after "+strconv.Itoa(r.in.Minutes)+" min", r.fields...)
	if r.in.Model == "" {
		return ReviewEnd{Fields: r.end(reviewSkipped), Message: "codex skipped: timed out after " + strconv.Itoa(r.in.Minutes) + " min", Die: true, Exit: 1}
	}
	if r.ctx.Err() != nil {
		return reviewStopped()
	}
	return r.fallback(FallbackRun{Left: r.budget, Exit: 1, Kind: FallbackTimeout})
}

// left is the whole seconds left before the deadline, 0 once it has passed: what codex used is gone, so
// a retry or a fallback gets only the rest.
func (r *reviewRun) left() int {
	return max(int(r.deadline.Sub(r.d.Now())/time.Second), 0)
}

// afterRun is After's input for a run that ended with rc: the limit codex's log names when it failed
// and the poll named none, the request it asked when neither did, and its findings.
func (r *reviewRun) afterRun(rc int, kind string, left int, retried bool) AfterRun {
	if rc != 0 && kind == "" {
		kind = Limit(r.d.Store, r.log)
	}
	a := AfterRun{Exit: rc, Limit: kind, Left: left, Retried: retried, Fallback: r.in.Model != "",
		RetrySeconds: r.retry, FallbackMinSeconds: r.min}
	if kind == "" {
		a.Asked = Asked(r.d.Store, r.log)
	}
	a.Findings, a.FindingsOK = Findings(r.d.Store, r.log)
	return a
}

// keepTail keeps a failed codex's last lines, saying so on stderr when it cannot.
func (r *reviewRun) keepTail(rc int) {
	warn := KeepTail(r.d.Store, AfterTail{Project: r.in.Project, Story: r.in.Story, Base: r.in.Base, Log: r.log,
		Exit: rc, Pid: r.in.Pid, Now: r.d.Now()})
	if warn != "" {
		_, _ = io.WriteString(r.d.Err, warn+"\n")
	}
}

// retryWait is codex_retry_wait: codex hit its rate limit, so it says so on stderr, logs the codex-retry
// line (an event, not an incident) and waits retry seconds; false when a stop ended the wait.
func (r *reviewRun) retryWait() bool {
	line := "rate limit: retrying in " + strconv.Itoa(r.retry) + " s"
	_, _ = io.WriteString(r.d.Err, "codex "+line+"\n")
	r.d.Event(reviewRetry, r.target, line, r.fields...)
	r.d.Sleep(r.ctx, time.Duration(r.retry)*time.Second)
	return r.ctx.Err() == nil
}

// fallback is Fallback in codex's place, f's Left, Exit and Kind from the run, and its end with the
// lines' fields before its own.
func (r *reviewRun) fallback(f FallbackRun) ReviewEnd {
	f.Base, f.Prompt, f.Minutes, f.Model, f.MinSeconds = r.in.Base, r.prompt, r.in.Minutes, r.in.Model, r.min
	f.HerdrEnv, f.Story, f.Cwd, f.Project, f.NameMax = r.in.HerdrEnv, r.in.Story, r.in.Cwd, r.in.Project, r.in.NameMax
	e := Fallback(r.ctx, r.d.Fallback, f)
	end := ReviewEnd{Message: e.Message, Out: e.Out, Exit: e.Exit}
	if e.End != nil {
		end.Fields = r.end(e.End...)
	}
	return end
}
