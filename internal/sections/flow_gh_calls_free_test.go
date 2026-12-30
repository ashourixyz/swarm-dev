package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// If a 304 or a none row, which spends neither budget, showed a share of one, its row here changes. The rest
// row shows that a run which spends one keeps its share.
func TestFlowGHCallsFree(t *testing.T) {
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = flowGHCallsNoSince, "9999-12-30", "/p/.swarm/events.tsv"
	var log string
	for _, budget := range []string{"304", "none", "rest"} {
		log += strings.Repeat("2026-10-02T09:00:00Z\tb1\t-\tapi\t"+budget+"\t-\t0\n", 50)
	}
	store := eventsStore{fsys: fstest.MapFS{"p/.swarm/gh-calls.tsv": &fstest.MapFile{Data: []byte(log)}}}
	var out, errOut bytes.Buffer
	if code := flowGHCalls(Input{Name: flowGHCallsName, Args: args, Getenv: func(string) string { return "" },
		Store: store, Stdout: &out, Stderr: &errOut}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	rows := map[string]int{}
	for line := range strings.Lines(out.String()) {
		if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) == 6 && f[0] != "hour" {
			rows[f[1]+" "+f[3]+" "+f[5]]++
		}
	}
	// Each budget has an (all) row and one name's in each of the two tables.
	for _, want := range []string{"304 50 -", "none 50 -", "rest 50 1.0%"} {
		if rows[want] != 4 {
			t.Errorf("%d rows are %q (budget, runs, share), want 4, in:\n%s", rows[want], want, out.String())
		}
	}
}
