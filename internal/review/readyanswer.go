package review

// readyanswer.go is swarm.sh ready's rules: whether a PR may be called ready, read before the user is
// told so. Each rule is the one the review's pass and the merge go by: waitpr's head read, merge's check
// of the head (ReadyAnswerReads.Checks), ThreadsReader's threads, ReadyPassed and readyCarries for a pass
// on the head, and roundsTold for findings a builder was given. It changes nothing.

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

// The words of ReadyAnswer's line.
const (
	readyAnswerYes       = "ready: "
	readyAnswerNo        = "not ready: "
	readyAnswerUnchecked = "not checked: "
	readyAnswerNoHead    = "unknown-head"
	readyAnswerNoAccount = "a deleted account"
)

// The states of a PR beside readyOpen, and the mergeable state of one with no conflict, as gh gives them.
const (
	readyAnswerClosed    = "CLOSED"
	readyAnswerMerged    = "MERGED"
	readyAnswerMergeable = "MERGEABLE"
)

// readyAnswerEvents is the events log, as a reason names it.
const readyAnswerEvents = ".swarm/events.tsv"

// ReadyAnswerReads is what ReadyAnswer reads through.
type ReadyAnswerReads struct {
	// Head reads the PR: its head, base, state and whether it conflicts.
	Head func() waitpr.HeadRead
	// Checks is merge's check of the PR's head: why it is not green, "" when it is, and whether the
	// read failed, so why says nothing about the checks.
	Checks func(waitpr.HeadFields) (why string, unread bool)
	// Threads reads the PR's unresolved review threads.
	Threads func() (Threads, error)
	// Stories is the slugs of the PR's stories, its head branch being ref; none for a PR with no story.
	Stories func(ref string) ([]string, error)
	// Review is a story's findings file, its error fs.ErrNotExist when the story has none, and Events
	// the events log, "" when there is none. Carried is AfterPass's ReadyReview.Carried for the story.
	Review  func(slug string) (string, error)
	Events  func() (string, error)
	Carried func(slug string) (map[string]string, error)
}

// ReadyAnswer is swarm.sh ready's line for the PR at url, and whether it is ready. The line is
// `ready: <url> <sha7>`, or `not ready: <url> <sha7> (<why>; <why>)` with every reason. A PR is not ready
// when it is closed or merged (that reason alone, as nothing else on it matters then), conflicts with its
// base, has a check that is not green on its head, or has an unresolved review thread, a bot's or a
// person's. A story's PR is not ready either while a fix is under way (readyAnswerFix). A read that failed
// is a reason too, `not checked: <what>`, so no answer is ever taken as ready.
func ReadyAnswer(r ReadyAnswerReads, url string) (string, bool) {
	sha, whys := ReadyWhys(r, url)
	if len(whys) == 0 {
		return readyAnswerYes + url + " " + sha, true
	}
	return readyAnswerNo + url + " " + sha + " (" + strings.Join(whys, threadsSep) + ")", false
}

// ReadyWhys is ReadyAnswer's answer as data: the start of the PR's head, and each reason it is not ready, none
// for a PR that is. Each reason is one line with no control character.
func ReadyWhys(r ReadyAnswerReads, url string) (string, []string) {
	sha, whys := readyAnswerWhys(r, url)
	for i, why := range whys {
		whys[i] = threadsText(why)
	}
	return sha, whys
}

// ReadyWhyUnread reports whether why, one of ReadyWhys' reasons, is a read that failed: the PR may be ready.
func ReadyWhyUnread(why string) bool { return strings.HasPrefix(why, readyAnswerUnchecked) }

// readyAnswerWhys is ReadyWhys' answer, its reasons as the reads worded them.
func readyAnswerWhys(r ReadyAnswerReads, url string) (string, []string) {
	read := r.Head()
	f := read.Fields
	head := waitpr.JudgeHead(read, waitpr.Args{URL: url}, waitpr.HeadPass{Stale: waitpr.NoStale})
	switch {
	case head.Kind == waitpr.HeadCut:
		return readyAnswerNoHead, []string{readyAnswerUnchecked + "the PR: gh pr view ran out of time"}
	case head.Kind == waitpr.HeadUnread:
		return readyAnswerNoHead, []string{readyAnswerUnchecked + "the PR: " + head.Why}
	case f.State == readyAnswerClosed || f.State == readyAnswerMerged:
		return f.Oid[:markShort], []string{"it is " + strings.ToLower(f.State)}
	}
	var whys []string
	switch {
	case head.Kind == waitpr.HeadEnded:
		whys = append(whys, head.Why)
	case f.State != readyOpen:
		whys = append(whys, readyAnswerUnchecked+"whether it is open: gh gave the state "+fmt.Sprintf("%q", f.State))
	case f.Mergeable != readyAnswerMergeable:
		whys = append(whys, readyAnswerUnchecked+"whether it conflicts with "+f.Base+": GitHub is still working it out, so run it again")
	}
	if why, unread := r.Checks(f); unread {
		whys = append(whys, readyAnswerUnchecked+"the checks on "+f.Oid[:markShort]+": "+why)
	} else if why != "" {
		whys = append(whys, "a check is not green on "+f.Oid[:markShort]+": "+why)
	}
	whys = append(whys, readyAnswerThreads(r, f.Oid)...)
	whys = append(whys, readyAnswerStory(r, f)...)
	return f.Oid[:markShort], whys
}

// readyAnswerThreads is the reasons the PR's review threads give: the open ones, or a read that failed
// or saw another head than head.
func readyAnswerThreads(r ReadyAnswerReads, head string) []string {
	got, err := r.Threads()
	if err != nil {
		return []string{readyAnswerUnchecked + "its review threads: " + err.Error()}
	}
	var whys []string
	if got.Head != head {
		whys = append(whys, readyAnswerUnchecked+"its new head "+got.Head[:markShort]+", pushed while this ran, so run it again")
	}
	if why := ThreadsWhy(got.Open); why != "" {
		whys = append(whys, why)
	}
	for _, t := range got.People {
		by := t.Opener
		if by == "" {
			by = readyAnswerNoAccount
		}
		whys = append(whys, "open review thread by "+by+": "+t.Name())
	}
	return whys
}

// readyAnswerStory is the reasons the PR's stories give: none when it has no story.
func readyAnswerStory(r ReadyAnswerReads, f waitpr.HeadFields) []string {
	slugs, err := r.Stories(f.Ref)
	if err != nil {
		return []string{readyAnswerUnchecked + "which story it is: " + err.Error()}
	}
	if len(slugs) == 0 {
		return nil
	}
	events, err := r.Events()
	if err != nil {
		return []string{readyAnswerUnchecked + "whether a fix is under way: " + readyAnswerEvents + " cannot be read: " + err.Error()}
	}
	var whys []string
	for _, slug := range slugs {
		whys = append(whys, readyAnswerFix(r, events, slug, f.Oid)...)
	}
	return whys
}

// readyAnswerFix is the reasons a fix is under way on slug's PR at head: its review file is no pass with
// nothing to fix on head, or on a head that head adds only merges of the base to (AfterPass's rule); or
// its builder was given findings and no review has finished since. A finished review, and no commit's time,
// ends the findings: a committer's clock can run ahead, and a merge of the base fixes nothing.
func readyAnswerFix(r ReadyAnswerReads, events, slug, head string) []string {
	carried, err := r.Carried(slug)
	if err != nil {
		return []string{readyAnswerUnchecked + "whether a fix is under way: " + readyAnswerEvents + " cannot be read: " + err.Error()}
	}
	var whys []string
	text, err := r.Review(slug)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		whys = append(whys, "no review passed "+head[:markShort]+": "+slug+" has no review file")
	case err != nil:
		whys = append(whys, readyAnswerUnchecked+"whether a review passed "+head[:markShort]+": "+err.Error())
	default:
		passed, why := ReadyPassed(text)
		switch {
		case why != "":
			whys = append(whys, "no review passed "+head[:markShort]+": of "+slug+"'s review file, "+why)
		case passed != head && !readyCarries(carried, head, passed):
			whys = append(whys, "no review passed "+head[:markShort]+": "+slug+"'s passed "+passed[:markShort])
		}
	}
	if told := readyAnswerTold(events, slug); told != "" {
		whys = append(whys, slug+"'s builder was told findings at "+told+" and no review has finished since")
	}
	return whys
}

// readyAnswerTold is when slug's builder was last given findings (roundsTold), as events.tsv has it, or ""
// when it never was or a review of it has finished since: a review-finished line whose verdict is not held,
// which hands findings to the lead.
func readyAnswerTold(events, slug string) string {
	told := ""
	for l := range strings.SplitSeq(events, "\n") {
		row := strings.Split(l, "\t")
		if roundsCol(row, 2) != slug {
			continue
		}
		switch cmd, o := roundsCol(row, 1), eventsoutcome.Outcome(row); {
		case roundsTold(cmd, o):
			told = row[0]
		case cmd == markEvFinished && o == markOK && eventsoutcome.Fields(row)["verdict"] != markHeld:
			told = ""
		}
	}
	return told
}
