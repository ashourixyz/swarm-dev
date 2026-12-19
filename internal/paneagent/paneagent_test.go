package paneagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// paneagentCase is one pane w4N:p2: its tab record in the tab file named tab, agents.tsv, herdr's agent
// list, and the name Name gives for each role.
type paneagentCase struct {
	name, pane, tab, record, log, list string
	conduct, review                    string
}

// The lines agents.tsv and herdr hold for a running conductor and review agent, in the form a live
// project has them: start_conductor records its pane as "conductor", with role conduct.
const (
	paneagentConductLog = "2026-12-18\tconduct\tconduct-port-tell\tclaude\topus\thigh\t0baca558-a5cb-449b-ade3-2efa4d261b55\n"
	paneagentReviewLog  = "2026-12-18\treview\treview-tell-switch\tclaude\topus\thigh\t181e56fc-b2ba-484e-b4ee-8d642c59eca1\n"
)

func paneagentList(name, pane string) string {
	return `{"result":{"agents":[{"name":null,"pane_id":"w1:p1"},{"name":"` + name + `","pane_id":"` + pane + `"}]}}`
}

func paneagentWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func paneagentPane(t *testing.T, tc paneagentCase) Pane {
	t.Helper()
	p := t.TempDir()
	paneagentWrite(t, p+"/.swarm/state/"+tc.tab, tc.record)
	paneagentWrite(t, p+"/.swarm/agents.tsv", tc.log)
	return Pane{Store: store.Files{}, ID: tc.pane, State: p + "/.swarm/state", AgentsLog: p + "/.swarm/agents.tsv",
		Conductors: agentnames.Conductors{Board: p + "/docs", Backlog: "conduct-backlog-p-6a676f"},
		Cut:        func(n string) string { return agentnames.Cut(n, 32) }}
}

// If the role check goes, the builders named conduct-x and review-x are taken for a conductor and a
// review agent; without the retired check, the retired names are; without herdr's, the stale records are.
func TestNameIsTheExactRecord(t *testing.T) {
	const me = "w4N:p2"
	cases := []paneagentCase{
		{"a conductor", me, "port-tell", me + " conductor\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "conduct-port-tell", ""},
		{"a conductor in its epic's second tab", me, "port-tell-2", me + " conductor\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "conduct-port-tell", ""},
		{"a conductor whose name herdr holds cut", me, "port-tell-with-a-name-past-the-limit", me + " conductor\n",
			"2026-12-18\tconduct\tconduct-port-tell-with-a-name-pa\tclaude\n", paneagentList("conduct-port-tell-with-a-name-pa", me), "conduct-port-tell-with-a-name-past-the-limit", ""},
		{"the backlog's conductor", me, "conduct-backlog-p-6a676f", me + " conductor\n",
			"2026-12-18\tconduct\tconduct-backlog-p-6a676f\tclaude\n", paneagentList("conduct-backlog-p-6a676f", me), "conduct-backlog-p-6a676f", ""},
		{"a conductor recorded by its own name", me, "tab", me + " conduct-port-tell\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "conduct-port-tell", ""},
		{"a review agent", me, "tell-switch", "w4N:p1 tell-switch\n" + me + " review-tell-switch\n", paneagentReviewLog, paneagentList("review-tell-switch", me), "", "review-tell-switch"},
		{"a builder named conduct-x", me, "conduct-x", me + " conduct-x\n", "2026-12-17\tconduct\tconduct-x\tclaude\n2026-12-18\tcode\tconduct-x\tclaude\n", paneagentList("conduct-x", me), "", ""},
		{"a builder named review-x", me, "review-x", me + " review-x\n", "2026-12-17\treview\treview-x\tclaude\n2026-12-18\tcode\treview-x\tclaude\n", paneagentList("review-x", me), "", ""},
		{"a retired conductor", me, "port-tell", me + " conduct-port-tell-done\n", "2026-12-18\tconduct\tconduct-port-tell-done\tclaude\n", paneagentList("conduct-port-tell-done", me), "", ""},
		{"a retired review agent", me, "tell-switch", me + " review-tell-switch-done2\n", "2026-12-18\treview\treview-tell-switch-done2\tclaude\n", paneagentList("review-tell-switch-done2", me), "", ""},
		{"a conductor's stale record, its name in another pane", me, "port-tell", me + " conductor\n", paneagentConductLog, paneagentList("conduct-port-tell", "w4N:p9"), "", ""},
		{"a review agent's stale record, its pane another agent's", me, "tell-switch", me + " review-tell-switch\n", paneagentReviewLog, paneagentList("other", me), "", ""},
		{"another project's pane", me, "port-tell", "w1:p9 conductor\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "", ""},
		{"a pane two records name", me, "port-tell", me + " conductor\n" + me + " s\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "", ""},
		{"a record still being written", me, "port-tell.tmp", me + " conduct-port-tell\n", paneagentConductLog, paneagentList("conduct-port-tell", me), "", ""},
		{"no pane", "", "port-tell", me + " conductor\n", paneagentConductLog, paneagentList("conduct-port-tell", ""), "", ""},
		{"herdr unable to list", me, "port-tell", me + " conductor\n", paneagentConductLog, "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := paneagentPane(t, tc)
			list := func() []byte { return []byte(tc.list) }
			if got := p.Name(Conduct, list); got != tc.conduct {
				t.Errorf("Name(conduct) = %q, want %q", got, tc.conduct)
			}
			if got := p.Name(Review, list); got != tc.review {
				t.Errorf("Name(review) = %q, want %q", got, tc.review)
			}
		})
	}
}

// The lead's pane is in no record, so telling it from an agent asks herdr nothing.
func TestNameAsksHerdrOnlyForARecordedAgent(t *testing.T) {
	p := paneagentPane(t, paneagentCase{pane: "w1:p1", tab: "port-tell", record: "w4N:p2 conductor\n", log: paneagentConductLog})
	asked := false
	list := func() []byte { asked = true; return nil }
	if got := p.Name(Conduct, list) + p.Name(Review, list); got != "" || asked {
		t.Errorf("Name for the lead's pane = %q, herdr asked = %v; want none and no read", got, asked)
	}
}
