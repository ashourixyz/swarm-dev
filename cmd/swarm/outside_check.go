package main

// outside_check.go is _outside-check: the check of one project that runs outside any Claude session, from the
// scheduler's job. It tells the user that the project's lead has stopped (internal/outsidecheck), and, while no
// wait --lead runs, what waits on them, through lead_notify.go's step and its record, so each wait is told once
// whoever sends it.
//
// What it reads goes by whether a wait --lead runs:
//
//   - One runs and the lead is there: the lead file, ps and that run's last poll. No list, herdr, git or gh.
//   - One runs and the lead is gone: the list too, but for GitHub, only to tell whether anything waits. That run
//     sends the list, so the check sends the lead's item alone.
//   - None runs: the whole list, its new PRs checked on GitHub as the step checks them.
//
// It starts no session, wait --lead or agent, and never merges, answers or stops anything.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/notify"
	"github.com/redscaresu/swarm-dev/internal/outsidecheck"
)

const outsideCheckEntry = "_outside-check"

// outsideCheckBound is how long a run's reads have in all. With the desktop's 5 s and the lock's 10 s it is
// inside the minute the job has.
const outsideCheckBound = 30 * time.Second

// The events.tsv line of a run that posted: its command, its target, and what its outcome calls the kinds.
const (
	outsideCheckEvent  = "outside-check"
	outsideCheckTarget = "-"
	outsideCheckGone   = "lead-gone"
	outsideCheckQuiet  = "lead-quiet"
	outsideCheckWaits  = "waits"
)

func init() {
	register(outsideCheckEntry, entry{needsFrame: true, run: outsideCheckCmd})
}

// outsideCheckCmd is the entry. It takes no argument and prints nothing, but for what went wrong on stderr, and
// then exits 1: what could be read was sent all the same.
func outsideCheckCmd(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "usage: swarm.sh "+outsideCheckEntry)
	}
	ctx, stop := signalsReportCatch(context.Background(), func() {}, os.Exit)
	defer stop()
	c.ctx = ctx
	w, err := newLeadWaitWire(c, nil)
	if err != nil {
		return c.die(1, outsideCheckEntry+": "+err.Error())
	}
	if err := outsideCheckRun(ctx, w); err != nil {
		return c.die(1, outsideCheckEntry+": "+strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	return 0
}

// outsideCheckRun is one check, and its events.tsv line when it posted.
func outsideCheckRun(ctx context.Context, w *leadWaitWire) error {
	var failed error
	posted, err := w.notifyStep(ctx, outsideCheckBound, func(s *statusWire) (leadNotifyList, bool) {
		o := &outsideCheck{w: w, s: s}
		l, send, err := o.pick()
		failed = err
		return l, send
	})
	if len(posted) > 0 {
		err = errors.Join(err, w.log.Append(clock.Real(), outsideCheckEvent, outsideCheckTarget, outsideCheckOutcome(posted)))
	}
	return errors.Join(failed, err)
}

// outsideCheckOutcome says what a post named and how many of each: `ok (lead-quiet 1, waits 12)`.
func outsideCheckOutcome(posted notify.Posted) string {
	waits := 0
	for kind, n := range posted {
		if kind != notify.LeadGone && kind != notify.LeadQuiet {
			waits += n
		}
	}
	var said []string
	for _, of := range []struct {
		name string
		n    int
	}{{outsideCheckGone, posted[notify.LeadGone]}, {outsideCheckQuiet, posted[notify.LeadQuiet]}, {outsideCheckWaits, waits}} {
		if of.n > 0 {
			said = append(said, fmt.Sprintf("%s %d", of.name, of.n))
		}
	}
	return "ok (" + strings.Join(said, ", ") + ")"
}

// outsideCheck is one run's reads over s, each made at most once and only when it is asked for.
type outsideCheck struct {
	w *leadWaitWire
	s *statusWire

	asked     bool // herdr was asked: w.list and w.listed hold its agents, and agentsErr why there are none
	agentsErr error
	made      bool // the list was made
	list      leadNotifyList
}

// pick is what the run sends, or false for nothing: in the first run that finds the lead gone. The error says
// what of the lead, or of the wait --lead, could not be read.
func (o *outsideCheck) pick() (leadNotifyList, bool, error) {
	f := o.w.c.frame
	runner := herdr.Runner{Ctx: o.s.c.ctx}
	command := func(pid int) (string, error) { return runner.PidCommand(pid, nextNowaitPsBound) }
	rep, err := outsidecheck.Lead(outsidecheck.LeadDeps{
		File: o.w.notifyFile(), State: o.w.state, Ps: nextLeadPs(o.s.c), Command: command,
		Agents: o.agents, Waits: o.waits,
	})
	if rep.Hold {
		return leadNotifyList{}, false, err
	}
	// One that could not be told counts as none: the record keeps both senders from telling a wait twice.
	watched, runErr := next.NoWaitRunning(next.NoWaitDeps{Store: o.w.c.store, PidFile: f.project + nextNowaitPidFile, Command: command})
	err = errors.Join(err, runErr)
	lead := leadNotifyList{items: rep.Items, kinds: rep.Kinds}
	if watched {
		return lead, true, err
	}
	l := o.all()
	return leadNotifyList{items: slices.Concat(lead.items, l.items), kinds: slices.Concat(lead.kinds, l.kinds)}, true, err
}

// agents is herdr's agent list. herdr answers outside a pane too, and the list starts no server.
func (o *outsideCheck) agents() ([]byte, error) {
	if !o.asked {
		o.asked = true
		list, err := herdr.Runner{Ctx: o.s.c.ctx}.ServedAgents(o.w.env.listWait)
		if errors.Is(err, herdr.ErrNoServer) {
			err = outsidecheck.ErrNoHerdr
		}
		o.w.list, o.w.listed, o.agentsErr = list, err == nil, err
	}
	return o.w.list, o.agentsErr
}

// waits is the list as outsidecheck.Lead takes it: an error is a board not read.
func (o *outsideCheck) waits() ([]notify.Item, error) {
	l := o.all()
	if !slices.Contains(l.kinds, next.WaitMerge) {
		return l.items, errors.New("the board was not read")
	}
	return l.items, nil
}

// all is everything that waits on the user, and the kinds whose every read worked.
func (o *outsideCheck) all() leadNotifyList {
	if o.made {
		return o.list
	}
	o.made = true
	_, _ = o.agents() // with no list the questions and the logins are not read, and keep their records
	stops, ok := o.w.notifyStops(outsideCheckEntry)
	for _, it := range stops {
		if it.Kind == notify.Question { // the record's logins are as old as the last poll: waits' own read follows
			o.list.items = append(o.list.items, it)
		}
	}
	if ok {
		o.list.kinds = append(o.list.kinds, notify.Question)
	}
	logins, ok := o.logins()
	rows, err := loginFileRead(o.w.c) // as they stand: the scheduler's environment is no builder's, so a check here says nothing
	kept, keptRead := o.w.notifyLogins(outsideCheckEntry, rows, err)
	logins = append(logins, kept...)
	if ok && keptRead { // one kind from two sources
		o.list.kinds = append(o.list.kinds, notify.Login)
	}
	board, kinds := leadNotifyBoard(o.s)
	o.list.items = slices.Concat(o.list.items, logins, board)
	o.list.kinds = append(o.list.kinds, kinds...)
	return o.list
}

// logins is swarm.sh waits' own read of the agents stopped on an expired login, as items, and whether it worked.
func (o *outsideCheck) logins() ([]notify.Item, bool) {
	if !o.w.listed {
		return nil, false
	}
	o.s.waitsLogins(string(o.w.list))
	var out []notify.Item
	for _, r := range o.s.logins {
		if r.Said { // the one row that says why the logins were not read
			return nil, false
		}
		agent, _, _ := strings.Cut(strings.TrimPrefix(r.Text, statusWaitsLogin), ", ")
		out = append(out, notify.Item{Kind: notify.Login, Slug: agent, Link: strings.TrimPrefix(r.Link, "pane ")})
	}
	return out, true
}
