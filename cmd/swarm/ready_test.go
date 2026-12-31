package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readyTestFix is merge's fixture with story s in review, whose review passed the PR's head, and that head's
// checks green by GraphQL. Its plugin folder has bin/readonly/, whose ready file keeps a run out of events.tsv.
func readyTestFix(t *testing.T) *movedMergeGatesFix {
	t.Helper()
	f := movedMergeGatesNew(t)
	readonly, err := filepath.Abs("../../bin/readonly")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(readonly, f.home+"/bin/readonly"); err != nil {
		t.Fatal(err)
	}
	f.set("gq", "4000 2027-01-01T00:00:00Z")
	f.write("proj/.swarm/reviews/s.md", "head: "+movedMergeGatesHead+"\n\n## Findings\n\nnone\n")
	return f
}

// Each case runs swarm.sh ready as a process of its own. If a read of ready were wired to the wrong place
// (another head's checks, a story found by its prs: alone, another file than the review's or the log's),
// its exit stopped saying whether every PR is ready, or it wrote to GitHub or logged a line, this goes red.
func TestReadyCommand(t *testing.T) {
	const url, other = movedMergeGatesURL, "https://github.com/o/r/pull/8"
	const yes, no = "ready: " + url + " 1111111", "not ready: " + url + " 1111111 ("
	tell := "2026-12-31T11:00:00Z\ttell:findings\ts\tw:p\tok ~~ round=1 verdict=findings\n"
	for _, c := range []struct {
		name string
		set  func(f *movedMergeGatesFix)
		args []string
		code int
		want []string // the lines on stdout and stderr
	}{
		{"ready", func(*movedMergeGatesFix) {}, []string{url}, 0, []string{yes}},
		{"a red check", func(f *movedMergeGatesFix) {
			f.set(movedMergeGatesHead+".checks", strings.Replace(movedMergeGatesGreen, "success", "failure", 1))
		}, []string{url}, readyNo, []string{no + "a check is not green on 1111111: test (failure) u)"}},
		{"the checks cannot be read", func(f *movedMergeGatesFix) { f.set("workflows."+movedMergeGatesHead+".fail", "HTTP 502") }, []string{url}, readyNo,
			[]string{no + "not checked: the checks on 1111111: error gh api repos/o/r/contents/.github/workflows?ref=" + movedMergeGatesHead + ": HTTP 502)"}},
		{"a story in its first round, which has no prs: yet", func(f *movedMergeGatesFix) {
			f.story("s", "status: ready")
			f.write("proj/.swarm/reviews/s.md", "")
		}, []string{url}, readyNo, []string{no + "no review passed 1111111: of s's review file, it names no head)"}},
		{"a story that lists the PR, on a branch of another name", func(f *movedMergeGatesFix) {
			f.set("headref", "fix")
			f.write("proj/.swarm/reviews/s.md", "")
		}, []string{url}, readyNo, []string{no + "no review passed 1111111: of s's review file, it names no head)"}},
		{"a story that lists the PR under the repo's old owner", func(f *movedMergeGatesFix) {
			f.story("s", "status: review", "prs: https://github.com/old/r/pull/7")
			f.set("headref", "fix", "repo.old/r", `{"full_name":"o/r"}`, "repo.o/r", `{"full_name":"o/r"}`)
			f.write("proj/.swarm/reviews/s.md", "")
		}, []string{url}, readyNo, []string{no + "no review passed 1111111: of s's review file, it names no head)"}},
		{"gh cannot say whether a story lists the PR", func(f *movedMergeGatesFix) {
			f.story("s", "status: review", "prs: https://github.com/old/r/pull/7")
			f.set("headref", "fix", "repo.old/r.fail", "HTTP 502", "repo.o/r", `{"full_name":"o/r"}`)
		}, []string{url}, readyNo, []string{no + "not checked: which story it is: gh cannot say which repo old/r is now)"}},
		{"no story", func(f *movedMergeGatesFix) { f.set("headref", "story/gone") }, []string{other}, 0, []string{"ready: " + other + " 1111111"}},
		{"findings told", func(f *movedMergeGatesFix) { f.write("proj/.swarm/events.tsv", tell) }, []string{url}, readyNo,
			[]string{no + "s's builder was told findings at 2026-12-31T11:00:00Z and no review has finished since)"}},
		{"a review finished since", func(f *movedMergeGatesFix) {
			f.write("proj/.swarm/events.tsv", tell+"2026-12-31T12:00:00Z\treview-finished\ts\tw:p\tok ~~ round=2 verdict=pass\n")
		}, []string{url}, 0, []string{yes}},
		{"one of two is not ready", func(f *movedMergeGatesFix) { f.set("state.7", "MERGED", "headref", "x") }, []string{url, other}, readyNo,
			[]string{no + "it is merged)", "ready: " + other + " 1111111"}},
		{"no PR", func(*movedMergeGatesFix) {}, nil, exitUsage, []string{"swarm: usage: swarm.sh ready <PR URL>..."}},
		{"no PR URL, before any read", func(*movedMergeGatesFix) {}, []string{url, "s"}, exitUsage, []string{"swarm: ready: not a GitHub PR URL: s"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := readyTestFix(t)
			c.set(f)
			before := f.events()
			code, out := f.run(append([]string{"ready"}, c.args...)...)
			if want := strings.Join(c.want, "\n") + "\n"; code != c.code || out != want {
				t.Errorf("exit %d, want %d:\n%swant\n%s", code, c.code, out, want)
			}
			if got := f.events(); got != before {
				t.Errorf("events.tsv holds %q after it, and %q before", got, before)
			}
			for _, call := range f.calls() {
				if strings.HasPrefix(call, "pr ready") || strings.HasPrefix(call, "pr merge") || strings.Contains(call, "mutation") {
					t.Errorf("ready wrote to GitHub: gh %s", call)
				}
			}
			if c.code == exitUsage && len(f.calls()) != 0 {
				t.Errorf("gh calls %q before the arguments were refused; want none", f.calls())
			}
		})
	}
}
