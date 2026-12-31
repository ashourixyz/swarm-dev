package merge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The paths base_rules reads for o/r's main.
const (
	rulesPath = "repos/o/r/rules/branches/main?per_page=100"
	protPath  = "repos/o/r/branches/main/protection"
)

// unprotectedAnswer is gh's failed read of a base with no classic protection.
var unprotectedAnswer = failed(1, "gh: Branch not protected (HTTP 404)\n")

// ruleAnswers are the answers to base_rules' two reads of main: the rules, each page one JSON document,
// and the protection.
func ruleAnswers(prot iface.GhResult, rulePages ...string) []recorded {
	return []recorded{
		page(rulesPath, strings.Join(rulePages, "\n")),
		{args: []string{"api", protPath}, result: prot},
	}
}

// ruleSetShown is a base_rules result as the PR's python3 harness prints one: repr of (req, strict,
// skip), "Err" and the Err's text, "fault" for a pyFault, where the harness prints the TypeError,
// KeyError or AttributeError Python raised, or "uncaught" for any other error.
func ruleSetShown(set baseRuleSet, err error) string {
	if err != nil {
		return faultShown(err)
	}
	return fmt.Sprintf("(%s, %s, %s)", checksRepr(set.req), Repr(set.strict), Repr(set.skip))
}

// faultShown is how ruleSetShown prints an error.
func faultShown(err error) string {
	var fault *pyFault
	switch {
	case isErr(err):
		return "Err " + Repr(err.Error())
	case errors.As(err, &fault):
		return "fault"
	}
	return "uncaught"
}

// checksRepr is repr of a list of (context, app) tuples.
func checksRepr(req []requiredCheck) string {
	parts := make([]string, len(req))
	for i, c := range req {
		parts[i] = fmt.Sprintf("(%s, %s)", Repr(c.context), Repr(c.app))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Each want is python3's: the Python ci_gate's base_rules("o/r", "main", "squash") on the same answers (the PR
// shows the run). If baseRules dropped classic protection's contexts or checks, read a check's app from
// the wrong field, lost a ruleset's or classic's strict, skipped a rule --admin may pass or kept one it
// may not, read a set protection field other than by its enabled, joined merge methods other than
// Python's way (a string's characters, an object's keys, "none" for none), or passed a value Python's
// subscript, .get, loop, in, join or + fails on, this goes red.
func TestBaseRulesReadsAsPython(t *testing.T) {
	pr := func(params string) string { return `[{"type": "pull_request", "parameters": ` + params + `}]` }
	cases := []struct {
		name    string
		answers []recorded
		want    string
	}{
		{"everything", ruleAnswers(answered(`{"url": "u", "required_status_checks": {"strict": false, "contexts": ["docs"], "checks": [{"context": "build", "app_id": 15368}]},
			"enforce_admins": {"enabled": true}, "required_signatures": {"enabled": true}, "required_linear_history": {"enabled": false},
			"allow_force_pushes": {"enabled": true}, "restrictions": {"users": []}, "lock_branch": {"enabled": null},
			"required_conversation_resolution": {}, "block_creations": {"enabled": true}}`),
			`[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true,
			"required_status_checks": [{"context": "test", "integration_id": 15368}, {"context": "lint"}]}},
			{"type": "pull_request", "parameters": {"required_review_thread_resolution": true, "allowed_merge_methods": ["merge", "rebase"]}},
			{"type": "merge_queue"}, {"type": "deletion"}]`),
			`([('test', 15368), ('lint', None), ('docs', None), ('build', 15368)], True, ["ruleset rule pull_request's required_review_thread_resolution", "ruleset rule pull_request's allowed_merge_methods (merge, rebase, not squash)", 'ruleset rule merge_queue', 'branch protection required_signatures', 'branch protection restrictions'])`},
		{"method allowed", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": ["squash"]}`)), "([], False, [])"},
		{"no method allowed", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": []}`)),
			`([], False, ["ruleset rule pull_request's allowed_merge_methods (none, not squash)"])`},
		{"methods a string", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": "merge"}`)),
			`([], False, ["ruleset rule pull_request's allowed_merge_methods (m, e, r, g, e, not squash)"])`},
		{"methods a string holding it", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": "squash,merge"}`)), "([], False, [])"},
		{"methods an object", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": {"merge": 1}}`)),
			`([], False, ["ruleset rule pull_request's allowed_merge_methods (merge, not squash)"])`},
		{"creation", ruleAnswers(unprotectedAnswer, `[{"type": "creation"}]`), "([], False, [])"},
		{"non_fast_forward", ruleAnswers(unprotectedAnswer, `[{"type": "non_fast_forward"}]`), "([], False, [])"},
		{"methods holding a number", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": [1]}`)), "fault"},
		{"methods null", ruleAnswers(unprotectedAnswer, pr(`{"allowed_merge_methods": null}`)), "fault"},
		{"pull_request parameters null", ruleAnswers(unprotectedAnswer, pr(`null`)), "([], False, [])"},
		{"pull_request parameters a list", ruleAnswers(unprotectedAnswer, pr(`[1]`)), "fault"},
		{"a rule type that is a number", ruleAnswers(unprotectedAnswer, `[{"type": 5}]`), "fault"},
		{"a rule that is a string", ruleAnswers(unprotectedAnswer, `["required_status_checks"]`), "fault"},
		{"ruleset checks an object", ruleAnswers(unprotectedAnswer, `[{"type": "required_status_checks", "parameters": {"required_status_checks": {"x": 1}}}]`), "fault"},
		{"ruleset checks an empty string", ruleAnswers(unprotectedAnswer, `[{"type": "required_status_checks", "parameters": {"required_status_checks": ""}}]`), "([], False, [])"},
		{"ruleset parameters null", ruleAnswers(unprotectedAnswer, `[{"type": "required_status_checks", "parameters": null}]`), "fault"},
		{"strict from classic alone", ruleAnswers(answered(`{"required_status_checks": {"strict": true, "contexts": []}}`), "[]"), "([], True, [])"},
		{"classic checks null", ruleAnswers(answered(`{"required_status_checks": null}`), "[]"), "([], False, [])"},
		{"classic contexts a string", ruleAnswers(answered(`{"required_status_checks": {"contexts": "ab"}}`), "[]"), "([('a', None), ('b', None)], False, [])"},
		{"classic checks an object", ruleAnswers(answered(`{"required_status_checks": {"checks": {"test": 1}}}`), "[]"), "fault"},
		{"classic checks a list", ruleAnswers(answered(`{"required_status_checks": [1]}`), "[]"), "fault"},
		{"protection a list", ruleAnswers(answered(`[]`), "[]"), "fault"},
		{"protection null", ruleAnswers(answered(`null`), "[]"), "fault"},
		{"a second rules page not a list", ruleAnswers(unprotectedAnswer,
			`[{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "a"}]}}]`, `{}`),
			"Err 'unreadable rules for main'"},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: c.answers}
		set, err := hostCalls{host}.baseRules(context.Background(), "o/r", "main", requiredMethod)
		if got := ruleSetShown(set, err); got != c.want {
			t.Errorf("baseRules on %s =\n %s\nwant python3's\n %s", c.name, got, c.want)
		}
	}
}

// Each want is python3's: the Python ci_gate's required("o/r", "main") on the same answers (the PR shows the
// run). required takes what Python's except takes as a why, word for word for an Err and a KeyError,
// and passes anything else on. If required passed a KeyError, a TypeError, protection that is not JSON
// or gh output that is not UTF-8 (a ValueError in Python) up as an error, or took an answer nested too
// deep (Python's RecursionError) as a why, this goes red.
func TestRequiredCatchesAsPython(t *testing.T) {
	// 200,000 levels, as the harness read them: past maxDepth, and past where python3 3.14 raised.
	const levels = 200000
	deep := strings.Repeat("[", levels) + strings.Repeat("]", levels)
	cases := []struct {
		name    string
		answers []recorded
		want    string // repr of (req, why), the why "any" where Python's words are not the Go's
	}{
		{"a KeyError", ruleAnswers(unprotectedAnswer, `[{"type": "required_status_checks"}]`), `([], "'parameters'")`},
		{"an Err", ruleAnswers(unprotectedAnswer, "{}"), "([], 'unreadable rules for main')"},
		{"a TypeError", ruleAnswers(unprotectedAnswer, `[{"type": 5}]`), "([], any)"},
		{"protection not JSON", ruleAnswers(answered("<html>"), "[]"), "([], any)"},
		{"protection not UTF-8", ruleAnswers(answered("\xff"), "[]"), "([], any)"},
		{"protection nested too deep", ruleAnswers(answered(deep), "[]"), "uncaught"},
		{"rules nested too deep", ruleAnswers(unprotectedAnswer, deep), "uncaught"},
		{"read", ruleAnswers(answered(`{"required_status_checks": {"contexts": ["c"]}}`),
			`[{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "t", "integration_id": 1}]}}]`),
			"([('t', 1), ('c', None)], '')"},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: c.answers}
		req, why, err := hostCalls{host}.required(context.Background(), "o/r", "main")
		got := faultShown(err)
		if err == nil {
			shownWhy := Repr(why)
			if strings.HasSuffix(c.want, ", any)") && why != "" {
				shownWhy = "any"
			}
			got = fmt.Sprintf("(%s, %s)", checksRepr(req), shownWhy)
		}
		if got != c.want {
			t.Errorf("required on %s = %s, want python3's %s", c.name, got, c.want)
		}
	}
}

// Each want is python3's urllib.parse.quote(s, safe="") (the PR shows the run). If pathSegment left a
// /, a + or any other byte url.PathEscape leaves, encoded a letter, a digit or _.-~, wrote lower-case
// hex, or took a base that is not UTF-8, this goes red.
func TestPathSegmentQuotesAsPython(t *testing.T) {
	for s, want := range map[string]string{
		"main": "main", "release/1.0+x": "release%2F1.0%2Bx", "a b": "a%20b", "~_.-": "~_.-", "é": "%C3%A9",
		"x@y:z$&=;,!'()*": "x%40y%3Az%24%26%3D%3B%2C%21%27%28%29%2A", "%2F": "%252F", "日本": "%E6%97%A5%E6%9C%AC",
	} {
		if got, err := pathSegment(s); got != want || err != nil {
			t.Errorf("pathSegment(%q) = %q, %v; want python3's %q", s, got, err, want)
		}
	}
	if got, err := pathSegment("main\xff"); !errors.As(err, new(*pyFault)) {
		t.Errorf("pathSegment of a base that is not UTF-8 = %q, %v; want a pyFault, as Python's quote raises UnicodeEncodeError", got, err)
	}
}

// The paths ci_items reads for o/r's abc1234, and its answers: a workflow run on the commit, one on
// another commit and one with no head_sha; two check runs; and three statuses, one pending, one with
// no target_url and one with no context.
const (
	itemsSHA = "abc1234"
	wfPath   = "repos/o/r/actions/runs?head_sha=abc1234&per_page=100"
	crPath   = "repos/o/r/commits/abc1234/check-runs?per_page=100"
	stPath   = "repos/o/r/commits/abc1234/status?per_page=100"
)

var itemAnswers = []recorded{
	page(wfPath, `{"total_count": 3, "workflow_runs": [
		{"id": 2, "head_sha": "abc1234", "path": ".github/workflows/ci.yml", "status": "completed", "conclusion": "success"},
		{"id": 3, "head_sha": "other", "path": ".github/workflows/ci.yml"},
		{"id": 4, "path": ".github/workflows/x.yml"}]}`),
	page(crPath, `{"total_count": 2, "check_runs": [
		{"name": "test", "app": {"id": 15368}, "status": "completed", "conclusion": "success", "completed_at": "t1"},
		{"name": "lint", "app": {"id": 99}, "status": "in_progress", "conclusion": null}]}`),
	page(stPath, `{"total_count": 3, "statuses": [
		{"context": "deploy", "state": "pending", "target_url": "https://ci.example/1", "updated_at": "t2"},
		{"context": "scan", "state": "failure", "updated_at": "t3"},
		{"state": "success"}]}`),
}

// The want is python3's: the Python ci_gate's ci_items("o/r", "abc1234") on the same answers (the PR shows the
// run). If shaRuns kept a run on another commit or one with no head_sha, or ciItems read in another
// order, dropped a status, moved one of its fields, or called a status other than pending completed,
// this goes red.
func TestCIItemsReadsAsPython(t *testing.T) {
	host := &scriptHost{t: t, answers: itemAnswers}
	runs, items, err := hostCalls{host}.ciItems(context.Background(), "o/r", itemsSHA, requiredRead{})
	want := "([{'id': 2, 'head_sha': 'abc1234', 'path': '.github/workflows/ci.yml', 'status': 'completed', 'conclusion': 'success'}], " +
		"[{'name': 'test', 'app': {'id': 15368}, 'status': 'completed', 'conclusion': 'success', 'completed_at': 't1'}, " +
		"{'name': 'lint', 'app': {'id': 99}, 'status': 'in_progress', 'conclusion': None}, " +
		"{'name': 'deploy', 'status': 'pending', 'conclusion': 'pending', 'html_url': 'https://ci.example/1', 'completed_at': 't2'}, " +
		"{'name': 'scan', 'status': 'completed', 'conclusion': 'failure', 'html_url': None, 'completed_at': 't3'}, " +
		"{'name': None, 'status': 'completed', 'conclusion': 'success', 'html_url': None, 'completed_at': None}])"
	if got := fmt.Sprintf("(%s, %s)", Repr(asList(runs)), Repr(asList(items))); err != nil || got != want {
		t.Errorf("ciItems =\n %s, %v\nwant python3's\n %s", got, err, want)
	}
	wantCalls := [][]string{{"api", "--paginate", wfPath}, {"api", "--paginate", crPath}, {"api", "--paginate", stPath}}
	if !slices.EqualFunc(host.calls, wantCalls, slices.Equal) {
		t.Errorf("ciItems ran %q, want %q", host.calls, wantCalls)
	}
}

// python3's ci_items stops at the workflow runs' Err. If ciItems read on, the fake fails the call; if
// it worded the Err over, this goes red.
func TestCIItemsStopsAtTheRunsErr(t *testing.T) {
	gone := recorded{args: []string{"api", "--paginate", wfPath}, result: failed(1, "HTTP 502: Bad Gateway\n")}
	host := &scriptHost{t: t, answers: []recorded{gone}}
	_, _, err := hostCalls{host}.ciItems(context.Background(), "o/r", itemsSHA, requiredRead{})
	if want := "Err 'gh api --paginate " + wfPath + ": HTTP 502: Bad Gateway'"; faultShown(err) != want || len(host.calls) != 1 {
		t.Errorf("ciItems = %s after %d calls, want python3's %s after one", faultShown(err), len(host.calls), want)
	}
}

// Each want is python3's by_rule over ci_items on the same answers (the PR shows the run), each check
// named by its name, or its id when it has none. If a status a base requires by name fell into rest,
// a check from another app answered one bound to an app, -1 stopped meaning no app, a workflow run
// left rest, or a base that requires none stopped putting every check and run in mine, this goes red.
func TestByRuleSplitsCIItemsAsPython(t *testing.T) {
	cases := []struct {
		req  []requiredCheck
		want string
	}{
		{[]requiredCheck{{"test", Int("15368")}, {"deploy", nil}, {"missing", nil}}, "(['test', 'deploy'], ['lint', 'scan', None, 2], ['missing'])"},
		{[]requiredCheck{{"lint", Int("15368")}, {"scan", Int("-1")}}, "(['scan'], ['test', 'lint', 'deploy', None, 2], ['lint'])"},
		{nil, "(['test', 'lint', 'deploy', 'scan', None, 2], [], [])"},
	}
	named := func(rs []*Object) []any {
		out := []any{}
		for _, r := range rs {
			out = append(out, pyOr(pyGet(r, "name"), pyGet(r, "id")))
		}
		return out
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: itemAnswers}
		runs, items, err := hostCalls{host}.ciItems(context.Background(), "o/r", itemsSHA, requiredRead{})
		if err != nil {
			t.Fatalf("ciItems: %v", err)
		}
		mine, rest, absent, err := byRule(c.req, runs, items)
		if got := fmt.Sprintf("(%s, %s, %s)", Repr(named(mine)), Repr(named(rest)), Repr(append([]string{}, absent...))); err != nil || got != c.want {
			t.Errorf("byRule(%s) over ciItems = %s, %v; want python3's %s", checksRepr(c.req), got, err, c.want)
		}
	}
}

// If ciItems kept a check that a newer run of any event replaced on a base, or that old run's own red,
// a red main would never clear where the base requires no check; if it dropped a run that has another
// red check, one still going, or one with no check replaced, a red would go unseen; if a newer run still
// going did not wait, main would clear before it ends. Each goes red. The lines are what fixed and
// main's wait judge on a base that requires none.
func TestCIItemsLeavesOutWhatANewerRunReplaced(t *testing.T) {
	run := func(id int, event, status, conclusion string) string {
		return strings.TrimSuffix(newestRun(id, "ci.yml", event, status), "}") + fmt.Sprintf(`, "name": "CI", "conclusion": %s, "html_url": "r%d"}`, conclusion, id)
	}
	old, passed := run(1, "push", "completed", `"cancelled"`), run(2, "schedule", "completed", `"success"`)
	testOld, testNew := newestCheck("test", "cancelled", 1), newestCheck("test", "success", 2)
	const lintRed = "lint (failure) https://github.com/o/r/actions/runs/1/job/1"
	for _, c := range []struct {
		name         string
		runs, checks []string
		want         string
	}{
		{"a cancelled run and a newer one that passed", []string{old, passed}, []string{testOld, testNew}, ""},
		{"the old run has another red check", []string{old, passed}, []string{testOld, newestCheck("lint", "failure", 1), testNew}, lintRed + "; CI (cancelled) r1"},
		{"the old run has no check", []string{old, passed}, []string{testNew}, "CI (cancelled) r1"},
		{"the old run still goes", []string{run(1, "push", "in_progress", "null"), passed}, []string{newestCheck("test", "", 1), testNew}, "CI (in_progress)"},
		{"the newer run still goes", []string{old, run(2, "schedule", "in_progress", "null")}, []string{testOld, testNew}, "test (in_progress); CI (in_progress)"},
	} {
		host := &scriptHost{t: t, answers: append(commitAnswers(c.checks, nil), newestRuns(c.runs...))}
		runs, items, err := hostCalls{host}.ciItems(context.Background(), "o/r", "abc", requiredRead{})
		if err != nil {
			t.Fatalf("%s: ciItems: %v", c.name, err)
		}
		mine, _, _, err := byRule(nil, runs, items)
		v := judge(mine)
		if got := strings.Join(slices.Concat(v.red, v.wait), "; "); err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// If base judged a base's head by a PR's rule, a run cancelled on purpose would mark main red after a
// run of the same workflow started by hand passed on that commit (issue 3088). This goes red.
func TestBaseModeTakesANewerRunOfAnyEvent(t *testing.T) {
	host := &scriptHost{t: t, answers: append(commitAnswers([]string{newestCheck("promote", "success", 2), newestCheck("promote", "cancelled", 1)}, nil),
		newestRuns(newestRun(2, "promote.yml", "workflow_dispatch", "completed"), newestRun(1, "promote.yml", "push", "completed")))}
	var out strings.Builder
	if code := CIGate(Deps{Host: host, Stdout: &out}, []string{"base", "o/r", "abc"}); code != 0 || out.String() != "promote (success)\n" {
		t.Errorf("base exited %d printing %q; want 0 and the newer run's pass", code, out.String())
	}
}
