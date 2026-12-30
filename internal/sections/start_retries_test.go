package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// start_failures counts the starts retried in a fresh pane, and those the fresh pane saved. The lines are
// internal/start's: one saved, one whose second pane failed too, and one herdr opened no fresh pane for.
// If a retry were dropped, or a failed one read as saved, this goes red.
func TestStartRetriesCounted(t *testing.T) {
	saved := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = saved })
	const day, missed = "2026-12-30", "the pane's shell did not take the agent's environment: timeout"
	var log strings.Builder
	for _, l := range [][2]string{{"one", "ok (one: " + missed + ")"}, {"all", "all: " + missed}, {"noopen", "noopen: " + missed + "; herdr could not open a fresh pane"}} {
		log.WriteString(day + "T12:00:00Z\tstart-retry\t" + l[0] + "\tw:1\t" + l[1] + " ~~ version=0.51.2\n")
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = day, day, "/events.tsv"
	var out, errOut bytes.Buffer
	code := flowStartFailures(Input{Args: args, Getenv: func(string) string { return "" }, Stdout: &out, Stderr: &errOut,
		Store: eventsStore{fsys: fstest.MapFS{"events.tsv": &fstest.MapFile{Data: []byte(log.String())}}}})
	want := "no failed review-agent start in the window\n\nday\tretried\tsaved\n" + day + "\t3\t1\n"
	if code != 0 || out.String() != want || errOut.Len() != 0 {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 0, no stderr and:\n%s", code, errOut.String(), out.String(), want)
	}
}
