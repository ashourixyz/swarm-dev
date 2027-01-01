package main

// lead_wait.go is the wait entry's --lead form: the rules bash's wait_lead_form had for an argv with
// --lead, and
// internal/leadwait's Run with every step of its Deps filled in-process, from the entries bash's lead_wake
// ran one process each (P3: no `_` entry is started). Each step keeps its wrapper's input and bound:
// herdr's list within lead_env.go's list bound (HERDR_LIST_WAIT), the process list within leadWaitPsBound,
// each pane read and Enter within resend.HerdrWait, the usage estimate within leadWaitUsageWait. The lock
// is pidlock.Lead, and the signals come from leadSignals, never waitRun's signalsWaitCatch. The heads
// pass's run memory (prqueue.Memory) is a Go value held for the run's life. swarm.sh execs the binary for
// every wait, so the run holds .swarm/lead/pid under swarm.sh's own pid and name. The
// no-agent lines' review restart runs in-process too (no_agent.go, leadstart's Restart).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadlines"
	"github.com/redscaresu/swarm-dev/internal/leadstart"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
	"github.com/redscaresu/swarm-dev/internal/noagent"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/resend"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// The argv words the form reads.
const (
	leadWaitFlag   = "--lead"
	leadWaitReport = "--until-report"
	leadWaitPast   = "--past"
)

// The bash constants the form's steps take, each as bin/lib/lifecycle.sh, build.sh or merge.sh holds it.
const (
	leadWaitAsks        = "tell story review-agent step-up _step-up restart agent _note-wake" // NO_AGENT_ASKS
	leadWaitUsageReport = "/.swarm/usage-reading"                                             // USAGE_READING
	leadWaitUpgradePid  = "/.swarm/upgrade.pid"                                               // UPGRADE_PID
	leadWaitPidFile     = "/pid"                                                              // LEAD_PID under LEAD_DIR
	leadWaitReadsDir    = "/reads"                                                            // LEAD_READS under LEAD_DIR, prompt_lines' fallback
	leadWaitPSFile      = "/poll-ps"                                                          // the poll's process list, for the prompt lines (bash's fd 3), .<pid> after it
	leadWaitDropped     = "/queue-dropped"
	leadWaitPRs         = "/prs"
	leadWaitBases       = "/bases"
	leadWaitPSColumns   = "command=" // poll_ps' ps -o
	leadWaitHerdrEnv    = "HERDR_ENV"
	leadWaitMaxLoadKey  = "max_load"
	leadWaitUsageKey    = "usage_warn_percent"
	leadWaitDriveSlug   = "drive"   // load_hold's slug for the drive
	leadWaitBacklog     = "backlog" // conductor_name's argument for the backlog's conductor
	leadWaitOff         = "off"
	leadWaitHeadWait    = "30"          // BASE_HEAD_WAIT
	leadWaitCIWait      = "60"          // BASE_CI_WAIT
	leadWaitStartMargin = 60            // PLAN_START_MARGIN
	leadWaitSlackTimes  = 7             // RESEND_SLACK is 7 prompt timeouts, in seconds
	leadWaitCut         = bridgeCutExit // within's exit at its bound
	leadWaitFieldSep    = "\x1f"        // stories_fm's separator
	leadWaitEnter       = "Enter"
	leadWaitDriveTick   = driveTickArg
	leadWaitDriveHeld   = driveLoadHeld
	leadWaitSay         = "warning: wait --lead could not read the usage estimate (exit %d), so this poll has no usage: line\n"
	leadWaitMinutes     = nextPromptsMinutesKey
	leadWaitRoles       = nextPromptsRoles
	leadWaitListedYes   = "1"
	leadWaitListedNo    = "0"
)

// The bounds the form's steps keep: poll_ps' and main_red_fix's ps (LEAD_PS_WAIT) and the usage
// estimate's (USAGE_WAIT). Tests shorten the second. lead_holder's read is pid_lock.go's pidLockCommand,
// within pidLockPsBound, so the lock's take-over reads its holder as bash's did.
var (
	leadWaitPsBound   = noAgentPsBound
	leadWaitUsageWait = 60 * time.Second
)

// leadWaitUsageRun is the usage estimate the usage step runs, a lever for the fault tests.
var leadWaitUsageRun = usageEstimate

// leadWaitArgv is wait_lead_form: an argv that starts with --lead runs the loop under the form's
// signals and exit lines, and --past anywhere is refused under them (waitagent's refusal, then the
// wait-failed: line, said only when the last of --lead and --until-report is --lead, as bash set its
// traps only then). An argv with --lead elsewhere, the last of the two, runs waitRun's other forms,
// which say its refusal, under those exit lines: the wait-failed: line on a non-zero exit, a signal's
// included. ok is false for every other argv, which waitRun's other forms take as they are.
func leadWaitArgv(c *call) (code int, ok bool) {
	first := len(c.args) > 0 && c.args[0] == leadWaitFlag
	if !first && leadWaitLast(c.args) != leadWaitFlag {
		return 0, false
	}
	if !first {
		said := func(code int) { os.Exit(leadwait.Ended(c.stdout, code)) }
		return leadwait.Ended(c.stdout, waitOther(c, said)), true
	}
	sigs := leadSignals()
	defer leadQuiet()
	if slices.Contains(c.args, leadWaitPast) {
		_, err := waitagent.Command(c.args, "", waitagent.CommandDeps{}) // the --past refusal comes first
		code := c.die(1, err.Error())
		if leadWaitLast(c.args) == leadWaitFlag {
			code = leadwait.Ended(c.stdout, code)
		}
		return code, true
	}
	timeout := ""
	if len(c.args) > 1 {
		timeout = c.args[1]
	}
	return leadWaitRun(c, sigs, timeout), true
}

// leadWaitLast is the last of --lead and --until-report in args: the form says its exit lines only when
// it is --lead, as bash's wait_lead_form set its traps only then.
func leadWaitLast(args []string) string {
	last := ""
	for _, a := range args {
		if a == leadWaitFlag || a == leadWaitReport {
			last = a
		}
	}
	return last
}

// leadWaitRun is wait_lead [timeout-ms]: leadwait.Run over the form's Deps, or a die with the wait-failed:
// line when the frame lacks what the steps read.
func leadWaitRun(c *call, sigs <-chan leadwait.Signal, timeout string) int {
	w, err := newLeadWaitWire(c, sigs)
	if err != nil {
		return leadwait.Ended(c.stdout, c.die(1, "wait --lead: "+err.Error()))
	}
	s := w.env.settings
	s.Timeout, s.UsageWarn = timeout, c.frame.setting(leadWaitUsageKey)
	defer w.sleepsEnd()
	return leadwait.Run(s, w.deps())
}

// leadWaitWire is one run's wiring: the call, its settings, the frame's fields the steps read, and what
// it keeps from poll to poll: the poll's herdr list and the heads pass's memory.
type leadWaitWire struct {
	c       *call
	sigs    <-chan leadwait.Signal
	env     leadEnv
	lead    string // LEAD_DIR
	state   string // STATE_DIR, whose panes own_panes reads
	backlog string // conductor_name backlog
	nameMax int
	grace   int64  // PLAN_START_GRACE
	slack   string // RESEND_SLACK
	pid     pidlock.Deps
	log     *events.Appender

	list      []byte // LEAD_AGENTS
	listed    bool   // LEAD_AGENTS_OK
	mem       prqueue.Memory
	usageLate chan leadWaitUsageDone // an estimate cut at its bound that still runs, nil for none

	sleepStop context.CancelFunc // kills the pause's sleep that still runs, nil before the first pause
	sleeps    sync.WaitGroup     // the pauses' sleeps that have not ended
}

// newLeadWaitWire reads the frame's fields and the variables, or fails on one bash would hand over that
// is missing or wrong.
func newLeadWaitWire(c *call, sigs <-chan leadwait.Signal) (*leadWaitWire, error) {
	w := &leadWaitWire{c: c, sigs: sigs}
	list, err := c.frame.herdrListWait()
	if err != nil {
		return nil, err
	}
	if w.env, err = leadEnvRead(c.frame.env, list); err != nil {
		return nil, err
	}
	if w.lead, err = c.frame.leadDir(); err != nil {
		return nil, err
	}
	if w.state, err = c.frame.stateDir(); err != nil {
		return nil, err
	}
	// The frame holds the backlog conductor's name only for internal/framefields' fieldsBacklogEntries,
	// which wait is not among: so the form works it out itself (conductor_name backlog's rule), for its own
	// steps and the entries it runs in-process.
	if !c.frame.backlogSet {
		c.frame.backlog, c.frame.backlogSet = conductor.Name(c.frame.project, leadWaitBacklog), true
	}
	if w.backlog, err = c.frame.backlogConductor(); err != nil {
		return nil, err
	}
	if w.nameMax, err = strconv.Atoi(c.frame.agentNameMax); err != nil {
		return nil, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	if err := w.timings(); err != nil {
		return nil, err
	}
	mover, ok := c.store.(iface.Mover)
	if !ok {
		return nil, errors.New("the store cannot move a file only where nothing is (iface.Mover)")
	}
	r := herdr.Runner{}
	w.pid = pidlock.Deps{Store: c.store, MoveNew: mover.MoveNew, Sleep: clock.Sleep, Stderr: c.stderr, Pid: os.Getpid(),
		Command: func(pid int) (string, error) { return pidLockCommand(c, pid) },
		Usr1:    func(pid int) error { return r.Signal(pid, iface.ProcUsr1) },
		Kill:    func(pid int) error { return r.Signal(pid, iface.ProcKill) }}
	w.log = events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return w, nil
}

// timings sets PLAN_START_GRACE and RESEND_SLACK from the agent starts' timings, as bash's formulas
// read them: (2 ENV_READY_MS + 2 HERDR_START_MS + the larger of SLOW_PROMPT_TIMEOUT_MS and 4
// PROMPT_TIMEOUT_MS) / 1000 + PLAN_START_MARGIN, and 7 PROMPT_TIMEOUT_MS / 1000.
func (w *leadWaitWire) timings() error {
	f := w.c.frame
	var ms [4]int
	for i, name := range []string{frameEnvEnvReadyMs, frameEnvHerdrStartMs, frameEnvSlowPromptTimeoutMs, frameEnvPromptTimeoutMs} {
		n, err := f.frameWholeField(name)
		if err != nil {
			return err
		}
		ms[i] = n
	}
	w.grace = int64((2*ms[0]+2*ms[1]+max(ms[2], 4*ms[3]))/1000 + leadWaitStartMargin)
	w.slack = strconv.Itoa(leadWaitSlackTimes * ms[3] / 1000)
	return nil
}

// deps is the run's Deps.
func (w *leadWaitWire) deps() leadwait.Deps {
	c, project := w.c, w.c.frame.project
	pidFile := w.lead + leadWaitPidFile
	return leadwait.Deps{
		Store: c.store, Project: project, Stdout: c.stdout, Stderr: c.stderr,
		Now: clock.Real, After: w.after, Signals: w.sigs,
		Rate:     &ghrate.Loop{Name: "wait --lead", File: ghrate.File{Store: c.store, Path: project + "/" + rateBackoffFile}, Stderr: c.stderr},
		Die:      func(msg string) { c.die(1, msg) },
		Lock:     func() error { return pidlock.Lead(w.pid, pidFile) },
		Release:  func() { _ = pidlock.Release(w.pid, pidFile) },
		LoadHeld: w.loadHeld, Tick: w.tick, Agents: w.agents, Idle: w.idle,
		Events: func() bool { _, code := w.entry(leadHeadsEvents, "", nil); return code == 0 },
		Heads:  w.heads, OpenPRs: w.openPRs, Threads: w.threads, Dropped: w.dropped, Bases: w.bases,
		FixRuns: w.fixRuns, Queue: w.queue, Resend: w.resend,
		Unsent: func() string { out, _ := w.entry(noAgentUnsentCmd, "", nil, w.listedArg()); return out },
		Wanted: func() bool { return leadlines.Wanted(w.list, w.own()) },
		Prompt: w.prompt,
		Strays: func() string { out, _ := w.entry(tellCheckStraysRun, "", io.Discard); return out },
		Usage:  w.usage,
		PS:     func() (string, error) { return herdr.Runner{}.ProcessesWide(leadWaitPSColumns, leadWaitPsBound) },
		Fold:   w.fold,
		Notify: w.notify,
	}
}

// after is lead_sleep: `sleep <whole seconds>` from PATH, as bash's pauses run it (the herdr adapter's
// Sleep), so a test's stub sleep logs and steers each pause. The channel gets the time once it ends. A
// pause a signal ends first leaves its sleep running, which the next pause or the run's end kills
// (sleepsEnd), as lead_signal killed bash's.
func (w *leadWaitWire) after(d time.Duration) <-chan time.Time {
	w.sleepsEnd()
	ctx, stop := context.WithCancel(context.Background())
	w.sleepStop = stop
	ch := make(chan time.Time, 1)
	w.sleeps.Add(1)
	go func() {
		defer w.sleeps.Done()
		_ = herdr.Runner{}.Sleep(ctx, strconv.FormatInt(int64(d/time.Second), 10))
		ch <- clock.Real()
	}()
	return ch
}

// sleepsEnd kills a pause's sleep that still runs and waits for it, so the run leaves none behind.
func (w *leadWaitWire) sleepsEnd() {
	if w.sleepStop != nil {
		w.sleepStop()
	}
	w.sleeps.Wait()
}

// entry runs an entry's run in-process, as its wrapper ran it in a $(...): with args and stdin, its
// stdout kept, and its stderr to stderr, or the run's own when stderr is nil. The die line and fields
// are the run's own, so a step that dies keeps neither. It gives the stdout and the exit code.
func (w *leadWaitWire) entry(run func(*call) int, stdin string, stderr io.Writer, args ...string) (string, int) {
	var out bytes.Buffer
	sub := *w.c
	sub.args, sub.stdin, sub.stdout = args, strings.NewReader(stdin), &out
	sub.kept = nil
	if stderr != nil {
		sub.stderr = stderr
	}
	code := run(&sub)
	return out.String(), code
}

// listedArg is LEAD_AGENTS_OK as the entries take it.
func (w *leadWaitWire) listedArg() string {
	if w.listed {
		return leadWaitListedYes
	}
	return leadWaitListedNo
}

// own is own_panes: this project's panes.
func (w *leadWaitWire) own() []string {
	return agentnames.OwnPanes(w.c.store, w.state)
}

// loadHeld is `( load_hold drive ) 2>/dev/null`'s failure: true when the load hold would hold a new
// build. With max_load off it holds nothing.
func (w *leadWaitWire) loadHeld() bool {
	max := w.c.frame.setting(leadWaitMaxLoadKey)
	if max == leadWaitOff {
		return false
	}
	_, code := w.entry(loadHold, "", io.Discard, leadWaitDriveSlug, max)
	return code != 0
}

// tick is `_drive tick [--load-held]`, its drive: and need: lines on the run's stdout as it prints them.
func (w *leadWaitWire) tick(held bool) int {
	args := []string{leadWaitDriveTick}
	if held {
		args = append(args, leadWaitDriveHeld)
	}
	sub := *w.c
	sub.args = args
	sub.kept = nil
	return driveCmd(&sub, gh.Host{}, git.Repo{}, herdr.Runner{})
}

// agents is lead_agents: herdr's list, read only inside herdr, within the list bound.
func (w *leadWaitWire) agents() bool {
	w.list, w.listed = nil, false
	if w.c.frame.env[leadWaitHerdrEnv] != "1" {
		return false
	}
	list, err := herdr.Runner{}.Agents(w.env.listWait)
	if err != nil {
		return false
	}
	w.list, w.listed = list, true
	return true
}

// idle is true when the poll's herdr list was read and holds no agent of this project but the lead's
// own pane, so the default timeout need not end the run.
func (w *leadWaitWire) idle() bool {
	return w.listed && leadlines.NoAgent(w.list, w.own(), w.c.frame.env[leadWaitPaneEnv])
}

// leadWaitPaneEnv is the pane the lead runs in.
const leadWaitPaneEnv = "HERDR_PANE_ID"

// heads is lead_heads: the heads pass over the PRs a protected hold names (protected_holds urls).
func (w *leadWaitWire) heads() error {
	urls, _ := w.entry(reader, "", io.Discard, nextReadsRowsHoldsForm, nextReadsRowsURLs)
	if _, code := w.entry(leadHeadsPass, urls, nil, leadHeadsWaitFlag, w.env.prsWait); code != 0 {
		return fmt.Errorf("_lead-heads exited %d", code)
	}
	return nil
}

// repoReads is what open_story_prs and lead_bases read the repos through.
func (w *leadWaitWire) repoReads() (prqueue.RepoReads, error) {
	return leadBasesRepoReads(w.c, leadBasesHost, git.Repo{}, w.env.prsWait, w.env.warnAfter)
}

// openPRs is open_story_prs over `stories_fm repo`, with the run's memory.
func (w *leadWaitWire) openPRs() ([]byte, error) {
	r, err := w.repoReads()
	if err != nil {
		return nil, err
	}
	return []byte(r.OpenStoryPRs(&w.mem, strings.TrimRight(w.storiesFM(leadLinesRepoKey), "\n"))), nil
}

// threads is leadHeadsPRThreads with --wait LEAD_PRS_WAIT.
func (w *leadWaitWire) threads() error {
	if _, code := w.entry(leadHeadsPRThreads, "", nil, leadHeadsWaitFlag, w.env.prsWait); code != 0 {
		return fmt.Errorf("_lead-pr-threads exited %d", code)
	}
	return nil
}

// dropped is queue_dropped_read: queueDropped's read over each owner/repo LEAD_PRS names, with
// --keep-unnamed when it holds a repo it could not read, and each story's prs: on stdin.
func (w *leadWaitWire) dropped() error {
	args := []string{"read", w.lead + leadWaitDropped}
	prs, _ := w.c.store.ReadFile(w.lead + leadWaitPRs)
	seen := map[string]bool{}
	var repos []string
	for _, l := range strings.Split(string(prs), "\n") {
		f := strings.Fields(l)
		if strings.HasPrefix(l, "- ") && !seen["-"] {
			seen["-"] = true
			args = append(args, "--keep-unnamed")
		}
		if len(f) >= 3 && f[0] == "=" && !seen[f[2]] {
			seen[f[2]] = true
			repos = append(repos, f[2])
		}
	}
	stdin := strings.ReplaceAll(w.storiesFM(leadWaitPRsKey), leadWaitFieldSep, "\t")
	run := func(c *call) int { return queueDropped(c, gh.Host{}) }
	if _, code := w.entry(run, stdin, io.Discard, append(args, repos...)...); code != 0 {
		return fmt.Errorf("_queue-dropped read exited %d", code)
	}
	return nil
}

// leadWaitPRsKey is the story key queue_dropped_read reads.
const leadWaitPRsKey = "prs"

// bases is lead_bases over red_mains' rows, with the run's memory.
func (w *leadWaitWire) bases() error {
	reds, _ := w.entry(fixReadsRedMains, "", io.Discard)
	sep, m := string(prqueue.RunSep), w.mem
	// lead_exchange's here-string: the memory's four values and the input, each after the one before by
	// the byte, then one newline.
	in := m.Repos + sep + m.PRsFails + sep + m.BaseOf + sep + m.BaseFails + sep + strings.TrimRight(reds, "\n") + "\n"
	out, code := w.entry(func(c *call) int { return leadBasesBases(c, leadBasesHost, git.Repo{}) }, in, nil,
		w.env.prsWait, w.env.warnAfter, leadWaitHeadWait, leadWaitCIWait, w.lead+leadWaitBases)
	if code != 0 {
		return fmt.Errorf("_lead-bases exited %d", code)
	}
	got, err := prqueue.ReadMemory(strings.NewReader(strings.TrimPrefix(out, sep)))
	if err != nil {
		return err
	}
	w.mem = got
	return nil
}

// fixRuns is main_red_fix: leadstart's FixRun, each run started detached through the bridge.
func (w *leadWaitWire) fixRuns() error {
	c := w.c
	r := herdr.Runner{}
	reds := fixReadsLog(c)
	leadstart.FixRun{
		Store: c.store, LeadDir: w.lead, Project: c.frame.project, Home: c.frame.home, Repos: w.mem.Repos, Now: clock.Real(),
		KeyReds:     reds.KeyReds,
		Processes:   func(columns string) (string, error) { return r.ProcessesWide(columns, leadWaitPsBound) },
		SignalGroup: r.SignalGroup,
		Start: func(s leadstart.FixStart) (int, error) {
			return c.bridgeWith(bridgeVars{set: s.Env}).bridgeStart(bridgeDetach{out: s.Log, session: true}, s.Argv[2], s.Argv[3:]...)
		},
	}.Run()
	return nil
}

// queue is lead_queue: _lead-queue over the poll's herdr list.
func (w *leadWaitWire) queue(prsAt int64) (string, int) {
	pick, _ := w.entry(fixReadsMainRed, "", io.Discard)
	reds, _ := w.entry(fixReadsRedMains, "", io.Discard)
	per, err := w.c.frame.startsPerReview()
	if err != nil {
		return "", w.c.die(1, "wait --lead: "+err.Error())
	}
	return w.entry(leadQueue, string(w.list), nil, w.listedArg(), strconv.FormatInt(prsAt, 10), strings.Join(w.own(), "\n"),
		leadWaitAsks, strconv.Itoa(per), leadPlansGraceFlag, strconv.FormatInt(w.grace, 10),
		leadQueueRedPick, strings.TrimRight(pick, "\n"), leadQueueRedMains, strings.TrimRight(reds, "\n"))
}

// resend is resend_pass over the poll's list, reads and process list.
func (w *leadWaitWire) resend(reads leadwait.Reads, ps *leadwait.Procs) error {
	c, r := w.c, herdr.Runner{}
	resend.PassDeps{
		Store: c.store, Events: w.log, Project: c.frame.project, Agents: w.list, AgentsOK: w.listed,
		Own: strings.Join(w.own(), "\n"), Backlog: w.backlog, NameMax: w.nameMax, Projects: c.frame.claudeProjects,
		Slack: w.slack, Reads: reads.Dir, Deadline: reads.Deadline, Pid: os.Getpid(), Now: clock.Real,
		Upgrade: func() string {
			h, _ := pidlock.UpgradeHolder(w.pid, c.frame.project+leadWaitUpgradePid) // a ps that fails names none
			return h
		},
		PS: ps.List,
		Busy: func(list, name string, backlog bool) bool {
			return noagent.Procs{PS: []byte(list), Asks: strings.Fields(leadWaitAsks), NameMax: w.nameMax}.ResendBusy(name, backlog)
		},
		ReadPane: func(pane string, wait time.Duration) (string, error) {
			text, _, err := r.ReadPane(pane, wait)
			return text, err
		},
		Enter: func(pane string, wait time.Duration) error { return r.SendKeys(pane, leadWaitEnter, wait).Err },
	}.Pass()
	return nil
}

// prompt is prompt_lines: promptLinesCmd over the poll's list, its reads and budget, and the poll's
// process list in a file of its own where bash handed it on fd 3.
func (w *leadWaitWire) prompt(reads leadwait.Reads, ps *leadwait.Procs) string {
	c := w.c
	dir := reads.Dir
	if dir == "" {
		dir = w.lead + leadWaitReadsDir
	}
	left := strconv.FormatInt(int64(reads.Deadline.Sub(clock.Real())/time.Second), 10)
	args := []string{w.listedArg(), strings.Join(w.own(), "\n"), leadWaitRoles, w.backlog, leadWaitAsks,
		c.frame.setting(leadWaitMinutes), strconv.Itoa(int(resend.HerdrWait / time.Second)), left, dir}
	// ponytail: the list is read here when the poll has none yet, where bash's prompt_lines read its own.
	// It holds every user's command lines, so it is written 0600, as bash's here-string on fd 3 was, and
	// removed once the step ends: a signal ends the run only between steps. A run killed mid-step (a
	// take-over's KILL) leaves its own, which the next run's prompt step removes (sweepPS).
	if list, ok := ps.List(false); ok {
		w.sweepPS()
		file := w.lead + leadWaitPSFile + "." + strconv.Itoa(os.Getpid())
		if c.store.WritePrivate(file, []byte(list)) == nil {
			defer func() { _ = c.store.Remove(file) }()
			args = append(args, file)
		}
	}
	out, _ := w.entry(promptLinesCmd, string(w.list), nil, args...)
	return out
}

// sweepPS removes each poll-ps.<pid> in the lead's folder whose run no longer lives, as a KILL left it.
// A live run's own stays; a folder it cannot list sweeps nothing.
// ponytail: liveness is by pid alone, so a killed run's file whose pid another process took stays until that
// process ends; it is 0600 under .swarm/lead. Match the pid's command line (pidlock's LeadHolder) if that matters.
func (w *leadWaitWire) sweepPS() {
	entries, err := w.c.store.ReadDir(w.lead)
	if err != nil {
		return
	}
	prefix := path.Base(leadWaitPSFile) + "."
	for _, e := range entries {
		pid, err := strconv.Atoi(strings.TrimPrefix(e.Name(), prefix))
		if !strings.HasPrefix(e.Name(), prefix) || err != nil || w.c.store.Alive(pid) {
			continue
		}
		_ = w.c.store.Remove(w.lead + "/" + e.Name()) // one it cannot remove is tried again next poll
	}
}

// leadWaitUsageDone is one usage estimate's output, stderr and exit.
type leadWaitUsageDone struct {
	out, errs string
	code      int
}

// usage is usage_line: the estimate within leadWaitUsageWait; past it, or on a failed read, a warning on
// stderr and no line (142 at the bound, as within exits). The estimate runs in-process and starts no
// process. One cut at the bound cannot be killed, as within killed bash's: it runs on with its output
// dropped, and while it runs no other starts, each poll warning as cut, so a read that hangs holds one
// estimate, never one more each poll.
func (w *leadWaitWire) usage() string {
	c := w.c
	if w.usageLate != nil {
		select {
		case <-w.usageLate:
			w.usageLate = nil
		default:
			_, _ = fmt.Fprintf(c.stderr, leadWaitSay, leadWaitCut)
			return ""
		}
	}
	args := []string{c.frame.claudeProjects, usageWarnOpt, c.frame.setting(leadWaitUsageKey), usageStateOpt, w.lead,
		usageEveryOpt, w.env.usageEvery, usageReadingOpt, c.frame.project + leadWaitUsageReport}
	ch, run := make(chan leadWaitUsageDone, 1), leadWaitUsageRun
	go func() {
		var errs bytes.Buffer
		out, code := w.entry(run, "", &errs, args...)
		ch <- leadWaitUsageDone{out, errs.String(), code}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), leadWaitUsageWait)
	defer cancel()
	select {
	case d := <-ch:
		_, _ = io.WriteString(c.stderr, d.errs)
		if d.code != 0 {
			_, _ = fmt.Fprintf(c.stderr, leadWaitSay, d.code)
		}
		return d.out
	case <-ctx.Done():
		w.usageLate = ch
		_, _ = fmt.Fprintf(c.stderr, leadWaitSay, leadWaitCut)
		return ""
	}
}

// fold is lead_wake's tail: leadlines' Fold over the poll's lines, with one second herdr read a poll.
func (w *leadWaitWire) fold(lines string, quiet bool) bool {
	c := w.c
	return leadlines.Fold(leadlines.Deps{
		Store: c.store, Lead: w.lead, Stdout: c.stdout, Events: w.log, Now: clock.Real,
		Merged: func(slugs []string) []string {
			out, _ := w.entry(leadHeadsMerged, strings.Join(slugs, "\n")+"\n", nil)
			return nextLines(out)
		},
		Holds: leadlines.Holds{AgentsOK: w.listed, Herdr: c.frame.env[leadWaitHerdrEnv] == "1",
			Agents: herdr.Runner{}.Agents, Wait: w.env.listWait, Own: w.own, NameMax: w.nameMax},
	}, lines, quiet)
}

// storiesFM is `stories_fm <key>`: a `<slug>\x1f<value>` line per story on the board, each value as
// get_fm reads it. A story it cannot read is left out, named on stderr.
func (w *leadWaitWire) storiesFM(key string) string {
	nw, err := newNextWire(w.c, nextMode{})
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: wait --lead: "+err.Error())
		return ""
	}
	defer nw.close(false)
	var b strings.Builder
	for _, f := range nw.files(nextStories) {
		v, err := nw.getFM(f, key)
		if err != nil {
			nw.warn(err)
			continue
		}
		b.WriteString(strings.TrimSuffix(path.Base(f), nextItemExt) + leadWaitFieldSep + strings.TrimSuffix(v, leadLinesCR) + "\n")
	}
	nw.flush()
	return b.String()
}
