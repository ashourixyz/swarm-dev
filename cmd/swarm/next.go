package main

// next.go is the wiring of swarm.sh next and _step, which bin/lib/board.sh's next_report and next_step
// ran in bash. Their rules are internal/next's (Step, Report, Seen, Unlisted, the conduct, ready, hold,
// stage, wait and idle rules) and internal/release's; this file hands each one its reads.
//
// A next run reads the board once at its start into a snapshot (nextSnap), as report_start's
// board_snapshot did, and every reader here reads through it. It sets the report's deadline
// (internal/reportwindow), reads herdr's agent list once, under that deadline, and hands that one list
// to every reader: the Go ones and the bash ones the bridge still runs. An agent's pane, status, epic,
// stop and turn are read here in process, over that list. The board reads other epics port stay
// in bash, and the binary asks for them through `_next-reads <kind>` (next_arms.go), one bash start for
// each, made where next_step made the read, so each gh call it makes comes in the same order.
// Under a report each read is cut at the deadline and named in the skip file, and the
// bridge's run is bounded at the deadline plus nextBridgeGrace.
//
// _step is the step alone, with no deadline and no report lines, as the lead's Stop hook and /epic and
// /hld read it (step_cache.go keeps its answer).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/noagent"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The environment next reads: the report's seconds and, from a bash report that runs a form, its
// deadline and skip file; HERDR_ENV; the tmp folder; and the caller names lead_bottleneck reads.
const (
	nextEnvSeconds   = "SWARM_REPORT_SECONDS"
	nextEnvTimes     = "SWARM_REPORT_TIMES" // 1 writes status's time lines to stderr, as status_time read it
	nextTimesOn      = "1"
	nextEnvHerdr     = "HERDR_ENV"
	nextEnvTmp       = "TMPDIR"
	nextEnvAgent     = "SWARM_AGENT"
	nextEnvGhCaller  = "SWARM_GH_CALLER"
	nextEnvPane      = "HERDR_PANE_ID"
	nextHerdrOn      = "1"
	nextAgentsName   = "herdr agent list" // the agent list's name when the deadline cuts it
	nextClaudeName   = "claude agents"    // and claude agents --json's
	nextBetweenName  = "between_turns "   // and a between read's that is due past it, before the agent's name
	nextAgentsTemp   = "/swarm-next-agents"
	nextReadsForm    = "next-reads" // bin/swarm.sh's _next-reads arm
	nextDefaultTmp   = "/tmp"
	nextStepListWait = 30 * time.Second // lead_agents' bound on herdr's list, HERDR_LIST_WAIT
	nextListWaitEnv  = leadEnvListWait  // sets that bound in seconds, as lead_agents reads it
	// nextBridgeGrace is how long past the report's deadline a bash read may run: the bash cuts its own
	// herdr and gh reads at the deadline, and this bounds what is left (its local reads). A between
	// read's lsof is a local read, and has it too.
	nextBridgeGrace = 20 * time.Second
)

// The board's folders the snapshot reads, and where their state files are under the project.
const (
	nextStories  = "stories"
	nextEpics    = "epics"
	nextHLD      = "hld"
	nextStateDir = "/.swarm/board-state/"
	nextItemExt  = ".md"
	nextItemGlob = "*" + nextItemExt
)

// Under the project: the file of no-agent: lines next has named (NEXT_SEEN), the tab records
// (STATE_DIR), and an epic's conductor report.
const (
	nextSeenFile    = "/.swarm/lead/next-seen"
	nextTabRecords  = "/.swarm/state"
	nextReportStart = "/.swarm/conduct-"
	nextReportEnd   = ".report.md"
)

func init() {
	register("next", entry{needsFrame: true, timed: true, run: nextCmd})
}

// nextSnap is the store next's readers read through: each story, epic and HLD file under the board,
// and each state file of a story or epic, as it was when the run began (board_snapshot), and every
// other path as it is now. Writes go to the store under it. An edit another process makes during the
// run shows on the next run, as a bash report saw it. A state file is kept whether it was there or
// not, so one another process writes or removes during the run reads as the run began: the snapshot
// answers its reads, its stat and its test.
type nextSnap struct {
	iface.StampStore
	kept   map[string][]byte
	info   map[string]fs.FileInfo
	absent map[string]bool
}

// ReadFile is the kept bytes of a path the snapshot read, not there for a state file that was not,
// else the store's read. A kept item file that is gone now reads as gone, as board_snap_read answered
// only for a file still there; a state file answers as the run began either way.
func (s *nextSnap) ReadFile(p string) ([]byte, error) {
	if b, ok := s.kept[p]; ok {
		if _, isState := s.info[p]; isState || s.StampStore.IsFile(p) {
			return b, nil
		}
		return s.StampStore.ReadFile(p)
	}
	if s.absent[p] {
		return nil, fs.ErrNotExist
	}
	return s.StampStore.ReadFile(p)
}

// Stat is what the snapshot found at a state file, else the store's stat.
func (s *nextSnap) Stat(p string) (fs.FileInfo, error) {
	if fi, ok := s.info[p]; ok {
		return fi, nil
	}
	if s.absent[p] {
		return nil, fs.ErrNotExist
	}
	return s.StampStore.Stat(p)
}

// IsFile is whether the snapshot found a regular file at a state file, else the store's test.
func (s *nextSnap) IsFile(p string) bool {
	if fi, ok := s.info[p]; ok {
		return fi.Mode().IsRegular()
	}
	if s.absent[p] {
		return false
	}
	return s.StampStore.IsFile(p)
}

// nextTakeSnap reads the board into a snapshot over st: every regular file named *.md in the board's
// stories, epics and hld folders, and the state file of each story and epic that has one. A file it
// cannot read is left to be read when asked for, as board_snapshot leaves it.
func nextTakeSnap(st iface.StampStore, board, project string) *nextSnap {
	s := &nextSnap{StampStore: st}
	s.drop()
	for _, dir := range []string{nextStories, nextEpics, nextHLD} {
		// The pattern is fixed, so Glob cannot fail on it.
		paths, _ := st.Glob(board+"/"+dir, nextItemGlob)
		for _, p := range paths {
			s.keep(p)
			if dir != nextHLD {
				name := p[strings.LastIndexByte(p, '/')+1:]
				s.keepState(project + nextStateDir + dir + "/" + strings.TrimSuffix(name, nextItemExt))
			}
		}
	}
	return s
}

// drop ends the snapshot: every later read reads the files, as a board-state write the report's own
// process made ended bash's snapshot. A conductor start is next's own write, made by a command it runs.
func (s *nextSnap) drop() {
	s.kept, s.info, s.absent = map[string][]byte{}, map[string]fs.FileInfo{}, map[string]bool{}
}

// keepState keeps a state file as the run found it: its stat and bytes, or that it was not there. One
// there that cannot be read is left to be read when asked for, so the reader says why.
func (s *nextSnap) keepState(p string) {
	fi, err := s.StampStore.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		s.absent[p] = true
		return
	}
	if err != nil || !fi.Mode().IsRegular() {
		return
	}
	if b, err := s.StampStore.ReadFile(p); err == nil {
		s.kept[p], s.info[p] = b, fi
	}
}

// keep reads p into the snapshot when it is a regular file that can be read.
func (s *nextSnap) keep(p string) {
	if !s.StampStore.IsFile(p) {
		return
	}
	if b, err := s.StampStore.ReadFile(p); err == nil {
		s.kept[p] = b
	}
}

// nextWire is one next or _step run: the call, its store the snapshot; the report's deadline when the
// run has one (bounded); herdr's one agent list; and what it has read so far, each read once.
type nextWire struct {
	c          *call
	base       iface.StampStore
	snap       *nextSnap // the board as the run began, nil for a form
	herdrEnv   bool
	bounded    bool
	window     reportwindow.Window
	listing    string
	listOK     bool
	agentsDone bool   // herdr's list was read, or there is none to read
	listAnyway bool   // read herdr's list outside a pane too, as conduct_ready's own herdr agent list did
	agents     string // the agent list's file for the bash reads, "" when there is none
	reader     frontmatter.Reader
	graph      graph.Graph
	board      *boardstate.Board

	steps      *nextArmsStepReads
	stepsErr   error
	red        *nextArmsStepReads // the red kind's answer: no no-agent lines
	redErr     error
	own        []string
	ownRead    bool
	given      *[]string      // the no-agent lines the caller read (status), nil when it read none
	failures   int            // the queued reads that gave no answer
	run        nextArmsRunner // the bash reads' runner in place of arms, for a test; nil runs arms
	reviewRead bool           // the stories in review were read (reviewStories)
	review     []string
	reviewErr  error
	claude     *nextClaude
	costs      map[string]string
	warnings   []string               // the stderr lines bash would have printed, in their order
	tags       *release.OriginTagRead // origin's tags, read once a run (originTags)
}

// nextClaude is claude_agents' listing, as the last stop read took it.
type nextClaude struct {
	listing string
	err     error
}

// nextMode is how a run reads: under a report's deadline or not, with the deadline and skip file a
// bash report handed down (status's forms) or its own, and through a snapshot of the board or not (a
// form reads the board as it is, as the bash function did).
type nextMode struct {
	bounded bool
	handed  bool
	snap    bool
}

// newNextWire sets a run up: the snapshot and the window. herdr's agent list is read on the first
// read that needs it (agentList). close removes the list's file and the window's skip file.
func newNextWire(c *call, mode nextMode) (*nextWire, error) {
	st, ok := c.store.(iface.StampStore)
	if !ok {
		return nil, errors.New("the store cannot make a temp file")
	}
	var store iface.StampStore = st
	// The deadline starts before the snapshot, as report_start set REPORT_END before board_snapshot,
	// so the time a snapshot takes comes out of the report's own.
	var window reportwindow.Window
	if mode.bounded {
		window = nextWindow(mode.handed)
	}
	var snap *nextSnap
	if mode.snap {
		snap = nextTakeSnap(st, c.frame.board, c.frame.project)
		store = snap
	}
	wc := *c
	wc.store = store
	w := &nextWire{c: &wc, base: st, snap: snap, herdrEnv: nextHerdrEnv(), costs: map[string]string{}}
	w.reader = frontmatter.Reader{Store: store, Board: c.frame.board, ProjectDir: c.frame.project}
	w.graph = graph.Graph{Reader: w.reader, Repo: git.Repo{}}
	w.board = &boardstate.Board{Graph: w.graph}
	w.window, w.bounded = window, mode.bounded
	return w, nil
}

// nextHerdrEnv is HERDR_ENV=1: the run is inside a herdr pane.
func nextHerdrEnv() bool { return os.Getenv(nextEnvHerdr) == nextHerdrOn }

// nextReportTimes is SWARM_REPORT_TIMES=1: status writes a time line for each section to stderr.
func nextReportTimes() bool { return os.Getenv(nextEnvTimes) == nextTimesOn }

// nextTmpDir is TMPDIR, /tmp when it is unset or empty: where a run's temp files go.
func nextTmpDir() string {
	if tmp := os.Getenv(nextEnvTmp); tmp != "" {
		return tmp
	}
	return nextDefaultTmp
}

// startWindow starts the report's deadline (report_start): its own, or with handed the deadline and
// skip file a bash report handed down. Every read from here on keeps to it.
func (w *nextWire) startWindow(handed bool) {
	w.window, w.bounded = nextWindow(handed), true
}

// nextWindow is report_start's window from now: SWARM_REPORT_SECONDS from now, or with handed the
// deadline and skip file a bash report handed down.
func nextWindow(handed bool) reportwindow.Window {
	env := reportwindow.Env{Seconds: os.Getenv(nextEnvSeconds), TmpDir: os.Getenv(nextEnvTmp), PID: os.Getpid()}
	if handed {
		env.End, env.SkipFile = os.Getenv(envReportEnd), os.Getenv(envReportSkip)
	}
	return reportwindow.Start(env, clock.Real())
}

// bridgeEnv is what the bash reads get: the agent list's file, and the report's deadline and skip file
// under a report, empty otherwise, so a deadline the caller's environment holds never reaches them.
func (w *nextWire) bridgeEnv() []string {
	if !w.bounded {
		return []string{nextArmsAgentsEnv + "=" + w.agents, envReportEnd + "=", envReportSkip + "="}
	}
	return []string{nextArmsAgentsEnv + "=" + w.agents, envReportEnd + "=" + w.window.End, envReportSkip + "=" + w.window.SkipFile}
}

// agentList is herdr's agent list and whether herdr gave one, read on the first call.
func (w *nextWire) agentList() (string, bool) {
	if !w.agentsDone {
		w.agentsDone = true
		w.readAgents()
	}
	return w.listing, w.listOK
}

// readAgents reads herdr's agent list once, inside herdr only (or with listAnyway, as a form whose
// bash read herdr's list wherever it ran): under the deadline, a list it cuts named
// in the skip file, else within lead_agents' bound (SWARM_LEAD_LIST_WAIT, else 30 s). A list that worked goes to a temp file the bash
// reads answer every `herdr agent list` from.
func (w *nextWire) readAgents() {
	if !w.herdrEnv && !w.listAnyway {
		return
	}
	bound := nextStepListWait
	if v := os.Getenv(nextListWaitEnv); v != "" {
		bound, _ = reportwindow.Bound(v, clock.Real()) // within's seconds: at least 1, a word reading as 1
	}
	if w.bounded {
		left, ok := w.window.Left(clock.Real())
		if !ok {
			w.cut(nextAgentsName)
			return
		}
		bound = left
	}
	out, err := herdr.Runner{Group: true, Ctx: w.c.ctx}.Agents(bound)
	if err != nil {
		if _, ok := w.window.Left(clock.Real()); w.bounded && !ok {
			w.cut(nextAgentsName)
		}
		return
	}
	listing := strings.TrimRight(string(out), "\n")
	// A list the bash reads cannot be handed is no list at all, as herdr giving none: every reader then
	// fails alike, and no conductor starts on a read that saw nothing.
	f, err := w.base.CreateTemp(nextTmpDir()+nextAgentsTemp, []byte(listing))
	if err != nil {
		w.warnNow(nextWarnHead + "next: cannot keep herdr's agent list for its bash reads (" + err.Error() + "), so it reads none")
		return
	}
	w.agents, w.listing, w.listOK = f, listing, true
}

// cut names a read the deadline cut, as report_read does.
func (w *nextWire) cut(name string) {
	_ = w.window.Cut(w.base, name) // a skip file that cannot take the name only leaves it unnamed
}

// close removes the agent list's file and, for a run with its own window, the skip file.
func (w *nextWire) close(handed bool) {
	if w.agents != "" {
		_ = w.base.Remove(w.agents)
	}
	if w.bounded && !handed && w.window.SkipFile != "" {
		_ = w.base.Remove(w.window.SkipFile)
	}
}

// reads is the runner the wire's bash reads go through: arms, or in a test a stand-in for it.
func (w *nextWire) reads(stdout io.Writer, args ...string) int {
	if w.run != nil {
		return w.run(stdout, args...)
	}
	return w.arms(stdout, args...)
}

// arms runs `_next-reads <args...>`, its stdout to stdout: under the deadline, bounded at it plus
// nextBridgeGrace, else as bash ran the read, unbounded.
func (w *nextWire) arms(stdout io.Writer, args ...string) int {
	if len(args) > 0 && nextArmsListKinds[args[0]] {
		w.agentList()
	}
	w.c.bridgeEnv = w.bridgeEnv()
	if !w.bounded {
		return w.c.swarm(stdout, "_"+nextReadsForm, args...)
	}
	end, err := strconv.ParseFloat(w.window.End, 64)
	if err != nil {
		return bridgeCutExit
	}
	at := time.Unix(0, int64(end*float64(time.Second))).Add(nextBridgeGrace)
	ctx, cancel := context.WithDeadline(w.c.readCtx(), at)
	defer cancel()
	return w.c.bridgeWithin(ctx, stdout, "_"+nextReadsForm, args...)
}

// nextArmsListKinds are the kinds whose bash reads ask herdr for its agent list, which they answer
// from the one list the run read: every other kind reads none, and no list is read for it.
var nextArmsListKinds = map[string]bool{
	nextArmsStepKind: true, nextArmsQueuedKind: true,
}

// redReads is main_red's line and board_excludes' lines: the step kind's answer when it has been
// read, else the red kind's, read once, which reads no herdr list: next reads it for its front lines,
// before any read of herdr or gh.
func (w *nextWire) redReads() (nextArmsStepReads, error) {
	if w.steps != nil || w.stepsErr != nil {
		return w.stepReads()
	}
	if w.red == nil && w.redErr == nil {
		s, err := nextArmsRedRead(w.reads)
		w.red, w.redErr = &s, err
	}
	if w.redErr != nil {
		return nextArmsStepReads{}, w.redErr
	}
	return *w.red, nil
}

// mainRed is the step's read of main_red: inside herdr, where the no-agent read follows it, the step
// kind's answer, so one bash start gives both; else, or once next's front lines read it, redReads'.
func (w *nextWire) mainRed() (nextArmsStepReads, error) {
	if w.red == nil && w.redErr == nil && w.given == nil {
		if _, ok := w.agentList(); ok {
			return w.stepReads()
		}
	}
	return w.redReads()
}

// stepReads is the step kind's answer, read once: main_red's line, no_agent_lines' and
// board_excludes'.
func (w *nextWire) stepReads() (nextArmsStepReads, error) {
	if w.steps == nil && w.stepsErr == nil {
		s, err := nextArmsStepRead(w.reads)
		w.steps, w.stepsErr = &s, err
	}
	if w.stepsErr != nil {
		return nextArmsStepReads{}, w.stepsErr
	}
	return *w.steps, nil
}

// agentField is agent_field <name> <field> [any] over the one agent list, read first when no read has
// needed it yet: "" when herdr gave none, or lists no such agent in this project's panes (with
// anyPane, in any project's).
func (w *nextWire) agentField(name, field string, anyPane bool) string {
	listing, ok := w.agentList()
	if !ok {
		return ""
	}
	v, _ := agentnames.Field([]byte(listing), agentnames.OwnPanes(w.base, w.c.frame.project+nextTabRecords),
		agentnames.Query{Name: name, Field: field, Any: anyPane})
	return v
}

// readFailed counts a bash read that gave no answer, so conduct_ready's cut check sees it and starts no
// conductor. One the deadline cut is named in the skip file too, as the bash names the reads it cuts.
func (w *nextWire) readFailed(kind string, err error) {
	w.failures++
	if errors.Is(err, errNextArmsCut) {
		w.cut("_" + nextReadsForm + " " + kind)
	}
}

// cuts is report_cuts, and every bash read that gave no answer: conduct_ready starts no conductor once
// it moves, as a read that was cut or failed could hide a stopped one.
func (w *nextWire) cuts() (int, error) {
	n, err := w.window.Cuts(w.base)
	return n + w.failures, err
}

// ownPanes is own_panes: the panes this project's tab records name.
func (w *nextWire) ownPanes() []string {
	if w.ownRead {
		return w.own
	}
	files, err := w.base.Glob(w.c.frame.project+nextTabRecords, "*")
	if err != nil {
		return nil
	}
	var texts []string
	for _, p := range files {
		if data, err := w.base.ReadFile(p); err == nil {
			texts = append(texts, string(data))
		}
	}
	w.own, w.ownRead = stalls.OwnPanes(texts), true
	return w.own
}

// running is running_conductors over the one agent list: none when herdr gave none.
func (w *nextWire) running() []string {
	listing, ok := w.agentList()
	if !ok {
		return nil
	}
	return next.RunningConductors(listing, w.ownPanes)
}

// conductEpic is conduct_epic <agent>, "" for no name. It reads herdr's agent list first when no read
// has yet, though the epic needs none: the bash read it replaced did, and each herdr call stays.
func (w *nextWire) conductEpic(name string) string {
	w.agentList()
	if name == "" {
		return ""
	}
	return conductorEpic(w.c, name)
}

// report is conductor_report <agent>: where the conductor writes its report.
func (w *nextWire) report(agent string) string {
	return boardstate.ConductorReport(w.c.frame.project, w.conductEpic, agent)
}

// stop is stop_kind <name> <pane>: one read of the pane (the _stop-kind entry's), "" for no stop. It
// then takes claude_agents' listing for claudeAgents, as conductor_stop's session_state read it next.
// Under a report each of the two is cut at the deadline and named in the skip file, which moves cuts.
// A run with no signal catch of its own (next, _step) reads under one, so a TERM, HUP or INT kills the
// herdr or claude in flight: herdr runs in a process group of its own, which the signal never reaches.
func (w *nextWire) stop(name, pane string) string {
	w.agentList()
	c := *w.c
	c.store = w.base
	if c.ctx == nil {
		ctx, done := signalsWaitCatch(context.Background(), func() {}, os.Exit)
		defer done()
		c.ctx = ctx
	}
	kind, _ := nextEntry(&c, func(s *call) int { return paneCheckStopKindWith(s, nextLookup(w.bridgeEnv())) }, "", name, pane)
	listing, err := w.claudeRead(&c)
	w.claude = &nextClaude{listing: listing, err: err}
	return strings.TrimRight(kind, "\n")
}

// claudeRead is claude_agents: claude agents --json's listing, its newlines at the end cut off, and an
// error when claude failed. Under a report it gets the time left, and a read the deadline cuts, or that
// would start past it, is named in the skip file. Outside one nothing bounds it but c's context.
func (w *nextWire) claudeRead(c *call) (string, error) {
	r := herdr.Runner{Group: true, Ctx: c.ctx}
	if !w.bounded {
		out, err := r.ClaudeAgents(c.readCtx())
		return nextTrim(out), err
	}
	left, ok := w.window.Left(clock.Real())
	if !ok {
		w.cut(nextClaudeName)
		return "", context.DeadlineExceeded
	}
	got := r.ClaudeAgentsWithin(left)
	if errors.Is(got.Err, context.DeadlineExceeded) {
		w.cut(nextClaudeName)
	}
	return nextTrim([]byte(got.Stdout)), got.Err
}

// between is between_turns <name>: herdr reads the agent done or idle, and nextBetween holds. Under a
// report a read due at or past the deadline is not run and is false, named in the skip file.
func (w *nextWire) between(name string) bool {
	status := w.agentField(name, agentnames.FieldStatus, false)
	if !nextTurnEnded(status) {
		return false
	}
	ctx := w.c.readCtx()
	if w.bounded {
		left, ok := w.window.Left(clock.Real())
		if !ok {
			w.cut(nextBetweenName + name)
			return false
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, left+nextBridgeGrace)
		defer cancel()
	}
	c := *w.c
	c.store = w.base
	return nextBetween(&c, herdr.Runner{Ctx: ctx}, []byte(w.listing), name, w.agentField(name, agentnames.FieldPane, false), status)
}

// nextTurnEnded is between_turns' first test: herdr reads the agent done or idle.
func nextTurnEnded(status string) bool { return status == "done" || status == "idle" }

// nextBetween is the rest of between_turns, for an agent in pane that herdr reads as status: the
// _bg-running --between entry over the session list names for the pane (agents.tsv's for name when it
// names none). A runner whose context ended gives false.
func nextBetween(c *call, runner herdr.Runner, list []byte, name, pane, status string) bool {
	sid, _, _ := panes.SessionForPane(list, pane) // a list it cannot read names no session
	_, code := nextEntry(c, func(s *call) int { return bgRunningBetweenCmd(s, runner) }, "",
		bgRunningBetween, c.frame.agentsLog, name, c.frame.claudeProjects, status, sid)
	return code == 0 && runner.Ctx.Err() == nil
}

// nextEntry runs an entry's func in this process as bash's $( binary_run <entry> ... ) ran it: over
// stdin, its stderr the call's, and a die that names no outcome. It gives what the entry printed and
// its exit code.
func nextEntry(c *call, run func(*call) int, stdin string, args ...string) (string, int) {
	var out bytes.Buffer
	sub := *c
	sub.args, sub.stdin, sub.stdout = args, strings.NewReader(stdin), &out
	sub.frame.dieFile = ""
	code := run(&sub)
	return out.String(), code
}

// nextLookup answers an environment lookup from pairs, NAME=value each.
func nextLookup(pairs []string) lookupEnv {
	return func(name string) (string, bool) {
		for _, p := range pairs {
			if v, ok := strings.CutPrefix(p, name+"="); ok {
				return v, true
			}
		}
		return "", false
	}
}

// claudeAgents is claude_agents' listing as the last stop read took it, with an error when the call
// failed: conductor_stop reads it only after its stop_kind, so every read here follows one.
func (w *nextWire) claudeAgents() (string, error) {
	if w.claude == nil {
		return "", errors.New("no claude_agents listing was read")
	}
	return w.claude.listing, w.claude.err
}

// costsTag is costs_tag <file>, through the bash read, each file's read once: a read that failed
// costs money, as a PR prs_held gave no line for does.
func (w *nextWire) costsTag(file string) (string, error) {
	if t, ok := w.costs[file]; ok {
		return t, nil
	}
	tags, err := nextArmsCostsRead(w.reads, []string{file})
	if err != nil || len(tags) != 1 {
		return boardstate.CostsMoneyTag, err
	}
	w.costs[file] = tags[0]
	return tags[0], nil
}

// hasRecords is has_records <label>, through the bash read: false when it failed.
func (w *nextWire) hasRecords(label string) bool {
	yes, err := nextArmsRecordsRead(w.reads, []string{label})
	return err == nil && len(yes) == 1 && yes[0]
}

// warn keeps a line for stderr, written once the run's lines are worked out, as bash's readers printed
// theirs before next printed its own.
func (w *nextWire) warn(err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		if l != "" {
			w.warnings = append(w.warnings, l)
		}
	}
}

// flush writes the kept stderr lines, each after "swarm: ", as the binary's readers say a read that
// failed.
func (w *nextWire) flush() {
	for _, l := range w.warnings {
		_, _ = fmt.Fprintln(w.c.stderr, nextWarnHead+l) // stderr that fails to take a warning cannot change next's lines
	}
	w.warnings = nil
}

// nextCmd is the next entry: next_report. It prints the front lines (_next-front's), then the
// took-over: line when it holds (next_took_over.go), then Report's step and lines, under the report's
// deadline, then the no-wait: line when it holds (next_nowait.go), and exits 0. A step that fails
// stops next with one line and exit 1, as errexit stopped next_step.
// With an argument it exits exitUsage. In a session the lead file marks superseded (next_lead.go) it
// prints only the superseded: line, reads nothing else and exits 0.
func nextCmd(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "next takes no argument, and was given "+strconv.Itoa(len(c.args))+": "+strconv.Quote(strings.Join(c.args, " ")))
	}
	signalsIgnorePipe()
	if line := nextLeadSuperseded(c, "next", nextLeadPs(c)); line != "" {
		_, _ = fmt.Fprintln(c.stdout, line) // a reader that stopped early is no error of next's
		return 0
	}
	w, err := newNextWire(c, nextMode{snap: true})
	if err != nil {
		return c.die(1, "next: "+err.Error())
	}
	defer w.close(false)
	w.front()
	w.tookOver()
	w.startWindow(false)
	err = next.Report(w.reportDeps())
	w.flush()
	if err != nil {
		return c.die(1, "next: the step could not be worked out: "+err.Error())
	}
	w.nowait()
	return 0
}

// front prints _next-front's lines, held ones alone while main_red names a fix-main, in one write
// whose error is dropped. A front that fails is a warning, as next_report gave it; its own stderr is
// dropped.
func (w *nextWire) front() {
	var out bytes.Buffer
	sub := *w.c
	sub.stdout, sub.stderr, sub.args = &out, io.Discard, nil
	sub.frame.dieFile = ""
	if s, err := w.redReads(); err == nil && s.Red != nil {
		sub.args = []string{nextFrontHeldOnly}
	}
	if code := nextFront(&sub); code != 0 {
		_, _ = fmt.Fprintln(w.c.stderr, "warning: next's front lines could not be read (exit "+strconv.Itoa(code)+")")
		return
	}
	_, _ = w.c.stdout.Write(out.Bytes()) // a reader that stopped early is no error of next's
}

// stepRun is next.Step over the wire's reads, its FM errors kept for stderr.
func (w *nextWire) stepRun() (next.StepResult, error) {
	res, err := next.Step(w.stepDeps())
	w.warn(res.Errs)
	return res, err
}

// reportStep is the step as Report and Lines take it.
func (w *nextWire) reportStep() (next.ReportStep, error) {
	res, err := w.stepRun()
	return next.ReportStep{Lines: res.Lines, ReleaseHeld: res.Held, NoAgent: res.NoAgentNamed,
		NoAgentChecked: res.NoAgentChecked, NoAgentNow: res.NoAgentLines}, err
}

// linesGiven is next_lines, what status shows of next: next.Lines over the step, handed the no-agent
// lines the caller read (status's), so the step reads neither herdr's list nor ps for them.
func (w *nextWire) linesGiven(noAgent []string) ([]string, error) {
	w.given = &noAgent
	return next.Lines(next.LinesDeps{Step: w.reportStep, Holds: w.holdLines})
}

// The settings and variables the deps read.
const (
	nextGhCache    = "SWARM_GH_CACHE"
	nextGhFresh    = "SWARM_GH_FRESH"
	nextGhFresh2   = "GH_FRESH"
	nextNonFixWait = "SWARM_NON_FIX_WAIT"
	nextNoDeadline = "-"
	nextSep        = " "
)

// nextWarnHead starts each read error next says on stderr.
const nextWarnHead = "swarm: "

// trim is a read as $( ) takes it: every newline at its end cut off.
func nextTrim(b []byte) string { return strings.TrimRight(string(b), "\n") }

// fm is fm <file> <key>, as $( ) takes it, with its error.
func (w *nextWire) fm(file, key string) (string, error) {
	out, _, err := w.reader.FM(file, key)
	return nextTrim(out), err
}

// getFM is get_fm <file> <key>, as $( ) takes it, with its error.
func (w *nextWire) getFM(file, key string) (string, error) {
	out, _, err := w.reader.GetFM(file, key)
	return nextTrim(out), err
}

// files is `board <dir>`: the board's item files in dir, in board order.
func (w *nextWire) files(dir string) []string {
	out, err := graph.BoardFiles(w.c.store, w.c.frame.board, dir)
	w.warn(err)
	return out
}

// repoDir is repo_dir <name>: where a story's repo is.
func (w *nextWire) repoDir(name string) (string, error) {
	return base.RepoDir(w.c.store, w.c.frame.project, w.c.frame.setting(reposDirKey), name)
}

// ready is the ready rules over the snapshot.
func (w *nextWire) ready() next.ReadyDeps {
	return next.ReadyDeps{
		Graph: w.graph, InRepo: w.c.frame.boardInRepo, AgentKinds: w.c.frame.agentKinds,
		EpicBuilt:      w.board.EpicBuilt,
		EpicHasStories: func(epic string) (bool, error) { return w.board.EpicHasStories(epic, "") },
		EpicStories:    w.board.EpicStories,
		RepoDir:        w.repoDir,
		WorktreeFor:    boardstate.WorktreeFor,
	}
}

// nextReadyUnheld is board_ready --started less each story under the lead's hold (nextFrontHeld), the
// lines conduct_ready starts conductors for: no conductor starts a held story, so an epic whose ready
// stories are all held gets none.
func (w *nextWire) nextReadyUnheld() ([]string, error) {
	r := w.ready()
	r.Held = w.c.nextFrontHeld()
	return r.BoardReady(next.ReadyStarted)
}

// holds is the hold rules over the snapshot.
func (w *nextWire) holds() next.HoldsDeps {
	r := w.ready()
	return next.HoldsDeps{
		Graph: w.graph, AgentKinds: w.c.frame.agentKinds, Merge: w.c.frame.setting(mergeKey),
		OneOffStarted: r.OneOffStarted,
		IsEscalated:   func(f string) (bool, error) { return boardstate.IsEscalated(w.reader, f) },
		LastEvent:     func(s string) (string, error) { return boardstate.LastEvent(w.c.store, w.c.frame.eventsLog, s) },
		StoryPRs:      func(f string) ([]string, error) { return boardstate.StoryPRs(w.reader, f) },
		CostsTag:      w.costsTag,
		ConductEpic:   func(name string) (string, error) { return w.conductEpic(name), nil },
		NoAgentGranted: func(slug string) (bool, error) {
			// A grants: that cannot be read grants nothing, as granted_merge read it: its partial grants
			// never pass.
			g, err := readerHLDItemGrants(w.c, nil, w.c.frame.board+"/"+nextStories+"/"+slug+nextItemExt)
			return err == nil && strings.Contains(nextSep+g+nextSep, nextSep+nextGrantMerge+nextSep), err
		},
	}
}

// nextGrantMerge is the grant that lets the lead merge a story's PR.
const nextGrantMerge = "merge"

// stage is the stage rules over the snapshot, with the run's one read of origin's tags.
func (w *nextWire) stage() next.StageDeps {
	return next.StageDeps{Reader: w.reader, Repo: git.Repo{}, InRepo: w.c.frame.boardInRepo, WorktreeFor: boardstate.WorktreeFor,
		Tags: w.originTags()}
}

// originTags is the run's one read of origin's tags, which the stage step and the release arm share:
// the real git in the project, its answer kept under the project's .swarm/ in the real store (never
// the snapshot), and its bound the report's deadline when the run has one (next), else
// release.OriginTagsWait (_step). The deadline is set on each call, as next starts its window after
// the wire.
func (w *nextWire) originTags() *release.OriginTagRead {
	if w.tags == nil {
		w.tags = &release.OriginTagRead{Repo: git.Repo{}, Store: w.base, Clock: clock.Real, ProjectDir: w.c.frame.project}
	}
	w.tags.End = time.Time{}
	if w.bounded {
		w.tags.End, _ = releaseReadsDeadline(w.window.End)
	}
	return w.tags
}

// stagedDraft is staged_draft's rows, as lines.
func (w *nextWire) stagedDraft(files []string) ([]string, error) {
	rows, err := w.stage().StagedDraft(files)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.String()
	}
	return out, err
}

// wait is waiting_on_user's reads over the snapshot.
func (w *nextWire) wait() next.WaitDeps {
	st := w.stage()
	return next.WaitDeps{
		Graph: w.graph, InRepo: w.c.frame.boardInRepo, AgentKinds: w.c.frame.agentKinds,
		Draft:          epicguard.Draft{Store: w.c.store, Board: w.c.frame.board, Grants: readerEpicguardGrants, LeadEpics: readerEpicguardLead(w.c)},
		MergeRows:      w.mergeRows,
		StagedDraft:    w.stagedDraft,
		StageWorktrees: st.StageWorktrees,
		HLDBlocked:     st.HLDBlocked,
		HLDPROpen:      func(name, kind string) bool { return boardstate.HLDPROpen(w.c.store, w.c.frame.project, name, kind) },
		EpicHasStories: func(epic string) (bool, error) { return w.board.EpicHasStories(epic, "") },
		IsEscalated:    func(f string) (bool, error) { return boardstate.IsEscalated(w.reader, f) },
	}
}

// mergeRows is merge_rows for every review item, through the bash rows read: each item's rows joined
// by newlines, "" for one the read gave none.
func (w *nextWire) mergeRows(files []string, holds string, given bool) ([]string, error) {
	var h *string
	if given {
		h = &holds
	}
	items, err := nextArmsRowsWith(w.reads, h, files)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = strings.Join(it.Rows, "\n")
	}
	return out, nil
}

// idle is the idle rules over the snapshot.
func (w *nextWire) idle() next.IdleDeps {
	r := w.ready()
	return next.IdleDeps{
		Graph: w.graph, Repo: git.Repo{}, Project: w.c.frame.project, Findings: w.c.frame.findingsLog,
		Idle:           w.idleRows,
		PlannableEpics: r.PlannableEpics,
		EpicHasStories: func(epic string) (bool, error) { return w.board.EpicHasStories(epic, "") },
		EpicReadyStory: r.EpicReadyStory,
		StagedDraft:    w.stagedDraft,
		BuildableStory: r.BuildableStory,
		WorktreeFor:    boardstate.WorktreeFor,
		HasRecords:     w.hasRecords,
	}
}

// idleRows is touches_rows.py --idle's lines: touchesrows.Idle over the board, with the frame's agent
// kinds, queue_minutes and backlog conductor.
func (w *nextWire) idleRows() ([]string, error) {
	backlog, err := w.c.frame.backlogConductor()
	if err != nil {
		return nil, err
	}
	minutes, _ := strconv.Atoi(w.c.frame.setting(queueMinutesKey))
	now := clock.Real()
	return touchesrows.Idle(w.c.store, git.Repo{}, touchesrows.Board{
		Stories: w.c.frame.board + "/" + nextStories,
		State:   w.c.frame.project + nextStateDir + nextStories,
		Project: w.c.frame.project,
		Repos:   w.c.frame.setting(reposDirKey),
	}, touchesrows.IdleArgs{Kinds: strings.Fields(w.c.frame.agentKinds), QueueMinutes: minutes, Backlog: backlog,
		Now: float64(now.UnixNano()) / float64(time.Second)})
}

// conduct is the conduct rules over the snapshot and the one agent list.
func (w *nextWire) conduct() next.ConductDeps {
	r := w.ready()
	return next.ConductDeps{
		Store: w.c.store, Project: w.c.frame.project, Board: w.c.frame.board,
		StateDir: w.c.frame.project + nextStateDir, EventsLog: w.c.frame.eventsLog, AgentsLog: w.c.frame.agentsLog,
		Sessions: sessions.Sessions{Store: w.c.store, Projects: w.c.frame.claudeProjects},
		HerdrEnv: w.herdrEnv, Agent: os.Getenv(nextEnvAgent) != "",
		Agents: func() (string, error) {
			listing, ok := w.agentList()
			if !ok {
				return "", errors.New("herdr gave no agent list")
			}
			return listing, nil
		},
		OwnPanes:      w.ownPanes,
		ClaudeAgents:  w.claudeAgents,
		AgentField:    func(name, field string) string { return w.conductField(name, field, false) },
		NameHeld:      func(name string) bool { return w.conductField(name, agentnames.FieldStatus, true) != "" },
		StopKind:      w.stop,
		ConductorName: w.conductorName,
		ConductEpic:   w.conductEpic,
		BoardReady:    w.nextReadyUnheld,
		ReviewStories: w.reviewStories,
		OneOffStarted: r.OneOffStarted,
		MergeRuleStop: w.mergeRuleStop,
		Cuts:          w.cuts,
		Start:         w.start,
	}
}

// conductField is agentField for conduct_ready, once the stories in review are read (reviewStories,
// once a run). The bash read it replaced was handed their conductors' names, so a costs: that cannot be
// read keeps its line on stderr though the step fails before conduct_ready reads them itself.
func (w *nextWire) conductField(name, field string, anyPane bool) string {
	_, _ = w.reviewStories()
	return w.agentField(name, field, anyPane)
}

// conductorName is conductor_name <epic>|backlog.
func (w *nextWire) conductorName(epic string) string {
	if epic == nextFrontBacklog {
		name, _ := w.c.frame.backlogConductor()
		return name
	}
	return next.FrontConductor(epic)
}

// mergeRuleStop is merge_rule_stop: allowrule's line, and true, when no conductor may start.
func (w *nextWire) mergeRuleStop() (string, bool) {
	cfg := os.Getenv(nextClaudeConfigEnv)
	if cfg == "" {
		cfg = os.Getenv(nextHomeEnv) + nextClaudeDir
	}
	r := allowrule.Reader{Store: w.c.store, Repo: git.Repo{}, ConfigDir: cfg, Project: w.c.frame.project}
	return r.Stop(w.c.frame.setting(mergeKey))
}

// The folder merge_rule_stop hands _merge-rule stop: CLAUDE_CONFIG_DIR, else ~/.claude.
const (
	nextClaudeConfigEnv = "CLAUDE_CONFIG_DIR"
	nextHomeEnv         = "HOME"
	nextClaudeDir       = "/.claude"
)

// start runs `swarm.sh conduct <arg>`, which logs its own conduct line as a dispatched conduct does,
// to its end however long it takes: a start cut partway would leave a pane with no conductor. Its
// stdout and stderr come back together. What it wrote shows to every read after it: the snapshot ends.
func (w *nextWire) start(arg string) (int, string) {
	var out bytes.Buffer
	sub := *w.c
	sub.stdout, sub.stderr, sub.bridgeEnv = &out, &out, nil
	sub.frame.dieFile = ""
	code := sub.swarm(&out, nextConductCmd, arg)
	if w.snap != nil {
		w.snap.drop()
	}
	return code, out.String()
}

// nextConductCmd is the command a conductor start runs.
const nextConductCmd = "conduct"

// stepDeps is next_step's reads over the wire.
func (w *nextWire) stepDeps() next.StepDeps {
	r, h, st := w.ready(), w.holds(), w.stage()
	cd := w.conduct()
	return next.StepDeps{
		Board: w.c.frame.board, HerdrEnv: w.herdrEnv,
		Stories: func() []string { return w.files(nextStories) },
		Epics:   func() []string { return w.files(nextEpics) },
		FM:      w.fm,
		GetFM:   w.getFM,
		MainRed: func() (string, string) {
			s, err := w.mainRed()
			if err != nil || s.Red == nil {
				return "", ""
			}
			return s.Red.Sha, s.Red.Checks
		},
		NoAgent:           w.noAgent,
		Seen:              w.seen,
		Conductors:        w.running,
		ConductorReported: func(c string) bool { return w.c.store.IsFile(w.report(c)) },
		ConductorStop:     cd.ConductorStop,
		BetweenTurns:      w.between,
		BlockingLeads:     h.BlockingLeads,
		PlannableEpic:     r.PlannableEpic,
		UnblockedEpic:     r.UnblockedEpic,
		BuildableStory:    func(f string) bool { yes, err := r.BuildableStory(f); w.warn(err); return yes },
		OneOffStarted:     func(s string) bool { yes, err := r.OneOffStarted(s); w.warn(err); return yes },
		StageDue: func() next.StageOpen {
			open, err := st.StageDue()
			w.warn(err)
			return open
		},
		EpicBuilt:       func(e string) bool { yes, err := w.board.EpicBuilt(e); w.warn(err); return yes },
		EpicReportStale: w.board.EpicReportStale,
		EpicReported:    func(e string) bool { return w.c.store.IsFile(w.c.frame.project + nextReportStart + e + nextReportEnd) },
		HLDsDue:         w.hldsDue,
		HLDBlocked:      func(f string) string { why, err := st.HLDBlocked(f); w.warn(err); return why },
		HLDPROpen:       func(hld, kind string) bool { return boardstate.HLDPROpen(w.c.store, w.c.frame.project, hld, kind) },
		IsEscalated:     func(f string) bool { yes, err := boardstate.IsEscalated(w.reader, f); w.warn(err); return yes },
		ResetAt:         func(s string) string { at, _ := boardstate.ResetAt(w.c.store, w.c.frame.eventsLog, s); return at },
		ImpossibleBlock: func(f string) bool { yes, _ := boardstate.ImpossibleBlock(w.c.store, w.c.frame.project, f); return yes },
		Release:         w.release,
		WaitingOnUser: func() (string, error) {
			rows, err := w.wait().WaitingOnUser("", false)
			return strings.Join(rows, "\n"), err
		},
		ReviewStories: w.reviewStories,
	}
}

// noAgent is no_agent_lines' lines and whether it checked: the lines a caller handed in, else the
// step kind's.
func (w *nextWire) noAgent() ([]string, bool) {
	if w.given != nil {
		return *w.given, true
	}
	// With no agent list no_agent_lines cannot check, and returns at once: no bash start for it.
	if _, ok := w.agentList(); !ok {
		return nil, false
	}
	s, err := w.stepReads()
	if err != nil || s.NoAgentExit != 0 {
		return nil, false
	}
	return s.NoAgent, true
}

// seen is .swarm/lead/next-seen's lines, none when it is not there.
func (w *nextWire) seen() []string {
	data, err := w.base.ReadFile(w.c.frame.project + nextSeenFile)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

// hldsDue is hlds_due: `<plan|finish> <file>` for each HLD the hld-due form calls due, in board
// order. A file whose read fails says so on stderr and is not due, as the form gave it no line.
func (w *nextWire) hldsDue() ([]next.StepHLD, error) {
	var out []next.StepHLD
	for _, f := range w.files(nextHLD) {
		due, err := readerHLDFileDue(w.c, nil, f)
		w.warn(err)
		if due != "" {
			out = append(out, next.StepHLD{Due: due, File: f})
		}
	}
	return out, nil
}

// nextPatchBatchKey is the setting the release arm's patch rule reads: how many other fixes name a
// patch on their own.
const nextPatchBatchKey = "patch_batch"

// release is next_step's release arm (next.Release) over the release reads, with board_excludes'
// lines from the step kind and the patch gate's cache in bash's GH_CACHE, as release_reader hands it.
// The patch rule's batch is the patch_batch setting, which swarm.sh's load_config has checked is a
// whole number from 1; a value the binary cannot read is the default, 1.
func (w *nextWire) release() ([]string, string, error) {
	s, err := w.redReads()
	if err != nil {
		return nil, "", err
	}
	batch, err := strconv.Atoi(w.c.frame.setting(nextPatchBatchKey))
	if err != nil {
		batch = 1
	}
	st := next.Release(w.releaseDeps(s.Excludes), batch)
	return st.Lines, st.Held, nil
}

// releaseDeps is the release arm's release.Deps: the real git and gh, the snapshot's reads, the
// report's deadline when the run has one, else one wait its gh calls share (NonFixEnd), so `_step`'s
// origin read and patch gate end inside the lead's Stop hook's budget, and the run's one read of
// origin's tags.
func (w *nextWire) releaseDeps(excludes []string) release.Deps {
	end := time.Time{}
	if w.bounded {
		end, _ = releaseReadsDeadline(w.window.End)
	}
	return release.Deps{
		Repo: git.Repo{}, Host: gh.Host{}, Store: w.c.store, Clock: clock.Real,
		Reads: releaseReads{store: w.c.store, fm: w.reader, home: w.c.frame.home, project: w.c.frame.project,
			reposDir: w.c.frame.setting(reposDirKey), ghDir: &w.c.frame.ghCache},
		ProjectDir: w.c.frame.project, Board: w.c.frame.board, BoardRel: w.c.frame.boardRel,
		BoardInRepo: w.c.frame.boardInRepo, Excludes: excludes,
		NonFixWait: os.Getenv(nextNonFixWait), ReportEnd: end, ReportSeconds: strconv.Itoa(w.window.Seconds),
		NonFixEnd: new(time.Time), Tags: w.originTags(),
	}
}

// reportDeps is next_report's reads over the wire.
func (w *nextWire) reportDeps() next.ReportDeps {
	cd := w.conduct()
	return next.ReportDeps{
		HerdrEnv: w.herdrEnv,
		Step:     w.reportStep,
		Prompts:  w.prompts,
		Queued:   w.queued,
		Running:  w.running,
		ConductReady: func() ([]string, int) {
			lines, failed, err := cd.ConductReady(false, nil)
			w.warn(err)
			if failed {
				return lines, 1
			}
			return lines, 0
		},
		ConductReview: func() ([]string, int) {
			lines, failed, err := cd.ConductReview()
			w.warn(err)
			if failed {
				return lines, 1
			}
			return lines, 0
		},
		Holds:      w.holdLines,
		Unlisted:   w.unlisted,
		Skipped:    func() string { line, _ := w.window.Skipped(w.base); return line },
		Idle:       w.idleLines,
		Bottleneck: w.bottleneck,
		Store:      w.base, SeenFile: w.c.frame.project + nextSeenFile,
		Out: w.c.stdout,
	}
}

// reviewStories is the hold rules' ReviewStories over the snapshot, read once a run: ConductReady
// and ConductReview each ask for it.
func (w *nextWire) reviewStories() ([]string, error) {
	if !w.reviewRead {
		w.reviewRead = true
		w.review, w.reviewErr = w.holds().ReviewStories()
	}
	return w.review, w.reviewErr
}

// queued is next_queued: inside herdr, each working conductor's (running, with no report) queued_lines,
// each line ending in (<conductor>), read in one bash start as conductors_queued read them, then
// greenNoReview's lines. A queued read that fails is counted as a failed read, and one the deadline cut
// is named on the skipped line, so a cut never reads as no PR waiting.
func (w *nextWire) queued() []string {
	out := w.conductorsQueued()
	return append(out, w.greenNoReview(out)...)
}

// conductorsQueued is the working conductors' queued: lines, each ending in (<conductor>).
func (w *nextWire) conductorsQueued() []string {
	if !w.herdrEnv {
		return nil
	}
	var cs []string
	for _, c := range w.running() {
		if !w.c.store.IsFile(w.report(c)) {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return nil
	}
	got, err := nextArmsQueuedRead(w.reads, cs)
	if err != nil {
		w.readFailed(nextArmsQueuedKind, err)
		return nil
	}
	var out []string
	for i, lines := range got {
		for _, l := range lines {
			out = append(out, l+" ("+cs[i]+")")
		}
	}
	return out
}

// greenNoReview is, inside herdr, the green no-review: lines of the step's no-agent read (noagent's
// green case: a green PR whose head has waited queue_minutes with no review and no review agent), less
// those whose story and head a queued: line already names. They come from wait --lead's last heads
// pass, not a gh read of next's, so a queued read cut at the deadline, or no conductor running, hides
// no green PR that pass saw.
func (w *nextWire) greenNoReview(queued []string) []string {
	if !w.herdrEnv {
		return nil
	}
	lines, _ := w.noAgent()
	var out []string
	for _, l := range lines {
		slug, head, ok := noagent.GreenLine(l)
		if !ok || slices.ContainsFunc(queued, func(q string) bool {
			return strings.Contains(q, nextQueuedBranch+slug+" ") && strings.Contains(q, nextQueuedHead+head)
		}) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// The words of a queued: line that name its PR's branch and head.
const (
	nextQueuedBranch = " story/"
	nextQueuedHead   = " with no review on "
)

// holdLines is lead_hold_lines: the _hold --list entry's lines, run in-process. A read that failed is
// a warning on stderr, and no line.
func (w *nextWire) holdLines() []string {
	var out bytes.Buffer
	sub := *w.c
	sub.stdout, sub.stderr, sub.args = &out, io.Discard, []string{holdList}
	sub.frame.dieFile = ""
	if code := holdCmd(&sub); code != 0 {
		w.warnNow("warning: the lead's holds could not be read (exit " + strconv.Itoa(code) + "), so no lead-hold: line is shown")
		return nil
	}
	return nextLines(out.String())
}

// warnNow writes a warning on stderr at once.
func (w *nextWire) warnNow(line string) {
	_, _ = fmt.Fprintln(w.c.stderr, line) // stderr that fails to take a warning cannot change next's lines
}

// nextLines is text's lines, as $( ) and a read loop take them: none for "".
func nextLines(text string) []string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// idleLines is idle_lines <step>: the idle rules' lines, the check's warning and read errors on stderr.
func (w *nextWire) idleLines(step string) []string {
	lines, warning, err := w.idle().IdleLines(step)
	w.warn(err)
	if warning != nil {
		w.warnNow(warning.Error())
	}
	return lines
}

// bottleneck is lead_bottleneck <step> <idle> <agents>: the check's line, run in-process with own_panes'
// ids; one that fails warns on stderr.
func (w *nextWire) bottleneck(step string, idle []string) []string {
	caller := ""
	if os.Getenv(nextEnvAgent) == "" && os.Getenv(nextEnvGhCaller) == "" {
		caller = os.Getenv(nextEnvPane)
	}
	own := map[string]bool{}
	for _, p := range w.ownPanes() {
		own[p] = true
	}
	listing, _ := w.agentList()
	line, err := w.c.leadBottleneckLine(leadBottleneckIn{step: step, idle: strings.Join(idle, "\n"), agents: listing,
		projects: w.c.frame.claudeProjects, caller: caller, own: own})
	if err != nil {
		w.warnNow("warning: the lead-bottleneck check failed (exit " + strconv.Itoa(exitLeadBottleneck) + ")")
		return nil
	}
	return nextLines(line)
}

// unlisted is unlisted_prs: Unlisted over the project's origin, under the report's deadline, through
// the report cache when it is on.
func (w *nextWire) unlisted() []string {
	res, err := git.Repo{}.Run(iface.GitCall{Dir: w.c.frame.project, Args: []string{"remote", "get-url", "origin"}, Bound: nextGitBound})
	if err != nil || res.Code != 0 {
		return nil
	}
	origin := strings.TrimRight(res.Stdout, "\n")
	d := next.UnlistedDeps{Origin: origin, Host: gh.Host{Group: true}, Window: w.window, Now: clock.Real, Prs: w.allPrs}
	if dir, age, on := w.reportCache(); on {
		d.Host = nextCachedHost{c: w.c, dir: dir, age: age}
		d.Kept = func(args []string) ([]byte, bool) { return w.kept(dir, age, args) }
	}
	return next.Unlisted(d)
}

// nextGitBound bounds the origin read, a local git call.
const nextGitBound = 10 * time.Second

// allPrs is the prs: value of every story and epic, as fm gives it.
func (w *nextWire) allPrs() []string {
	var out []string
	for _, f := range append(w.files(nextStories), w.files(nextEpics)...) {
		v, _ := w.fm(f, "prs")
		out = append(out, v)
	}
	return out
}

// The report cache: REPORT_CACHE_SECONDS from SWARM_REPORT_CACHE_SECONDS, 90 unless it is a whole
// number, 0 turning it off, and its folder under the project.
const (
	nextCacheEnv     = "SWARM_REPORT_CACHE_SECONDS"
	nextCacheDefault = "90"
	nextCacheOff     = "0"
	nextCacheDir     = "/.swarm/report-cache"
	nextGhProgram    = "gh"
)

// reportCache is the report cache's folder and max age, and whether it is on, as report_cache_on sets
// REPORT_CACHE_RUN.
func (w *nextWire) reportCache() (dir, age string, on bool) {
	age = os.Getenv(nextCacheEnv)
	if age == "" || !releaseReadsDigits(age) {
		age = nextCacheDefault
	}
	if n, err := strconv.Atoi(age); err != nil || n <= 0 {
		return "", nextCacheOff, false
	}
	return w.c.frame.project + nextCacheDir, age, true
}

// kept is kept_read gh <args>: the report cache's answer to the read, when it keeps one young enough;
// it never starts gh, nor waits on another reader's lock.
func (w *nextWire) kept(dir, age string, args []string) ([]byte, bool) {
	var out bytes.Buffer
	sub := *w.c
	sub.stdout, sub.stderr = &out, io.Discard
	sub.args = append([]string{dir, age, pollSeparator, nextGhProgram}, args...)
	if reportKept(&sub) != 0 {
		return nil, false
	}
	return out.Bytes(), true
}

// nextCachedHost is gh through the report cache, as REPORT_CACHE_RUN's _report-read runs a read: in a
// detached copy of the binary, where a run that exits 0 is kept for the next report.
type nextCachedHost struct {
	c        *call
	dir, age string
}

// Run runs gh <args> through the cache and gives what it printed and its exit. Once ctx ends first,
// the run is cut short here, and the copy reads on until the read ends or the cache's max age passes,
// keeping an answer that exits 0, so the next report finds it.
func (h nextCachedHost) Run(ctx context.Context, args ...string) iface.GhResult {
	var out bytes.Buffer
	code := reportReadStart(ctx, h.c, append([]string{h.dir, h.age, pollSeparator, nextGhProgram}, args...), &out, nil)
	if ctx.Err() != nil {
		// The copy may still write to out, so it is not read.
		return iface.GhResult{CutShort: true}
	}
	return iface.GhResult{Exit: code, Stdout: out.Bytes()}
}

// nextStepWork is next_step alone, as _step prints it: the step and its why (and any lines after them),
// with no deadline, no report lines and no write, and exit 0. A step that fails prints the lines worked
// out before it and exits 1 with one line, as errexit stopped next_step.
func nextStepWork(c *call) int {
	w, err := newNextWire(c, nextMode{snap: true})
	if err != nil {
		return c.die(1, "_step: "+err.Error())
	}
	defer w.close(false)
	res, err := w.stepRun()
	w.flush()
	if len(res.Lines) > 0 {
		if _, werr := io.WriteString(c.stdout, strings.Join(res.Lines, "\n")+"\n"); werr != nil {
			return c.die(1, "_step: cannot write the step: "+werr.Error())
		}
	}
	if err != nil {
		return c.die(1, "_step: the step could not be worked out: "+err.Error())
	}
	return 0
}
