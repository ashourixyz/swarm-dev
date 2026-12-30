package main

// These tests check the wiring of leadLinesPRsFor and leadLinesMainRed: the board read that
// stands in for stories_fm, and review_pass and ci_data read in process. The rules themselves are internal/prqueue's, whose
// tests replay what bash printed; moved_lead_queue_prs_test.go and moved_lead_queue_red_test.go
// drive them through wait --lead.

import (
	"bytes"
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
	leadLinesTestReview(t, root, "h1")
}

// leadLinesTestReview writes story a's findings file, a pass of head made long ago.
func leadLinesTestReview(t *testing.T, root, head string) {
	t.Helper()
	review := filepath.Join(root, ".swarm", "reviews", "a.md")
	nextTestWrite(t, review, "head: "+head+"\n\n## Findings\n\nnone\n")
	if err := os.Chtimes(review, time.Unix(1700000000, 0), time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
}

// If leadLinesPRsFor lost its review_pass read, or read a review of another head as a pass, a PR ready to merge would
// get no unmerged: line, or one not reviewed would: this goes red.
func TestLeadLinesPRs(t *testing.T) {
	root := t.TempDir()
	leadLinesTestPRs(t, root)
	conflict := "conflict: c https://github.com/ll-go/r/pull/2, exit: tell its builder to merge the base in\n"
	want := "unmerged: a https://github.com/ll-go/r/pull/1, exit: swarm.sh merge --head h1 https://github.com/ll-go/r/pull/1\n" + conflict
	c, out, errs := leadLinesTestCall(root, "", "")
	if code := leadLinesPRsFor(c, nil); code != 0 || out.String() != want {
		t.Errorf("leadLinesPRsFor: exit %d, stdout %q, stderr %q; want exit 0 and %q", code, out.String(), errs.String(), want)
	}
	leadLinesTestReview(t, root, "h0")
	c, out, errs = leadLinesTestCall(root, "", "")
	if code := leadLinesPRsFor(c, nil); code != 0 || strings.Contains(out.String(), "unmerged:") || !strings.HasSuffix(out.String(), conflict) {
		t.Errorf("leadLinesPRsFor with a review of another head: exit %d, stdout %q, stderr %q; want exit 0 and no unmerged: line", code, out.String(), errs.String())
	}
}

// If leadLinesMainRed read a stdin with no line as an empty pick and no reds, a caller that lost its
// input would print no main-red: line and pass; if a line's checks missed ci_data, a control character CI
// printed would reach the lead: this goes red.
func TestLeadLinesMainRedRefusals(t *testing.T) {
	root := t.TempDir()
	c, out, errs := leadLinesTestCall(root, "", "")
	if code := leadLinesMainRed(c); code != exitUsage || out.Len() != 0 || !strings.Contains(errs.String(), "was given no line") {
		t.Errorf("leadLinesMainRed with an empty stdin: exit %d, stdout %q, stderr %q; want exit %d", code, out.String(), errs.String(), exitUsage)
	}
	c, _, _ = leadLinesTestCall(root, "", "\n", "x")
	if code := leadLinesMainRed(c); code != exitUsage {
		t.Errorf("leadLinesMainRed with an argument: exit %d; want %d", code, exitUsage)
	}
	c, out, _ = leadLinesTestCall(root, "", "\naaaaaaa0000 o/r main te\x01st\n")
	want := "main-red: aaaaaaa o/r main (test), exit: fix main by hand, as no fix-main story covers it yet\n"
	if code := leadLinesMainRed(c); code != 0 || out.String() != want {
		t.Errorf("leadLinesMainRed: exit %d, stdout %q; want %q", code, out.String(), want)
	}
}
