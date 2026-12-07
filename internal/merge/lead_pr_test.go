package merge

import "testing"

const leadURL = "https://github.com/o/r/pull/7"

// If the lead route stops refusing under merge = human, takes a PR a story or epic lists, or takes a
// builder's story/<slug> branch, a row goes red; so does one that refuses a PR the lead opened on any
// other branch, or that changes a refusal's words, which bash prints as they are.
func TestLeadRefusal(t *testing.T) {
	for _, c := range []struct {
		name string
		p    LeadPR
		want string
	}{
		{"a lead PR under merge = agent", LeadPR{URL: leadURL, HeadRef: "lead/config", Merge: "agent"}, ""},
		{"no head branch", LeadPR{URL: leadURL, HeadRef: "-", Merge: "agent"}, ""},
		{"a bare story/ branch is no story's", LeadPR{URL: leadURL, HeadRef: "story/", Merge: "agent"}, ""},
		{"merge = human", LeadPR{URL: leadURL, HeadRef: "lead/config", Merge: "human"},
			"--lead: " + leadURL + " waits on the user's merge (merge = human, and a PR outside every story is under no HLD that grants merge)"},
		{"no merge setting", LeadPR{URL: leadURL, HeadRef: "lead/config"},
			"--lead: " + leadURL + " waits on the user's merge (merge = , and a PR outside every story is under no HLD that grants merge)"},
		{"listed by a story", LeadPR{URL: leadURL, HeadRef: "lead/config", Merge: "agent", Listed: []string{"story s", "epic e"}},
			"--lead: story s lists " + leadURL + " on its prs: line, so it merges as that item's: run swarm.sh merge " + leadURL + " without --lead"},
		{"a builder's branch", LeadPR{URL: leadURL, HeadRef: "story/s", Merge: "agent"},
			"--lead: " + leadURL + " is on story/s, a builder's branch, not the lead's: run swarm.sh review s " + leadURL + ", then swarm.sh merge " + leadURL},
	} {
		if got := LeadRefusal(c.p); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// If ListsPR matches a prefix, a longer URL or another repo, or misses the URL among others, in another
// case of letters, in a YAML list or with leading zeros, as pr_stories finds it, a row goes red.
func TestListsPR(t *testing.T) {
	for _, c := range []struct {
		prs  string
		want bool
	}{
		{leadURL, true},
		{"https://github.com/o/r/pull/1 " + leadURL, true},
		{leadURL + "0", false},
		{"https://github.com/o/r/pull/", false},
		{"", false},
		{"https://github.com/O/R/pull/7", true},
		{"[https://github.com/o/r/pull/1, 'https://github.com/o/r/pull/007']", true},
		{"https://github.com/o/r/pull/1,https://github.com/o/r/pull/7", true},
		{"https://github.com/o/r2/pull/7", false},
	} {
		if got := ListsPR(c.prs, leadURL); got != c.want {
			t.Errorf("ListsPR(%q): got %v, want %v", c.prs, got, c.want)
		}
	}
}

// If the record line changes, merge's events.tsv line under the PR's URL changes with it.
func TestLeadRecord(t *testing.T) {
	want := "lead PR: no story or epic lists " + leadURL + ", so it merges as the lead's own"
	if got := LeadRecord(leadURL); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
