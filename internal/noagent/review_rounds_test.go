package noagent

// The rounds of a review that TestEventsMatchBash's recorded cases leave out: which findings tell belongs to
// the round under way, when the log's times cannot say.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If ReviewEvents counted a refused --recheck as findings sent, or read a tell and a start of one second in any
// order but the log's, the lead would hear nothing of a review agent that went, or be woken while the builder
// fixes its findings: this goes red.
func TestReviewEventsRounds(t *testing.T) {
	const (
		s1, s2, s3 = "2026-10-25T00:01:00Z", "2026-10-25T00:02:00Z", "2026-10-25T00:03:00Z"
		start      = "\treview-agent\tr\t-\tok\n"
		tell       = "\ttell:findings\tr\t-\tok\n"
		url        = "https://github.com/o/r/pull/41"
	)
	for _, c := range []struct {
		rule, log string
		want      Review
	}{
		{"a --recheck refused with a full round due is no findings round",
			s1 + start + s2 + "\ttell:nudge\tr\t-\tok\n" + s3 + "\treview-agent:recheck\tr\t-\treview-agent --recheck: a1b2c3d..e4f5a6b changes code.sh, " +
				"which no file:line point names; nothing was written: a full round is due: swarm.sh review-agent --next r " + url + "\n",
			Review{OK: true, Wrote: true}},
		{"a tell before a start of the same second is the last round's",
			s1 + start + s2 + tell + s2 + start, Review{OK: true, Wrote: true}},
		{"a tell after a start of the same second is a round under way",
			s1 + start + s2 + tell + s2 + start + s2 + tell, Review{OK: true, Under: true, Wrote: true}},
		{"a tell just before the first start on record leaves no round under way",
			s1 + tell + s1 + start, Review{OK: true, Wrote: true}},
		{"round 2's start failed after round 1's tell: not ok, and no round under way",
			s1 + start + s2 + tell + s3 + "\treview-agent\tr\t-\treview-agent: review-r did not start (its pane w:p9 is closed); /p/.swarm/reviews/r.md is put back\n",
			Review{Wrote: true}},
		{"round 2's start could not read the PR's head: not ok, no round under way, the PR named, no brief written",
			s1 + start + s2 + tell + s3 + "\treview-agent\tr\t-\treview-agent: could not read " + url + "'s head (gh pr view --json headRefOid)\n",
			Review{URL: url}},
	} {
		log := filepath.Join(t.TempDir(), "events.tsv")
		if err := os.WriteFile(log, []byte("2026-10-25T00:00:00Z\tstory\tr\t-\tok\n"+c.log), 0o600); err != nil {
			t.Fatal(err)
		}
		c.want.Slug = "r"
		got, err := ReviewEvents(store.Files{}, log, []Reviewer{{Slug: "r", ReviewName: "review-r"}})
		if err != nil || len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.rule, got, err, c.want)
		}
	}
}
