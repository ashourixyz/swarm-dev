// Package rung is a step-up's next rung, which bash's start_rung, rung_late and handover_brief start
// (bin/lib/lifecycle.sh): the new builder that takes over a story once the old one is closed. Nothing
// runs it yet; step-up-switch moves swarm.sh step-up onto it.
package rung

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// startGitSteps are the files a git step left unfinished leaves in the worktree's git dir, in
// start_rung's order: a rung never starts over one.
var startGitSteps = []string{"index.lock", "MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD"}

// startTurnUnseen is what start_agent's stderr says when herdr sent the brief but did not show the
// turn start: the start exits 0, and the brief may not have been taken up.
const startTurnUnseen = "herdr did not show the turn start"

// startMarkerWords is how many words a marker's first line has before its reads.
const startMarkerWords = 4

// startLockSuffix ends agents.tsv's lock folder, beside the log: bash's "${AGENTS_LOG}.lock".
const startLockSuffix = ".lock"

// Late reads, as rung_late returns them.
const (
	// StartLateTaken is a late read that found the new builder took up its brief.
	StartLateTaken = 0
	// StartLateUnsure is a late read herdr could not answer: the pane is kept.
	StartLateUnsure = 2
)

// ErrStartStopped is Start's error when ctx was cancelled during the agent's start, a signal to the
// step-up: the caller exits 128 plus the signal's number, and its step-up:failed line names that
// exit, as bash's trap did.
var ErrStartStopped = errors.New("stopped during the start")

// StartStory is what the story's file gives a rung: its repo's folder, the env: names its agent gets,
// its epic ("" for none) and its worktree (worktree_for).
type StartStory struct {
	Src, Names, Epic, Worktree string
}

// StartBriefArgs is what the handover brief is written from: handover_brief's arguments, Findings
// being the step-up's findings file, "" when there is none.
type StartBriefArgs struct {
	Slug, Src, Base, Trigger, From, To, Findings string
}

// StartArgs is the agent start: start_agent's arguments, Group being the epic or, with none, the
// slug. Out and Err are where its stdout and stderr go.
type StartArgs struct {
	Group, Slug, Worktree, Role, Brief, Names, Model string
	Out, Err                                         io.Writer
}

// StartDeps is what Start needs from its caller.
type StartDeps struct {
	Store iface.Store
	// Lock takes agents.tsv's lock as state_lock does (Store, Pid, Command and Broke being the
	// caller's), for LockWait, as long as state_lock waits. Held is told of a take that
	// ended held, as _board-lock's held note.
	Lock     boardlock.Deps
	LockWait time.Duration
	Held     func(d boardlock.Deps, dir string)
	Now      func() time.Time
	Out, Err io.Writer
	// Briefs is .swarm/briefs, which holds the rung's <slug>.step-up marker, its brief <slug>.md, its
	// findings and its goal; AgentsLog is .swarm/agents.tsv.
	Briefs, AgentsLog string
	// Story is the story's reads; its error is the die text, the step-up's trap's to log.
	Story func(slug string) (StartStory, error)
	// GitDir is git's absolute git dir of the worktree.
	GitDir func(worktree string) (string, error)
	// Base is base_for, which says on stderr why a read failed.
	Base func(src string) (string, error)
	// Brief is handover_brief's text.
	Brief func(a StartBriefArgs) ([]byte, error)
	// Start is start_agent, its failure a non-nil error, which it has said on Err.
	Start func(ctx context.Context, a StartArgs) error
	// Late is rung_late over the start's stderr: StartLateTaken, StartLateUnsure, or anything else for
	// a brief not taken up.
	Late func(slug, model, stderr string) int
	// Shut is shut_agent, reporting whether the pane was kept (CLOSE_PANE_KEPT); a failure is no
	// reason to stop.
	Shut func(slug string) (paneKept bool)
	// Event is record_event: command, target, outcome, then the tail's key=value fields.
	Event func(command, target, outcome string, fields ...string)
	// SendGoal is send_goal of the goal file in brief mode, since the start's time, in Unix seconds.
	SendGoal func(slug, file string, since int64) error
	// Die is step_up_die: it logs `step-up:failed <slug> ok (<why>)` and returns the error of msg.
	Die func(why, msg string) error
}

// StartRung is the rung to start: the story's slug, its agent's name (agent_name) and the /goal its
// caller's goal_preflight made ("" for none).
type StartRung struct {
	Slug, Agent, Goal string
}

// startMarker is a .step-up marker's first line: <trigger> <from> <to> <role>, then a stalled one's
// reads (bg= test= sign=), which the escalate line's tail carries.
type startMarker struct {
	trigger, from, to, role string
	reads                   []string
}

// Start is start_rung: it starts the rung r.Slug's .step-up marker names, once the old builder is
// closed. It refuses through d.Die while the worktree holds a git step left unfinished, or with the
// base unread; writes the handover brief beside the marker; starts the agent, its stderr shown as it
// comes and kept in memory; and, when the start failed or herdr did not show the turn start and
// agents.tsv gained the agent's line, reads it late. A brief not taken up shuts the agent and drops
// its line from agents.tsv under the log's lock. A rung that runs loses its marker and findings, logs
// escalate `ok (<trigger>: <from> -> <to>)` with the reads in its tail, and is sent its /goal, a
// failure there said on its own. A stop during the start returns ErrStartStopped, with nothing more
// done and the marker kept.
func Start(ctx context.Context, d StartDeps, r StartRung) error {
	base := d.Briefs + "/" + r.Slug
	m, err := startReadMarker(d.Store, base+".step-up")
	if err != nil {
		return err
	}
	s, err := d.Story(r.Slug)
	if err != nil {
		return err
	}
	if err := startChecks(d, r.Slug, m, s); err != nil {
		return err
	}
	ok, since, err := startRun(ctx, d, r, m, s)
	if err != nil {
		return err
	}
	if !ok {
		return d.Die("start failed", fmt.Sprintf("step-up: %s's %s builder is closed, but the %s builder did not start (see above); its worktree, branch and brief are kept: once that is fixed, run swarm.sh step-up --resume %s", r.Slug, m.from, m.to, r.Slug))
	}
	_ = d.Store.Remove(base + ".step-up")
	_ = d.Store.Remove(base + ".findings.md")
	d.Event("escalate", r.Slug, "ok ("+m.trigger+": "+m.from+" -> "+m.to+")", m.reads...)
	_, _ = fmt.Fprintf(d.Out, "stepped up: %s from %s to %s (%s), in %s\n", r.Slug, m.from, m.to, m.role, s.Worktree)
	return startGoal(d, r, m, base, since)
}

// startReadMarker reads the marker's first line, split on whitespace as bash's read splits it.
func startReadMarker(st iface.Store, path string) (startMarker, error) {
	b, err := st.ReadFile(path)
	if err != nil {
		return startMarker{}, err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	var reads []string
	if len(f) > startMarkerWords {
		reads = f[startMarkerWords:] // outcome-scan: ok the .step-up marker's first line, past its four words; no events.tsv column
	}
	f = append(f, make([]string, startMarkerWords)...)
	return startMarker{trigger: f[0], from: f[1], to: f[2], role: f[3], reads: reads}, nil
}

// startChecks refuses a rung whose worktree git cannot read, holds a git step left unfinished, or
// whose base cannot be read, and writes the brief beside the marker.
func startChecks(d StartDeps, slug string, m startMarker, s StartStory) error {
	resume := "run swarm.sh step-up --resume " + slug
	gd, err := d.GitDir(s.Worktree)
	if err != nil {
		return d.Die("worktree unreadable", "step-up: "+slug+": git cannot read the worktree "+s.Worktree+"; once that is fixed, "+resume)
	}
	for _, p := range startGitSteps {
		if _, err := d.Store.Stat(gd + "/" + p); err == nil {
			return d.Die("git step unfinished: "+p, fmt.Sprintf("step-up: %s's %s builder is closed, but its worktree %s holds %s/%s, a git step left unfinished: finish or abort it there, then %s", slug, m.from, s.Worktree, gd, p, resume))
		}
	}
	b, err := d.Base(s.Src)
	if err != nil {
		return d.Die("default branch unread", fmt.Sprintf("step-up: %s's %s builder is closed, but origin's default branch could not be read (see above); once it can, %s", slug, m.from, resume))
	}
	a := StartBriefArgs{Slug: slug, Src: s.Src, Base: b, Trigger: m.trigger, From: m.from, To: m.to}
	if findings := d.Briefs + "/" + slug + ".findings.md"; d.Store.IsFile(findings) {
		a.Findings = findings
	}
	text, err := d.Brief(a)
	if err != nil {
		return err
	}
	if err := d.Store.WriteFile(d.Briefs+"/"+slug+".md", text); err != nil {
		// As bash's > under set -e: the shell's own line on stderr and exit 1, no die, so the failed
		// step-up's line names the exit.
		_, _ = fmt.Fprintln(d.Err, err.Error())
		return &stepup.StepUpExit{Code: 1}
	}
	return nil
}

// startRun starts the agent and reports whether it runs, with the time it started at: a start that
// failed, or whose turn herdr did not show, with the agent's line recorded, is read late, and one
// whose brief was not taken up is shut and dropped from agents.tsv. Its error is a stop, an unsure late read (d.Die's), or a lock
// that could not be taken or let go of.
func startRun(ctx context.Context, d StartDeps, r StartRung, m startMarker, s StartStory) (bool, int64, error) {
	n, err := startLineCount(d.Store, d.AgentsLog)
	if err != nil {
		return false, 0, err
	}
	since := d.Now().Unix()
	kept := &startKept{to: d.Err}
	group := s.Epic
	if group == "" {
		group = r.Slug
	}
	serr := d.Start(ctx, StartArgs{Group: group, Slug: r.Slug, Worktree: s.Worktree, Role: m.role, Brief: d.Briefs + "/" + r.Slug + ".md", Names: s.Names, Model: m.to, Out: d.Out, Err: kept})
	if ctx.Err() != nil {
		return false, since, ErrStartStopped
	}
	stderr := strings.TrimRight(kept.buf.String(), "\n") // as $(cat) reads it
	if (serr == nil && !strings.Contains(stderr, startTurnUnseen)) || !startRecorded(d.Store, d.AgentsLog, n, r.Agent) {
		return serr == nil, since, nil
	}
	switch d.Late(r.Slug, m.to, stderr) {
	case StartLateTaken:
		_, _ = fmt.Fprintf(d.Out, "step-up: %s's %s builder took up its brief after all\n", r.Slug, m.to)
		return true, since, nil
	case StartLateUnsure:
		return false, since, d.Die("start unclear", fmt.Sprintf("step-up: %s's %s builder is closed, and herdr could not say whether the %s builder took up its brief; its pane is kept: look at it (herdr agent read %s) before resuming with swarm.sh step-up --resume %s", r.Slug, m.from, m.to, r.Agent, r.Slug))
	}
	if d.Shut(r.Slug) {
		_, _ = fmt.Fprintf(d.Err, "step-up: %s's %s builder's pane could not be closed: look at it (herdr agent read %s) before resuming; the resume retires an idle agent there and refuses one that works or waits\n", r.Slug, m.to, r.Agent)
	} else {
		_, _ = fmt.Fprintf(d.Err, "step-up: %s's %s builder is closed\n", r.Slug, m.to)
	}
	return false, since, startDrop(d, r, m, n)
}

// startGoal writes the rung's /goal beside its brief and sends it; a send that fails is said on its
// own, as the step-up stands.
func startGoal(d StartDeps, r StartRung, m startMarker, base string, since int64) error {
	if r.Goal == "" {
		return nil
	}
	file := base + ".goal.md"
	if err := d.Store.WriteFile(file, []byte(r.Goal+"\n")); err != nil {
		return err
	}
	if d.SendGoal(r.Slug, file, since) != nil {
		_, _ = fmt.Fprintf(d.Err, "swarm: %s: stepped up, and its %s builder runs, but its /goal did not set (see above): send %s as its /goal by hand\n", r.Slug, m.to, file)
	}
	return nil
}

// startKept passes each write on to its stderr, whatever that write does, and keeps a copy.
type startKept struct {
	to  io.Writer
	buf bytes.Buffer
}

func (k *startKept) Write(p []byte) (int, error) {
	_, _ = k.to.Write(p)
	return k.buf.Write(p)
}

// startLineCount is the log's line count, as wc -l gives it: its newlines.
func startLineCount(st iface.Store, log string) (int, error) {
	b, err := st.ReadFile(log)
	if err != nil {
		return 0, err
	}
	return bytes.Count(b, []byte("\n")), nil
}

// startLines is the log's lines as awk reads them: a last line with no newline is one too.
func startLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// startIsAgent reports whether line names agent in agents.tsv's third column.
func startIsAgent(line, agent string) bool {
	f := strings.Split(line, "\t")
	return len(f) > 2 && f[2] == agent
}

// startRecorded reports whether a line past the first n of the log names agent; a log that cannot be
// read has none.
func startRecorded(st iface.Store, log string, n int, agent string) bool {
	b, err := st.ReadFile(log)
	if err != nil {
		return false
	}
	for i, l := range startLines(b) {
		if i >= n && startIsAgent(l, agent) {
			return true
		}
	}
	return false
}

// startDrop takes the agent's lines past the first n off the log, under the lock Record appends
// under, held from the read to the replace, so a line another conductor records meanwhile is kept.
// A lock still held after the wait, or one that cannot be taken or let go of, is its error, with
// state_lock's and _board-lock's words; a read or write that fails is said, and is no error.
func startDrop(d StartDeps, r StartRung, m startMarker, n int) error {
	lock := d.AgentsLog + startLockSuffix
	err := boardlock.Take(d.Lock, lock, d.LockWait)
	if errors.Is(err, boardlock.ErrHeld) {
		d.Held(d.Lock, lock)
		return fmt.Errorf("board state: %s is locked (%s is still there after %ss); if no swarm.sh is writing it, remove %s and run this again", d.AgentsLog, lock, strconv.Itoa(int(d.LockWait/time.Second)), lock)
	}
	if err != nil {
		_, _ = fmt.Fprintln(d.Err, "swarm: board-lock: cannot take "+lock+": "+err.Error())
		return errors.New("board state: cannot take " + lock)
	}
	if startReplace(d.Store, d.AgentsLog, n, r.Agent) != nil {
		_, _ = fmt.Fprintf(d.Err, "step-up: could not take %s's unstarted %s builder off %s\n", r.Slug, m.to, d.AgentsLog)
	}
	if err := boardlock.Release(d.Store, lock, d.Lock.Pid); err != nil {
		_, _ = fmt.Fprintln(d.Err, "swarm: board-lock: cannot let go of "+lock+": "+err.Error())
		return err
	}
	return nil
}

// startReplace rewrites the log without agent's lines past the first n.
func startReplace(st iface.Store, log string, n int, agent string) error {
	b, err := st.ReadFile(log)
	if err != nil {
		return err
	}
	var out strings.Builder
	for i, l := range startLines(b) {
		if i < n || !startIsAgent(l, agent) {
			out.WriteString(l + "\n")
		}
	}
	return st.WriteAtomic(log, []byte(out.String()))
}
