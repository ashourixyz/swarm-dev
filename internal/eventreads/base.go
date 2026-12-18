package eventreads

import (
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// baseHead is the form of a head base_merged_from and base_accepted_from print, awk's
// /^[[:alnum:]]+$/. bash tests it once, after the scan, so a newer line whose head fails it hides an
// older line whose head passes.
var baseHead = regexp.MustCompile(`^[[:alnum:]]+$`)

// baseResolved starts the outcome of a merge line base_union made, and the sha follows it.
const baseResolved = "base-resolved "

// BaseMergedFrom is base_merged_from (bin/lib/merge.sh): the head the last merge line for slug records
// sha as made from (`base-merged <sha> from <head>`, read without its key=value tail), or "" when no line
// does, the last one's head is not alphanumeric, or events cannot be read. slug matches the target
// exactly, so an empty slug matches only an empty target. stalls.Carried reads the lines, as review_pass's
// Go does; a sha holding " from " is the one place it and bash's awk part, and a git sha holds none.
func BaseMergedFrom(st iface.Store, events, slug, sha string) string {
	merged, _ := baseCarried(st, events)
	return baseFromHead(merged[slug][sha])
}

// BaseAcceptedFrom is base_accepted_from (bin/lib/merge.sh): the head the last base-accepted line for
// slug records sha as taken in place of (`<sha> from <head>`, read without its key=value tail), by the
// rules BaseMergedFrom gives.
func BaseAcceptedFrom(st iface.Store, events, slug, sha string) string {
	_, accepted := baseCarried(st, events)
	return baseFromHead(accepted[slug][sha])
}

// BaseResolved is base_resolved (bin/lib/merge.sh): whether events has a merge line, for any story,
// whose outcome without its key=value tail is `base-resolved <sha>`. err is the read's when events
// cannot be read, where bash's awk failed.
func BaseResolved(st iface.Store, events, sha string) (bool, error) {
	data, err := st.ReadFile(events)
	if err != nil {
		return false, err
	}
	want := baseResolved + sha
	for l := range strings.SplitSeq(string(data), "\n") {
		r := strings.Split(l, "\t")
		if eventreadsCol(r, 1) == "merge" && eventsoutcome.Outcome(r) == want {
			return true, nil
		}
	}
	return false, nil
}

// baseCarried is stalls.Carried over events, none when it cannot be read, as bash's awk 2>/dev/null
// || true printed nothing.
func baseCarried(st iface.Store, events string) (merged, accepted map[string]map[string]string) {
	data, err := st.ReadFile(events)
	if err != nil {
		return nil, nil
	}
	return stalls.Carried(string(data))
}

// baseFromHead is head when it is alphanumeric, else "".
func baseFromHead(head string) string {
	if !baseHead.MatchString(head) {
		return ""
	}
	return head
}
