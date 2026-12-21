package watch

// review_on_head (bin/lib/build.sh) for watch's queued line: internal/review's OnHead, over the
// carried heads watch reads once a poll.

import "github.com/redscaresu/swarm-dev/internal/review"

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

// ReviewOnHead is review_on_head: review.OnHead over r, with Merged and Accepted as its base reads.
func ReviewOnHead(r OnHead, sha string) bool {
	return review.OnHead(review.OnHeadReads{Findings: r.Findings, Head: r.Head,
		Bases: review.CarriedBases(r.Merged, r.Accepted), Open: r.Open}, sha)
}
