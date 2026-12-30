package main

// The cases only tell_queue_test.sh checked, moved from bash. Each runs this checkout's bin/swarm.sh over
// movedTellSetup's project and stubs.

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// movedTellQueueHold is a herdr whose prompt for fix round A waits until the file hold beside bin/ is gone;
// each other call goes at once to the fixture's herdr.
const movedTellQueueHold = `#!/bin/sh
F="${0%/bin/herdr}"
case "$*" in "agent prompt "*"fix round A"*) while [ -f "$F/hold" ]; do sleep 0.05; done ;; esac
. "$F/bin/herdr.fixture"
`

// Findings told to an idle builder while the delivery of older ones is on its way are queued behind it and
// land after it, as a second round, and a nudge queued after them lands last. If a tell goes past one on its
// way, or the queue sends its newest first, this goes red.
func TestMovedTellQueueLandsInOrder(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	f.write("proj/.claude/swarm/config", "goal = off\n")
	herdr := filepath.Join(f.root, "bin", "herdr")
	tellMust(t, os.Rename(herdr, herdr+".fixture"))
	writeExecutable(t, herdr, movedTellQueueHold)
	f.write("hold", "")
	t.Cleanup(func() { f.remove("hold") })
	f.queued("fix round A")
	f.idle()
	f.until("the delivery of A on its way", func() bool { return f.left("b1.findings.claimed.*") != "" })
	f.queued("fix round B") // b1 reads idle: only A on its way queues it
	f.expect("the prompts while A is on its way", f.prompts("w:9"), 0)
	f.busy()
	if out, code := f.tell("b1", "nudge", "carry on C"); code != 0 || out != movedTellQueued {
		t.Errorf("a nudge to a busy b1 ended %d with %q, want it queued", code, out)
	}
	f.idle()
	f.remove("hold")
	f.settle()
	f.expect("the order they landed in", regexp.MustCompile(`fix round [AB]|carry on C`).FindAllString(f.read("keys.log"), -1),
		[]string{"fix round A", "fix round B", "carry on C"})
	f.expect("the tell:findings outcomes", f.logged("tell:findings", "b1"),
		[]string{movedTellQueued, movedTellQueued, "ok ~~ round=1 verdict=findings", "ok ~~ round=2 verdict=findings"})
}

// Findings dropped with b1's pane closed wake wait --lead once, and later ones dropped for the same reason
// wake it again with their own text. If a line is told from the last by its kind alone, the second wakes no
// one, and this goes red.
func TestMovedTellQueueSecondDropWakesTheLead(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	want := f.undelivered("b1 is no longer in pane w:9", false)
	for i, text := range []string{"fix round one", "fix round two"} {
		time.Sleep(time.Duration(i) * time.Second) // a line's time is in whole seconds, so the two differ
		f.busy()
		f.queued(text)
		f.write("agents", "other w:99 idle\n")
		f.settle()
		f.expect("wait --lead's lines for "+text, movedTellAt.ReplaceAllString(f.lead(), "$1 ("), want)
		f.expect("a second poll's", f.lead(), "")
		f.expect("the text kept", f.read("proj/.swarm/tells/b1.findings.undelivered.md"), text+"\n")
	}
	f.expect("the prompts", f.prompts("w:9"), 0)
}
