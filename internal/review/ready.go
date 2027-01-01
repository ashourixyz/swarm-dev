package review

// A story's PR opens as a draft, so nobody merges it before its review ends: GitHub refuses to merge
// a draft. When the review passes, the review agent runs `swarm.sh _pr-ready <slug> <PR URL>` just
// before swarm.sh review hands the PR on (the review brief's pass step, internal/brief's Handoff), and that marks
// the PR ready for review (AfterPass). swarm.sh merge runs `_pr-ready --merge <head> <PR URL>` once its
// checks have passed, so a draft it may merge is marked ready, as gh pr merge refuses one, and the
// merge stops for a run after that PR's CI (AtMerge). Neither ever turns a ready PR back into a draft.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ReadyFields is the --json fields of `gh pr view` that ParseReadyPR reads.
const ReadyFields = "state,isDraft,headRefOid"

// ReadyPR is what a _pr-ready step reads of a PR.
type ReadyPR struct {
	State string // OPEN, CLOSED or MERGED
	Draft bool
	Head  string // the head's full SHA
}

// readyOpen is the state of a PR that is neither merged nor closed.
const readyOpen = "OPEN"

// ParseReadyPR reads gh pr view's JSON object of ReadyFields. A read that lacks a field, or gives one
// of the wrong type or a head that is not a full SHA, is an error, never a PR that is ready.
func ParseReadyPR(data []byte) (ReadyPR, error) {
	var raw struct {
		State *string `json:"state"`
		Draft *bool   `json:"isDraft"`
		Head  *string `json:"headRefOid"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return ReadyPR{}, errors.New("gh pr view gave no JSON object of " + ReadyFields + ": " + err.Error())
	}
	if raw.State == nil || raw.Draft == nil || raw.Head == nil {
		return ReadyPR{}, errors.New("gh pr view gave no state, isDraft or headRefOid")
	}
	if !heldHeadRE.MatchString(*raw.Head) {
		return ReadyPR{}, errors.New("gh pr view gave the head " + strconv.Quote(*raw.Head) + ", not a full SHA")
	}
	return ReadyPR{State: *raw.State, Draft: *raw.Draft, Head: *raw.Head}, nil
}

// The lines of a findings file that ReadyPassed reads, as review_pass and findings_open read them.
const (
	readyHeadLine  = "head: "
	readyFindings  = "## Findings"
	readySection   = "## "
	readyMovedLine = "head moved:"
)

// readyNone is a ## Findings line that lists no finding once it is lower-cased and past a list mark,
// readyMark, as findings_open reads one (internal/prqueue's FindingsOpen).
var (
	readyNone = regexp.MustCompile(`^(none|no findings)([^a-z]|$)`)
	readyMark = regexp.MustCompile(`^[-*] +`)
)

// ReadyPassed is the head that a findings file's text passes with nothing to fix, or why the file is
// no such pass. A pass names its head on its first head: line, as a full SHA. It has a ## Findings
// section that lists no finding, and no line that starts head moved:. That is review_pass's pass,
// with findings_open's rule on top: a stop the review agent wrote holds no ## Findings, and a
// step-up failed: stop lists that line under one, so neither is a pass.
func ReadyPassed(text string) (string, string) {
	lines := strings.Split(text, "\n")
	head, found := "", false
	for _, l := range lines {
		if h, ok := strings.CutPrefix(l, readyHeadLine); ok {
			head, found = h, true
			break
		}
	}
	switch {
	case !found:
		return "", "it names no head"
	case !heldHeadRE.MatchString(head):
		return "", "its head " + strconv.Quote(head) + " is not a full SHA"
	}
	in, section := false, false
	for _, l := range lines {
		if strings.HasPrefix(l, readyMovedLine) {
			return "", "it says the head moved"
		}
		if strings.HasPrefix(l, readySection) {
			in = strings.HasPrefix(l, readyFindings)
			section = section || in
			continue
		}
		if in && strings.TrimSpace(l) != "" && !readyNone.MatchString(readyMark.ReplaceAllString(strings.ToLower(l), "")) {
			return "", "it lists a finding to fix"
		}
	}
	if !section {
		return "", "it has no " + readyFindings + " section"
	}
	return head, ""
}

// ReadyDone is what a _pr-ready step did.
type ReadyDone int

const (
	// ReadyMarked: the PR was a draft, and is now marked ready for review.
	ReadyMarked ReadyDone = iota
	// ReadyLeft: the PR was left as it is, as it is not a draft (at merge, not an open draft).
	ReadyLeft
	// ReadyNot: the review's step marked nothing, as the findings file is no pass, the PR is not open,
	// or a review bot's thread on it is open or its threads cannot be read, so the review has nothing to
	// hand on. At merge, a review bot's thread on the PR is open or its threads cannot be read, so the
	// merge is held.
	ReadyNot
	// ReadyMoved: nothing was marked, as the PR's head is not the head the review passed (or, at merge,
	// the head merge checked): a push nobody reviewed.
	ReadyMoved
	// ReadyUnread: the PR could not be read, so nothing was marked.
	ReadyUnread
	// ReadyFailed: the PR is a draft, and gh pr ready failed to mark it.
	ReadyFailed
)

// ReadyBound bounds each gh call a step makes.
const ReadyBound = 30 * time.Second

// ReadyReview is the findings file the review's step reads: story Slug's, at Rel under the project,
// its Text, and Found false when there is no such file. Carried is the story's heads made by merging
// the base into its PR, each mapped to the head it was made from: events.tsv's base-merged lines
// (swarm.sh merge's) and base-accepted lines (swarm.sh review --head's), as internal/stalls' Carried
// reads them, the base-merged one first where both name a head.
type ReadyReview struct {
	Slug, Rel, Text string
	Found           bool
	Carried         map[string]string
	// Bots is the bot_logins setting's logins, which count as review bots beside GitHub's (IsBot).
	Bots []string
}

// readyNotMarked starts each line of a review's step that marked nothing, and readyHeld each line of
// merge's step that holds the merge on the PR's review threads.
const (
	readyNotMarked = "not marked ready: "
	readyHeld      = "held: "
)

// readyLinks is how many carried heads AfterPass follows back from the PR's head at most, as Pass
// follows them (pass.go's passLinks).
const readyLinks = passLinks

// readyCarries reports whether head, the PR's, was made from passed by merging the base in, one
// carried head after another, readyLinks at most: such a head brings only the base's code, so the
// pass on passed holds for it, as review_pass reads it.
func readyCarries(carried map[string]string, head, passed string) bool {
	h := head
	for range readyLinks {
		from, ok := carried[h]
		if !ok || !heldHeadRE.MatchString(from) {
			return false
		}
		if from == passed {
			return true
		}
		h = from
	}
	return false
}

// AfterPass is the review's step, run once its round passes and before swarm.sh review hands url on.
// It marks url ready for review only when rv is a pass with nothing to fix (ReadyPassed), url is open,
// its head is the head rv passed or one made from it by merging the base in (readyCarries; a push
// since the pass is a head nobody reviewed), the read of its threads names that same head (else
// ReadyMoved), no review thread a bot opened is unresolved on it
// (ThreadsReader; such a thread holds the pass, and so does a read of them that fails: either is
// ReadyNot, so the review hands nothing on) and it is a draft. It leaves a PR that is not a draft as it is. It reads url only once rv passes, and gives
// what it did and the one line that says so,
// which names the head it marked in full. gh pr ready takes no head to pin, so a push in the moment
// between the read and the mark is not seen; review --head, run next, refuses that head.
func AfterPass(host iface.CodeHost, rv ReadyReview, url string) (ReadyDone, string) {
	if !rv.Found {
		return ReadyNot, readyNotMarked + url + " is left as it is, as " + rv.Slug + " has no review file (" + rv.Rel + ")"
	}
	head, why := ReadyPassed(rv.Text)
	if why != "" {
		return ReadyNot, readyNotMarked + url + " is left as it is, as " + rv.Rel + " is no pass: " + why
	}
	pr, why := readyRead(host, url)
	switch {
	case why != "":
		return ReadyUnread, url + " is left as it is, as it cannot be read: " + why
	case pr.State != readyOpen:
		return ReadyNot, readyNotMarked + url + " is left as it is, as it is " + pr.State + ", not open"
	case pr.Head != head && !readyCarries(rv.Carried, pr.Head, head):
		return ReadyMoved, readyNotMarked + url + " is left as it is, as its head is " + pr.Head[:7] + ", not " + head[:7] +
			", the head " + rv.Slug + "'s review passed"
	}
	threads, err := ThreadsReader{Host: host, Bound: ReadyBound, Bots: rv.Bots}.Open(url)
	switch {
	case err != nil:
		// No answer is no pass: going on would hand on, and under merge = agent merge, a PR whose bot
		// thread no read has ruled out, as neither review nor merge reads the threads.
		return ReadyNot, readyNotMarked + url + " is left as it is, as its review threads cannot be read, so the review has not passed: " + err.Error()
	case threads.Head != pr.Head:
		// A push between the two reads: its threads are not those of the head checked above.
		return ReadyMoved, readyNotMarked + url + " is left as it is, as its head moved from " + pr.Head[:7] + " to " + threads.Head[:7] +
			" while it was read, past the head " + rv.Slug + "'s review passed"
	case len(threads.Open) > 0:
		return ReadyNot, readyNotMarked + url + " is left as it is, as a review bot's thread on it is unresolved, so the review has not passed: " +
			ThreadsWhy(threads.Open)
	case !pr.Draft:
		return ReadyLeft, "left as it is: " + url + " is not a draft"
	}
	if why := readyGh(host, "pr", "ready", url); why != "" {
		return ReadyFailed, url + " is still a draft: " + why
	}
	passed := rv.Slug + "'s review passed on " + head[:7]
	if pr.Head != head {
		passed += ", which " + pr.Head[:7] + " adds only merges of the base to"
	}
	return ReadyMarked, "marked ready for review: " + url + " at " + pr.Head + ", a draft until " + passed
}

// ReadyHead reports whether sha is a head a step takes: a full 40-character SHA.
func ReadyHead(sha string) bool { return heldHeadRE.MatchString(sha) }

// AtMerge is swarm.sh merge's step, run once merge's own checks have passed on head: it marks url
// ready for review when it is an open draft at head, since gh pr merge refuses a draft, and leaves
// any other PR as it is, with no line. A draft whose head is no longer head (a push since merge's
// checks, which nobody reviewed) is not marked: it says so, and the caller refuses the merge. Before it
// marks or leaves an open PR, it reads the PR's review threads again (ThreadsReader, bots being the
// bot_logins setting's logins): a thread a bot opened after the review passed, or one the pass's read
// raced, holds the merge as ReadyNot, with a held: line that names each thread (ThreadsWhy), and so
// does a read of them that fails, even where the PR itself could not be read. Merge then names the thread, where GitHub's refusal of an unresolved
// one names none. A thread a person opened holds nothing. A PR it
// marks is no PR merge may merge in the same run either: a workflow that runs when a PR is marked
// ready starts again on the head after merge's check of its CI, so its line says to wait for that CI
// and run merge again, and the caller refuses the merge. No read gives a head and marks it in one
// call, so a push in the moment between this read and gh pr ready is not seen.
func AtMerge(host iface.CodeHost, url, head string, bots []string) (ReadyDone, string) {
	pr, why := readyRead(host, url)
	switch {
	case why != "":
		// The threads are read below all the same: this read's miss lets merge go on.
	case pr.State != readyOpen:
		return ReadyLeft, ""
	case pr.Draft && pr.Head != head:
		return ReadyMoved, readyNotMarked + url + " is left a draft, as its head is " + pr.Head[:7] + ", not " + head[:7] +
			", the head merge checked: review the new head"
	}
	if held := readyThreadsHeld(host, url, bots); held != "" {
		return ReadyNot, held
	}
	switch {
	case why != "":
		return ReadyUnread, "whether " + url + " is a draft is unknown, as it cannot be read: " + why
	case !pr.Draft:
		return ReadyLeft, ""
	}
	if why := readyGh(host, "pr", "ready", url); why != "" {
		return ReadyFailed, url + " is a draft, which gh pr merge refuses, and gh pr ready failed: " + why
	}
	return ReadyMarked, "marked ready for review: " + url + " was a draft, which gh pr merge refuses, and a workflow that runs when a PR is marked ready may start again on " +
		pr.Head[:7] + ": run swarm.sh merge again once swarm.sh wait-pr --head " + pr.Head + " " + url + " exits 0"
}

// readyThreadsHeld is AtMerge's held: line for url's review threads, bots counting as review bots: one
// that names each open bot thread, or the read that failed, or "" when no bot thread is open.
func readyThreadsHeld(host iface.CodeHost, url string, bots []string) string {
	threads, err := ThreadsReader{Host: host, Bound: ReadyBound, Bots: bots}.Open(url)
	switch {
	case err != nil:
		return readyHeld + "the review threads of " + url + " cannot be read, so whether a review bot's thread is open is unknown: " +
			err.Error() + "; run swarm.sh merge again"
	case len(threads.Open) > 0:
		return readyHeld + ThreadsWhy(threads.Open) + "; the review agent sends it to the builder as a round, then merges the new head"
	}
	return ""
}

// readyRead reads url's state, draft flag and head, or says why it could not.
func readyRead(host iface.CodeHost, url string) (ReadyPR, string) {
	out, why := readyRun(host, "pr", "view", url, "--json", ReadyFields)
	if why != "" {
		return ReadyPR{}, why
	}
	pr, err := ParseReadyPR(out)
	if err != nil {
		return ReadyPR{}, err.Error()
	}
	return pr, ""
}

// readyGh runs gh with args within ReadyBound, and says why it failed, or "".
func readyGh(host iface.CodeHost, args ...string) string {
	_, why := readyRun(host, args...)
	return why
}

// readyRun runs gh with args within ReadyBound, and gives its stdout, or why it failed: one line, with
// the first line of gh's stderr when it wrote one.
func readyRun(host iface.CodeHost, args ...string) ([]byte, string) {
	ctx, cancel := context.WithTimeout(context.Background(), ReadyBound)
	defer cancel()
	got := host.Run(ctx, args...)
	what := "gh " + args[0] + " " + args[1]
	switch {
	case got.NoStart != nil:
		return nil, "gh could not start: " + readyOneLine(got.NoStart.Error())
	case got.CutShort:
		return nil, what + " ran past " + ReadyBound.String()
	case got.Exit != 0:
		why := what + " failed (exit " + strconv.Itoa(got.Exit) + ")"
		if e := readyOneLine(string(got.Stderr)); e != "" {
			why += ": " + e
		}
		return nil, why
	}
	return got.Stdout, ""
}

// readyOneLine is s's first non-empty line, trimmed.
func readyOneLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}
