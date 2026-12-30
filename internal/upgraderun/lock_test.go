package upgraderun

import (
	"os"
	"strconv"
	"testing"
)

// If an upgrade of another epic counted as one that covers f (BusyCovers for every scope), upgrade f
// would exit 0 as if e's run moved f's agents too: this goes red. While e's upgrade runs, upgrade f says
// f was not moved and exits 1, detached or in the foreground, starts no round and no worker (the fake's
// Detach fails the test), and leaves e's pid file as it was.
func TestAnotherScopesRunMovesNothing(t *testing.T) {
	for _, args := range [][]string{{"f"}, {"f", argForeground}} {
		project, board := runTestProject(t)
		runTestMust(t, os.WriteFile(board+"/epics/f.md", nil, 0o644))
		log := project + "/.swarm/upgrade-" + runTestVersion + ".log"
		held := strconv.Itoa(runTestHolderPid) + " e " + log
		f := runTestFake()
		d := runTestDeps(t, f, project, runTestCase{Holder: held, HolderAtStart: true})
		code, err := Run(d, Input{Args: args, Board: board, Project: project, Tmp: t.TempDir()})
		want := "swarm.sh upgrade already runs here for e (pid " + strconv.Itoa(runTestHolderPid) + ", log " + log +
			"): f was not moved; run it again once the running one ends\n"
		if code != 1 || err != nil || f.out.String() != want {
			t.Errorf("upgrade %v: exit %d, die %v, printed %q; want 1, none, %q", args, code, err, f.out.String(), want)
		}
		select {
		case <-f.workStarted:
			t.Errorf("upgrade %v started its rounds", args)
		default:
		}
		data, err := os.ReadFile(d.PidFile)
		runTestMust(t, err)
		runTestEqual(t, held+"\n", string(data))
	}
}
