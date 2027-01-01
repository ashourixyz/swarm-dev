package main

// These tests run the heads pass's entries on a small project: gh is a stub first on PATH, and the
// plugin root is a stub whose swarm.sh logs each call and fails. So each checks what the wiring hands
// the rules, that it starts no bash, and what it writes, beside internal/prqueue's own tests of the rules.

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
	"github.com/redscaresu/swarm-dev/internal/ghrate"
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
// (failing while fx/threads.fail is there, and refused for a spent budget while fx/budget is, which then
// answers the budget's ask), a head's check runs are green while fx/ci is there, and every other call fails. Each call is logged, a graphql call by its first
// two words.
const leadHeadsTestGh = `#!/bin/sh
case "$1 $2" in
  "api graphql") echo "$1 $2" >> "$FX/gh.log"
    if [ -e "$FX/budget" ]; then
      case "$*" in *rateLimit*) cat "$FX/budget" ;; esac
      echo "gh: API rate limit already exceeded for user ID 1." >&2; exit 1
    fi
    [ ! -e "$FX/threads.fail" ] || { echo "HTTP 502" >&2; exit 1; }; cat "$FX/threads" ;;
  "pr view") echo "$*" >> "$FX/gh.log"; cat "$FX/head" ;;
  *) echo "$*" >> "$FX/gh.log"; [ -e "$FX/ci" ] || exit 1
    case "$*" in
      */check-runs*) echo '{"total_count":1,"check_runs":[{"name":"t","status":"completed","conclusion":"success","app":{"slug":"github-actions"}}]}' ;;
      */status*) echo '{"total_count":0,"statuses":[]}' ;;
      */merge) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
      *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
    esac ;;
esac
`

// leadHeadsTestThreads is a page of the PR's review threads at leadHeadsTestHead holding node, or none.
func leadHeadsTestThreads(node string) string {
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + leadHeadsTestHead +
		`","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[` + node + `]}}}}}`
}

// leadHeadsTestSwarm is the stub plugin root's swarm.sh, which no entry here starts: it logs each call, one
// line, and fails.
const leadHeadsTestSwarm = `#!/bin/bash
echo "$*" >> "$FX/bash.log"
echo "stub swarm.sh: no answer for $*" >&2; exit 1
`

// leadHeadsTestNew makes the world: an empty board, the lead folder, and both stubs, gh first on PATH.
// Every SWARM_ variable is emptied, so no setting of the shell that runs go test reaches ci_gate.
func leadHeadsTestNew(t *testing.T) *leadHeadsTestWorld {
	t.Helper()
	root := t.TempDir()
	w := &leadHeadsTestWorld{t: t, project: filepath.Join(root, "proj"), home: filepath.Join(root, "home"), fx: filepath.Join(root, "fx")}
	w.ghLog, w.bashLog = filepath.Join(w.fx, "gh.log"), filepath.Join(w.fx, "bash.log")
	for _, d := range []string{w.project + "/docs/stories", w.project + "/.swarm/lead", w.home + "/bin", w.fx, root + "/bin"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	closeTestWrite(t, root+"/bin/gh", leadHeadsTestGh)
	w.write(w.home+"/bin/swarm.sh", leadHeadsTestSwarm)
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

// review puts a story in review with prs, which waiting_on_user's rows read from the board.
func (w *leadHeadsTestWorld) review(slug, prs string) {
	w.write(w.project+"/docs/stories/"+slug+".md", "---\nkind: code\nstatus: review\nprs: "+prs+"\n---\n\n# "+slug+"\n")
}

// hold writes story slug's board-state file with one protected: entry, `<PR URL> <head> <epoch> <what>`.
func (w *leadHeadsTestWorld) hold(slug, entry string) {
	w.t.Helper()
	nextTestWrite(w.t, w.project+"/.swarm/board-state/stories/"+slug, "protected: "+entry+"\n")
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

// If the heads pass read the holds before it wrote the held file, read waiting_on_user's rows through a
// bash start, or lost the held URLs on stdin, its verdicts would not be bash's: this goes red. The seen file holds the line, so a cached green head needs no fresh read.
// green.new holds a head _heads-green found green: if the pass folded that file into the green file, or
// removed it, as the pass did when it kept its own heads there, or left a temp file of its own in the
// lead folder, this goes red too.
func TestLeadHeadsPassEntry(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	keepBuild := leadHeadsTestURL9 + " " + leadHeadsTestHead + "\n"
	w.write(w.lead("green.new"), keepBuild)
	w.write(w.lead("seen"), "merge: s "+leadHeadsTestURL+"\n")
	w.hold("s", leadHeadsTestURL8+" "+leadHeadsTestHead+" 1000 hooks/a.sh")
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
	if bash := w.read(w.bashLog); bash != "<none>" {
		t.Errorf("bash reads %q, want none", bash)
	}
}

// If the heads pass stopped reading a green item's review threads through gh, or stopped counting a
// login bot_logins names as a bot's, the merge: line of a PR with that bot's thread open would wake the
// lead as ready to merge: its verdict would be green and the threads file would not name the thread,
// and this goes red.
func TestLeadHeadsPassHoldsAnOpenBotThread(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	w.write(w.lead("seen"), "merge: s "+leadHeadsTestURL+"\n")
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

// If leadHeadsPRThreads stopped reading the threads of a reviewed, green, mergeable story PR in LEAD_PRS,
// or wrote them anywhere but the file leadLinesPRsFor reads, that PR's unmerged: line would never say to
// merge it, or never hold for its open thread, and this goes red.
func TestLeadPRThreadsEntry(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.write(w.project+"/docs/stories/s.md", "---\nkind: code\nstatus: ready\n---\n\n# s\n")
	if err := os.MkdirAll(w.project+"/.swarm/reviews", 0o755); err != nil {
		t.Fatal(err)
	}
	w.write(w.project+"/.swarm/reviews/s.md", "head: "+leadHeadsTestHead+"\n")
	w.write(w.lead("prs"), "= . o/r\n+ o/r s "+leadHeadsTestURL+" "+leadHeadsTestHead+" MERGEABLE green 1700000000\n")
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

// leadHeadsTestSpent is a project whose GraphQL budget is spent, and has two green, reviewed PRs: s's, in
// review, which gets a merge: line, and r's, which gets an unmerged: one. pass runs a heads pass's reads of
// both PRs and then a poll's lines for them, which it saves as seen, as wait --lead does, and gives the lines
// seen did not hold and what the run said on stderr.
func leadHeadsTestSpent(t *testing.T) (w *leadHeadsTestWorld, pass func() (string, string)) {
	t.Helper()
	w = leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.write(w.project+"/docs/stories/r.md", "---\nkind: code\nstatus: ready\n---\n\n# r\n")
	findings := w.project + "/.swarm/reviews/r.md"
	nextTestWrite(t, findings, "head: "+leadHeadsTestHead+"\n\n## Findings\n\nnone\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(findings, old, old); err != nil {
		t.Fatal(err)
	}
	w.write(w.lead("prs"), "= . o/r\n+ o/r r "+leadHeadsTestURL8+" "+leadHeadsTestHead+" MERGEABLE green 1700000000\n")
	w.write(w.fx+"/ci", "")
	w.write(w.fx+"/budget", `{"data":{"rateLimit":{"remaining":0,"resetAt":"`+time.Now().Add(20*time.Minute).UTC().Format(time.RFC3339)+`"}}}`)
	return w, func() (string, string) {
		t.Helper()
		var out, errs string
		for _, args := range [][]string{{"_lead-heads", "--wait", "5"}, {"_lead-pr-threads", "--wait", "5"}, {"_review-lines"}} {
			code, o, e := w.run("\n", args...)
			if code != 0 {
				t.Fatalf("%q: exit %d, stderr %q", args, code, e)
			}
			out, errs = out+o, errs+e
		}
		c, o, e := leadLinesTestCall(w.project, w.home, "")
		c.frame.settings = append(c.frame.settings, setting{key: mergeKey, value: "human"})
		if code := leadLinesPRsFor(c, nil); code != 0 {
			t.Fatalf("leadLinesPRsFor: exit %d, stderr %q", code, e)
		}
		out += o.String()
		seen, fresh := w.read(w.lead("seen")), ""
		for _, l := range strings.SplitAfter(out, "\n") {
			if !strings.Contains("\n"+seen, "\n"+l) {
				fresh += l
			}
		}
		w.write(w.lead("seen"), out)
		return fresh, errs + e.String()
	}
}

// The lines of leadHeadsTestSpent's two PRs when no bot thread is open.
const (
	leadHeadsTestMerge    = "merge: s " + leadHeadsTestURL + "\n"
	leadHeadsTestUnmerged = "unmerged: r " + leadHeadsTestURL8 + ", exit: swarm.sh merge --head " + leadHeadsTestHead + " " + leadHeadsTestURL8 + "\n"
)

// A spent GraphQL budget is nothing the lead can act on. If a pass whose reads GitHub refused printed a
// merge:, unread: or unmerged: line, or said its not checked: line twice for one reset, the lead would be
// woken for nothing; if it took the refusal as no open thread, the user would be told to merge over a bot's
// open point. This goes red for each, and for a first pass after the reset that does not print what is true.
func TestLeadHeadsSpentBudgetPrintsNoNewLine(t *testing.T) {
	w, pass := leadHeadsTestSpent(t)
	said := ""
	for range 2 {
		lines, errs := pass()
		if lines != "" {
			t.Errorf("GraphQL refused: lines %q, want none", lines)
		}
		said += errs
	}
	mark := strings.TrimSpace(w.read(w.project + "/" + waitGithubFile))
	at, err := strconv.ParseInt(mark, 10, 64)
	if err != nil {
		t.Fatalf("the mark holds %q", mark)
	}
	if want := "not checked: 2 PRs' review threads, until GitHub's GraphQL budget resets at " + ghrate.UTC(at) + "\n"; said != want {
		t.Errorf("two passes said %q, want %q", said, want)
	}
	if err := os.Remove(w.fx + "/budget"); err != nil {
		t.Fatal(err)
	}
	if lines, errs := pass(); lines != leadHeadsTestMerge+leadHeadsTestUnmerged || errs != "" {
		t.Errorf("after the reset: lines %q, stderr %q; want both PRs' lines", lines, errs)
	}
}

// If a refused read dropped or changed the merge: or unmerged: line the lead has seen, the line would come
// back once the budget resets and wake the lead for a PR it knows of, and this goes red.
func TestLeadHeadsSpentBudgetKeepsSeenLines(t *testing.T) {
	w, pass := leadHeadsTestSpent(t)
	w.write(w.lead("seen"), leadHeadsTestMerge+leadHeadsTestUnmerged)
	for _, when := range []string{"refused", "after the reset"} {
		if lines, _ := pass(); lines != "" {
			t.Errorf("%s: lines %q the lead has not seen, want none", when, lines)
		}
		if got := w.read(w.lead("seen")); got != leadHeadsTestMerge+leadHeadsTestUnmerged {
			t.Errorf("%s: seen %q, want both lines as they were", when, got)
		}
		_ = os.Remove(w.fx + "/budget")
	}
}

// A failure that is no rate limit still sends the lead to look at gh: if it were taken for a spent budget,
// a gh that cannot read GitHub at all would wake nobody, and this goes red.
func TestLeadHeadsOtherFailureStillWakes(t *testing.T) {
	w, pass := leadHeadsTestSpent(t)
	if err := os.Remove(w.fx + "/budget"); err != nil {
		t.Fatal(err)
	}
	w.write(w.fx+"/threads.fail", "")
	lines, errs := pass()
	unmerged := "unmerged: r " + leadHeadsTestURL8 + ", exit: read its review-bot threads with swarm.sh _review-threads " + leadHeadsTestURL8 + " "
	if !strings.HasPrefix(lines, "unread: s "+leadHeadsTestURL+" (") || !strings.Contains(lines, "\n"+unmerged) || errs != "" {
		t.Errorf("lines %q, stderr %q; want an unread: line and %q", lines, errs, unmerged)
	}
}

// If a heads pass whose holds read failed wrote its verdicts or green file anyway, the lead's queue
// would lose the merge: lines the last good pass found: this goes red.
func TestLeadHeadsPassFails(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.write(w.lead("heads"), "green merge: s "+leadHeadsTestURL+"\n")
	w.write(w.lead("green"), leadHeadsTestURL+" "+leadHeadsTestHead+"\n")
	w.hold("s", leadHeadsTestURL8+" "+leadHeadsTestHead+" 1000 hooks/a.sh")
	leadReadsTestLock(t, w.project+"/.swarm/board-state/stories/s")
	code, _, errs := w.run(leadHeadsTestURL8+"\n", "_lead-heads", "--wait", "5")
	if code != leadHeadsFailed || !strings.Contains(errs, "_lead-heads: the heads pass wrote no verdict: protected_holds exited 1") {
		t.Errorf("exit %d, stderr %q; want %d and why", code, errs, leadHeadsFailed)
	}
	if got := w.read(w.lead("heads")); got != "green merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q, want the last good pass's", got)
	}
	if got := w.read(w.lead("green")); got != leadHeadsTestURL+" "+leadHeadsTestHead+"\n" {
		t.Errorf("green = %q, want the last good pass's", got)
	}
}

// If _review-lines kept the here-string's newline on the holds, read a dropped-lines entry as another
// hold's, started bash, or printed a held row without its why and exits, the queue's lines would differ from
// bash's: this goes red. One plain row and two held rows, all green.
func TestLeadHeadsReviewLines(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
	w.review("h", leadHeadsTestURL8+" "+leadHeadsTestURL9)
	holds := leadHeadsTestURL8 + " hooks/a.sh\n" + leadHeadsTestURL9 + " dropped base lines: 2, first a: x"
	w.write(w.lead("heads"), "green merge: h "+leadHeadsTestURL8+"\ngreen merge: h "+leadHeadsTestURL9+"\ngreen merge: s "+leadHeadsTestURL+"\nred merge: gone "+leadHeadsTestURL+"\n")
	code, out, errs := w.run(holds+"\n", "_review-lines")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	want := "merge: h " + leadHeadsTestURL8 + " (held: changes hooks/a.sh; exit: the user merges it)\n" +
		"merge: h " + leadHeadsTestURL9 + " (held: dropped base lines: 2, first a: x; exit: the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand)\nmerge: s " + leadHeadsTestURL + "\n"
	if out != want {
		t.Errorf("lines %q, want %q", out, want)
	}
	if got := w.read(w.lead("heads")); got != "green merge: h "+leadHeadsTestURL8+"\ngreen merge: h "+leadHeadsTestURL9+"\ngreen merge: s "+leadHeadsTestURL+"\n" {
		t.Errorf("verdicts = %q, want those of the items still in review", got)
	}
	if bash := w.read(w.bashLog); bash != "<none>" {
		t.Errorf("bash reads %q, want none", bash)
	}
}

// #2140: the last heads pass read no thread on PR 7 and found it green, and a bot opened a thread
// since. If _review-lines printed the merge: line off that verdict, with no read of the threads through
// gh, or took a read that failed as none, the owner would be told to merge a PR whose bot thread is
// open, or that no read has cleared, and this goes red with the plain line.
func TestLeadHeadsReviewLinesReadThreadsAgain(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("s", leadHeadsTestURL)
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

// If a verdicts file it could not write again failed the queue, the lead's seen file would lose lines or
// keep stale ones: this goes red. The write failing, with no line to print, exits 0 and says so.
func TestLeadHeadsReviewLinesFailures(t *testing.T) {
	w := leadHeadsTestNew(t)
	w.review("h", leadHeadsTestURL8)
	w.write(w.lead("heads"), "red merge: h "+leadHeadsTestURL8+"\n")
	w.st = leadHeadsTestNoTemp{}
	if code, out, errs := w.run(leadHeadsTestURL8+" hooks/a.sh\n", "_review-lines"); code != 0 || out != "" || !strings.Contains(errs, "_review-lines: no space left on device") {
		t.Errorf("verdicts write failed: exit %d, stdout %q, stderr %q; want 0, no line and why", code, out, errs)
	}
}

// If leadHeadsEvents read the log from somewhere but the project's events.tsv, or wrote the merges or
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
