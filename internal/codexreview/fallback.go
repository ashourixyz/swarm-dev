// This file holds codex_fallback, fallback_skip, fallback_close and fallback_brief (bin/swarm.sh):
// the reviewer codex-review starts in codex's place when codex hit its usage or rate limit, could not
// reach its provider or timed out. Nothing runs it until codex-review's entry does.

package codexreview

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// FallbackMinSeconds is FALLBACK_MIN_SECONDS: the least of codex's time that must be left for a
// fallback reviewer to be worth starting. The caller reads its override, for tests.
const FallbackMinSeconds = 120

// FallbackStopped is the exit of a fallback a stop signal ended, as bash's traps exited: 128 + TERM.
const FallbackStopped = 143

// FallbackTimeout is CODEX_LIMIT_KIND for codex's timeout, beside After's limits, and FallbackReviewed
// is codex= of a review the fallback made in codex's place.
const (
	FallbackTimeout  = "timeout"
	FallbackReviewed = "fallback"
)

// fallbackCdRule is guard_rule's cd sentence (brief.GuardRule), which fallback_brief writes out and
// the guard holds the fallback to.
const fallbackCdRule = "Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`."

const (
	fallbackPrefix  = "fallback-"
	fallbackCommand = "codex-review" // the command a start's clash refusal names, the call line's first word
	fallbackHerdr   = "1"            // HERDR_ENV inside a herdr pane
	fallbackSwarm   = "swarm: "      // die's start, which a refusal line loses
	fallbackReviews = ".swarm/reviews/fallback"
	fallbackBriefs  = ".swarm/briefs/fallback"
	fallbackExt     = ".md"
	fallbackStories = "/stories/"
)

// FallbackRun is what codex_fallback was handed, and the settings and variables it read.
type FallbackRun struct {
	Base   string // the base codex reviewed against, origin/<Base>
	Prompt string // codex's prompt, "" when codex reviewed --base
	// Left is the seconds the fallback has: what is left of codex's time, or a whole codex_minutes
	// after the timeout. Its start is bounded by it and counted against it.
	Left       int
	Exit       int    // codex's exit, which a skip exits with
	Kind       string // what stopped codex: AfterUsage, AfterRate, AfterUnreachable or FallbackTimeout
	Minutes    int    // the codex_minutes setting
	Model      string // the fallback_reviewer setting
	MinSeconds int    // FallbackMinSeconds, its override applied
	HerdrEnv   string // HERDR_ENV
	Story      string // the story codex-review runs for, a slug it has checked (^[a-z0-9-]+$), "" for none
	Cwd        string // the checkout codex reviewed, where the fallback starts
	Project    string // PROJECT_DIR
	NameMax    int    // AGENT_NAME_MAX
}

// FallbackDeps is what Fallback reads and runs. Each func stands in for the bash it names.
type FallbackDeps struct {
	Store iface.Store
	// Rules is what Brief's checklist and rules read: Store, Home, Project, Board and ProjectBrief.
	Rules brief.Input
	// Holder is pane_name_of: agentnames.Holder over a fresh herdr agent list, "" for none.
	Holder func(name string) string
	// FreeName is free_agent_name (agentnames.FreeName): its error is the refusal line, without "swarm: ".
	FreeName func(name string) error
	// Start is start_agent, its stdout dropped: what it said on stderr and its exit code. Its ctx ends at
	// the deadline or on a stop; Start then stops what it runs and returns.
	Start func(ctx context.Context, r start.Request) (stderr string, code int)
	// Wait is wait_conductor <name> <timeout-ms> <report> (waitagent.Conductor, not idle): its last
	// read's line and exit. Its ctx ends on a stop; Fallback then closes the agent and returns at once,
	// without waiting for Wait to return, as bash's trap killed the wait and did not reap it.
	Wait  func(ctx context.Context, name string, timeoutMs int, report string) waitagent.CommandResult
	Close FallbackCloseDeps
	// Now is the real clock (clock.Real): the start's deadline runs on it.
	Now func() time.Time
	// Err takes the lines bash printed on stderr as it went: the brief's warnings and the line that
	// says the fallback reviews.
	Err io.Writer
}

// FallbackEnd is how Fallback, or Skip, ends codex-review: its own event fields (codex= and, on a
// review, findings=, "" for a file it could not count; none after a stop), the stderr line it ends on
// ("" for none), what it prints on stdout, and its exit.
type FallbackEnd struct {
	End     []string
	Message string
	Out     string
	Exit    int
}

// fallback is one Fallback as it goes: its names and files, and the deadline its start and wait share.
type fallback struct {
	d                          FallbackDeps
	run                        FallbackRun
	full, name, out, briefPath string
	began, deadline            time.Time
}

// fallbackStart is what one start gave, and whether its deadline or a stop came first.
type fallbackStart struct {
	stderr string
	code   int
	late   bool
}

// Fallback is codex_fallback: codex hit its usage or rate limit, could not reach its provider or
// timed out (run.Kind), and fallback_reviewer names a model. Outside herdr, with under MinSeconds
// left, with its cut name fallback-<story> held by another full name, or refused by FreeName, or with
// a brief it cannot write, it starts nothing and skips (Skip). Otherwise it says on Err that the
// fallback reviews, within how long, and starts fallback-<story> in a tab of its own with role
// review-fallback and the brief (Brief). A start past the deadline is stopped and its agent closed
// (Close); a start that fails closes what it opened. It then waits what is left for the findings file
// (<project>/.swarm/reviews/fallback/<story>.md), closes the agent, findings or not, and skips when
// none came; else it returns codex=fallback with how many finding lines the file holds (Findings),
// and the line the PR body takes over the file. A stop (ctx) stops the start or the wait, closes the
// agent and exits FallbackStopped.
func Fallback(ctx context.Context, d FallbackDeps, run FallbackRun) FallbackEnd {
	f := &fallback{d: d, run: run, began: d.Now()}
	f.deadline = f.began.Add(time.Duration(run.Left) * time.Second)
	if run.HerdrEnv != fallbackHerdr {
		return Skip(run, "fallback did not start: not in a herdr pane (HERDR_ENV != 1)")
	}
	if run.Left < run.MinSeconds {
		return Skip(run, "no time left for a fallback")
	}
	if end, ok := f.ready(); !ok {
		return end
	}
	_, _ = io.WriteString(d.Err, "codex "+Why(run.Kind)+": fallback "+run.Model+" reviews in its place, within "+strconv.Itoa(run.Left)+" s\n")
	if end, ok := f.start(ctx); !ok {
		return end
	}
	return f.wait(ctx)
}

// ready names the agent and its files, refuses a name another full name holds or FreeName refuses,
// and writes the brief, saying its warnings; false with the skip when one fails. Nothing is touched
// before FreeName: a fallback still reviewing (another run's) is refused and kept, a finished one
// retired, so any pane holding the name after a failed start is this run's.
func (f *fallback) ready() (FallbackEnd, bool) {
	id := f.run.Story
	if id == "" {
		id = agentnames.Cut(filepath.Base(f.run.Cwd), f.run.NameMax)
	}
	f.full = fallbackPrefix + id
	f.name = agentnames.Cut(f.full, f.run.NameMax)
	f.out = filepath.Join(f.run.Project, fallbackReviews, id+fallbackExt)
	f.briefPath = filepath.Join(f.run.Project, fallbackBriefs, id+fallbackExt)
	if holder := f.d.Holder(f.name); holder != "" && holder != f.full {
		return Skip(f.run, "fallback did not start: "+f.name+" is held by "+holder), false
	}
	if err := f.d.FreeName(f.name); err != nil {
		return Skip(f.run, "fallback did not start: "+err.Error()), false
	}
	text, warn := Brief(FallbackBrief{Base: f.run.Base, Prompt: f.run.Prompt, Out: f.out, Kind: f.run.Kind,
		Minutes: f.run.Minutes, Story: f.run.Story, Rules: f.d.Rules})
	if err := f.write(text); err != nil {
		return Skip(f.run, "fallback did not start: could not write its brief "+f.briefPath+": "+err.Error()), false
	}
	_, _ = io.WriteString(f.d.Err, warn)
	return FallbackEnd{}, true
}

// write makes the findings and brief folders, removes an old findings file and writes the brief.
func (f *fallback) write(text string) error {
	for _, dir := range []string{filepath.Dir(f.out), filepath.Dir(f.briefPath)} {
		if err := f.d.Store.MkdirAll(dir); err != nil {
			return err
		}
	}
	if err := f.d.Store.Remove(f.out); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return f.d.Store.WriteFile(f.briefPath, []byte(text))
}

// start starts the agent, bounded by the deadline, false with how it ended when it did not start: a
// start the deadline or a stop came before is stopped and reaped, and a failed one leaves the pane it
// opened, so each is closed.
func (f *fallback) start(ctx context.Context) (FallbackEnd, bool) {
	sctx, cancel := context.WithDeadline(ctx, f.deadline)
	defer cancel()
	// The role is a literal, as the roles tests (cmd/swarm/roles_check_test.go) read a start's.
	req := start.Request{Command: fallbackCommand, Tab: f.full, Name: f.name, Cwd: f.run.Cwd, Role: "review-fallback",
		PromptFile: f.briefPath, PaneName: f.full}
	done := make(chan fallbackStart, 1)
	go func() {
		stderr, code := f.d.Start(sctx, req)
		done <- fallbackStart{stderr: stderr, code: code}
	}()
	var s fallbackStart
	select {
	case s = <-done:
	case <-sctx.Done():
		cancel()
		s = <-done
		s.late = true
	}
	switch {
	case ctx.Err() != nil:
		return f.stopped(), false
	case s.late || s.code != 0 && sctx.Err() != nil:
		Close(f.d.Close, f.full)
		return Skip(f.run, "fallback did not start: its start ran out of codex's time"), false
	case s.code != 0:
		Close(f.d.Close, f.full)
		return Skip(f.run, "fallback did not start: "+strings.TrimPrefix(fallbackLast(s.stderr), fallbackSwarm)), false
	}
	return FallbackEnd{}, true
}

// wait waits what is left of the deadline, at least a second, for the findings file, until a stop,
// then closes the agent and ends on what came.
func (f *fallback) wait(ctx context.Context) FallbackEnd {
	left := max(f.run.Left-int(f.d.Now().Sub(f.began)/time.Second), 1)
	done := make(chan waitagent.CommandResult, 1)
	go func() { done <- f.d.Wait(ctx, f.name, left*1000, f.out) }()
	var r waitagent.CommandResult
	select {
	case r = <-done:
	case <-ctx.Done():
	}
	// A wait the stop cut short may answer first: the stop still wins.
	if ctx.Err() != nil {
		return f.stopped()
	}
	Close(f.d.Close, f.full)
	if !f.d.Store.IsFile(f.out) {
		return Skip(f.run, f.name+" wrote no findings in time: "+fallbackLast(r.Out))
	}
	count := ""
	if n, ok := Findings(f.d.Store, f.out); ok {
		count = strconv.Itoa(n)
	}
	data, _ := f.d.Store.ReadFile(f.out)
	return FallbackEnd{End: []string{"codex=" + FallbackReviewed, "findings=" + count},
		Out: "reviewed by fallback " + f.run.Model + ": codex " + Why(f.run.Kind) + "\n" + string(data)}
}

// stopped closes the agent after a stop, as bash's TERM and HUP traps did.
func (f *fallback) stopped() FallbackEnd {
	Close(f.d.Close, f.full)
	return FallbackEnd{Exit: FallbackStopped}
}

// fallbackLast is $(tail -1 <file>) over text: its last line, "" when that is empty.
func fallbackLast(text string) string {
	text = strings.TrimSuffix(text, "\n")
	return text[strings.LastIndexByte(text, '\n')+1:]
}

// Skip is fallback_skip: codex was skipped after all. It ends codex=skipped, its line names what
// stopped codex (Why; on the timeout "timed out after <codex_minutes> min", as with no fallback) and
// why, and it exits as codex did.
func Skip(run FallbackRun, why string) FallbackEnd {
	what := Why(run.Kind)
	if run.Kind == FallbackTimeout {
		what = "timed out after " + strconv.Itoa(run.Minutes) + " min"
	}
	return FallbackEnd{End: []string{"codex=" + AfterSkipped}, Message: "codex skipped: " + what + " (" + why + ")", Exit: run.Exit}
}

// FallbackCloseDeps is what Close reads and runs: the tab records' folder (STATE_DIR), archive_session
// (sessionarchive's Archive.Session, which never fails), herdr's tab list and its tab close.
type FallbackCloseDeps struct {
	Store    iface.Store
	State    string
	Archive  func(name string)
	Tabs     iface.Tabs
	TabClose func(tab string) iface.HerdrCall
}

// Close is fallback_close: it closes the fallback agent full as `swarm.sh close` does a review agent.
// Its session is archived; then, when its tab record <State>/<full> is a file, each herdr tab labelled
// full exactly (panes.TabIDs) is closed, so no other fallback's tab goes with it, and the record is
// removed. A tab list it cannot read, and a tab herdr does not close, are let go, as bash's 2>/dev/null
// and || true let them.
func Close(d FallbackCloseDeps, full string) {
	d.Archive(full)
	record := filepath.Join(d.State, full)
	if !d.Store.IsFile(record) {
		return
	}
	ids, _ := panes.TabIDs(d.Store, d.Tabs, record, "")
	for _, t := range ids {
		_ = d.TabClose(t)
	}
	_ = d.Store.Remove(record)
}

// FallbackBrief is what Brief writes the fallback's brief from: codex's base and prompt, the findings
// file, what stopped codex and the codex_minutes setting, the story ("" for none), and what the
// checklist and rules read.
type FallbackBrief struct {
	Base, Prompt, Out string
	Kind              string
	Minutes           int
	Story             string
	Rules             brief.Input
}

// Brief is fallback_brief, byte for byte: why the fallback reviews (fallbackCause), read-only, the one
// file it writes and guard_rule's cd sentence; codex's prompt, or the branch's diff against
// origin/<Base> when codex had none; brief.Checklist, with the story's file
// (<board>/stories/<story>.md) when set, then brief.ProjectRules, each cut as $(...) cut it; and how
// it writes its findings. warn is what the two said on stderr, the checklist's first.
func Brief(b FallbackBrief) (text, warn string) {
	prompt := b.Prompt
	if prompt == "" {
		prompt = "Review the changes on this branch against origin/" + b.Base + ", committed or not: git diff $(git merge-base origin/" +
			b.Base + " HEAD) for tracked files, and each untracked file git status --porcelain lists."
	}
	story := ""
	if b.Story != "" {
		story = b.Rules.Board + fallbackStories + b.Story + fallbackExt
	}
	checklist, cw := brief.Checklist(b.Rules, story)
	rules, rw := brief.ProjectRules(b.Rules.Store, b.Rules.Home, b.Rules.Project, b.Rules.ProjectBrief)
	text = fallbackCause(b.Kind, b.Minutes) + ", so you review in its place. You are read-only: never edit, commit or push\n" +
		"here, and never merge, by any route. The one file you write is " + b.Out + ".\n" +
		fallbackCdRule + "\n\n" +
		prompt + "\n\n" +
		promptSubst(checklist) + "\n\n" +
		promptSubst(rules) + "\n\n" +
		"You have no Edit, Write or NotebookEdit tool. When done, write your findings with Bash to " + b.Out + ".tmp,\n" +
		"then mv it to " + b.Out + " (codex-review waits until that exists): each finding as codex prints one, most severe first, `- [P<0-3>] <title> — <file>:<line>` with a line\n" +
		"or two on why under it, or the one line `No findings.` when there are none.\n"
	return text, cw + rw
}

// fallbackCause is the brief's opening clause: what stopped codex.
func fallbackCause(kind string, minutes int) string {
	switch kind {
	case AfterUnreachable:
		return "codex could not reach its model provider"
	case FallbackTimeout:
		return "codex timed out after " + strconv.Itoa(minutes) + " min"
	}
	return "codex hit its " + kind + " limit"
}
