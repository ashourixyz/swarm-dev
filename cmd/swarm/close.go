package main

// This file holds the binary's close, _close-agent and _close-cause forms (runClose, runCloseAgent and
// runCloseCause), with closeagent's Close, Keep and Busy deps filled. None is registered: an entry with
// no marker fails TestTableMatchesMarkers, so close-switch registers each beside its marker and passes
// newClosePanes and newCloseBuilds for the two parameters the first two take.
//
// The bash rules close_agent calls run through their arms (bin/swarm.sh), each as close_agent ran it
// under set -e: a failure ends the close with the arm's exit code, its die already on stderr becoming
// the die file's line. Board state is written under state_lock (frontmatter.Writer over stateLockAs).

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// The close arm's flags, which go last, --drop before --all, and its lines (bin/swarm.sh's close arm).
const (
	closeAllFlag  = "--all"
	closeDropFlag = "--drop"
	closeOrder    = "close: --drop and --all go last, in that order: swarm.sh close <name> [cause] [--drop] [--all]"
	closeUsage    = "usage: swarm.sh close <name> [cause] [--drop] [--all]"
	closeShared   = "close: %s is herdr's cut of more than one recorded name (%s), so nothing was closed: close by the full name"
	closeUnread   = "close: the names recorded under %s could not be read"
	closeRefused  = "close: no pane was closed for %s (see above), and nothing was counted, cleared or kept"
	// closeHoldUnread is under_lead_hold's die, with the exit _hold --why gives for a log it cannot read.
	closeHoldUnread = "close: the lead's holds in %s could not be read (exit %d), so whether %s is held is not known; nothing was done"
)

// The rest a close reads: the goal setting, which off turns off; heads_green's wait, bash's
// LEAD_PRS_WAIT (${SWARM_LEAD_PRS_WAIT:-30} in bin/lib/lifecycle.sh: keep the two in step); and the
// bounds of the git and herdr reads bash ran bare.
const (
	closeGoalKey      = "goal"
	closeGoalOff      = "off"
	closeLeadWaitVar  = "SWARM_LEAD_PRS_WAIT"
	closeLeadWaitSecs = "30"
	closeGitBound     = 10 * time.Second
	closeHerdrBound   = 10 * time.Second
	closeDied         = 1 // die()'s exit
	closeNotCause     = 1 // _close-cause's exit for a word that is no cause
	closeAgentMaxArgs = 2 // _close-agent <name> [cause]
	closeCauseArgs    = 1 // _close-cause <word>
	closeListedYes    = "1"
	closeListedNo     = "0"
	closeCommand      = "close"
	closeAgentName    = "_close-agent"
	closeCauseName    = "_close-cause"
)

// closeOpener gives one close's panes: closeagent.Panes with all (close --all) bound in and one read of
// herdr's and Claude Code's lists behind them (newClosePanes).
type closeOpener func(all bool) (closeagent.Panes, error)

// runClose is `close <name> [cause] [--drop] [--all]`: require_herdr; --all off the end, then --drop,
// so a flag anywhere else dies; the name's cut (closeagent.Cut), which dies when two or more recorded
// names share it; one panes(all) call, so Busy and Shut share its read; Close; and, when a pane close
// was refused, the die naming the name as given. Every die exits 1.
func runClose(c *call, panes closeOpener, builds closeagent.Builds) int {
	if c.frame.env[agentHerdrEnv] != "1" {
		return c.die(closeDied, tellNoHerdr)
	}
	args, all := closeStrip(c.args, closeAllFlag)
	args, drop := closeStrip(args, closeDropFlag)
	if closeFlagAt(args, 0) || closeFlagAt(args, 1) {
		return c.die(closeDied, closeOrder)
	}
	if len(args) == 0 || args[0] == "" {
		return c.die(closeDied, closeUsage)
	}
	given, cause := args[0], ""
	if len(args) > 1 {
		cause = args[1]
	}
	name, code := closeCutName(c, given)
	if code != 0 {
		return code
	}
	w := &closeWire{c: c}
	d, err := w.deps(panes, all, builds, strings.Join(append([]string{closeCommand}, c.args...), " "))
	if err != nil {
		return c.die(closeDied, closeCommand+": "+err.Error())
	}
	if err := closeagent.Close(d, name, cause, drop); err != nil {
		return closeDie(c, err)
	}
	if w.shut == closeagent.ShutRefused {
		return c.die(closeDied, fmt.Sprintf(closeRefused, given))
	}
	return 0
}

// runCloseAgent is `_close-agent <name> [cause]`, merged_build's close_agent: Close with no --drop and
// no --all, exiting as the last Shut left the pane, closepanes' ExitClosed, ExitKept or ExitRefused. A
// die exits 1. With no name, or more than a cause after it, it exits exitUsage.
func runCloseAgent(c *call, panes closeOpener, builds closeagent.Builds) int {
	if len(c.args) == 0 || len(c.args) > closeAgentMaxArgs || c.args[0] == "" {
		return c.die(exitUsage, closeAgentName+" takes <name> [cause], and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	cause := ""
	if len(c.args) == closeAgentMaxArgs {
		cause = c.args[1]
	}
	w := &closeWire{c: c}
	d, err := w.deps(panes, false, builds, "") // the caller's command names the lock
	if err != nil {
		return c.die(closeDied, closeAgentName+": "+err.Error())
	}
	if err := closeagent.Close(d, c.args[0], cause, false); err != nil {
		return closeDie(c, err)
	}
	switch w.shut {
	case closeagent.ShutRefused:
		return closepanes.ExitRefused
	case closeagent.ShutKept:
		return closepanes.ExitKept
	}
	return closepanes.ExitClosed
}

// runCloseCause is `_close-cause <word>`, main's is_close_cause: 0 for a cause close takes, else
// closeNotCause. With any other number of arguments it exits exitUsage.
func runCloseCause(c *call) int {
	if len(c.args) != closeCauseArgs {
		return c.die(exitUsage, closeCauseName+" takes <word>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if closeagent.IsCause(c.args[0]) {
		return 0
	}
	return closeNotCause
}

// closeStrip is args less a last argument that is flag, as the close arm's "${*: -1}" test drops it,
// and whether it was there.
func closeStrip(args []string, flag string) ([]string, bool) {
	if n := len(args); n > 0 && args[n-1] == flag {
		return args[:n-1], true
	}
	return args, false
}

// closeFlagAt reports whether args[i] is there and starts with -.
func closeFlagAt(args []string, i int) bool {
	return i < len(args) && strings.HasPrefix(args[i], "-")
}

// closeCutName is close_cut <name> in process: the name the close acts on, said on stderr when it is the
// one recorded name a cut stands for, and a die's exit, 0 for none, when the records cannot be read or
// two or more recorded names share the cut.
func closeCutName(c *call, name string) (string, int) {
	rec, err := closeCutRecords(c)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _close-cut: "+err.Error())
		return "", c.die(closeDied, fmt.Sprintf(closeUnread, name))
	}
	res := closeagent.Cut(name, rec)
	if len(res.Shared) > 0 {
		return "", c.die(closeDied, fmt.Sprintf(closeShared, name, strings.Join(res.Shared, ", ")))
	}
	if res.Mapped {
		_, _ = fmt.Fprintf(c.stderr, closeCutMapped, name, res.Name, res.Name)
	}
	return res.Name, 0
}

// closeArmError is a bash arm that failed: its exit code, and the last swarm: line it printed (its die),
// empty with none.
type closeArmError struct {
	code int
	line string
}

func (e *closeArmError) Error() string {
	if e.line != "" {
		return e.line
	}
	return "a bash rule of close's failed (exit " + strconv.Itoa(e.code) + ")"
}

// closeDie ends a close on err: an arm's failure with its exit code, its die (already on stderr) as the
// die file's line; any other as die() ends it, after a failed write's own cause.
func closeDie(c *call, err error) int {
	var arm *closeArmError
	if errors.As(err, &arm) {
		if arm.line == "" {
			return arm.code
		}
		return c.dieQuiet(arm.code, arm.line)
	}
	c.stateCause(stateSetName, err)
	return c.die(closeDied, err.Error())
}

// closeArm runs bin/swarm.sh's arm name with args, its stdout to out: nil when it exits 0, else a
// closeArmError.
func closeArm(c *call, out io.Writer, name string, args ...string) error {
	code, last := c.bridgeLast(func(b *call) int { return b.swarm(out, name, args...) })
	if code == 0 {
		return nil
	}
	return &closeArmError{code: code, line: last}
}

// closeListed is close_agent's counted, as `_impossible-story` takes it.
func closeListed(listed bool) string {
	if listed {
		return closeListedYes
	}
	return closeListedNo
}

// closeWire is one close's wiring: what its last Shut did with the pane (CLOSE_PANE_KEPT and
// CLOSE_REFUSED), and herdr's agent list, read once for Busy's pane reads.
type closeWire struct {
	c      *call
	shut   closeagent.ShutResult
	agents []byte
	read   bool
}

// deps fills Close's deps: panes(all)'s Panes, each Shut kept in w.shut, builds, the frame's step-up
// statuses, the item writer whose lock's holder file names holder ("" for the caller's command), and
// the rules close_agent calls.
func (w *closeWire) deps(panes closeOpener, all bool, builds closeagent.Builds, holder string) (closeagent.CloseDeps, error) {
	c := w.c
	partway, err := c.frame.stepUpPartway()
	if err != nil {
		return closeagent.CloseDeps{}, err
	}
	busy, err := c.frame.stepUpBusy()
	if err != nil {
		return closeagent.CloseDeps{}, err
	}
	p, err := panes(all)
	if err != nil {
		return closeagent.CloseDeps{}, err
	}
	shut := p.Shut
	p.Shut = func(name string) (closeagent.ShutResult, error) {
		r, err := shut(name)
		w.shut = r
		return r, err
	}
	wait, waitErr := stateLockWait()
	writer := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock: c.stateLockAs(waitErr, holder), Wait: wait, CheckKeys: true}
	keep := w.keepDeps(p, writer)
	return closeagent.CloseDeps{
		Panes: p, Builds: builds, Writer: writer, GoalOn: c.frame.setting(closeGoalKey) != closeGoalOff,
		StepUpPartway: partway, StepUpBusy: busy,
		Keep: keep.Keep, BackToReady: keep.BackToReady, Busy: keep.Busy, Held: w.held,
		ImpossibleStory: func(slug, prs string, listed bool) error {
			return closeArm(c, c.stdout, "_impossible-story", slug, closeListed(listed), prs)
		},
		HeldStory: func(slug, cause, prs string) error { return closeArm(c, c.stdout, "_held-story", slug, cause, prs) },
		EscalateStory: func(slug string, attempt int, prs string) error {
			return closeArm(c, c.stdout, "_escalate-story", slug, strconv.Itoa(attempt), prs)
		},
		RecordIncident: func(name, outcome, slug string) error {
			return closeArm(c, c.stdout, "_record-incident", name, outcome, slug)
		},
		LadderStep: func(slug, trigger string) int { return c.swarm(c.stdout, "_ladder-step", slug, trigger) },
		Out:        c.stdout, Err: c.stderr,
	}, nil
}

// keepDeps fills Keep's, BackToReady's and Busy's deps over p and writer.
func (w *closeWire) keepDeps(p closeagent.Panes, writer frontmatter.Writer) closeagent.KeepDeps {
	c := w.c
	_, money := readerGraphBoards(c, git.Repo{})
	return closeagent.KeepDeps{
		Writer: writer, Money: money, Today: clock.Real().Format(time.DateOnly),
		HeadsGreen:  w.headsGreen,
		ReviewPass:  func(slug, head string) bool { return c.swarm(c.stdout, "_review-pass", slug, head) == 0 },
		ReviewState: w.reviewState,
		Shut: func(slug string) (kept, refused bool, err error) {
			r, err := p.Shut(slug)
			return r != closeagent.ShutClosed, r == closeagent.ShutRefused, err
		},
		Record: func(command, target, outcome string) {
			// record_event never fails the close.
			_ = events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), command, target, outcome)
		},
		Session: p.Session, Herdr: p.Herdr, APIStopped: w.apiStopped, Between: w.between, Epic: w.conductEpic,
		Merge: c.frame.setting(mergeKey), BoardInRepo: c.frame.boardInRepo, Origin: w.origin,
		Gh: gh.Host{Group: true}, Out: c.stdout, Err: c.stderr,
	}
}

// headsGreen is keep_build's `LEAD_FRESH=1 heads_green <urls>`: the _heads-green entry in process, every
// head's CI read fresh within LEAD_PRS_WAIT, once the lead's folder its green file goes in is made. Reads
// it cannot set up are not green, as that entry's die is.
func (w *closeWire) headsGreen(urls []string) int {
	c := w.c
	if dir, err := c.frame.leadDir(); err == nil {
		_ = c.store.MkdirAll(dir) // keep_build's mkdir -p; a green file that cannot be written then says so itself
	}
	wait := c.frame.env[closeLeadWaitVar]
	if wait == "" {
		wait = closeLeadWaitSecs
	}
	d, err := leadHeadsHeads(c, leadHeadsWaitFor(wait), true)
	if err != nil {
		leadHeadsWarn(c, leadHeadsGreenName, err)
		return leadHeadsFailed
	}
	return prqueue.HeadsGreen(d, urls, nil).Code
}

// reviewState is review_state <file> <kept> <urls> through `_review-state`: REVIEW_HELD, the parents the
// story is held under, empty for none.
func (w *closeWire) reviewState(file, kept string, urls []string) (string, error) {
	var out bytes.Buffer
	if err := closeArm(w.c, &out, "_review-state", append([]string{file, kept}, urls...)...); err != nil {
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// held is under_lead_hold <slug> close: the why of the lead's hold on slug and whether it has one, read
// from events.tsv as _hold --why reads it. A log that cannot be read, but for a missing one, is close's
// die.
func (w *closeWire) held(slug string) (string, bool, error) {
	c := w.c
	data, err := c.store.ReadFile(c.frame.project + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, fmt.Errorf(closeHoldUnread, c.frame.eventsLog, holdFailed, slug)
	}
	for _, h := range hold.Leads(data) {
		if h.Slug == slug {
			return h.Why, true, nil
		}
	}
	return "", false, nil
}

// agentPane is agent_field <name> pane_id: the pane of this project's agent called name in herdr's agent
// list, read once per close; none when herdr gives no list.
func (w *closeWire) agentPane(name string) string {
	c := w.c
	if !w.read {
		w.read = true
		w.agents, _ = herdr.Runner{}.Agents(closeHerdrBound)
	}
	own := agentnames.OwnPanes(c.store, c.frame.project+"/"+closeCutState)
	pane, _ := agentnames.Field(w.agents, own, agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return pane
}

// apiStopped is conductor_busy's api_stopped <name> <pane>, its pane agent_field's.
func (w *closeWire) apiStopped(name string) bool {
	return w.c.swarm(io.Discard, "_api-stopped", name, w.agentPane(name)) == 0
}

// between is between_turns <name> <status>, its session upgrade_sid's for the pane agent_field gives.
func (w *closeWire) between(name, status string) bool {
	c := w.c
	pane := w.agentPane(name)
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	return tellCheckBetween(c, herdr.Runner{}, s, w.agents, pane, name, status, false)
}

// conductEpic is conduct_epic through `_conduct-epic`: the epic a conductor is for, backlog for the
// backlog's.
func (w *closeWire) conductEpic(name string) string {
	var out bytes.Buffer
	_ = w.c.swarm(&out, "_conduct-epic", name)
	return strings.TrimRight(out.String(), "\n")
}

// origin is `git -C <project> remote get-url origin`, an error for none.
func (w *closeWire) origin() (string, error) {
	res, err := git.Repo{}.Run(iface.GitCall{Dir: w.c.frame.project, Bound: closeGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err == nil && (res.TimedOut || res.Code != 0) {
		err = errors.New("git gave no origin")
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(res.Stdout, "\n"), nil
}
