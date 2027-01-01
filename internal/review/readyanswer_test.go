package review

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

// readyAnswerTest is one PR as ReadyAnswer's reads give it. readyAnswerTestReady is a ready one, and a
// case changes what it is about.
type readyAnswerTest struct {
	head       waitpr.HeadRead
	checks     string
	unread     bool
	threads    []threadsTestNode
	threadsAt  string // the head the threads' read saw
	threadsErr string
	stories    []string
	storiesErr error
	review     string
	reviewErr  error
	events     string
	eventsErr  error
	carried    map[string]string
	carriedErr error
}

const (
	readyAnswerTestTold   = "2026-12-31T11:00:00Z"
	readyAnswerTestAfter  = "2026-12-31T12:00:00Z"
	readyAnswerTestEnd    = "\ts1\tw:p\tok ~~ round=1 verdict="
	readyAnswerTestTell   = readyAnswerTestTold + "\ttell:findings" + readyAnswerTestEnd + "findings\n"
	readyAnswerTestDone   = readyAnswerTestAfter + "\treview-finished" + readyAnswerTestEnd
	readyAnswerTestYes    = "ready: " + readyTestURL + " 1111111"
	readyAnswerTestNo     = "not ready: " + readyTestURL + " 1111111 "
	readyAnswerTestUnread = "not ready: " + readyTestURL + " unknown-head (not checked: the PR: "
)

func readyAnswerTestReady() readyAnswerTest {
	return readyAnswerTest{
		head: waitpr.HeadRead{OK: true, Fields: waitpr.HeadFields{Oid: readyTestHead, Mergeable: "MERGEABLE",
			Base: "main", State: "OPEN", Changed: "3", Ref: "story/s1"}},
		threads: []threadsTestNode{threadsTestDone}, threadsAt: readyTestHead,
		stories: []string{"s1"}, review: readyTestPass,
	}
}

// answer is ReadyAnswer on p.
func (p readyAnswerTest) answer() (string, bool) {
	return ReadyAnswer(p.reads(), readyTestURL)
}

// reads are p as ReadyAnswer reads it.
func (p readyAnswerTest) reads() ReadyAnswerReads {
	return ReadyAnswerReads{
		Head:   func() waitpr.HeadRead { return p.head },
		Checks: func(waitpr.HeadFields) (string, bool) { return p.checks, p.unread },
		Threads: func() (Threads, error) {
			return ThreadsReader{Host: threadsTestGh{calls: new([]string), fail: p.threadsErr,
				pages: []string{threadsTestPage(p.threadsAt, false, p.threads...)}}}.Open(readyTestURL)
		},
		Stories: func(string) ([]string, error) { return p.stories, p.storiesErr },
		Review:  func(string) (string, error) { return p.review, p.reviewErr },
		Events:  func() (string, error) { return p.events, p.eventsErr },
		Carried: func(string) (map[string]string, error) { return p.carried, p.carriedErr },
	}
}

// Each case is one thing that makes a PR not ready, or leaves a ready one ready. If ready stopped asking
// it, dropped a reason beside another, or took a read that failed as an answer, the lead would tell the
// user a PR is ready that is not, and its row goes red. If it asked more than the story says (a resolved
// thread, a review of a PR with no story), a ready PR would never read as ready.
func TestReadyAnswer(t *testing.T) {
	broken := errors.New("broken")
	for _, c := range []struct {
		name string
		set  func(p *readyAnswerTest)
		want string
	}{
		{"a ready PR", func(*readyAnswerTest) {}, readyAnswerTestYes},
		{"closed", func(p *readyAnswerTest) { p.head.Fields.State = "CLOSED" }, readyAnswerTestNo + "(it is closed)"},
		{"merged, whatever else is on it", func(p *readyAnswerTest) { p.head.Fields.State, p.checks = "MERGED", "test (failure)" },
			readyAnswerTestNo + "(it is merged)"},
		{"a conflict", func(p *readyAnswerTest) { p.head.Fields.Mergeable = "CONFLICTING" },
			readyAnswerTestNo + "(conflicts with main: merge origin/main in, then push)"},
		{"a check not green", func(p *readyAnswerTest) { p.checks = "test (in_progress)" },
			readyAnswerTestNo + "(a check is not green on 1111111: test (in_progress))"},
		{"a bot's open thread", func(p *readyAnswerTest) { p.threads = []threadsTestNode{threadsTestBot} },
			readyAnswerTestNo + "(open review-bot thread: a.go:12: _Potential issue_)"},
		{"a person's open thread", func(p *readyAnswerTest) { p.threads = []threadsTestNode{threadsTestPerson} },
			readyAnswerTestNo + "(open review thread by alice: b.go:3: Why this name?)"},
		{"a deleted account's open thread", func(p *readyAnswerTest) { p.threads = []threadsTestNode{{id: "T", path: "b.go", body: "x"}} },
			readyAnswerTestNo + "(open review thread by a deleted account: b.go: x)"},
		{"no review file", func(p *readyAnswerTest) { p.review, p.reviewErr = "", fs.ErrNotExist },
			readyAnswerTestNo + "(no review passed 1111111: s1 has no review file)"},
		{"a review with a finding to fix", func(p *readyAnswerTest) { p.review = "head: " + readyTestHead + "\n\n## Findings\n\n- a.go:1: wrong\n" },
			readyAnswerTestNo + "(no review passed 1111111: of s1's review file, it lists a finding to fix)"},
		{"a push since the pass", func(p *readyAnswerTest) { p.review = "head: " + readyTestNew + "\n\n## Findings\n\nnone\n" },
			readyAnswerTestNo + "(no review passed 1111111: s1's passed 2222222)"},
		{"a merge of the base since the pass", func(p *readyAnswerTest) {
			p.review = "head: " + readyTestNew + "\n\n## Findings\n\nnone\n"
			p.carried = map[string]string{readyTestHead: readyTestNew}
		}, readyAnswerTestYes},
		{"findings told", func(p *readyAnswerTest) { p.events = readyAnswerTestTell },
			readyAnswerTestNo + "(s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},
		{"a findings step-up", func(p *readyAnswerTest) {
			p.events = readyAnswerTestTold + "\tescalate\ts1\tw:p\tok (findings-3: opus -> fable)\n"
		}, readyAnswerTestNo + "(s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},
		{"findings told, then a review that passed the fix", func(p *readyAnswerTest) {
			p.events = readyAnswerTestTell + readyAnswerTestDone + "pass\n"
		}, readyAnswerTestYes},
		{"findings told again after a review finished", func(p *readyAnswerTest) {
			p.events = readyAnswerTestDone + "pass\n" + readyAnswerTestTell
		}, readyAnswerTestNo + "(s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},
		{"findings told since the passed head, then a merge of the base", func(p *readyAnswerTest) {
			p.events, p.review = readyAnswerTestTell, "head: "+readyTestNew+"\n\n## Findings\n\nnone\n"
			p.carried = map[string]string{readyTestHead: readyTestNew}
		}, readyAnswerTestNo + "(s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},
		{"findings told another story's builder", func(p *readyAnswerTest) { p.events = readyAnswerTestTold + "\ttell:findings\ts2\tw:p\tok\n" }, readyAnswerTestYes},
		{"findings that never reached the builder", func(p *readyAnswerTest) { p.events = readyAnswerTestTold + "\ttell:findings\ts1\tw:p\ts1 is gone\n" },
			readyAnswerTestYes},
		{"findings declined, then a pass on the same head", func(p *readyAnswerTest) {
			p.events = readyAnswerTestTell + readyAnswerTestDone + "decline-only\n"
		}, readyAnswerTestYes},
		{"findings held for the lead after the tell", func(p *readyAnswerTest) { p.events = readyAnswerTestTell + readyAnswerTestDone + "held\n" },
			readyAnswerTestNo + "(s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},
		{"no story, so no review and no findings", func(p *readyAnswerTest) { p.stories, p.review, p.events = nil, "", readyAnswerTestTell }, readyAnswerTestYes},
		{"two reasons at once", func(p *readyAnswerTest) { p.checks, p.threads = "test (failure)", []threadsTestNode{threadsTestBot} },
			readyAnswerTestNo + "(a check is not green on 1111111: test (failure); open review-bot thread: a.go:12: _Potential issue_)"},
		{"every reason", func(p *readyAnswerTest) {
			p.head.Fields.Mergeable, p.checks, p.threads = "CONFLICTING", "test (failure)", []threadsTestNode{threadsTestBot, threadsTestPerson}
			p.reviewErr, p.events = fs.ErrNotExist, readyAnswerTestTell
		}, readyAnswerTestNo + "(conflicts with main: merge origin/main in, then push; a check is not green on 1111111: test (failure); " +
			"open review-bot thread: a.go:12: _Potential issue_; open review thread by alice: b.go:3: Why this name?; " +
			"no review passed 1111111: s1 has no review file; s1's builder was told findings at " + readyAnswerTestTold + " and no review has finished since)"},

		{"the PR's read fails", func(p *readyAnswerTest) { p.head = waitpr.HeadRead{Tail: "HTTP 502"} },
			readyAnswerTestUnread + "gh cannot read the head of " + readyTestURL + ": HTTP 502)"},
		{"the PR's read is cut", func(p *readyAnswerTest) { p.head = waitpr.HeadRead{Cut: true} }, readyAnswerTestUnread + "gh pr view ran out of time)"},
		{"gh gives no state", func(p *readyAnswerTest) { p.head.Fields.State = "" },
			readyAnswerTestNo + `(not checked: whether it is open: gh gave the state "")`},
		{"GitHub has not worked out a conflict", func(p *readyAnswerTest) { p.head.Fields.Mergeable = "UNKNOWN" },
			readyAnswerTestNo + "(not checked: whether it conflicts with main: GitHub is still working it out, so run it again)"},
		{"the checks' read fails", func(p *readyAnswerTest) { p.checks, p.unread = "error gh api x:\nHTTP 502", true },
			readyAnswerTestNo + "(not checked: the checks on 1111111: error gh api x: HTTP 502)"},
		{"the threads' read fails", func(p *readyAnswerTest) { p.threadsErr = "HTTP 502" },
			readyAnswerTestNo + "(not checked: its review threads: gh api graphql failed (exit 1): HTTP 502)"},
		{"a push while it reads", func(p *readyAnswerTest) { p.threadsAt = readyTestNew },
			readyAnswerTestNo + "(not checked: its new head 2222222, pushed while this ran, so run it again)"},
		{"the board's read fails", func(p *readyAnswerTest) { p.storiesErr = broken }, readyAnswerTestNo + "(not checked: which story it is: broken)"},
		{"the review file's read fails", func(p *readyAnswerTest) { p.reviewErr = broken },
			readyAnswerTestNo + "(not checked: whether a review passed 1111111: broken)"},
		{"the events' read fails", func(p *readyAnswerTest) { p.eventsErr = broken },
			readyAnswerTestNo + "(not checked: whether a fix is under way: .swarm/events.tsv cannot be read: broken)"},
		{"the carried heads' read fails", func(p *readyAnswerTest) { p.carriedErr = broken },
			readyAnswerTestNo + "(not checked: whether a fix is under way: .swarm/events.tsv cannot be read: broken)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := readyAnswerTestReady()
			c.set(&p)
			line, ready := p.answer()
			if line != c.want || ready != (c.want == readyAnswerTestYes) {
				t.Errorf("ready %v, line\n%s\nwant\n%s", ready, line, c.want)
			}
		})
	}
}

// ReadyWhyUnread parts a read that failed from a reason the PR gave. If the two were one, a PR nobody could check would
// pass for one that is not ready, or the reverse: this goes red.
func TestReadyWhys(t *testing.T) {
	p := readyAnswerTestReady()
	if sha, whys := ReadyWhys(p.reads(), readyTestURL); sha != readyTestHead[:markShort] || len(whys) != 0 {
		t.Errorf("a ready PR: %q, %q; want its head and no reason", sha, whys)
	}
	p.checks, p.threadsErr = "test (failure)", "HTTP 502"
	_, whys := ReadyWhys(p.reads(), readyTestURL)
	if len(whys) != 2 || ReadyWhyUnread(whys[0]) || !ReadyWhyUnread(whys[1]) {
		t.Errorf("a red check and threads not read: %q; want the second alone unread", whys)
	}
	p.head = waitpr.HeadRead{Cut: true}
	if _, whys := ReadyWhys(p.reads(), readyTestURL); len(whys) != 1 || !ReadyWhyUnread(whys[0]) {
		t.Errorf("a head not read: %q; want one reason, unread", whys)
	}
}
