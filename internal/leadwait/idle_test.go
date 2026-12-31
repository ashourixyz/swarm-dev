package leadwait

import "testing"

const idleTimeoutLine = "timeout: nothing new in 60 min, exit: swarm.sh wait --lead\n"

// idleRig is a run on the default timeout: its queue holds an item from poll itemAt on.
func idleRig(t *testing.T, idle bool, itemAt int) *leadwaitTestRig {
	g := leadwaitTestNew(t)
	g.setting.Timeout = ""
	g.deps.Idle = func() bool { return idle }
	g.deps.Fold = func(string, bool) bool {
		if g.polls < itemAt {
			return false
		}
		g.write(pollSeen, "item\n")
		_, _ = g.out.WriteString("item\n")
		return true
	}
	return g
}

// With no agent the default timeout starts another period and says nothing; a queue item past two
// periods still ends the run with its line.
func TestIdleTimeoutRunsOn(t *testing.T) {
	g := idleRig(t, true, 300) // 30 s polls: 120 to a period, so 300 is past two
	if code := g.run(); code != 0 {
		t.Errorf("code = %d, want 0", code)
	}
	g.wantOut("item\n")
	if g.polls <= 2*120 {
		t.Errorf("polls = %d, want the run past two periods", g.polls)
	}
}

// An agent, or a list that was not read, ends the run at the timeout with its line.
func TestIdleTimeoutEndsWithAnAgent(t *testing.T) {
	g := idleRig(t, false, 1<<30)
	if code := g.run(); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	g.wantOut(idleTimeoutLine)
}

// A timeout given on the command line ends the run even with no agent.
func TestIdleTimeoutGivenEnds(t *testing.T) {
	g := idleRig(t, true, 1<<30)
	g.setting.Timeout = "3600000"
	if code := g.run(); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	g.wantOut(idleTimeoutLine)
}
