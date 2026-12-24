package main

// lead_queue.go holds _lead-queue, the entry bash's lead_queue runs (bin/lib/lifecycle.sh): every line
// wait --lead's queue prints of its own, in the order the bash printed them, with each producer's rule
// for a read that fails. The order and those rules are internal/leadagents' queue.go (Queue). Its stdin
// is the poll's herdr agent list, as `herdr agent list` printed it (LEAD_AGENTS), and its arguments are
//
//	_lead-queue <listed> <LEAD_PRS_AT> <own panes> <asks> <starts per review>
//	  --start-grace <seconds> --main-red-pick <line> --red-mains <rows>
//
// <listed> is 1 when herdr answered the poll's list and 0 when it did not (LEAD_AGENTS_OK). <own panes>
// is own_panes' panes, <asks> NO_AGENT_ASKS and <starts per review> STARTS_PER_REVIEW. The grace is
// PLAN_START_GRACE, whose formula reads the agent starts' timings, which stay bash. The last two are
// main_red's line and red_mains' rows: the wrapper reads them before the queue runs, where
// main_red_lines read them after, and nothing the queue runs before its main-red: lines writes a
// main-red or main-green line or a board file.
//
// Each producer runs in-process, as the entry its bash wrapper ran: called with the arguments and stdin
// that wrapper gave it, its stdout kept for the queue, and its stderr passed on, or dropped where the
// wrapper dropped it. Each wrapper's own check runs here first, so a poll with none of a producer's
// files makes none of its reads, as before:
//   - the holds: protected_holds through the _lead-reads bridge (lead_reads.go), with its stderr
//     dropped and then, when that read fails, again, as lead_queue read them;
//   - the held: and escalated: lines: board stories, get_fm held_for and is_escalated over next's
//     wiring (next.go);
//   - _review-lines (lead_heads.go), _next-form idle-warned (next_forms.go), _no-agent-lines record
//     (no_agent.go), _stop-lines and _plan-lines (lead_plans.go), _review-idle (review_idle.go),
//     _pr-lines and _main-red-lines (lead_lines.go), _queue-dropped lines (queue_dropped.go), and
//     _restack-lines, _reported-lines and _sign-blocked-lines (lead_agent_lines.go);
//   - the stuck: lines through leadStuckRun (lead_stuck.go), given LEAD_PRS_AT, whose PR URLs the PR
//     lines skip and whose unsettled conflicts the PR lines hold back;
//   - the unpushed: lines: leadagents.UnpushedLines over next's wiring and the git adapter, which have
//     no entry of their own;
//   - the idle-builder: lines: leadagents.IdleBuilderLines over the stuck: lines' builder-state and
//     test-run reads, bg_running, the session's newest own work (sessionNewest) and the git adapter,
//     with no entry of their own;
//   - the note: lines: leadagents.ToLeadLines over the store, which has no bash form and no entry.
//
// The poll makes one `claude agents --json` read at most, at the first stuck: or idle-builder: check
// that gets that far, and both share it (leadStuckClaude).
//
// It prints the queue's lines, one a line, and exits 0. A read or producer that fails the queue (Queue
// says which do) ends it with that status, after the lines printed before it, as the bash's stdout had
// them, and lead_wake then keeps LEAD_SEEN as the last good poll left it. Wrong arguments exit
// exitUsage.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closebuild"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// leadQueueEntry is the entry's name.
const leadQueueEntry = "_lead-queue"

// leadQueuePositional is how many arguments come before the flags; leadQueueRedMains and
// leadQueueRedPick are the two flags besides _plan-lines' own grace flag.
const (
	leadQueuePositional = 5
	leadQueueRedMains   = "--red-mains"
	leadQueueRedPick    = "--main-red-pick"
)

// leadQueueHeldKey is the story key whose value makes a held: line.
const leadQueueHeldKey = "held_for"

// The forms of the entries the queue runs that take a form word.
const (
	leadQueueIdleForm  = "idle-warned"
	leadQueueLinesForm = "lines"
)

// The files and folders the wrappers' own checks look for, under the project, and the patterns they
// glob, each as bash's compgen -G or set -- glob had it.
const (
	leadQueueBriefsDir      = "/.swarm/briefs"
	leadQueueReviewBriefs   = "review-*.md"
	leadQueueScopeRecords   = "scope-?*"
	leadQueuePlanRecords    = "plan-?*"
	leadQueueSwarmDir       = "/.swarm"
	leadQueueStartMarks     = "*/started"
	leadQueueReports        = "conduct-*.report.md"
	leadQueueAll            = "*"
	leadQueueDroppedFile    = "/.swarm/lead/queue-dropped"
	leadQueueSeenIdle       = "review-idle: "
	leadQueueSeenDropped    = "queue-dropped: "
	leadQueueHoldsStatusBad = 1
	leadQueueIdleRecord     = "idle-builders" // under leadLinesDir: the idle-builder: lines' clock
	leadQueueReady          = "ready"
)

func init() {
	register(leadQueueEntry, entry{needsFrame: true, run: leadQueue})
}

// leadQueueArgs is the entry's arguments: each as bash gave it, for the entries that take it as it
// is, and listed as a yes or no.
type leadQueueArgs struct {
	listedArg, prsAt, own, asks, perReview string
	grace, pick, reds                      string
	listed                                 bool
}

// leadQueue is the _lead-queue entry: leadagents.Queue over the producers, each line printed with a
// newline, and Queue's status.
func leadQueue(c *call) int {
	a, err := leadQueueParse(c.args)
	if err != nil {
		return c.die(exitUsage, leadQueueEntry+" "+err.Error())
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, leadQueueEntry+": reading herdr's agent list: "+err.Error())
	}
	w, err := leadPlansWire(c)
	if err != nil {
		return c.die(1, leadQueueEntry+": "+err.Error())
	}
	defer w.close(false)
	r := &leadQueueRun{c: c, w: w, a: a, list: list, claude: leadStuckNewClaude(c)}
	lines, code := leadagents.Queue(r.deps())
	w.flush()
	leadLinesPrint(c, lines)
	return code
}

// leadQueueParse is the entry's arguments, or an error that says what they should be. The numbers are
// checked here, at the boundary, so a bad one fails the poll whether or not a producer would read it.
func leadQueueParse(args []string) (leadQueueArgs, error) {
	usage := "takes <listed> <LEAD_PRS_AT> <own panes> <asks> <starts per review> " + leadPlansGraceFlag + " <seconds> " +
		leadQueueRedPick + " <line> " + leadQueueRedMains + " <rows>, and was given " + strconv.Quote(strings.Join(args, " "))
	var a leadQueueArgs
	if len(args) < leadQueuePositional {
		return a, errors.New(usage)
	}
	for i, v := range []*string{&a.listedArg, &a.prsAt, &a.own, &a.asks, &a.perReview} {
		*v = args[i]
	}
	flags := map[string]*string{leadPlansGraceFlag: &a.grace, leadQueueRedPick: &a.pick, leadQueueRedMains: &a.reds}
	seen := map[string]bool{}
	rest := args[leadQueuePositional:]
	for len(rest) > 0 {
		v, ok := flags[rest[0]]
		if !ok || seen[rest[0]] || len(rest) < 2 {
			return a, errors.New(usage)
		}
		*v, seen[rest[0]] = rest[1], true
		rest = rest[2:]
	}
	if len(seen) != len(flags) {
		return a, errors.New(usage)
	}
	var err error
	if a.listed, err = noAgentListedArg(a.listedArg); err != nil {
		return a, err
	}
	for _, n := range [][2]string{{"<LEAD_PRS_AT>", a.prsAt}, {"<starts per review>", a.perReview}, {leadPlansGraceFlag, a.grace}} {
		if v, err := strconv.ParseInt(n[1], 10, 64); err != nil || v < 0 {
			return a, errors.New(n[0] + " is a whole number, not " + strconv.Quote(n[1]))
		}
	}
	return a, nil
}

// leadQueueRun is one poll's queue: the call, next's wiring for the queue's own reads (which asks
// herdr for no list), the arguments, the herdr list on stdin, as bash's here-string gave it, and the
// poll's one claude read, which the stuck: and idle-builder: lines share.
type leadQueueRun struct {
	c      *call
	w      *nextWire
	a      leadQueueArgs
	list   []byte
	claude *leadStuckClaude
}

// deps is Queue's reads, each producer a method of the run.
func (r *leadQueueRun) deps() leadagents.QueueDeps {
	return leadagents.QueueDeps{
		Store: r.c.store, LeadSeen: r.seenFile(),
		Warn: func(line string) {
			if line != "" {
				_, _ = fmt.Fprintln(r.c.stderr, line) // a stderr that fails to take the warning cannot change the queue
			}
		},
		Holds:   r.holds,
		Stories: func() []string { return r.w.files(nextStories) },
		HeldFor: r.heldFor, Escalated: r.escalated,
		Review: func(holds string) ([]string, int) { return r.entry(leadHeadsLines, []byte(holds+"\n"), nil) },
		Idle:   r.idle,
		NoAgent: func() ([]string, int) {
			return r.entry(noAgentLinesCmd, r.list, nil, r.a.listedArg, r.a.own, r.a.asks, r.a.perReview, noAgentRecordArg)
		},
		Stop: r.stop, ReviewIdle: r.reviewIdle, Plans: r.plans,
		Stuck: r.stuck,
		PRs: func(stuck, unsettled []string) ([]string, int) {
			prs := func(c *call) int { return leadLinesPRsFor(c, unsettled) }
			return r.entry(prs, nil, nil, stuck...)
		},
		QueueDropped: r.queueDropped, Restack: r.restack,
		MainRed: func() ([]string, int) {
			return r.entry(leadLinesMainRed, []byte(r.a.pick+"\n"+r.a.reds+"\n"), nil)
		},
		Reported: r.reported, Sign: r.sign, Unpushed: r.unpushed,
		IdleBuilder: r.idleBuilder,
		ToLead:      r.toLead,
	}
}

// entry runs an entry's run in-process, as its wrapper ran it in the queue's $(...): with args and
// stdin, its stdout kept and split into lines, and its stderr to stderr, or the run's own stderr when
// stderr is nil. It gives the lines and the entry's exit code.
func (r *leadQueueRun) entry(run func(*call) int, stdin []byte, stderr io.Writer, args ...string) ([]string, int) {
	var out bytes.Buffer
	sub := *r.c
	sub.args, sub.stdin, sub.stdout = args, bytes.NewReader(stdin), &out
	if stderr != nil {
		sub.stderr = stderr
	}
	code := run(&sub)
	return nextLines(out.String()), code
}

// agents is the herdr list as the wrappers that read none on a poll with no list handed it: the list,
// or nothing, as `< /dev/null` gave.
func (r *leadQueueRun) agents() []byte {
	if r.a.listed {
		return r.list
	}
	return nil
}

// seenFile is LEAD_SEEN.
func (r *leadQueueRun) seenFile() string {
	return r.c.frame.project + leadLinesDir + leadLinesSeenFile
}

// seen is `grep '^<prefix>' "${LEAD_SEEN}"`: the lines the last good poll saw that start with prefix,
// none when the file cannot be read.
func (r *leadQueueRun) seen(prefix string) []string {
	data, err := r.c.store.ReadFile(r.seenFile())
	if err != nil {
		return nil
	}
	var kept []string
	for _, l := range nextLines(string(data)) {
		if strings.HasPrefix(l, prefix) {
			kept = append(kept, l)
		}
	}
	return kept
}

// globbed is the paths pattern matches under the project's dir, as bash's glob listed them; none when
// the pattern is bad, which none of the queue's is.
func (r *leadQueueRun) globbed(dir, pattern string) []string {
	m, _ := r.c.store.Glob(r.c.frame.project+dir, pattern)
	return m
}

// holds is protected_holds through the bridge, quiet with its stderr dropped. With no board-state file
// for any story or epic on the board it gives none and starts no bash, as protected_holds returns before
// its awk. A bridge that exits non-zero gives its status, having said why itself when not quiet; one that
// answers in records the queue cannot read fails with leadQueueHoldsStatusBad and says so when not quiet.
func (r *leadQueueRun) holds(quiet bool) (string, int) {
	if !r.stateFiles() {
		return "", 0
	}
	rc := *r.c
	if quiet {
		rc.stderr = io.Discard
	}
	code := 0
	bridge := leadLinesReads(&rc)
	run := func(stdin io.Reader, stdout io.Writer, args ...string) int {
		code = bridge(stdin, stdout, args...)
		return code
	}
	vals, err := leadReadsRead(run, nil, leadReadsHold, leadReadsHoldsKind)
	switch {
	case err == nil:
		return strings.Join(vals, "\n"), 0
	case code != 0:
		return "", code
	}
	if !quiet {
		_, _ = fmt.Fprintln(r.c.stderr, nextWarnHead+leadQueueEntry+": "+err.Error()) // the status already fails the queue
	}
	return "", leadQueueHoldsStatusBad
}

// stateFiles is whether a story or epic on the board (board stories, board epics) has a board-state
// file, a regular one as protected_holds' [[ -f ]] tests it: the files protected_holds would read.
func (r *leadQueueRun) stateFiles() bool {
	for _, dir := range []string{nextStories, nextEpics} {
		for _, f := range r.w.files(dir) {
			if r.c.store.IsFile(r.c.frame.project + noAgentStateDir + "/" + dir + "/" + strings.TrimSuffix(path.Base(f), nextItemExt)) {
				return true
			}
		}
	}
	return false
}

// heldFor is `get_fm <story> held_for`, as $( ) takes it. A read that fails says why on stderr, as
// get_fm's die did, and gives 1.
func (r *leadQueueRun) heldFor(story string) (string, int) {
	v, err := r.w.getFM(story, leadQueueHeldKey)
	if err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, nextWarnHead+err.Error()) // the status already fails the queue
		return "", 1
	}
	return v, 0
}

// escalated is is_escalated <story>. A read that fails is no, saying why on stderr, as a die inside the
// bash's [[ ]] did.
func (r *leadQueueRun) escalated(story string) bool {
	yes, err := boardstate.IsEscalated(r.w.reader, story)
	if err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, nextWarnHead+err.Error()) // the answer stands as no
	}
	return yes
}

// idle is `idle_warned <tail>` (the _next-form idle-warned form). When the form fails, its stderr, the
// warning, is the error, for Queue to say; when it does not, its stderr passes on as it was.
func (r *leadQueueRun) idle(tail string) ([]string, error) {
	var stderr bytes.Buffer
	lines, code := r.entry(nextForm, nil, &stderr, leadQueueIdleForm, tail)
	if code != 0 {
		return nil, errors.New(strings.TrimSuffix(stderr.String(), "\n"))
	}
	_, _ = r.c.stderr.Write(stderr.Bytes()) // a stderr that fails cannot change the idle: lines
	return lines, nil
}

// stop is stop_lines: none on a poll with herdr's list and no stop note, else _stop-lines over the list.
func (r *leadQueueRun) stop() ([]string, int) {
	if r.a.listed && len(r.globbed(leadPlansReviewsDir, leadPlansNoteGlob)) == 0 {
		return nil, 0
	}
	return r.entry(leadPlansStops, r.agents(), nil)
}

// reviewIdle is review_idle_lines: none with no review brief; with herdr's list, _review-idle's lines
// with its stderr dropped, after the stop grace (leadQueueReviewWait); and the review-idle: lines
// LEAD_SEEN has on a poll with no list, when SWARM_STOP_GRACE is no whole number (the stopped: lines
// fail the poll and say so), or when the entry fails.
func (r *leadQueueRun) reviewIdle() ([]string, int) {
	if len(r.globbed(leadQueueBriefsDir, leadQueueReviewBriefs)) == 0 {
		return nil, 0
	}
	if grace, err := leadPlansStopGrace(os.Getenv(leadPlansStopGraceEnv)); r.a.listed && err == nil {
		idle := func(c *call) int { return reviewIdleCmd(c, herdr.Runner{}) }
		wait := strconv.FormatInt(leadQueueReviewWait(grace), 10)
		if lines, code := r.entry(idle, r.list, io.Discard, reviewIdleWaitFlag, wait); code == 0 {
			return lines, 0
		}
	}
	return r.seen(leadQueueSeenIdle), 0
}

// leadQueueReviewWait is the review-idle: wait for a stop grace of grace seconds: the grace, as the
// stopped: lines wait, and at least a second, since _review-idle takes no wait of 0 (a zero wait on a
// stalls.Board means stall_minutes).
func leadQueueReviewWait(grace int64) int64 { return max(grace, 1) }

// plans is plan_lines: none with no tab record and no start mark of a plan swarm, else _plan-lines with
// the grace, over the list.
func (r *leadQueueRun) plans() ([]string, int) {
	if len(r.globbed(leadPlansStateDir, leadQueueScopeRecords)) == 0 && len(r.globbed(leadPlansStateDir, leadQueuePlanRecords)) == 0 &&
		len(r.globbed(leadQueueSwarmDir, leadQueueStartMarks)) == 0 {
		return nil, 0
	}
	return r.entry(leadPlansPlans, r.agents(), nil, leadPlansGraceFlag, r.a.grace)
}

// stuck is stuck_lines: none with no PR list from the heads pass (an empty or missing LEAD_PRS, as the
// wrapper's [[ -s ]] tested it), else leadStuckRun over the poll's list, with next's wiring of its own, as
// the _stuck-lines entry runs it, and with the LEAD_PRS_AT the queue was given. A run that fails says
// why on stderr as that entry's die does, and gives 1.
func (r *leadQueueRun) stuck() (leadagents.Stuck, int) {
	if info, err := r.c.store.Stat(r.c.frame.project + leadLinesDir + leadLinesPRsFile); err != nil || info.Size() == 0 {
		return leadagents.Stuck{}, 0
	}
	w, err := leadPlansWire(r.c)
	if err != nil {
		return leadagents.Stuck{}, r.c.die(1, leadStuckEntry+": "+err.Error())
	}
	defer w.close(false)
	// leadQueueParse checked that LEAD_PRS_AT is a whole number.
	prsAt, _ := strconv.ParseInt(r.a.prsAt, 10, 64)
	stuck, err := leadStuckRun(r.c, w, r.agents(), r.a.listed, prsAt, r.claude)
	w.flush()
	if err != nil {
		return leadagents.Stuck{}, r.c.die(1, leadStuckEntry+": "+err.Error())
	}
	return stuck, 0
}

// queueDropped is queue_dropped_lines: none with no file; else _queue-dropped lines with its stderr
// dropped, and after any lines it printed, the queue-dropped: lines LEAD_SEEN has when it fails.
func (r *leadQueueRun) queueDropped() ([]string, int) {
	file := r.c.frame.project + leadQueueDroppedFile
	if !r.c.store.IsFile(file) {
		return nil, 0
	}
	dropped := func(c *call) int { return queueDropped(c, gh.Host{}) }
	lines, code := r.entry(dropped, nil, io.Discard, leadQueueLinesForm, file)
	if code != 0 {
		lines = append(lines, r.seen(leadQueueSeenDropped)...)
	}
	return lines, 0
}

// restack is restack_lines: none when the first entry of .swarm/restack, as the glob sorts them, is not
// there (a folder with none, or a dangling link), else _restack-lines with LEAD_PRS_AT.
func (r *leadQueueRun) restack() ([]string, int) {
	if !r.firstThere(leadAgentLinesRestackDir, leadQueueAll, false) {
		return nil, 0
	}
	return r.entry(leadAgentLinesRestackRun, nil, nil, r.a.prsAt)
}

// reported is reported_lines: none when the first conductor report, as the glob sorts them, is not a
// file, else _reported-lines.
func (r *leadQueueRun) reported() ([]string, int) {
	if !r.firstThere(leadQueueSwarmDir, leadQueueReports, true) {
		return nil, 0
	}
	return r.entry(leadAgentLinesReportedRun, nil, nil)
}

// toLead is the conductors' notes to the lead: one note: line for each .swarm/inbox/to-lead-*.md
// file (leadagents.ToLeadLines). It reads the inbox folder on every poll, and a file only when there
// is one, and never fails the queue.
func (r *leadQueueRun) toLead() ([]string, int) {
	return leadagents.ToLeadLines(r.c.store, r.c.frame.project), 0
}

// firstThere is the wrappers' `set -- <glob>; [[ -e "$1" ]]` (or -f with file): whether the first path
// the pattern matches under dir is there, its links followed, and with file a regular file.
func (r *leadQueueRun) firstThere(dir, pattern string, file bool) bool {
	m := r.globbed(dir, pattern)
	if len(m) == 0 {
		return false
	}
	if file {
		return r.c.store.IsFile(m[0])
	}
	_, err := r.c.store.Stat(m[0])
	return err == nil
}

// sign is sign_blocked_lines: none with no events.tsv, else _sign-blocked-lines over the list.
func (r *leadQueueRun) sign() ([]string, int) {
	if !r.c.store.IsFile(r.c.frame.eventsLog) {
		return nil, 0
	}
	return r.entry(leadAgentLinesSignRun, r.agents(), nil)
}

// unpushed is unpushed_lines: none with no events.tsv, else leadagents.UnpushedLines over next's
// wiring, with fm's errors dropped as the bash's 2>/dev/null dropped them, the story's builder found in
// the list under the project's own panes, and git through the adapter. A queue_minutes that is not a
// whole number fails it with 1, saying so.
func (r *leadQueueRun) unpushed() ([]string, int) {
	if !r.c.store.IsFile(r.c.frame.eventsLog) {
		return nil, 0
	}
	minutes, err := r.queueMinutes()
	if err != nil {
		return nil, r.c.die(1, leadQueueEntry+": "+err.Error())
	}
	fm := func(story, key string) string {
		v, _ := r.w.fm(story, key)
		return v
	}
	return leadagents.UnpushedLines(leadagents.UnpushedDeps{
		Store: r.c.store, EventsLog: r.c.frame.eventsLog, LeadSeen: r.seenFile(), Board: r.c.frame.board,
		AgentsOK: r.a.listed, AgentKinds: r.c.frame.agentKinds, QueueMinutes: minutes, Now: clock.Real().Unix(),
		Rounds:   func() []leadagents.UnpushedRound { return leadagents.UnpushedRounds(r.c.store, r.c.frame.eventsLog) },
		Fm:       fm,
		Pane:     func(name string) string { return leadAgentLinesPane(r.list, r.w.ownPanes(), name) },
		RepoDir:  func(story string) (string, error) { return r.w.repoDir(fm(story, leadAgentLinesRepoKey)) },
		Worktree: boardstate.WorktreeFor,
		Git:      git.Repo{}.Run,
	}), 0
}

// queueMinutes is the queue_minutes setting as a whole number, or an error that says it is not one.
func (r *leadQueueRun) queueMinutes() (int64, error) {
	v := r.c.frame.setting(queueMinutesKey)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, errors.New("queue_minutes is not a whole number: " + strconv.Quote(v))
	}
	return n, nil
}

// idleBuilder is the idle-builder: lines: leadagents.IdleBuilderLines over the ready stories with a
// worktree (idleCandidates), the stuck: lines' builder-state read over the poll's one claude read
// (leadStuckIdle) and test-run read (leadStuckTestRun), bg_running (leadPlansBgRunning), the session's
// newest own work across its log and its subagents' logs (sessionNewest), and git through the adapter.
// named is the slugs the poll's stuck: and unpushed: lines named. A queue_minutes that is not a whole
// number fails it with 1, saying so.
func (r *leadQueueRun) idleBuilder(named []string) ([]string, int) {
	minutes, err := r.queueMinutes()
	if err != nil {
		return nil, r.c.die(1, leadQueueEntry+": "+err.Error())
	}
	c := r.c
	agents := &leadStuckList{list: r.list, own: r.w.ownPanes}
	return leadagents.IdleBuilderLines(leadagents.IdleBuilderDeps{
		Store: c.store, Record: c.frame.project + leadLinesDir + leadQueueIdleRecord, LeadSeen: r.seenFile(),
		Named: named, QueueMinutes: minutes, Now: clock.Real().Unix(), AgentsOK: r.a.listed,
		Candidates: r.idleCandidates,
		Pane:       agents.pane,
		Idle:       func(name string) (bool, error) { return leadStuckIdle(c, agents, r.claude, name) },
		OwnWork: func(name string) (int64, bool, error) {
			at, ok := sessionNewest(c, c.frame.agentsLog, name, c.frame.claudeProjects)
			return at, ok, nil
		},
		Tasks:   func(name string) (bool, error) { return leadPlansBgRunning(c, name), nil },
		TestRun: leadStuckTestRun(c),
		Git:     git.Repo{}.Run,
	}), 0
}

// idleCandidates is each ready story of a kind an agent builds, with its builder's name and the
// worktree of its build, when that worktree is there: a story with none has no edits to sit on. A
// story whose front matter or repo cannot be read is left out, as the queue's earlier lines read it.
func (r *leadQueueRun) idleCandidates() []leadagents.IdleBuilderCandidate {
	files, _ := graph.BoardFiles(r.c.store, r.c.frame.board, nextStories) // the queue's held: lines already warned
	var out []leadagents.IdleBuilderCandidate
	for _, f := range files {
		st, err := r.w.getFM(f, leadLinesStatusKey)
		if err != nil || st != leadQueueReady {
			continue
		}
		kind, err := r.w.getFM(f, leadLinesKindKey)
		if err != nil || !closebuild.AgentKind(r.c.frame.agentKinds, kind) {
			continue
		}
		repo, err := r.w.fm(f, leadLinesRepoKey)
		if err != nil {
			continue
		}
		src, err := r.w.repoDir(repo)
		if err != nil {
			continue
		}
		slug := leadQueueSlug(f)
		wt := boardstate.WorktreeFor(src, slug)
		if info, err := r.c.store.Stat(wt); err != nil || !info.IsDir() {
			continue
		}
		out = append(out, leadagents.IdleBuilderCandidate{Slug: slug, Name: agentnames.Cut(slug, report.AgentNameMax), Worktree: wt})
	}
	return out
}

// leadQueueSlug is a story file's slug: its name less .md.
func leadQueueSlug(f string) string { return strings.TrimSuffix(path.Base(f), nextItemExt) }
