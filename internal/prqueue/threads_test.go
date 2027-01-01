package prqueue

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// threadsTestBot is the open thread a review bot left on PR 1.
var threadsTestBot = review.Thread{ID: "T1", Path: "a.go", Line: 12, Opener: "coderabbitai", Said: "The loop never ends."}

// threadsTestHeld is the merge: line held for threadsTestBot.
const threadsTestHeld = "merge: s1 " + reviewTestURL + "1 (held: open review-bot thread: a.go:12: The loop never ends.; exit: " + threadsExitMerge + ")"

// threadsTestReader answers PR 1 with threadsTestBot, each URL in fail with an error, and any other PR
// with none, all at reviewTestThreadsHead, and logs each URL it reads.
func threadsTestReader(reads *[]string, fail ...string) ThreadsRead {
	return func(url string) (review.Threads, error) {
		*reads = append(*reads, url)
		switch {
		case slices.Contains(fail, url):
			return review.Threads{}, errors.New("gh api graphql failed (exit 1):\nHTTP 502")
		case url == reviewTestURL+"1":
			return review.Threads{Head: reviewTestThreadsHead, Open: []review.Thread{threadsTestBot}}, nil
		}
		return review.Threads{Head: reviewTestThreadsHead}, nil
	}
}

// threadsTestDeps is reviewTestDeps for three review items, s1 on green PR 1, s2 on red PR 2 and s7
// on green PR 15, and threads read by threadsTestReader.
func threadsTestDeps(t *testing.T, dir string, reads *[]string, protected string, fail ...string) ReviewDeps {
	t.Helper()
	items := "r,s1," + reviewTestURL + "1,0|r,s2," + reviewTestURL + "2,0|r,s7," + reviewTestURL + "15,0"
	d := reviewTestDeps(t, dir, reviewTestAnswers(t), &strings.Builder{}, reviewHuman, items, protected)
	d.Threads = threadsTestReader(reads, fail...)
	return d
}

// The merge: line is the user's cue to merge. If the heads pass stopped reading a green item's threads
// (or read a red one's, which costs a read for nothing), or wrote a verdict or a threads line that did not say an open bot thread holds PR 1, the
// queue would list PR 1 as ready to merge with the bot's point open, and this goes red. So it does if
// the queue's line stopped naming the thread's path, line and first line, or listed it as plain.
func TestHeadsHoldAMergeLineOnAnOpenBotThread(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	var reads []string
	d := threadsTestDeps(t, dir, &reads, "")
	if err := Heads(d, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{reviewTestURL + "1", reviewTestURL + "15"}; !slices.Equal(reads, want) {
		t.Errorf("threads read for %q; want %q", reads, want)
	}
	wantVerdicts := "threads merge: s1 " + reviewTestURL + "1\nred merge: s2 " + reviewTestURL + "2\ngreen merge: s7 " + reviewTestURL + "15\n"
	if got := headsTestFile(t, d.Verdicts); got != wantVerdicts {
		t.Errorf("verdicts:\n got %q\nwant %q", got, wantVerdicts)
	}
	wantThreads := reviewTestURL + "1 " + reviewTestThreadsHead + " open open review-bot thread: a.go:12: The loop never ends.\n" +
		reviewTestURL + "15 " + reviewTestThreadsHead + " none\n"
	if got := headsTestFile(t, d.ThreadsFile); got != wantThreads {
		t.Errorf("threads file:\n got %q\nwant %q", got, wantThreads)
	}
	lines, err := ReviewLines(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{threadsTestHeld, "merge: s7 " + reviewTestURL + "15"}; !slices.Equal(lines, want) {
		t.Errorf("queue lines:\n got %q\nwant %q", lines, want)
	}
}

// A PR held for a protected path waits on the user's merge, but one with an open bot thread is no PR
// to merge yet. If the protected hold's line stood in place of the thread's, the user would be told
// to merge it, and this goes red.
func TestAnOpenThreadHoldsAProtectedPRToo(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	var reads []string
	protected := reviewTestURL + "1 0000000000000000000000000000000000000001 100 bin/x.sh"
	d := threadsTestDeps(t, dir, &reads, protected)
	if err := Heads(d, nil); err != nil {
		t.Fatal(err)
	}
	lines, err := ReviewLines(d, reviewTestHolds(t, d.Heads.Held, []string{protected}, false))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(lines, threadsTestHeld) {
		t.Errorf("queue lines %q lack %q", lines, threadsTestHeld)
	}
}

// A read of the threads that fails is no answer. If it read as none, a green item with an open thread
// would wake the lead as ready to merge, and this goes red: its verdict must be unread, which wakes no
// one with a merge: line unless that line was already shown, and its threads line must say why on one
// line. The queue prints the unread: line for it, naming the threads among the reads that failed, or the
// lead never hears that gh failed.
func TestHeadsReadAFailedThreadsReadAsUnread(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	var reads []string
	d := threadsTestDeps(t, dir, &reads, "", reviewTestURL+"15")
	if err := Heads(d, nil); err != nil {
		t.Fatal(err)
	}
	if got := headsTestFile(t, d.Verdicts); !strings.Contains(got, "unread merge: s7 "+reviewTestURL+"15\n") {
		t.Errorf("verdicts %q: want s7 unread", got)
	}
	want := reviewTestURL + "15 - unread gh api graphql failed (exit 1): HTTP 502\n"
	if got := headsTestFile(t, d.ThreadsFile); !strings.Contains(got, want) {
		t.Errorf("threads file %q lacks %q", got, want)
	}
	lines, err := ReviewLines(d, "")
	if err != nil {
		t.Fatal(err)
	}
	unread := reviewUnreadLine + "s7 " + reviewTestURL + "15" + reviewUnreadExit
	if want := []string{threadsTestHeld, unread}; !slices.Equal(lines, want) {
		t.Errorf("queue lines %q; want %q", lines, want)
	}
	if len(lines) < 2 || !strings.Contains(lines[1], "review-bot threads") {
		t.Errorf("queue lines %q: no unread: line that names the threads read", lines)
	}
}

// If the heads pass ran with no read of the threads, every green item would wake the lead as ready to
// merge, whatever its threads: it must fail, and leave the verdicts file as the last good pass left
// it, or this goes red.
func TestHeadsNeedAThreadsRead(t *testing.T) {
	headsTestNoSettings(t)
	dir := t.TempDir()
	var reads []string
	d := threadsTestDeps(t, dir, &reads, "")
	d.Threads = nil
	if err := os.WriteFile(d.Verdicts, []byte("green merge: s1 x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Heads(d, nil); err == nil {
		t.Error("Heads ran with no threads read")
	}
	if got := headsTestFile(t, d.Verdicts); got != "green merge: s1 x\n" {
		t.Errorf("verdicts file: got %q", got)
	}
}

// The unmerged: line's exit is what the lead runs. If it said to merge a PR whose last read found an
// open bot thread, or one whose threads no read covers at its head (a head the last pass did not see,
// or a read that failed), the lead would merge with the bot's point open, and a row goes red. A head a
// read found clear keeps the exit as it was.
func TestUnmergedWaitsOnOpenThreads(t *testing.T) {
	merge := "swarm.sh merge --head h1 " + prsURL("1")
	read := threadsExitUnread + prsURL("1") + threadsExitAfter + ", then " + merge + " once " + threadsNoneOpen
	for _, c := range []struct {
		name, threads, want string
		findings            bool
	}{
		{"a head read clear", prsURL("1") + " h1 none\n", merge, false},
		{"an open thread on the head", prsURL("1") + " h1 open open review-bot thread: a.go:12: x\n",
			threadsExitOpen + "open review-bot thread: a.go:12: x), then " + merge + " once " + threadsNoneOpen, false},
		{"an older head read clear", prsURL("1") + " h0 none\n", read, false},
		{"a read that failed", prsURL("1") + " - unread HTTP 502\n", read, false},
		{"no threads file line", prsURL("2") + " h2 none\n", read, false},
		{"findings and an open thread", prsURL("1") + " h1 open open review-bot thread: a.go:12: x\n",
			"triage .swarm/reviews/s1.md, " + threadsExitOpen + "open review-bot thread: a.go:12: x), then " + merge +
				" once every finding is declined and " + threadsNoneOpen, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			pc := prsCases[2] // a due PR whose review passed
			if c.findings {
				pc = prsCases[3] // a findings file listing findings
			}
			rec := prsLoad(t)
			b := pc.build(t, t.TempDir(), rec.Now)
			threads := filepath.Join(b.project, "threads")
			prsWrite(t, threads, c.threads)
			lines := PRLines(PRLinesInput{Store: store.Files{}, Runner: prsRunner{c: pc, calls: &[]string{}, bound: new([]time.Duration)},
				Project: b.project, PRs: b.prs, Seen: b.seen, Stories: prsTestStories(pc.prsStoriesText()), Kinds: pc.prsKindsOf(),
				QueueMinutes: 20, Now: rec.Now, Threads: threads,
				ReviewPass:  func(string, string) bool { return true },
				ReviewItems: func() string { return "" }})
			if want := []string{"unmerged: s1 " + prsURL("1") + ", exit: " + c.want}; !slices.Equal(lines, want) {
				t.Errorf("PRLines:\n got %q\nwant %q", lines, want)
			}
		})
	}
}

// The unmerged: lines read the file PRThreads writes. If it read a PR twice, wrote a failed read as
// none, or kept a line from the last pass for a PR it no longer reads, an unmerged: line would say to
// merge a PR whose threads no read covers, and this goes red.
func TestPRThreadsWritesEachCandidatesRead(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pr-threads")
	if err := os.WriteFile(file, []byte(reviewTestURL+"3 "+reviewTestThreadsHead+" none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var reads []string
	d := PRThreadsDeps{Store: store.Files{}, Read: threadsTestReader(&reads, reviewTestURL+"9"), File: file,
		Candidates: []string{reviewTestURL + "1", reviewTestURL + "9", reviewTestURL + "1", reviewTestURL + "4"}}
	if err := PRThreads(d); err != nil {
		t.Fatal(err)
	}
	if want := []string{reviewTestURL + "1", reviewTestURL + "9", reviewTestURL + "4"}; !slices.Equal(reads, want) {
		t.Errorf("read %q; want %q", reads, want)
	}
	want := reviewTestURL + "1 " + reviewTestThreadsHead + " open open review-bot thread: a.go:12: The loop never ends.\n" +
		reviewTestURL + "9 - unread gh api graphql failed (exit 1): HTTP 502\n" +
		reviewTestURL + "4 " + reviewTestThreadsHead + " none\n"
	if got := headsTestFile(t, file); got != want {
		t.Errorf("pr-threads:\n got %q\nwant %q", got, want)
	}
}

// threadsTestReset is when the spent budget of the tests resets, ten minutes after reviewTestDeps' clock.
const threadsTestReset = headsTestPinEpoch + 600

// threadsTestLimited is read, with each URL in limited refused for a spent GraphQL budget.
func threadsTestLimited(read ThreadsRead, limited ...string) ThreadsRead {
	return func(url string) (review.Threads, error) {
		if slices.Contains(limited, url) {
			return review.Threads{}, review.ThreadsLimited{Reset: threadsTestReset, Why: "gh: API rate limit already exceeded"}
		}
		return read(url)
	}
}

// An item's seen merge: line, held or not, stays word for word while GitHub refuses the read of its PRs'
// threads, in the pass or just before the line prints. If it went or changed, it would wake the lead once
// the budget is back, and a row goes red. So it does if an item whose line the lead has not seen printed
// one, for an open thread on its other PR too, or if its epic's row took over the PR it did not report.
func TestALimitedReadKeepsTheSeenMergeLine(t *testing.T) {
	headsTestNoSettings(t)
	u1, u15 := reviewTestURL+"1", reviewTestURL+"15"
	protected := "merge: s1 " + u1 + " (held: changes bin/x.sh; exit: the user merges it)"
	for _, c := range []struct {
		name, items, holds, seen string
		want                     []string
	}{
		{"an unseen item", "r,s1," + u1 + ",0", "", "", nil},
		{"a seen plain line", "r,s1," + u1 + ",0", "", "merge: s1 " + u1, []string{"merge: s1 " + u1}},
		{"a seen line held for a thread", "r,s1," + u1 + ",0", "", threadsTestHeld, []string{threadsTestHeld}},
		{"a seen line held for a path", "r,s1," + u1 + ",0", u1 + " bin/x.sh", protected, []string{protected}},
		{"another item's seen line", "r,s1," + u1 + ",0", "", "merge: s1 " + u1 + " " + u15, nil},
		{"one PR with an open thread and one limited", "r,s1," + u1 + " " + u15 + ",0", "", "", nil},
		{"one PR limited and one with an open thread", "r,s1," + u15 + " " + u1 + ",0", "", "", nil},
		// The epic's row lists the story's PR too: it is the story's to report, limited as it is.
		{"a costs: money PR its epic lists too", "r,s7," + u15 + ",1|r,e1," + u15 + " " + u1 + ",1", "",
			"merge: e1 " + u1, []string{"merge: e1 " + u1}},
		{"an epic's other PR, read clear", "r,s7," + u15 + ",1|r,e1," + u15 + " " + u1 + ",1", "", "", []string{"merge: e1 " + u1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			var said strings.Builder
			d := reviewTestDeps(t, dir, reviewTestAnswers(t), &strings.Builder{}, reviewHuman, c.items, "")
			d.Holds = func() (string, error) { return c.holds, nil }
			d.Say = ThreadsSay{Store: store.Files{}, File: filepath.Join(dir, "threads-said"), Now: d.Heads.Now, Stderr: &said}
			if c.seen != "" {
				prsWrite(t, d.Seen, c.seen+"\n")
			}
			limited := u15
			if !strings.Contains(c.items, u15) {
				limited = u1
			}
			read := func(string) (review.Threads, error) { return review.Threads{Head: reviewTestThreadsHead}, nil }
			lines := func(when string) {
				t.Helper()
				got, err := ReviewLines(d, c.holds)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, c.want) {
					t.Errorf("%s:\n got %q\nwant %q", when, got, c.want)
				}
			}
			d.Threads = threadsTestLimited(read, limited)
			if strings.Contains(c.name, "open thread") {
				d.Threads = threadsTestLimited(threadsTestReader(new([]string)), limited)
			}
			if err := Heads(d, nil); err != nil {
				t.Fatal(err)
			}
			lines("refused in the pass")
			if c.seen == "merge: s1 "+u1 || c.holds != "" {
				return // a green verdict with its own line seen reads nothing again
			}
			// The budget is spent after a pass that read every thread clear.
			d.Threads = read
			if err := Heads(d, nil); err != nil {
				t.Fatal(err)
			}
			d.Threads = threadsTestLimited(read, limited)
			lines("refused just before the line")
			if got := said.String(); !strings.HasPrefix(got, "not checked: 1 PRs' review threads, until") || strings.Count(got, "\n") != 1 {
				t.Errorf("stderr %q; want one not checked: line", got)
			}
		})
	}
}

// The unmerged: line of a PR whose threads GitHub refused to read names a merge nobody can check yet. If a
// limited read printed a new one, or dropped or changed the one the lead has seen, the lead would wake now
// or after the reset, and this goes red.
func TestALimitedReadKeepsTheSeenUnmergedLine(t *testing.T) {
	seen := "unmerged: s1 " + prsURL("1") + ", exit: swarm.sh merge --head h1 " + prsURL("1")
	for _, c := range []struct {
		seen string
		want []string
	}{{"", nil}, {seen + "\n", []string{seen}}} {
		pc := prsCases[2] // a due PR whose review passed
		rec := prsLoad(t)
		b := pc.build(t, t.TempDir(), rec.Now)
		threads := filepath.Join(b.project, "threads")
		prsWrite(t, threads, prsURL("1")+" - limited 1700000600\n")
		prsWrite(t, b.seen, c.seen)
		lines := PRLines(PRLinesInput{Store: store.Files{}, Runner: prsRunner{c: pc, calls: &[]string{}, bound: new([]time.Duration)},
			Project: b.project, PRs: b.prs, Seen: b.seen, Stories: prsTestStories(pc.prsStoriesText()), Kinds: pc.prsKindsOf(),
			QueueMinutes: 20, Now: rec.Now, Threads: threads,
			ReviewPass:  func(string, string) bool { return true },
			ReviewItems: func() string { return "" }})
		if !slices.Equal(lines, c.want) {
			t.Errorf("seen %q: PRLines = %q; want %q", c.seen, lines, c.want)
		}
	}
}

// One not checked: line for each reset counts the PRs of both of the pass's reads, a PR in both once. If a
// second pass said the same reset again, a later reset went unsaid, or a PR of an older pass, whose reset has
// gone by, were counted, this goes red.
func TestThreadsSayOnceForEachReset(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(headsTestPinEpoch, 0)
	var said strings.Builder
	d := PRThreadsDeps{Store: store.Files{}, File: filepath.Join(dir, "pr-threads"), ItemsFile: filepath.Join(dir, "threads"),
		Candidates: []string{reviewTestURL + "1", reviewTestURL + "4"},
		Say:        ThreadsSay{Store: store.Files{}, File: filepath.Join(dir, "threads-said"), Now: func() time.Time { return now }, Stderr: &said}}
	at := func(reset int64) {
		t.Helper()
		d.Read = func(string) (review.Threads, error) { return review.Threads{}, review.ThreadsLimited{Reset: reset} }
		if err := PRThreads(d); err != nil {
			t.Fatal(err)
		}
	}
	first := strconv.Itoa(threadsTestReset)
	prsWrite(t, d.ItemsFile, reviewTestURL+"1 - limited "+first+"\n"+reviewTestURL+"9 - limited "+first+"\n"+
		reviewTestURL+"10 "+reviewTestThreadsHead+" none\n")
	at(threadsTestReset)
	at(threadsTestReset)
	now = time.Unix(threadsTestReset, 0)
	at(threadsTestReset + 3000)
	line := func(n int, reset int64) string {
		return "not checked: " + strconv.Itoa(n) + " PRs' review threads, until GitHub's GraphQL budget resets at " +
			time.Unix(reset, 0).UTC().Format(time.RFC3339) + "\n"
	}
	if want := line(3, threadsTestReset) + line(2, threadsTestReset+3000); said.String() != want {
		t.Errorf("stderr:\n got %q\nwant %q", said.String(), want)
	}
}

// PRThreads reads the threads of each PR an unmerged: line may name, and of no other. If it read a red,
// conflicting or kept story's PR, or one with no findings file, it would spend reads for nothing; if it
// skipped a due one, its unmerged: line would never say to merge. Either way this goes red.
func TestThreadCandidatesAreTheUnmergedLinesPRs(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	for _, s := range []string{"s1", "s2", "s3", "s4"} {
		prsWrite(t, filepath.Join(proj, ".swarm", "reviews", s+".md"), "head: h\n")
	}
	stories := []PRStory{prsReady("s1"), prsReady("s2"), prsReady("s3"), {Slug: "s4", Status: "ready", Kind: "code", Kept: "yes"}, prsReady("s5")}
	prs := prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 1) + prsPR("s2", "2", "h2", "MERGEABLE", "not", 1) +
		prsPR("s3", "3", "h3", "CONFLICTING", "green", 1) + prsPR("s4", "4", "h4", "MERGEABLE", "green", 1) +
		prsPR("s5", "5", "h5", "MERGEABLE", "green", 1)
	got := ThreadCandidates(store.Files{}, proj, stories, prsExpand(prs, 0), prsKinds)
	if want := []string{prsURL("1")}; !slices.Equal(got, want) {
		t.Errorf("ThreadCandidates = %q; want %q", got, want)
	}
}

// TestPRThreadsOverlap runs two PRThreads on one store, the second writing pr-threads while the
// first's temp file for it is still there, and ending first. Both must return nil, and pr-threads must
// hold one run's whole output, with no temp file left beside it. If PRThreads wrote through a temp file
// of a fixed name (pr-threads.tmp), the second renames the first's away and the first fails at its
// Rename, and this goes red.
func TestPRThreadsOverlap(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pr-threads")
	var reads []string
	candidates := []string{reviewTestURL + "1", reviewTestURL + "4"}
	first := PRThreadsDeps{Read: threadsTestReader(&reads), File: file, Candidates: candidates}
	second := first
	var secondErr error
	ran := false
	st := reviewTestOverlapStore{target: file, ran: &ran, other: func() { secondErr = PRThreads(second) }}
	first.Store, second.Store = st, st
	if err := PRThreads(first); err != nil {
		t.Errorf("the first PRThreads: %v", err)
	}
	if !ran || secondErr != nil {
		t.Errorf("the second PRThreads: ran %v, error %v", ran, secondErr)
	}
	want := reviewTestURL + "1 " + reviewTestThreadsHead + " open open review-bot thread: a.go:12: The loop never ends.\n" +
		reviewTestURL + "4 " + reviewTestThreadsHead + " none\n"
	if got := headsTestFile(t, file); got != want {
		t.Errorf("pr-threads:\n got %q\nwant %q", got, want)
	}
	if got := reviewTestNames(t, dir); got != "pr-threads" {
		t.Errorf("the folder holds %q, want pr-threads alone", got)
	}
}

// threadsTestLater is #2140's path for PR 15 (item s7): the review passed and the heads pass read no
// thread, then a bot opened one, or the read began failing, before the queue printed s7's merge: line.
// after is the reader the queue reads through.
func threadsTestLater(t *testing.T, after ThreadsRead) []string {
	t.Helper()
	headsTestNoSettings(t)
	var reads []string
	d := threadsTestDeps(t, t.TempDir(), &reads, "")
	if err := Heads(d, nil); err != nil {
		t.Fatal(err)
	}
	if got := headsTestFile(t, d.Verdicts); !strings.Contains(got, "green merge: s7 "+reviewTestURL+"15\n") {
		t.Fatalf("verdicts %q: want s7 green, as the pass read no thread on PR 15", got)
	}
	d.Threads = after
	lines, err := ReviewLines(d, "")
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

// The merge: line is the last thing the owner reads before merging. If the queue printed a green line
// off the heads pass's verdict alone, a bot thread opened since that pass would be left open on a PR
// the owner is told to merge (#2140), and this goes red with the plain line.
func TestAMergeLineReadsTheThreadsAgainBeforeItPrints(t *testing.T) {
	bot := review.Thread{ID: "T2", Path: "infra/ecr.tf", Line: 3, Opener: "coderabbitai", Said: "Show nothing pulls these repos."}
	lines := threadsTestLater(t, func(url string) (review.Threads, error) {
		return review.Threads{Head: reviewTestThreadsHead, Open: []review.Thread{bot}}, nil
	})
	want := "merge: s7 " + reviewTestURL + "15 (held: open review-bot thread: infra/ecr.tf:3: Show nothing pulls these repos.; exit: " +
		threadsExitMerge + ")"
	if !slices.Contains(lines, want) {
		t.Errorf("queue lines %q lack %q", lines, want)
	}
}

// A read that fails at print time is no answer. If the queue took it as none and printed the plain
// merge: line, the owner could merge with an open bot thread no read has ruled out, and this goes red;
// so it does if the held line stopped naming the failed read.
func TestAMergeLineIsHeldWhenItsThreadsReadFails(t *testing.T) {
	lines := threadsTestLater(t, func(url string) (review.Threads, error) {
		return review.Threads{}, errors.New("gh api graphql failed (exit 1):\nHTTP 502")
	})
	u := reviewTestURL + "15"
	want := "merge: s7 " + u + " (held: " + threadsUnreadWhy + u + ": gh api graphql failed (exit 1): HTTP 502; exit: " +
		threadsExitUnread + u + threadsExitAfter + ")"
	if !slices.Contains(lines, want) {
		t.Errorf("queue lines %q lack %q", lines, want)
	}
	// Its verdict is green, so the held line says why already: an unread: line too would wake the lead twice.
	for _, l := range lines {
		if strings.HasPrefix(l, reviewUnreadLine) {
			t.Errorf("queue lines %q hold an unread: line beside the held one", lines)
		}
	}
}
