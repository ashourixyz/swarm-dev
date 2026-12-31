package merge

// The Python ci_gate's rules of a base and the runs of a commit: ADMIN_RULES, ADMIN_CLASSIC, base_rules,
// required, sha_runs and ci_items (the Python ci_gate's lines 102-146, :666-669, :796-818), and its base,
// required and age modes (the three arms at :1109-1135). is_req, by_rule and run_path are
// mainpoll.go's. The binary's _ci-gate entry runs them.
//
// base_rules reads values that Python's subscript, .get, loop, in, join and + can fail on. Each such
// failure is a *pyFault here, the TypeError, KeyError, AttributeError or ValueError Python raises, so
// required can take it as Python's except takes those. A KeyError's text is Python's, the key in
// quotes. The others' texts are the Go's own, as Python's differ between versions.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

func init() {
	registerMode("base", baseMode)
	registerMode("required", requiredMode)
	registerMode("age", ageMode)
}

// adminRules are ADMIN_RULES: the ruleset rule types --admin may pass. They are the review it
// stands in for, the status checks admin re-checks, and rules about pushes and branches that a PR's
// merge never meets.
var adminRules = []string{"pull_request", "required_status_checks", "deletion", "non_fast_forward", "creation"}

// adminClassic are ADMIN_CLASSIC: classic protection's fields --admin may pass, on the same
// grounds. enforce_admins makes GitHub refuse --admin itself. Any other field that is set (enabled,
// or a non-empty value) is refused.
var adminClassic = []string{"url", "required_status_checks", "required_pull_request_reviews", "enforce_admins",
	"allow_force_pushes", "allow_deletions", "block_creations", "allow_fork_syncing"}

// unprotected is the one failed read of classic protection that means the base has none. A token
// that cannot read protection gets a plain Not Found.
const unprotected = "Branch not protected (HTTP 404)"

// requiredMethod is the merge method required reads a base's rules with. It keeps only their checks,
// so the method changes nothing it gives.
const requiredMethod = "squash"

// segmentSafe are the bytes urllib.parse.quote never encodes, beside ASCII letters and digits.
const segmentSafe = "_.-~"

// noFinish starts age's Err for a finish time time.strptime refuses.
const noFinish = "unreadable finish time on "

// pyFault is a TypeError, KeyError, AttributeError or ValueError that Python raises on a value
// base_rules reads, which required catches as it catches an Err.
type pyFault struct{ msg string }

func (e *pyFault) Error() string { return e.msg }

// faultf is a pyFault whose text is format's, filled in with args.
func faultf(format string, args ...any) error {
	return &pyFault{msg: fmt.Sprintf(format, args...)}
}

// pathSegment is urllib.parse.quote(s, safe=""): each byte of s but an ASCII letter, a digit and
// segmentSafe as %XX, in upper-case hex. So a / is %2F and a + is %2B, where url.PathEscape leaves
// the +. An s that is not UTF-8 is a pyFault, as Python's quote cannot encode the surrogates its argv
// decodes such bytes to.
func pathSegment(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", faultf("%s is not UTF-8, so Python's quote cannot encode it", Repr(s))
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAlnum(c) || strings.IndexByte(segmentSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), nil
}

// pyIndex is Python's v[key] for a str key: an object's value, a KeyError naming key in quotes when
// it has none, and a TypeError for any other v.
func pyIndex(v any, key string) (any, error) {
	switch v := v.(type) {
	case *Object:
		got, ok := v.Get(key)
		if !ok {
			return nil, faultf("%s", Repr(key))
		}
		return got, nil
	case string:
		return nil, faultf("string indices must be integers, not 'str'")
	case []any:
		return nil, faultf("list indices must be integers or slices, not str")
	}
	return nil, faultf("'%s' object is not subscriptable", pyTypeName(v))
}

// pyDotGet is Python's v.get(key): an object's value, or nil (None) when it has none. Any other v
// has no get, an AttributeError.
func pyDotGet(v any, key string) (any, error) {
	if o, ok := v.(*Object); ok {
		return pyGet(o, key), nil
	}
	return nil, faultf("'%s' object has no attribute 'get'", pyTypeName(v))
}

// pyLoop is what Python's for loop over v visits: a list's items, an object's keys and a string's
// characters. Any other value, None among them, is a TypeError.
func pyLoop(v any) ([]any, error) {
	switch v.(type) {
	case []any, *Object, string:
		return pyIter(v)
	}
	return nil, faultf("'%s' object is not iterable", pyTypeName(v))
}

// pyIn is Python's s in v: an item of a list equal to s, a key of an object, or a part of a string.
// Any other v is a TypeError.
func pyIn(s string, v any) (bool, error) {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, func(x any) bool { return isStr(x, s) }), nil
	case *Object:
		_, ok := v.Get(s)
		return ok, nil
	case string:
		return strings.Contains(v, s), nil
	}
	return false, faultf("argument of type '%s' is not iterable", pyTypeName(v))
}

// pyJoin is Python's sep.join(v): what pyLoop visits, each of which must be a string.
func pyJoin(sep string, v any) (string, error) {
	items, err := pyLoop(v)
	if err != nil {
		return "", err
	}
	parts := make([]string, len(items))
	for i, x := range items {
		s, ok := x.(string)
		if !ok {
			return "", faultf("sequence item %d: expected str instance, %s found", i, pyTypeName(x))
		}
		parts[i] = s
	}
	return strings.Join(parts, sep), nil
}

// pyConcat is Python's s + v, where v must be a string too.
func pyConcat(s string, v any) (string, error) {
	t, ok := v.(string)
	if !ok {
		return "", faultf("can only concatenate str (not \"%s\") to str", pyTypeName(v))
	}
	return s + t, nil
}

// baseRuleSet is what base_rules gives: the status checks a base requires, whether the head must be
// up to date (strict), and the rules besides those and the review that --admin would skip.
type baseRuleSet struct {
	req    []requiredCheck
	strict bool
	skip   []string
}

// baseRules is the Python ci_gate's base_rules: what base's rulesets and classic branch protection require.
// The rules are each page of the branch's rules, which must be a list (else the Err "unreadable rules
// for <base>"). A required_status_checks rule adds its checks, each bound to its integration_id, and
// its strict policy. A pull_request rule's thread resolution is a skip, and so are its merge methods
// when method is not among them. Any other type not in adminRules is a skip. Classic protection adds
// its contexts, bound to no app, its checks, bound to their app_id, and its strict, and each field
// not in adminClassic that is set is a skip. A protection read that fails as unprotected means none;
// any other failure is returned. The branch is one path segment (pathSegment).
func (h hostCalls) baseRules(ctx context.Context, repo, base, method string) (baseRuleSet, error) {
	var set baseRuleSet
	b, err := pathSegment(base)
	if err != nil {
		return set, err
	}
	pages, err := h.docs(ctx, "repos/"+repo+"/rules/branches/"+b+"?per_page=100")
	if err != nil {
		return set, err
	}
	for _, d := range pages {
		rules, ok := d.([]any)
		if !ok {
			return set, errf("unreadable rules for %s", base)
		}
		for _, rule := range rules {
			if err := set.addRule(rule, method); err != nil {
				return set, err
			}
		}
	}
	out, err := h.gh(ctx, "api", "repos/"+repo+"/branches/"+b+"/protection")
	var gone *Err
	switch {
	case errors.As(err, &gone) && strings.Contains(gone.Error(), unprotected):
		return set, nil
	case err != nil:
		return set, err
	}
	prot, err := Loads(out)
	if err != nil {
		return set, err
	}
	return set, set.addClassic(prot)
}

// addRule adds one ruleset rule to set, as base_rules' loop does.
func (set *baseRuleSet) addRule(rule any, method string) error {
	kind, err := pyIndex(rule, "type")
	if err != nil {
		return err
	}
	switch {
	case isStr(kind, "required_status_checks"):
		return set.addRuleChecks(rule)
	case isStr(kind, "pull_request"):
		return set.addReview(rule, method)
	case slices.ContainsFunc(adminRules, func(t string) bool { return isStr(kind, t) }):
		return nil
	}
	line, err := pyConcat("ruleset rule ", kind)
	if err != nil {
		return err
	}
	set.skip = append(set.skip, line)
	return nil
}

// addRuleChecks adds a required_status_checks rule's checks and strict policy to set.
func (set *baseRuleSet) addRuleChecks(rule any) error {
	p, err := pyIndex(rule, "parameters")
	if err != nil {
		return err
	}
	list, err := pyIndex(p, "required_status_checks")
	if err != nil {
		return err
	}
	checks, err := pyLoop(list)
	if err != nil {
		return err
	}
	var add []requiredCheck
	for _, c := range checks {
		name, err := pyIndex(c, "context")
		if err != nil {
			return err
		}
		app, _ := pyDotGet(c, "integration_id") // c is an object: its subscript passed
		add = append(add, requiredCheck{context: name, app: app})
	}
	set.req = append(set.req, add...)
	if !set.strict {
		policy, _ := pyDotGet(p, "strict_required_status_checks_policy") // p is an object too
		set.strict = pyTruthy(policy)
	}
	return nil
}

// addReview adds a pull_request rule's skips to set: its thread resolution, and its merge methods
// when method is not among them, listed or "none".
func (set *baseRuleSet) addReview(rule any, method string) error {
	p, _ := pyDotGet(rule, "parameters") // rule is an object: its type's subscript passed
	if !pyTruthy(p) {
		p = &Object{}
	}
	resolve, err := pyDotGet(p, "required_review_thread_resolution")
	if err != nil {
		return err
	}
	if pyTruthy(resolve) {
		set.skip = append(set.skip, "ruleset rule pull_request's required_review_thread_resolution")
	}
	methods, listed := p.(*Object).Get("allowed_merge_methods")
	if !listed {
		return nil
	}
	in, err := pyIn(method, methods)
	if err != nil || in {
		return err
	}
	allowed, err := pyJoin(", ", methods)
	if err != nil {
		return err
	}
	set.skip = append(set.skip, fmt.Sprintf("ruleset rule pull_request's allowed_merge_methods (%s, not %s)",
		cmp.Or(allowed, "none"), method))
	return nil
}

// addClassic adds classic protection's checks, strict and skips to set.
func (set *baseRuleSet) addClassic(prot any) error {
	rscV, err := pyDotGet(prot, "required_status_checks")
	if err != nil {
		return err
	}
	if !pyTruthy(rscV) {
		rscV = &Object{}
	}
	contexts, err := listOr(rscV, "contexts")
	if err != nil {
		return err
	}
	checks, err := listOr(rscV, "checks")
	if err != nil {
		return err
	}
	add := make([]requiredCheck, 0, len(contexts)+len(checks))
	for _, c := range contexts {
		add = append(add, requiredCheck{context: c})
	}
	for _, c := range checks {
		name, err := pyIndex(c, "context")
		if err != nil {
			return err
		}
		app, _ := pyDotGet(c, "app_id") // c is an object: its subscript passed
		add = append(add, requiredCheck{context: name, app: app})
	}
	set.req = append(set.req, add...)
	o := prot.(*Object) // its get passed
	for _, k := range o.keys {
		v := o.vals[k]
		if inner, ok := v.(*Object); ok {
			if enabled, has := inner.Get("enabled"); has {
				v = enabled
			}
		}
		if !slices.Contains(adminClassic, k) && pyTruthy(v) {
			set.skip = append(set.skip, "branch protection "+k)
		}
	}
	if !set.strict {
		strict, _ := pyDotGet(rscV, "strict") // rsc is an object: listOr's get passed
		set.strict = pyTruthy(strict)
	}
	return nil
}

// listOr is what Python's loop over rsc.get(key, []) visits: nothing when rsc has no key. An rsc
// that is not an object has no get, and a value that cannot be looped over is a TypeError.
func listOr(rsc any, key string) ([]any, error) {
	o, ok := rsc.(*Object)
	if !ok {
		_, err := pyDotGet(rsc, key)
		return nil, err
	}
	v, has := o.Get(key)
	if !has {
		return nil, nil
	}
	return pyLoop(v)
}

// required is the Python ci_gate's required: the checks base requires, as baseRules reads them, and why they
// could not be read, "" when they were. Any part not read leaves none, so every check counts. Python's
// except takes Err, ValueError, KeyError, TypeError and AttributeError, so an Err, gh output that is
// not UTF-8, protection that is not JSON and a pyFault are each a why. Any other error is returned, as
// Python's RecursionError and OSError pass the except: an answer nested too deep, a gh that cannot
// start or one ctx cuts short.
func (h hostCalls) required(ctx context.Context, repo, base string) ([]requiredCheck, string, error) {
	set, err := h.baseRules(ctx, repo, base, requiredMethod)
	var gone *Err
	var bad *notText
	var fault *pyFault
	switch {
	case err == nil:
		return set.req, "", nil
	case errors.As(err, &gone), errors.As(err, &bad), errors.As(err, &fault), errors.Is(err, ErrNotJSON):
		return nil, err.Error(), nil
	}
	return nil, "", err
}

// shaRuns is the Python ci_gate's sha_runs: the workflow runs on sha, those whose head_sha is sha among the
// pages Actions lists for it.
func (h hostCalls) shaRuns(ctx context.Context, repo, sha string) ([]*Object, error) {
	runs, err := h.pages(ctx, "repos/"+repo+"/actions/runs?head_sha="+sha+"&per_page=100", "workflow_runs")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(runs, func(r *Object) bool { return !isStr(pyGet(r, "head_sha"), sha) }), nil
}

// ciItems is the Python ci_gate's ci_items: sha's workflow runs, then its check runs and commit statuses, each
// status as a check run. A status's context is its name, its state its conclusion, its target_url its
// html_url and its updated_at its completed_at, and it is pending while its state is "pending", else
// completed. It reads the workflow runs, the check runs, then the statuses, and stops at the first
// read that fails. Its callers read a base's commits, so a check that a newer run of its workflow
// replaced on a base is left out, and so is a finished run whose every red check went that way
// (replaced.go). Each Dependabot update base does not require is left out too, with its run
// (dependabot.go). Python's did neither.
func (h hostCalls) ciItems(ctx context.Context, repo, sha string, base requiredRead) (runs, items []*Object, err error) {
	if runs, err = h.shaRuns(ctx, repo, sha); err != nil {
		return nil, nil, err
	}
	commit := "repos/" + repo + "/commits/" + sha
	if items, err = h.pages(ctx, commit+"/check-runs?per_page=100", "check_runs"); err != nil {
		return nil, nil, err
	}
	sts, err := h.pages(ctx, commit+"/status?per_page=100", "statuses")
	if err != nil {
		return nil, nil, err
	}
	items, gone := replacedCall{checks: items, base: true, runs: func() ([]*Object, error) { return runs, nil }}.replaced()
	items, runs = dependabotLess(items, replacedLess(runs, gone), base)
	for _, s := range sts {
		state, status := pyGet(s, "state"), "completed"
		if isStr(state, "pending") {
			status = "pending"
		}
		item := &Object{}
		item.Set("name", pyGet(s, "context"))
		item.Set("status", status)
		item.Set("conclusion", state)
		item.Set("html_url", pyGet(s, "target_url"))
		item.Set("completed_at", pyGet(s, "updated_at"))
		items = append(items, item)
	}
	return runs, items, nil
}

// printLine prints s and a newline on out, as Python's print does. The exit code says how the run
// ended; a stream that cannot take the line cannot change it.
func printLine(d Deps, s string) {
	_, _ = fmt.Fprintln(d.Stdout, s)
}

// baseMode is the Python ci_gate's base arm, `base <owner/repo> <sha> [<base>]`: head's rule for a base's
// head. Given <base>, the base's name, a Dependabot update's check it does not require is left out
// (dependabot.go); without it, that check counts. A commit status alone counts, as on main, but with no
// check run and no status nothing has concluded, which waits. A red head prints its red checks alone, and exits 1; one still waiting prints its
// waits and exits 2; a green one prints its passes.
func baseMode(d Deps, repo string, args []string) (int, error) {
	if len(args) == 0 {
		return 0, errors.New(indexOut)
	}
	c := checkCall{repo: repo, sha: args[0], noRunNeeded: true, onBase: true}
	if len(args) > 1 {
		c.base = args[1]
	}
	v, _, err := hostCalls{d.Host}.checks(cigateContext(d), c)
	if err != nil {
		return 0, err
	}
	switch {
	case len(v.red) > 0:
		printLine(d, strings.Join(v.red, "; "))
		return 1, nil
	case len(v.wait) > 0:
		printLine(d, strings.Join(v.wait, "; "))
		return 2, nil
	case len(v.ok) == 0:
		printLine(d, "no check runs or statuses")
		return 2, nil
	}
	printLine(d, strings.Join(v.ok, "; "))
	return 0, nil
}

// requiredMode is the Python ci_gate's required arm, `required <owner/repo> <base>`: the checks base requires,
// one name a line in Python's sorted order, each once, and an empty line for a base that requires
// none. A why from required is the Err it names. A name that is not a string is an error that is not
// an Err, as Python's set, sorted or join raises a TypeError outside required's except.
func requiredMode(d Deps, repo string, args []string) (int, error) {
	if len(args) == 0 {
		return 0, errors.New(indexOut)
	}
	req, why, err := hostCalls{d.Host}.required(cigateContext(d), repo, args[0])
	switch {
	case err != nil:
		return 0, err
	case why != "":
		return 0, &Err{msg: why}
	}
	var names []string
	for _, c := range req {
		name, ok := c.context.(string)
		if !ok {
			return 0, fmt.Errorf("the required check %s is not a string, so Python cannot sort or print it", Repr(c.context))
		}
		names = append(names, name)
	}
	// Go orders strings by their bytes, which for UTF-8 is the code points' order, Python's.
	slices.Sort(names)
	printLine(d, strings.Join(slices.Compact(names), "\n"))
	return 0, nil
}

// ageMode is the Python ci_gate's age arm, `age <owner/repo> <sha>`: head's rule, and once green the whole
// minutes since its last run or status finished. A red or waiting head prints its red and waiting
// lines together, and exits 1 when any is red, else 2. A finish time that is not one strptime takes
// (ghEpoch), or none at all, is the Err "unreadable finish time on <sha>". The minutes are
// int(time.time() - last) // 60: cut to whole seconds toward zero, then floored, so a finish 90
// seconds ahead of the clock is -2.
func ageMode(d Deps, repo string, args []string) (int, error) {
	if len(args) == 0 {
		return 0, errors.New(indexOut)
	}
	v, done, err := hostCalls{d.Host}.checks(cigateContext(d), checkCall{repo: repo, sha: args[0]})
	if err != nil {
		return 0, err
	}
	if len(v.red)+len(v.wait) > 0 {
		printLine(d, strings.Join(slices.Concat(v.red, v.wait), "; "))
		if len(v.red) > 0 {
			return 1, nil
		}
		return 2, nil
	}
	if len(done) == 0 {
		return 0, errf("%s%s", noFinish, args[0])
	}
	last := int64(math.MinInt64)
	for _, t := range done {
		at, ok := ghEpoch(t)
		if !ok {
			return 0, errf("%s%s", noFinish, args[0])
		}
		last = max(last, at)
	}
	secs := int64(math.Trunc(epochSeconds(d.Now()) - float64(last)))
	mins := secs / 60
	if secs%60 != 0 && secs < 0 {
		mins--
	}
	printLine(d, fmt.Sprint(mins))
	return 0, nil
}
