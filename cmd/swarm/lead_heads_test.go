package main

// These tests run the heads pass's entries on a small project: gh is a stub first on PATH, and the
// plugin root is a stub whose swarm.sh answers the bridge's reads (_lead-reads, _next-reads rows) from
// files the test writes, and logs each call. So each checks what the wiring hands the rules and the
// bridge, and what it writes, beside internal/prqueue's own tests of the rules.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	leadHeadsTestHead = "1111111111111111111111111111111111111111"
	leadHeadsTestURL  = "https://github.com/o/r/pull/7"
	leadHeadsTestURL8 = "https://github.com/o/r/pull/8"
	leadHeadsTestURL9 = "https://github.com/o/r/pull/9"
)

// leadHeadsTestWorld is one test's project, its stubs and their logs, and the store the entries run on:
// store.Files when st is nil.
type leadHeadsTestWorld struct {
	t                                 *testing.T
	project, home, fx, ghLog, bashLog string
	st                                iface.Store
}

// leadHeadsTestNoTemp is a store whose every temp file fails to be made, so no write of the lead's
// files lands.
type leadHeadsTestNoTemp struct{ store.Files }

// CreateTemp fails, as a full disk would.
func (leadHeadsTestNoTemp) CreateTemp(string, []byte) (string, error) {
	return "", errors.New("no space left on device")
}

// leadHeadsTestGh is the gh stub: `pr view` prints fx/head, as gh's --jq filter would join the head,
// the state, the base and the file count, `api graphql` (the PR's review threads) prints fx/threads
// (failing while fx/threads.fail is there), and every other call fails. Each call is logged, a graphql
// call by its first two words.
const leadHeadsTestGh = `#!/bin/sh
case "$1 $2" in
  "api graphql") echo "$1 $2" >> "$FX/gh.log"; [ ! -e "$FX/threads.fail" ] || { echo "HTTP 502" >&2; exit 1; }; cat "$FX/threads" ;;
  "pr view") echo "$*" >> "$FX/gh.log"; cat "$FX/head" ;;
  *) echo "$*" >> "$FX/gh.log"; exit 1 ;;
esac
`

// leadHeadsTestThreads is a page of the PR's review threads at leadHeadsTestHead holding node, or none.
func leadHeadsTestThreads(node string) string {
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + leadHeadsTestHead +
		`","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[` + node + `]}}}}}`
}

// leadHeadsTestSwarm is the stub plugin root's swarm.sh: the holds read prints fx/holds (failing while
// fx/holds.fail is there), the dropped-lines check answers 0 for a dropped-lines what (failing while
// fx/dropped.fail is there), and the rows
// read gives each file's rows from fx/rows/<file's name>. Each call is logged, one line.
const leadHeadsTestSwarm = `#!/bin/bash
echo "$*" >> "$FX/bash.log"
case "$1 $2" in
  "_lead-reads holds") [ ! -e "$FX/holds.fail" ] || exit 1; cat "$FX/holds" 2>/dev/null ;;
  "_lead-reads dropped-what") [ ! -e "$FX/dropped.fail" ] || exit 1; shift 2
    for a in "$@"; do case "$a" in "dropped base lines: "*) printf 'dropped-what\t0\n' ;; *) printf 'dropped-what\t1\n' ;; esac; done ;;
  "_next-reads rows") shift 2; [ "$1" != --holds ] || shift 2
    for f in "$@"; do printf 'item\t%s\n' "$f"; cat "$FX/rows/${f##*/}" 2>/dev/null; done ;;
  *) echo "stub swarm.sh: no answer for $*" >&2; exit 1 ;;
esac
`

// leadHeadsTestNew makes the world: an empty board, the lead folder, and both stubs, gh first on PATH.
// Every SWARM_ variable is emptied, so no setting of the shell that runs go test reaches ci_gate.
func leadHeadsTestNew(t *testing.T) *leadHeadsTestWorld {
	t.Helper()
	root := t.TempDir()
	w := &leadHeadsTestWorld{t: t, project: filepath.Join(root, "proj"), home: filepath.Join(root, "home"), fx: filepath.Join(root, "fx")}
	w.ghLog, w.bashLog = filepath.Join(w.fx, "gh.log"), filepath.Join(w.fx, "bash.log")
	for _, d := range []string{w.project + "/docs/stories", w.project + "/.swarm/lead", w.home + "/bin", w.fx + "/rows", root + "/bin"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.write(root+"/bin/gh", leadHeadsTestGh)
	w.write(w.home+"/bin/swarm.sh", leadHeadsTestSwarm)
	if err := os.Chmod(root+"/bin/gh", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "SWARM_") {
			t.Setenv(k, "")
		}
	}
	t.Setenv("FX", w.fx)
	t.Setenv("PATH", root+"/bin:"+os.Getenv("PATH"))
	t.Setenv(nextEnvHerdr, "")
	t.Setenv(envReportEnd, "")
	w.write(w.fx+"/head", leadHeadsTestHead+" OPEN main 1\n")
	w.write(w.fx+"/threads", leadHeadsTestThreads(""))
	return w
}

// write makes path hold text.
func (w *leadHeadsTestWorld) write(path, text string) {
	w.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// read is path's text, "<none>" when it is not there.
func (w *leadHeadsTestWorld) read(path string) string {
	w.t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "<none>"
	}
	if err != nil {
		w.t.Fatal(err)
	}
	return string(b)
}

// review puts a story in review with prs, and the rows waiting_on_user's rows read gives for it.
func (w *leadHeadsTestWorld) review(slug, prs string, rows ...string) {
	w.write(w.project+"/docs/stories/"+slug+".md", "---\nkind: code\nstatus: review\nprs: "+prs+"\n---\n\n# "+slug+"\n")
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("row\t" + r + "\n")
	}
	w.write(w.fx+"/rows/"+slug+".md", b.String())
}

// lead is the lead folder's file name.
func (w *leadHeadsTestWorld) lead(name string) string { return w.project + "/.swarm/lead/" + name }

// run runs the entry with args and stdin through the binary's table, with the frame binary_run hands
// over, and gives its exit code, stdout and stderr.
func (w *leadHeadsTestWorld) run(stdin string, args ...string) (int, string, string) {
	w.t.Helper()
	var out, errs bytes.Buffer
	var st iface.Store = store.Files{}
	if w.st != nil {
		st = w.st
	}
	c := &call{stdin: strings.NewReader(stdin), stdout: &out, stderr: &errs, store: st,
		frame: frame{home: w.home, project: w.project, board: w.project + "/docs", agentKinds: "code docs chore",
			eventsLog: w.project + "/.swarm/events.tsv", settings: []setting{{key: "merge", value: "human"}, {key: reviewThreadsBotsKey, value: "machine"}}}}
	return run(entries, args, c), out.String(), errs.String()
}

// If the stdin split took a last line with no newline, which bash's read loop leaves out, or dropped an
// empty line in the middle, a held URL or slug would differ from bash's: this goes red.
func TestLeadHeadsLinesOf(t *testing.T) {
	for in, want := range map[string][]string{"": {}, "a\n": {"a"}, "a\nb": {"a"}, "a\n\nb\n": {"a", "", "b"}} {
		if got := leadHeadsLinesOf(in); !slices.Equal(got, want) {
			t.Errorf("leadHeadsLinesOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// If a wait that is no finite number, or a negative one, became a long or a negative wait, where bash's
// within takes it for a second, a hung gh could stall the poll: this goes red.
func TestLeadHeadsWaitFor(t *testing.T) {
	for in, want := range map[string]time.Duration{"30": 30 * time.Second, "0.5": 500 * time.Millisecond,
		"abc": 0, "-3": 0, "inf": 0, "NaN": 0, "": 0} {
		if got := leadHeadsWaitFor(in); got != want {
			t.Errorf("leadHeadsWaitFor(%q) = %v, want %v", in, got, want)
		}
	}
}

// If _heads-green lost --fresh (keep_build's LEAD_FRESH), a cached head would count green without a
// fresh read of its CI; if it ran with no --wait, or took a bad URL for none, keep_build's note would
// be wrong. Each goes red here: the cached head is green with no ci_gate read, the fresh one reads CI
// (which the stub fails, so it is unread), and the usage errors exit 2.
func TestLeadHeadsGreenEntry(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	if code, _, errs := w.run("", "_heads-green", "--wait", "5", leadHeadsTestURL); code != 0 {
		t.Fatalf("cached head: exit %d, stderr %q", code, errs)
	}
	if got := w.read(w.lead("green.new")); got != leadHeadsTestURL+" "+leadHeadsTestHead+"\n" {
		t.Errorf("green.new = %q", got)
	}
	if got := w.read(w.ghLog); strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, "pr view 7 --repo o/r ") {
		t.Errorf("a cached head made gh calls %q, want one pr view", got)
	}
	if code, _, _ := w.run("", "_heads-green", "--fresh", "--wait", "5", leadHeadsTestURL); code != 2 {
		t.Errorf("--fresh on a head whose CI read fails: exit %d, want 2 (unread)", code)
	}
	if got := w.read(w.ghLog); !strings.Contains(got, "/check-runs") {
		t.Errorf("--fresh read no check runs: gh calls %q", got)
	}
	for _, c := range []struct {
		args []string
		want int
	}{
		{[]string{"_heads-green", "--wait", "5"}, 1},
		{[]string{"_heads-green", "--wait", "5", "https://example.com/x"}, 1},
		{[]string{"_heads-green", leadHeadsTestURL}, exitUsage},
		{[]string{"_heads-green", "--wait"}, exitUsage},
		{[]string{"_lead-heads", "--fresh", "--wait", "5"}, exitUsage},
		{[]string{"_lead-heads", "--wait", "5", leadHeadsTestURL}, exitUsage},
	} {
		if code, _, _ := w.run("", c.args...); code != c.want {
			t.Errorf("%q: exit %d, want %d", c.args, code, c.want)
		}
	}
}

// If the heads pass read the holds before it wrote the held file, read waiting_on_user's rows without
// the holds it read (so the rows read its own), or lost the held URLs on stdin, its verdicts would not
// be bash's: this goes red. The seen file holds the line, so a cached green head needs no fresh read.
// green.new holds a head _heads-green found green: if the pass folded that file into the green file, or
// removed it, as the pass did when it kept its own heads there, or left a temp file of its own in the
// lead folder, this goes red too.
func TestLeadHeadsPassEntry(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL, "  awaiting your merge: s "+leadHeadsTestURL)
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	keepBuild := leadHeadsTestURL9 + " " + leadHeadsTestHead + "\n"
	w.write(w.lead("green.new"), keepBuild)
	w.write(w.lead("seen"), "merge: s "+leadHeadsTestURL+"\n")
	w.write(w.fx+"/holds", "hold\t"+leadHeadsTestURL8+" hooks/a.sh\n")
	code, out, errs := w.run(leadHeadsTestURL8+"\n"+leadHeadsTestURL9, "_lead-heads", "--wait", "5")
	if code != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if got := w.read(w.lead("heads")); got != "green merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q", got)
	}
	if got := w.read(w.lead("green")); got != leadHeadsTestURL+" "+leadHeadsTestHead+"\n" {
		t.Errorf("green = %q", got)
	}
	held := w.read(w.lead("held"))
	if f := strings.Fields(held); len(f) != 3 || f[0] != leadHeadsTestURL8 || f[1] != leadHeadsTestHead {
		t.Errorf("held = %q, want PR 8 alone at its head (PR 9 has no line with a newline)", held)
	}
	if got := w.read(w.lead("green.new")); got != keepBuild {
		t.Errorf("green.new = %q, want _heads-green's %q as it was", got, keepBuild)
	}
	entries, err := os.ReadDir(w.project + "/.swarm/lead")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got, want := strings.Join(names, " "), "green green.new heads held seen threads"; got != want {
		t.Errorf("the lead folder holds %q, want %q", got, want)
	}
	bash := w.read(w.bashLog)
	if want := "_lead-reads holds\n_next-reads rows --holds " + leadHeadsTestURL8 + " hooks/a.sh " + w.project + "/docs/stories/s.md\n"; bash != want {
		t.Errorf("bash reads %q, want %q", bash, want)
	}
}

// If the heads pass stopped reading a green item's review threads through gh, or stopped counting a
// login bot_logins names as a bot's, the merge: line of a PR with that bot's thread open would wake the
// lead as ready to merge: its verdict would be green and the threads file would not name the thread,
// and this goes red.
func TestLeadHeadsPassHoldsAnOpenBotThread(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL, "  awaiting your merge: s "+leadHeadsTestURL)
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	w.write(w.lead("seen"), "merge: s "+leadHeadsTestURL+"\n")
	w.write(w.fx+"/holds", "")
	w.write(w.fx+"/threads", leadHeadsTestThreads(`{"id":"T1","isResolved":false,"path":"a.go","line":4,`+
		`"comments":{"nodes":[{"body":"Leaks a pid.","author":{"__typename":"User","login":"machine"}}]}}`))
	if code, out, errs := w.run("", "_lead-heads", "--wait", "5"); code != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if got := w.read(w.lead("heads")); got != "threads merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q", got)
	}
	if got, want := w.read(w.lead("threads")), leadHeadsTestURL+" "+leadHeadsTestHead+" open open review-bot thread: a.go:4: Leaks a pid.\n"; got != want {
		t.Errorf("threads = %q, want %q", got, want)
	}
	if got := w.read(w.ghLog); !strings.Contains(got, "api graphql\n") {
		t.Errorf("gh calls %q read no threads", got)
	}
}

// If _lead-pr-threads stopped reading the threads of a reviewed, green, mergeable story PR in LEAD_PRS,
// or wrote them anywhere but the file _pr-lines reads, that PR's unmerged: line would never say to
// merge it, or never hold for its open thread, and this goes red.
func TestLeadPRThreadsEntry(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.write(w.project+"/docs/stories/s.md", "---\nkind: code\nstatus: ready\n---\n\n# s\n")
	if err := os.MkdirAll(w.project+"/.swarm/reviews", 0o755); err != nil {
		t.Fatal(err)
	}
	w.write(w.project+"/.swarm/reviews/s.md", "head: "+leadHeadsTestHead+"\n")
	w.write(w.lead("prs"), "= . o/r\n+ o/r s "+leadHeadsTestURL+" "+leadHeadsTestHead+" MERGEABLE green 1700000000\n")
	w.write(w.fx+"/rows/s.md", "")
	if code, out, errs := w.run("", "_lead-pr-threads", "--wait", "5"); code != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if got, want := w.read(w.lead("pr-threads")), leadHeadsTestURL+" "+leadHeadsTestHead+" none\n"; got != want {
		t.Errorf("pr-threads = %q, want %q", got, want)
	}
	if code, _, _ := w.run("", "_lead-pr-threads"); code != exitUsage {
		t.Errorf("no --wait: exit %d, want %d", code, exitUsage)
	}
}

// If a heads pass whose holds read failed wrote its verdicts or green file anyway, the lead's queue
// would lose the merge: lines the last good pass found: this goes red.
func TestLeadHeadsPassFails(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL, "  awaiting your merge: s "+leadHeadsTestURL)
	w.write(w.lead("heads"), "green merge: s "+leadHeadsTestURL+"\n")
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	w.write(w.fx+"/holds.fail", "")
	code, _, errs := w.run(leadHeadsTestURL8+"\n", "_lead-heads", "--wait", "5")
	if code != leadHeadsFailed || !strings.Contains(errs, "_lead-heads: the heads pass wrote no verdict") {
		t.Errorf("exit %d, stderr %q; want %d and why", code, errs, leadHeadsFailed)
	}
	if got := w.read(w.lead("heads")); got != "green merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q, want the last good pass's", got)
	}
	if got := w.read(w.lead("green")); got != leadHeadsTestURL+" "+leadHeadsTestHead+"\n" {
		t.Errorf("green = %q, want the last good pass's", got)
	}
}

// If _review-lines kept the here-string's newline on the holds, or asked bash's dropped-lines check
// once per entry, or printed a held row without its why and exits, the queue's lines would differ from
// bash's: this goes red. One plain row and one held row, both green.
func TestLeadHeadsReviewLines(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL, "  awaiting your merge: s "+leadHeadsTestURL)
	w.review("h", leadHeadsTestURL8+" "+leadHeadsTestURL9, "  awaiting your merge (protected path): h "+leadHeadsTestURL8+" "+leadHeadsTestURL9)
	holds := leadHeadsTestURL8 + " hooks/a.sh\n" + leadHeadsTestURL9 + " dropped base lines: 2, first a: x"
	w.write(w.lead("heads"), "green merge: h "+leadHeadsTestURL8+" "+leadHeadsTestURL9+"\ngreen merge: s "+leadHeadsTestURL+"\nred merge: gone "+leadHeadsTestURL+"\n")
	code, out, errs := w.run(holds+"\n", "_review-lines")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	want := "merge: h " + leadHeadsTestURL8 + " " + leadHeadsTestURL9 + " (held: changes hooks/a.sh; dropped base lines: 2, first a: x; exit: the user merges it; " +
		"the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand)\nmerge: s " + leadHeadsTestURL + "\n"
	if out != want {
		t.Errorf("lines %q, want %q", out, want)
	}
	if got := w.read(w.lead("heads")); got != "green merge: h "+leadHeadsTestURL8+" "+leadHeadsTestURL9+"\ngreen merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q, want those of the items still in review", got)
	}
	bash := w.read(w.bashLog)
	if n := strings.Count(bash, "_lead-reads dropped-what"); n != 1 || !strings.Contains(bash, "_next-reads rows --holds "+holds+" ") {
		t.Errorf("bash reads %q: want one dropped-what read and the rows read with the holds as given", bash)
	}
}

// #2140: the last heads pass read no thread on PR 7 and found it green, and a bot opened a thread
// since. If _review-lines printed the merge: line off that verdict, with no read of the threads through
// gh, or took a read that failed as none, the owner would be told to merge a PR whose bot thread is
// open, or that no read has cleared, and this goes red with the plain line.
func TestLeadHeadsReviewLinesReadThreadsAgain(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL, "  awaiting your merge: s "+leadHeadsTestURL)
	w.write(w.lead("heads"), "green merge: s "+leadHeadsTestURL+"\n")
	w.write(w.lead("threads"), leadHeadsTestURL+" "+leadHeadsTestHead+" none\n")
	w.write(w.fx+"/threads", leadHeadsTestThreads(`{"id":"T1","isResolved":false,"path":"infra/ecr.tf","line":3,`+
		`"comments":{"nodes":[{"body":"Show nothing pulls these repos.","author":{"__typename":"Bot","login":"coderabbitai"}}]}}`))
	code, out, errs := w.run("\n", "_review-lines")
	if want := "merge: s " + leadHeadsTestURL + " (held: open review-bot thread: infra/ecr.tf:3: Show nothing pulls these repos.; exit: "; code != 0 || !strings.HasPrefix(out, want) {
		t.Errorf("open thread: exit %d, stdout %q, stderr %q; want 0 and a line starting %q", code, out, errs, want)
	}
	w.write(w.fx+"/threads.fail", "")
	code, out, errs = w.run("\n", "_review-lines")
	if want := "merge: s " + leadHeadsTestURL + " (held: review-bot threads not read for " + leadHeadsTestURL + ": gh api graphql failed (exit 1): HTTP 502; exit: "; code != 0 || !strings.HasPrefix(out, want) {
		t.Errorf("failed read: exit %d, stdout %q, stderr %q; want 0 and a line starting %q", code, out, errs, want)
	}
	if got := w.read(w.lead("heads")); got != "green merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q, want the pass's as it was", got)
	}
}

// If a failed dropped-lines read printed the queue's lines anyway, or a verdicts file it could not
// write again failed the queue, the lead's seen file would lose lines or keep stale ones: this goes red.
// The read failing exits 1 with no line; the write failing, with no line to print, exits 0 and says so.
func TestLeadHeadsReviewLinesFailures(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("h", leadHeadsTestURL8, "  awaiting your merge (protected path): h "+leadHeadsTestURL8)
	w.write(w.lead("heads"), "green merge: h "+leadHeadsTestURL8+"\n")
	w.write(w.fx+"/dropped.fail", "")
	if code, out, errs := w.run(leadHeadsTestURL8+" hooks/a.sh\n", "_review-lines"); code != leadHeadsFailed || out != "" || !strings.Contains(errs, "_review-lines: ") {
		t.Errorf("dropped-lines read failed: exit %d, stdout %q, stderr %q; want %d, no line and why", code, out, errs, leadHeadsFailed)
	}
	w.write(w.lead("heads"), "red merge: h "+leadHeadsTestURL8+"\n")
	if err := os.Remove(w.fx + "/dropped.fail"); err != nil {
		t.Fatal(err)
	}
	w.st = leadHeadsTestNoTemp{}
	if code, out, errs := w.run(leadHeadsTestURL8+" hooks/a.sh\n", "_review-lines"); code != 0 || out != "" || !strings.Contains(errs, "_review-lines: no space left on device") {
		t.Errorf("verdicts write failed: exit %d, stdout %q, stderr %q; want 0, no line and why", code, out, errs)
	}
}

// If _lead-events read the log from somewhere but the project's events.tsv, or wrote the merges or
// offset file elsewhere than bash's .swarm/lead, a merge would force no heads pass and lead_merged
// would not see it; if _lead-merged took a last slug with no newline, which bash's read loop leaves
// out, it would drop a line bash keeps. Each goes red here.
func TestLeadHeadsEventsMerged(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.review("t", leadHeadsTestURL8)
	log := "2026-12-01T00:00:00Z\tmerge\ts\t-\tok\n2026-12-01T00:00:01Z\tmerge\tt\t-\tok\n"
	w.write(w.project+"/.swarm/events.tsv", log)
	if code, out, errs := w.run("", "_lead-events"); code != 0 || out != "" || errs != "" {
		t.Errorf("events with a merge: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if got := w.read(w.lead("merges")); got != "M\t2026-12-01T00:00:00Z\ts\nM\t2026-12-01T00:00:01Z\tt\n" {
		t.Errorf("merges = %q", got)
	}
	if got := w.read(w.lead("events-at")); !strings.HasPrefix(got, strconv.Itoa(len(log))+" ") {
		t.Errorf("events-at = %q", got)
	}
	if code, _, _ := w.run("", "_lead-events"); code != 1 {
		t.Errorf("no new line: exit %d, want 1", code)
	}
	if code, out, _ := w.run("s\nnone\nt", "_lead-merged"); code != 0 || out != "s\n" {
		t.Errorf("merged: exit %d, stdout %q; want s alone", code, out)
	}
	if code, _, _ := w.run("", "_lead-events", "x"); code != exitUsage {
		t.Errorf("an argument: exit %d, want %d", code, exitUsage)
	}
}
