package main

// The upgrade entry, `upgrade [<epic>|backlog] [--foreground]`: bin/lib/lifecycle.sh's upgrade_agents,
// its rules in internal/upgraderun, internal/upgrade, internal/upgradehand, internal/upgradeclosed,
// internal/upgradeone and internal/upgradestate, each Deps filled here in process. Every step the bash
// ran as a binary entry of its own (the closed check, the round's table, the turn's end, the session a
// /clear moved to, the resume start, the pid lock, what changed and the scar review) is a package or a
// func of this binary called here. Two run as processes of their own: the guard of each process group
// (upgrade_guard.go), as a KILL to this one must not end it too, and the fresh start's swarm.sh restart,
// in the rounds' guard's group, as bash ran it. bin/ported/upgrade marks it, and bin/swarm.sh's
// dispatch execs it (EXEC_PORTED), so its parent is the swarm.sh whose pid the lock writes.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conduct"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/startenv"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgradeclosed"
	"github.com/redscaresu/swarm-dev/internal/upgradeflags"
	"github.com/redscaresu/swarm-dev/internal/upgradefresh"
	"github.com/redscaresu/swarm-dev/internal/upgradehand"
	"github.com/redscaresu/swarm-dev/internal/upgradeone"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
	"github.com/redscaresu/swarm-dev/internal/upgraderun"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

const (
	// upgradeWireEntry is the entry's name, the command's word.
	upgradeWireEntry = "upgrade"
	// upgradeWirePid is UPGRADE_PID under the project.
	upgradeWirePid = ".swarm/upgrade.pid"
	// upgradeWirePlugin is the plugin's manifest under its root, which names the version moved to.
	upgradeWirePlugin = "/.claude-plugin/plugin.json"
	// upgradeWireHerdrEnv and upgradeWireLeadPane are herdr's variables: inside a pane, and which.
	upgradeWireHerdrEnv = "HERDR_ENV"
	upgradeWireLeadPane = "HERDR_PANE_ID"
	upgradeWireTmp      = "TMPDIR"
	upgradeWirePath     = "PATH"
	// upgradeWirePaneField is the key of an agent's pane in herdr's agent list (agent_field's pane_id).
	upgradeWirePaneField = "pane_id"
	// upgradeWireExecBits are the mode bits of which bash's [[ -x ]] needs one.
	upgradeWireExecBits = 0o111
	// upgradeWirePoll is how often a group's end reads whether it is empty: upgrade_end_group's tenth.
	upgradeWirePoll = 100 * time.Millisecond
	// upgradeWireWaitSlack is how long past its own --timeout herdr's agent wait may run before it is
	// killed: bash gave it no bound.
	upgradeWireWaitSlack = 10 * time.Second
	// upgradeWirePs is upgrade_pane_merging's ps columns, every process's pid and parent.
	upgradeWirePs = "pid=,ppid="
	// upgradeWireTempName starts each temp file a note is sent from, as upgrade_say's mktemp named it.
	upgradeWireTempName = "swarm-upgrade"
	// upgradeWireTmpDefault is the temp folder when TMPDIR is empty.
	upgradeWireTmpDefault = "/tmp"
	// upgradeWireAgentEnvKey is the agent_env setting, whose names each restarted agent gets again.
	upgradeWireAgentEnvKey = "agent_env"
	upgradeWireNote        = "note"
	upgradeWireKey         = "ctrl+c"
	upgradeWireNotesFlag   = "--notes"
	upgradeWireNotesStdin  = "-"
	upgradeWireUpgradeFlag = "--upgrade"
)

func init() {
	register(upgradeWireEntry, entry{needsFrame: true, run: upgradeEntry})
}

// upgradeEntry is the upgrade entry: require_herdr's die, then upgraderun's Run over the frame, every
// Deps filled in process (upgradeWire). Its exit is Run's: 0, 1 for an agent left, 143 on a stop, and 1
// with the die line for a die.
func upgradeEntry(c *call) int {
	if c.frame.env[upgradeWireHerdrEnv] != "1" {
		return c.die(1, tellNoHerdr)
	}
	env := upgradeEnvRead(c.frame.env)
	w, err := newUpgradeWire(c, env)
	if err != nil {
		return c.die(1, "upgrade: "+err.Error())
	}
	in := upgraderun.Input{Args: c.args, Worker: env.worker, Board: c.frame.board, Project: c.frame.project,
		Tmp: c.frame.env[upgradeWireTmp], WaitMs: env.waitMs, StopMs: env.stopMs}
	stops := make(chan struct{}, upgradeSignalsQueue)
	// Only a foreground run catches TERM, INT and HUP, as only it set bash's traps: the detach that starts
	// the worker ends on one at once, as bash's did. Bad arguments die in Run.
	if _, foreground, err := upgraderun.Args(w.deps(nil), in); err == nil && foreground {
		sigs, stop := upgradeSignals()
		defer stop()
		go func() {
			for range sigs {
				stops <- struct{}{}
			}
		}()
	}
	rc, err := upgraderun.Run(w.deps(stops), in)
	if err != nil {
		return c.die(rc, err.Error())
	}
	return rc
}

// upgradeWire is one run's wiring: the frame's folders and bound, the pid lock, and, once the plan is
// known (ready), the run's record, list, handovers and rounds with what they call. The herdr runner the
// calls go through is the rounds', then the unwind's: each has its stop context, the process group its
// guard leads, and UPGRADE_KILL_SECONDS of grace.
type upgradeWire struct {
	c                                   *call
	env                                 upgradeEnv
	stateDir, resume, versions, backlog string
	binary                              string // the running swarm binary, which each agent's resume command starts
	bound                               time.Duration
	lock                                pidlock.Deps
	lists                               agentenv.Lists

	once     sync.Once
	plan     upgraderun.Plan
	rec      *upgrade.Record
	list     *upgrade.List
	hand     *upgradehand.AskHandovers
	round    *upgrade.Round
	ask      upgradehand.AskDeps
	holds    upgradehand.Deps
	skip     *upgradeclosed.Skip
	one      upgradeone.Deps
	reopened []string

	mu     sync.Mutex
	runner herdr.Runner
	guards [2]int // by upgraderun.Group: the pid of each group's guard, its group's id; 0 for none
	// workDone and unwindDone close once the rounds, and the unwind, have returned: a stop's later steps
	// wait on them, so no two goroutines touch the record at once.
	workDone, unwindDone chan struct{}
}

// newUpgradeWire reads the frame's folders and the lists, and makes the lock's Deps: its pid the
// entry's parent, the dispatching swarm.sh, whose command line holds swarm.sh upgrade.
func newUpgradeWire(c *call, env upgradeEnv) (*upgradeWire, error) {
	w := &upgradeWire{c: c, env: env, bound: time.Duration(env.readMs) * time.Millisecond,
		backlog:  conductor.Name(c.frame.project, upgraderound.BacklogEpic),
		workDone: make(chan struct{}), unwindDone: make(chan struct{})}
	var err error
	if w.stateDir, err = c.frame.stateDir(); err != nil {
		return nil, err
	}
	if w.resume, err = c.frame.resumeDir(); err != nil {
		return nil, err
	}
	if w.versions, err = c.frame.versionsDir(); err != nil {
		return nil, err
	}
	if w.binary, err = os.Executable(); err != nil {
		return nil, err
	}
	if w.lists, err = agentenv.Load(); err != nil {
		return nil, err
	}
	mover, ok := c.store.(iface.Mover)
	if !ok {
		return nil, errors.New("the store cannot move a file only where nothing is (iface.Mover)")
	}
	w.lock = pidLockReads(c)
	w.lock.MoveNew, w.lock.Sleep, w.lock.Stderr, w.lock.Pid = mover.MoveNew, clock.Sleep, c.stderr, os.Getppid()
	return w, nil
}

// deps is upgraderun's Deps over the wire, stops its TERM, INT and HUP.
func (w *upgradeWire) deps(stops <-chan struct{}) upgraderun.Deps {
	c := w.c
	return upgraderun.Deps{
		Lock: w.lock, PidFile: filepath.Join(c.frame.project, upgradeWirePid), Out: c.stdout,
		HerdrVersion: func() error { return startcheck.RequireHerdrVersion(herdr.Runner{}) },
		Version:      w.pluginVersion,
		Detach:       w.detach,
		Want:         func(epic string) string { return upgradeStatusWant(c, epic) },
		Work:         w.work,
		Leftovers: func(p upgraderun.Plan, phrase string) {
			w.ready(p)
			<-w.workDone
			w.round.Leftovers(phrase)
		},
		Unwind: w.unwind,
		Untold: func(p upgraderun.Plan, phrase string) {
			w.ready(p)
			<-w.unwindDone
			w.holds.CarryOnLate(phrase)
		},
		Summary: func(p upgraderun.Plan) string { w.ready(p); return w.rec.SummaryText() },
		Tally: func(p upgraderun.Plan, label string, rc int) string {
			w.ready(p)
			w.listMark()
			w.rec.Tally(label, rc) // the record writes it to stdout, where the run's lines go
			return ""
		},
		Rc:       func(p upgraderun.Plan) int { w.ready(p); w.listMark(); return w.rec.Rc() },
		EndGroup: w.endGroup,
		Now:      clock.Real, After: upgradeWireAfter, Stops: stops,
	}
}

// pluginVersion is plugin_version over <home>/.claude-plugin/plugin.json.
func (w *upgradeWire) pluginVersion() (string, error) {
	file := w.c.frame.home + upgradeWirePlugin
	data, err := w.c.store.ReadFile(file)
	if err != nil {
		return "", errors.New("upgrade: cannot read " + file + ": " + err.Error())
	}
	v, ok := plugin.Version(data)
	if !ok {
		return "", errors.New("upgrade: " + file + " names no version")
	}
	return v, nil
}

// detach is upgrade_detach: the worker started detached (startUpgradeWorker), its log read through the
// store, and its exit as bridgeStart kept it.
func (w *upgradeWire) detach(log, epic string) (int, error) {
	st := w.c.store
	return upgraderun.Detach(upgraderun.DetachDeps{
		Lock: w.lock, PidFile: filepath.Join(w.c.frame.project, upgradeWirePid), Out: w.c.stdout,
		Root: w.c.frame.project, Start: w.c.startUpgradeWorker,
		Size: func(log string) int64 {
			if fi, err := st.Stat(log); err == nil && fi.Mode().IsRegular() {
				return fi.Size()
			}
			return 0
		},
		Tail: func(log string, from int64) []byte {
			b, err := st.ReadFile(log)
			if err != nil || int64(len(b)) < from {
				return nil
			}
			return b[from:]
		},
		Exited: bridgeExited,
		Sleep:  clock.Sleep,
	}, log, epic)
}

// upgradeWireAfter is time.After on a context's deadline, which runs on the real clock.
func upgradeWireAfter(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ctx, cancel := context.WithTimeout(context.Background(), d)
	go func() {
		<-ctx.Done()
		cancel()
		ch <- clock.Real()
	}()
	return ch
}

// work is upgrade_work in its group: the rounds' guard first, then the runner over ctx, the run's halt,
// with the guard's group and UPGRADE_KILL_SECONDS of grace; then the rounds. Rounds that ran to their
// end TERM their guard, which then kills nothing. A die (the board's stories unread, or a round's
// scale) is said on stderr and ends the rounds with 1, as bash's die in upgrade_work's subshell. A stop
// cuts them at their next call (live), and they end with 1 too, as a killed group's rounds did.
func (w *upgradeWire) work(ctx context.Context, p upgraderun.Plan) (rounds upgraderun.Rounds) {
	w.ready(p)
	defer close(w.workDone)
	defer upgradeWireRecover()
	rounds.Rc = 1
	guard, err := w.group(upgraderun.GroupRounds, ctx)
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: upgrade: "+err.Error())
		return rounds
	}
	w.one = w.oneDeps(p)
	round, err := upgrade.RoundMs()
	if err == nil {
		w.round.RoundMs = round
		err = w.round.Work(p.End)
	}
	_ = herdr.Runner{}.Signal(guard, iface.ProcTerm)
	if err != nil {
		if ctx.Err() == nil {
			_, _ = fmt.Fprintln(w.c.stderr, "swarm: "+err.Error())
		}
		return upgraderun.Rounds{Rc: 1}
	}
	return upgraderun.Rounds{Limit: w.rec.Marked(upgrade.RecordMarkLimit, "")}
}

// unwind is upgrade_unwind in a group of its own: a new guard, and the runner over ctx, the unwind's
// bound, which a second stop cuts; then the agents of herdr's list now left, and each asked conductor
// told to carry on. One that ran to its end TERMs its guard; a second stop cuts it at its next call
// (live), as the KILL of its group ended bash's.
func (w *upgradeWire) unwind(ctx context.Context, p upgraderun.Plan, phrase string) {
	w.ready(p)
	defer close(w.unwindDone)
	defer upgradeWireRecover()
	guard, err := w.group(upgraderun.GroupUnwind, ctx)
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: upgrade: "+err.Error())
	}
	w.round.LeftoversNow(phrase)
	w.holds.CarryOn(phrase)
	if guard > 0 {
		_ = herdr.Runner{}.Signal(guard, iface.ProcTerm)
	}
}

// group starts g's guard and points the runner at it and at ctx, and gives the guard's pid. With no
// guard the runner still ends each call on ctx, with no group to join.
func (w *upgradeWire) group(g upgraderun.Group, ctx context.Context) (int, error) {
	guard, err := w.c.upgradeGuardStart()
	if err != nil {
		guard = 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.guards[g] = guard
	w.runner = herdr.Runner{Ctx: ctx, Pgid: guard, Grace: upgraderun.KillSeconds * time.Second}
	return guard, err
}

// endGroup is upgrade_end_group over g's guard's group: TERM, then KILL what is left after
// UPGRADE_KILL_SECONDS.
func (w *upgradeWire) endGroup(g upgraderun.Group) {
	w.mu.Lock()
	guard := w.guards[g]
	w.mu.Unlock()
	if guard > 0 {
		signalsEndGroup(guard, upgraderun.KillSeconds*time.Second, upgradeWirePoll)
	}
}

// h is the runner the calls go through now, once live has checked the stop.
func (w *upgradeWire) h() herdr.Runner {
	w.live()
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.runner
}

// upgradeWireCut is what live panics with once the runner's stop context has ended.
type upgradeWireCut struct{}

// live ends the goroutine it runs in, the rounds' or the unwind's, once their stop context has ended:
// it panics with upgradeWireCut, which work and unwind recover. bash's stop KILLed the group of the
// rounds, and of the unwind, wherever they were, so they recorded nothing more: here each call out (a
// herdr, claude, gh or prompt call, a nap, a restart's end) checks it before and after, and the
// goroutine records nothing past the first call the stop cut. Only those two goroutines make such calls.
func (w *upgradeWire) live() {
	w.mu.Lock()
	ctx := w.runner.Ctx
	w.mu.Unlock()
	if ctx != nil && ctx.Err() != nil {
		panic(upgradeWireCut{})
	}
}

// upgradeWireRecover, deferred, ends a goroutine live cut as a return, and passes any other panic on.
func upgradeWireRecover() {
	if r := recover(); r != nil {
		if _, ok := r.(upgradeWireCut); !ok {
			panic(r)
		}
	}
}

// ctx is the runner's stop context, which the naps, prompts and gh reads end on too.
func (w *upgradeWire) ctx() context.Context {
	w.mu.Lock()
	ctx := w.runner.Ctx
	w.mu.Unlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

// nap is clock.Nap cut short by the stop context: its error is the stop's, or the scale's.
func (w *upgradeWire) nap(seconds float64) error {
	w.live()
	defer w.live()
	d, err := clock.Scaled(seconds)
	if err != nil {
		return err
	}
	stop := w.ctx()
	ctx, cancel := context.WithTimeout(stop, d)
	defer cancel()
	<-ctx.Done()
	return stop.Err()
}

// listMark is the record's list mark (bash's list file), made once the run's list was read.
func (w *upgradeWire) listMark() {
	if w.list.Read {
		w.rec.Mark(upgrade.RecordMarkList, "")
	}
}

// ready makes the run's record, list, handovers, rounds and what they call, once, for plan p.
func (w *upgradeWire) ready(p upgraderun.Plan) {
	w.once.Do(func() {
		c := w.c
		w.plan = p
		w.rec = upgrade.NewRecord(upgrade.RecordDeps{Project: c.frame.project, New: p.Version, Out: c.stdout, Version: w.version})
		w.hand = upgradehand.NewAskHandovers(c.store, w.rec)
		w.list = &upgrade.List{ListDeps: w.listDeps()}
		w.round = &upgrade.Round{}
		w.skip = w.skipDeps(p)
		w.ask = w.askDeps()
		w.holds = w.holdDeps(p)
		w.round.RoundDeps = w.roundDeps(p)
	})
}

// listDeps is the list's Deps: its reads through the store and the runner, the closed check (skip),
// and what changed (whatsNew, scarReview).
func (w *upgradeWire) listDeps() upgrade.ListDeps {
	c := w.c
	return upgrade.ListDeps{
		Record: w.rec, Out: c.stdout, Err: c.stderr,
		Agents: func() string { return upgradeStatusRead(c, c.frame.agentsLog) },
		ReadHerdr: func() ([]byte, error) {
			out, err := w.readHerdr(w.bound)
			if errors.Is(err, upgradestate.ErrCut) {
				return nil, upgrade.ErrListCut
			}
			return out, err
		},
		ReadMs:   w.env.readMs,
		OwnPanes: func() []string { return agentnames.OwnPanes(c.store, w.stateDir) },
		LeadPane: c.frame.env[upgradeWireLeadPane],
		Version:  w.version,
		Stories: func() ([]upgraderound.Row, error) {
			stories, err := upgradeRoundRead(c)
			return upgraderound.Rows(stories), err
		},
		Gone:         w.gone,
		ConductEpic:  func(name string) string { return conductor.Epic(c.store, c.frame.project, c.frame.board, name) },
		BuilderRoles: strings.Fields(c.frame.builderRoles),
		SkipClosed:   func(want string, herdr []byte, list []upgrade.ListLine) { w.skip.SkipClosed(want, herdr, list) },
		Reopen:       func(list []upgrade.ListLine) { w.reopened = w.skip.Reopen(list) },
		Unpause:      w.unpause,
		WhatsNew:     w.whatsNew,
		ScarReview:   w.scarReview,
	}
}

// version is agent_version.
func (w *upgradeWire) version(name string) string {
	return upgrade.Version(w.c.store, w.versions, name)
}

// gone is upgrade_skip_gone's read: the agents of list whose story or epic left the board.
func (w *upgradeWire) gone(list []upgrade.ListLine, rows []upgraderound.Row) ([]string, error) {
	board, err := upgradeRoundBoardOf(w.c, w.backlog)
	if err != nil {
		return nil, err
	}
	board.Rows = rows
	var out []string
	for _, a := range list {
		if a.Name != "" && board.Gone(upgraderound.Agent{Name: a.Name, Role: a.Role}) {
			out = append(out, a.Name)
		}
	}
	return out, nil
}

// whatsNew is what changed from old to version for this plugin's repo (whats_new.go's whatsNewCmd, in
// process), its last
// line end cut; "" when the repo is unknown.
func (w *upgradeWire) whatsNew(old, version string) string {
	w.live()
	defer w.live()
	data, err := w.c.store.ReadFile(w.c.frame.home + upgradeWirePlugin)
	if err != nil {
		return ""
	}
	repo, ok := plugin.Repo(data)
	if !ok {
		return ""
	}
	var out bytes.Buffer
	_ = whatsNewCmd(w.sub(nil, &out, w.c.stderr, repo, old, version), upgradeWireHost{w}, whatsNewBudget)
	return strings.TrimRight(out.String(), "\n")
}

// scarReview is scar_review.go's scarReviewCmd with --notes - --upgrade over block, in process: its
// report, "" for none.
func (w *upgradeWire) scarReview(block string) string {
	w.live()
	defer w.live()
	var out bytes.Buffer
	sub := w.sub(strings.NewReader(block), &out, w.c.stderr, upgradeWireNotesFlag, upgradeWireNotesStdin, upgradeWireUpgradeFlag)
	_ = scarReviewCmd(sub, scarReviewDeps{host: upgradeWireHost{w}, repo: git.Repo{}, getenv: os.Getenv, now: clock.Real})
	return out.String()
}

// upgradeWireHost is gh, each run cut short once the run's stop context ends too.
type upgradeWireHost struct{ w *upgradeWire }

// Run runs gh under ctx and the stop context both.
func (h upgradeWireHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(h.w.ctx(), cancel)
	defer stop()
	return gh.Host{}.Run(ctx, args...)
}

// sub is the call for an entry the bash ran nested: its arguments and streams, no die or fields file,
// and the stop context. The worker's variable, read once, reaches no run its bridge starts, as bash's
// unset kept it from them; the detached start (detach) is the one call that sets it.
func (w *upgradeWire) sub(stdin io.Reader, stdout, stderr io.Writer, args ...string) *call {
	s := *w.c
	s.args, s.stdin, s.stdout, s.stderr = args, stdin, stdout, stderr
	s.bridgeUnset = append(slices.Clone(s.bridgeUnset), upgradeEnvWorker)
	s.frame.dieFile, s.frame.fieldsFile = "", ""
	s.ctx = w.ctx()
	return &s
}

// skipDeps is the closed check's: its folder the run's, its reads the runner's.
func (w *upgradeWire) skipDeps(p upgraderun.Plan) *upgradeclosed.Skip {
	c := w.c
	return &upgradeclosed.Skip{
		Input: upgradeclosed.Input{AgentsLog: c.frame.agentsLog, ResumeDir: w.resume, StateDir: w.stateDir,
			LeadPane: c.frame.env[upgradeWireLeadPane], Backlog: w.backlog},
		Store: c.store, Record: w.rec, Out: c.stdout, Dir: p.Dir, Bound: w.bound,
		ReadClaude: w.readClaude,
		Sid:        func(name, pane string) string { return w.stateDeps().Sid(name, pane) },
		Epic:       w.list.Epic,
	}
}

// stateDeps is upgrade_state's, over the round's copy of herdr's list.
func (w *upgradeWire) stateDeps() upgradestate.Deps {
	c := w.c
	return upgradestate.Deps{Store: c.store, AgentsLog: c.frame.agentsLog, ResumeDir: w.resume, Projects: c.frame.claudeProjects,
		Bound: w.bound, Herdr: w.list.Herdr, ReadHerdr: w.readHerdr, ReadClaude: w.readClaude, Stderr: c.stderr,
		ReadPane: func(pane string, bound time.Duration) (string, error) {
			defer w.live()
			text, cut, err := w.h().ReadPane(pane, bound)
			if cut {
				return "", upgradestate.ErrCut
			}
			return text, err
		}}
}

// state is upgrade_state.
func (w *upgradeWire) state(name, pane string) string { return w.stateDeps().State(name, pane) }

// readHerdr is herdr agent list within bound, ErrCut when bound ran out first.
// Its runner is the rounds' one, but in a process group of its own, which the bound or a stop KILLs
// whole, as bash's within ran each read: so a cut read leaves nothing it started running. Like within's,
// that group is no guard's.
func (w *upgradeWire) readHerdr(bound time.Duration) ([]byte, error) {
	defer w.live()
	began := clock.Real()
	r := w.h()
	r.Pgid, r.Group = 0, true
	out, err := r.Agents(bound)
	if err != nil && w.ctx().Err() == nil && clock.Real().Sub(began) >= bound {
		return nil, upgradestate.ErrCut
	}
	return out, err
}

// readClaude is claude agents --json within bound, ErrCut when bound ran out first.
func (w *upgradeWire) readClaude(bound time.Duration) ([]byte, error) {
	w.live()
	defer w.live()
	ctx, cancel := context.WithTimeout(w.ctx(), bound)
	defer cancel()
	out, err := w.h().ClaudeAgents(ctx)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, upgradestate.ErrCut
	}
	return out, err
}

// unpause removes a conductor's pause marker.
func (w *upgradeWire) unpause(name string) { _ = w.c.store.Remove(w.ask.Paused(name)) }

// askDeps is the handover asks': the prompt and the note in process, the env: checks storyEnvNames'.
func (w *upgradeWire) askDeps() upgradehand.AskDeps {
	c := w.c
	return upgradehand.AskDeps{
		Store: c.store, Hand: w.hand, Project: c.frame.project, Board: c.frame.board,
		BuilderRoles: strings.Fields(c.frame.builderRoles),
		Day:          func() string { return clock.Real().Format(time.DateOnly) },
		State:        w.state,
		Unanswered:   func(name, state string) bool { return w.round.Unanswered(name, state) },
		Prompt:       w.prompt,
		Note:         w.note,
		Left:         w.rec.Left,
		Closed:       func(name, pane string) { w.skip.Closed(name, pane) },
		Summary:      w.rec.Summary,
		EpicEnv: func(epic string) (string, error) {
			r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
			return conduct.EpicEnv(r, strings.Fields(c.frame.agentKinds), epic, w.storyEnv)
		},
		StoryEnv: w.storyEnv,
		Story:    w.story,
	}
}

// storyEnv is story_env over story.
func (w *upgradeWire) storyEnv(story string) (string, error) {
	return storyEnvNames(w.c, w.lists, story, os.Environ())
}

// story is the slug of the round's first story whose builder is name, "" for none.
func (w *upgradeWire) story(name string) string {
	for _, r := range w.list.Rows {
		if r.Builder == name {
			return r.Slug
		}
	}
	return ""
}

// prompt is deliver_prompt of text to pane (restart.go's restartPrompt), its lines on stderr. Its herdr
// is the runner's, so a prompt joins the guard's group and ends on the stop context, as each call of
// bash's rounds did.
func (w *upgradeWire) prompt(name, pane, text string) error {
	w.live()
	defer w.live()
	return restartPrompt(w.sub(nil, w.c.stderr, w.c.stderr), w.h(), w.nap, name, text, pane)
}

// note is tell_agent <name> note, in process (the _tell path), from a temp file that holds text and a
// line end; its output is dropped, and no tell event is logged, as bash's tell_agent logged none.
func (w *upgradeWire) note(name, text string) error {
	w.live()
	defer w.live()
	st, ok := w.c.store.(iface.StampStore)
	if !ok {
		return errors.New("the store cannot make a temp file (iface.StampStore)")
	}
	tmp := w.c.frame.env[upgradeWireTmp]
	if tmp == "" {
		tmp = upgradeWireTmpDefault
	}
	file, err := st.CreateTemp(filepath.Join(tmp, upgradeWireTempName), []byte(text+"\n"))
	if err != nil {
		return err
	}
	defer func() { _ = w.c.store.Remove(file) }()
	// Its herdr reads are the runner's, in the guard's group and ended by the stop context, and bound as
	// --herdr-wait bounds them, so a stop's wait for the unwind is never held by a note.
	tw := &tellWire{c: w.sub(nil, io.Discard, w.c.stderr), runner: w.h(), wait: w.bound}
	if rc := tw.run([]string{name, upgradeWireNote, file}); rc != 0 {
		return errors.New(name + ": the note was not sent (exit " + strconv.Itoa(rc) + ")")
	}
	return nil
}

// holdDeps is the holds' and conductor moves'.
func (w *upgradeWire) holdDeps(p upgraderun.Plan) upgradehand.Deps {
	c := w.c
	return upgradehand.Deps{
		Store: c.store, Project: c.frame.project, Board: c.frame.board, New: p.Version, Record: w.rec, List: w.list,
		Hand: upgradeWireHand{w.hand}, State: w.state, Say: w.ask.Say, Restart: w.restart,
		Flags: func(pane string) bool {
			_, _, out := w.one.ProcessFlags(pane)
			return out == upgradeflags.Found
		},
		Pane:    w.pane,
		Unpause: w.unpause,
		PaneInfo: func(pane string) ([]byte, error) {
			defer w.live()
			call := w.h().ProcessInfo(pane, w.bound)
			return []byte(call.Stdout), call.Err
		},
		Procs: func() (string, error) {
			defer w.live()
			return w.h().Processes(upgradeWirePs, w.bound)
		},
	}
}

// pane is agent_field <name> pane_id over herdr's list read now.
func (w *upgradeWire) pane(name string) string {
	defer w.live()
	list, err := w.h().Agents(w.bound)
	if err != nil {
		return ""
	}
	p, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.stateDir), agentnames.Query{Name: name, Field: upgradeWirePaneField})
	return p
}

// upgradeWireHand is the asks' handovers in the form the holds take.
type upgradeWireHand struct{ h *upgradehand.AskHandovers }

func (x upgradeWireHand) Asked() []string        { return x.h.Names() }
func (x upgradeWireHand) Ready(name string) bool { return x.h.Ready(name) }
func (x upgradeWireHand) Kept(name string) string {
	return x.h.Kept(name)
}

// restart is upgrade_restart: 0 moved, or skipped as closed once its session went; 1 left, with why; 2
// busy by endMs.
func (w *upgradeWire) restart(name, pane, role, version string, endMs int64, then string) int {
	for _, m := range []string{upgrade.RecordMarkBusy, upgrade.RecordMarkClosing, upgrade.RecordMarkFresh, upgrade.RecordMarkFreshRun} {
		w.rec.Unmark(m, name)
	}
	res, why := w.one.Restart(upgradeone.Agent{Name: name, Pane: pane, Role: role}, version, time.UnixMilli(endMs), then)
	w.live() // a restart the stop cut records nothing: the stop leaves the agent, with its hint
	switch res {
	case upgradeone.Moved:
		return 0
	case upgradeone.Busy:
		return 2
	case upgradeone.Closing:
		w.skip.Closed(name, pane)
		return 0
	}
	w.rec.Left(name, why)
	return 1
}

// roundDeps is the rounds'.
func (w *upgradeWire) roundDeps(p upgraderun.Plan) upgrade.RoundDeps {
	c := w.c
	return upgrade.RoundDeps{
		Record: w.rec, List: w.list, Hand: w.hand, Out: c.stdout, Err: c.stderr, Want: p.Want, GraceMs: w.env.graceMs,
		Now:      func() int64 { return clock.Real().UnixMilli() },
		Nap:      w.nap,
		Reopened: func() bool { return len(w.reopened) > 0 },
		Ask:      func(name, pane, epic, version string) bool { return w.ask.Ask(name, pane, epic, version) },
		Hold:     w.holds.Hold, HeldWhy: w.holds.HeldWhy,
		State:   w.state,
		Merging: w.holds.Merging, PaneMerging: w.holds.PaneMerging, MergeWhy: upgradehand.MergeWhy,
		Restart: func(a upgrade.ListLine, version string, endMs int64) bool {
			return w.restart(a.Name, a.Pane, a.Role, version, endMs, "") == 2
		},
		Conductor:     w.holds.Conductor,
		Closed:        func(name, pane string) { w.skip.Closed(name, pane) },
		ConductorGone: func(name, pane string) { w.ask.ConductorGone(name, pane) },
		Say:           func(name, pane, text string) bool { return w.ask.Say(name, pane, text) == nil },
		Unpause:       w.unpause,
		Idle: func(name, pane string, endMs int64) {
			w.one.Idle(upgradeone.Agent{Name: name, Pane: pane}, time.UnixMilli(endMs))
		},
	}
}

// oneDeps is one agent's restart's, over the rounds' runner.
func (w *upgradeWire) oneDeps(p upgraderun.Plan) upgradeone.Deps {
	c, h := w.c, w.h()
	return upgradeone.Deps{
		Store: c.store, AgentsLog: c.frame.agentsLog, ResumeDir: w.resume, Binary: w.binary, VersionsDir: w.versions, Home: c.frame.home,
		AgentEnv: c.frame.setting(upgradeWireAgentEnvKey), Halt: time.UnixMilli(p.End + w.env.stopMsValue()), Stderr: c.stderr,
		Now: clock.Real, Nap: w.nap, Scaled: clock.Scaled,
		List: func() ([]byte, error) {
			w.live()
			defer w.live()
			return h.Agents(w.bound)
		},
		Info: func(pane string) ([]byte, error) {
			w.live()
			defer w.live()
			call := h.ProcessInfo(pane, w.bound)
			return []byte(call.Stdout), call.Err
		},
		Keys: func(pane string) {
			w.live()
			defer w.live()
			h.SendKeysEach(pane, []string{upgradeWireKey, upgradeWireKey}, w.bound)
		},
		Wait: func(pane string, ms int64) {
			w.live()
			defer w.live()
			h.AgentWaitIdle(pane, ms, time.Duration(ms)*time.Millisecond+upgradeWireWaitSlack)
		},
		State:      w.state,
		Version:    w.version,
		Path:       w.path,
		Env:        func(name, role string) (string, error) { return w.ask.Env(name, role, w.list.Epic(name, role)) },
		Fresh:      w.fresh(h),
		ResumeFile: w.resumeFile,
		Clean:      startenv.Deps{Store: c.store, Shells: h, Panes: h, Nap: cleanEnvNap},
		Start: startenv.Start{Pid: strconv.Itoa(os.Getpid()), Project: c.frame.project, Shell: cleanEnvShell(os.Environ()),
			Env: upgradeEnvDrop(os.Environ())},
		Resume: resumestart.Deps{Starts: h, Panes: h, Nap: w.nap, Now: clock.Real,
			Warn: func(l string) { _, _ = fmt.Fprintln(c.stderr, l) }},
		Deliver: w.prompt,
		Hint: func(name, hint string) {
			w.live()
			if hint == "" {
				w.rec.Unmark(upgrade.RecordKeepHint, name)
				return
			}
			w.rec.Keep(upgrade.RecordKeepHint, name, hint)
		},
		Moved: func(name, line string) { w.live(); w.rec.Moved(name, line) },
	}
}

// fresh is upg-fresh-go's fresh start (internal/upgradefresh), over the rounds' runner h: restart's
// check in process, then swarm.sh restart as a child in the rounds' guard's group, under the stop
// context, as bash's ran in the rounds' group with no bound of its own.
func (w *upgradeWire) fresh(h herdr.Runner) upgradeone.Fresh {
	c := w.c
	f := upgradefresh.Fresh{
		Record: w.rec, Err: c.stderr, Store: c.store, VersionsDir: w.versions,
		BuilderRoles: strings.Fields(c.frame.builderRoles),
		Agents:       func() string { return upgradeStatusRead(c, c.frame.agentsLog) },
		Rows:         func() []upgraderound.Row { return w.list.Rows },
		Version:      w.version,
		RestartCheck: func(slug string) error {
			w.live()
			defer w.live()
			rw, err := newRestartWire(w.sub(nil, io.Discard, io.Discard, slug))
			if err != nil {
				return err
			}
			return restart.Check(w.ctx(), rw.deps(), slug)
		},
		PaneClose: func(pane string, bound time.Duration) (string, string, error) {
			w.live()
			defer w.live()
			return h.PaneClose(pane, bound)
		},
		Restart: func(path, slug string) (string, error) {
			w.live()
			defer w.live()
			var out bytes.Buffer
			sub := w.sub(nil, &out, &out).bridgeWith(bridgeVars{set: []string{upgradeWirePath + "=" + path}})
			rc := sub.bridgeJoined(w.ctx(), h.Pgid, &out, restartEntry, slug)
			w.live() // a run the stop cut may still have children writing to out: it is never read then
			if rc != 0 {
				return out.String(), errors.New("swarm.sh restart " + slug + " exited " + strconv.Itoa(rc))
			}
			return out.String(), nil
		},
	}
	return upgradeone.Fresh{Story: f.Story, Check: f.Check, End: func(a upgradeone.Agent, slug, path, version string) error {
		return f.End(upgradefresh.FreshStart{Name: a.Name, Pane: a.Pane, Slug: slug, Path: path, Version: version})
	}}
}

// path is upgrade_path: this version's bin first, every other plugin root's gone.
func (w *upgradeWire) path() string {
	st := w.c.store
	return upgradeflags.Path(w.c.frame.env[upgradeWirePath], w.c.frame.home, upgradeflags.Files{
		Executable: func(p string) bool {
			fi, err := st.Stat(p)
			return err == nil && fi.Mode().Perm()&upgradeWireExecBits != 0
		},
		Regular: st.IsFile,
	})
}

// resumeFile is resume_file, start.WriteResume in process: <key>.argv and <key>.restore in RESUME_DIR.
func (w *upgradeWire) resumeFile(name, key, names string, argv []string) error {
	c := w.c
	shell, err := c.frame.agentShell()
	if err != nil {
		return errors.New(name + ": " + err.Error())
	}
	f := start.ResumeFiles{Name: name, Session: key, Names: names, GhLog: c.frame.env[agentenv.SwarmGhLog], Dir: w.resume,
		Project: c.frame.project, Shell: shell, GhShim: c.frame.home + "/bin/gh-shim", Argv: argv}
	if err := start.WriteResume(c.store, w.lists, f); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+err.Error())
		return errors.New(name + ": could not write its resume files in " + w.resume)
	}
	return nil
}
