package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/tellcheck"
	"github.com/redscaresu/swarm-dev/internal/tellhandoff"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// The queued-tell check's entries and what they read.
const (
	tellCheckEntry     = "_tell-queue-check"
	tellCheckStrays    = "_tell-strays"
	tellCheckUsage     = "usage: swarm.sh _tell-queue-check [--herdr-wait <secs>] <name> <token>"
	tellCheckWaitFlag  = "--herdr-wait"
	tellCheckQueue     = ".swarm/tells"         // TELL_QUEUE under the project
	tellCheckWakeVar   = "SWARM_NOTE_WAKE_SECS" // NOTE_WAKE_SECS's variable
	tellCheckWakeSecs  = 60                     // NOTE_WAKE_SECS's default
	tellCheckListWait  = 30 * time.Second       // HERDR_LIST_WAIT: the bound on the list bash reads bare
	tellCheckQueuedVar = "SWARM_TELL_QUEUED"
	tellCheckTemp      = "swarm-tell-queued.*" // tell_queue_send's mktemp name
)

func init() {
	register(tellCheckEntry, entry{needsFrame: true, run: tellCheckRun})
	register(tellCheckStrays, entry{needsFrame: true, run: tellCheckStraysRun})
}

// tellCheckRun is `_tell-queue-check [--herdr-wait <secs>] <name> <token>`, tell_queue_check: the
// queued-tell check tell_queue_later starts, run until its queue is empty or another check holds
// <name>.later (tellcheck's Check). --herdr-wait bounds its herdr agent list, which bash reads bare;
// without it the list gets HERDR_LIST_WAIT. A missing name or token, or a --herdr-wait that is no
// whole number of seconds over 0, dies with 1 and the usage, as bash's die does. Started as a
// background job (the tell's), it keeps SIGQUIT ignored with SIGINT (signalsKeepBackground), so its
// herdr reads and deliveries run with both ignored, as bash's check's did.
func tellCheckRun(c *call) int {
	signalsKeepBackground()
	wait, args := tellCheckListWait, c.args
	if len(args) > 0 && args[0] == tellCheckWaitFlag {
		secs, err := strconv.Atoi(tellCheckArg(args, 1))
		if err != nil || secs < 1 {
			return c.die(1, tellCheckUsage)
		}
		wait, args = time.Duration(secs)*time.Second, args[2:]
	}
	if tellCheckArg(args, 0) == "" || tellCheckArg(args, 1) == "" {
		return c.die(1, tellCheckUsage)
	}
	d, err := tellCheckDeps(c, wait)
	if err != nil {
		return c.die(1, tellCheckEntry+": "+err.Error())
	}
	d.Check(args[0], args[1])
	return 0
}

// tellCheckStraysRun is `_tell-strays`, for wait --lead (lead_wake): tell_queue_strays (tellhandoff's
// Strays), then every <queue>/*.undelivered file's bytes as `cat .swarm/tells/*.undelivered` prints
// them, in the glob's order; nothing with no queue or none there. Any argument dies with exitUsage.
func tellCheckStraysRun(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, tellCheckStrays+" takes no arguments, and was given "+strconv.Itoa(len(c.args)))
	}
	queue := filepath.Join(c.frame.project, tellCheckQueue)
	if info, err := c.store.Stat(queue); err != nil || !info.IsDir() {
		return 0
	}
	h, err := tellCheckHandoff(c, tells.Dir{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Path: queue})
	if err != nil {
		return c.die(1, tellCheckStrays+": "+err.Error())
	}
	h.Strays()
	files, _ := c.store.Glob(queue, "*.undelivered")
	for _, f := range files {
		// cat goes on past a file it cannot read, as wait --lead's 2>/dev/null drops its complaint.
		if data, err := c.store.ReadFile(f); err == nil {
			if _, err := c.stdout.Write(data); err != nil {
				return 1
			}
		}
	}
	return 0
}

// tellCheckArg is args[i], or "" past the end, as ${n:-} gives.
func tellCheckArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// tellCheckDeps fills tellcheck's Deps: the queue's base from tells.Dir, the handoff from tellhandoff,
// the state reads from tells.Reads, herdr from PATH with its list bound by listWait, and the delivery
// through bridge-starts' child run of `swarm.sh tell`.
func tellCheckDeps(c *call, listWait time.Duration) (tellcheck.Deps, error) {
	wake, err := tellCheckWake()
	if err != nil {
		return tellcheck.Deps{}, err
	}
	queue := filepath.Join(c.frame.project, tellCheckQueue)
	dir := tells.Dir{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Path: queue}
	h, err := tellCheckHandoff(c, dir)
	if err != nil {
		return tellcheck.Deps{}, err
	}
	runner := herdr.Runner{}
	own := stallsRead{c: c}.ownPanes
	return tellcheck.Deps{
		Store: c.store, Path: queue, Home: c.frame.home, Pid: os.Getpid(), Wake: wake,
		Now: clock.Real, Sleep: clock.Sleep, Token: tellCheckToken,
		Lock: dir.Lock, Unlock: dir.Unlock, Queued: dir.Queued, Count: dir.Count,
		State: func(name, pane string, list []byte) string {
			return tellCheckReads(c, runner, list, pane).State(name, pane, list)
		},
		PaneClear: tellCheckReads(c, runner, nil, "").PaneClear,
		Agents:    func() ([]byte, error) { return runner.Agents(listWait) },
		Pane:      func(list []byte, name string) string { return (&leadStuckList{list: list, own: own}).pane(name) },
		Take: func(name, entry, pane, token string) (string, []byte, bool) {
			return tellCheckTake(c, h, name, entry, pane, token)
		},
		Requeue: h.Requeue, Unsend: h.Unsend, Drop: h.Drop, Handoff: h.Handoff, Undelivered: h.Undelivered,
		Tell: func(slug, kind string, body []byte, queued string) (tellcheck.Child, error) {
			return tellCheckTell(c, slug, kind, body, queued)
		},
	}, nil
}

// tellCheckWake is NOTE_WAKE_SECS: SWARM_NOTE_WAKE_SECS in seconds, 60 when unset or empty. A value that
// is no number over 0 is an error, where bash's sleep failed and ended the check at once.
func tellCheckWake() (time.Duration, error) {
	v := os.Getenv(tellCheckWakeVar)
	if v == "" {
		return tellCheckWakeSecs * time.Second, nil
	}
	secs, err := strconv.ParseFloat(v, 64)
	if err != nil || secs <= 0 {
		return 0, errors.New(tellCheckWakeVar + " is " + strconv.Quote(v) + ", not a number of seconds over 0")
	}
	return time.Duration(secs * float64(time.Second)), nil
}

// tellCheckToken stands in for tell_queue_send's `$$.${RANDOM}${RANDOM}`, a delivery's own token: the
// pid, a dot and the clock's nanoseconds, as no random source is wiring's to import. One check's
// deliveries are a wake apart, so no two share it.
func tellCheckToken() string {
	return strconv.Itoa(os.Getpid()) + "." + strconv.FormatInt(clock.Real().UnixNano(), 10)
}

// tellCheckHandoff is tellhandoff's Deps over dir's lock, order and live check, logging to the
// project's events log.
func tellCheckHandoff(c *call, dir tells.Dir) (tellhandoff.Deps, error) {
	mover, ok := c.store.(iface.Mover)
	if !ok {
		return tellhandoff.Deps{}, errors.New("the store cannot move a file only where nothing is (iface.Mover)")
	}
	return tellhandoff.Deps{
		Store: c.store, Mover: mover, Events: events.New(c.store, c.frame.project, c.frame.home, c.stderr),
		Now: clock.Real, Queue: dir.Path, Lock: dir.Lock, Queued: dir.Queued, CheckLive: dir.CheckLive,
	}, nil
}

// tellCheckReads is tells.Reads for one look: list is the agent list the look read and pane the
// agent's pane in it, which between_turns' session read (upgrade_sid) takes from it.
func tellCheckReads(c *call, runner herdr.Runner, list []byte, pane string) tells.Reads {
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	return tells.Reads{
		ReadState: func(name string) string {
			d, err := freeNameDeps(c)
			if err != nil {
				return "unknown" // read_state's || echo unknown
			}
			return agentnames.ReadState(d, name)
		},
		// A run cut at the bound reads as no stop, as pane_text's empty text gives.
		APIStopped: func(name, pane string) bool {
			return c.bridgeFor(tells.HerdrWait, io.Discard, "_api-stopped", name, pane) == 0
		},
		Session: func(name string) string { return s.SessionID(c.frame.agentsLog, name) },
		// turn_over: the session's log (no archive) ends on a reply that ended the turn.
		Ended: func(session string) bool {
			path := report.Logs{Store: c.store}.SessionLog(c.frame.claudeProjects, session, "")
			return path != "" && sessiontail.Ended(c.store, path)
		},
		Status: func(list []byte, name string) string {
			return (&leadStuckList{list: list, own: stallsRead{c: c}.ownPanes}).status(name)
		},
		Between:  func(name, status string) bool { return tellCheckBetween(c, runner, s, list, pane, name, status, true) },
		ReadPane: runner.ReadPane,
	}
}

// tellCheckBetween is between_turns <name> <status>: herdr reads the agent done or idle, and its
// session's log (bgtasks' Between) shows only swarm.sh waits live, or with past, for a tell's delivery,
// those and tasks launched stall_minutes or more ago (tellBetweenPast). A close passes no past, as it
// would kill the task. The session is upgrade_sid's: the one herdr's list names for pane, else where a
// /clear moved agents.tsv's (`_restart-session`), else agents.tsv's. It reads pane's session from the look's list, where upgrade_sid read a fresh one.
func tellCheckBetween(c *call, runner herdr.Runner, s sessions.Sessions, list []byte, pane, name, status string, past bool) bool {
	if status != "done" && status != "idle" {
		return false
	}
	sid, _, _ := panes.SessionForPane(list, pane)
	rec := s.SessionID(c.frame.agentsLog, name)
	if sid == "" && rec != "" {
		if cur := tellCheckRestartSession(c, rec); cur != rec {
			sid = cur
		}
	}
	if sid == "" {
		sid = rec
	}
	lines, ok := s.Log(sid)
	if !ok {
		return false
	}
	if past {
		return tellBetweenPast(c, lines, status, runner)
	}
	between, _ := bgtasks.Between(lines, status, runner) // outcome-scan: ok herdr's status argument; no file is read
	return between
}

// tellCheckRestartSession is recorded_current's `restart_session <rec> 2>/dev/null || cur=<rec>`: the
// session a /clear moved rec to, or rec when the arm fails.
func tellCheckRestartSession(c *call, rec string) string {
	var out bytes.Buffer
	w := *c
	w.stderr = io.Discard
	if w.swarm(&out, "_restart-session", rec) != 0 {
		return rec
	}
	return strings.TrimRight(out.String(), "\n")
}

// tellCheckTake is tell_take with a token, its text given back in place of left in a file: tellhandoff's
// Take writes it to a file of its own in a temp folder, read and removed here.
func tellCheckTake(c *call, h tellhandoff.Deps, name, entry, pane, token string) (string, []byte, bool) {
	tmp, err := c.store.MkdirTemp(tellCheckTmp(), tellCheckTemp)
	if err != nil {
		return "", nil, false
	}
	defer func() { _ = c.store.RemoveAll(tmp) }()
	f := filepath.Join(tmp, "body")
	top, ok := h.Take(name, entry, f, pane, token)
	if !ok {
		return "", nil, false
	}
	body, err := c.store.ReadFile(f)
	return top, body, err == nil
}

// tellCheckTmp is ${TMPDIR:-/tmp}, where tell_queue_send's mktemp makes its files.
func tellCheckTmp() string {
	if d := os.Getenv("TMPDIR"); d != "" {
		return d
	}
	return "/tmp"
}

// tellCheckTell is tell_queue_send's start of its tell: `bash <home>/bin/swarm.sh tell <slug> <kind>
// <body>` as a child run, SWARM_TELL_QUEUED set to queued, its text in a temp file and its output in
// another, both removed once Wait has read the output.
func tellCheckTell(c *call, slug, kind string, body []byte, queued string) (tellcheck.Child, error) {
	tmp, err := c.store.MkdirTemp(tellCheckTmp(), tellCheckTemp)
	if err != nil {
		return tellcheck.Child{}, err
	}
	text, out := filepath.Join(tmp, "body"), filepath.Join(tmp, "out")
	if err := c.store.WritePrivate(text, body); err != nil {
		_ = c.store.RemoveAll(tmp)
		return tellcheck.Child{}, err
	}
	kid, err := c.bridgeChild(bridgeVars{set: []string{tellCheckQueuedVar + "=" + queued}}, out, "tell", slug, kind, text)
	if err != nil {
		_ = c.store.RemoveAll(tmp)
		return tellcheck.Child{}, err
	}
	return tellcheck.Child{
		Running: kid.alive,
		Wait: func() (int, string) {
			rc := kid.wait()
			data, _ := c.store.ReadFile(out)
			_ = c.store.RemoveAll(tmp)
			return rc, string(data)
		},
	}, nil
}
