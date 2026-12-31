package merge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The Dependabot update of each case here is GitHub's answer for one on this repo's main (commit dd40ae3, run
// 52294714011, read 2026-12-30) with the fields the reads use, on commit abc, and a conclusion of the case's.
// The repo has had no failed one.
const (
	dependabotTestRun  = 52294714011
	dependabotTestName = "github_actions in / for github/codeql-action/upload-sarif - Update #1830258251"
	dependabotTestURL  = "https://github.com/o/r/actions/runs/52294714011"
	dependabotTestJob  = dependabotTestURL + "/job/161726611479"
	dependabotTestRed  = dependabotCheck + " (failure) " + dependabotTestJob
)

// dependabotTestCheck is an update's check run that ended with conclusion, or one still running for "".
func dependabotTestCheck(conclusion string) string {
	return strings.TrimSuffix(newestCheckAt(dependabotCheck, conclusion, dependabotTestJob, 161726611479), "}") +
		`, "app": {"id": 15368, "slug": "github-actions"}, "check_suite": {"id": 141401099336}}`
}

// dependabotTestWorkflow is that check's workflow run.
func dependabotTestWorkflow(conclusion string) string {
	status, concl := "completed", `"`+conclusion+`"`
	if conclusion == "" {
		status, concl = "in_progress", "null"
	}
	return fmt.Sprintf(`{"id": %d, "name": %q, "path": "dynamic/dependabot/dependabot-updates", "event": "dynamic", "head_branch": "main", `+
		`"head_sha": "abc", "run_attempt": 1, "status": %q, "conclusion": %s, "check_suite_id": 141401099336, "html_url": %q}`,
		dependabotTestRun, dependabotTestName, status, concl, dependabotTestURL)
}

// dependabotTestCI is the run of a repo's own workflow file, with its conclusion.
func dependabotTestCI(id int, file, conclusion string) string {
	return strings.TrimSuffix(newestRun(id, file, "push", "completed"), "}") +
		fmt.Sprintf(`, "name": %q, "conclusion": %q, "html_url": "r%d"}`, file, conclusion, id)
}

// dependabotTestRules is the reads of what main requires: no check, or the one of a rule's JSON.
func dependabotTestRules(check string) []recorded {
	rules := "[]"
	if check != "" {
		rules = `[{"type": "required_status_checks", "parameters": {"required_status_checks": [` + check + `]}}]`
	}
	return []recorded{page("repos/o/r/rules/branches/main?per_page=100", rules),
		{args: []string{"api", "repos/o/r/branches/main/protection"}, result: failed(1, "gh: Branch not protected (HTTP 404)\n")}}
}

// If a failed Dependabot update counted on a base, every merge into it would stop, the fix's too (issue 3205). If
// more than that were left out (CI's own red, a repo's own job of that name, a check the base requires, or
// one that could not be told apart), code would merge on a red base. Each case runs both reads of a base's CI
// over the same answers: ci_gate base, which merge, the heads pass and the fix-main run read, and ciItems, which
// merge's wait on main and fixed read. Each goes red, and so does a read that nothing needs.
func TestDependabotUpdateOnABase(t *testing.T) {
	const test, update, lintRed = "test (success)", dependabotTestRed, "lint (failure) https://github.com/o/r/actions/runs/1/job/1"
	const ownRed = "Dependabot (failure) https://github.com/o/r/actions/runs/2/job/1"
	const updateRunRed = dependabotTestName + " (failure) " + dependabotTestURL
	green, red := newestCheck("test", "success", 1), newestCheck("lint", "failure", 1)
	ci, ciRed := dependabotTestCI(1, "ci.yml", "success"), dependabotTestCI(1, "ci.yml", "failure")
	fails, failsRun := dependabotTestCheck("failure"), dependabotTestWorkflow("failure")
	unread := func(rs []recorded, i int) []recorded {
		rs = slices.Clone(rs)
		rs[i].result = failed(1, "HTTP 502\n")
		return rs
	}
	none := dependabotTestRules("")
	for _, c := range []struct {
		name         string
		checks, runs []string
		rules        []recorded
		noBase       bool // ci_gate base is not given the base's name
		code         int
		base         string // what ci_gate base prints
		calls        int    // the gh calls it makes
		items        string // the red and waiting lines of ciItems, by byRule
	}{
		{"a failed update beside green CI", []string{green, fails}, []string{ci, failsRun}, none, false, 0, test, 5, ""},
		{"a failed CI job beside it", []string{red, fails}, []string{ciRed, failsRun}, none, false, 1, lintRed, 5, lintRed + "; ci.yml (failure) r1"},
		{"a repo's own job of that name", []string{green, newestCheck(dependabotCheck, "failure", 2)},
			[]string{ci, dependabotTestCI(2, "dependabot.yml", "failure")}, none, false, 1, ownRed, 3, ownRed + "; dependabot.yml (failure) r2"},
		{"a repo's own job of that name beside an update", []string{fails, newestCheck(dependabotCheck, "failure", 2)},
			[]string{failsRun, dependabotTestCI(2, "dependabot.yml", "failure")}, none, false, 1, ownRed, 5, ownRed + "; dependabot.yml (failure) r2"},
		{"one the base requires", []string{green, fails}, []string{ci, failsRun}, dependabotTestRules(`{"context": "Dependabot"}`), false, 1, update, 5, update},
		{"one the base requires of Actions", []string{green, fails}, []string{ci, failsRun},
			dependabotTestRules(`{"context": "Dependabot", "integration_id": 15368}`), false, 1, update, 5, update},
		{"what the base requires unread", []string{green, fails}, []string{ci, failsRun}, unread(none, 0), false, 1, update, 4, update + "; " + updateRunRed},
		{"its protection unread", []string{green, fails}, []string{ci, failsRun}, unread(none, 1), false, 1, update, 5, update + "; " + updateRunRed},
		{"the runs do not list it", []string{green, fails}, []string{ci}, none, false, 1, update, 3, update},
		{"no name for the base", []string{green, fails}, []string{ci, failsRun}, none, true, 1, update, 2, ""},
		{"an update alone", []string{fails}, []string{failsRun}, none, false, 2, "no check runs or statuses", 5, ""},
		{"a passed update alone", []string{dependabotTestCheck("success")}, []string{dependabotTestWorkflow("success")}, none, false,
			2, "no check runs or statuses", 5, ""},
		{"a passed update beside green CI", []string{green, dependabotTestCheck("success")}, []string{ci, dependabotTestWorkflow("success")}, none, false,
			0, test + "; Dependabot (success)", 2, ""},
		{"another check listed first in the update's run", []string{newestCheckAt("notes", "failure", dependabotTestURL+"/job/1", 1), fails}, []string{failsRun}, none, false,
			1, "notes (failure) " + dependabotTestURL + "/job/1", 5, "notes (failure) " + dependabotTestURL + "/job/1; " + updateRunRed},
		{"an update still running", []string{green, dependabotTestCheck("")}, []string{ci, dependabotTestWorkflow("")}, none, false, 0, test, 5, ""},
	} {
		answers := slices.Concat(commitAnswers(c.checks, nil), []recorded{newestRuns(c.runs...)}, c.rules)
		host := &scriptHost{t: t, answers: answers}
		args := []string{"base", "o/r", "abc", "main"}
		if c.noBase {
			args = args[:3]
		}
		var out strings.Builder
		if code := CIGate(Deps{Host: host, Stdout: &out}, args); code != c.code || out.String() != c.base+"\n" || len(host.calls) != c.calls {
			t.Errorf("%s: base exited %d printing %q after %d calls; want %d, %q after %d", c.name, code, out.String(), len(host.calls), c.code, c.base, c.calls)
		}
		if c.noBase {
			continue
		}
		h := hostCalls{&scriptHost{t: t, answers: answers}}
		req, why, err := h.required(context.Background(), "o/r", "main")
		if err != nil {
			t.Fatalf("%s: required: %v", c.name, err)
		}
		runs, items, err := h.ciItems(context.Background(), "o/r", "abc", requiredRead{checks: req, why: why})
		if err != nil {
			t.Fatalf("%s: ciItems: %v", c.name, err)
		}
		mine, _, _, err := byRule(req, runs, items)
		v := judge(mine)
		if got := strings.Join(slices.Concat(v.red, v.wait), "; "); err != nil || got != c.items {
			t.Errorf("%s: ciItems gave %q, %v; want %q", c.name, got, err, c.items)
		}
	}
}

// If the read of the commit's runs, which tells an update, failed and the base then read green, a red nobody could
// place would let code merge: this goes red. ciItems stops at that read's error.
func TestDependabotUpdateWithItsRunsUnread(t *testing.T) {
	runs := newestRuns()
	runs.result = failed(1, "HTTP 502\n")
	answers := append(commitAnswers([]string{newestCheck("test", "success", 1), dependabotTestCheck("failure")}, nil), runs)
	var out strings.Builder
	if code := CIGate(Deps{Host: &scriptHost{t: t, answers: answers}, Stdout: &out}, []string{"base", "o/r", "abc", "main"}); code != 1 || out.String() != dependabotTestRed+"\n" {
		t.Errorf("base exited %d printing %q; want 1 and the update's red", code, out.String())
	}
	h := hostCalls{&scriptHost{t: t, answers: answers}}
	if _, items, err := h.ciItems(context.Background(), "o/r", "abc", requiredRead{}); err == nil {
		t.Errorf("ciItems gave %d items and no error; want the read's error", len(items))
	}
}

// If a PR's own head left the check out, its verdict would change with no story asking for it: this goes red,
// and so does a read of the runs.
func TestDependabotUpdateOnAPRsHeadCounts(t *testing.T) {
	host := &scriptHost{t: t, answers: append(commitAnswers([]string{newestCheck("test", "success", 1), dependabotTestCheck("failure")}, nil),
		newestRuns(dependabotTestWorkflow("failure")))}
	var out strings.Builder
	if code := CIGate(Deps{Host: host, Stdout: &out}, []string{"head", "o/r", "abc"}); code != headRed || out.String() != dependabotTestRed+"\n" || len(host.calls) != 2 {
		t.Errorf("head exited %d printing %q after %d calls; want %d and the check's red after 2", code, out.String(), len(host.calls), headRed)
	}
}
