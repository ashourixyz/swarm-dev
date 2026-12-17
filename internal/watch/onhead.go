package watch

// review_on_head (bin/lib/build.sh) for watch's queued line, rule for rule, with the review_pass it
// calls: whether a story's head has a review agent's review.

import (
	"regexp"
	"slices"
	"strings"
)

// The lines of a findings file review_pass reads.
const (
	onHeadHeadLine = "head: "
	onHeadFindings = "## Findings"
	onHeadMoved    = "head moved:"
)

// onHeadLinks is how many base-merged or base-accepted heads review_pass follows back from a head to a
// reviewed one, build.sh's BASE_MERGED_LINKS.
const onHeadLinks = 10

// onHeadFrom is a head base_merged_from and base_accepted_from give: one of letters and digits alone.
var onHeadFrom = regexp.MustCompile(`^[[:alnum:]]+$`)

// OnHead is one story's reads for ReviewOnHead. Findings is its findings file's text
// (.swarm/reviews/<slug>.md) and Head its .head file's, each "" when the file is not there. Merged and
// Accepted are its heads made by merging the base in, each mapped to the head it was made from:
// events.tsv's last `base-merged <sha> from <head>` merge line and last `base-accepted` line for each
// head, as internal/stalls' Carried reads them. Open is whether its review agent is open in a pane of
// this project, read only when the rule needs it.
type OnHead struct {
	Findings, Head   string
	Merged, Accepted map[string]string
	Open             func() bool
}

// ReviewOnHead is review_on_head: sha has a review agent's review. Its findings file is a pass on sha
// (onHeadPass); or sha is a head merge made from a head that passed; or, with no findings file for sha
// yet, a review agent started on sha (the .head file names it) and is still open.
func ReviewOnHead(r OnHead, sha string) bool {
	if slices.Contains(strings.Split(r.Findings, "\n"), onHeadHeadLine+sha) {
		return onHeadPass(r, sha)
	}
	if onHeadPass(r, sha) {
		return true
	}
	return strings.TrimRight(r.Head, "\n") == sha && r.Open()
}

// onHeadPass is review_pass: the findings file has the line head: <sha>, a line that starts ## Findings
// and no line that starts head moved:; or sha was made by merging the base into a head that passes,
// followed back onHeadLinks heads at most.
func onHeadPass(r OnHead, sha string) bool {
	lines := strings.Split(r.Findings, "\n")
	pass := slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, onHeadFindings) }) &&
		!slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, onHeadMoved) })
	h := sha
	for links := 0; ; links++ {
		if pass && slices.Contains(lines, onHeadHeadLine+h) {
			return true
		}
		if links >= onHeadLinks {
			return false
		}
		from := r.Merged[h]
		if !onHeadFrom.MatchString(from) {
			from = r.Accepted[h]
		}
		if !onHeadFrom.MatchString(from) || from == h {
			return false
		}
		h = from
	}
}
