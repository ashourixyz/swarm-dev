package dataset

import (
	"reflect"
	"strings"
	"testing"
)

// reportCacheRows is outcomes' rows for three merged stories, a, b and c, in that order.
var reportCacheRows = reportTestHeader + "\n" + strings.Join([]string{"d\ta\tcode\ttrue", "d\tb\tcode\ttrue", "d\tc\tcode\ttrue"}, "\n")

// reportCacheStories is a readable story for each of reportCacheRows' slugs.
var reportCacheStories = map[string]string{"a": "x\n", "b": "x\n", "c": "x\n"}

// reportCacheLines is the merged lines outcomes hands on for slug, as reportTestHost's list prints
// them once $( ) has cut its NUL and its trailing newlines.
func reportCacheLines(slug string) string {
	return "u/" + slug + "\t2026-11-02T15:00:00Z\tc0\th\n\nsecond"
}

// reportCacheRun runs Report over reportCacheRows with merged handed in, gh failing the list of each
// slug in fail, and gives the PR lines, the gh calls and stderr.
func reportCacheRun(t *testing.T, merged map[string]string, fail map[string]bool) (prs, calls, stderr string) {
	t.Helper()
	var got []string
	in, out, errs := reportTestIn(t, reportCacheRows, reportCacheStories, reportTestHost{auth: true, failList: fail, calls: &got})
	in.Merged = merged
	if err := Report(in); err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(out[1], in.ProjectDir, "<p>"), strings.ReplaceAll(strings.Join(got, "\n"), in.ProjectDir, "<p>"), errs.String()
}

// If dataset asks gh for a story's merged PRs that outcomes already handed on, or writes them in any
// other way than the lines it read from gh, this goes red. So does a story outcomes said had no merged
// PR ("") being read from gh or skipped.
func TestReportCacheMergedHandedIn(t *testing.T) {
	read, readCalls, _ := reportCacheRun(t, nil, nil)
	list := " --state merged --json url,mergedAt,mergeCommit,commits --jq " + reportFilter
	if want := "<p>: pr list --head story/a" + list + "\n<p>: pr list --head story/b" + list + "\n<p>: pr list --head story/c" + list; readCalls != want {
		t.Fatalf("with nothing handed in, gh calls %q; want each story's merged list", readCalls)
	}
	all := map[string]string{"a": reportCacheLines("a"), "b": reportCacheLines("b"), "c": reportCacheLines("c")}
	prs, calls, stderr := reportCacheRun(t, all, nil)
	if calls != "" || stderr != "" {
		t.Errorf("with every story handed in: gh calls %q, stderr %q; want none", calls, stderr)
	}
	if prs != read {
		t.Errorf("with every story handed in, PR lines %q; want the lines read from gh, %q", prs, read)
	}
	all["b"] = ""
	prs, calls, stderr = reportCacheRun(t, all, nil)
	want := "a\t<p>\tu/a\t2026-11-02T15:00:00Z\tc0\th\na\t<p>\tsecond\nc\t<p>\tu/c\t2026-11-02T15:00:00Z\tc0\th\nc\t<p>\tsecond\n"
	if calls != "" || stderr != "" || prs != want {
		t.Errorf("with b handed in as no merged PR: gh calls %q, stderr %q, PR lines %q; want none, none, %q", calls, stderr, prs, want)
	}
}

// A merged story missing from what outcomes handed on is read from gh as before, and a failed read
// skips it, counted, after gh auth status. If dataset stops reading such a story, takes another
// story's lines for it, or stops skipping a failed read, this goes red.
func TestReportCacheMergedMissing(t *testing.T) {
	read, _, _ := reportCacheRun(t, nil, nil)
	prs, calls, stderr := reportCacheRun(t, map[string]string{"a": reportCacheLines("a"), "c": reportCacheLines("c")}, nil)
	list := " --state merged --json url,mergedAt,mergeCommit,commits --jq " + reportFilter
	if want := "<p>: pr list --head story/b" + list; calls != want || stderr != "" || prs != read {
		t.Errorf("with b missing: gh calls %q, stderr %q, PR lines %q; want only b's list, no line, %q", calls, stderr, prs, read)
	}
	prs, calls, stderr = reportCacheRun(t, map[string]string{"a": reportCacheLines("a")}, map[string]bool{"c": true})
	if want := []string{"<p>: pr list --head story/b" + list, "<p>: pr list --head story/c" + list, ": auth status"}; !reflect.DeepEqual(strings.Split(calls, "\n"), want) {
		t.Errorf("with b and c missing, c's list failing: gh calls %q; want %q", calls, want)
	}
	if want := "dataset: skipped 1 stories whose story, repo or PRs could not be read; their lines from the last run stay\n"; stderr != want {
		t.Errorf("with c's list failing: stderr %q; want %q", stderr, want)
	}
	if want := strings.Join(strings.SplitAfter(read, "\n")[:4], ""); prs != want {
		t.Errorf("with c's list failing: PR lines %q; want a's and b's alone, %q", prs, want)
	}
}
