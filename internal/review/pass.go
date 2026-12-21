package review

// review_pass and review_on_head (bin/lib/build.sh, which runs them as the binary's _review-pass and
// _review-on-head entries, cmd/swarm/review_pass.go): whether a findings file passes a head, and
// whether a head has a review agent's review. watch's queued line and stalls --ready read them here
// too, each through its own base reads.

import (
	"regexp"
	"slices"
	"strings"
)

// The lines of a findings file Pass reads.
const (
	passHeadLine = "head: "
	passFindings = "## Findings"
	passMoved    = "head moved:"
)

// passLinks is how many base-merged or base-accepted heads Pass follows back from a head to a passed
// one, bash's BASE_MERGED_LINKS.
const passLinks = 10

// passFrom is a head a base read may give: letters and digits alone, as base_merged_from and
// base_accepted_from print one.
var passFrom = regexp.MustCompile(`^[[:alnum:]]+$`)

// Bases are the two reads Pass follows a head back through. Merged gives the head events.tsv records
// sha as made from by merging the base into the story's PR (base_merged_from), and Accepted the head
// review --head took sha in place of (base_accepted_from), each "" for none. A nil read gives none, so
// Bases{} follows no head.
type Bases struct {
	Merged, Accepted func(sha string) string
}

// CarriedBases is Bases over a story's maps of stalls.Carried: merged and accepted each map a head to
// the head it was made from.
func CarriedBases(merged, accepted map[string]string) Bases {
	return Bases{
		Merged:   func(sha string) string { return merged[sha] },
		Accepted: func(sha string) string { return accepted[sha] },
	}
}

// passRead is read's head for sha, "" when read is nil.
func passRead(read func(string) string, sha string) string {
	if read == nil {
		return ""
	}
	return read(sha)
}

// Pass is review_pass: findings, a findings file's text, is a pass on sha. The file has a line that
// starts ## Findings and none that starts head moved:, and its line head: <sha>; or sha was made by
// merging the base into a head that passes (b.Merged, else b.Accepted), followed back passLinks heads
// at most, since such a head's only new content is the base's. A from-head that is not alphanumeric,
// or that is the head itself, ends the walk. It reads b only for a head the file does not pass. sha is
// matched as text, where bash's grep -x read it as a pattern: a git sha holds no pattern character.
func Pass(findings, sha string, b Bases) bool {
	lines := strings.Split(findings, "\n")
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, passFindings) }) ||
		slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, passMoved) }) {
		return false
	}
	h := sha
	for links := 0; ; links++ {
		if slices.Contains(lines, passHeadLine+h) {
			return true
		}
		if links >= passLinks {
			return false
		}
		from := passRead(b.Merged, h)
		if !passFrom.MatchString(from) {
			from = passRead(b.Accepted, h)
		}
		if !passFrom.MatchString(from) || from == h {
			return false
		}
		h = from
	}
}

// OnHeadReads is one story's reads for OnHead. Findings is its findings file's text
// (.swarm/reviews/<slug>.md) and Head its .head file's, each "" when the file is not there; Bases are
// its carried heads, as Pass reads them; Open is whether review-<slug> is open in a pane of this
// project, read only when the rule comes to it.
type OnHeadReads struct {
	Findings, Head string
	Bases
	Open func() bool
}

// OnHead is review_on_head: sha has a review agent's review. A findings file that names sha (its line
// head: <sha>) answers as Pass does, and never falls through to the pane; else sha passes, as a head
// carried from a passed one; else a review agent started on sha (the .head file names it, less its
// trailing newlines) and is still open.
func OnHead(r OnHeadReads, sha string) bool {
	if slices.Contains(strings.Split(r.Findings, "\n"), passHeadLine+sha) {
		return Pass(r.Findings, sha, r.Bases)
	}
	if Pass(r.Findings, sha, r.Bases) {
		return true
	}
	return strings.TrimRight(r.Head, "\n") == sha && r.Open()
}
