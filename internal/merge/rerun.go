package merge

// main_wait's rerun of a red run's failed jobs, and its red line (bin/lib/ci_gate.py:975-979,993-1021,
// 1038-1044), as a type main's loop drives over hostCalls' gh. Nothing runs it yet: until the switch,
// ci_gate.py's copy decides.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// rerunRequested is the status mark gives a run whose rerun started and each red check it made stale.
const rerunRequested = "rerun requested"

// noRun is the run id of a red check whose URL names no Actions run, where Python's ids hold None.
const noRun Int = ""

// rerunOf is what main_wait keeps of one run's rerun (again[i]).
type rerunOf struct {
	id Int
	// attempt is the run's run_attempt when its rerun started, or 1 when that was falsy or the read had
	// no run of that id, as Python's tried.get(i) or 1 has it: any value json.loads gives.
	attempt any
	// names are the run's red checks' names, as Python's str() prints each, and lines their red lines.
	names, lines []string
}

// reruns is main_wait's rerun: what it keeps between reads, and the gh it reruns through. Each run is
// rerun once. Its maps are keyed by pyKey, so ids match by Python's ==, as in its dict and sets.
type reruns struct {
	host hostCalls
	repo string
	secs float64          // the fresh wait a rerun that starts gives, in seconds
	now  func() time.Time // Python's time.time()
	// again is each run asked to rerun, by its id's pyKey.
	again map[string]rerunOf
	// stale is the pyKeys of the html_url and completed_at of each red check a rerun made stale.
	stale map[[2]string]bool
	// going is the pyKey of the id of each run that was not "completed" at the last read mark saw.
	going map[string]bool
	// held is the red lines held at the last read step saw: red, if the wait runs out first.
	held []string
	// missed is the reruns in a row that failed on a transient gh error (rerun_missed).
	missed int
}

// newReruns is the rerun of one wait on repo, through d's gh and clock, with nothing rerun yet.
func newReruns(d Deps, repo string, secs float64) *reruns {
	return &reruns{host: hostCalls{d.Host}, repo: repo, secs: secs, now: d.Now,
		again: map[string]rerunOf{}, stale: map[[2]string]bool{}, going: map[string]bool{}}
}

// mark gives runs and items as main_wait reads them once a rerun started (ci_gate.py:975-979). A run
// asked to rerun reads "rerun requested" until its run_attempt is past the attempt that failed, and a
// red check a rerun made stale does until its html_url or completed_at changes. Each one marked is a
// copy, as Python's dict(r, status=...) makes, with status in its place. It keeps the ids of the runs
// whose status is not "completed" as going.
//
// It fails where Python raises: on a run id, html_url or completed_at that is a list or an object,
// which Python cannot hash, and on a run_attempt Python's <= cannot compare with the attempt kept.
func (r *reruns) mark(runs, items []*Object) ([]*Object, []*Object, error) {
	runs, items = slices.Clone(runs), slices.Clone(items)
	for n, run := range runs {
		k, err := pyKey(pyGet(run, "id"))
		if err != nil {
			return nil, nil, err
		}
		was, asked := r.again[k]
		if !asked {
			continue
		}
		attempt := pyGet(run, "run_attempt")
		if !pyTruthy(attempt) {
			attempt = Int("0")
		}
		if le, err := pyAtMost(attempt, was.attempt); err != nil {
			return nil, nil, err
		} else if le {
			runs[n] = withStatus(run, rerunRequested)
		}
	}
	for n, item := range items {
		k, err := pyKeys(pyGet(item, "html_url"), pyGet(item, "completed_at"))
		if err != nil {
			return nil, nil, err
		}
		if r.stale[[2]string{k[0], k[1]}] {
			items[n] = withStatus(item, rerunRequested)
		}
	}
	r.going = map[string]bool{}
	for _, run := range runs {
		if !isStr(pyGet(run, "status"), "completed") {
			k, _ := pyKey(pyGet(run, "id")) // the loop above has hashed each id
			r.going[k] = true
		}
	}
	return runs, items, nil
}

// withStatus is a copy of o with status set to s.
func withStatus(o *Object, s string) *Object {
	c := &Object{}
	for _, k := range o.keys {
		c.Set(k, o.vals[k])
	}
	c.Set("status", s)
	return c
}

// rerunRead is one read as step takes it: the checks that decide, in by_rule's order once the absent
// rule has run, and the workflow runs, both as mark gave them.
type rerunRead struct{ mine, runs []*Object }

// rerunPoll is what step makes of one read: the deciding checks' waiting lines, judge's and then the
// rerun's; the red line the wait ends on (CI_RED), or "" while it goes on; and the wait's end, as step
// was given it, or secs past the last rerun that started.
type rerunPoll struct {
	rwait []string
	red   string
	end   float64
}

// rerunTurn is one read's red, while step decides it: the read's runs, its red lines and the checks
// behind them, index for index with their run ids, and what step gives back.
type rerunTurn struct {
	runs []*Object
	red  []string
	bad  []*Object
	ids  []Int
	poll rerunPoll
}

// step decides one read's red, as main_wait does (ci_gate.py:993-1021). judge sorts mine. When every
// red check is from an Actions run not yet asked to rerun, the reds wait: held while any of those runs
// has not finished, else each run's failed jobs are rerun (see rerun). Any other red ends the wait,
// its note naming the runs rerun once that are red again and the others whose rerun is under way.
//
// It fails on a red check whose html_url is truthy and not a string, which Python's re.search
// refuses, and as rerun does.
func (r *reruns) step(ctx context.Context, read rerunRead, end float64) (rerunPoll, error) {
	v := judge(read.mine)
	t := &rerunTurn{runs: read.runs, red: v.red, poll: rerunPoll{rwait: v.wait, end: end}}
	for _, c := range read.mine {
		if isStr(pyGet(c, "status"), "completed") && !slices.ContainsFunc(okConclusions, func(ok string) bool {
			return isStr(pyGet(c, "conclusion"), ok)
		}) {
			t.bad = append(t.bad, c)
		}
	}
	for _, c := range t.bad {
		id, err := runOf(c)
		if err != nil {
			return rerunPoll{}, err
		}
		t.ids = append(t.ids, id)
	}
	r.held = nil
	if len(t.red) > 0 && !slices.ContainsFunc(t.ids, func(i Int) bool { return i == noRun || r.asked(i) }) {
		if slices.ContainsFunc(t.ids, r.isGoing) {
			r.held = t.red
			t.poll.rwait = append(t.poll.rwait, suffixed(t.red, ", finishing before its rerun")...)
		} else if err := r.rerun(ctx, t); err != nil {
			return rerunPoll{}, err
		}
		if t.poll.red != "" {
			return t.poll, nil
		}
		t.red = nil
	}
	if len(t.red) > 0 {
		t.poll.red = redLine(t.red, redNotes{
			failed: r.asks(func(i Int) bool { return slices.Contains(t.ids, i) }),
			under:  r.asks(func(i Int) bool { return !slices.Contains(t.ids, i) && r.isGoing(i) }),
		})
	}
	return t.poll, nil
}

// runOf is the id of the Actions run check c's html_url names, by Python's int(), or noRun.
func runOf(c *Object) (Int, error) {
	url := pyGet(c, "html_url")
	if !pyTruthy(url) {
		return noRun, nil
	}
	s, ok := url.(string)
	if !ok {
		return noRun, errors.New("a red check's html_url is not a string, which Python's re.search refuses")
	}
	m := runID.FindStringSubmatch(s)
	if m == nil {
		return noRun, nil
	}
	if digits := strings.TrimLeft(m[1], "0"); digits != "" {
		return Int(digits), nil
	}
	return Int("0"), nil
}

// rerun asks gh to rerun the failed jobs of each of t's runs, in id order, and adds ", rerun" to each
// red line it waits on. A rerun that starts resets missed, keeps the run in again with its red checks,
// gives the wait a fresh secs, and makes those checks stale. A refusal ends the wait red, its note
// naming the refusal and the runs whose rerun is under way. A transient gh error holds the reds and
// stops there, a missed poll; the readTries-th in a row is an Err.
//
// A gh error that is not an Err fails it, as does a red check's completed_at that Python cannot hash.
func (r *reruns) rerun(ctx context.Context, t *rerunTurn) error {
	tried := map[string]any{}
	for _, run := range t.runs {
		k, err := pyKey(pyGet(run, "id"))
		if err != nil {
			return err
		}
		if tried[k] = pyGet(run, "run_attempt"); !pyTruthy(tried[k]) {
			tried[k] = Int("1")
		}
	}
	var started []Int
	for _, i := range sortedIDs(t.ids) {
		_, err := r.host.gh(ctx, "run", "rerun", string(i), "--failed", "--repo", r.repo)
		var failed *Err
		if err != nil && !errors.As(err, &failed) {
			return err
		}
		if err != nil && !transient.MatchString(ghWords(err)) {
			t.poll.red = redLine(t.red, redNotes{
				refused: fmt.Sprintf("A rerun of run %s's failed jobs was refused: %s", i, err),
				under:   r.asks(func(j Int) bool { return slices.Contains(started, j) || r.isGoing(j) }),
			})
			return nil
		}
		if err != nil {
			if r.missed++; r.missed == readTries {
				return errf("%s (%d reruns in a row failed)", err, r.missed)
			}
			r.held = t.red
			t.poll.rwait = append(t.poll.rwait, "a rerun failed: "+err.Error())
			break
		}
		if err := r.started(t, i, tried); err != nil {
			return err
		}
		started = append(started, i)
	}
	t.poll.rwait = append(t.poll.rwait, suffixed(t.red, ", rerun")...)
	return nil
}

// started keeps run i, whose rerun has started, as rerun says.
func (r *reruns) started(t *rerunTurn, i Int, tried map[string]any) error {
	r.missed = 0
	attempt, ok := tried[runKey(i)]
	if !ok {
		attempt = Int("1")
	}
	was := rerunOf{id: i, attempt: attempt}
	var stale [][2]string
	for n, j := range t.ids {
		if j != i {
			continue
		}
		was.names, was.lines = append(was.names, Str(pyGet(t.bad[n], "name"))), append(was.lines, t.red[n])
		k, err := pyKeys(pyGet(t.bad[n], "html_url"), pyGet(t.bad[n], "completed_at"))
		if err != nil {
			return err
		}
		stale = append(stale, [2]string{k[0], k[1]})
	}
	r.again[runKey(i)] = was
	t.poll.end = float64(r.now().UnixNano())/float64(time.Second) + r.secs
	for _, k := range stale {
		r.stale[k] = true
	}
	return nil
}

// ghWords is the text of gh error err after its first ": ", gh's own words, which transient matches.
func ghWords(err error) string {
	parts := strings.SplitN(err.Error(), ": ", 2)
	return parts[len(parts)-1]
}

// asked reports whether run i is in again.
func (r *reruns) asked(i Int) bool {
	_, ok := r.again[runKey(i)]
	return ok
}

// isGoing reports whether run i had not finished at the last read.
func (r *reruns) isGoing(i Int) bool { return r.going[runKey(i)] }

// asks gives the id of each run in again that keep holds, in id order.
func (r *reruns) asks(keep func(Int) bool) []Int {
	var ids []Int
	for _, was := range r.again {
		if keep(was.id) {
			ids = append(ids, was.id)
		}
	}
	return sortedIDs(ids)
}

// runKey is run id i's pyKey.
func runKey(i Int) string {
	k, _ := pyKey(i) // an Int always has one
	return k
}

// sortedIDs gives each of ids once, smallest first. Each is a run id runOf gave: digits, no sign.
func sortedIDs(ids []Int) []Int {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b Int) int { return cmpDigits(string(a), string(b)) })
	return slices.Compact(out)
}

// cmpDigits compares two unsigned whole numbers written in digits with no leading zero.
func cmpDigits(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// suffixed is each of lines with s after it.
func suffixed(lines []string, s string) []string {
	out := make([]string, len(lines))
	for n, l := range lines {
		out[n] = l + s
	}
	return out
}

// redNotes is what a red line may say after its checks: the runs rerun once whose rerun failed too,
// why a rerun was refused, and the runs whose rerun is under way, each list in id order.
type redNotes struct {
	failed  []Int
	refused string
	under   []Int
}

// redLine is ci_gate.py's red_line: "red <checks>", then a second line, "note: <why>", when n says
// anything.
func redLine(red []string, n redNotes) string {
	var why []string
	for _, i := range n.failed {
		why = append(why, fmt.Sprintf("Run %s's failed jobs were rerun once, and the rerun failed too", i))
	}
	if n.refused != "" {
		why = append(why, n.refused)
	}
	for _, i := range n.under {
		why = append(why, fmt.Sprintf("A rerun of run %s's failed jobs is under way", i))
	}
	line := "red " + strings.Join(red, "; ")
	if len(why) > 0 {
		line += "\nnote: " + strings.Join(why, "; ")
	}
	return line
}

// pyAtMost is Python's a <= b on two values json.loads gives. Numbers compare by value, a bool as 0 or
// 1, and strings by code point. Any other pair is an error, as Python's TypeError is, but for two
// lists, which Python compares item by item: GitHub's run_attempt is a number, and this refuses them.
// An Int that is past float64's exact range is compared with a float64 as the nearest float64.
func pyAtMost(a, b any) (bool, error) {
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			return sa <= sb, nil
		}
	}
	na, okA := pyNumber(a)
	nb, okB := pyNumber(b)
	if !okA || !okB {
		return false, fmt.Errorf("cannot compare %s with %s by Python's <=", Repr(a), Repr(b))
	}
	ia, intA := na.(Int)
	ib, intB := nb.(Int)
	if intA && intB {
		return cmpInt(ia, ib) <= 0, nil
	}
	return asFloat(na) <= asFloat(nb), nil
}

// pyNumber is v as a number: a bool as the Int 0 or 1, an Int or a float64 as it is; false for any
// other value.
func pyNumber(v any) (any, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return Int("1"), true
		}
		return Int("0"), true
	case Int, float64:
		return v, true
	}
	return nil, false
}

// asFloat is number n, as pyNumber gives one, as the nearest float64 (an infinity past its range).
func asFloat(n any) float64 {
	if f, ok := n.(float64); ok {
		return f
	}
	f, _ := strconv.ParseFloat(string(n.(Int)), 64) // past the range it gives the infinity
	return f
}

// cmpInt compares two Ints by value.
func cmpInt(a, b Int) int {
	negA, negB := strings.HasPrefix(string(a), "-"), strings.HasPrefix(string(b), "-")
	switch {
	case negA && !negB:
		return -1
	case negB && !negA:
		return 1
	case negA:
		return cmpDigits(string(b[1:]), string(a[1:]))
	}
	return cmpDigits(string(a), string(b))
}
