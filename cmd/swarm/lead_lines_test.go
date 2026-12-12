package main

// These tests check the wiring of _pr-lines, _story-pr-rows and _main-red-lines: the board read that
// stands in for stories_fm, the one bridge read of review_pass and of ci_data a run makes, and that a
// failed bridge read fails the entry with no line. The rules themselves are internal/prqueue's, whose
// tests replay what bash printed; tests/unmerged_conflict_test.sh and tests/wait_lead_heads_test.sh
// drive the entries through wait --lead.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// leadLinesTestKinds is bin/lib/build.sh's AGENT_KINDS.
const leadLinesTestKinds = "code docs chore"

// leadLinesTestCall is a call of entry args in the project under root, its board at root/docs, with
// queue_minutes 30 and a plugin root at home, and stdin as its stdin.
func leadLinesTestCall(root, home, stdin string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	var out, errs bytes.Buffer
	return &call{
		args: args, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: home, project: root, board: filepath.Join(root, "docs"), agentKinds: leadLinesTestKinds,
			eventsLog: filepath.Join(root, ".swarm", "events.tsv"), settings: []setting{{key: queueMinutesKey, value: "30"}}},
	}, &out, &errs
}

// leadLinesTestHome is a plugin root whose bin/swarm.sh is script, run by bash as the bridge runs it.
func leadLinesTestHome(t *testing.T, script string) string {
	t.Helper()
	home := t.TempDir()
	nextTestWrite(t, filepath.Join(home, "bin", "swarm.sh"), script)
	return home
}

// If the stories were read with fm (a key anywhere in the file) in place of get_fm (the front matter
// alone), without the board-state file over them, with the carriage return stories_fm cut, or with a
// story that cannot be read in place of left out, story_pr_rows' join would count other stories than
// bash's did: this goes red.
func TestLeadLinesStoriesAsStoriesFM(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs", "stories")
	nextTestWrite(t, filepath.Join(docs, "README.md"), "---\nstatus: ready\n---\n")
	nextTestWrite(t, filepath.Join(docs, "a.md"), "---\nstatus: ready\nkind: code\nrepo: 'other'\n---\n\nkept: in the body, not the front matter\n")
	nextTestWrite(t, filepath.Join(docs, "b.md"), "---\nstatus: ready\nkind: code\n---\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "board-state", "stories", "b"), "status: review\nkept: 2026-12-01\n")
	nextTestWrite(t, filepath.Join(docs, "c.md"), "---\nstatus: ready\r\nkind: docs\r\n---\n")
	locked := filepath.Join(docs, "d.md")
	nextTestWrite(t, locked, "---\nstatus: ready\n---\n")
	want := []prqueue.PRStory{
		{Slug: "a", Status: "ready", Kind: "code", Repo: "'other'"},
		{Slug: "b", Status: "review", Kind: "code", Kept: "2026-12-01"},
		{Slug: "c", Status: "ready", Kind: "docs"},
	}
	unreadable := os.Getuid() != 0 // root reads a file with no read permission
	if unreadable {
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	} else {
		want = append(want, prqueue.PRStory{Slug: "d", Status: "ready"})
	}
	c, _, errs := leadLinesTestCall(root, "", "")
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		t.Fatal(err)
	}
	got := leadLinesStories(w)
	w.flush()
	if !slices.Equal(got, want) {
		t.Errorf("leadLinesStories() = %+v; want %+v", got, want)
	}
	if unreadable && !strings.Contains(errs.String(), "d.md") {
		t.Errorf("stderr %q names no unreadable d.md", errs.String())
	}
}

// leadLinesTestRunner is a runner that gives each run's answer in turn, recording each run's args.
type leadLinesTestRunner struct {
	answers []string // each run's stdout; a run past the last fails
	runs    [][]string
}

func (r *leadLinesTestRunner) run(stdin io.Reader, stdout io.Writer, args ...string) int {
	r.runs = append(r.runs, args)
	if len(r.runs) > len(r.answers) {
		return 1
	}
	_, _ = io.WriteString(stdout, r.answers[len(r.runs)-1])
	return 0
}

// If PRLines' review_pass questions each started a bash, a poll with many due PRs would start one bash
// a PR; if a failed read were taken for an answer, a PR would get or lose its unmerged: line on a read
// that said nothing: this goes red. The first question reads every pair at once, a pair the first read
// did not have is asked alone, and a failed read answers no pass, keeps its error and asks no more.
func TestLeadLinesPassesReadOnce(t *testing.T) {
	r := &leadLinesTestRunner{answers: []string{
		"review-pass\ta\tha\t0\nreview-pass\tb\thb\t1\n",
		"review-pass\tc\thc\t0\n",
	}}
	p := &leadLinesPasses{run: r.run, pairs: func() []leadReadsPair { return []leadReadsPair{{"a", "ha"}, {"b", "hb"}} }}
	if !p.pass("a", "ha") || p.pass("b", "hb") || !p.pass("a", "ha") {
		t.Errorf("passes for a and b = %v, %v; want true, false", p.got[leadReadsPair{"a", "ha"}], p.got[leadReadsPair{"b", "hb"}])
	}
	if len(r.runs) != 1 || !slices.Equal(r.runs[0], []string{leadReadsReviewPassKind, "a", "ha", "b", "hb"}) {
		t.Errorf("runs %q; want one, asking for both pairs", r.runs)
	}
	if !p.pass("c", "hc") || len(r.runs) != 2 || !slices.Equal(r.runs[1], []string{leadReadsReviewPassKind, "c", "hc"}) {
		t.Errorf("a pair the first read did not have: runs %q; want a second asking for it alone", r.runs)
	}
	if p.pass("d", "hd") || p.err == nil {
		t.Errorf("a failed read gave a pass, or kept no error (%v)", p.err)
	}
	p.pass("e", "he")
	if len(r.runs) != 3 {
		t.Errorf("after a failed read the passes ran %d times; want no more than 3", len(r.runs))
	}
	q := &leadLinesPasses{run: r.run, pairs: func() []leadReadsPair { return nil }}
	r.runs, r.answers = nil, []string{"review-pass\tx\thx\t0\n"}
	if !q.pass("x", "hx") || len(r.runs) != 1 {
		t.Errorf("with no rows, the question itself is asked once: runs %q", r.runs)
	}
}

// If _main-red-lines asked ci_data a bash a line, or took a failed read for checks that read empty,
// this goes red: the lines MainRedChecks gives are read at once, a later question the read had starts
// nothing, one it did not have is asked alone, and a failed read keeps its error.
func TestLeadLinesCIDataReadOnce(t *testing.T) {
	r := &leadLinesTestRunner{answers: []string{"ci-data\tt\nci-data\tl\n", "ci-data\tz\n"}}
	d := &leadLinesCIData{run: r.run}
	d.read([]string{"t\x01", "l"})
	if d.of("t\x01") != "t" || d.of("l") != "l" || len(r.runs) != 1 {
		t.Errorf("of = %q, %q after %d runs; want t, l after one", d.of("t\x01"), d.of("l"), len(r.runs))
	}
	if d.of("z") != "z" || len(r.runs) != 2 {
		t.Errorf("checks the read did not have: %d runs; want a second", len(r.runs))
	}
	if d.of("q") != "" || d.err == nil {
		t.Errorf("a failed read answered, or kept no error (%v)", d.err)
	}
	none := &leadLinesCIData{run: r.run}
	r.runs = nil
	none.read(nil)
	if len(r.runs) != 0 || none.err != nil {
		t.Errorf("no lines started %d runs, error %v; want none", len(r.runs), none.err)
	}
}

// leadLinesTestPRs writes a project under root whose LEAD_PRS has story a's PR MERGEABLE and green, its
// review passed on its head long ago and its threads read clear there, and story c's PR CONFLICTING.
func leadLinesTestPRs(t *testing.T, root string) {
	t.Helper()
	docs := filepath.Join(root, "docs", "stories")
	nextTestWrite(t, filepath.Join(docs, "a.md"), "---\nstatus: ready\nkind: code\n---\n")
	nextTestWrite(t, filepath.Join(docs, "c.md"), "---\nstatus: ready\nkind: code\n---\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), "")
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "prs"), "= . ll-go/r\n"+
		"+ ll-go/r a https://github.com/ll-go/r/pull/1 h1 MERGEABLE green 1700000000\n"+
		"+ ll-go/r c https://github.com/ll-go/r/pull/2 h2 CONFLICTING green 1700000000\n")
	// The last heads pass read a's threads at its head and found none open.
	nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "pr-threads"), "https://github.com/ll-go/r/pull/1 h1 none\n")
	review := filepath.Join(root, ".swarm", "reviews", "a.md")
	nextTestWrite(t, review, "head: h1\n\n## Findings\n\nnone\n")
	if err := os.Chtimes(review, time.Unix(1700000000, 0), time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
}

// If a review_pass read that failed let _pr-lines print its lines (here the conflict: line, which needs
// no review) and exit 0, lead_queue would take a queue missing the PR's unmerged: line for a good one,
// and wait --lead would write it over LEAD_SEEN: this goes red. A read that answers prints both lines.
func TestLeadLinesPRsFailsOnAFailedRead(t *testing.T) {
	root := t.TempDir()
	leadLinesTestPRs(t, root)
	home := leadLinesTestHome(t, "echo 'stub: made to fail' >&2; exit 1\n")
	c, out, errs := leadLinesTestCall(root, home, "")
	if code := leadLinesPRs(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "_lead-reads review-pass exited 1") {
		t.Errorf("_pr-lines with a failing read: exit %d, stdout %q, stderr %q; want exit 1, no line, and why", code, out.String(), errs.String())
	}
	home = leadLinesTestHome(t, `[ "$1 $2" = "_lead-reads review-pass" ] || exit 1
shift 2; while [ $# -ge 2 ]; do printf 'review-pass\t%s\t%s\t0\n' "$1" "$2"; shift 2; done
`)
	c, out, errs = leadLinesTestCall(root, home, "")
	want := "unmerged: a https://github.com/ll-go/r/pull/1, exit: swarm.sh merge --head h1 https://github.com/ll-go/r/pull/1\n" +
		"conflict: c https://github.com/ll-go/r/pull/2, exit: tell its builder to merge the base in\n"
	if code := leadLinesPRs(c); code != 0 || out.String() != want {
		t.Errorf("_pr-lines: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
}

// If _main-red-lines read a stdin with no line as an empty pick and no reds, a caller that lost its
// input would print no main-red: line and pass; if a failed ci_data read printed lines with empty
// checks, the lead would see a red base with no checks named: this goes red.
func TestLeadLinesMainRedRefusals(t *testing.T) {
	root := t.TempDir()
	c, out, errs := leadLinesTestCall(root, "", "")
	if code := leadLinesMainRed(c); code != exitUsage || out.Len() != 0 || !strings.Contains(errs.String(), "was given no line") {
		t.Errorf("_main-red-lines with an empty stdin: exit %d, stdout %q, stderr %q; want exit %d", code, out.String(), errs.String(), exitUsage)
	}
	c, _, _ = leadLinesTestCall(root, "", "\n", "x")
	if code := leadLinesMainRed(c); code != exitUsage {
		t.Errorf("_main-red-lines with an argument: exit %d; want %d", code, exitUsage)
	}
	home := leadLinesTestHome(t, "exit 1\n")
	c, out, errs = leadLinesTestCall(root, home, "\naaaaaaa0000 o/r main test\n")
	if code := leadLinesMainRed(c); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "_lead-reads ci-data exited 1") {
		t.Errorf("_main-red-lines with a failing read: exit %d, stdout %q, stderr %q; want exit 1 and no line", code, out.String(), errs.String())
	}
	home = leadLinesTestHome(t, `[ "$1 $2" = "_lead-reads ci-data" ] || exit 1
while IFS= read -r l; do printf 'ci-data\t%s\n' "${l}"; done
`)
	c, out, _ = leadLinesTestCall(root, home, "\naaaaaaa0000 o/r main test\n")
	want := "main-red: aaaaaaa o/r main (test), exit: fix main by hand, as no fix-main story covers it yet\n"
	if code := leadLinesMainRed(c); code != 0 || out.String() != want {
		t.Errorf("_main-red-lines: exit %d, stdout %q; want %q", code, out.String(), want)
	}
}
