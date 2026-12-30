package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// These tests hold upgrade's hold on an agent in whose pane a swarm.sh merge runs, at its wiring: a real
// upgrade over upgradeEntryTestSetup's project. internal/upgradehand and internal/upgrade test the rules.

const (
	movedUpgradeMergingOld   = "0.21.0" // the version upgrade_fixture.sh's agents run
	movedUpgradeMergingClaim = "/.swarm/merge-waiters/o/r/7"
	movedUpgradeMergingLeft  = "conduct-e: left on " + movedUpgradeMergingOld + ": "
	movedUpgradeMergingRan   = "swarm.sh merge of https://github.com/o/r/pull/7 still ran at the end of the wait"
)

// movedUpgradeMergingSetup is a project whose agents old run the old version while a merge of o/r#7 runs.
// Its claim names this test's process, and shells gives herdr's shell_pid files. As herdr starts an agent,
// at-start-<name> says whether the merge still runs.
func movedUpgradeMergingSetup(t *testing.T, old string, waitMS int, shells string) upgradeEntryTestFx {
	t.Helper()
	f := upgradeEntryTestSetup(t, fmt.Sprintf(`claim="${P}%s"; mkdir -p "${claim%%/*}"; echo "%d swarm.sh merge" > "${claim}"
for n in conduct-e b1 b2; do
  case " %s " in *" ${n} "*) ;; *) echo "${NEW}" > "${P}/.swarm/versions/${n}" ;; esac
  printf '#!/bin/sh\n[ -e "%%s" ] && w=running || w=ended; echo "$w" > "%%s"\n' "${claim}" "${H}/at-start-${n}" > "${H}/onstart-${n}"; chmod +x "${H}/onstart-${n}"
done
%s`, movedUpgradeMergingClaim, os.Getpid(), old, shells))
	f.env = append(f.env, fmt.Sprintf("SWARM_UPGRADE_WAIT_MS=%d", waitMS))
	return f
}

// movedUpgradeMergingIn makes the parent of the merge's process pane's shell; a shell the merge does not
// run under is every other pane's.
func movedUpgradeMergingIn(pane string) string {
	return fmt.Sprintf(`echo 999999999 > "${H}/shell-idle"; echo %d > "${H}/shell-%s"`, os.Getppid(), pane)
}

// atStart is whether the merge still ran as herdr started name, "" when it never did.
func (f upgradeEntryTestFx) movedUpgradeMergingAtStart(name string) string {
	b, _ := os.ReadFile(f.h + "/at-start-" + name)
	return strings.TrimSpace(string(b))
}

// If the rounds stopped asking whether a merge runs in the agent's pane, a restart would end that merge:
// the agent is sent a key, and started while the merge still runs. The conductor's ask is one call, any
// other agent's another. If the hold outlived the merge, the agent would never move.
func TestMovedUpgradeMergingHoldsThePane(t *testing.T) {
	t.Parallel()
	for name, pane := range map[string]string{"conduct-e": "w:c", "b1": "w:b1"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := movedUpgradeMergingSetup(t, name, 60000, movedUpgradeMergingIn(pane))
			r := f.start(t, "e")
			// Before a restart's first key a run lists the agents at most three times: a fourth list is a round after the hold.
			for end := time.Now().Add(time.Minute); strings.Count("\n"+f.log(), "\nagent list ") < 4 && time.Now().Before(end); {
				time.Sleep(readPoll)
			}
			if got := f.order(); strings.Contains(got, "keys "+pane) {
				t.Errorf("%s was sent a key while the merge in its pane ran: %s", name, got)
			}
			tellMust(t, os.Remove(f.p+movedUpgradeMergingClaim))
			rc, out := r.wait(t, upgradeEntryTestRun)
			if at := f.movedUpgradeMergingAtStart(name); rc != 0 || at != "ended" || !strings.Contains(out, name+": "+movedUpgradeMergingOld+" -> "+f.v) {
				t.Errorf("exit %d, the merge had %q as %s started; want 0, \"ended\" and %s moved:\n%s", rc, at, name, name, out)
			}
		})
	}
}

// If the end of the wait stopped asking it, or took a pane whose shell herdr does not name for one no merge
// runs in, the conductor would be moved over the merge, or left with a reason that names none.
func TestMovedUpgradeMergingPastTheWait(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ shells, why string }{
		"in its pane":  {movedUpgradeMergingIn("w:c"), "its " + movedUpgradeMergingRan},
		"no shell_pid": {"", "a " + movedUpgradeMergingRan + ", and its pane's processes could not be read to tell whether that merge ran there"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := movedUpgradeMergingSetup(t, "conduct-e", 3000, c.shells)
			rc, out := f.run(t, "e")
			if order := f.order(); rc != 1 || !strings.Contains(out, movedUpgradeMergingLeft+c.why+"\n") || strings.Contains(order, "keys ") {
				t.Errorf("exit %d, %q; want 1, no key and %q:\n%s", rc, order, movedUpgradeMergingLeft+c.why, out)
			}
			if !strings.Contains(f.log(), "agent prompt w:c swarm.sh upgrade did not move you, as a swarm.sh merge you started still runs") {
				t.Errorf("the conductor is not told to carry on:\n%s", f.log())
			}
		})
	}
}

// If the pane's shell or the machine's processes were not read, a merge in any pane would hold every agent.
func TestMovedUpgradeMergingInAnotherPane(t *testing.T) {
	t.Parallel()
	f := movedUpgradeMergingSetup(t, "conduct-e b1", 30000, movedUpgradeMergingIn("w:x"))
	rc, out := f.run(t, "e")
	if c, b := f.movedUpgradeMergingAtStart("conduct-e"), f.movedUpgradeMergingAtStart("b1"); rc != 0 || c != "running" || b != "running" {
		t.Errorf("exit %d, the merge had %q as conduct-e started and %q as b1 did; want 0 and running for both:\n%s", rc, c, b, out)
	}
}
