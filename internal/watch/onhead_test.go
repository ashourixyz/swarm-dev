package watch

import "testing"

// Each case is what bash's review_on_head answered over the same findings file, .head file, events.tsv
// lines and review pane (the retired queue_test.sh's cases, and review_pass's base-merged chain).
func TestReviewOnHead(t *testing.T) {
	const sha, from, older = "aaaaaaa1", "bbbbbbb2", "ccccccc3"
	pass := "head: " + from + "\n\n## Findings\n\nnone\n"
	cases := []struct {
		name string
		r    OnHead
		open bool
		want bool
	}{
		{"a pass on the head", OnHead{Findings: "head: " + sha + "\n## Findings\nnone\n"}, false, true},
		{"the head's file with no Findings section", OnHead{Findings: "head: " + sha + "\nstopped\n"}, true, false},
		{"the head's file says the head moved", OnHead{Findings: "head: " + sha + "\n## Findings\nhead moved: x\n"}, true, false},
		{"a base merge from a passed head", OnHead{Findings: pass, Merged: map[string]string{sha: from}}, false, true},
		{"a base accepted from a passed head", OnHead{Findings: pass, Accepted: map[string]string{sha: from}}, false, true},
		{"two base merges back to a passed head", OnHead{Findings: pass, Merged: map[string]string{sha: older, older: from}}, false, true},
		{"a from-head that is no sha", OnHead{Findings: pass, Merged: map[string]string{sha: from + " x"}}, false, false},
		{"a base merge from itself", OnHead{Findings: "head: x\n## Findings\n", Merged: map[string]string{sha: sha}}, false, false},
		{"a review started on the head, still open", OnHead{Head: sha + "\n"}, true, true},
		{"a review started on the head, gone", OnHead{Head: sha + "\n"}, false, false},
		{"a review started on another head", OnHead{Head: older}, true, false},
		{"the head's file is no pass though a review started on it is open", OnHead{Findings: "head: " + sha + "\n", Head: sha}, true, false},
	}
	for _, c := range cases {
		read := false
		c.r.Open = func() bool { read = true; return c.open }
		if got := ReviewOnHead(c.r, sha); got != c.want {
			t.Errorf("%s: ReviewOnHead = %v, want %v", c.name, got, c.want)
		}
		if read && c.r.Head == "" {
			t.Errorf("%s: read the review pane with no .head file", c.name)
		}
	}
}

// review_pass follows at most BASE_MERGED_LINKS (10) base merges back: a pass eleven back is none.
func TestReviewOnHeadStopsAtTheLinkLimit(t *testing.T) {
	merged := map[string]string{}
	heads := []string{"h0", "h1", "h2", "h3", "h4", "h5", "h6", "h7", "h8", "h9", "h10", "h11"}
	for i := range len(heads) - 1 {
		merged[heads[i]] = heads[i+1]
	}
	open := func() bool { return false }
	for _, c := range []struct {
		passed string
		want   bool
	}{{"h10", true}, {"h11", false}} {
		r := OnHead{Findings: "head: " + c.passed + "\n## Findings\n", Merged: merged, Open: open}
		if got := ReviewOnHead(r, "h0"); got != c.want {
			t.Errorf("a pass on %s: ReviewOnHead(h0) = %v, want %v", c.passed, got, c.want)
		}
	}
}
