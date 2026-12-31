package main

// These tests hold what swarm.sh merge asks as a whole: a red base, a lead's own PR, a draft, the lead's
// release freeze, merge_costs and merge_protected, the hand-off from a review agent's pane, and what a commit
// status does to main's CI and its red. Each runs the real command in a movedMergeGatesFix project; the rules
// behind it have their own tests in internal/. They took the place of four bash tests of merge.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	movedMergeCommandURL  = movedMergeGatesURL
	movedMergeCommandWF   = ".github/workflows/x.yml"
	movedMergeCommandPin  = "pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111"
	movedMergeCommandLift = "costs: s has costs: money, merged under merge_costs = on"
	movedMergeCommandPath = "protected path: " + movedMergeCommandWF + ", merged under merge_protected = on"
	movedMergeCommandFix  = "fix-main-2222222" // the fix-main story of a red at movedMergeGatesLater
)

// movedMergeCommandChecks is gh's list of check runs, each a name and its conclusion in turn, "" while it runs.
func movedMergeCommandChecks(runs ...string) string {
	var l []string
	for i := 0; i < len(runs); i += 2 {
		status, conclusion := "completed", strconv.Quote(runs[i+1])
		if runs[i+1] == "" {
			status, conclusion = "in_progress", "null"
		}
		l = append(l, fmt.Sprintf(`{"name":%q,"status":%q,"conclusion":%s,"html_url":"u"}`, runs[i], status, conclusion))
	}
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(l), strings.Join(l, ","))
}

// movedMergeCommandBase makes runs the checks on main's head before the merge.
func movedMergeCommandBase(runs ...string) func(f *movedMergeGatesFix) {
	return func(f *movedMergeGatesFix) { f.set(movedMergeGatesTip+".checks", movedMergeCommandChecks(runs...)) }
}

// movedMergeCommandRed is events.tsv's main-red line of key, a repo and its base, red at movedMergeGatesLater.
func movedMergeCommandRed(key string) string {
	return "2026-10-18T10:00:00Z\tmain-red\t" + movedMergeGatesLater + "\t-\t" + key + " test (failure)\n"
}

// If merge stopped asking red_base before a story PR's merge or its enqueue, took a base, a required check or
// an events.tsv it cannot read for a green one, or held a red's own fix or a board PR, more code would land on
// a red main, or its fix never would: the case named for it goes red.
func TestMovedMergeCommandRedBase(t *testing.T) {
	const events, red = "proj/.swarm/events.tsv", "main is red at 7777777: "
	const required = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]`
	lint := movedMergeCommandBase("test", "success", "lint", "failure")
	green := movedMergeCommandBase("test", "success")
	// update makes main's head green but for a failed job named Dependabot, whose workflow run is at path.
	update := func(f *movedMergeGatesFix, path string) {
		f.set(movedMergeGatesTip+".checks", `{"total_count":2,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"},`+
			`{"name":"Dependabot","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/9/job/1"}]}`,
			movedMergeGatesTip+".runs", `{"total_count":1,"workflow_runs":[{"id":9,"path":"`+path+`","event":"dynamic","head_sha":"`+movedMergeGatesTip+
				`","run_attempt":1,"status":"completed","conclusion":"failure"}]}`)
	}
	// fixing logs a red of key and puts its fix-main story on the board: ready, or in review with PR 7 in story s's place.
	fixing := func(f *movedMergeGatesFix, key string, own bool) {
		f.write(events, movedMergeCommandRed(key))
		if !own {
			f.story(movedMergeCommandFix, "status: ready", "kind: code")
			return
		}
		f.dropStory()
		f.story(movedMergeCommandFix, "status: review", "prs: "+movedMergeCommandURL, "kind: code")
	}
	wasRed := "main-red " + movedMergeGatesLater + " o/r main test (failure)|"
	cleared := "|main-green " + movedMergeGatesM + " o/r main " + movedMergeGatesLater + "|"
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "red", setup: lint, says: []string{"merge: " + red + "lint (failure); nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then"}},
		{name: "red, with a merge queue", setup: func(f *movedMergeGatesFix) {
			lint(f)
			f.set("mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}`)
		}, says: []string{red + "lint (failure)"}},
		{name: "a red scheduled run", setup: movedMergeCommandBase("test", "success", "argo-status (scheduled)", "failure"),
			says: []string{red + "argo-status (scheduled) (failure);"}},
		{name: "red on a check it does not require", setup: func(f *movedMergeGatesFix) { lint(f); f.set("rules", required) }},
		{name: "red on a check it requires", setup: func(f *movedMergeGatesFix) {
			movedMergeCommandBase("test", "failure", "lint", "failure")(f)
			f.set("rules", required)
		}, says: []string{red + "test (failure); nothing but"}},
		{name: "red on a Dependabot update", setup: func(f *movedMergeGatesFix) { update(f, "dynamic/dependabot/dependabot-updates") }},
		{name: "red on its own job named Dependabot", setup: func(f *movedMergeGatesFix) { update(f, ".github/workflows/dependabot.yml") },
			says: []string{red + "Dependabot (failure); nothing but"}},
		{name: "a check still running", setup: movedMergeCommandBase("test", "success", "lint", "")},
		{name: "its required checks unread", setup: func(f *movedMergeGatesFix) { lint(f); f.set("branch.404", "Not Found") },
			says: []string{"cannot tell whether main is green at 7777777: lint (failure) is red there, and the checks main requires cannot be read: " +
				"gh api repos/o/r/branches/main/protection: gh: Not Found (HTTP 404); run swarm.sh merge again"}},
		{name: "its head unread", setup: func(f *movedMergeGatesFix) { f.set("fails", "/commits/main|gh: HTTP 502") },
			says: []string{"cannot tell whether main is green: its head cannot be read: gh: HTTP 502; run swarm.sh merge again"}},
		{name: "its CI unread", setup: func(f *movedMergeGatesFix) { f.set(movedMergeGatesTip+".checks.fail", "gh: HTTP 502") },
			says: []string{"cannot tell whether main is green at 7777777: ", "gh: HTTP 502"}},
		{name: "an open fix-main story", setup: func(f *movedMergeGatesFix) { fixing(f, "o/r main", false) },
			says: []string{movedMergeCommandFix + " is open, as main of o/r went red: nothing but a fix-main story's PR merges into main until that fix lands and CI there is green"}},
		{name: "a fix-main story whose red is cleared", setup: func(f *movedMergeGatesFix) {
			fixing(f, "o/r main", false)
			f.write(events, f.read(events)+"2026-10-18T11:00:00Z\tmain-green\t"+movedMergeGatesTip+"\t-\to/r main "+movedMergeGatesLater+"\n")
			green(f)
		}, events: wasRed + "main-green " + movedMergeGatesTip + " o/r main " + movedMergeGatesLater + "|" + movedMergeGatesDone},
		{name: "a red with no story, green since", setup: func(f *movedMergeGatesFix) {
			f.write(events, movedMergeCommandRed("o/r main"))
			green(f)
		}, events: wasRed + "merge s ok|main-ci s ok" + cleared + "reconcile s ok (finished)"},
		{name: "the fix-main story's own PR", setup: func(f *movedMergeGatesFix) { lint(f); fixing(f, "o/r main", true) },
			events: wasRed + strings.ReplaceAll("merge s ok|main-ci s ok"+cleared+"reconcile s ok (finished)", " s ok", " "+movedMergeCommandFix+" ok")},
		{name: "another repo's fix-main story's PR", setup: func(f *movedMergeGatesFix) { lint(f); fixing(f, "o/rxx main", true) },
			says: []string{red + "lint (failure)"}},
		{name: "a --board PR", args: []string{"--board", movedMergeCommandURL}, setup: func(f *movedMergeGatesFix) { lint(f); f.dropStory() }},
	})
	t.Run("events.tsv unread", func(t *testing.T) {
		t.Parallel()
		if os.Getuid() == 0 {
			t.Skip("root reads a file with no read permission")
		}
		f := movedMergeGatesNew(t)
		f.write(events, movedMergeCommandRed("o/r main"))
		mode := func(m os.FileMode) {
			if err := os.Chmod(f.root+"/"+events, m); err != nil {
				t.Fatal(err)
			}
		}
		mode(0o200)
		code, out := f.run("merge", movedMergeCommandURL)
		mode(0o600)
		want := "cannot tell whether a fix-main story is open for main: " + f.root + "/" + events + " cannot be read"
		if n := len(f.calls("pr merge ")); code != 1 || n != 0 || !strings.Contains(out, want) {
			t.Errorf("exit %d with %d merges, want 1 with none, saying %q:\n%s", code, n, want, out)
		}
	})
}

// If merge --lead stopped pinning the head or waiting for main's CI, or ran the story's end, a lead's own PR
// could merge at a head nobody checked, or run a reconcile, which would finish story t, whose PR has merged too:
// red here.
func TestMovedMergeCommandLead(t *testing.T) {
	t.Parallel()
	const url = movedMergeCommandURL
	f := movedMergeGatesNew(t)
	f.dropStory()
	f.story("t", "status: review", "prs: https://github.com/o/r/pull/8")
	f.set("headref", "lead/fix")
	f.check(movedMergeGatesCase{name: "--lead", args: []string{"--lead", url}, calls: map[string]int{movedMergeCommandPin: 1},
		events: "merge " + url + " lead PR: no story or epic lists " + url + ", so it merges as the lead's own|merge " + url + " ok|main-ci " + url + " ok"})
}

// If merge asked gh anything, or merged, with the lead's release freeze there, or held on once it is gone, a
// story could land in a release's midst, or none ever again: red here.
func TestMovedMergeCommandFreeze(t *testing.T) {
	t.Parallel()
	const freeze = "proj/.swarm/release-freeze"
	f := movedMergeGatesNew(t)
	f.write(freeze, "0.48.11 2026-12-25T12:30Z\n")
	f.refused([]string{movedMergeCommandURL}, "merge: held: release freeze for v0.48.11 since 2026-12-25T12:30Z; rerun this merge after the lead lifts it")
	if calls := f.calls(); len(calls) != 0 {
		t.Errorf("a frozen merge called gh: %q", calls)
	}
	if err := os.Remove(f.root + "/" + freeze); err != nil {
		t.Fatal(err)
	}
	f.merged(movedMergeCommandURL)
}

// If merge read merge_costs or merge_protected as off once on, let one lift the other's hold or the
// dropped-lines one, or logged a lifted hold under any but the item it merges, a PR the user let through would
// wait on them, one they did not would merge unseen, or a parent's own hold be hidden: red here.
func TestMovedMergeCommandSettings(t *testing.T) {
	t.Parallel()
	const url, costs, protected = movedMergeCommandURL, "merge_costs = on", "merge_protected = on"
	const lifted, path = "merge s " + movedMergeCommandLift + "|", "merge s " + movedMergeCommandPath + "|"
	money := func(paths ...string) func(f *movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.fresh("costs: money"); f.changes(paths...) }
	}
	for _, c := range []struct {
		name, config string
		setup        func(f *movedMergeGatesFix)
		args         []string
		hold         string // merge refuses with it; "": it merges, once
		events       string // whose lifted lines merge prints too
	}{
		{name: "costs", config: costs, setup: money(), events: lifted + movedMergeGatesDone},
		{name: "costs, --board", config: costs, setup: money(), args: []string{"--board"},
			events: "merge " + url + " " + movedMergeCommandLift + "|merge " + url + " ok|main-ci " + url + " ok"},
		{name: "costs, a costly parent", config: costs, setup: func(f *movedMergeGatesFix) {
			f.story("s", "status: blocked", "depends_on: [p]", "prs: "+url)
			f.story("p", "status: review", "costs: money", "prs: https://github.com/o/r/pull/8")
			f.write("proj/docs/epics/e.md", movedMergeGatesItem("status: review", "prs: "+url)+"\n# e\n")
			f.set("state.8", "OPEN")
		}, events: "merge e costs: p has costs: money, merged under merge_costs = on|merge e ok|main-ci e ok|reconcile s ok (finished)|reconcile e ok (finished)"},
		{name: "costs, a protected path", config: costs, setup: money(movedMergeCommandWF), hold: "protected",
			events: lifted + "merge s held: s changes " + movedMergeCommandWF + ", which only the user merges; the user merges it"},
		{name: "both", config: costs + "\n" + protected, setup: money(movedMergeCommandWF), events: lifted + path + movedMergeGatesDone},
		{name: "protected, costly", config: protected, setup: money(movedMergeCommandWF), hold: "money", events: "merge s held: s costs money; the user merges it"},
		{name: "protected, a dropped base line", config: protected, setup: movedMergeCommandDropped, hold: "dropped-lines",
			events: path + "merge s held: s (dropped base lines: 1, first f: main-added); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, c.config)
			c.setup(f)
			code, out := f.run(append(append([]string{"merge"}, c.args...), url)...)
			wantCode, wantMerges := 0, 1
			if c.hold != "" {
				wantCode, wantMerges = 1, 0
			}
			if n := len(f.calls("pr merge ")); code != wantCode || n != wantMerges {
				t.Errorf("exit %d with %d merges, want %d with %d:\n%s", code, n, wantCode, wantMerges, out)
			}
			if f.events() != c.events || f.hold() != c.hold {
				t.Errorf("events %q, hold=%q; want %q, hold=%q", f.events(), f.hold(), c.events, c.hold)
			}
			for _, e := range strings.Split(c.events, "|") {
				if line := strings.SplitN(e, " ", 3)[2]; strings.Contains(line, "merged under") && !strings.Contains(out, line+"\n") {
					t.Errorf("merge does not say %q:\n%s", line, out)
				}
			}
		})
	}
}

// movedMergeCommandDropped makes PR 7 one that changes movedMergeCommandWF, its head a merge of main that lost
// main's line main-added.
func movedMergeCommandDropped(f *movedMergeGatesFix) {
	f.t.Helper()
	w, bare := f.root+"/w", f.root+"/o/r.git"
	f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w", "f", "one\ntwo\nthree\nfour\n")
	f.git(w, "branch", "drop")
	f.commitFiles("w", "f", "one\ntwo\nthree-main\nmain-added\nfour\n")
	f.git(w, "push", "-q", bare, "main")
	f.git(f.root, "clone", "-q", bare, f.root+"/r")
	f.git(w, "checkout", "-q", "drop")
	f.commitFiles("w", "f", "one\ntwo\nthree-pr\nfour\n")
	f.conflict(w)
	f.prHead("w", bare, f.commitFiles("w", "f", "one\ntwo\nthree-pr\nthree-main\nfour\n"))
	f.changes(movedMergeCommandWF)
}

// If a passed review's hand-off, run from the review agent's own pane, left the PR a draft, did not log the
// pass or put the story in review, or merged a head it did not pin, no story would merge unattended, or one
// would at a head nobody reviewed: red here. With merge_costs off, that same merge is the user's.
func TestMovedMergeCommandHandoff(t *testing.T) {
	t.Parallel()
	const url = movedMergeCommandURL
	head := movedMergeGatesHead
	for _, config := range []string{"merge_costs = on", "merge_costs = off"} {
		t.Run(config, func(t *testing.T) {
			t.Parallel()
			f := movedMergeGatesNew(t, config)
			f.story("s", "status: building", "costs: money")
			f.set("draft", "true")
			writeExecutable(t, f.bin+"/herdr", "#!/bin/sh\n[ \"$1 $2\" = 'agent list' ] && echo '{\"result\":{\"agents\":[{\"name\":\"review-s\",\"agent_status\":\"working\",\"pane_id\":\"w:r\"}]}}'\n")
			f.write("proj/.swarm/state/r", "w:r review-s\n")
			f.write("proj/.swarm/agents.tsv", "2026-10-26\treview\treview-s\tclaude\tsonnet\thigh\t-\n")
			f.write("proj/.swarm/reviews/s.md", "head: "+head+"\n\n## Findings\n\nNone.\n")
			f.extra = []string{mergeHerdrEnv + "=1", "HERDR_PANE_ID=w:r"}

			code, out := f.run("_pr-ready", "s", url)
			want := "marked ready for review: " + url + " at " + head + ", a draft until s's review passed on 1111111\n"
			if n := len(f.calls("pr ready " + url)); code != 0 || out != want || n != 1 {
				t.Errorf("_pr-ready: exit %d, %d gh pr ready calls, says %q; want 0, 1, %q", code, n, out, want)
			}
			code, out = f.run("review", "s", "--head", head, url)
			state := f.read(movedMergeGatesState)
			if code != 0 || !strings.HasSuffix(out, "review: s "+url+"\n") || !strings.Contains(state, "status: review\n") || !strings.Contains(state, "prs: "+url+"\n") {
				t.Errorf("review --head: exit %d, says %q, s's state %q; want 0 and s in review on %s", code, out, state, url)
			}
			if !strings.Contains(f.events(), "review-finished s ok") {
				t.Errorf("review --head logged no pass of s: %q", f.events())
			}
			code, out = f.run("merge", "--head", head, url)
			merges, pinned := f.calls("pr merge "), f.calls(movedMergeCommandPin)
			if strings.HasSuffix(config, "off") {
				if code != 1 || len(merges) != 0 || !strings.Contains(out, "merge: held: s costs money; the user merges it") || f.hold() != "money" {
					t.Errorf("merge --head: exit %d, merges %q, hold=%q; want 1, none, hold=money:\n%s", code, merges, f.hold(), out)
				}
				return
			}
			if code != 0 || len(merges) != 1 || len(pinned) != 1 || !strings.Contains(out, movedMergeCommandLift) {
				t.Errorf("merge --head: exit %d, merges %q; want 0, %q alone, saying %q:\n%s", code, merges, movedMergeCommandPin, movedMergeCommandLift, out)
			}
		})
	}
}

// If merge stopped marking a green draft ready, merged in the run that marked it, or went on past a draft gh
// cannot mark, every story PR would stop at gh pr merge, or merge before the workflows its marking starts; if it
// marked a red one, a PR whose CI failed would ask for a review: red here.
func TestMovedMergeCommandDraft(t *testing.T) {
	const url = movedMergeCommandURL
	draft := func(kv ...string) func(f *movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.set(append(kv, "draft", "true")...) }
	}
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "gh pr ready fails", setup: draft("fails", "pr ready|gh: HTTP 403"),
			says: []string{"merge: " + url + " is a draft, which gh pr merge refuses, and gh pr ready failed: gh pr ready failed (exit 1): gh: HTTP 403"}},
		{name: "red", setup: draft(movedMergeGatesHead+".checks", movedMergeCommandChecks("test", "failure")),
			says: []string{"test (failure)"}, calls: map[string]int{"pr ready": 0}},
		{name: "a check that waits for a person", setup: draft(movedMergeGatesHead+".checks", movedMergeCommandChecks("test", "success", "lint", "action_required")),
			says: []string{"lint (action_required)"}, calls: map[string]int{"pr ready": 0}},
	})
	t.Run("green", func(t *testing.T) {
		t.Parallel()
		f := movedMergeGatesNew(t)
		draft()(f)
		f.refused([]string{url}, "merge: marked ready for review: "+url+" was a draft, which gh pr merge refuses, and a workflow that runs when a PR is marked ready "+
			"may start again on 1111111: run swarm.sh merge again once swarm.sh wait-pr --head "+movedMergeGatesHead+" "+url+" exits 0")
		f.merged(url)
		if n := len(f.calls("pr ready " + url)); n != 1 {
			t.Errorf("two merges marked the PR ready %d times, want once, by the first", n)
		}
	})
}

// If reconcile took a base whose checks passed but whose workflow run never started for a green one, it would
// clear main's red and retire its fix-main story while main is still broken; if it asked for a check run where
// CI posts only commit statuses, that red would never clear: red here.
func TestMovedMergeCommandClears(t *testing.T) {
	t.Parallel()
	const fix = "proj/docs/stories/" + movedMergeCommandFix + ".md"
	f := movedMergeGatesNew(t)
	f.dropStory()
	f.story(movedMergeCommandFix, "status: ready", "kind: code")
	f.write("proj/.swarm/events.tsv", movedMergeCommandRed("o/r main"))
	f.set(movedMergeGatesTip+".checks", movedMergeCommandChecks(),
		movedMergeGatesTip+".status", `{"total_count":1,"statuses":[{"context":"test","state":"success","target_url":""}]}`)
	for _, c := range []struct {
		conclusion string
		clears     bool
	}{{"startup_failure", false}, {"success", true}} {
		f.set(movedMergeGatesTip+".runs", movedMergeGatesRun("ci", "push", movedMergeGatesTip, "completed", strconv.Quote(c.conclusion)))
		code, out := f.run("reconcile")
		green := strings.Contains(f.events(), "main-green "+movedMergeGatesTip+" o/r main "+movedMergeGatesLater)
		if code != 0 || green != c.clears || (f.read(fix) == "") != c.clears {
			t.Errorf("a green status beside a run that ended %s: exit %d, main-green %t, the fix-main story there %t; want 0, %t, %t:\n%s",
				c.conclusion, code, green, f.read(fix) != "", c.clears, !c.clears, out)
		}
	}
}

// If merge took a required status that keeps its run's URL for the stale one once the run's rerun had posted it
// green, or read another attempt's log than the first of a run GitHub did not list, a flake would hold main as
// red until the wait ended, or be logged with no FAIL line: red here.
func TestMovedMergeCommandRerunStatus(t *testing.T) {
	t.Parallel()
	const rerun, log = "run rerun 99", "run view 99"
	status := func(state, at string) string {
		return `{"total_count":1,"statuses":[{"context":"test","state":"` + state + `","target_url":"https://github.com/o/r/actions/runs/99","updated_at":"2026-10-22T10:0` + at + `:00Z"}]}`
	}
	f := movedMergeGatesNew(t)
	f.set("rules", movedMergeAfterRequireTest, movedMergeGatesM+".checks", movedMergeCommandChecks(),
		movedMergeGatesM+".status", status("failure", "0"), rerun, "", log, "test\tRun tests\t2026-10-18T10:00:01.1Z FAIL tests/x_test.sh")
	f.locked(func() {
		f.onCall = func(line string) {
			if strings.HasPrefix(line, rerun) {
				f.set(movedMergeGatesM+".status", status("success", "5"))
			}
		}
	})
	const want, first = "flaky: test (FAIL tests/x_test.sh), green on rerun", log + " --repo o/r --attempt 1 --log-failed"
	if out := f.merged(movedMergeCommandURL); !strings.Contains(out, want) || len(f.calls(first)) != 1 || len(f.calls(rerun)) != 1 {
		t.Errorf("merge does not say %q, or did not rerun run 99 once and read attempt 1's log once: calls %q:\n%s", want, f.calls("run "), out)
	}
}

// If merge said a rerun was under way once it had finished green, the story of main's red would send its
// builder to wait on a run that is over: red here. Run 98's lint goes green on its rerun, and then run 99's
// test goes red and gh refuses its rerun.
func TestMovedMergeCommandRerunDone(t *testing.T) {
	t.Parallel()
	f, sha := movedMergeGatesNew(t), movedMergeGatesM
	main := func(checks, runs []string) {
		f.set(sha+".checks", movedMergeAfterPage("check_runs", checks...), sha+".runs", movedMergeAfterPage("workflow_runs", runs...))
	}
	main([]string{movedMergeAfterRun("lint", "failure", 98), movedMergeAfterRun("test", "", 99)},
		[]string{movedMergeAfterWorkflowRun("lint", sha, "failure", 98), movedMergeAfterWorkflowRun("ci", sha, "", 99)})
	f.set("run rerun 98", "", "rules", strings.Replace(movedMergeAfterRequireTest, `{"context":"test"}`, `{"context":"test"},{"context":"lint"}`, 1))
	f.locked(func() {
		f.onCall = func(line string) {
			if strings.HasPrefix(line, "run rerun 98") {
				main([]string{strings.Replace(movedMergeAfterRun("lint", "success", 98), "/job/5", "/job/6", 1), movedMergeAfterRun("test", "failure", 99)},
					[]string{strings.Replace(movedMergeAfterWorkflowRun("lint", sha, "success", 98), `"run_attempt":1`, `"run_attempt":2`, 1), movedMergeAfterWorkflowRun("ci", sha, "failure", 99)})
			}
		}
	})
	code, out := f.run("merge", movedMergeCommandURL)
	if code != 1 || !strings.Contains(out, "note: A rerun of run 99's failed jobs was refused") || strings.Contains(out, "is under way") {
		t.Errorf("exit %d, want 1, with run 99's rerun refused and none under way:\n%s", code, out)
	}
}

// If merge forgot a red held for its rerun once the wait ran out with its run still going, a red main would read
// as a timeout, with no fix-main story, and stories would keep landing on it: red here.
func TestMovedMergeCommandRunOutlasts(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	f.extra = []string{mergeCISecondsVar + "=0.5", mergePollVar + "=0.25"}
	f.set("rules", movedMergeAfterRequireTest, movedMergeGatesM+".checks", movedMergeAfterPage("check_runs", movedMergeAfterRun("test", "failure", 99)),
		movedMergeGatesM+".runs", movedMergeAfterPage("workflow_runs", movedMergeAfterWorkflowRun("ci", movedMergeGatesM, "", 99)))
	code, out := f.run("merge", movedMergeCommandURL)
	fix := f.read("proj/docs/stories/fix-main-" + movedMergeGatesM[:7] + ".md")
	if reruns := f.calls("run rerun"); code != 1 || !strings.Contains(f.events(), "main-ci s red test (failure)") || fix == "" || len(reruns) != 0 {
		t.Errorf("exit %d, events %q, reruns %q, the fix-main story %q; want 1, main-ci red, no rerun and a story:\n%s", code, f.events(), reruns, fix, out)
	}
}
