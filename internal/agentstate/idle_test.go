package agentstate

import (
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// idleResume is a resume file as start_agent writes it: one arg a line, the pane's session after
// --resume, an arg with spaces, and a last line with no LF, which the hook's read loop drops.
const idleResume = "claude\n--resume\nsess-1\n--name\nbuild one\n--resume\nlater\nno-lf"

const (
	idlePane = "pane-7"
	idleSeq  = 1765000000123456789
)

// idleStop is the hook's input for a Stop in session id, with any more JSON fields after it.
func idleStop(id string) []byte {
	return []byte(`{"session_id": "` + id + `", "hook_event_name": "Stop"}`)
}

// Each case goes red when Report drops the rule it names: the Fails check, the empty-id check, the
// /clear hand-offs to the sh path, the pane's-session check, the sed rule for the pane's session
// (first --resume, the line after it), release's hand-off, the state switch, or the read loop that
// keeps each LF-ended line whole and drops the last one with no LF.
func TestReportAsTheHookReports(t *testing.T) {
	report := func(state string) Result {
		return Result{Kind: Herdr, Args: []string{"report-agent", "--source", "swarm", "--agent", "claude",
			"--state", state, "--seq", "1765000000123456789", "--agent-session-id", "sess-1", idlePane, "--",
			"claude", "--resume", "sess-1", "--name", "build one", "--resume", "later"}}
	}
	for _, c := range []struct {
		name   string
		input  []byte
		resume string
		state  string
		want   Result
	}{
		{"a Stop in the pane's own session reports idle", idleStop("sess-1"), idleResume, StateIdle, report(StateIdle)},
		{"working reports working", idleStop("sess-1"), idleResume, StateWorking, report(StateWorking)},
		{"blocked reports blocked", idleStop("sess-1"), idleResume, StateBlocked, report(StateBlocked)},
		{"the id as read -r trims it", idleStop(` \tsess-1\t `), idleResume, StateIdle, report(StateIdle)},
		{"a nested session reports nothing", idleStop("nested-9"), idleResume, StateIdle, Result{Kind: Nothing}},
		{"the second --resume's session is not the pane's", idleStop("later"), idleResume, StateIdle, Result{Kind: Nothing}},
		{"no session_id reports nothing", []byte(`{"hook_event_name": "Stop"}`), idleResume, StateIdle, Result{Kind: Nothing}},
		{"no session_id reports nothing where the pane has no session either",
			[]byte(`{"hook_event_name": "Stop"}`), "claude\n--resume\n", StateIdle, Result{Kind: Nothing}},
		{"input that is not JSON reports nothing", []byte(`not json`), idleResume, StateIdle, Result{Kind: Nothing}},
		{"a reason python3 cannot print reports nothing",
			[]byte(`{"session_id": "sess-1", "hook_event_name": "Stop", "reason": "\ud800"}`), idleResume, StateIdle, Result{Kind: Nothing}},
		{"a SessionStart clear goes to the sh path",
			[]byte(`{"session_id": "new-2", "hook_event_name": "SessionStart", "source": "clear"}`), idleResume, StateIdle, Result{Kind: Shell}},
		{"a SessionEnd clear goes to the sh path",
			[]byte(`{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "clear"}`), idleResume, StateRelease, Result{Kind: Shell}},
		{"a SessionEnd clear in another session goes to the sh path too",
			[]byte(`{"session_id": "nested-9", "hook_event_name": "SessionEnd", "reason": "clear"}`), idleResume, StateRelease, Result{Kind: Shell}},
		{"a SessionStart resume in the pane's session reports",
			[]byte(`{"session_id": "sess-1", "hook_event_name": "SessionStart", "source": "resume"}`), idleResume, StateIdle, report(StateIdle)},
		{"release goes to the sh path",
			[]byte(`{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "logout"}`), idleResume, StateRelease, Result{Kind: Shell}},
		{"release in a nested session reports nothing",
			[]byte(`{"session_id": "nested-9", "hook_event_name": "SessionEnd", "reason": "logout"}`), idleResume, StateRelease, Result{Kind: Nothing}},
		{"any other state reports nothing", idleStop("sess-1"), idleResume, "done", Result{Kind: Nothing}},
		{"a resume file with no --resume reports nothing", idleStop("sess-1"), "claude\n--name\nsess-1\n", StateIdle, Result{Kind: Nothing}},
		{"--resume as the last line names no session", idleStop("sess-1"), "claude\n--resume\n", StateIdle, Result{Kind: Nothing}},
		{"sed reads an unterminated last line as the session", idleStop("sess-1"), "claude\n--resume\nsess-1", StateIdle,
			Result{Kind: Herdr, Args: []string{"report-agent", "--source", "swarm", "--agent", "claude", "--state", StateIdle,
				"--seq", "1765000000123456789", "--agent-session-id", "sess-1", idlePane, "--", "claude", "--resume"}}},
	} {
		got := Report(Input{Fields: hookinput.Fields(c.input), Resume: c.resume, Pane: idlePane, State: c.state, Seq: idleSeq})
		if got.Kind != c.want.Kind || !slices.Equal(got.Args, c.want.Args) {
			t.Errorf("%s: got %v %q, want %v %q", c.name, got.Kind, got.Args, c.want.Kind, c.want.Args)
		}
	}
}
