package review

import (
	"testing"
	"time"
)

// If OtherRepo stops reading one of GitHub's remote forms, stops comparing owners (so a fork of the
// same name reads as the worktree's repo), compares with regard to case, or judges a local or
// non-GitHub remote, a row goes red.
func TestOtherRepo(t *testing.T) {
	const pr = "https://github.com/o/tmpl/pull/7"
	for _, tc := range []struct {
		name, origin, url string
		prRepo, own       string
		other             bool
	}{
		{"https with .git", "https://github.com/o/app.git", pr, "o/tmpl", "o/app", true},
		{"https with no .git", "https://github.com/o/app", pr, "o/tmpl", "o/app", true},
		{"scp form", "git@github.com:o/app.git", pr, "o/tmpl", "o/app", true},
		{"ssh:// form", "ssh://git@github.com/o/app.git", pr, "o/tmpl", "o/app", true},
		{"ssh:// with a port", "ssh://git@github.com:22/o/app.git", pr, "o/tmpl", "o/app", true},
		{"git+ssh:// with no user", "git+ssh://github.com/o/app.git", pr, "o/tmpl", "o/app", true},
		{"https with a user", "https://me@github.com/o/app.git", pr, "o/tmpl", "o/app", true},
		{"scp form with a numeric owner", "git@github.com:123/app.git", pr, "o/tmpl", "123/app", true},
		{"the same repo", "git@github.com:o/tmpl.git", pr, "o/tmpl", "o/tmpl", false},
		{"a fork of the same name", "https://github.com/user/tmpl.git", pr, "o/tmpl", "user/tmpl", true},
		{"the same repo in other case", "https://github.com/o/Tmpl.git", pr, "o/tmpl", "o/Tmpl", false},
		{"a local remote", "/tmp/x/app.git", pr, "", "", false},
		{"another host", "https://gitlab.com/o/app.git", pr, "", "", false},
		{"no remote", "", pr, "", "", false},
		{"no PR URL", "https://github.com/o/app.git", "https://github.com/o/tmpl", "", "", false},
	} {
		p, o, other := OtherRepo(tc.origin, tc.url)
		if p != tc.prRepo || o != tc.own || other != tc.other {
			t.Errorf("%s: OtherRepo gave %q, %q, %v; want %q, %q, %v", tc.name, p, o, other, tc.prRepo, tc.own, tc.other)
		}
	}
}

// If a record does not read back as written, ParseUnreviewed keeps a line that is no record, or
// UnreviewedSection names a record of another group or one made after the report, drops an earlier
// run's record (only the lead's delete clears one), names a PR twice, stops saying when it was refused
// or how to clear it, or names none when it should, a check goes red.
func TestUnreviewedRecordsAndSection(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 12, 9, 10, m, 0, 0, time.UTC) }
	recs := []Unreviewed{
		{At: at(5), Epic: "e", Slug: "s1", URL: "https://github.com/o/tmpl/pull/7", Why: OtherRepoWhy("o/tmpl", "o/app")},
		{At: at(1), Epic: "e", Slug: "s1", URL: "https://github.com/o/tmpl/pull/6", Why: "an earlier run's"},
		{At: at(9), Epic: "e", Slug: "s1", URL: "https://github.com/o/tmpl/pull/8", Why: "after the report"},
		{At: at(5), Epic: "f", Slug: "s2", URL: "https://github.com/o/tmpl/pull/9", Why: "another epic"},
		{At: at(6), Epic: "e", Slug: "s1", URL: "https://github.com/o/tmpl/pull/7", Why: "refused again"},
	}
	text := "not a record\n2026-12-09T10:05:00\te\turl\twhy\n"
	for _, r := range recs[:3] {
		text += r.Line() + "\n"
	}
	got := ParseUnreviewed("s1", text)
	if len(got) != 3 || got[0] != recs[0] || got[1] != recs[1] || got[2] != recs[2] {
		t.Errorf("ParseUnreviewed gave %+v; want the three records of s1, in order", got)
	}
	want := "\n## PRs no review agent reviewed\n\nswarm.sh added this section. review-agent refused each PR below, " +
		"because it is not in its story's worktree's repo, so it went on with no review agent's review. Review it by hand before it merges. " +
		"Once it is reviewed or merged, delete its lines from .swarm/unreviewed/<slug> (the whole file once none of its PRs is left), so later reports stop naming it.\n\n" +
		"- s1: https://github.com/o/tmpl/pull/7 (it is in o/tmpl, and its story's worktree is in o/app; refused at 2026-12-09T10:05:00Z)\n" +
		"- s1: https://github.com/o/tmpl/pull/6 (an earlier run's; refused at 2026-12-09T10:01:00Z)\n"
	if s := UnreviewedSection(recs, "e", at(8)); s != want {
		t.Errorf("UnreviewedSection for e up to 10:08 gave:\n%s\nwant:\n%s", s, want)
	}
	if s := UnreviewedSection(recs, "g", at(59)); s != "" {
		t.Errorf("UnreviewedSection for an epic with no records gave %q; want none", s)
	}
}
