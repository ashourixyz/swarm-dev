package upgradestate_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/upgradeclosed"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// stateBound is the bound the cases were recorded under: UPGRADE_READ_MS=1000.
const stateBound = time.Second

// The session log lines the recorder wrote: one that ended its turn and one that waits on a tool.
const (
	stateEnded = `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn"}}` + "\n"
	stateBusy  = `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"tool_use"}}` + "\n"
)

// stateCase is one case of testdata/state.json, recorded from bin/lib/lifecycle.sh's upgrade_state,
// upgrade_sid, upgrade_session and upgrade_herdr_status for agent a in pane w:1. A list left out
// (nil) is a read that fails; one named in Hang is a read the bound cut off.
type stateCase struct {
	ID     string            `json:"id"`
	Agents []string          `json:"agents"` // "<role> <name> <kind> <session>"
	Round  *string           `json:"round"`  // UPGRADE_HERDR
	Herdr  *string           `json:"herdr"`
	Claude *string           `json:"claude"`
	Pane   *string           `json:"pane"`
	Hang   []string          `json:"hang"`
	Resume map[string]string `json:"resume"` // a recorded session to the one its resume command resumes
	Logs   map[string]string `json:"logs"`   // a session to its log's end, ended or busy
	Want   struct {
		Sid, Session, State, Stderr string
		HerdrStatus                 string `json:"herdr_status"`
	} `json:"want"`
}

// stateEq fails t, going on, when got is not want.
func stateEq[T comparable](t *testing.T, want, got T, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: want %#v, got %#v", what, want, got)
	}
}

// stateMust stops t on err.
func stateMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func stateCases(t *testing.T) []stateCase {
	t.Helper()
	data, err := os.ReadFile("testdata/state.json")
	stateMust(t, err)
	var cs []stateCase
	stateMust(t, json.Unmarshal(data, &cs))
	if len(cs) == 0 {
		t.Fatal("testdata/state.json holds no case")
	}
	return cs
}

// stateScene is a case's files and reads, with the herdr reads it made counted.
type stateScene struct {
	deps   upgradestate.Deps
	stderr *strings.Builder
	reads  *int
	dir    string
}

// read is the case's answer for one read: ErrCut when it hangs, a failure when its text is nil.
func (c stateCase) read(name string, text *string) ([]byte, error) {
	if slices.Contains(c.Hang, name) {
		return nil, upgradestate.ErrCut
	}
	if text == nil {
		return nil, errors.New("exit 1")
	}
	return []byte(*text), nil
}

func newStateScene(t *testing.T, c stateCase) stateScene {
	t.Helper()
	dir := t.TempDir()
	s := stateScene{stderr: &strings.Builder{}, reads: new(int), dir: dir}
	var tsv strings.Builder
	for _, r := range c.Agents {
		f := strings.Fields(r)
		tsv.WriteString("2026-12-24\t" + f[0] + "\t" + f[1] + "\t" + f[2] + "\tsonnet\thigh\t" + f[3] + "\n")
	}
	resume := filepath.Join(dir, "resume")
	stateWrite(t, filepath.Join(dir, "agents.tsv"), tsv.String())
	for rec, cur := range c.Resume {
		stateWrite(t, filepath.Join(resume, rec+".argv"), "python3\n-I\n"+resume+"/"+rec+".py\nclaude\n--resume\n"+cur+"\n")
	}
	for sid, end := range c.Logs {
		line := stateBusy
		if end == "ended" {
			line = stateEnded
		}
		stateWrite(t, filepath.Join(dir, "projects", "x", sid+".jsonl"), line)
	}
	s.deps = upgradestate.Deps{
		Store: store.Files{}, AgentsLog: filepath.Join(dir, "agents.tsv"), ResumeDir: resume,
		Projects: filepath.Join(dir, "projects"), Bound: stateBound, Stderr: s.stderr,
		ReadHerdr: func(b time.Duration) ([]byte, error) {
			*s.reads++
			stateEq(t, stateBound, b, "herdr's read gets the bound")
			return c.read("herdr", c.Herdr)
		},
		ReadClaude: func(b time.Duration) ([]byte, error) {
			stateEq(t, stateBound, b, "claude's read gets the bound")
			return c.read("claude", c.Claude)
		},
		ReadPane: func(pane string, b time.Duration) (string, error) {
			stateEq(t, "w:1", pane, "the pane read")
			stateEq(t, stateBound, b, "the pane's read gets the bound")
			out, err := c.read("pane", c.Pane)
			return string(out), err
		},
	}
	if c.Round != nil {
		s.deps.Herdr = []byte(*c.Round)
	}
	return s
}

func stateWrite(t *testing.T, path, text string) {
	t.Helper()
	stateMust(t, os.MkdirAll(filepath.Dir(path), 0o700))
	stateMust(t, os.WriteFile(path, []byte(text), 0o600))
}

// TestStateRecorded holds each answer to the bash's: Sid, Session over that sid, State with what it
// printed on stderr, and HerdrStatus.
func TestStateRecorded(t *testing.T) {
	for _, c := range stateCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			s := newStateScene(t, c)
			sid := s.deps.Sid("a", "w:1")
			stateEq(t, c.Want.Sid, sid, "sid")
			stateEq(t, c.Want.Session, s.deps.Session("a", sid), "session")
			stateEq(t, c.Want.HerdrStatus, s.deps.HerdrStatus("w:1"), "herdr status")
			s.stderr.Reset()
			stateEq(t, c.Want.State, s.deps.State("a", "w:1"), "state")
			stateEq(t, c.Want.Stderr, s.stderr.String(), "stderr")
		})
	}
}

// TestStateSidMatchesClosed holds Sid to internal/upgradeclosed's closed check for every recorded
// case: given Claude Code's empty list, the check reads each agent gone, with its marker's session
// Sid's answer, else agents.tsv's, and does not list one with neither. The check cannot tell a Sid of
// "" from one equal to agents.tsv's, so the /clear differs rule is TestStateRecorded's to hold.
func TestStateSidMatchesClosed(t *testing.T) {
	for _, c := range stateCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			s := newStateScene(t, c)
			herdr := s.deps.Herdr
			if len(herdr) == 0 {
				herdr, _ = c.read("herdr", c.Herdr)
			}
			in := upgradeclosed.Input{
				AgentsLog: s.deps.AgentsLog, ResumeDir: s.deps.ResumeDir, StateDir: filepath.Join(s.dir, "state"),
				List: filepath.Join(s.dir, "list"), Herdr: filepath.Join(s.dir, "herdr.json"), Claude: filepath.Join(s.dir, "claude.json"),
			}
			stateWrite(t, in.List, "a\tw:1\tcode\told\n")
			stateWrite(t, in.Herdr, string(herdr))
			stateWrite(t, in.Claude, "[]")
			stateMust(t, os.MkdirAll(in.StateDir, 0o700))
			closed, err := upgradeclosed.Check(store.Files{}, in)
			stateMust(t, err)
			want := s.deps.Sid("a", "w:1")
			if want == "" && len(c.Agents) > 0 && strings.Fields(c.Agents[0])[2] == "claude" {
				want = strings.Fields(c.Agents[0])[3]
			}
			var got string
			if len(closed) > 0 {
				got = closed[0].Session
			}
			stateEq(t, want, got, "the closed check's session")
		})
	}
}

// TestStateHerdrReads holds the herdr reads: Sid reads herdr's list once with no round's copy and never
// with one, and State's herdr status for an agent no session answers for is a fresh read even then.
func TestStateHerdrReads(t *testing.T) {
	list := `{"result":{"agents":[{"pane_id":"w:1","agent_status":"idle","agent_session":{"value":"s1"}}]}}`
	c := stateCase{Herdr: &list, Claude: new(string)}
	s := newStateScene(t, c)
	stateEq(t, "s1", s.deps.Sid("a", "w:1"), "sid from the read")
	stateEq(t, 1, *s.reads, "no round's copy: one read")

	round := `{"result":{"agents":[{"pane_id":"w:1","agent_status":"working","agent_session":{"value":"s2"}}]}}`
	s = newStateScene(t, c)
	s.deps.Herdr = []byte(round)
	stateEq(t, "s2", s.deps.Sid("a", "w:1"), "sid from the round")
	stateEq(t, 0, *s.reads, "the round's copy: no read")

	working := `{"result":{"agents":[{"pane_id":"w:1","agent_status":"working"}]}}`
	idle := `{"result":{"agents":[{"pane_id":"w:1","agent_status":"idle"}]}}`
	s = newStateScene(t, stateCase{Herdr: &idle, Claude: new(string)})
	s.deps.Herdr = []byte(working)
	stateEq(t, upgradestate.StateIdle, s.deps.State("a", "w:1"), "herdr's fresh idle, never the round's working")
	stateEq(t, 1, *s.reads, "one fresh read for the status")
}

// TestStateSaid holds the bound as the cut lines say it.
func TestStateSaid(t *testing.T) {
	stateEq(t, "20s", upgradestate.Said(20*time.Second), "said")
	stateEq(t, "2.500s", upgradestate.Said(2500*time.Millisecond), "said")
	stateEq(t, "1.001s", upgradestate.Said(1001*time.Millisecond), "said")
}
