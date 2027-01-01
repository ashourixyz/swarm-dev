package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/intervene"
)

// flowIncidentsTestLine is an incident line as `swarm.sh intervene <kind> <cause>` writes it, mid-window.
func flowIncidentsTestLine(kind, cause string) []string {
	return []string{"2026-12-10T12:00:00Z", "incident", "-", "-", kind + ": a line ~~ cause=" + cause}
}

// TestFlowIncidentsCountsWhatInterveneAccepts gives the section one incident for each intervene.Kinds
// kind with each intervene.Causes cause, and one false-stall incident of a kind intervene does not
// accept. Each listed (kind, cause) counts once, and the false stalls are exactly the listed kinds'
// false-stall lines: so flow counts what intervene accepts, from intervene's one copy of the lists.
func TestFlowIncidentsCountsWhatInterveneAccepts(t *testing.T) {
	var lines [][]string
	for _, k := range intervene.Kinds {
		for _, c := range intervene.Causes {
			lines = append(lines, flowIncidentsTestLine(k, c))
		}
	}
	lines = append(lines, flowIncidentsTestLine("lead-typo", intervene.FalseStall))
	got, err := flowIncidentsCount(lines, map[string]string{}, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range intervene.Kinds {
		// Noon UTC is 2026-12-10 in every zone from -12 to +11.
		if n := got.counts[[2]string{"2026-12-10", k}]; n != len(intervene.Causes) {
			t.Errorf("kind %s counts %d incidents, want %d: one per intervene.Causes cause", k, n, len(intervene.Causes))
		}
		for _, c := range intervene.Causes {
			if n := got.causes[[2]string{k, c}]; n != 1 {
				t.Errorf("kind %s cause %s counts %d incidents, want 1", k, c, n)
			}
		}
	}
	if got.falseStall != len(intervene.Kinds) {
		t.Errorf("false stalls by cause = %d, want %d: one per intervene.Kinds kind, none for lead-typo", got.falseStall, len(intervene.Kinds))
	}
}

// flowIncidentsTestEvent is an events.tsv line at noon UTC on day.
func flowIncidentsTestEvent(day, command, target, outcome string) string {
	return day + "T12:00:00Z\t" + command + "\t" + target + "\tw:1\t" + outcome
}

// The section's whole text over two days of incidents: a count per day and kind inside the window, the
// stops under the epic of the story they are of, a count per kind and cause with - for none, each stalled
// incident and stalled step-up with its inputs as written and - for one not measured, and the false
// stalls. The line before the window, the merge, the line whose time does not read and the step-ups that
// are no stall count nowhere. The api-error's agent is e1's review agent, its name cut and retired to
// -done. If a - prints as 0, which would read as measured and quiet, this goes red.
func TestFlowIncidentsText(t *testing.T) {
	saved := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = saved })
	const first, second, story = "2026-10-02", "2026-10-03", "a-story-slug-of-thirty-chars-x"
	incident := func(day, outcome string) string { return flowIncidentsTestEvent(day, "incident", "s", outcome) }
	events := strings.Join([]string{
		incident("2026-10-01", "wait-timeout: busy"),
		incident(first, "wait-timeout: busy"),
		incident(first, "wait-timeout: unknown ~~ cause=false-stall"),
		incident(first, "login: Login expired"),
		incident(second, "login: Login expired"),
		incident(second, "codex-limit: usage limit"),
		incident(second, "codex-limit: usage limit"),
		flowIncidentsTestEvent(second, "merge", "s", "ok"),
		"bad\tincident\ts\tw:1\tlogin: x",
		incident(first, "lead-hand: a line ~~ cause=false-stall"),
		incident(second, "user-caught: a line ~~ cause=review-rounds"),
		flowIncidentsTestEvent(first, "incident", ("review-" + story)[:27]+"-done", "api-error: API Error: 500"),
		incident(first, "stalled: working 40 min with no commit ~~ bg=1 test=0 sign=0"),
		incident(second, "stalled: working 40 min with no commit"),
		flowIncidentsTestEvent(second, "escalate", "s", "ok (stalled: sonnet -> opus) ~~ bg=0 test=1 sign=0"),
		flowIncidentsTestEvent(second, "escalate", "s", "ok (findings-3: sonnet -> opus)"),
		flowIncidentsTestEvent(second, "escalate", "s", "ok (attempt 2)"),
		flowIncidentsTestEvent(second, "escalate", "s", "failed (stalled: sonnet -> opus)"),
	}, "\n") + "\n"
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = first, "9999-12-30", "/p/.swarm/events.tsv"
	store := eventsStore{fsys: fstest.MapFS{"p/.swarm/events.tsv": &fstest.MapFile{Data: []byte(events)}}}
	env := map[string]string{envRows: "date\tslug\tepic\n" + first + "\t" + story + "\te1"}
	var out, errOut bytes.Buffer
	code := flowIncidents(Input{Name: flowIncidentsName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Stdout: &out, Stderr: &errOut})
	want := strings.Join([]string{
		"day\tkind\tincidents",
		"2026-10-02\tapi-error\t1", "2026-10-02\tlead-hand\t1", "2026-10-02\tlogin\t1", "2026-10-02\tstalled\t1", "2026-10-02\twait-timeout\t2",
		"2026-10-03\tcodex-limit\t2", "2026-10-03\tlogin\t1", "2026-10-03\tstalled\t1", "2026-10-03\tuser-caught\t1",
		"", "epic\tkind\tstops", "e1\tapi-error\t1",
		"", "kind\tcause\tincidents",
		"api-error\t-\t1", "codex-limit\t-\t2", "lead-hand\tfalse-stall\t1", "login\t-\t2", "stalled\t-\t2",
		"user-caught\treview-rounds\t1", "wait-timeout\t-\t1", "wait-timeout\tfalse-stall\t1",
		"", "time\tagent\tbg\ttest\tsign\tevent",
		"2026-10-02T12:00:00Z\ts\t1\t0\t0\tincident", "2026-10-03T12:00:00Z\ts\t-\t-\t-\tincident", "2026-10-03T12:00:00Z\ts\t0\t1\t0\tescalate",
		"", "false stalls: 3 (2 stalled incidents or step-ups with an input at 1, 1 lead-hand or user-caught with cause=false-stall)",
		"", "noticed first\tkind or cause\tproblems", "swarm\tall\tnot measured", "user\tall\t1", "user\treview-rounds\t1", strings.TrimSuffix(flowNoticedNote, "\n"),
	}, "\n") + "\n"
	if code != 0 || out.String() != want || errOut.Len() != 0 {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 0, no stderr, stdout:\n%s", code, errOut.String(), out.String(), want)
	}
}

// A conductor's stop goes to the epic whose ok conduct line started it, and one whose outcome is its
// kind alone, with no `: <detail>`, counts under that kind. Both lines have a tail, so a raw read of
// either outcome turns this red too.
func TestFlowIncidentsConductorsStop(t *testing.T) {
	got := flowEventsOut(t, flowIncidents, flowEventsRun{files: map[string]string{"events.tsv": flowEventsLog(
		"2026-10-28T10:00:00Z conduct e9 ok ~~ k=v",
		"2026-10-28T10:05:00Z incident conduct-e9 api-error ~~ k=v",
	)}})
	flowEventsCheck(t, got, "day\tkind\tincidents", "2026-10-28\tapi-error\t1", "", "epic\tkind\tstops", "e9\tapi-error\t1",
		"", "kind\tcause\tincidents", "api-error\t-\t1", "", "time\tagent\tbg\ttest\tsign\tevent",
		"", "false stalls: 0 (0 stalled incidents or step-ups with an input at 1, 0 lead-hand or user-caught with cause=false-stall)",
		"", "noticed first\tkind or cause\tproblems", "swarm\tall\tnot measured", "user\tall\tnot measured", strings.TrimSuffix(flowNoticedNote, "\n"))
}
