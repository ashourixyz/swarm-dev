package merge

// The Python ci_gate's main mode, `main <owner/repo> <sha> <base> <pr> <changed> <seconds> <poll> <grace>
// [<cap> [<waits dir>]]`, its last arm (the Python ci_gate's lines 1168-1172): main_ci (:895-918) and
// main_wait's loop (:919-1036), which reads CI on the merge commit until it is green, red, covered
// by a newer merge's wait, or out of time. Each read is mainPoll's read, then reruns' step, then
// mainPoll's verdict (mainpoll.go, rerun.go), and the record of the wait is records.go's. Its gh
// calls come in Python's order: the base's rules once, the expected workflows when first needed,
// then each read's runs, check runs and statuses. The binary's _ci-gate entry runs it.

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func init() { registerMode(mainMode, mainCIMode) }

// Where main's arguments sit after <owner/repo>. Python reads <sha>, <base> and <pr> as they are,
// int() of <changed>, float() of <seconds>, <poll> and <grace>, then <cap> and <waits dir>, each
// optional.
const (
	mainChangedArg = 3
	mainFloatArgs  = 3 // <seconds> <poll> <grace>, after <changed>
	mainCapArg     = mainChangedArg + mainFloatArgs + 1
	mainWaitsArg   = mainCapArg + 1
)

// mainCI is one run of main: its arguments, and what it works through.
type mainCI struct {
	d                      Deps
	h                      hostCalls
	repo, sha, base, n     string
	changed                Int
	secs, poll, grace, cap float64
	waits                  string // the records folder, "" for none
}

// mainCIMode is the Python ci_gate's last arm: main_ci's code and message, the message printed as one
// print() prints it. A missing argument, or one int() or float() refuses, is the error of the first
// that fails, in Python's order, before any gh call. An empty <cap> is none, so the reads never space
// out past <poll>.
func mainCIMode(d Deps, repo string, args []string) (int, error) {
	if len(args) <= mainChangedArg {
		return 0, errors.New(indexOut)
	}
	changed, err := pyInt(args[mainChangedArg])
	if err != nil {
		return 0, err
	}
	var f [mainFloatArgs]float64
	for i := range f {
		if len(args) <= mainChangedArg+1+i {
			return 0, errors.New(indexOut)
		}
		if f[i], err = pyFloatStr(args[mainChangedArg+1+i]); err != nil {
			return 0, err
		}
	}
	m := &mainCI{d: d, h: hostCalls{d.Host}, repo: repo, sha: args[0], base: args[1], n: args[2], changed: Int(changed),
		secs: f[0], poll: f[1], grace: f[2], cap: f[1]}
	if len(args) > mainCapArg && args[mainCapArg] != "" {
		if m.cap, err = pyFloatStr(args[mainCapArg]); err != nil {
			return 0, err
		}
	}
	if len(args) > mainWaitsArg {
		m.waits = args[mainWaitsArg]
	}
	code, msg, err := m.run()
	if err != nil {
		return 0, err
	}
	printLine(d, msg)
	return code, nil
}

// run is the Python ci_gate's main_ci: the wait, with no record of it when there is no records folder, else
// inside records.go's recorded, which writes this wait's record first and removes it once the wait
// ends.
func (m *mainCI) run() (int, string, error) {
	if m.waits == "" {
		return m.wait(nil)
	}
	var code int
	var msg string
	var err error
	mine := &waitRecord{repo: m.repo, base: m.base, sha: m.sha, pr: m.n, pid: m.d.Pid}
	mainWaits{st: m.d.Store, host: m.h, dir: m.waits}.recorded(mine, m.d.Stderr, func(s *sharedWait) {
		code, msg, err = m.wait(s)
	})
	return code, msg, err
}

// now is Python's time.time().
func (m *mainCI) now() float64 { return epochSeconds(m.d.Now()) }

// mainLeft is what main_wait keeps from its last read that worked, for the read that fails after it
// and for the timeout: what it read (ci_state, for nextPoll), the runs not finished, the required
// checks with no run, and the reds whose rerun has not finished.
type mainLeft struct {
	state  []ciRow
	going  map[string]bool
	absent []string
	known  []knownRed
}

// wait is the Python ci_gate's main_wait. It reads base's required checks once, warning on stderr when any
// part cannot be read, so every check counts. Then it reads until a read decides (mainPoll's read,
// reruns' step and verdict): ok (CI_OK), red (CI_RED), or, with shared, covered once the expected
// workflows are read and a newer merge's live wait covers this one (CI_COVERED). A read that fails
// on an Err is a missed read, and the readTries-th in a row is an Err. Once the time is up it is
// red when a red is held for its rerun or a rerun has not cleared one, else a timeout naming what it
// waited on and each required check with no run. Between reads it sleeps nextPoll's gap, or the time
// left when that is shorter.
func (m *mainCI) wait(shared *sharedWait) (int, string, error) {
	ctx := cigateContext(m.d)
	start := m.now()
	end := start + m.secs
	req, why, err := m.h.required(ctx, m.repo, m.base)
	if err != nil {
		return 0, "", err
	}
	if why != "" {
		_, _ = fmt.Fprintf(m.d.Stderr, "warning: could not read %s's required checks (%s), so every check counts\n", m.base, why)
	}
	p := &mainPoll{sha: m.sha, base: m.base, req: req, unread: why, settled: start + pyMin(m.grace, m.secs)}
	rr := p.newReruns(m.d, m.repo, m.secs)
	pace, interval := mainPace{poll: m.poll, cap: m.cap}, m.poll
	var before []ciRow
	var left mainLeft
	ahead, wantRead, missed := map[string]bool{}, false, 0
	for {
		if shared != nil && wantRead {
			r, err := shared.waits.covering(ctx, shared.mine, ahead)
			if err != nil {
				return 0, "", err
			}
			if r != nil {
				sha, _ := r.Get("sha")
				pr, _ := r.Get("pr")
				return ciCovered, fmt.Sprintf("covered %s %s", Str(sha), Str(pyOr(pr, "-"))), nil
			}
		}
		runs, items, err := m.ciRead(ctx, shared, &wantRead, p)
		var wait []string
		now := before
		var gone *Err
		switch {
		case errors.As(err, &gone):
			if missed++; missed == readTries {
				return 0, "", errf("%s (%d reads in a row failed)", err, missed)
			}
			wait = []string{"a read failed: " + err.Error()}
		case err != nil:
			return 0, "", err
		default:
			missed = 0
			code, msg, lines, err := m.judged(ctx, p, rr, runs, items, &end, &left)
			if err != nil || code != mainGoesOn {
				return code, msg, err
			}
			wait, now = lines, left.state
		}
		if m.now() >= end {
			return m.timedOut(p, rr, wait, left)
		}
		interval, before = pace.nextPoll(interval, before, now), now
		d, err := sleepLength(pyMax(0, pyMin(interval, end-m.now())))
		if err != nil {
			return 0, "", err
		}
		m.d.Sleep(d)
	}
}

// ciRead is the part of a read that may miss, as main_wait's try has it: the expected workflows,
// read the first time only and then kept, in shared's record too, and the commit's runs and checks.
func (m *mainCI) ciRead(ctx context.Context, shared *sharedWait, wantRead *bool, p *mainPoll) (runs, items []*Object, err error) {
	if !*wantRead {
		want, err := m.h.expected(ctx, expectCall{repo: m.repo, sha: m.sha, base: m.base, n: m.n, changed: m.changed})
		if err != nil {
			return nil, nil, err
		}
		p.want, *wantRead = want, true
		if shared != nil {
			// covering reads it, record or not: a wait with no record of its own still waits alone.
			shared.keepWant(want)
		}
	}
	return m.h.ciItems(ctx, m.repo, m.sha, requiredRead{checks: p.req, why: p.unread})
}

// judged is what one read that worked decides: a code and message that end the wait, or mainGoesOn
// and the lines it waits on. It moves end when a rerun starts, and keeps in left what the timeout and
// the next read need.
func (m *mainCI) judged(ctx context.Context, p *mainPoll, rr *reruns, runs, items []*Object, end *float64,
	left *mainLeft) (int, string, []string, error) {
	r, err := p.read(runs, items, m.now())
	if err != nil {
		return 0, "", nil, err
	}
	left.going, left.absent, left.state = r.going, r.absent, r.state
	step, err := rr.step(ctx, r, *end)
	switch {
	case err != nil:
		return 0, "", nil, err
	case step.refused != "":
		return ciRed, step.refused, nil, nil
	}
	*end = step.end
	v, err := p.verdict(r, m.now())
	switch {
	case err != nil:
		return 0, "", nil, err
	case v.code == ciRed:
		return ciRed, redLine(v.red, redNotes{failed: v.failed, under: v.under}), nil, nil
	case v.code == ciOK:
		return ciOK, v.ok, nil, nil
	}
	left.known = v.known
	return mainGoesOn, "", v.wait, nil
}

// timedOut is main_wait's end once the time is up. A red held for its rerun, or one a rerun has not
// cleared, is red, its note naming each rerun still under way: those of the uncleared reds, and each
// rerun run not finished. Else it is the timeout, naming what the last read waited on and each
// required check with no run.
func (m *mainCI) timedOut(p *mainPoll, rr *reruns, wait []string, left mainLeft) (int, string, error) {
	if len(rr.held) > 0 || len(left.known) > 0 {
		red := append([]string{}, rr.held...)
		under := map[string]rerunMade{} // a set, for sortedRuns to sort as Python's sorted() does
		for _, k := range left.known {
			red, under[k.run] = append(red, k.line), rerunMade{}
		}
		for k := range left.going {
			if _, rerun := p.again[k]; rerun {
				under[k] = rerunMade{}
			}
		}
		return ciRed, redLine(red, redNotes{under: sortedRuns(under)}), nil
	}
	for _, c := range left.absent {
		wait = append(wait, fmt.Sprintf("%s (required, no run on %s)", c, cutRunes(m.sha, shortSHA)))
	}
	return ciTimeout, "timeout (" + strings.Join(wait, "; ") + ")", nil
}
