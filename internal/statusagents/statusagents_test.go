package statusagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readRunner answers ReadPane with text, or as cut, and keeps each read's pane and bound. Its other
// methods panic through the nil AgentRunner it embeds.
type readRunner struct {
	iface.AgentRunner
	text  string
	cut   bool
	panes []string
	bound []time.Duration
}

func (r *readRunner) ReadPane(pane string, bound time.Duration) (string, bool, error) {
	r.panes, r.bound = append(r.panes, pane), append(r.bound, bound)
	if r.cut {
		return "", true, os.ErrDeadlineExceeded
	}
	return r.text, false, nil
}

// at is a clock stopped at epoch seconds secs.
func at(secs int64) func() time.Time { return func() time.Time { return time.Unix(secs, 0) } }

// project writes a tab record folder whose record ta names each pane with its name, and returns an
// Input over it with the pane list holding each pane, every pane this project's, and no session list
// entries.
func project(t *testing.T, records string, agents string, live ...string) Input {
	t.Helper()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "ta"), []byte(records), 0o600); err != nil {
		t.Fatal(err)
	}
	ps := make([]string, len(live))
	own := map[string]bool{}
	for i, p := range live {
		ps[i] = `{"pane_id":"` + p + `"}`
		own[p] = true
	}
	return Input{
		State: state, Agents: `{"result":{"agents":[` + agents + `]}}`,
		Panes: `{"result":{"panes":[` + strings.Join(ps, ",") + `]}}`,
		Log:   filepath.Join(root, "agents.tsv"), Projects: filepath.Join(root, "projects"),
		Own: own, Sessions: "[]", HasList: true,
	}
}

// If the deadline stopped bounding a pane read, a status whose earlier reads used up its time would
// wait out a hung herdr for ReadSeconds more, past the report's deadline: the past-deadline row goes
// red with a read made. If a skipped or cut read stopped naming itself in the skip file, status's
// last line would not say why the row is short: the skip-file rows go red. If a read with no deadline
// were recorded, tidy-like callers would gain a skipped line for nothing.
func TestPaneReadKeepsTheDeadline(t *testing.T) {
	cases := []struct {
		name   string
		end    string
		cut    bool
		reads  int
		bound  time.Duration
		skips  int
		reason string
	}{
		{"no deadline", "", false, 1, 10 * time.Second, 0, "a read with no deadline takes ReadSeconds"},
		{"far deadline", "1000100", false, 1, 10 * time.Second, 0, "ReadSeconds when more is left"},
		{"near deadline", "1000002.5", false, 1, 2500 * time.Millisecond, 0, "the time left when it is less"},
		{"past deadline", "999999", false, 0, 0, 1, "no read past the deadline, and a skip line"},
		{"under a millisecond", "1000000.0005", false, 0, 0, 1, "no read with under minRead left"},
		{"cut under a deadline", "1000100", true, 1, 10 * time.Second, 1, "a cut read names itself"},
		{"cut with no deadline", "", true, 1, 10 * time.Second, 0, "a cut read with no deadline records nothing"},
		{"deadline no number", "soon", true, 1, 10 * time.Second, 0, "a deadline that is no number is none"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := project(t, "w:1 a\n", `{"pane_id":"w:1","name":"a","agent_status":"working"}`, "w:1")
			in.End, in.SkipFile = tc.end, filepath.Join(t.TempDir(), "skip")
			r := &readRunner{cut: tc.cut}
			if _, err := Report(Deps{Store: store.Files{}, Runner: r, Now: at(1000000)}, in); err != nil {
				t.Fatal(err)
			}
			if len(r.panes) != tc.reads || tc.reads == 1 && (r.panes[0] != "w:1" || r.bound[0] != tc.bound) {
				t.Errorf("%s: reads %v with bounds %v; want %d read(s) of w:1 bound %v", tc.reason, r.panes, r.bound, tc.reads, tc.bound)
			}
			data, _ := os.ReadFile(in.SkipFile)
			if got := strings.Repeat(SkipName+"\n", tc.skips); string(data) != got {
				t.Errorf("%s: skip file %q, want %q", tc.reason, data, got)
			}
		})
	}
}

// The quiet rows: without All they are counted and left out, with the hint; with it every row shows
// and the name column widens to the longest. If quiet rows showed without All, or the counts swapped,
// or the hint went missing, the first want goes red; if All hid them, the second does. If a pane read
// happened for an agent with no turn to read (retired), the read count goes red.
func TestReportHidesQuietRows(t *testing.T) {
	in := project(t, "w:1 a\nw:2 bb-done\nw:3 c\n",
		`{"pane_id":"w:1","name":"a","agent_status":"working"},{"pane_id":"w:2","name":"bb-done","agent_status":"idle"},`+
			`{"pane_id":"w:3","name":"c","agent_status":"done"}`, "w:1", "w:2", "w:3")
	r := &readRunner{}
	got, err := Report(Deps{Store: store.Files{}, Runner: r, Now: at(0)}, in)
	want := "Agents: 1 need a look or are working, 2 idle or done\n" +
		"  a  working  [pane w:1, workspace -, tab ta]\n" + AllHint
	if err != nil || got != want {
		t.Errorf("Report() = %q, %v; want %q", got, err, want)
	}
	in.All = true
	got, err = Report(Deps{Store: store.Files{}, Runner: r, Now: at(0)}, in)
	want = "Agents: 1 need a look or are working, 2 idle or done\n" +
		"  a        working  [pane w:1, workspace -, tab ta]\n" +
		"  bb-done  done (retired)  [pane w:2, workspace -, tab ta]\n" +
		"  c        idle: finished, or waiting for its next step  [pane w:3, workspace -, tab ta]\n"
	if err != nil || got != want {
		t.Errorf("Report(All) = %q, %v; want %q", got, err, want)
	}
	if len(r.panes) != 4 {
		t.Errorf("reads %v; want w:1 and w:3 read in each run, never the retired w:2", r.panes)
	}
}

// The lists status_report.py caught (NoList) against those it raised on (an error, so status stops):
// if the two swapped, a herdr that answers garbage would print rows from nothing, or a list herdr did
// not give would stop status. Each row names its case.
func TestReportOddLists(t *testing.T) {
	cases := []struct {
		name, agents, panes string
		noList              bool
	}{
		{"agents not JSON", `herdr: not a list`, `{"result":{"panes":[]}}`, true},
		{"agents with no result", `{}`, `{"result":{"panes":[]}}`, true},
		{"panes with no result.panes", `{"result":{"agents":[]}}`, `{"result":{}}`, true},
		{"a pane with no pane_id", `{"result":{"agents":[]}}`, `{"result":{"panes":[{}]}}`, true},
		{"agents a list", `[]`, `{"result":{"panes":[]}}`, false},
		{"agents null under result", `{"result":{"agents":null}}`, `{"result":{"panes":[]}}`, false},
		{"an agent that is no object", `{"result":{"agents":[1]}}`, `{"result":{"panes":[]}}`, false},
		{"a pane that is no object", `{"result":{"agents":[]}}`, `{"result":{"panes":["w:1"]}}`, false},
		{"an agent pane_id that is a list", `{"result":{"agents":[{"pane_id":["w:1"]}]}}`, `{"result":{"panes":[]}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := project(t, "w:1 a\n", "", "w:1")
			in.Agents, in.Panes = tc.agents, tc.panes
			got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in)
			if tc.noList && (err != nil || got != NoList) {
				t.Errorf("Report() = %q, %v; want NoList", got, err)
			}
			if !tc.noList && err == nil {
				t.Errorf("Report() = %q, nil; want an error", got)
			}
		})
	}
}

// Rows the Python raised on: if any of these drew a row, status would show a state it never had.
func TestReportOddRows(t *testing.T) {
	cases := []struct{ name, agent string }{
		{"a name that is no string", `{"pane_id":"w:1","name":5,"agent_status":"idle"}`},
		{"a status that is no string", `{"pane_id":"w:1","name":"a","agent_status":5}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := project(t, "w:1 a\n", tc.agent, "w:1")
			if got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in); err == nil {
				t.Errorf("Report() = %q, nil; want an error", got)
			}
		})
	}
	in := project(t, "w:1 a\n", "", "w:1")
	in.Own = nil
	if _, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in); err != ErrNoOwn {
		t.Errorf("Report() with no pane ids: %v; want ErrNoOwn", err)
	}
	in = project(t, "w:1 a\n", "", "w:1")
	in.HasList = false
	if _, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in); err != ErrNoSessions {
		t.Errorf("Report() with no session list: %v; want ErrNoSessions", err)
	}
}

// With no pane of this project's live, the section says none are open, and reads nothing.
func TestReportNoneOpen(t *testing.T) {
	in := project(t, "w:1 a\n", "", "w:2")
	in.Own = map[string]bool{"w:1": true}
	got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in)
	if err != nil || got != NoneOpen {
		t.Errorf("Report() = %q, %v; want NoneOpen", got, err)
	}
}

// If an agent whose pane waits out the usage limit is not usage-limit while its turn runs, or is once it is
// idle, status says a stopped agent works or a finished one is stopped: this goes red.
func TestReportUsageLimit(t *testing.T) {
	const waits = "⏺ Working on it.\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n"
	for status, want := range map[string]string{"working": stateUsage, "idle": whatIdle} {
		t.Run(status, func(t *testing.T) {
			in := project(t, "w:1 a\n", `{"pane_id":"w:1","name":"a","agent_status":"`+status+`"}`, "w:1")
			in.All = true
			got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{text: waits}, Now: at(0)}, in)
			if err != nil || !strings.Contains(got, "  a  "+want+"  [pane w:1") {
				t.Errorf("Report() = %q, %v; want a's row to read %q", got, err, want)
			}
		})
	}
}

// betweenLog writes session sid's log under in.Projects: a background Bash call of command launched,
// then the turn's end.
func betweenLog(t *testing.T, in Input, sid, command string) {
	t.Helper()
	dir := filepath.Join(in.Projects, "p")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"` + command +
		`","run_in_background":true}}]}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"started"}]},"toolUseResult":{"backgroundTaskId":"b1"}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, sid+".jsonl"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A busy session that herdr reads done, its turn ended with only its own swarm.sh watch live, is idle,
// between turns (issue 1502). If statusagents stopped asking bgtasks.Between, the first row goes red as
// working. If it read agents.tsv's session where herdr names a newer one with a make test live, or read
// past the report's deadline without saying so, the other rows go red.
func TestReportBetweenTurns(t *testing.T) {
	for _, tc := range []struct {
		name, herdrSession, end, want, skips string
	}{
		{"only its swarm.sh watch live", "", "", whatBetween, ""},
		{"herdr names a session with a make test live", `,"agent_session":{"value":"s2"}`, "", "working", ""},
		{"past the report's deadline", "", "1", "working", BetweenSkipName + "\n" + SkipName + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := project(t, "w:1 c\n", `{"pane_id":"w:1","name":"c","agent_status":"done"`+tc.herdrSession+`}`, "w:1")
			if err := os.WriteFile(in.Log, []byte("2026-12-09\tconduct\tc\tclaude\topus\thigh\ts1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			in.Sessions, in.All, in.End = `[{"sessionId":"s1","status":"busy"}]`, true, tc.end
			in.SkipFile = filepath.Join(t.TempDir(), "skip")
			betweenLog(t, in, "s1", "swarm.sh watch --epic e")
			betweenLog(t, in, "s2", "make test")
			got, err := Report(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(1000000)}, in)
			if err != nil || !strings.Contains(got, "  c  "+tc.want+"  [pane w:1") {
				t.Errorf("Report() = %q, %v; want c's row to read %q", got, err, tc.want)
			}
			if data, _ := os.ReadFile(in.SkipFile); string(data) != tc.skips {
				t.Errorf("skip file %q, want %q", data, tc.skips)
			}
		})
	}
}
