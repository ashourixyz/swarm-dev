package main

// These tests cover next's in-process reads of the live board (next_board.go) on next_arms_test.go's
// fixture. The wire's plugin root holds no swarm.sh unless a test says so, so a read that started bash
// would fail.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// nextBoardPast is a report's deadline more than nextLiveGrace ago.
const nextBoardPast = "1.000"

// If the step's read loses main_red's sha or ci_data's cleaning of its checks, keeps a red a main-green
// cleared, drops a no-agent: line, reads one where an agent works, or says it checked with no herdr list,
// this goes red. So it does when next's front read asks herdr for its list, a second read of the red base
// reads the board again, a step on a recorded red base asks gh, or a step past a stopped conductor writes a
// pane record or logs an incident, which are status's and wait's to write.
func TestNextBoardStep(t *testing.T) {
	var errs bytes.Buffer
	fx, _, _, w := nextAgentsWire(t, "120", &errs)
	defer func() { t.Logf("stderr:\n%s", errs.String()) }()
	w.c.frame.agentKinds, w.c.frame.noAgentStarts = "code docs chore", noAgentTestStarts
	sha := "abc1234def5678abc1234def5678abc1234def56"
	nextArmsEvent(t, fx, "main-red", sha, "o/svc main test (failure)\a https://ci/1")
	nextArmsWrite(t, fx.proj+"/docs/stories/fix-main-abc1234.md", "---\nstatus: ready\nkind: code\n---\n")
	slug := "nextboard-gone" // a ready story whose builder was closed, with its worktree and builder on record
	nextArmsWrite(t, fx.proj+"/docs/stories/"+slug+".md", "---\nstatus: ready\nkind: code\n---\n")
	nextArmsEvent(t, fx, "story", slug, "ok")
	nextArmsEvent(t, fx, "close", slug, "ok")
	if err := os.MkdirAll(fx.root+"/proj-wt/"+slug, 0o755); err != nil {
		t.Fatal(err)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-10-01\tcode\t"+slug+"\tclaude\tsonnet\thigh\ts-"+slug+"\n")
	gone := "no-agent: " + slug + ", exit: swarm.sh restart " + slug + ", or swarm.sh hold " + slug + " <reason>"

	closeTestWrite(t, fx.root+"/bin/gh", "#!/bin/sh\necho \"$*\" >> \"$NEXT_ARMS_ROOT/gh.log\"\nexit 1\n")
	want := nextBoardRed{Sha: sha, Checks: "test (failure) https://ci/1"}
	if red := w.redMain(); red == nil || *red != want {
		t.Errorf("the red base %+v; want %+v", red, want)
	}
	if calls := nextArmsHerdrCalls(t, fx); len(calls) != 0 {
		t.Errorf("the red base's read made herdr calls %q; want none", calls)
	}
	if lines, ok := w.noAgent(); !ok || !slices.Contains(lines, gone) {
		t.Errorf("a builder gone: %q, checked %v; want %q", lines, ok, gone)
	}

	if res, err := next.Step(w.stepDeps()); err != nil || len(res.Lines) == 0 || res.Lines[0] != "fix-main fix-main-abc1234" {
		t.Errorf("the step on a red base %q, %v; want its fix-main", res.Lines, err)
	}
	if calls, err := os.ReadFile(fx.root + "/gh.log"); err == nil {
		t.Errorf("the step on a recorded red base ran gh %q; want no call", calls)
	}

	nextArmsEvent(t, fx, "main-green", sha, "o/svc main "+sha)
	if w.mainRed() == nil {
		t.Error("a second read of the red base in one run read the board again")
	}
	nextArmsWrite(t, fx.proj+"/.swarm/state/tab-2", "w:p7 "+slug+"\n")
	again := *w
	again.redRead, again.red, again.noAgentRead, again.own, again.ownRead = false, nil, false, nil, false
	again.listing = strings.Replace(w.listing, `"agents":[`, `"agents":[{"name":"`+slug+`","agent_status":"idle","pane_id":"w:p7"},`, 1)
	if red := again.mainRed(); red != nil {
		t.Errorf("main green: a red base %+v; want none", red)
	}
	if lines, ok := again.noAgent(); !ok || slices.Contains(lines, gone) || !again.noAgentRead {
		t.Errorf("the builder listed: %q, checked %v; want no line for it", lines, ok)
	}
	if res, err := next.Step(again.stepDeps()); err != nil || len(res.Lines) < 2 || !strings.HasPrefix(res.Lines[1], "stuck: the conductor conduct-e1 stopped on an API error") {
		t.Errorf("the step with a stopped conductor %q, %v; want its wait, stuck", res.Lines, err)
	}
	if _, err := os.Stat(fx.proj + "/.swarm/panes"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf(".swarm/panes: %v; want none, as next only reads", err)
	}
	if events, err := os.ReadFile(fx.proj + "/.swarm/events.tsv"); err != nil || strings.Contains(string(events), "\tincident\t") {
		t.Errorf("events.tsv %q, %v; want no incident", events, err)
	}
	again.noAgentRead, again.listOK = false, false
	if lines, ok := again.noAgent(); ok || len(lines) != 0 {
		t.Errorf("no herdr list: %q, checked %v; want no line, unchecked", lines, ok)
	}
}

// If the rows lose a protected hold's tag, tag an unheld PR, name an epic's rows without `epic` or read
// holds the caller gave, or a costs_tag loses a costs: money story's tag, gives one to another or is read
// from the run's snapshot, this goes red. So it does when has_records misses a record or finds one.
func TestNextBoardRows(t *testing.T) {
	fx, _, _, w := nextAgentsWire(t, "", io.Discard)
	pull := "https://github.com/o/svc/pull/"
	story := func(name string) string { return fx.proj + "/docs/stories/" + name + ".md" }
	epic := fx.proj + "/docs/epics/re.md"
	nextArmsWrite(t, story("r1"), "---\nstatus: review\nkind: code\nprs: "+pull+"1\n---\n")
	nextArmsWrite(t, story("r2"), "---\nstatus: review\nkind: code\nprs: "+pull+"2\n---\n")
	nextArmsWrite(t, story("r4"), "---\nstatus: review\nkind: code\ncosts: money\nprs: "+pull+"4\n---\n")
	nextArmsWrite(t, epic, "---\nstatus: review\nprs: "+pull+"3\n---\n")
	nextArmsWrite(t, fx.proj+"/.swarm/board-state/stories/r1", "protected: "+pull+"1 abc1234 1700000000 bin/swarm.sh\n")
	got, err := w.mergeRows([]string{story("r1"), story("r2"), epic, story("r4")}, "", false)
	want := []string{"  awaiting your merge (protected path): r1 " + pull + "1", "  awaiting your merge: r2 " + pull + "2",
		"  awaiting your merge: epic re " + pull + "3", "  awaiting your merge (costs money): r4 " + pull + "4"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("rows %q, %v; want %q", got, err, want)
	}
	if got, err := w.mergeRows([]string{story("r1")}, "", true); err != nil || !slices.Equal(got, []string{"  awaiting your merge: r1 " + pull + "1"}) {
		t.Errorf("rows with no hold given %q, %v; want r1's with no tag", got, err)
	}
	for name, want := range map[string]string{"r2": "", "r4": boardstate.CostsMoneyTag} {
		if tag, err := w.costsTag(story(name)); err != nil || tag != want {
			t.Errorf("%s's costs tag %q, %v; want %q", name, tag, err, want)
		}
	}
	nextArmsWrite(t, fx.proj+"/.swarm/state/scope-e1", "w:p1 scope-e1\n")
	if !w.hasRecords("scope-e1") || w.hasRecords("scope-e2") {
		t.Errorf("records of scope-e1 %v and scope-e2 %v; want true and false", w.hasRecords("scope-e1"), w.hasRecords("scope-e2"))
	}
}

// If a read of the live board started past the deadline and its grace, gave what it read once its context
// had ended, or a cut costs_tag read as free or were kept, a report would pass its bound or act on half a
// read: this goes red. So it does when a run with no deadline is bounded, or a read's store is the snapshot.
func TestNextBoardLive(t *testing.T) {
	fx, _, _, w := nextAgentsWire(t, "120", io.Discard)
	story := fx.proj + "/docs/stories/s1.md"
	nextArmsWrite(t, story, "new\n")
	ok := w.live(func(c *call) {
		if b, err := c.store.ReadFile(story); err != nil || string(b) != "new\n" {
			t.Errorf("a live read of a file changed during the run %q, %v; want it as it is now", b, err)
		}
		end, _ := releaseReadsDeadline(w.window.End)
		if at, set := c.readCtx().Deadline(); !set || !at.Equal(end.Add(nextLiveGrace)) {
			t.Errorf("a live read's deadline %v, %v; want the report's plus %v", at, set, nextLiveGrace)
		}
	})
	if !ok {
		t.Error("a live read inside the deadline was cut")
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.c.ctx = ctx
	if w.live(func(*call) { cancel() }) {
		t.Error("a read whose context ended while it ran was taken")
	}
	w.c.ctx = nil
	w.window.End = nextBoardPast
	if w.live(func(*call) { t.Error("a read started past the deadline and its grace") }) {
		t.Error("a read past the deadline was taken")
	}
	if tag, err := w.costsTag(story); err == nil || tag != boardstate.CostsMoneyTag || len(w.costs) != 0 {
		t.Errorf("a cut costs tag %q, %v, kept %v; want the money tag and an error, not kept", tag, err, w.costs)
	}
	if rows, err := w.mergeRows([]string{story}, "", false); err == nil || rows != nil {
		t.Errorf("cut rows %q, %v; want none and an error", rows, err)
	}
	w.bounded = false
	if !w.live(func(c *call) {
		if _, set := c.readCtx().Deadline(); set {
			t.Error("a run with no deadline bounded a live read")
		}
	}) {
		t.Error("a run with no deadline cut a live read")
	}
}

// If a red base that cannot be read stopped next, or said nothing, this goes red: next goes on with no red.
func TestNextBoardRedUnread(t *testing.T) {
	var errs bytes.Buffer
	fx, _, _, w := nextAgentsWire(t, "", &errs)
	if err := os.MkdirAll(fx.proj+"/.swarm/events.tsv", 0o755); err != nil {
		t.Fatal(err)
	}
	if red := w.redMain(); red != nil || !strings.Contains(errs.String(), fixReadsMainRedName) {
		t.Errorf("an unreadable events.tsv: red %+v, stderr %q; want none, and why", red, errs.String())
	}
}
