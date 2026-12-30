package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// movedConductorCloseHerdr is herdr's part for conduct-e, alone in tab t1's pane w:c with the status in
// $FX/status until a close. movedConductorCloseGh is gh's list of e's Finish PR.
const (
	movedConductorCloseHerdr = `ended() { echo "$ALL" >> "$FX/herdr.log"; exit; }
ALL="$*"
case "$1 $2" in
  "tab close"|"pane close") : > "$FX/closed"; ended ;;
  "tab list") echo '{"result":{"tabs":[{"tab_id":"t1","label":"e"}]}}'; ended ;;
  "agent list"|"pane list") [ ! -e "$FX/closed" ] || { echo '{"result":{"agents":[],"panes":[]}}'; ended; }
    read -r s < "$FX/status"
    echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"'$s'","pane_id":"w:c"}],"panes":[{"pane_id":"w:c","tab_id":"t1"}]}}'; ended ;;
esac
`
	movedConductorCloseGh = `case "$*" in "pr list "*board/finish-e*) s=OPEN; [ ! -e "$FX/merged" ] || s=MERGED
  echo '[{"url":"` + movedMergeAfterURL + `","state":"'$s'","headRefName":"board/finish-e"}]'; exit ;; esac
`
	movedConductorCloseWait = 30 * time.Second
)

// movedConductorCloseNew is a movedMergeAfterWorld whose PR 7 is e's Finish PR, conduct-e working in
// w:c with its report written. It kills the close waiter, if one is left, as the test ends.
func movedConductorCloseNew(t *testing.T) *movedMergeAfterWorld {
	t.Helper()
	w := movedMergeAfterNew(t)
	for name, body := range map[string]string{"herdr": movedConductorCloseHerdr + movedMergeAfterHerdr, "gh": movedConductorCloseGh + movedMergeAfterGh} {
		writeExecutable(t, w.root+"/bin/"+name, "#!/bin/sh\nFX='"+w.fx+"'\n"+body)
	}
	w.env = append(w.env, "SWARM_CLOSE_IDLE_POLL=0.2")
	w.board(map[string]string{"epics/e": "status: active"}, 0, map[string]string{"epics/e": "status: done"})
	for _, key := range []string{"pr", "pr.merged"} {
		w.put(key, strings.ReplaceAll(w.read("fx/"+key), "story/s", "board/finish-e"))
	}
	w.put("status", "working")
	w.write("proj/.swarm/state/e", "w:c conductor\n")
	w.write("proj/.swarm/conduct-e.report.md", "merged: everything\n")
	t.Cleanup(func() {
		if pid := movedConductorClosePid(w); pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return w
}

// movedConductorClosePid is the pid in the close waiter's pid file, 0 for none.
func movedConductorClosePid(w *movedMergeAfterWorld) int {
	pid, _ := strconv.Atoi(strings.TrimSpace(w.read("proj/.swarm/closing/conduct-e.pid")))
	return pid
}

// movedConductorCloseUntil waits for ok, and fails the test when it stays false.
func movedConductorCloseUntil(w *movedMergeAfterWorld, what string, ok func() bool) {
	w.Helper()
	for end := time.Now().Add(movedConductorCloseWait); !ok(); time.Sleep(readPoll) {
		if time.Now().After(end) {
			w.Fatalf("%s: not after %v; the waiter said %q", what, movedConductorCloseWait, w.read("proj/.swarm/closing/conduct-e.log"))
		}
	}
}

// movedConductorClosePolled waits for the waiter to read conduct-e's state and decide: two agent lists
// since the first n lines of herdr.log.
func movedConductorClosePolled(w *movedMergeAfterWorld, n int) {
	w.Helper()
	movedConductorCloseUntil(w, "the waiter's first poll", func() bool {
		return strings.Count(w.read("fx/herdr.log")[n:], "agent list") > 1
	})
}

// If the lead could close conduct-e while its Finish PR is open, a merge --board of that PR would lose
// its pane, or if that merge closed the pane it runs in or its waiter a working conductor, this goes red.
// Once the merge has exited and conduct-e is idle, the waiter closes it.
func TestMovedConductorCloseWaitsForTheFinishPR(t *testing.T) {
	w := movedConductorCloseNew(t)
	closed := func() bool { _, err := os.Stat(w.fx + "/closed"); return err == nil }
	w.put("status", "idle")
	if code, out := w.run(movedMergeAfterInHerdr, "close", "conduct-e"); code != 1 || closed() {
		t.Errorf("close conduct-e with its Finish PR open exited %d, closed its tab %v; want 1 and not", code, closed())
	} else {
		w.has("the refused close", out, "close: conduct-e has its Finish PR "+movedMergeAfterURL+" open")
	}
	w.put("status", "working")
	w.merge(0, []string{"HERDR_ENV=1", "HERDR_PANE_ID=w:c"}, "--board")
	if closed() || movedConductorClosePid(w) == 0 {
		t.Fatalf("the merge closed conduct-e's tab %v, its waiter's pid %d; want it open and a waiter", closed(), movedConductorClosePid(w))
	}
	movedConductorClosePolled(w, len(w.read("fx/herdr.log")))
	if closed() {
		t.Error("the waiter closed conduct-e while it works")
	}
	w.put("status", "idle")
	movedConductorCloseUntil(w, "the waiter's end", func() bool { return movedConductorClosePid(w) == 0 })
	w.has("herdr.log", w.read("fx/herdr.log"), "\ntab close t1\n")
	w.has("events.tsv", w.events(), "close-when-idle conduct-e closed (pane w:c)")
}

// If the pid in the waiter's pid file is a shell's with the waiter as its child, a kill of it leaves the
// waiter to close conduct-e later: this goes red.
func TestMovedConductorCloseKillEndsTheWaiter(t *testing.T) {
	w := movedConductorCloseNew(t)
	w.merge(0, movedMergeAfterInHerdr, "--board")
	movedConductorClosePolled(w, len(w.read("fx/herdr.log")))
	pid := movedConductorClosePid(w)
	args, _ := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(pid)).Output()
	_, line, ok := strings.Cut(strings.TrimSpace(string(args)), "_close-when-idle conduct-e w:c ")
	if !ok {
		t.Fatalf("the waiter's pid %d runs %q; want _close-when-idle conduct-e w:c", pid, args)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	movedConductorCloseUntil(w, "the waiter's end by its pid", func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
	all, err := exec.Command("ps", "-axww", "-o", "pid=,args=").Output()
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(all)) {
		if strings.HasSuffix(strings.TrimSpace(l), "_close-when-idle conduct-e w:c "+line) {
			t.Errorf("a waiter is left after the kill: %s", l)
			left, _ := strconv.Atoi(strings.Fields(l)[0])
			_ = syscall.Kill(left, syscall.SIGKILL)
		}
	}
}
