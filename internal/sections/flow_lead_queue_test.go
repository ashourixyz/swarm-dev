package sections

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// flowLeadQueueRun is the section's output over the events.tsv at events, for the window since to until.
func flowLeadQueueRun(t *testing.T, events, since, until string) string {
	t.Helper()
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = since, until, events
	env := map[string]string{flowLeadQueueEnvKinds: "code docs chore", flowLeadQueueEnvStarts: "story restart", flowLeadQueueEnvNameMax: "32"}
	var out, errs bytes.Buffer
	code := flowLeadQueue(Input{Name: flowLeadQueueName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store.Files{}, Stdout: &out, Stderr: &errs})
	if code != 0 || errs.Len() != 0 {
		t.Fatalf("flowLeadQueue %s to %s: exit %d, stderr %q", since, until, code, errs.String())
	}
	return out.String()
}

// If the section put the no-agent table before the per-day one, dropped a table or the totals, read --until,
// the board, its board-state or its environment wrong, or split days at UTC's midnight, this goes red. The
// numbers' own rules are internal/leadqueue's.
func TestFlowLeadQueue(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York") // UTC-4 on these days
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	p := t.TempDir()
	events := filepath.Join(p, ".swarm", "events.tsv")
	for file, text := range map[string]string{
		events: "2026-10-01T14:00:00Z\tescalated\ta\t-\tok (attempts 3, 0 PRs)\n" +
			"2026-10-01T14:30:00Z\treset\ta\t-\tok (re-scoped)\n" +
			"2026-10-02T03:00:00Z\treview\tb\t-\tok\n" + // 23:00 on 2026-10-01 here
			"2026-10-02T03:10:00Z\treconcile\tb\t-\tok (finished)\n" +
			"2026-10-02T16:00:00Z\treview\tg\t-\tok\n" + // noon here, and still waiting
			"2026-10-02T17:00:00Z\tstory\tn\t-\tok\n" +
			"2026-10-02T18:00:00Z\tclose\tn\t-\tok\n" +
			"2026-10-02T18:20:00Z\tlead-woken\tn\t-\tok (no-agent)\n",
		// g waits only by its board-state, as its file still says ready.
		filepath.Join(p, "docs/stories/g.md"):            "---\nstatus: ready\nkind: code\n---\n",
		filepath.Join(p, "docs/stories/n.md"):            "---\nstatus: ready\nkind: code\n---\n",
		filepath.Join(p, ".swarm/board-state/stories/g"): "status: review\nstatus@base: ready\n",
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const days, noAgent, totals = "day\titems\tmedian_min\tmax_min\topen\n", "no_agent_day\titems\tmedian_min\tmax_min\twoken_while_working\topen\n",
		"\nitems\tmedian_min\tp90_min\tmax_min\n"
	want := days + "2026-10-01\t2\t20\t30\t-\n2026-10-02\t1\t720\t720\tmerge:g\n" +
		noAgent + "2026-10-02\t1\t20\t20\t0\t-\n" + totals + "3\t30\t720\t720\n"
	if got := flowLeadQueueRun(t, events, "2026-10-01", "2026-10-02"); got != want {
		t.Errorf("flowLeadQueue to 2026-10-02 printed\n%s\nwant, g open to the midnight after it,\n%s", got, want)
	}
	// With an --until past today, g is counted to now.
	from := time.Date(2026, 10, 2, 16, 0, 0, 0, time.UTC)
	low := int(time.Since(from).Minutes())
	got := flowLeadQueueRun(t, events, "2026-10-02", "9998-12-30")
	high := int(time.Since(from).Minutes()) + 1
	m := regexp.MustCompile(`(?m)^2026-10-02\t1\t\d+\t(\d+)\tmerge:g$`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("flowLeadQueue to 9998-12-30 printed\n%s\nwant g open on 2026-10-02", got)
	}
	if n, _ := strconv.Atoi(m[1]); n < low || n > high {
		t.Errorf("g has waited %s min; want %d to %d, counted to now", m[1], low, high)
	}
}
