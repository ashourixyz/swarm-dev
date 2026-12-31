package fixmain

// rerun.go is _fix-main's one rerun of a head red only on checks that were cancelled or timed out: the
// runner may be at fault and not the code, so its runs' failed jobs are run again before it gets a
// fix-main story.
// Clear.Run calls it right before Write.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	rerunFirst = "1" // the run_attempt of a run that was never rerun
	rerunURL   = "https://github.com/%s/actions/runs/%s"
)

// rerunCheck is a red check a rerun may clear, as ci_gate base prints it: cancelled or timed out, with the
// URL of its Actions run. The matches are the run's repo and its id.
var rerunCheck = regexp.MustCompile(` \((?:cancelled|timed_out)\) https://github\.com/([^/ ]+/[^/ ]+)/actions/runs/([0-9]+)(?:/[^ ]*)?$`)

// rerunIDs is the Actions runs of nwo that checks, a head's red checks, come from, each once. It is nil
// when one of checks failed, or is no Actions job of nwo: a rerun of the rest would leave the head red.
func rerunIDs(nwo, checks string) []string {
	var ids []string
	for check := range strings.SplitSeq(checks, "; ") {
		m := rerunCheck.FindStringSubmatch(check)
		if m == nil || !strings.EqualFold(m[1], nwo) {
			return nil
		}
		ids = append(ids, m[2])
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// rerunOnce reruns the failed jobs of each run checks come from, when every one is cancelled or timed out
// (rerunIDs) and on its first attempt, and gives the runs' URLs. When it gives none the head gets its
// story, and note, "" for a head with no such runs, says why no rerun cleared it: a run past its first
// attempt, one gh could not read, or a rerun that was refused. No run is rerun unless all may be.
func (c Clear) rerunOnce(nwo, checks string) (urls []string, note string) {
	ids := rerunIDs(nwo, checks)
	for _, id := range ids {
		attempt, failed := c.rerunGh("api", "--jq", ".run_attempt", "repos/"+nwo+"/actions/runs/"+id)
		if failed != "" {
			return nil, fmt.Sprintf("Run %s was cancelled or timed out, and was not rerun, as its attempt could not be read: %s", id, failed)
		}
		if attempt != rerunFirst {
			return nil, fmt.Sprintf("Run %s was cancelled or timed out on attempt %s, and a run gets one rerun", id, attempt)
		}
	}
	for i, id := range ids {
		if _, failed := c.rerunGh("run", "rerun", id, "--failed", "--repo", nwo); failed != "" {
			note = fmt.Sprintf("A rerun of run %s's failed jobs was refused: %s", id, failed)
			for _, under := range ids[:i] {
				note += fmt.Sprintf("; A rerun of run %s's failed jobs is under way", under)
			}
			return nil, note
		}
		urls = append(urls, fmt.Sprintf(rerunURL, nwo, id))
	}
	return urls, ""
}

// rerunGh is one gh call within CIWait: its stdout as $( ) gives it, or why it failed, on one line.
func (c Clear) rerunGh(args ...string) (out, failed string) {
	ctx, cancel := context.WithTimeout(context.Background(), c.CIWait)
	defer cancel()
	got := c.Host.Run(ctx, args...)
	switch {
	case got.CutShort:
		return "", fmt.Sprintf("gh gave no answer within %gs", c.CIWait.Seconds())
	case got.NoStart != nil:
		return "", "gh did not start: " + got.NoStart.Error()
	case got.Signal != 0 || got.Exit != 0:
		if failed = strings.Join(strings.Fields(string(got.Stderr)), " "); failed == "" {
			failed = fmt.Sprintf("gh exited %d", got.Exit)
		}
		return "", failed
	}
	return clearText(got.Stdout), ""
}
