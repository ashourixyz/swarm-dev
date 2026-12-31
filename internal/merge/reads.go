package merge

// The Python ci_gate's reads that every mode shares: docs, pages, judge and checks (the Python ci_gate's lines 28-96),
// over hostCalls' gh. The binary's _ci-gate entry runs them. pages reads
// through the poll cache when its host is a pollHost (pages.go), as the Python ci_gate's does when the call
// sets the cache up; docs always reads gh, as Python's does.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
	"unicode/utf8"
)

// docs gives each JSON document gh prints for path, one per page, as the Python ci_gate's docs does (see
// splitDocs). gh's own errors pass through as gh gives them.
func (h hostCalls) docs(ctx context.Context, path string) ([]any, error) {
	s, err := h.gh(ctx, "api", "--paginate", path)
	if err != nil {
		return nil, err
	}
	return splitDocs(path, s)
}

// splitDocs reads s, what gh printed for path, as the Python ci_gate's docs does: one JSON document after
// another, skipping between them what Python's str.isspace calls space (pySpace), which is more than
// JSON's whitespace. A document json.loads cannot read is the Err "unreadable answer for <path>", and an s
// with no document is the Err "no answer for <path>". A document nested past the decoder's depth is an
// error that is not an Err, as Python's RecursionError is not one.
func splitDocs(path, s string) ([]any, error) {
	var out []any
	for i := 0; ; {
		for i < len(s) {
			r, n := utf8.DecodeRuneInString(s[i:])
			if !pySpace(r) {
				break
			}
			i += n
		}
		if i == len(s) {
			break
		}
		d, end, err := RawDecode(s, i)
		switch {
		case errors.Is(err, ErrTooDeep):
			return nil, fmt.Errorf("%s: %w", path, err)
		case err != nil:
			return nil, errf("unreadable answer for %s", path)
		}
		out, i = append(out, d), end
	}
	if len(out) == 0 {
		return nil, errf("no answer for %s", path)
	}
	return out, nil
}

// pages gives every page's items under key, as the Python ci_gate's pages does (see pageItems). When h's host
// is a pollHost, the read goes through its poll cache (pagesThrough), and else to gh.
func (h hostCalls) pages(ctx context.Context, path, key string) ([]*Object, error) {
	src := pageSource{gh: func(args ...string) (string, error) { return h.gh(ctx, args...) }}
	if p, ok := h.host.(pollHost); ok {
		src.on = p.on
	}
	return pagesThrough(ctx, src, path, func(s string) ([]*Object, error) { return pageItems(path, key, s) })
}

// pageItems is the Python ci_gate's accept: the items under key on each page of s, what gh printed for path.
// Each page must be an object whose key is a list of objects and whose total_count is an int as
// Python's isinstance has it, so true counts, as 1, and 5.0 does not; any other page is the Err
// "unreadable answer for <path>". Fewer items than the first page's total_count is the Err
// "<path>: read <n> of <total>".
func pageItems(path, key, s string) ([]*Object, error) {
	pages, err := splitDocs(path, s)
	if err != nil {
		return nil, err
	}
	var items []*Object
	var total Int
	for i, d := range pages {
		page, count, ok := pageOf(d, key)
		if !ok {
			return nil, errf("unreadable answer for %s", path)
		}
		if items = append(items, page...); i == 0 {
			total = count
		}
	}
	if below(len(items), total) {
		return nil, errf("%s: read %d of %s", path, len(items), total)
	}
	return items, nil
}

// pageOf gives d's items under key and its total_count, or false when d is not a page as pageItems
// reads one.
func pageOf(d any, key string) ([]*Object, Int, bool) {
	o, ok := d.(*Object)
	if !ok {
		return nil, "", false
	}
	list, ok := pyGet(o, key).([]any)
	if !ok {
		return nil, "", false
	}
	var count Int
	switch c := pyGet(o, "total_count").(type) {
	case Int:
		count = c
	case bool:
		count = map[bool]Int{false: "0", true: "1"}[c]
	default:
		return nil, "", false
	}
	items := make([]*Object, 0, len(list))
	for _, v := range list {
		item, ok := v.(*Object)
		if !ok {
			return nil, "", false
		}
		items = append(items, item)
	}
	return items, count, true
}

// below reports whether n is less than total, which may be any size.
func below(n int, total Int) bool {
	have := strconv.Itoa(n)
	switch {
	case total[0] == '-':
		return false
	case len(have) != len(total):
		return len(have) < len(total)
	}
	return have < string(total)
}

// pyGet is Python's o.get(key): key's value, or nil (None) when o has no key.
func pyGet(o *Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// isStr reports whether v is the string want, as Python's v == want does.
func isStr(v any, want string) bool {
	s, ok := v.(string)
	return ok && s == want
}

// verdict is what judge and checks make of a commit's runs: the lines for those that went red, for
// those still to finish and for those that passed, each as the Python ci_gate writes it.
type verdict struct{ red, wait, ok []string }

// judge sorts runs as the Python ci_gate's judge does: a run whose status is not "completed" waits, a
// completed one passes with a conclusion in okConclusions and is red with any other. Each line prints
// a field that is missing or not a string as Python's %s does, so a missing one is "None". The Python ci_gate
// appends to its caller's lists; this gives new ones, which a caller appends to its own.
func judge(runs []*Object) verdict {
	var v verdict
	for _, r := range runs {
		name, status, concl := Str(pyGet(r, "name")), pyGet(r, "status"), pyGet(r, "conclusion")
		switch {
		case !isStr(status, "completed"):
			v.wait = append(v.wait, fmt.Sprintf("%s (%s)", name, Str(status)))
		case !slices.ContainsFunc(okConclusions, func(ok string) bool { return isStr(concl, ok) }):
			v.red = append(v.red, fmt.Sprintf("%s (%s) %s", name, Str(concl), Str(pyGet(r, "html_url"))))
		default:
			v.ok = append(v.ok, fmt.Sprintf("%s (%s)", name, Str(concl)))
		}
	}
	return v
}

// requiredCheck is one status check a base requires, as the Python ci_gate's base_rules reads it: its context
// and the app that must report it, where nil (None) or -1 binds it to no app. Both hold what json.loads
// gave.
type requiredCheck struct{ context, app any }

// checkCall is what checks reads: a commit, the checks its base requires, and whether a status alone
// may pass it (the Python ci_gate's need_run=False; the zero value is need_run's default, True). onBase
// says the commit is a base's, not a PR's head, which decides what replaces a check (replaced.go), and
// base names that base, whose Dependabot updates are left out (dependabot.go): "" leaves them in.
// keepOld keeps a replaced check, for a caller that may not make that read (gate's). With read set,
// checks judges those runs and statuses and reads none: poll's, from its GraphQL read.
type checkCall struct {
	repo, sha   string
	required    []requiredCheck
	noRunNeeded bool
	onBase      bool
	base        string
	keepOld     bool
	read        *checkRead
}

// checkRead is a commit's check runs and statuses, in the shapes REST's reads give them.
type checkRead struct{ runs, sts []*Object }

// checks judges a commit's check runs and commit statuses, as the Python ci_gate's checks does. It reads the
// runs, then the statuses, and passes either read's error on as it is. A check a newer workflow run
// replaced is dropped first (replaced.go), and so is a base's Dependabot update (dependabot.go), which
// Python's did not do: each reads the commit's workflow runs, with c.read set too, once between them, and
// only when a red or waiting check has one of its name in a newer run, or an update's name. poll's own
// runs would not do, as they do not say which attempt each is on. With no run and a run needed,
// "no check runs" waits first. A pending status waits, one not "success" is red, and the rest pass.
// A required check bound to an app needs a run from that app, and one bound to none needs a run or a
// status of its name: each one missing waits, last, as "<context> (required, absent)". It takes the
// required checks as given and never reads them itself.
//
// It also gives what the Python ci_gate's done collects, for age: each run's completed_at, then each status's
// updated_at, as read, with nil for one that is missing. The Python ci_gate collects them only when the
// caller passes a list for them; collecting them always changes nothing else.
func (h hostCalls) checks(ctx context.Context, c checkCall) (verdict, []any, error) {
	runs, sts, err := h.checkReads(ctx, c)
	if err != nil {
		return verdict{}, nil, err
	}
	if !c.keepOld {
		workflowRuns := sync.OnceValues(func() ([]*Object, error) { return h.replacedRuns(ctx, c.repo, c.sha) })
		runs = h.dependabotBase(ctx, c, runs, workflowRuns)
		runs, _ = replacedCall{checks: runs, base: c.onBase, runs: workflowRuns}.replaced()
	}
	var done []any
	for _, r := range runs {
		done = append(done, pyGet(r, "completed_at"))
	}
	for _, s := range sts {
		done = append(done, pyGet(s, "updated_at"))
	}
	v := judge(runs)
	if len(runs) == 0 && !c.noRunNeeded {
		v.wait = append([]string{"no check runs"}, v.wait...)
	}
	for _, s := range sts {
		name, state := Str(pyGet(s, "context")), pyGet(s, "state")
		switch {
		case isStr(state, "pending"):
			v.wait = append(v.wait, name+" (pending)")
		case !isStr(state, "success"):
			v.red = append(v.red, fmt.Sprintf("%s (%s) %s", name, Str(state), Str(pyGet(s, "target_url"))))
		default:
			v.ok = append(v.ok, name+" (success)")
		}
	}
	absent, err := absentRequired(runs, sts, c.required)
	if err != nil {
		return verdict{}, nil, err
	}
	v.wait = append(v.wait, absent...)
	return v, done, nil
}

// checkReads is the runs and statuses checks judges: c.read's, or REST's reads of them, the runs
// first.
func (h hostCalls) checkReads(ctx context.Context, c checkCall) (runs, sts []*Object, err error) {
	if c.read != nil {
		return c.read.runs, c.read.sts, nil
	}
	commit := "repos/" + c.repo + "/commits/" + c.sha
	if runs, err = h.pages(ctx, commit+"/check-runs?per_page=100", "check_runs"); err != nil {
		return nil, nil, err
	}
	sts, err = h.pages(ctx, commit+"/status?per_page=100", "statuses")
	return runs, sts, err
}

// absentRequired gives the "(required, absent)" lines of checks. Names and app ids match as in
// Python's sets, by Python's ==, so the app 15368 is the app 15368.0 (see pyKey). A run's app id is
// the Python ci_gate's (r.get("app") or {}).get("id"). An app that is neither falsy nor an object, and a name,
// context or app id that is a list or an object, is an error that is not an Err, as Python's
// AttributeError and TypeError are not ones: the Python ci_gate meets these for every run and status, before
// it reads the required checks.
func absentRequired(runs, sts []*Object, required []requiredCheck) ([]string, error) {
	type pair struct{ name, app string }
	have, names := map[pair]bool{}, map[string]bool{}
	for _, r := range runs {
		id, err := appID(r)
		if err != nil {
			return nil, err
		}
		k, err := pyKeys(pyGet(r, "name"), id)
		if err != nil {
			return nil, err
		}
		have[pair{k[0], k[1]}], names[k[0]] = true, true
	}
	for _, s := range sts {
		k, err := pyKeys(pyGet(s, "context"))
		if err != nil {
			return nil, err
		}
		names[k[0]] = true
	}
	var absent []string
	for _, rc := range required {
		k, err := pyKeys(rc.context, rc.app)
		if err != nil {
			return nil, err
		}
		unbound := k[1] == noneKey || k[1] == "i-1"
		if (unbound && !names[k[0]]) || (!unbound && !have[pair{k[0], k[1]}]) {
			absent = append(absent, Str(rc.context)+" (required, absent)")
		}
	}
	return absent, nil
}

// appID is the Python ci_gate's (r.get("app") or {}).get("id") on run r.
func appID(r *Object) (any, error) {
	app := pyGet(r, "app")
	if o, ok := app.(*Object); ok {
		return pyGet(o, "id"), nil
	}
	if pyTruthy(app) {
		return nil, errors.New("a check run's app is neither an object nor empty, so Python's .get fails on it")
	}
	return nil, nil
}

// pyTruthy is Python's bool(v): false for None, False, a zero, "" and an empty list or object.
func pyTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case Int:
		return v != "0"
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *Object:
		return len(v.keys) > 0
	}
	return true
}

// noneKey is pyKey's key for nil (None).
const noneKey = "None"

// pyKeys gives pyKey of each of vs, or the first error.
func pyKeys(vs ...any) ([]string, error) {
	out := make([]string, len(vs))
	for i, v := range vs {
		k, err := pyKey(v)
		if err != nil {
			return nil, err
		}
		out[i] = k
	}
	return out, nil
}

// pyKey is a key for v that two values share when Python's == holds between them: True, 1 and 1.0
// share one, and "1" has another. json.loads gives every NaN as one object, and Python's in tries
// identity before ==, so a NaN from it is in a set that holds one: every NaN shares the key "fNaN"
// too. A list or an object has no key, as Python cannot hash one, and gives an error that is not an
// Err, as Python's TypeError is not one.
func pyKey(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return noneKey, nil
	case string:
		return "s" + v, nil
	case bool:
		return map[bool]string{false: "i0", true: "i1"}[v], nil
	case Int:
		return "i" + string(v), nil
	case float64:
		switch {
		case math.IsInf(v, 0) || v != math.Trunc(v): // NaN too, as NaN != NaN
			return "f" + strconv.FormatFloat(v, 'g', -1, 64), nil
		case v == 0:
			return "i0", nil // -0.0 == 0
		}
		// A whole float's exact digits, which FormatFloat gives at precision 0.
		return "i" + strconv.FormatFloat(v, 'f', 0, 64), nil
	}
	return "", errors.New("a list or an object, which Python's set cannot hold")
}
