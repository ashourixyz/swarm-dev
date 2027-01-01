package review

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	readyTestURL  = "https://github.com/o/svc/pull/10"
	readyTestHead = "1111111111111111111111111111111111111111"
	readyTestNew  = "2222222222222222222222222222222222222222"
	readyTestRel  = ".swarm/reviews/s1.md"
	readyTestView = "pr view " + readyTestURL + " --json " + ReadyFields
	readyTestMark = "pr ready " + readyTestURL
	// readyTestThreads is the read of the PR's review threads, which the pass makes before it marks.
	readyTestThreads = "api graphql --hostname github.com -f query=" + ThreadsQuery + " -f owner=o -f name=svc -F number=10"
)

// readyTestPass is a review agent's pass of readyTestHead: nothing to fix, one point it declined.
const readyTestPass = "head: " + readyTestHead + "\n\n## Findings\n\nnone\n\n## Handled by the review agent\n\n- codex, a.go:1: a nit (declined: nit)\n"

// readyTestGh is a gh stub: it logs each call, answers gh pr view with view (or fails it with viewErr),
// the read of the PR's review threads with threads (a page with none when it is empty, or fails it
// with threadsErr) and gh pr ready with nothing (or fails it with readyErr), and fails any other call.
type readyTestGh struct {
	calls                         *[]string
	view, threads                 string
	viewErr, readyErr, threadsErr string
}

func (h readyTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	*h.calls = append(*h.calls, call)
	switch call {
	case readyTestView:
		if h.viewErr != "" {
			return iface.GhResult{Exit: 1, Stderr: []byte(h.viewErr + "\n")}
		}
		return iface.GhResult{Stdout: []byte(h.view)}
	case readyTestThreads:
		if h.threadsErr != "" {
			return iface.GhResult{Exit: 1, Stderr: []byte(h.threadsErr + "\n")}
		}
		if h.threads == "" {
			return iface.GhResult{Stdout: []byte(threadsTestPage(readyTestHead, false))}
		}
		return iface.GhResult{Stdout: []byte(h.threads)}
	case readyTestMark:
		if h.readyErr != "" {
			return iface.GhResult{Exit: 1, Stderr: []byte(h.readyErr + "\n")}
		}
		return iface.GhResult{}
	}
	return iface.GhResult{Exit: 2, Stderr: []byte("unexpected gh call " + call)}
}

// readyTestPR is gh pr view's answer for an OPEN PR at head, a draft or not.
func readyTestPR(head string, draft bool) string {
	d := "false"
	if draft {
		d = "true"
	}
	return `{"state":"OPEN","isDraft":` + d + `,"headRefOid":"` + head + `"}`
}

// readyTestRun runs AfterPass for story s1 on readyTestURL, with the findings file text (none when
// found is false), and gives what it did, its line and the gh calls it made.
func readyTestRun(h readyTestGh, text string, found bool) (ReadyDone, string, []string) {
	var calls []string
	h.calls = &calls
	done, line := AfterPass(h, ReadyReview{Slug: "s1", Rel: readyTestRel, Text: text, Found: found}, readyTestURL)
	return done, line, calls
}

// If the review's pass stops marking its draft PR ready, marks it without first reading the PR, marks
// another PR, or stops saying what it did, this goes red.
func TestAfterPassMarksAPassedDraftReady(t *testing.T) {
	done, line, calls := readyTestRun(readyTestGh{view: readyTestPR(readyTestHead, true)}, readyTestPass, true)
	want := "marked ready for review: " + readyTestURL + " at " + readyTestHead + ", a draft until s1's review passed on 1111111"
	if done != ReadyMarked || line != want {
		t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, ReadyMarked, want)
	}
	if got, w := strings.Join(calls, "\n"), readyTestView+"\n"+readyTestThreads+"\n"+readyTestMark; got != w {
		t.Errorf("gh calls:\n%s\nwant:\n%s", got, w)
	}
}

// A head that swarm.sh merge or review --head made by merging the base into the passed head brings
// only the base's code, and review --head hands it on, so it is marked as the passed head is. If the
// step stops following those heads back (the user is handed a draft), follows one that names another
// head, a head of its own or a cut SHA, or follows more than ten, this goes red.
func TestAfterPassMarksAHeadThatOnlyMergesTheBaseIn(t *testing.T) {
	third := strings.Repeat("3", 40)
	chain := map[string]string{}
	h := readyTestHead
	for i := range readyLinks {
		next := strings.Repeat(string("456789abcd"[i]), 40)
		chain[next] = h
		h = next
	}
	for _, tc := range []struct {
		name    string
		carried map[string]string
		head    string
		done    ReadyDone
	}{
		{"one merge of the base", map[string]string{readyTestNew: readyTestHead}, readyTestNew, ReadyMarked},
		{"two", map[string]string{third: readyTestNew, readyTestNew: readyTestHead}, third, ReadyMarked},
		{"ten", chain, h, ReadyMarked},
		{"from another head", map[string]string{readyTestNew: third}, readyTestNew, ReadyMoved},
		{"from itself", map[string]string{readyTestNew: readyTestNew}, readyTestNew, ReadyMoved},
		{"from a cut head", map[string]string{readyTestNew: "1111111"}, readyTestNew, ReadyMoved},
		{"eleven", func() map[string]string {
			m := map[string]string{third: h}
			for k, v := range chain {
				m[k] = v
			}
			return m
		}(), third, ReadyMoved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			gh := readyTestGh{calls: &calls, view: readyTestPR(tc.head, true), threads: threadsTestPage(tc.head, false)}
			done, line := AfterPass(gh, ReadyReview{Slug: "s1", Rel: readyTestRel, Text: readyTestPass, Found: true, Carried: tc.carried}, readyTestURL)
			if done != tc.done {
				t.Errorf("AfterPass gave %d, %q; want %d", done, line, tc.done)
			}
			if want := ", which " + tc.head[:7] + " adds only merges of the base to"; tc.done == ReadyMarked && !strings.HasSuffix(line, want) {
				t.Errorf("AfterPass's line %q does not end %q", line, want)
			}
		})
	}
}

// A round with findings writes them to the round file, never the findings file, so the PR's findings
// file is missing, or is a stop or an older head's record. If any of these marks the draft ready, or
// reads the PR at all, the user could merge a PR whose review has not passed, and this goes red.
func TestAfterPassLeavesARoundWithFindingsADraft(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		found      bool
		why        string
	}{
		{"no findings file", "", false, "s1 has no review file (" + readyTestRel + ")"},
		{"a finding to fix", "head: " + readyTestHead + "\n\n## Findings\n\n- ci, a.go:3: the test is red\n", true,
			readyTestRel + " is no pass: it lists a finding to fix"},
		{"a finding with no list mark", "head: " + readyTestHead + "\n## Findings\nnoted: a.go:3 is wrong\n", true,
			readyTestRel + " is no pass: it lists a finding to fix"},
		{"a step-up failed stop", "head: " + readyTestHead + "\n\n## Findings\n\n- step-up failed: s1\n\n## Handled by the review agent\n\nnone\n", true,
			readyTestRel + " is no pass: it lists a finding to fix"},
		{"a stop", "head: " + readyTestHead + "\nstopped: no fix pushed\n", true,
			readyTestRel + " is no pass: it has no ## Findings section"},
		{"a head moved", "head: " + readyTestHead + "\nhead moved: " + readyTestNew + "\n## Findings\n\nnone\n", true,
			readyTestRel + " is no pass: it says the head moved"},
		{"no head", "## Findings\n\nnone\n", true, readyTestRel + " is no pass: it names no head"},
		{"a cut head", "head: 1111111\n\n## Findings\n\nnone\n", true, readyTestRel + ` is no pass: its head "1111111" is not a full SHA`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done, line, calls := readyTestRun(readyTestGh{view: readyTestPR(readyTestHead, true)}, tc.text, tc.found)
			want := "not marked ready: " + readyTestURL + " is left as it is, as " + tc.why
			if done != ReadyNot || line != want {
				t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, ReadyNot, want)
			}
			if len(calls) != 0 {
				t.Errorf("AfterPass called gh %q; want no call", calls)
			}
		})
	}
}

// If a pass stops reading a findings line of none (bare, after a list mark, or as "no findings") as no
// finding, a passed review would leave its PR a draft, and this goes red.
func TestReadyPassedReadsNoneAsNoFinding(t *testing.T) {
	for _, none := range []string{"none", "- none", "* None.", "No findings", "no findings: codex came back clean"} {
		text := "head: " + readyTestHead + "\n\n## Findings\n\n" + none + "\n\n## Handled by the review agent\n\n- codex, a.go:1: x (declined: nit)\n"
		if head, why := ReadyPassed(text); head != readyTestHead || why != "" {
			t.Errorf("ReadyPassed with %q under ## Findings gave %q, %q; want %q, no why", none, head, why, readyTestHead)
		}
	}
}

// If the review's pass turns a PR that is already ready back into a draft, or calls gh pr ready on it,
// or stops saying it left it, this goes red.
func TestAfterPassLeavesAReadyPRAsItIs(t *testing.T) {
	done, line, calls := readyTestRun(readyTestGh{view: readyTestPR(readyTestHead, false)}, readyTestPass, true)
	if want := "left as it is: " + readyTestURL + " is not a draft"; done != ReadyLeft || line != want {
		t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, ReadyLeft, want)
	}
	if got, want := strings.Join(calls, "\n"), readyTestView+"\n"+readyTestThreads; got != want {
		t.Errorf("gh calls:\n%s\nwant only:\n%s", got, want)
	}
}

// A review bot's thread still unresolved on the PR means its review has not passed. If the pass marks
// the draft ready all the same, leaves a ready PR as if it passed, names no thread, or reads a failed
// read of the threads as none or as a failure to go on past (exit 3, after which the brief hands the PR
// on and may merge it), the user or the agent could merge a PR with a bot's point still open, and a row
// goes red. A repo with no review bot has no bot thread: its draft is marked after the one read, as before.
func TestAfterPassHoldsOnAnOpenBotThread(t *testing.T) {
	open := threadsTestPage(readyTestHead, false, threadsTestBot, threadsTestPerson)
	person := threadsTestPage(readyTestHead, false, threadsTestPerson, threadsTestDone)
	for _, tc := range []struct {
		name string
		gh   readyTestGh
		done ReadyDone
		line string
	}{
		{"an open bot thread holds a draft", readyTestGh{view: readyTestPR(readyTestHead, true), threads: open}, ReadyNot,
			"not marked ready: " + readyTestURL + " is left as it is, as a review bot's thread on it is unresolved, so the review has not passed: open review-bot thread: a.go:12: _Potential issue_"},
		{"and a ready PR", readyTestGh{view: readyTestPR(readyTestHead, false), threads: open}, ReadyNot, ""},
		{"a failed read is no answer, and hands nothing on", readyTestGh{view: readyTestPR(readyTestHead, true), threadsErr: "HTTP 502"}, ReadyNot,
			"not marked ready: " + readyTestURL + " is left as it is, as its review threads cannot be read, so the review has not passed: gh api graphql failed (exit 1): HTTP 502"},
		{"and on a ready PR", readyTestGh{view: readyTestPR(readyTestHead, false), threadsErr: "HTTP 502"}, ReadyNot, ""},
		{"a person's thread and a resolved one do not hold", readyTestGh{view: readyTestPR(readyTestHead, true), threads: person}, ReadyMarked, ""},
		{"a repo with no review bot passes", readyTestGh{view: readyTestPR(readyTestHead, true)}, ReadyMarked, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done, line, calls := readyTestRun(tc.gh, readyTestPass, true)
			if done != tc.done || (tc.line != "" && line != tc.line) {
				t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, tc.done, tc.line)
			}
			marked := slices.Contains(calls, readyTestMark)
			if marked != (tc.done == ReadyMarked) || !slices.Contains(calls, readyTestThreads) {
				t.Errorf("gh calls %q: marked %v, want %v, after one read of the threads", calls, marked, tc.done == ReadyMarked)
			}
		})
	}
}

// If the pass marks a draft whose head moved since the review (a push nobody reviewed), or a PR that
// is no longer open, this goes red.
// A moved head is ReadyMoved, which the brief goes on past to review's own moved-head refusal; a PR
// that is not open is ReadyNot, on which it hands nothing on. If the two swap, this goes red too.
func TestAfterPassRefusesAMovedHeadAndAShutPR(t *testing.T) {
	for _, tc := range []struct {
		name, view, why string
		done            ReadyDone
	}{
		{"moved head", readyTestPR(readyTestNew, true), "its head is 2222222, not 1111111, the head s1's review passed", ReadyMoved},
		{"merged", `{"state":"MERGED","isDraft":true,"headRefOid":"` + readyTestHead + `"}`, "it is MERGED, not open", ReadyNot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done, line, calls := readyTestRun(readyTestGh{view: tc.view}, readyTestPass, true)
			if want := "not marked ready: " + readyTestURL + " is left as it is, as " + tc.why; done != tc.done || line != want {
				t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, tc.done, want)
			}
			if got := strings.Join(calls, "\n"); got != readyTestView {
				t.Errorf("gh calls:\n%s\nwant only:\n%s", got, readyTestView)
			}
		})
	}
}

// A push between the read of the PR and the read of its threads is a head nobody reviewed. If the step
// marked the draft on the older head's word, the PR could merge unreviewed: this goes red.
func TestAfterPassRefusesAHeadTheThreadsReadFindsMoved(t *testing.T) {
	done, line, calls := readyTestRun(readyTestGh{view: readyTestPR(readyTestHead, true), threads: threadsTestPage(readyTestNew, false)}, readyTestPass, true)
	want := "not marked ready: " + readyTestURL + " is left as it is, as its head moved from 1111111 to 2222222 while it was read, past the head s1's review passed"
	if done != ReadyMoved || line != want {
		t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, ReadyMoved, want)
	}
	if got := strings.Join(calls, "\n"); got != readyTestView+"\n"+readyTestThreads {
		t.Errorf("gh calls:\n%s\nwant the two reads and no mark", got)
	}
}

// If a read that fails, or gives no isDraft or a cut head, counts as a PR to leave or mark, or a
// failed gh pr ready counts as marked, this goes red.
func TestAfterPassFailsOnAFailedReadOrMark(t *testing.T) {
	for _, tc := range []struct {
		name string
		gh   readyTestGh
		done ReadyDone
		line string
	}{
		{"view fails", readyTestGh{viewErr: "HTTP 502: Bad Gateway"}, ReadyUnread,
			readyTestURL + " is left as it is, as it cannot be read: gh pr view failed (exit 1): HTTP 502: Bad Gateway"},
		{"no isDraft", readyTestGh{view: `{"state":"OPEN","headRefOid":"` + readyTestHead + `"}`}, ReadyUnread,
			readyTestURL + " is left as it is, as it cannot be read: gh pr view gave no state, isDraft or headRefOid"},
		{"isDraft not a bool", readyTestGh{view: `{"state":"OPEN","isDraft":"true","headRefOid":"` + readyTestHead + `"}`}, ReadyUnread, ""},
		{"a cut head", readyTestGh{view: `{"state":"OPEN","isDraft":true,"headRefOid":"1111111"}`}, ReadyUnread,
			readyTestURL + ` is left as it is, as it cannot be read: gh pr view gave the head "1111111", not a full SHA`},
		{"ready fails", readyTestGh{view: readyTestPR(readyTestHead, true), readyErr: "GraphQL: Resource not accessible by integration"}, ReadyFailed,
			readyTestURL + " is still a draft: gh pr ready failed (exit 1): GraphQL: Resource not accessible by integration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done, line, _ := readyTestRun(tc.gh, readyTestPass, true)
			if done != tc.done || (tc.line != "" && line != tc.line) {
				t.Errorf("AfterPass gave %d, %q; want %d, %q", done, line, tc.done, tc.line)
			}
		})
	}
}

// If swarm.sh merge's step stops marking an open draft ready (gh pr merge then refuses it), stops
// saying to wait for the head's CI before merging (a workflow that runs when a PR is marked ready
// starts again on it), marks a draft whose head moved since merge's checks (a push nobody reviewed),
// marks a ready or closed PR, prints a line for a PR it left, or counts a failed read or mark as done,
// this goes red.
func TestAtMergeMarksOnlyAnOpenDraft(t *testing.T) {
	for _, tc := range []struct {
		name  string
		gh    readyTestGh
		done  ReadyDone
		line  string
		calls string
	}{
		{"draft", readyTestGh{view: readyTestPR(readyTestNew, true)}, ReadyMarked,
			"marked ready for review: " + readyTestURL + " was a draft, which gh pr merge refuses, and a workflow that runs when a PR is marked ready may start again on 2222222: " +
				"run swarm.sh merge again once swarm.sh wait-pr --head " + readyTestNew + " " + readyTestURL + " exits 0", readyTestView + "\n" + readyTestThreads + "\n" + readyTestMark},
		{"moved head", readyTestGh{view: readyTestPR(readyTestHead, true)}, ReadyMoved,
			"not marked ready: " + readyTestURL + " is left a draft, as its head is 1111111, not 2222222, the head merge checked: review the new head", readyTestView},
		{"ready", readyTestGh{view: readyTestPR(readyTestNew, false)}, ReadyLeft, "", readyTestView + "\n" + readyTestThreads},
		{"closed draft", readyTestGh{view: `{"state":"CLOSED","isDraft":true,"headRefOid":"` + readyTestNew + `"}`}, ReadyLeft, "", readyTestView},
		{"view fails", readyTestGh{viewErr: "HTTP 502"}, ReadyUnread,
			"whether " + readyTestURL + " is a draft is unknown, as it cannot be read: gh pr view failed (exit 1): HTTP 502", readyTestView + "\n" + readyTestThreads},
		{"ready fails", readyTestGh{view: readyTestPR(readyTestNew, true), readyErr: "HTTP 403"}, ReadyFailed,
			readyTestURL + " is a draft, which gh pr merge refuses, and gh pr ready failed: gh pr ready failed (exit 1): HTTP 403", readyTestView + "\n" + readyTestThreads + "\n" + readyTestMark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			tc.gh.calls = &calls
			done, line := AtMerge(tc.gh, readyTestURL, readyTestNew, nil)
			if done != tc.done || line != tc.line {
				t.Errorf("AtMerge gave %d, %q; want %d, %q", done, line, tc.done, tc.line)
			}
			if got := strings.Join(calls, "\n"); got != tc.calls {
				t.Errorf("gh calls:\n%s\nwant:\n%s", got, tc.calls)
			}
		})
	}
}

// A bot may post its thread after the review's pass read the threads, or the pass's read may race it
// (GovAIUnit/cv-sift#107). If merge's step stops reading the threads again, the merge reaches GitHub,
// whose refusal of an unresolved thread names none, and this goes red: AtMerge must hold, naming the
// thread's path and line, on the PR the pass marked ready, on a draft it would mark, and on a PR whose read failed. A thread
// a person opened, or one by a login bot_logins does not name, holds nothing; one bot_logins names does.
func TestAtMergeHoldsOnABotThreadOpenedAfterThePass(t *testing.T) {
	var calls []string
	pass := readyTestGh{calls: &calls, view: readyTestPR(readyTestHead, true)}
	if done, line := AfterPass(pass, ReadyReview{Slug: "s1", Rel: readyTestRel, Text: readyTestPass, Found: true}, readyTestURL); done != ReadyMarked {
		t.Fatalf("the pass gave %d, %q; want it marked, its threads clean", done, line)
	}
	open := threadsTestPage(readyTestHead, false, threadsTestBot, threadsTestPerson)
	held := "held: open review-bot thread: a.go:12: _Potential issue_; the review agent sends it to the builder as a round, then merges the new head"
	named := threadsTestNode{id: "T4", path: "d.go", line: 4, login: "reviewer-x", kind: "User", body: "Missed case"}
	for _, tc := range []struct {
		name    string
		draft   bool
		viewErr string
		threads string
		bots    []string
		done    ReadyDone
		line    string
	}{
		{"marked ready at the pass", false, "", open, nil, ReadyNot, held},
		{"still a draft", true, "", open, nil, ReadyNot, held},
		{"a PR that cannot be read", false, "HTTP 502", open, nil, ReadyNot, held},
		{"a person's thread", false, "", threadsTestPage(readyTestHead, false, threadsTestPerson, threadsTestDone), nil, ReadyLeft, ""},
		{"a login bot_logins names", false, "", threadsTestPage(readyTestHead, false, named), []string{"reviewer-x"}, ReadyNot,
			"held: open review-bot thread: d.go:4: Missed case; the review agent sends it to the builder as a round, then merges the new head"},
		{"a login bot_logins does not name", false, "", threadsTestPage(readyTestHead, false, named), nil, ReadyLeft, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			gh := readyTestGh{calls: &calls, view: readyTestPR(readyTestHead, tc.draft), viewErr: tc.viewErr, threads: tc.threads}
			done, line := AtMerge(gh, readyTestURL, readyTestHead, tc.bots)
			if done != tc.done || line != tc.line {
				t.Errorf("AtMerge gave %d, %q; want %d, %q", done, line, tc.done, tc.line)
			}
			if slices.Contains(calls, readyTestMark) {
				t.Errorf("AtMerge marked a PR it held or left: %q", calls)
			}
		})
	}
}

// A read of the threads that fails is no answer: if merge's step reads it as no open thread, a bot's
// thread no read ruled out reaches the merge, and this goes red. It holds, naming the failed read.
func TestAtMergeHoldsWhenTheThreadsCannotBeRead(t *testing.T) {
	for _, view := range []string{readyTestPR(readyTestHead, false), readyTestPR(readyTestHead, true), ""} {
		var calls []string
		gh := readyTestGh{calls: &calls, view: view, threadsErr: "HTTP 502"}
		if view == "" {
			gh.viewErr = "HTTP 502"
		}
		done, line := AtMerge(gh, readyTestURL, readyTestHead, nil)
		want := "held: the review threads of " + readyTestURL + " cannot be read, so whether a review bot's thread is open is unknown: " +
			"gh api graphql failed (exit 1): HTTP 502; run swarm.sh merge again"
		if done != ReadyNot || line != want {
			t.Errorf("view %q: AtMerge gave %d, %q; want %d, %q", view, done, line, ReadyNot, want)
		}
		if slices.Contains(calls, readyTestMark) {
			t.Errorf("view %q: AtMerge marked a PR whose threads it could not read: %q", view, calls)
		}
	}
}
