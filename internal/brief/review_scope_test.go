package brief

import (
	"strings"
	"testing"
)

// The review agent never reads the diff, so its brief says what is out of scope in the fallback
// reviewer's own words (Scope) and carries none of that reviewer's checklist. If the brief drops the
// sentence, words it anew or gains the checklist, this goes red.
func TestReviewBriefScope(t *testing.T) {
	text, _ := ReviewBrief(reviewTestIn(t, "", nil))
	if n := strings.Count(text, Scope()); n != 1 {
		t.Errorf("the brief has the scope sentence %d times; want once:\n%s", n, text)
	}
	if strings.Contains(text, "Hold the PR to these") {
		t.Errorf("the brief has the fallback's checklist; want none:\n%s", text)
	}
}
