package review

import (
	"strconv"
	"testing"
)

// The heads the cases read: sha is the PR's head, from the head a pass names, other one with no review.
const (
	passSha   = "1111111111111111111111111111111111111111"
	passFrom1 = "2222222222222222222222222222222222222222"
	passOther = "3333333333333333333333333333333333333333"
)

// passOn is a findings file that passes head.
func passOn(head string) string { return "head: " + head + "\n\n## Findings\n\nnone\n" }

// passCase is one case: a findings file, a .head file, the heads base_merged_from and
// base_accepted_from give (as they print them: the last line's head, less its key=value tail, or none
// when it is not alphanumeric), whether review-s's pane is open, and bash's answers.
type passCase struct {
	name             string
	findings, head   string
	merged, accepted map[string]string
	open             bool
	pass, onHead     bool
}

// passCases are tests/diff_fixtures_review_pass.sh's cases, each with what bash's review_pass and
// review_on_head answered over the same files, events.tsv lines and pane (swarm.sh _review-pass and
// _review-on-head at 86bd1b98). A key=value tail, two lines for one head and a from-head that is not
// alphanumeric are the base reads' to read; here each reads as base_merged_from printed it.
func passCases() []passCase {
	stopped := "head: " + passSha + "\n\nstopped: the builder went away\n"
	return []passCase{
		{name: "a pass on the head", findings: passOn(passSha), pass: true, onHead: true},
		{name: "a stopped: file", findings: stopped},
		{name: "a head moved: file", findings: "head: " + passSha + "\n\n## Findings\n\nhead moved: " + passSha + " to " + passFrom1 + "\n"},
		{name: "a base-merged head followed to a pass", findings: passOn(passFrom1), merged: map[string]string{passSha: passFrom1}, pass: true, onHead: true},
		{name: "a base-accepted head followed to a pass", findings: passOn(passFrom1), accepted: map[string]string{passSha: passFrom1}, pass: true, onHead: true},
		{name: "a head recorded as made from itself", findings: passOn(passFrom1), merged: map[string]string{passSha: passSha}},
		{name: "a key=value tail on the line", findings: passOn(passFrom1), merged: map[string]string{passSha: passFrom1}, pass: true, onHead: true},
		{name: "two base-merged lines, the last from a head with no review", findings: passOn(passFrom1), merged: map[string]string{passSha: passOther}},
		{name: "two base-merged lines, the last from the passed head", findings: passOn(passFrom1), merged: map[string]string{passSha: passFrom1}, pass: true, onHead: true},
		{name: "a from-head that is not alphanumeric", findings: passOn(passFrom1), merged: map[string]string{passSha: passFrom1 + ";x"}},
		{name: "a from-head that is not alphanumeric, and a base-accepted line", findings: passOn(passFrom1),
			merged: map[string]string{passSha: passFrom1 + ";x"}, accepted: map[string]string{passSha: passFrom1}, pass: true, onHead: true},
		{name: "a review started on the head, open", head: passSha + "\n", open: true, onHead: true},
		{name: "a review started on the head, closed", head: passSha + "\n"},
		{name: "a file naming the head that is no pass, a review started on it open", findings: stopped, head: passSha + "\n", open: true},
		{name: "a review started on another head, open", head: passFrom1 + "\n", open: true},
		{name: "a pass on another head, a review started on this one open", findings: passOn(passFrom1), head: passSha + "\n", open: true, onHead: true},
	}
}

func TestPass(t *testing.T) {
	for _, c := range passCases() {
		if got := Pass(c.findings, passSha, CarriedBases(c.merged, c.accepted)); got != c.pass {
			t.Errorf("%s: Pass = %v, want %v", c.name, got, c.pass)
		}
	}
}

func TestOnHead(t *testing.T) {
	for _, c := range passCases() {
		read := false
		r := OnHeadReads{Findings: c.findings, Head: c.head, Bases: CarriedBases(c.merged, c.accepted),
			Open: func() bool { read = true; return c.open }}
		if got := OnHead(r, passSha); got != c.onHead {
			t.Errorf("%s: OnHead = %v, want %v", c.name, got, c.onHead)
		}
		if read && c.head == "" {
			t.Errorf("%s: read the review pane with no .head file", c.name)
		}
	}
}

// review_pass follows at most BASE_MERGED_LINKS (10) heads back: with h0 made from h1, and so on to
// h11, a pass on h10 carries to h0 and a pass on h11 does not, as bash answered.
func TestPassStopsAtTheLinkLimit(t *testing.T) {
	merged := map[string]string{}
	for i := range 11 {
		merged["h"+strconv.Itoa(i)] = "h" + strconv.Itoa(i+1)
	}
	for _, c := range []struct {
		passed string
		want   bool
	}{{"h10", true}, {"h11", false}} {
		if got := Pass(passOn(c.passed), "h0", CarriedBases(merged, nil)); got != c.want {
			t.Errorf("a pass on %s: Pass(h0) = %v, want %v", c.passed, got, c.want)
		}
	}
}

// A pass on the head itself reads no base head, and a file that is no pass reads none either: no head
// it was made from can pass in that file.
func TestPassReadsNoBaseHeadItNeedsNot(t *testing.T) {
	reads := 0
	count := func(string) string { reads++; return passFrom1 }
	b := Bases{Merged: count, Accepted: count}
	for _, findings := range []string{passOn(passSha), "head: " + passFrom1 + "\n\nstopped: x\n"} {
		reads = 0
		Pass(findings, passSha, b)
		if reads != 0 {
			t.Errorf("Pass over %q read %d base heads, want none", findings, reads)
		}
	}
}

// Bases{} follows no head: a pass on the head it was made from is no pass on sha.
func TestPassWithNoBases(t *testing.T) {
	if Pass(passOn(passFrom1), passSha, Bases{}) {
		t.Error("Pass with no base reads passed a head the file does not name")
	}
	if !Pass(passOn(passSha), passSha, Bases{}) {
		t.Error("Pass with no base reads did not pass the head the file names")
	}
}
