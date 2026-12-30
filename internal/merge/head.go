package merge

// The Python ci_gate's head mode: its arm (the Python ci_gate's lines 1091-1100) and head_expected's judging of the
// expected workflows' runs (:687-699), over checks (reads.go) and headWant (expected.go). head is the
// mode most callers use: wait-pr, the review agent and the lead's heads pass.
// The binary's _ci-gate entry runs it.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

func init() { registerMode("head", headMode) }

// head's exits beside 0, green: a check red, or none red and one still waiting.
const (
	headRed     = 1
	headWaiting = 2
)

// notWaited starts the note line of head's that names each workflow whose triggers were not read.
const notWaited = "not waited on: "

// headMode is the Python ci_gate's head arm, `head <owner/repo> <sha> [<base> <pr> <changed> [<memo>]]`:
// sha's check runs and statuses as checks judges them, with a run needed. Given <base> and the rest,
// and with no check red, it judges the expected workflows' runs too (headExpected). A red head is red
// whatever has run, so the expected workflows are read only when nothing is red. It prints the red
// and waiting lines, or the passes when there are none, joined by "; ". When a workflow's triggers
// were not read, a line after them names them: "not waited on: <workflows>". When a workflow whose
// types skip synchronize has no run on sha, a line after that names it: "not run on <short sha>:
// <path> (its types skip synchronize)". Neither changes the exit. It exits headRed when a line
// is red, headWaiting when one waits, else 0. The bare `head <owner/repo> <sha>` is the form
// gate mode (gate.go) judges in a bounded number of reads.
func headMode(d Deps, repo string, args []string) (int, error) {
	if len(args) == 0 {
		return 0, errors.New(indexOut)
	}
	ctx, h, sha := cigateContext(d), hostCalls{d.Host}, args[0]
	v, _, err := h.checks(ctx, checkCall{repo: repo, sha: sha})
	if err != nil {
		return 0, err
	}
	var notes []string
	if len(args) > 1 && len(v.red) == 0 {
		var red, wait []string
		if red, wait, notes, err = h.headExpected(ctx, d.Store, headCall{repo: repo, sha: sha, args: args[1:]}); err != nil {
			return 0, err
		}
		v.red, v.wait = append(v.red, red...), append(v.wait, wait...)
	}
	return headVerdict(d, v, notes), nil
}

// headVerdict prints head's lines for v, the red and waiting lines or else the passes, joined by
// "; ", then each of notes on a line of its own (headExpected's). It returns head's exit for them:
// headRed when a line is red, headWaiting when one waits, else 0. head and poll print their verdicts
// by it.
func headVerdict(d Deps, v verdict, notes []string) int {
	lines := slices.Concat(v.red, v.wait)
	if len(lines) == 0 {
		lines = v.ok
	}
	printLine(d, strings.Join(lines, "; "))
	for _, n := range notes {
		printLine(d, n)
	}
	switch {
	case len(v.red) > 0:
		return headRed
	case len(v.wait) > 0:
		return headWaiting
	}
	return 0
}

// headExpected is the Python ci_gate's head_expected: head's red and waiting lines for the workflows headWant
// expects, and the note lines to print after them: "not waited on: <lines>" for those whose triggers
// were not read, then the not-run line (expectedNotRun) for those whose types skip synchronize. With
// none expected or skipped, it reads no runs. Else it reads sha's workflow runs (shaRuns), or takes
// c.runs when c.runsRead is set, and judges each expected workflow by its newest pull_request run
// (expectedRuns). With none expected, a runs read gh fails (an Err) does not change the verdict: the
// note says the skipped workflows were not checked (expectedUnchecked), and the error is dropped.
func (h hostCalls) headExpected(ctx context.Context, st iface.Store, c headCall) (red, wait, notes []string, err error) {
	want, unread, skipped, err := h.headWant(ctx, st, c)
	if len(unread) > 0 {
		notes = []string{notWaited + strings.Join(unread, "; ")}
	}
	if err != nil || (len(want) == 0 && len(skipped) == 0) {
		return nil, nil, notes, err
	}
	runs := c.runs
	if !c.runsRead {
		var failed *Err
		if runs, err = h.shaRuns(ctx, c.repo, c.sha); len(want) == 0 && errors.As(err, &failed) {
			return nil, nil, append(notes, expectedUnchecked(skipped, c.sha, failed)), nil
		}
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if red, wait, err = expectedRuns(want, c.sha, runs); err != nil {
		return nil, nil, nil, err
	}
	notRun, err := expectedNotRun(skipped, c.sha, runs)
	if notRun != "" {
		notes = append(notes, notRun)
	}
	return red, wait, notes, err
}

// expectedRuns judges each workflow of want, in order, by its newest pull_request run among runs
// (newestPRRuns). With no such run it waits, as "<path> (no run on <short sha>)". A run not finished
// waits, and one that finished other than green is red, check run or not, as judge has it with the
// workflow's path as the run's name.
func expectedRuns(want []string, sha string, runs []*Object) (red, wait []string, err error) {
	newest, err := newestPRRuns(runs)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range want {
		r, ok := newest[p]
		if !ok {
			wait = append(wait, fmt.Sprintf("%s (no run on %s)", p, cutRunes(sha, shortSHA)))
			continue
		}
		v := judge([]*Object{withField(r, "name", p)})
		red, wait = append(red, v.red...), append(wait, v.wait...)
	}
	return red, wait, nil
}

// newestPRRuns is each workflow's newest pull_request run, keyed by its file (runPath). The newest is
// the run with the highest id, and of two with one id the later in runs, as head_expected's >= has
// it. A missing or falsy id counts as 0. A run on another event is not the PR's (a push run on the
// same commit). A run a newer one replaced (after a reopen, or a newer run) is over. runPath reads
// every run, a push run too, as Python's loop calls run_path first: a path it cannot split ends the
// run there.
func newestPRRuns(runs []*Object) (map[string]*Object, error) {
	newest := map[string]*Object{}
	for _, r := range runs {
		p, err := runPath(r)
		if err != nil {
			return nil, err
		}
		if !isStr(pyGet(r, "event"), prEvent) {
			continue
		}
		var held any = Int("0")
		if o, ok := newest[p]; ok {
			held = pyOr(pyGet(o, "id"), Int("0"))
		}
		later, err := idAtLeast(pyOr(pyGet(r, "id"), Int("0")), held)
		if err != nil {
			return nil, err
		}
		if later {
			newest[p] = r
		}
	}
	return newest, nil
}

// idAtLeast is Python's a >= b on two run ids, each an int, a bool or a float as json.loads gives it.
// Two ints, a bool as 0 or 1, compare exactly at any size. With a float on either side, both compare
// as float64s, exact up to 2**53, and a NaN is never at least another. Any other id is an error that
// is not an Err, as Python's TypeError is not one: GitHub gives a run's id as an int.
func idAtLeast(a, b any) (bool, error) {
	ia, okA := wholeInt(a)
	ib, okB := wholeInt(b)
	if okA && okB {
		return intCmp(ia, ib) >= 0, nil
	}
	fa, okA := pyFloat(a)
	fb, okB := pyFloat(b)
	if !okA || !okB {
		return false, fmt.Errorf("'>=' is not supported between the run ids %s and %s", Repr(a), Repr(b))
	}
	return fa >= fb, nil
}

// wholeInt is v as an Int when Python's isinstance(v, int) is true of it: an Int, or a bool as 0 or 1.
func wholeInt(v any) (Int, bool) {
	switch v := v.(type) {
	case Int:
		return v, true
	case bool:
		return map[bool]Int{false: "0", true: "1"}[v], true
	}
	return "", false
}

// intCmp compares two Ints as Python compares ints: -1, 0 or 1 as a is less than, equal to or more
// than b. An Int has no leading zero and "0" for -0, so a longer run of digits is the larger size.
func intCmp(a, b Int) int {
	negA, negB := strings.HasPrefix(string(a), "-"), strings.HasPrefix(string(b), "-")
	switch {
	case negA && !negB:
		return -1
	case negB && !negA:
		return 1
	}
	size := cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(string(a), string(b)))
	if negA {
		return -size
	}
	return size
}

// withField is a copy of r whose key is v, as Python's dict(r, key=v) makes it: in key's place when r
// has it, else as the last key.
func withField(r *Object, key string, v any) *Object {
	c := &Object{}
	for _, k := range r.keys {
		c.Set(k, r.vals[k])
	}
	c.Set(key, v)
	return c
}
