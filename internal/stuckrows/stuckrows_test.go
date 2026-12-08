package stuckrows

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// fxPanes is own_panes' output every case hands the program, split on spaces, a tab and a newline.
const fxPanes = "w1:p1 w1:p2\tw1:p3\nw1:p4 w1:p5 w1-p6"

// fxRoles is CO_WRITER_ROLES.
const fxRoles = "hld epic"

// fxAgents is agents.tsv: s1 to s5 each have work at epoch 100 to 500, s0 is work at epoch 0, which
// the key reads as none, and "-" has no log. ag2's earlier line is replaced by its later one. The
// short line names no agent.
const fxAgents = "2026-12-01\tcode\tag1\tclaude\topus\thigh\ts1\n" +
	"2026-12-01\tcode\tag2\tclaude\topus\thigh\ts9\n" +
	"2026-12-01\tcode\tag2\tclaude\topus\thigh\ts2\r\n" +
	"2026-12-01\thld\tag3\tclaude\topus\thigh\ts3\n" +
	"2026-12-01\tcode\tag4\tcodex\tgpt\thigh\t-\n" +
	"2026-12-01\tcode\tag5\tclaude\topus\thigh\ts0\n" +
	"2026-12-01\tcode\tshort\n"

// fxWork is each session's newest own work in its main log, as the entry's Work gives it.
var fxWork = map[string]int64{"s0": 0, "s1": 100, "s2": 200, "s3": 300, "s5": 500}

// fixture is one run of the program. Each want is what prompt_lines' inline Python printed for the
// same list, agents.tsv and stuck record, with logs dated as fxWork.
type fixture struct {
	name   string
	agents string // herdr's agent list
	stuck  string // LEAD_STUCK's bytes; "" for none
	rows   []string
	err    bool
}

// list is herdr's agent list of the agents given as name, pane and status triples; a status of "" is
// an agent listed with none.
func list(triples ...string) string {
	var a []string
	for i := 0; i+2 < len(triples); i += 3 {
		s := `"name": "` + triples[i] + `", "pane_id": "` + triples[i+1] + `"`
		if triples[i+2] != "" {
			s += `, "agent_status": "` + triples[i+2] + `"`
		}
		a = append(a, "{"+s+"}")
	}
	return `{"result": {"agents": [` + strings.Join(a, ", ") + `]}}`
}

// line is one printed row.
func line(name, pane, key string) string { return name + "\t" + pane + "\t" + key }

var fixtures = []fixture{
	{
		// If the status, the work or the main-log-only rule changes, the keys change.
		name:   "a blocked, an idle and a done agent, each keyed by its status and its main log's work",
		agents: list("ag1", "w1:p1", "blocked", "ag2", "w1:p2", "idle", "ag5", "w1:p5", "done"),
		rows:   []string{line("ag1", "w1:p1", "blocked:100"), line("ag2", "w1:p2", "idle:200"), line("ag5", "w1:p5", "done:-")},
	},
	{
		// If a filter goes, its agent comes back as a row.
		name: "a retired agent, a co-writer, another project's pane and names or panes of the wrong form are no row",
		agents: list("ag1-done", "w1:p1", "idle", "ag1-done2", "w1:p1", "idle", "ag3", "w1:p3", "blocked",
			"ag1", "w9:p9", "idle", "Ag1", "w1:p1", "idle", "ag1", "w1-p6", "idle", "", "w1:p1", "idle"),
	},
	{
		// If carry is lost, a working agent in manual mode loses its record; if it spreads, any working one keeps it.
		name:   "a working agent whose last read found manual mode is carried at its read time, another working one is not",
		agents: list("ag1", "w1:p1", "working", "ag2", "w1:p2", "working", "ag4", "w1:p4", ""),
		stuck:  "ag1\tw1:p1\tidle:100\tmanual\t50\nag2\tw1:p2\tidle:200\t-\t40\n",
		rows:   []string{line("ag1", "w1:p1", "carry")},
	},
	{
		// If the order reverses, the agent read last goes first and the budget starves the others.
		name:   "rows go oldest read first, never read as 0, and keep herdr's order on a tie",
		agents: list("ag1", "w1:p1", "idle", "ag2", "w1:p2", "idle", "ag4", "w1:p4", "idle", "ag5", "w1:p5", "idle"),
		stuck:  "ag1\tw1:p1\tidle:100\t-\t0300\nag2\tw1:p2\tidle:200\t-\t99999999999999999999\nag5\tw1:p5\tidle:-\t-\t300\tx\nbad\tline\n",
		rows:   []string{line("ag4", "w1:p4", "idle:-"), line("ag1", "w1:p1", "idle:100"), line("ag5", "w1:p5", "idle:-"), line("ag2", "w1:p2", "idle:200")},
	},
	{
		// If a stuck line with a read time that is no number counts, its agent sorts out of place.
		name:   "a stuck line whose read time is not digits, or of the wrong length, is passed over",
		agents: list("ag1", "w1:p1", "idle", "ag2", "w1:p2", "idle"),
		stuck:  "ag1\tw1:p1\tidle:100\t-\t-5\nag2\tw1:p2\tidle:200\t-\t9\t1\t2\n",
		rows:   []string{line("ag1", "w1:p1", "idle:100"), line("ag2", "w1:p2", "idle:200")},
	},
	{
		name:   "an agent list that is not JSON fails",
		agents: "not json",
		err:    true,
	},
	{
		name:   "an agent that is not an object fails",
		agents: `{"result": {"agents": ["x"]}}`,
		err:    true,
	},
	{
		name:   "a pane_id that is a list fails, in any pane",
		agents: `{"result": {"agents": [{"name": "ag1", "pane_id": ["w1:p1"]}]}}`,
		err:    true,
	},
	{
		name:   "a name that is no string fails in one of this project's panes",
		agents: `{"result": {"agents": [{"name": 5, "pane_id": "w1:p1", "agent_status": "idle"}]}}`,
		err:    true,
	},
	{
		name:   "a name that is no string in another project's pane is passed over, and a falsy one is no name",
		agents: `{"result": {"agents": [{"name": 5, "pane_id": "w9:p9"}, {"name": 0, "pane_id": "w1:p1", "agent_status": "idle"}]}}`,
	},
	{
		name:   "agents that are an empty object are none",
		agents: `{"result": {"agents": {}}}`,
	},
	{
		name:   "agents that are a number fail",
		agents: `{"result": {"agents": 3}}`,
		err:    true,
	},
}

// TestRows runs each fixture through Rows.
func TestRows(t *testing.T) {
	work := func(session string) (int64, bool) {
		w, ok := fxWork[session]
		return w, ok
	}
	for _, fx := range fixtures {
		t.Run(fx.name, func(t *testing.T) {
			in := Input{Agents: []byte(fx.agents), Own: fxPanes, Roles: fxRoles, AgentsLog: []byte(fxAgents), Work: work}
			if fx.stuck != "" {
				in.Stuck = []byte(fx.stuck)
			}
			rows, err := Rows(in)
			if fx.err {
				if !errors.Is(err, ErrList) || rows != nil {
					t.Fatalf("Rows = %q, %v; want no rows and ErrList", rows, err)
				}
				return
			}
			if err != nil || !slices.Equal(rows, fx.rows) {
				t.Fatalf("Rows =\n%q, %v; want\n%q", rows, err, fx.rows)
			}
		})
	}
}
