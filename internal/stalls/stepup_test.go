package stalls

import (
	"slices"
	"testing"
)

// failedStepUp is a ready code story with a worktree whose step-up failed at old with nothing running and
// no builder listed, as the step-up leaves it.
func failedStepUp() Story {
	st := story("status=ready", "kind=code")
	st.Worktree = true
	st.StepUp = &StepUp{Failed: true, Since: old}
	return st
}

// If the failed step-up's line went, its form changed (the drive reads it), its age ran from
// anything but the failure, or it named a step-up that still runs, a builder herdr lists, a story the
// last step-up line does not show failed, or a story that is not a ready one an agent builds, this
// goes red.
func TestFailedStepUpHasItsLine(t *testing.T) {
	b := board(map[string]Story{"stuck": failedStepUp()})
	want := []string{"idle: stuck's step-up failed to start, for 3h05m, exit: swarm.sh step-up --resume stuck"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("Lines:\n got %q\nwant %q", got, want)
	}
	for name, change := range map[string]func(*Story){
		"running":    func(s *Story) { s.StepUp.Running = true },
		"listed":     func(s *Story) { s.StepUp.Listed = true },
		"not failed": func(s *Story) { s.StepUp.Failed = false },
		"no marker":  func(s *Story) { s.StepUp = nil },
		"in review":  func(s *Story) { s.FM["status"] = "review" },
		"kind lead":  func(s *Story) { s.FM["kind"] = "lead" },
		"held":       func(s *Story) { s.FM["held_by"] = "[parent]" },
	} {
		st := failedStepUp()
		change(&st)
		if got := Lines(board(map[string]Story{"stuck": st})); len(got) != 0 {
			t.Errorf("%s: Lines = %q, want none", name, got)
		}
	}
}

// If AgentNames kept an agent in another project's pane, a builder of the same name there would hide
// this project's failed step-up; if it dropped one in this project's pane, a running builder would get
// a resume. Either goes red.
func TestAgentNamesInOwnPanes(t *testing.T) {
	list := []byte(`{"result":{"agents":[{"name":"stuck","pane_id":"w1:p2"},{"name":"other","pane_id":"w9:p9"}]}}`)
	got, err := AgentNames(list, []string{"w1:p2"})
	if err != nil || !slices.Equal(got, []string{"stuck"}) {
		t.Errorf("AgentNames = %q, %v; want [stuck]", got, err)
	}
	if _, err := AgentNames([]byte("not json"), nil); err == nil {
		t.Error("AgentNames read no JSON as a list")
	}
}
