package main

// These tests check the wiring of _no-agent-lines, _no-agent-granted, _review-restart-try and
// _unsent-lines: their arguments, record's events.tsv line, the builder_model read and what a
// failed one does, and stderr in bash's order. prompt_lines_test.go checks the no-agent exit's failed read. The
// rules themselves are internal/noagent's and internal/leadagents', whose tests replay what bash
// printed; moved_lead_queue_no_agent_test.go, moved_lead_queue_unsent_test.go, tests/wait_lead_lines_test.sh and
// tests/events_tail_lead_test.sh drive the entries through wait --lead, status and next.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// noAgentTestStarts is bin/lib/lifecycle.sh's NO_AGENT_STARTS, and noAgentTestAsks its NO_AGENT_ASKS.
const (
	noAgentTestStarts = "story escalate agent step-up _step-up restart review-agent"
	noAgentTestAsks   = "tell story review-agent step-up _step-up restart agent"
)

// noAgentTestList is herdr's agent list with no agent in it.
const noAgentTestList = `{"result":{"agents":[]}}`

// noAgentTestProject is a git project under a new folder, its board at docs, with a ready code story for
// each slug whose builder started (an ok story line in events.tsv) and has no pane now, and the
// project's root.
func noAgentTestProject(t *testing.T, slugs ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	for _, s := range slugs {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", s+".md"), "---\nkind: code\nstatus: ready\n---\n\n# "+s+"\n")
		log.WriteString("2026-12-01T00:00:00Z\tstory\t" + s + "\t-\tok\n")
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), log.String())
	return root
}

// noAgentTestCall is a call of entry with args in the project at root, with a plugin root at home, the
// no-agent frame constants, its own agents.tsv and stdin as its stdin.
func noAgentTestCall(root, home, stdin string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	c, out, errs := leadLinesTestCall(root, home, stdin, args...)
	c.frame.noAgentStarts, c.frame.agentNameMax = noAgentTestStarts, "32"
	c.frame.agentsLog = filepath.Join(root, ".swarm", "agents.tsv")
	return c, out, errs
}

// noAgentTestLinesArgs is _no-agent-lines' arguments for a poll whose herdr list answered, with own
// panes p1, then extra.
func noAgentTestLinesArgs(extra ...string) []string {
	return append([]string{noAgentListed, "p1", noAgentTestAsks, "3"}, extra...)
}

// If record were taken from any fifth word, if <listed> read a value other than 1 as a list, or if the
// panes or asks were not split into words, a poll would write events, report on no list, or match no
// pane: this goes red.
func TestNoAgentLinesQuery(t *testing.T) {
	q, err := noAgentLinesQuery([]string{"1", "w:p1\nw:p2", "tell story", "3", "record"})
	if err != nil || !q.Listed || !q.Record || q.PerReview != 3 || strings.Join(q.Own, ",") != "w:p1,w:p2" || strings.Join(q.Asks, ",") != "tell,story" {
		t.Errorf("a record run's query = %+v, %v", q, err)
	}
	for _, listed := range []string{"0", ""} {
		if q, err := noAgentLinesQuery([]string{listed, "", "tell", "3"}); err != nil || q.Listed || q.Record {
			t.Errorf("<listed> %q: query %+v, %v; want no list, no record", listed, q, err)
		}
	}
	for _, bad := range [][]string{
		{"1", "", "tell", "3", "recorded"}, {"1", "", "tell", "3", "record", "x"}, {"1", "", "tell"},
		{"yes", "", "tell", "3"}, {"1", "", "tell", "three"}, {"1", "", "tell", "-1"},
	} {
		if _, err := noAgentLinesQuery(bad); err == nil {
			t.Errorf("arguments %q gave no error", bad)
		}
	}
}

// If _no-agent-lines ignored record, a builder gone with no event would never get its no-agent
// events.tsv line, and so never its no-agent: line; if it wrote one without record, status and next
// would write events: this goes red. With record the first run writes the line and prints nothing, and
// the next prints the story's line, its restart exit from the builder agents.tsv records.
func TestNoAgentLinesRecord(t *testing.T) {
	root := noAgentTestProject(t, "nat-rec")
	if err := os.MkdirAll(noAgentTestWorktree(root, "nat-rec"), 0o755); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), "2026-12-01\tcode\tnat-rec\tclaude\topus\thigh\tx\n")
	log := filepath.Join(root, ".swarm", "events.tsv")
	before, _ := os.ReadFile(log)
	c, out, _ := noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "" {
		t.Errorf("a run with no record: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	if after, _ := os.ReadFile(log); string(after) != string(before) {
		t.Errorf("a run with no record wrote events.tsv:\n%s", after)
	}
	c, out, _ = noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs(noAgentRecordArg)...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "" {
		t.Errorf("the first record run: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	after, _ := os.ReadFile(log)
	added := strings.TrimPrefix(string(after), string(before))
	if f := strings.Split(strings.TrimSuffix(added, "\n"), "\t"); len(f) != 5 || f[1] != noAgentEvent || f[2] != "nat-rec" || f[4] != "ok" {
		t.Errorf("the first record run added %q; want one no-agent nat-rec ok line", added)
	}
	c, out, _ = noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs(noAgentRecordArg)...)
	want := "no-agent: nat-rec, exit: swarm.sh restart nat-rec, or swarm.sh hold nat-rec <reason>\n"
	if code := noAgentLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("the second record run: exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
}

// noAgentTestWorktree is where worktree_for puts slug's worktree for the project at root.
func noAgentTestWorktree(root, slug string) string {
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-wt", slug)
}

// noAgentTestNoted is a project whose story nat-b has a no-agent line on record, so a poll prints its
// no-agent: line and asks builder_model for its exit.
func noAgentTestNoted(t *testing.T) string {
	t.Helper()
	root := noAgentTestProject(t, "nat-b")
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"),
		"2026-12-01T00:00:00Z\tstory\tnat-b\t-\tok\n2026-12-01T00:00:01Z\tno-agent\tnat-b\t-\tok\n")
	return root
}

// If a builder_model read that failed were taken for an answer, a poll would print a line built on a read that
// said nothing, or say nothing of why its lines went: this goes red. The run could not check: it prints
// no line, names the read on stderr and exits 2.
func TestNoAgentLinesReadFails(t *testing.T) {
	root := noAgentTestNoted(t)
	c, out, errs := noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	c.frame.agentNameMax = "x"
	if code := noAgentLinesCmd(c); code != noAgentUnchecked || out.String() != "" {
		t.Errorf("a failed builder-model read: exit %d, printed %q; want %d and nothing", code, out.String(), noAgentUnchecked)
	}
	if !strings.Contains(errs.String(), noAgentLinesEntry+": builder_model nat-b exited") {
		t.Errorf("stderr %q does not name the failed builder-model read", errs.String())
	}
	c, out, _ = noAgentTestCall(root, "", noAgentTestList, noAgentUnlisted, "", noAgentTestAsks, "3")
	if code := noAgentLinesCmd(c); code != noAgentUnchecked || out.String() != "" {
		t.Errorf("no herdr list: exit %d, printed %q; want %d and nothing", code, out.String(), noAgentUnchecked)
	}
	c, _, _ = noAgentTestCall(root, "", noAgentTestList, "1", "", noAgentTestAsks)
	if code := noAgentLinesCmd(c); code != exitUsage {
		t.Errorf("three arguments: exit %d; want %d", code, exitUsage)
	}
}

// If the reads after stories_fm wrote stderr as they ran, a poll's warnings would come before
// stories_fm's, unlike bash's no_agent_lines, whose first read is stories_fm: this goes red.
func TestNoAgentLinesStderrOrder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads a file with no read permission")
	}
	root := noAgentTestNoted(t)
	locked := filepath.Join(root, "docs", "stories", "nat-locked.md")
	nextTestWrite(t, locked, "---\nstatus: ready\n---\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	c, out, _ := noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != "no-agent: nat-b, exit: swarm.sh hold nat-b <reason>\n" {
		t.Errorf("exit %d, printed %q; want 0 and nat-b's hold exit", code, out.String())
	}
	c, _, errs := noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	c.frame.agentNameMax = "x"
	if code := noAgentLinesCmd(c); code != noAgentUnchecked {
		t.Errorf("a failed builder-model read: exit %d; want %d", code, noAgentUnchecked)
	}
	cannot, model := strings.Index(errs.String(), "swarm: cannot read "+locked), strings.Index(errs.String(), "swarm: _builder-model: ")
	if cannot < 0 || model < 0 || cannot > model {
		t.Errorf("stderr %q: want stories_fm's cannot read line, then builder_model's", errs.String())
	}
}

// If _no-agent-granted answered from anything but the agreed HLD's merge grant, a review agent gone under
// merge = human would hand its PR to the user, or leave it with no one to act: this goes red.
func TestNoAgentGranted(t *testing.T) {
	root := noAgentTestProject(t)
	docs := filepath.Join(root, "docs")
	nextTestWrite(t, filepath.Join(docs, "hld", "h.md"), "---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n")
	nextTestWrite(t, filepath.Join(docs, "hld", "g.md"), "---\nstatus: agreed\ngrants: [epics]\n---\n\n# g\n")
	nextTestWrite(t, filepath.Join(docs, "epics", "e.md"), "---\nstatus: active\nhld: h\n---\n\n# e\n")
	nextTestWrite(t, filepath.Join(docs, "epics", "f.md"), "---\nstatus: active\nhld: g\n---\n\n# f\n")
	for slug, want := range map[string]int{"nat-ge": 0, "nat-gf": noAgentNotGranted, "nat-gn": noAgentNotGranted} {
		epic := map[string]string{"nat-ge": "e", "nat-gf": "f"}[slug]
		nextTestWrite(t, filepath.Join(docs, "stories", slug+".md"), "---\nstatus: review\nepic: "+epic+"\n---\n")
		c, _, _ := noAgentTestCall(root, "", "", slug)
		if code := noAgentGrantedCmd(c); code != want {
			t.Errorf("%s: exit %d; want %d", slug, code, want)
		}
	}
	c, _, _ := noAgentTestCall(root, "", "", "nat-ge", "nat-gf")
	if code := noAgentGrantedCmd(c); code != exitUsage {
		t.Errorf("two slugs: exit %d; want %d", code, exitUsage)
	}
}

// If _review-restart-try read its tries from anything but its argument, or printed a line for a log it
// could not read, wait --lead would restart a review past its tries, or on a read that said nothing:
// this goes red.
func TestNoAgentTry(t *testing.T) {
	root := noAgentTestProject(t)
	log := filepath.Join(root, ".swarm", "events.tsv")
	nextTestWrite(t, log, "2026-12-01T00:00:00Z\treview-agent:try\tnat-t\t-\t(try 1 of 3) started\n"+
		"2026-12-01T00:00:01Z\treview-agent\tnat-t\t-\treview-agent: review-nat-t did not start (try 1 of 3)\n")
	for perReview, want := range map[string]string{"3": "restart 2\n", "1": ""} {
		c, out, _ := noAgentTestCall(root, "", "", "nat-t", perReview)
		if code := noAgentTryCmd(c); code != 0 || out.String() != want {
			t.Errorf("%s tries a review: exit %d, printed %q; want 0 and %q", perReview, code, out.String(), want)
		}
	}
	c, _, _ := noAgentTestCall(root, "", "", "nat-t", "three")
	if code := noAgentTryCmd(c); code != exitUsage {
		t.Errorf("a count that is no number: exit %d; want %d", code, exitUsage)
	}
	if os.Getuid() == 0 {
		return // root reads a file with no read permission
	}
	if err := os.Chmod(log, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(log, 0o644) })
	c, out, errs := noAgentTestCall(root, "", "", "nat-t", "3")
	if code := noAgentTryCmd(c); code != 1 || out.String() != "" || !strings.Contains(errs.String(), log) {
		t.Errorf("an events.tsv it cannot read: exit %d, printed %q, said %q; want 1, nothing, and the log named", code, out.String(), errs.String())
	}
}

// If _unsent-lines printed with no herdr list, or a ready builder's exit were not the no-agent exit's, the
// lead would be sent to close a pane on a poll that read none, or told to restart with no builder on
// record: this goes red.
func TestNoAgentUnsent(t *testing.T) {
	root := noAgentTestProject(t, "nat-u")
	nextTestWrite(t, filepath.Join(root, ".swarm", "briefs", "nat-u.unsent"), "nat-u w:p1 builder\npid 1\n")
	c, out, _ := noAgentTestCall(root, "", "", noAgentListed)
	want := "unsent brief: nat-u, exit: herdr pane close w:p1 then swarm.sh hold nat-u <reason>\n"
	if code := noAgentUnsentCmd(c); code != 0 || out.String() != want {
		t.Errorf("a ready builder's marker: exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
	c, out, _ = noAgentTestCall(root, "", "", noAgentUnlisted)
	if code := noAgentUnsentCmd(c); code != 0 || out.String() != "" {
		t.Errorf("no herdr list: exit %d, printed %q; want 0 and nothing", code, out.String())
	}
	c, _, _ = noAgentTestCall(root, "", "", "yes")
	if code := noAgentUnsentCmd(c); code != exitUsage {
		t.Errorf("a <listed> of yes: exit %d; want %d", code, exitUsage)
	}
}

// noAgentTestBoard is a git project of origin nat/r whose stories are one poll's cases: each file's front
// matter by slug, and events as `<command> <slug> <outcome>`, in order. Each story has its worktree but those
// named in bare. PATH starts with a gh that fails and a ps that prints the lines of ps.
func noAgentTestBoard(t *testing.T, stories map[string]string, events []string, ps string, bare ...string) string {
	t.Helper()
	root := noAgentTestProject(t)
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/nat/r.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	for slug, fm := range stories {
		nextTestWrite(t, filepath.Join(root, "docs", "stories", slug+".md"), "---\n"+fm+"\n---\n")
		if !slices.Contains(bare, slug) {
			nextTestWrite(t, filepath.Join(noAgentTestWorktree(root, slug), "f"), "")
		}
	}
	var log strings.Builder
	for i, e := range events {
		f := strings.SplitN(e, " ", 3)
		fmt.Fprintf(&log, "2026-12-01T00:%02d:%02dZ\t%s\t%s\t-\t%s\n", i/60, i%60, f[0], f[1], f[2])
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), log.String())
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\nexit 1\n")
	writeExecutable(t, filepath.Join(bin, "ps"), "#!/bin/sh\ncat <<'PS'\n"+ps+"PS\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root
}

// If a read of the no-agent lines were handed the wrong file, setting or process list, a story that a process,
// an upgrade, a pass or the user answers for would wake the lead, or one that no one works on would not: this
// goes red. Each story is one case of a poll under merge = agent, named for what silences it, or ending in
// -fires for what its line says. internal/noagent's tests hold the rules.
func TestNoAgentLinesReads(t *testing.T) {
	const (
		head  = "1111111111111111111111111111111111111111"
		pull  = "https://github.com/nat/r/pull/"
		ready = "kind: code\nstatus: ready"
		inRev = "kind: code\nstatus: review"
		unup  = "review-agent: review-"
	)
	stories := map[string]string{
		"a-upgrade": ready + "\nepic: e1", "a-tell": ready, "a-merge": inRev + "\nprs: " + pull + "1",
		"a-lead": "kind: lead\nstatus: ready", "a-state": ready, "a-cleared": ready,
		"b-old-pane": ready, "b-running": ready, "b-closed-fires": ready,
		"c-pass-fires": inRev + "\nprs: " + pull + "2", "c-nopr-fires": inRev, "c-money": inRev + "\ncosts: money",
		"c-shared": inRev + "\nprs: " + pull + "3", "c-shares": "kind: lead\nstatus: ready\ncosts: money\nprs: " + pull + "3",
		"d-brief-fires": ready, "d-nopr-fires": ready, "d-passed": ready, "d-waitpr": ready,
	}
	events := []string{"story a-lead ok"}
	for _, s := range []string{"a-upgrade", "a-tell", "a-state", "a-cleared", "a-merge", "c-pass-fires", "c-nopr-fires", "c-money", "c-shared"} {
		events = append(events, "story "+s+" ok", "close "+s+" ok")
	}
	events = append(events, "close a-lead ok",
		"story d-brief-fires ok", "review-agent d-brief-fires "+unup+"d-brief-fires did not start",
		"story d-nopr-fires ok", "review-agent d-nopr-fires review-agent: d-nopr-fires's worktree has uncommitted changes",
		"story d-passed ok", "review-agent d-passed ok",
		"story d-waitpr ok", "review-agent d-waitpr review-agent: d-waitpr's worktree has uncommitted changes")
	root := noAgentTestBoard(t, stories, events, "70 bash /x/bin/swarm.sh upgrade e1\n71 bash /x/bin/swarm.sh tell a-tell findings /f.md\n"+
		"72 bash /x/bin/swarm.sh merge --head "+head+" "+pull+"1\n73 bash /x/bin/swarm.sh _step-up b-running stalled\n"+
		"74 bash /x/bin/swarm.sh wait-pr "+pull+"5\n", "a-cleared")
	pass, brief := "head: "+head+"\n\n## Findings\n\nNone.\n", func(n, slug string) string {
		return "Review " + pull + n + ", the PR of story " + slug + ", at its head " + head + ", in this worktree.\n"
	}
	for file, text := range map[string]string{
		"upgrade.pid":                    "70 e1 /tmp/upgrade.log\n",
		"board-state/stories/a-state":    "status: blocked\nstatus@base: ready\n",
		"briefs/b-old-pane.step-up":      "stalled opus fable code\npid 4999999\n",
		"briefs/b-running.step-up":       "stalled opus fable code\npid 73\n",
		"briefs/b-closed-fires.step-up":  "stalled opus fable code\npid 4999999\nclosed\n",
		"reviews/c-pass-fires.md":        pass,
		"briefs/review-d-brief-fires.md": brief("4", "d-brief-fires"),
		"briefs/review-d-waitpr.md":      brief("5", "d-waitpr"),
		"reviews/d-passed.md":            pass,
		"reviews/d-passed.head":          head + "\n",
	} {
		nextTestWrite(t, filepath.Join(root, ".swarm", file), text)
	}
	// herdr lists each of these builders in a pane of this project's.
	var list []string
	own := ""
	for i, s := range []string{"b-old-pane", "b-closed-fires", "d-brief-fires", "d-nopr-fires", "d-passed", "d-waitpr"} {
		pane := fmt.Sprintf("p%d", i+1)
		own += pane + "\n"
		list = append(list, fmt.Sprintf(`{"name":%q,"pane_id":%q,"agent_status":"idle"}`, s, pane))
	}
	poll := func(merge string) (int, string) {
		c, out, _ := noAgentTestCall(root, "", `{"result":{"agents":[`+strings.Join(list, ",")+`]}}`, noAgentListed, own, noAgentTestAsks, "3")
		c.frame.settings = append(c.frame.settings, setting{key: mergeKey, value: merge})
		return noAgentLinesCmd(c), out.String()
	}
	const fallback = ", or the fallback reviewer\n"
	want := "step-up failed: b-closed-fires, exit: swarm.sh step-up --resume b-closed-fires\n" +
		"no-agent: c-nopr-fires, exit: gh pr list -R https://github.com/nat/r.git --head story/c-nopr-fires, then swarm.sh review-agent c-nopr-fires <PR URL>\n" +
		"no-agent: c-pass-fires, exit: swarm.sh merge --head " + head + " " + pull + "2\n" +
		"no-review: d-brief-fires " + pull + "4, exit: swarm.sh review-agent d-brief-fires " + pull + "4" + fallback +
		"no-review: d-nopr-fires, exit: gh pr list -R https://github.com/nat/r.git --head story/d-nopr-fires, then swarm.sh review-agent d-nopr-fires <PR URL>" + fallback
	if code, got := poll("agent"); code != 0 || got != want {
		t.Errorf("under merge = agent: exit %d, printed\n%s\nwant 0 and\n%s", code, got, want)
	}
}

// If the lines took merge = human for merge = agent, or did not ask a story's HLD for its grants, the lead would
// be woken for the user's PRs, or never for a granted one: this goes red. A ps that fails can rule out no tell
// or merge, so the poll says it could not check.
func TestNoAgentLinesGrantAndPs(t *testing.T) {
	const pull = "https://github.com/nat/r/pull/"
	root := noAgentTestBoard(t, map[string]string{"g": "status: review\nepic: e\nprs: " + pull + "1", "h": "status: review\nprs: " + pull + "2"},
		[]string{"story g ok", "no-agent g ok", "story h ok", "no-agent h ok"}, "70 other\n")
	nextTestWrite(t, filepath.Join(root, "docs", "hld", "h.md"), "---\nstatus: agreed\ngrants: [merge]\n---\n")
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\nhld: h\n---\n")
	want := "no-agent: g, exit: swarm.sh review-agent g " + pull + "1\n"
	c, out, _ := noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("under merge = human: exit %d, printed %q; want 0 and the granted story's line alone, %q", code, out.String(), want)
	}
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "ps"), "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c, out, _ = noAgentTestCall(root, "", noAgentTestList, noAgentTestLinesArgs()...)
	if code := noAgentLinesCmd(c); code != noAgentUnchecked || out.String() != "" {
		t.Errorf("with ps failing: exit %d, printed %q; want %d and nothing", code, out.String(), noAgentUnchecked)
	}
}
