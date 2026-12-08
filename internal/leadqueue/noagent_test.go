package leadqueue

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zone, wherever the test runs

	"github.com/redscaresu/swarm-dev/internal/report"
)

// noAgentRecordedZone is the TZ python3 ran under when testdata/noagent.json was recorded.
const noAgentRecordedZone = "America/New_York"

// noAgentCase is one case of testdata/noagent.json: the section's inputs, what the Python's board
// reads answered for each slug, and the no-agent lines it printed or the error it raised.
type noAgentCase struct {
	Name, Since, Until string
	Stop               float64
	Starts, Kinds      []string
	NameMax            string `json:"name_max"`
	Rows               [][]string
	Stories            []string
	Alert              map[string]bool
	Epic               map[string]string
	Lines              []string
	Error              string
}

// noAgentStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var noAgentStoryCases = []string{
	"a failed review-agent start while the builder runs", "upgrades naming -, backlog and an epic",
	"a failed step-up then step-up:failed", "a reopen then a start", "a story named review-x",
	"a limit of 20", "a limit that is no number", "a wake with nothing waiting",
}

// noAgentFakeBoard answers the board reads from what the Python's own readers answered.
type noAgentFakeBoard struct{ c noAgentCase }

func (b noAgentFakeBoard) AlertWaiting(slug string, kinds []string) (bool, error) {
	if !slices.Equal(kinds, b.c.Kinds) {
		return false, fmt.Errorf("AlertWaiting(%q) got kinds %q, want %q", slug, kinds, b.c.Kinds)
	}
	v, ok := b.c.Alert[slug]
	if !ok {
		return false, fmt.Errorf("AlertWaiting(%q): no answer recorded", slug)
	}
	return v, nil
}

func (b noAgentFakeBoard) StoryEpic(slug string) (string, error) {
	v, ok := b.c.Epic[slug]
	if !ok {
		return "", fmt.Errorf("StoryEpic(%q): no answer recorded", slug)
	}
	return v, nil
}

func (b noAgentFakeBoard) Stories() ([]string, error) { return b.c.Stories, nil }

// noAgentFakeName is agent_name cut to limit, for limits up to report.AgentNameMax, which
// report.AgentName already cuts to; lq-switch passes report.AgentNameCut.
func noAgentFakeName(s string, limit int) string {
	if limit < 0 || limit > report.AgentNameMax {
		panic(fmt.Sprintf("noAgentFakeName: limit %d is past what the fake cuts", limit))
	}
	n := report.AgentName(s)
	return n[:min(len(n), limit)]
}

func noAgentLoad(t *testing.T) []noAgentCase {
	t.Helper()
	b, err := os.ReadFile("testdata/noagent.json")
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Recorded struct{ Python, TZ string }
		Cases    []noAgentCase
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != noAgentRecordedZone {
		t.Fatalf("noagent.json was recorded under TZ=%s, want %s", r.Recorded.TZ, noAgentRecordedZone)
	}
	zone, err := time.LoadLocation(noAgentRecordedZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r.Cases
}

// TestNoAgentMatchesPython goes red if the no-agent table prints a line, or fails with a text, other
// than flow_lead_queue.py did over the same rows: a story named review-x taken for x's review agent,
// an upgrade that clears a step-up-failed item, a failed start that opens an item while its builder
// runs, a limit read other than int() reads it.
func TestNoAgentMatchesPython(t *testing.T) {
	cases := noAgentLoad(t)
	var names []string
	for _, c := range cases {
		names = append(names, c.Name)
		t.Run(c.Name, func(t *testing.T) {
			lines, err := NoAgent(NoAgentInput{
				Rows: c.Rows, Starts: c.Starts, NameMax: c.NameMax, Kinds: c.Kinds,
				Since: c.Since, Until: c.Until, Stop: c.Stop,
				Board: noAgentFakeBoard{c}, Name: noAgentFakeName,
			})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.Error {
				t.Fatalf("error %q, want Python's %q", got, c.Error)
			}
			if !slices.Equal(lines, c.Lines) {
				t.Errorf("lines\n%q\nwant Python's\n%q", lines, c.Lines)
			}
		})
	}
	for _, want := range noAgentStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("noagent.json has no case %q", want)
		}
	}
}
