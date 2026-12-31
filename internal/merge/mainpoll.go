package merge

// One read of main_wait's wait for CI on the merge commit (the Python ci_gate's lines 974-994 and :1020-1030),
// with ci_state and next_poll (:828-839), and the helpers the read splits its runs and checks by:
// is_req and by_rule (:805-826) and run_path (:662-664). main_wait's loop reads the commit's runs and
// checks, calls read, runs its rerun on what read gives, then calls verdict. The binary's _ci-gate entry runs it.

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// rerunRequested is the status a run, or a check, that a rerun made stale reads until it changes.
const rerunRequested = "rerun requested"

// mainGoesOn is mainEnd's code when the read ends nothing: main_wait reads again, or times out.
const mainGoesOn = -1

// rerunMade is one run main_wait has rerun, as the Python ci_gate's again holds it: the attempt that went red
// (the run's run_attempt as read, or 1), and the names (as str() gives them) and red lines of its
// checks that were red then, in the same order.
type rerunMade struct {
	attempt    any
	names, red []string
}

// mainPoll is what main_wait keeps between reads that one read's verdict depends on. again holds the
// runs it has rerun, by runKey of the run id, and stale the checks those reruns made stale, by
// staleKey: each reads rerunRequested until the run's new attempt or the check's new result shows.
type mainPoll struct {
	sha, base string
	req       []requiredCheck // the checks base requires; with none, every check counts
	unread    string          // why those could not be read, "" when they were
	want      []string        // the expected push workflows
	settled   float64         // when grace is over, in time.time()'s seconds
	again     map[string]rerunMade
	stale     map[[2]string]bool
}

// mainRead is what one read gives main_wait's rerun and verdict. bad holds the deciding checks that
// went red, in red's order, and ids each one's Actions run (runKey), "" when its URL names none.
type mainRead struct {
	state                  []ciRow // ci_state, of the runs and checks as read, for nextPoll
	runs, items            []*Object
	going                  map[string]bool // the runs not finished, by runKey
	bad                    []*Object
	ids                    []string
	absent                 []string // the required checks with no run, as %s prints each
	red, rwait, wait, warn []string
}

// read judges one read of the commit's workflow runs and checks, as main_wait's lines 974-994 do. A run
// or check a rerun made stale reads rerunRequested. When base requires checks, only they decide (red
// and rwait), and the rest are warn and wait lines. A deciding check that passed in a run with a newer
// run of its workflow still going waits too (superseded), which Python's main_wait did not do. Until each required check has a run, a warn is a
// wait line, held. Once every expected push workflow has finished, or grace is over with none
// expected, a required check with no run never gets one, so every check decides. An expected workflow
// with no run waits as "<path> (no run on <sha>)". A value Python's hashing, re or split refuses is an
// error that is not an Err, as Python's TypeError and AttributeError are not ones.
func (p *mainPoll) read(runs, items []*Object, now float64) (*mainRead, error) {
	r := &mainRead{state: ciState(runs, items), going: map[string]bool{}}
	var err error
	if r.runs, err = p.markRuns(runs); err != nil {
		return nil, err
	}
	if r.items, err = p.markItems(items); err != nil {
		return nil, err
	}
	for _, run := range r.runs {
		if k, ok, _ := idKey(pyGet(run, "id")); ok && !isStr(pyGet(run, "status"), "completed") {
			r.going[k] = true
		}
	}
	mine, rest, absent, err := byRule(p.req, r.runs, r.items)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(r.runs))
	for i, run := range r.runs {
		if paths[i], err = runPath(run); err != nil {
			return nil, err
		}
	}
	if len(absent) > 0 && (len(p.want) > 0 || now >= p.settled) && p.wantFinished(r.runs, paths) {
		mine, rest = slices.Concat(r.items, r.runs), nil
	}
	decide, others := judge(mine), judge(rest)
	held, err := p.superseded(mine, r.runs, paths, r.going)
	if err != nil {
		return nil, err
	}
	r.absent, r.red, r.rwait, r.wait, r.warn = absent, decide.red, slices.Concat(decide.wait, held), others.wait, others.red
	if len(absent) > 0 {
		for _, w := range r.warn {
			r.wait = append(r.wait, w+", held until every required check has a run")
		}
		r.warn = nil
	}
	for _, w := range p.want {
		if !slices.Contains(paths, w) {
			r.wait = append(r.wait, fmt.Sprintf("%s (no run on %s)", w, cutRunes(p.sha, shortSHA)))
		}
	}
	for _, c := range mine {
		if isStr(pyGet(c, "status"), "completed") && !isOK(pyGet(c, "conclusion")) {
			id, err := runOf(c)
			if err != nil {
				return nil, err
			}
			r.bad, r.ids = append(r.bad, c), append(r.ids, id)
		}
	}
	return r, nil
}

// superseded gives a wait line for each deciding check in mine that passed in an Actions run while a
// newer run of the same workflow file on the commit is still going. A merge queue's run and the push
// run after it both report a job of that name on the same commit. A job that waits on others (the
// required go-checks, which needs every go-checks-shard) gets its push check run only when those end.
// Until then the queue's green one would answer the required check, and a shard that fails in the push
// run would show only as a red check the base does not require. paths are runs' files (runPath).
func (p *mainPoll) superseded(mine, runs []*Object, paths []string, going map[string]bool) ([]string, error) {
	file := map[string]string{}
	for i, run := range runs {
		if k, ok, _ := idKey(pyGet(run, "id")); ok && paths[i] != "" {
			file[k] = paths[i]
		}
	}
	var held []string
	for _, c := range mine {
		if !isStr(pyGet(c, "status"), "completed") || !isOK(pyGet(c, "conclusion")) {
			continue
		}
		id, err := runOf(c)
		if err != nil {
			return nil, err
		}
		path, known := file[id]
		if !known {
			continue
		}
		for _, k := range sortedRuns(going) {
			if file[k] == path && runCmp(k, id) > 0 {
				held = append(held, fmt.Sprintf("%s (%s), held until %s's newer run %s on %s finishes",
					Str(pyGet(c, "name")), Str(pyGet(c, "conclusion")), path, k, cutRunes(p.sha, shortSHA)))
				break
			}
		}
	}
	return held, nil
}

// wantFinished reports whether every expected workflow has a finished run among runs, whose paths
// (runPath) are paths.
func (p *mainPoll) wantFinished(runs []*Object, paths []string) bool {
	for _, w := range p.want {
		finished := false
		for i, r := range runs {
			if paths[i] == w && isStr(pyGet(r, "status"), "completed") {
				finished = true
				break
			}
		}
		if !finished {
			return false
		}
	}
	return true
}

// markRuns gives runs with each run main_wait has rerun marked rerunRequested while its run_attempt
// (0 when falsy) is no later than the attempt that went red.
func (p *mainPoll) markRuns(runs []*Object) ([]*Object, error) {
	out := slices.Clone(runs)
	for i, r := range runs {
		k, ok, err := idKey(pyGet(r, "id"))
		if err != nil {
			return nil, err
		}
		made, rerun := p.again[k]
		if !ok || !rerun {
			continue
		}
		attempt := pyGet(r, "run_attempt")
		if !pyTruthy(attempt) {
			attempt = Int("0")
		}
		if le, err := pyLE(attempt, made.attempt); err != nil {
			return nil, err
		} else if le {
			out[i] = marked(r)
		}
	}
	return out, nil
}

// markItems gives items with each check a rerun made stale marked rerunRequested.
func (p *mainPoll) markItems(items []*Object) ([]*Object, error) {
	out := slices.Clone(items)
	for i, r := range items {
		k, err := staleKey(r)
		if err != nil {
			return nil, err
		}
		if p.stale[k] {
			out[i] = marked(r)
		}
	}
	return out, nil
}

// mainEnd is what verdict makes of a read once main_wait's rerun has run on it. With ciRed, red is
// red_line's checks, failed the reruns that went red again and under those still going. With
// mainGoesOn, wait is the rerun's wait lines, then the read's, and known the reds whose rerun has not
// finished, which are red if the wait runs out first.
type mainEnd struct {
	code               int
	ok                 string
	red, failed, under []string
	wait               []string
	known              []knownRed
}

// knownRed is a red check a rerun of run (runKey) has not cleared yet.
type knownRed struct{ run, line string }

// verdict ends the read as main_wait's lines 1020-1030 do. A red that the rerun left is ciRed. Else it
// is ciOK when nothing the rerun did waits and either every required check has a run or nothing waits
// and there are expected workflows or grace is over. ok's message is "ok", a warning line for each red
// check base does not require, and a flaky line (flaky <run> <attempt that failed> <its red checks>)
// for each rerun whose red checks have all gone green.
func (p *mainPoll) verdict(r *mainRead, now float64) (mainEnd, error) {
	reruns := sortedRuns(p.again)
	if len(r.red) > 0 {
		end := mainEnd{code: ciRed, red: r.red}
		for _, k := range reruns {
			if slices.Contains(r.ids, k) {
				end.failed = append(end.failed, k)
			} else if r.going[k] {
				end.under = append(end.under, k)
			}
		}
		return end, nil
	}
	green := map[string]bool{}
	for _, c := range slices.Concat(r.items, r.runs) {
		if isStr(pyGet(c, "status"), "completed") && isOK(pyGet(c, "conclusion")) {
			k, err := pyKey(pyGet(c, "name"))
			if err != nil {
				return mainEnd{}, err
			}
			green[k] = true
		}
	}
	rerunning := map[string]bool{}
	for _, c := range r.items {
		if isStr(pyGet(c, "status"), rerunRequested) {
			id, err := runOf(c)
			if err != nil {
				return mainEnd{}, err
			}
			if id != "" {
				rerunning[id] = true
			}
		}
	}
	var known []knownRed
	for _, k := range reruns {
		if rerunning[k] || r.going[k] {
			made := p.again[k]
			for i := range min(len(made.names), len(made.red)) { // Python's zip stops at the shorter
				if !green["s"+made.names[i]] {
					known = append(known, knownRed{run: k, line: made.red[i]})
				}
			}
		}
	}
	if len(r.rwait) == 0 && ((len(p.req) > 0 && len(r.absent) == 0) ||
		(len(r.wait) == 0 && (len(p.want) > 0 || now >= p.settled))) {
		lines := []string{"ok"}
		for _, w := range r.warn {
			lines = append(lines, fmt.Sprintf("warning: %s is red on %s, which does not require it", w, p.base))
		}
		for _, k := range reruns {
			made := p.again[k]
			if slices.ContainsFunc(made.names, func(n string) bool { return !green["s"+n] }) {
				continue
			}
			attempt, err := pyD(made.attempt)
			if err != nil {
				return mainEnd{}, err
			}
			lines = append(lines, fmt.Sprintf("flaky %s %s %s", k, attempt, strings.Join(made.names, "; ")))
		}
		return mainEnd{code: ciOK, ok: strings.Join(lines, "\n")}, nil
	}
	return mainEnd{code: mainGoesOn, wait: slices.Concat(r.rwait, r.wait), known: known}, nil
}

// ciRow is one row of ci_state: a run's or check's id (else its URL, else its name), status and
// conclusion, each as str() prints it.
type ciRow [3]string

// ciState is the Python ci_gate's ci_state: a row for each run, then each check, sorted as Python sorts the
// tuples, so a run that starts or ends changes it. Python compares strings by code point, which is
// Go's byte order on UTF-8. It is never nil, so nextPoll can tell it from no read at all.
func ciState(runs, items []*Object) []ciRow {
	rows := make([]ciRow, 0, len(runs)+len(items))
	for _, r := range slices.Concat(runs, items) {
		rows = append(rows, ciRow{Str(pyOr(pyGet(r, "id"), pyGet(r, "html_url"), pyGet(r, "name"))),
			Str(pyGet(r, "status")), Str(pyGet(r, "conclusion"))})
	}
	slices.SortFunc(rows, func(a, b ciRow) int {
		return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1]), strings.Compare(a[2], b[2]))
	})
	return rows
}

// mainPace is main_wait's spacing of its reads, in seconds: poll at first, and at most cap (never
// under poll).
type mainPace struct{ poll, cap float64 }

// nextPoll is the Python ci_gate's next_poll: the seconds before the next read. It is poll when what was read
// changed since the read before (before is nil when there was none), else twice last, up to cap.
func (p mainPace) nextPoll(last float64, before, now []ciRow) float64 {
	if before == nil || !slices.Equal(before, now) {
		return p.poll
	}
	return pyMin(pyMax(last*2, p.poll), pyMax(p.cap, p.poll))
}

// isReq is the Python ci_gate's is_req: whether check r is one req names, by Python's == on its name, and on
// its app's id (appID) when req binds the check to an app (any but nil, for None, or -1).
func isReq(r *Object, req []requiredCheck) (bool, error) {
	app, err := appID(r)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(req, func(c requiredCheck) bool {
		return pyEq(pyGet(r, "name"), c.context) &&
			(c.app == nil || pyEq(c.app, Int("-1")) || pyEq(c.app, app))
	}), nil
}

// byRule is the Python ci_gate's by_rule: the checks that decide (the required ones; every check, then every
// run, when base requires none), the rest (the checks base does not require, then every run), and the
// required checks no check in items answers, as %s prints each.
func byRule(req []requiredCheck, runs, items []*Object) (mine, rest []*Object, absent []string, err error) {
	if len(req) == 0 {
		return slices.Concat(items, runs), nil, nil, nil
	}
	for _, r := range items {
		is, err := isReq(r, req)
		if err != nil {
			return nil, nil, nil, err
		}
		if is {
			mine = append(mine, r)
		} else {
			rest = append(rest, r)
		}
	}
	// The loop above has read every check's app, so isReq cannot fail here.
	for _, c := range req {
		answered := false
		for _, r := range items {
			if is, _ := isReq(r, []requiredCheck{c}); is {
				answered = true
				break
			}
		}
		if !answered {
			absent = append(absent, Str(c.context))
		}
	}
	return mine, append(rest, runs...), absent, nil
}

// runPath is the Python ci_gate's run_path: a workflow run's file, without the @<ref> a reusable workflow's
// path carries. A path that is neither falsy nor a string is an error, as Python's split fails on it.
func runPath(r *Object) (string, error) {
	path := pyGet(r, "path")
	if !pyTruthy(path) {
		return "", nil
	}
	s, ok := path.(string)
	if !ok {
		return "", errors.New("a workflow run's path is neither a string nor empty, so Python's split fails on it")
	}
	file, _, _ := strings.Cut(s, "@")
	return file, nil
}

// runOf is the Actions run (runKey) that check c's URL names, as RUN_ID.search(c.get("html_url") or
// "") finds it, or "" when it names none. A URL that is neither falsy nor a string is an error, as
// Python's re refuses one.
func runOf(c *Object) (string, error) {
	url := pyGet(c, "html_url")
	if !pyTruthy(url) {
		return "", nil
	}
	s, ok := url.(string)
	if !ok {
		return "", errors.New("a check's html_url is neither a string nor empty, so Python's re cannot search it")
	}
	if m := runID.FindStringSubmatch(s); m != nil {
		return runKey(m[1]), nil
	}
	return "", nil
}

// runKey is the int Python's int() makes of a run id's digits, as its decimal digits.
func runKey(digits string) string {
	return cmp.Or(strings.TrimLeft(digits, "0"), "0")
}

// idKey is the runKey a run id read from JSON matches, as Python's dict and set match an int: an int,
// a whole float or a bool, at or over 0. ok is false for any other id, and a list or an object is an
// error, as Python cannot hash one.
func idKey(id any) (key string, ok bool, err error) {
	k, err := pyKey(id)
	if err != nil {
		return "", false, err
	}
	digits, isInt := strings.CutPrefix(k, "i")
	return digits, isInt && !strings.HasPrefix(digits, "-"), nil
}

// staleKey is the key of check c's (html_url, completed_at), as a rerun makes it stale.
func staleKey(c *Object) ([2]string, error) {
	k, err := pyKeys(pyGet(c, "html_url"), pyGet(c, "completed_at"))
	if err != nil {
		return [2]string{}, err
	}
	return [2]string{k[0], k[1]}, nil
}

// sortedRuns gives a map's runs (runKey) in Python's sorted() order of their ints.
func sortedRuns[V any](byRun map[string]V) []string {
	runs := make([]string, 0, len(byRun))
	for k := range byRun {
		runs = append(runs, k)
	}
	slices.SortFunc(runs, runCmp)
	return runs
}

// runCmp compares two runs (runKey) as their ints compare: a run GitHub made later has the larger id.
func runCmp(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b)) }

// marked is a copy of r whose status is rerunRequested, as Python's dict(r, status=...) makes it.
func marked(r *Object) *Object {
	c := &Object{}
	for _, k := range r.keys {
		c.Set(k, r.vals[k])
	}
	c.Set("status", rerunRequested)
	return c
}

// isOK reports whether conclusion is one judge passes (okConclusions).
func isOK(conclusion any) bool {
	return slices.ContainsFunc(okConclusions, func(ok string) bool { return isStr(conclusion, ok) })
}

// pyOr is Python's a or b or c: the first truthy value, else the last.
func pyOr(vs ...any) any {
	for _, v := range vs[:len(vs)-1] {
		if pyTruthy(v) {
			return v
		}
	}
	return vs[len(vs)-1]
}

// pyEq is Python's == on the values a check's name and app id take: True, 1 and 1.0 are equal, as
// pyKey has them, and a NaN is unequal to itself. A list or an object equals nothing here, where
// Python compares them item by item: GitHub gives neither for a name, a context or an app id.
func pyEq(a, b any) bool {
	if f, ok := a.(float64); ok && math.IsNaN(f) {
		return false
	}
	ka, errA := pyKey(a)
	kb, errB := pyKey(b)
	return errA == nil && errB == nil && ka == kb
}

// pyLE is Python's a <= b on two run attempts, each an int, a float or a bool, compared as float64s,
// which is exact up to 2**53. Any other value is an error, as Python's TypeError is for most. Two
// strings, which Python compares, are an error here too: GitHub gives run_attempt as an int.
func pyLE(a, b any) (bool, error) {
	fa, okA := pyFloat(a)
	fb, okB := pyFloat(b)
	if !okA || !okB {
		return false, fmt.Errorf("'<=' is not supported between the run attempts %s and %s", Repr(a), Repr(b))
	}
	return fa <= fb, nil
}

// pyFloat is v as a float64, when v is a number Python compares: an int, a float or a bool.
func pyFloat(v any) (float64, bool) {
	switch v := v.(type) {
	case Int:
		f, err := strconv.ParseFloat(string(v), 64)
		return f, err == nil || errors.Is(err, strconv.ErrRange)
	case float64:
		return v, true
	case bool:
		return map[bool]float64{false: 0, true: 1}[v], true
	}
	return 0, false
}

// pyD is Python's "%d" % v on a run attempt: an int's digits, a float's whole part, a bool's 0 or 1.
// Any other value, or a float that is infinite or NaN, is an error, as Python's TypeError or
// OverflowError.
func pyD(v any) (string, error) {
	switch v := v.(type) {
	case Int:
		return string(v), nil
	case bool:
		return map[bool]string{false: "0", true: "1"}[v], nil
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return "", fmt.Errorf("cannot print the run attempt %s as a whole number", Repr(v))
		}
		if t := math.Trunc(v); t != 0 {
			return strconv.FormatFloat(t, 'f', 0, 64), nil
		}
		return "0", nil
	}
	return "", fmt.Errorf("%%d format: a real number is required, not the run attempt %s", Repr(v))
}

// pyMax and pyMin are Python's max(a, b) and min(a, b): a, unless b is greater (or less), so a NaN in
// b loses and a NaN in a wins, where Go's max and min give NaN for either.
func pyMax(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func pyMin(a, b float64) float64 {
	if b < a {
		return b
	}
	return a
}
