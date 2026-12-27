package main

// no_agent.go holds four entries that bash runs (bin/lib/lifecycle.sh): _no-agent-lines is
// no_agent_lines [record] and no_agent_from, the no-agent:, step-up failed: and no-review: lines of the
// stories no agent works on; _no-agent-granted is no_agent_granted, whether the HLD over a story grants merge; _review-restart-try
// is review_restart_try, whether a review agent's start was cut short; and _unsent-lines is
// unsent_lines, the unsent brief: lines. Their rules are internal/noagent's and internal/leadagents'
// unsent.go. noAgentLines is _no-agent-lines' run, which the lead queue's entry can call in-process, and
// noAgentWire's exit is no_agent_exit, what the lead does for a no-agent: line, which _unsent-lines and
// _prompt-lines (prompt_lines.go) give a ready story's builder.
// This file hands them their reads:
//   - the board, events.tsv, the briefs, the reviews and the step-up markers through the store;
//   - herdr's agent list on stdin, with whether herdr answered, own_panes, NO_AGENT_ASKS and
//     STARTS_PER_REVIEW as arguments, and AGENT_KINDS, NO_AGENT_STARTS and the merge setting from
//     the frame;
//   - ps through the herdr adapter's ProcessesWide, and each repo's origin through the git adapter;
//   - queue_minutes from the frame and the time from the clock, which the green no-review: case reads;
//   - in-process: repo_dir (base.RepoDir), worktree_for, build_exists (unblock's BuildExists),
//     money_walk and prs_held (lead_plans.go's), the HLD's grants (the item-grants reader), and the
//     no-agent events.tsv line (internal/events);
//   - in-process too: upgrade_holder (internal/pidlock's UpgradeHolder, its ps read pid_lock.go's);
//   - builder_model and review_pass through the _lead-reads bridge (lead_reads.go): each asked only when
//     a line needs it, and each answer kept for the run;
//   - review_restart in-process (internal/leadstart's Restart), its review-agent run started detached in a
//     session of its own through the bridge (bridgeStart), as the --lead form starts a fix-main run.
//
// A bridge read that fails makes _no-agent-lines a run that could not check: it prints no line, says
// which read failed on stderr and exits 2, as it does when herdr's list or ps failed. The exit, and so
// _unsent-lines, reads a failed bridge read as no value, as bash read a function that printed nothing:
// no builder model gives the hold-only exit and no review pass the review-agent exit, never a restart
// or a merge. They say on stderr which read failed.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
	"github.com/redscaresu/swarm-dev/internal/leadstart"
	"github.com/redscaresu/swarm-dev/internal/noagent"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// The entries, and the bash arm prompt_lines.go asks for a sleep or outage stop's exit.
const (
	noAgentLinesEntry   = "_no-agent-lines"
	noAgentGrantedEntry = "_no-agent-granted"
	noAgentTryEntry     = "_review-restart-try"
	noAgentUnsentEntry  = "_unsent-lines"
	noAgentStartsArm    = "_lead-starts"
)

// _no-agent-lines' arguments: <listed> <own panes> <asks> <starts per review>, then record or none.
const (
	noAgentLinesArgs = 4
	noAgentRecordArg = "record"
)

// The <listed> flag _no-agent-lines and _unsent-lines take: 1 when herdr answered the poll's agent list,
// 0 or empty when it did not (LEAD_AGENTS_OK empty).
const (
	noAgentListed   = "1"
	noAgentUnlisted = "0"
)

// noAgentUnchecked is _no-agent-lines' exit when it could not check: no herdr list, a list it cannot
// read, a ps or a bridge read that failed. It is no_agent_lines' return 2.
const noAgentUnchecked = 2

// noAgentNotGranted is _no-agent-granted's exit for a story whose HLD grants no merge.
const noAgentNotGranted = 1

// noAgentEvent is the events.tsv command a story with no explaining event gets under record.
const noAgentEvent = "no-agent"

// The paths under the project and the board the entries read: the board's state files (bash's
// BOARD_STATE_DIR), the upgrade's pid file (UPGRADE_PID), and a story's file.
const (
	noAgentStateDir   = "/.swarm/board-state"
	noAgentUpgradePID = "/.swarm/upgrade.pid"
	noAgentStoriesDir = "/stories/"
	noAgentItemExt    = ".md"
)

// noAgentStatusKey is the story field unsent_lines reads.
const noAgentStatusKey = "status"

// noAgentPsColumns is the one ps read's columns (ps -A -ww -o pid=,command=), and noAgentPsBound how
// long it may run before it is killed and read as failed.
const (
	noAgentPsColumns = "pid=,command="
	noAgentPsBound   = 10 * time.Second
)

// noAgentGitBound is how long a repo's `git remote get-url origin` may run.
const noAgentGitBound = 30 * time.Second

// noAgentOrigin is the git call that reads a repo's origin.
var noAgentOrigin = []string{"remote", "get-url", "origin"}

func init() {
	register(noAgentLinesEntry, entry{needsFrame: true, run: noAgentLinesCmd})
	register(noAgentGrantedEntry, entry{needsFrame: true, run: noAgentGrantedCmd})
	register(noAgentTryEntry, entry{needsFrame: true, run: noAgentTryCmd})
	register(noAgentUnsentEntry, entry{needsFrame: true, run: noAgentUnsentCmd})
}

// noAgentQuery is what no_agent_lines reads beyond the frame and the store: whether herdr answered and
// its list (LEAD_AGENTS_OK and LEAD_AGENTS), the panes this project opened (own_panes), NO_AGENT_ASKS,
// STARTS_PER_REVIEW, and record, which writes the no-agent events and restarts a review cut short.
type noAgentQuery struct {
	Listed    bool
	Agents    []byte
	Own       []string
	Asks      []string
	PerReview int
	Record    bool
}

// noAgentLinesCmd is the _no-agent-lines entry: `_no-agent-lines <listed> <own panes> <asks> <starts
// per review> [record]`, herdr's agent list on stdin. It prints noAgentLines' lines and exits 0, or
// prints none and exits noAgentUnchecked when it could not check, saying why on stderr when a read
// other than herdr's list or ps failed. Bad arguments exit exitUsage, which is 2 too, so a caller reads
// them as a run that could not check.
func noAgentLinesCmd(c *call) int {
	q, err := noAgentLinesQuery(c.args)
	if err != nil {
		return c.die(exitUsage, noAgentLinesEntry+": "+err.Error())
	}
	if q.Agents, err = io.ReadAll(c.stdin); err != nil {
		return c.die(noAgentUnchecked, noAgentLinesEntry+": reading herdr's agent list: "+err.Error())
	}
	lines, err := noAgentLines(c, q)
	if err != nil {
		if !errors.Is(err, noagent.ErrUnchecked) {
			_, _ = fmt.Fprintln(c.stderr, nextWarnHead+noAgentLinesEntry+": "+err.Error()) // the exit already says it could not check
		}
		return noAgentUnchecked
	}
	return leadLinesPrint(c, lines)
}

// noAgentLinesQuery is _no-agent-lines' arguments as a query, the agent list aside.
func noAgentLinesQuery(args []string) (noAgentQuery, error) {
	var q noAgentQuery
	switch {
	case len(args) == noAgentLinesArgs:
	case len(args) == noAgentLinesArgs+1 && args[len(args)-1] == noAgentRecordArg:
	default:
		return q, errors.New("takes <listed> <own panes> <asks> <starts per review> [" + noAgentRecordArg + "], and was given " + strconv.Quote(strings.Join(args, " ")))
	}
	listed, err := noAgentListedArg(args[0])
	if err != nil {
		return q, err
	}
	n, err := strconv.Atoi(args[3])
	if err != nil || n < 0 {
		return q, errors.New("<starts per review> is a whole number, not " + strconv.Quote(args[3]))
	}
	return noAgentQuery{Listed: listed, Own: strings.Fields(args[1]), Asks: strings.Fields(args[2]), PerReview: n,
		Record: len(args) > noAgentLinesArgs}, nil
}

// noAgentListedArg is a <listed> flag: true for 1, false for 0 or empty, an error for anything else.
func noAgentListedArg(v string) (bool, error) {
	switch v {
	case noAgentListed:
		return true, nil
	case noAgentUnlisted, "":
		return false, nil
	}
	return false, errors.New("<listed> is " + noAgentListed + " or " + noAgentUnlisted + ", not " + strconv.Quote(v))
}

// noAgentLines is no_agent_lines over q: noagent.Lines' lines. It writes stderr as bash did, stories_fm's
// warnings first and then those of the reads after it, and gives an error when it could not check:
// noagent.ErrUnchecked from Lines, or the first bridge read that failed, and then no line.
func noAgentLines(c *call, q noAgentQuery) ([]string, error) {
	var later bytes.Buffer
	rc := *c
	rc.stderr = &later
	x, err := newNoAgentWire(&rc)
	if err != nil {
		return nil, err
	}
	defer x.w.close(false)
	res, err := noagent.Lines(x.linesDeps(q), q.Record)
	x.w.flush()
	for _, l := range res.Stderr {
		_, _ = fmt.Fprintln(c.stderr, l) // a stderr that fails to take a warning cannot change the lines
	}
	_, _ = c.stderr.Write(later.Bytes())
	if err == nil {
		err = x.err
	}
	if err != nil {
		return nil, err
	}
	return res.Lines, nil
}

// noAgentGrantedCmd is the _no-agent-granted entry: `_no-agent-granted <slug>`, exit 0 when the agreed
// HLD over the story grants merge (noagent.Granted), else noAgentNotGranted. A grants: that cannot be
// read grants nothing and says nothing, as granted_merge dropped its reader's stderr. Any number of
// arguments but one exits exitUsage.
func noAgentGrantedCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, noAgentGrantedEntry+" takes <slug>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	if yes, _ := noagent.Granted(noagent.ExitDeps{ItemGrants: noAgentGrants(c)}, c.args[0]); yes {
		return 0
	}
	return noAgentNotGranted
}

// noAgentTryCmd is the _review-restart-try entry: `_review-restart-try <slug> <starts per review>`,
// noagent.RestartTry's line (`restart <N>` or `unclear <N>`), or nothing, and exit 0. An events.tsv
// that is a file it cannot read exits 1 with one line, so a restart never reads a failed read as none
// due. Other arguments exit exitUsage.
func noAgentTryCmd(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, noAgentTryEntry+" takes <slug> <starts per review>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	n, err := strconv.Atoi(c.args[1])
	if err != nil || n < 0 {
		return c.die(exitUsage, noAgentTryEntry+": <starts per review> is a whole number, not "+strconv.Quote(c.args[1]))
	}
	t, err := noagent.RestartTry(c.store, c.frame.eventsLog, c.args[0], n)
	if err != nil {
		return c.die(1, noAgentTryEntry+": reading "+c.frame.eventsLog+": "+err.Error())
	}
	if l := t.Line(); l != "" {
		return leadLinesPrint(c, []string{l})
	}
	return 0
}

// noAgentUnsentCmd is the _unsent-lines entry: `_unsent-lines <listed>`, leadagents.UnsentLines' lines,
// and exit 0. A ready builder's exit is the no-agent exit's, whose failed reads say why on stderr. Any
// other argument exits exitUsage.
func noAgentUnsentCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, noAgentUnsentEntry+" takes <listed>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	listed, err := noAgentListedArg(c.args[0])
	if err != nil {
		return c.die(exitUsage, noAgentUnsentEntry+": "+err.Error())
	}
	x, err := newNoAgentWire(c)
	if err != nil {
		return c.die(1, noAgentUnsentEntry+": "+err.Error())
	}
	defer x.w.close(false)
	lines := leadagents.UnsentLines(leadagents.UnsentDeps{
		Store: c.store, ProjectDir: c.frame.project, Board: c.frame.board, AgentsOK: listed,
		Status: func(story string) string {
			out, _, err := x.w.reader.FM(story, noAgentStatusKey)
			x.w.warn(err)
			return nextTrim(out)
		},
		NoAgentExit: x.exit,
		StoryPRs: func(story string) string {
			prs, err := boardstate.StoryPRs(x.w.reader, story)
			x.w.warn(err)
			return strings.Join(prs, " ")
		},
	})
	x.flush(noAgentUnsentEntry)
	return leadLinesPrint(c, lines)
}

// noAgentWire is one run's reads: next's wiring for the board and its warnings, the bridge, the
// answers it gave, and the first bridge read that failed.
type noAgentWire struct {
	c       *call
	w       *nextWire
	reads   leadReadsRunner // _lead-reads
	money   graph.MoneyBoard
	models  map[string]string
	passes  map[leadReadsPair]bool
	board   *unblock.Board
	boardOK bool
	err     error
}

// newNoAgentWire sets a run's reads up over c.
func newNoAgentWire(c *call) (*noAgentWire, error) {
	w, err := leadPlansWire(c)
	if err != nil {
		return nil, err
	}
	_, m := readerGraphBoards(c, git.Repo{})
	return &noAgentWire{c: c, w: w, reads: leadLinesReads(c), money: m,
		models: map[string]string{}, passes: map[leadReadsPair]bool{}}, nil
}

// noAgentStarts is the runner lead_sleep_exit goes through (prompt_lines.go): `swarm.sh _lead-starts
// <args...>`, with no stdin.
func noAgentStarts(c *call) leadReadsRunner {
	return func(stdin io.Reader, stdout io.Writer, args ...string) int {
		rc := *c
		rc.stdin = stdin
		return rc.swarm(stdout, noAgentStartsArm, args...)
	}
}

// fail keeps the run's first bridge error.
func (x *noAgentWire) fail(err error) {
	if x.err == nil {
		x.err = err
	}
}

// flush writes the run's warnings, then, for an entry that reads a failed bridge read as no value, the
// bridge error.
func (x *noAgentWire) flush(entry string) {
	x.w.flush()
	if x.err != nil {
		_, _ = fmt.Fprintln(x.c.stderr, nextWarnHead+entry+": "+x.err.Error()+", so it was read as no value")
	}
}

// exit is no_agent_exit <slug>, its read errors kept for stderr.
func (x *noAgentWire) exit(slug string) string {
	line, err := noagent.Exit(x.exitDeps(), slug)
	x.w.warn(err)
	return line
}

// exitDeps is what the exit and its checks read.
func (x *noAgentWire) exitDeps() noagent.ExitDeps {
	return noagent.ExitDeps{
		Reader:       x.w.reader,
		BuilderModel: x.builderModel,
		Worktree: func(repo, slug string) bool {
			src, err := x.w.repoDir(repo)
			if err != nil {
				return false
			}
			info, err := x.c.store.Stat(boardstate.WorktreeFor(src, slug))
			return err == nil && info.IsDir()
		},
		ReviewPass: x.reviewPass,
		Origin:     x.origin,
		MoneyWalk: func(slug string) (string, error) {
			// As bash's $(money_walk ...): the walk's answer, its read errors said on stderr.
			why, err := graph.MoneyWalk(x.money, slug)
			if err != nil {
				for _, l := range strings.Split(err.Error(), "\n") {
					x.w.warn(errors.New(leadPlansMoneyWalk + l))
				}
			}
			return why, nil
		},
		PRHeld:     leadPlansHeld(x.c, x.w),
		ItemGrants: noAgentGrants(x.c),
	}
}

// noAgentGrants is the binary's `_reader item-grants` line for a story: its agreed HLD's grants.
func noAgentGrants(c *call) func(slug string) (string, error) {
	return func(slug string) (string, error) {
		return readerHLDItemGrants(c, nil, c.frame.board+noAgentStoriesDir+slug+noAgentItemExt)
	}
}

// linesDeps is what Lines reads for q.
func (x *noAgentWire) linesDeps(q noAgentQuery) noagent.Deps {
	c, ed := x.c, x.exitDeps()
	log, starts := c.frame.eventsLog, strings.Fields(c.frame.noAgentStarts)
	procs := noagent.Procs{Store: c.store, ProjectDir: c.frame.project, Asks: q.Asks}
	ev := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return noagent.Deps{
		Store: c.store, Board: c.frame.board, StateDir: c.frame.project + noAgentStateDir, ProjectDir: c.frame.project,
		UpgradePID: c.frame.project + noAgentUpgradePID, Merge: c.frame.setting(mergeKey),
		AgentKinds: strings.Fields(c.frame.agentKinds), StartsPerReview: q.PerReview,
		AgentsOK: q.Listed, Agents: q.Agents,
		OwnPanes: func() []string { return q.Own },
		Upgrade:  x.upgrade,
		Granted: func(slugs []string) []string {
			var out []string
			for _, s := range slugs {
				// granted_merge dropped item-grants' stderr, and a grants: it cannot read grants nothing.
				if yes, _ := noagent.Granted(ed, s); yes {
					out = append(out, s)
				}
			}
			return out
		},
		Events: func(stories []noagent.Story) ([]noagent.Agent, error) {
			return noagent.Events(c.store, log, starts, stories)
		},
		ReviewEvents: func(revs []noagent.Reviewer) ([]noagent.Review, error) {
			return noagent.ReviewEvents(c.store, log, revs)
		},
		RestartTry: func(slug string) (noagent.Try, error) { return noagent.RestartTry(c.store, log, slug, q.PerReview) },
		Theirs: func(slug, status string, prs []string) bool {
			yes, _ := noagent.Theirs(ed, slug, status, prs) // a read that fails holds it, and says why itself
			return yes
		},
		RepoDir: func(repo string) (string, bool) {
			d, err := x.w.repoDir(repo)
			return d, err == nil
		},
		BuildExists: x.buildExists,
		Processes: func() ([]byte, error) {
			ps, err := herdr.Runner{Ctx: c.ctx}.ProcessesWide(noAgentPsColumns, noAgentPsBound)
			return []byte(ps), err
		},
		StepUpClosed: func(slug string) bool {
			yes, _ := procs.StepUpClosed(slug) // a marker it cannot read has no closed line, as grep -qx 2>/dev/null
			return yes
		},
		StepUpRunning: func(slug string, ps []byte) bool { return noAgentProcs(procs, ps).StepUpRunning(slug) },
		Busy: func(slug, name string, urls []string, ps []byte) bool {
			return noAgentProcs(procs, ps).Busy(slug, name, urls)
		},
		Exit: x.exit,
		Record: func(slug string) {
			_ = ev.Append(clock.Real(), noAgentEvent, slug, "") // record_event ignores a write that fails
		},
		ReviewPass: x.reviewPass,
		BriefURL: func(slug string) string {
			u, _ := noagent.ReviewBriefURL(ed, slug) // a brief it cannot read names no PR, as sed 2>/dev/null
			return u
		},
		ReviewPR: func(slug string, wrote bool, prs []string) string {
			u, _ := noagent.NoReviewPR(ed, slug, wrote, prs)
			return u
		},
		Restart: x.restart(q.PerReview),
		Origin: func(repo string) (string, bool) {
			u, err := x.origin(repo)
			return u, err == nil
		},
		Now: clock.Real().Unix(), QueueMinutes: noAgentQueueMinutes(c), EventsLog: log,
	}
}

// noAgentQueueMinutes is the queue_minutes setting the green case waits, 0 (the case off) when it is
// not a whole number, which the setting's own check refuses before any run gets here.
func noAgentQueueMinutes(c *call) int {
	n, err := strconv.Atoi(c.frame.setting(queueMinutesKey))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// noAgentProcs is p reading the process list ps.
func noAgentProcs(p noagent.Procs, ps []byte) noagent.Procs {
	p.PS = ps
	return p
}

// builderModel is builder_model <slug> through the bridge, each slug asked once a run. A read that
// fails answers "" and keeps its error.
func (x *noAgentWire) builderModel(slug string) string {
	if m, ok := x.models[slug]; ok || x.err != nil {
		return m
	}
	got, err := leadReadsBuilderModel(x.reads, []string{slug})
	if err != nil {
		x.fail(err)
		return ""
	}
	x.models[slug] = got[0]
	return got[0]
}

// reviewPass is review_pass <slug> <head> through the bridge, each pair asked once a run. A read that
// fails answers no pass and keeps its error.
func (x *noAgentWire) reviewPass(slug, head string) bool {
	p := leadReadsPair{Slug: slug, Head: head}
	if v, ok := x.passes[p]; ok || x.err != nil {
		return v
	}
	got, err := leadReadsReviewPass(x.reads, []leadReadsPair{p})
	if err != nil {
		x.fail(err)
		return false
	}
	x.passes[p] = got[0]
	return got[0]
}

// upgrade is upgrade_holder, in-process: pidlock.UpgradeHolder over the project's upgrade.pid, its
// line, and false when no upgrade runs. A ps read that fails names none, as upgrade_holder's did.
func (x *noAgentWire) upgrade() (string, bool) {
	line, _ := pidlock.UpgradeHolder(pidLockReads(x.c), x.c.frame.project+noAgentUpgradePID)
	return line, line != ""
}

// restart is review_restart <slug> <url> <n> with perReview tries a review (STARTS_PER_REVIEW):
// leadstart's Restart, in-process, whose `swarm.sh review-agent <slug> <url>` run starts detached in a
// session of its own with its output in .swarm/lead/review-<slug>.restart, as bash's nohup ... setsid
// did. True when it started review-<slug> again; a start that failed started nothing and is false.
func (x *noAgentWire) restart(perReview int) func(slug, url string, n int) bool {
	c := x.c
	d := leadstart.RestartDeps{
		Store: c.store, Events: events.New(c.store, c.frame.project, c.frame.home, c.stderr), Now: clock.Real,
		Try: func(slug string) (noagent.Try, error) {
			return noagent.RestartTry(c.store, c.frame.eventsLog, slug, perReview)
		},
		Start: func(s leadstart.RestartStart) (int, error) {
			return c.bridgeWith(bridgeVars{set: s.Env}).bridgeStart(bridgeDetach{out: s.Out, replace: true, session: true}, s.Argv[2], s.Argv[3:]...)
		},
		Project: c.frame.project, Home: c.frame.home, PerReview: perReview,
	}
	return func(slug, url string, n int) bool { return leadstart.Restart(d, slug, url, n) }
}

// buildExists is build_exists <src> <slug>: unblock's BuildExists, over a board set up on its first
// question. A board that cannot be set up (a bad unblock bound in the environment) has no build, as _reader
// build-exists exits then.
func (x *noAgentWire) buildExists(src, slug string) bool {
	if x.board == nil {
		b, err := x.c.unblockBoard()
		x.board, x.boardOK = &b, err == nil
	}
	return x.boardOK && x.board.BuildExists(src, slug)
}

// origin is `git -C "$(repo_dir <repo>)" remote get-url origin` as $( ) gives it: its output with the
// trailing newlines cut. A repo_dir that fails, or a git that fails or runs past its bound, is an
// error, as git -C on repo_dir's message fails.
func (x *noAgentWire) origin(repo string) (string, error) {
	src, err := x.w.repoDir(repo)
	if err != nil {
		return "", err
	}
	r, err := git.Repo{}.Run(iface.GitCall{Dir: src, Bound: noAgentGitBound, Args: noAgentOrigin})
	if err != nil {
		return "", err
	}
	if r.TimedOut || r.Code != 0 {
		return "", fmt.Errorf("git remote get-url origin in %s exited %d", src, r.Code)
	}
	return strings.TrimRight(r.Stdout, "\n"), nil
}
