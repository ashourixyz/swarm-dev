package brief

import (
	"io"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// The conductor's review rule knows a held: stop note by the text swarm.sh review holds a stacked story
// with. The note here is built from review's own refusal, so if either side's words change alone, or the
// rule stops saying to nudge no builder and start no review agent on it, this goes red.
func TestHeldNoteMatchesConductorRule(t *testing.T) {
	err := review.Mark(review.MarkDeps{
		Board: "/p/docs", Out: io.Discard, Err: io.Discard,
		ItemFile:    func(slug string) (string, error) { return "/p/docs/stories/" + slug + ".md", nil },
		OpenParents: func(string) (string, error) { return "p", nil },
		Set:         func(string, []frontmatter.Pair) error { return nil },
		Round:       func(string) int { return 1 },
		MoneyWalk:   func(string) string { return "" },
		Fields:      func(...string) {},
	}, []string{"s1", "https://github.com/o/svc/pull/7"})
	if err == nil {
		t.Fatal("review took a story whose parent p is still open")
	}
	r, ok := Lookup(conductStopReviewName)
	if !ok {
		t.Fatalf("no rule %s", conductStopReviewName)
	}
	rule, _ := r.Text(Input{Home: "/plug"}, nil)
	form := conductStopBetween(t, strings.Join(strings.Fields(rule), " "), "A why that holds `",
		"` (swarm.sh review's refusal, which it prints after `swarm: `) is a stacked story `swarm.sh review` held until its parents merge: nudge no builder and start no review agent")
	want := strings.NewReplacer("<slug>", "s1", "<p>", "p").Replace(form)
	if note := "review-s1 stopped on " + reviewHandoffHead + ": swarm: " + err.Error(); !strings.HasPrefix(want, "held: ") || !strings.Contains(note, want) {
		t.Errorf("the rule reads a held: note by %q, which the note %q does not hold", want, note)
	}
}
