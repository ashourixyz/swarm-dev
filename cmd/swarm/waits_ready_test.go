package main

// swarm.sh waits' check of its PRs (waits_ready.go), run as a process of its own over ready_test.go's fixture,
// with a gh in front of the fixture's that logs each call and answers the reads that fixture has no answer for.

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// waitsReadyTestGh logs its call, a line each, and answers from files under the root: threads.<n>[.<cursor>]
// for a page of a PR's review threads, and branch.<owner>_<repo> for a PR looked up by its branch, in the repo of
// the folder it runs in when none is named, as gh does. threads.<n>.hang makes that read sleep. Each PR has a
// merge commit of its own, as on GitHub. The fixture's gh answers the rest.
const waitsReadyTestGh = `#!/bin/bash
root='%s'
printf '%%s\n' "${*//$'\n'/ }" >> "$root/waits-calls"
n= after= repo=
for a in "$@"; do
  case "$last" in --repo) repo=$a ;; esac
  case "$a" in number=*) n=${a#number=} ;; after=*) after=.${a#after=} ;; esac
  last=$a
done
case "$*" in
  *reviewThreads*)
    [ ! -e "$root/threads.$n.hang" ] || exec sleep 60
    [ ! -e "$root/threads.$n$after" ] || exec cat "$root/threads.$n$after" ;;
  *commits/refs/pull/*/merge)
    n="$*"; n=${n##*/pull/}
    printf '{"sha":"%%040d","parents":[{"sha":"%%040d"},{"sha":"%s"}]}\n' "${n%%/merge}" 0
    exit ;;
  "pr view "[a-z]*)
    [ -n "$repo" ] || { repo=$(git remote get-url origin); repo=${repo#https://github.com/}; }
    exec cat "$root/branch.${repo/\//_}" ;;
esac
exec "$root/bin/gh-answers" "$@"
`

// waitsReadyTestFix is readyTestFix's project under merge = human, with no story yet and waitsReadyTestGh.
func waitsReadyTestFix(t *testing.T) *movedMergeGatesFix {
	t.Helper()
	f := readyTestFix(t)
	f.set("headref", "x") // no story's branch: each PR's story is the one that lists it
	f.write("proj/.claude/swarm/config", "merge = human\n")
	if err := os.Remove(f.proj + "/docs/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.bin+"/gh", f.bin+"/gh-answers"); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, f.bin+"/gh", fmt.Sprintf(waitsReadyTestGh, f.root, movedMergeGatesHead))
	return f
}

// waitsReadyTestURL is the URL of PR n.
func waitsReadyTestURL(n int) string { return "https://github.com/o/r/pull/" + strconv.Itoa(n) }

// waitsReadyTestStory puts story slug in review with PRs ns, its review passed on their head.
func waitsReadyTestStory(f *movedMergeGatesFix, slug string, ns ...int) {
	f.t.Helper()
	var urls []string
	for _, n := range ns {
		urls = append(urls, waitsReadyTestURL(n))
	}
	f.story(slug, "status: review", "kind: code", "prs: "+strings.Join(urls, " "))
	f.write("proj/.swarm/reviews/"+slug+".md", "head: "+movedMergeGatesHead+"\n\n## Findings\n\nnone\n")
}

// waitsReadyTestCalls is how many GraphQL and REST calls gh got since the last ask.
func waitsReadyTestCalls(f *movedMergeGatesFix) (graphql, rest int) {
	f.t.Helper()
	for l := range strings.Lines(f.read("waits-calls")) {
		if strings.HasPrefix(l, "pr ") || strings.HasPrefix(l, "api graphql ") {
			graphql++
		} else {
			rest++
		}
	}
	if err := os.Remove(f.root + "/waits-calls"); err != nil {
		f.t.Fatal(err)
	}
	return graphql, rest
}

// waitsReadyTestThreads is a page of review threads on the PR's head: the page after it starts at next, "" for
// none, and it holds one open thread of reviewer alice's when open.
func waitsReadyTestThreads(next string, open bool) string {
	nodes := ""
	if open {
		nodes = `{"id":"T1","isResolved":false,"path":"b.go","line":3,"comments":{"nodes":[{"body":"Why?","author":{"__typename":"User","login":"alice"}}]}}`
	}
	return fmt.Sprintf(`{"data":{"repository":{"pullRequest":{"headRefOid":%q,"reviewThreads":{"pageInfo":{"hasNextPage":%t,"endCursor":%q},"nodes":[%s]}}}}}`,
		movedMergeGatesHead, next != "", next, nodes)
}

// waitsReadyTestEnd is the last row outside herdr.
const waitsReadyTestEnd = waitsOutside + "\n"

// waitsReadyTestRow is the row of slug's PR n, no record saying when its wait began.
func waitsReadyTestRow(slug string, n int, whys string) string {
	row := "awaiting your merge: " + slug + " " + waitsReadyTestURL(n) + ", age not known"
	if whys == "" {
		return "  " + row + ", ready: 1111111\n"
	}
	return "  not ready: " + row + " (" + whys + ")\n"
}

// waitsReadyTestWant fails the test unless swarm.sh waits exits 0 and prints rows, and nothing on stderr.
func waitsReadyTestWant(f *movedMergeGatesFix, rows ...string) {
	f.t.Helper()
	code, out := f.run("waits")
	if want := waitsHeading + "\n" + strings.Join(rows, "") + waitsReadyTestEnd; code != 0 || out != want {
		f.t.Errorf("waits exited %d and printed\n%s\nwant 0 and\n%s", code, out, want)
	}
}

// The command calls a PR ready only as swarm.sh ready does. If it ran no check, or dropped a reason or a hold's
// tag, this goes red.
func TestWaitsReadyAnswers(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	waitsReadyTestStory(f, "clean", 7)
	waitsReadyTestStory(f, "held", 8)
	waitsReadyTestStory(f, "thread", 9)
	waitsReadyTestStory(f, "told", 10)
	f.write("proj/.swarm/board-state/stories/held", "protected: "+waitsReadyTestURL(8)+" "+movedMergeGatesHead+" 1 .github/x\n")
	f.write("threads.8", waitsReadyTestThreads("", true))
	f.write("threads.9", waitsReadyTestThreads("", true))
	f.write("proj/.swarm/events.tsv", "2026-12-31T11:00:00Z\ttell:findings\ttold\tw:p\tok ~~ round=1 verdict=findings\n")
	thread := "open review thread by alice: b.go:3: Why?"
	code, out := f.run("waits")
	out = regexp.MustCompile(`(pull/8), waiting [0-9]+ d`).ReplaceAllString(out, "$1, age not known") // held since 1970
	want := waitsHeading + "\n" + waitsReadyTestRow("clean", 7, "") +
		strings.Replace(waitsReadyTestRow("held", 8, thread), "merge:", "merge (protected path):", 1) +
		waitsReadyTestRow("thread", 9, thread) +
		waitsReadyTestRow("told", 10, "told's builder was told findings at 2026-12-31T11:00:00Z and no review has finished since") + waitsReadyTestEnd
	if code != 0 || out != want {
		t.Errorf("waits exited %d and printed\n%s\nwant 0 and\n%s", code, out, want)
	}
}

// A story's PRs get a row each, and one that merged or closed before reconcile has run gets none. If its row
// were printed with ready's text, or the two open ones shared an answer or an age, this goes red.
func TestWaitsReadyEnded(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	waitsReadyTestStory(f, "closed", 7)
	waitsReadyTestStory(f, "merged", 8)
	waitsReadyTestStory(f, "two", 9, 90, 10)
	f.set("state.7", "CLOSED", "state.8", "MERGED", "state.10", "MERGED")
	f.write("threads.90", waitsReadyTestThreads("", true))
	reviewed := func(n, hours int) string {
		return clock.Real().Add(-time.Duration(hours)*time.Hour).UTC().Format(time.RFC3339) + "\treview\ttwo\tw:p\tok (" + waitsReadyTestURL(n) + ")\n"
	}
	f.write("proj/.swarm/events.tsv", reviewed(90, 49)+reviewed(9, 3))
	waitsReadyTestWant(f, strings.Replace(waitsReadyTestRow("two", 9, ""), "age not known", "waiting 3 h", 1),
		strings.Replace(waitsReadyTestRow("two", 90, "open review thread by alice: b.go:3: Why?"), "age not known", "waiting 2 d", 1))
}

// A refused merge of two PRs, whose reason quotes the second's URL, keeps its words and its whole reason in each
// PR's row, as status prints them. If the cut ran to the last place that URL stands, this goes red.
func TestWaitsReadyRefusedTwo(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	waitsReadyTestStory(f, "two", 7, 8)
	why := "denied: swarm.sh merge " + waitsReadyTestURL(8) + " was not asked for"
	f.write("proj/.swarm/reviews/two.stop.md", next.WaitRefusedLine+" "+why+"\n")
	at := clock.Real().Add(-2 * time.Hour)
	if err := os.Chtimes(f.proj+"/.swarm/reviews/two.stop.md", at, at); err != nil {
		t.Fatal(err)
	}
	row := func(prs string) string {
		return "  refused merge: two " + prs + ", Claude Code refused the swarm's merge, so it waits for your yes (" + why + "), waiting 2 h"
	}
	waitsReadyTestWant(f, row(waitsReadyTestURL(7))+", ready: 1111111\n", row(waitsReadyTestURL(8))+", ready: 1111111\n")
	if code, out := f.run("status"); code != 0 || !strings.Contains(out, row(waitsReadyTestURL(7)+" "+waitsReadyTestURL(8))+waitsReady+"\n") {
		t.Errorf("status exited %d and printed\n%s\nwant 0 and the same row, with both PRs", code, out)
	}
}

// Ten PRs cost the reads docs/reference-building.md states, in the same rows in board order on each run. If a
// read were added a PR, or the docs' number changed, this goes red. Under -race it holds the reads apart too.
func TestWaitsReads(t *testing.T) {
	t.Parallel()
	const prs = 10
	f := waitsReadyTestFix(t)
	f.extra = append(f.extra, mainWorkflowCacheVar+"="+f.root+"/workflows")
	f.set("workflows", movedMergeGatesListing("ci"))
	var rows []string
	for i := range prs {
		slug := fmt.Sprintf("s%02d", i)
		waitsReadyTestStory(f, slug, 20+i)
		rows = append(rows, waitsReadyTestRow(slug, 20+i, ""))
	}
	docs, err := os.ReadFile("../../docs/reference-building.md")
	if err != nil {
		t.Fatal(err)
	}
	stated := regexp.MustCompile(`With 10 PRs in review that is ([0-9]+) GraphQL calls a run, and ([0-9]+) an hour at a run every 5 minutes\.
It adds ([0-9]+) REST calls a PR on a green head: .*
The first run on a merge commit adds ([0-9]+) for the list of its workflow files and ([0-9]+) for each file`).FindSubmatch(docs)
	if stated == nil {
		t.Fatal("docs/reference-building.md does not state the reads")
	}
	n := make([]int, len(stated))
	for i := range n[1:] {
		n[i+1], _ = strconv.Atoi(string(stated[i+1])) // the pattern takes digits alone
	}
	for run, wantREST := range []int{prs * (n[3] + n[4] + n[5]), prs * n[3]} {
		waitsReadyTestWant(f, rows...)
		graphql, rest := waitsReadyTestCalls(f)
		if graphql != 30 || graphql != n[1] || graphql*12 != n[2] || rest != wantREST {
			t.Errorf("run %d made %d GraphQL and %d REST calls; want 30 and %d, and the docs state %q", run+1, graphql, rest, wantREST, stated[0])
		}
	}
}

// Ten PRs read at once say once that GraphQL's budget is nearly spent. If each said it, this goes red.
func TestWaitsReadySaysOnce(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	f.write("proj/.swarm/gh-rate", "4000 5000 4102444800\ngraphql 50 5000 4102444800\n")
	for i := range 10 {
		waitsReadyTestStory(f, fmt.Sprintf("s%02d", i), 20+i)
	}
	code, out := f.run("waits")
	if code != 0 || strings.Count(out, "nearly spent") != 1 || strings.Count(out, ", ready: 1111111\n") != 10 {
		t.Errorf("waits exited %d and printed\n%s\nwant 0, one line of the spent budget and ten ready PRs", code, out)
	}
}

// waitsReadyTestBound is well past the deadline the cut test sets, and under the bound a thread read has of its own.
const waitsReadyTestBound = 25 * time.Second

// Reads that sleep past the deadline are cut, and their PRs say what was not checked, where the other keeps its
// answer. If ready's host had no deadline, the thread read would run to its own bound: this goes red.
func TestWaitsReadyCut(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	f.extra = append(f.extra, nextEnvSeconds+"=10")
	waitsReadyTestStory(f, "a", 7)
	waitsReadyTestStory(f, "b", 8)
	waitsReadyTestStory(f, "c", 9)
	f.write("threads.7.hang", "")
	f.set("hang", "-F n=9 ")
	began := clock.Real()
	code, out := f.run("waits")
	if took := clock.Real().Sub(began); took > waitsReadyTestBound {
		t.Errorf("waits took %v: a read was not cut at the deadline", took)
	}
	const cut = ": the time for this list ran out"
	want := waitsHeading + "\n" + waitsReadyTestRow("a", 7, "not checked: its review threads"+cut) + waitsReadyTestRow("b", 8, "") +
		waitsReadyTestRow("c", 9, "not checked: the checks on 1111111"+cut+"; not checked: its review threads"+cut) +
		waitsReadyTestEnd + "\nskipped (over 10 s): swarm.sh ready's reads\n"
	if code != 0 || out != want {
		t.Errorf("waits exited %d and printed\n%s\nwant 0 and\n%s", code, out, want)
	}
}

// A PR's later pages of threads are read, one call each. If the read stopped at the first page, the open thread
// on the last would be missed: this goes red.
func TestWaitsReadyPages(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	waitsReadyTestStory(f, "a", 7)
	waitsReadyTestWant(f, waitsReadyTestRow("a", 7, ""))
	one, _ := waitsReadyTestCalls(f)
	f.write("threads.7", waitsReadyTestThreads("p2", false))
	f.write("threads.7.p2", waitsReadyTestThreads("p3", false))
	f.write("threads.7.p3", waitsReadyTestThreads("", true))
	waitsReadyTestWant(f, waitsReadyTestRow("a", 7, "open review thread by alice: b.go:3: Why?"))
	if three, _ := waitsReadyTestCalls(f); three != one+2 {
		t.Errorf("three pages of threads took %d GraphQL calls and one page %d; want two more", three, one)
	}
}

// A board PR's row, which has only a branch, gets the PR of the listed project's own repo, whatever folder the
// command runs in and whatever GH_REPO says. If gh were not told the repo, the other repo's merged PR on the same
// branch would end the row; if a PR of another branch were taken, its answer would stand for this one's: red.
func TestWaitsReadyBranch(t *testing.T) {
	t.Parallel()
	f := waitsReadyTestFix(t)
	other := f.root + "/other"
	f.git(f.root, "init", "-q", "-b", "main", other)
	f.git(other, "remote", "add", "origin", "https://github.com/o/other")
	f.git(f.proj, "remote", "set-url", "origin", "https://github.com/o/r")
	f.git(f.proj, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start")
	f.git(f.proj, "worktree", "add", "-q", "-b", "board/x", f.root+"/wt")
	f.git(f.proj, "update-ref", "refs/remotes/origin/board/x", "HEAD")
	f.set("state.8", "MERGED")
	f.write("branch.o_other", `{"url":"https://github.com/o/other/pull/8","headRefName":"board/x"}`)
	run := func() string {
		cmd := exec.Command(os.Args[0], "waits")
		cmd.Dir, cmd.Env = other, append(f.environ(), "SWARM_PROJECT="+f.proj, "GH_REPO=o/other")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("waits: %v\n%s", err, out)
		}
		return waitsReadyTestAge.ReplaceAllString(string(out), "")
	}
	const row = "board PR open: board/x, "
	const link = "https://github.com/o/r/pulls?q=is:open+head:board/x"
	for _, c := range []struct{ name, answer, want string }{
		{"its PR", `{"url":"` + waitsReadyTestURL(7) + `","headRefName":"board/x"}`, "  " + row + waitsReadyTestURL(7) + ", ready: 1111111"},
		{"another branch's PR", `{"url":"` + waitsReadyTestURL(7) + `","headRefName":"x"}`,
			"  not ready: " + row + link + " (not checked: the PR of board/x: gh gave no PR with that head branch)"},
		{"no PR", "", "  not ready: " + row + link + " (not checked: the PR of board/x: gh pr view exited 1: "},
	} {
		if c.answer == "" {
			if err := os.Remove(f.root + "/branch.o_r"); err != nil {
				t.Fatal(err)
			}
		} else {
			f.write("branch.o_r", c.answer)
		}
		if out := run(); !strings.HasPrefix(out, waitsHeading+"\n"+waitsReadyTestEnd+c.want) {
			t.Errorf("%s: waits printed\n%s\nwant the row\n%s", c.name, out, c.want)
		}
	}
}

// waitsReadyTestAge is a row's age.
var waitsReadyTestAge = regexp.MustCompile(`, waiting [0-9]+ [a-z]+`)

// With .swarm read-only and a gh that fails, as in a reviewer's sandbox, each PR has its row as not checked. If a
// read that keeps something stopped the list, or left a file or a folder in the project or HOME, this goes red.
func TestWaitsReadyReadOnly(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only folder")
	}
	f := waitsReadyTestFix(t)
	waitsReadyTestStory(f, "a", 7)
	waitsReadyTestStory(f, "b", 8)
	writeExecutable(t, f.bin+"/gh", "#!/bin/sh\necho 'no network' >&2\nexit 1\n")
	f.write("tmp/keep", "")
	f.extra = append(f.extra, "TMPDIR="+f.root+"/tmp", mainWorkflowCacheVar+"="+f.root+"/.swarm/workflows")
	swarm := f.proj + "/.swarm"
	if err := os.Chmod(swarm, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(swarm, 0o755) })
	before := waitsTestFiles(t, f.root)
	why := func(n int) string {
		return "not checked: the PR: gh cannot read the head of " + waitsReadyTestURL(n) + ": no network"
	}
	waitsReadyTestWant(f, waitsReadyTestRow("a", 7, why(7)), waitsReadyTestRow("b", 8, why(8)))
	if after := waitsTestFiles(t, f.root); after != before {
		t.Errorf("waits changed the files:\n%s", waitsTestDiff(before, after))
	}
	if _, err := os.Stat(f.root + "/.swarm"); !os.IsNotExist(err) {
		t.Errorf("waits made %s/.swarm (%v)", f.root, err)
	}
}
