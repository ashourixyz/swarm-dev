package merge

// baseci.go is base_ci and base_pr_now (bin/lib/merge.sh): how merge's wait on the head a base merge made
// ended, and the PR read after that wait. The binary's _base-ci entry runs wait-pr on that head and reads
// its end through BaseCI; its _base-pr-now entry runs BasePRNow. bash's base_ci and base_pr_now set
// BASE_CI_CAUSE, BASE_CI_WHY and BASE_LANDED, or refuse, from their exits and lines.

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The causes BaseCI reads from how wait-pr ended, as base_ci named them in each refusal's `base merged,
// <cause>:`. BaseCINoRun is the one bash's base_wait tells apart (the entry's exit 3, BASE_CI_CAUSE): a
// workflow the base gained after GitHub made the head is no refusal while the base has moved since.
const (
	baseCIRed       = "red"
	baseCITimedOut  = "timed out"
	baseCINoChecks  = "no check runs"
	baseCIConflict  = "conflict"
	baseCIHeadMoved = "head moved"
	BaseCINoRun     = "no workflow run"
	baseCIUnread    = "unread"
)

// The line starts BaseCI reads in wait-pr's output: its red: line and wait_pr_fail's line.
const (
	baseCIRedLine  = "red: "
	baseCIFailLine = "swarm: wait-pr: "
)

// BaseCIWait is one base_ci wait: PR N of Repo, Old its head before GitHub merged Base into it and New
// the head that merge made, which wait-pr waited on; Exit is how wait-pr exited, and Out every line it
// printed, its stdout and stderr together.
type BaseCIWait struct {
	Repo, N, Old, New, Base string
	Exit                    int
	Out                     string
}

// BaseCI is base_ci's read of how wait-pr ended: no cause and no refusal on green (exit 0), else the
// cause and the refusal, word for word as base_ci set BASE_CI_WHY. An exit 1 is red
// only with a red: line that says something, as the binary exits 2 for anything else but a die before
// it runs exits 1. Any other end is read from the last line wait_pr_fail printed.
func BaseCI(w BaseCIWait) (cause, refusal string) {
	if w.Exit == 0 {
		return "", ""
	}
	why := ""
	if w.Exit == 1 {
		why = baseCILast(w.Out, baseCIRedLine)
	}
	cause = baseCIRed
	if why == "" {
		why = baseCILast(w.Out, baseCIFailLine)
		cause = baseCICause(why)
	}
	return cause, baseCIRefusal(w, cause, why)
}

// BaseCIUnkept is base_ci's refusal when bash could not make the file the wait's refusal goes to
// (mktemp failed), so no wait ran.
func BaseCIUnkept(w BaseCIWait) string {
	return "base merged, unread: mktemp failed, so CI on " + baseCIWho(w) + " was not read: " + baseCINext(w)
}

// baseCILast is `sed -n 's/^<start>//p' | tail -1` of out: the last line that starts with start, past
// it, or "" for none.
func baseCILast(out, start string) string {
	last := ""
	for line := range strings.SplitSeq(out, "\n") {
		if rest, ok := strings.CutPrefix(line, start); ok {
			last = rest
		}
	}
	return last
}

// baseCICause is the cause wait_pr_fail's line why names, as base_ci's case read it.
func baseCICause(why string) string {
	switch {
	case strings.HasPrefix(why, "timed out"), strings.HasPrefix(why, "rate limited"):
		return baseCITimedOut
	case strings.HasPrefix(why, "no check runs"):
		return baseCINoChecks
	case strings.HasPrefix(why, "conflicts with"):
		return baseCIConflict
	case strings.HasPrefix(why, "the PR's head is"):
		return baseCIHeadMoved
	case strings.Contains(why, ": a pull_request into "):
		return BaseCINoRun
	}
	return baseCIUnread
}

// baseCIRefusal is base_ci's BASE_CI_WHY for cause, why being the line it was read from.
func baseCIRefusal(w BaseCIWait, cause, why string) string {
	who := baseCIWho(w)
	switch cause {
	case baseCIRed:
		return "base merged, red: " + who + " is red: " + why + "; " + PullFirst + ", then fixes it and pushes"
	case baseCIConflict:
		// Ends as base_moved's refusals do, so the conductor sends the builder to merge the base in.
		return "base merged, conflict: " + who + " conflicts with " + w.Base + ": pull the branch first (it holds GitHub's merge " +
			cutRunes(w.New, shortSHA) + "), then merge origin/" + w.Base + " in, push, and merge the new head"
	case baseCIHeadMoved:
		return "base merged, head moved: " + who + ": " + why + ": review the new head as for any new head; " + PullFirst
	}
	if why == "" {
		why = "wait-pr exited " + strconv.Itoa(w.Exit)
	}
	return "base merged, " + cause + ": " + who + ": " + why + ": " + baseCINext(w)
}

// baseCIURL is the PR's URL as base_ci made it from the repo and number.
func baseCIURL(w BaseCIWait) string { return "https://github.com/" + w.Repo + "/pull/" + w.N }

// baseCIWho is base_ci's name for the head it waited on.
func baseCIWho(w BaseCIWait) string {
	return baseCIURL(w) + "'s head " + cutRunes(w.New, shortSHA) + " (" + cutRunes(w.Old, shortSHA) + " with " + w.Base + " merged in)"
}

// baseCINext is what base_ci's refusals say to run next.
func baseCINext(w BaseCIWait) string {
	url := baseCIURL(w)
	return "wait-pr --head " + w.New + " " + url + ", then merge --head " + w.New + " " + url + "; " + PullFirst
}

// BasePRNowCall is one base_pr_now: PR N of Repo, which merge knows as URL, the head merge waited on and
// its base, and the bound of the read (BASE_MOVED_WAIT, as within took it).
type BasePRNowCall struct {
	Repo, N, Head, Base, URL string
	Wait                     time.Duration
}

// BasePRNow is base_pr_now: the PR read again within c.Wait, under stop. Open at c.Head, and a read that
// fails or gives no state and full head, go on (both false and ""): base_moved's compare and gh pr
// merge's pinned head still guard the merge. MERGED landed: it merged elsewhere meanwhile, by another
// swarm.sh merge or by hand. Closed, or at another head (a push during the wait), refuses, word for word
// as base_pr_now gave merge_fail.
func BasePRNow(stop context.Context, host iface.CodeHost, c BasePRNowCall) (landed bool, refusal string) {
	ctx, cancel := context.WithTimeout(stop, c.Wait)
	defer cancel()
	r := host.Run(ctx, "pr", "view", c.N, "--repo", c.Repo, "--json", "state,headRefOid")
	if r.Exit != 0 || r.NoStart != nil || r.CutShort || r.Signal != 0 {
		return false, ""
	}
	st, h, ok := baseCIPRNowRead(r.Stdout)
	if !ok {
		return false, ""
	}
	switch {
	case st == "MERGED":
		return true, ""
	case st != "OPEN":
		return false, c.URL + " is " + st + ", not open: it closed while merge waited on " + cutRunes(c.Head, shortSHA)
	case h != c.Head:
		return false, "base merged, head moved: " + c.URL + "'s head moved from " + cutRunes(c.Head, shortSHA) + ", GitHub's merge of " +
			c.Base + ", to " + cutRunes(h, shortSHA) + " while merge waited on its CI: review the new head as for any new head; " + PullFirst
	}
	return false, ""
}

// baseCIPRNowRead is base_pr_now's `json "d['state'] + ' ' + d['headRefOid']"` and `read -r st h` of
// gh's answer: both keys strings, by their exact names, and the two words a state and a full head.
func baseCIPRNowRead(out []byte) (st, h string, ok bool) {
	var d map[string]json.RawMessage
	if json.Unmarshal(out, &d) != nil || json.Unmarshal(d["state"], &st) != nil || json.Unmarshal(d["headRefOid"], &h) != nil {
		return "", "", false
	}
	words := strings.Fields(st + " " + h)
	if len(words) != 2 || !basecheckSHA.MatchString(words[1]) {
		return "", "", false
	}
	return words[0], words[1], true
}
