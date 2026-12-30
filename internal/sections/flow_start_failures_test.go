package sections

import (
	"strings"
	"testing"
)

// Each case is an events.tsv and the section's whole text over it, run twice: as it is, and with a
// ` ~~ k=v` tail on every line, which must change nothing. A restart counted past 10 minutes, from before
// the failure or from another slug, a refusal counted as a failed start, a retry's save read off a name
// that starts with ok, or a line outside the window turns its case red.
func TestFlowStartFailures(t *testing.T) {
	const (
		failed  = "day\tfailed\trestarted_10m\tnot_restarted"
		missed  = "slug\tfailed_at"
		retried = "day\tretried\tsaved"
		noFail  = "no failed review-agent start in the window"
		noRetry = "no start retried in a fresh pane in the window"
		noEnv   = "the pane's shell did not take the agent's environment: timeout"
	)
	noStart := func(at, slug string) string {
		return at + " review-agent " + slug + " review-agent: review-" + slug + " did not start (its pane w1-3 is closed); it ran nothing: no-pane (try 1)"
	}
	unclear := func(at, slug string) string {
		return at + " review-agent " + slug + " review-agent: review-" + slug + "'s start was unclear: it reads idle and may have its brief"
	}
	for _, c := range []struct {
		name, since, until string
		events, want       []string
	}{
		{"restarted within 10 minutes", "", "", []string{
			noStart("2026-10-01T10:00:00Z", "s-a"), "2026-10-01T10:09:00Z review-agent s-a ok (https://github.com/o/r/pull/1)",
			unclear("2026-10-01T12:00:00Z", "s-e"), "2026-10-01T12:10:00Z review-agent s-e ok",
		}, []string{failed, "2026-10-01\t2\t2\t0", "", noRetry}},
		{"not restarted at 11 minutes, never, by another slug or by a start before it", "", "", []string{
			unclear("2026-10-01T10:00:00Z", "s-b"), "2026-10-01T10:11:00Z review-agent s-b ok (https://github.com/o/r/pull/2)",
			noStart("2026-10-01T10:20:00Z", "s-c"), "2026-10-01T10:22:00Z review-agent s-x ok",
			"2026-10-01T12:30:00Z review-agent s-f ok", noStart("2026-10-01T12:35:00Z", "s-f"),
		}, []string{failed, "2026-10-01\t3\t0\t3", "", missed, "s-b\t2026-10-01T10:00:00Z", "s-c\t2026-10-01T10:20:00Z", "s-f\t2026-10-01T12:35:00Z", "", noRetry}},
		{"two failures before one start are judged apart", "", "", []string{
			noStart("2026-10-01T11:00:00Z", "s-d"), noStart("2026-10-01T11:03:00Z", "s-d"), "2026-10-01T11:12:00Z review-agent s-d ok",
		}, []string{failed, "2026-10-01\t2\t1\t1", "", missed, "s-d\t2026-10-01T11:00:00Z", "", noRetry}},
		{"an expired login is a failed start, a refusal is not", "", "", []string{
			"2026-10-01T12:40:00Z review-agent s-g review-agent: x is not a PR URL",
			"2026-10-01T13:00:00Z review-agent s-l review-agent: review-s-l took its brief and stopped on an expired login; no head is on record",
		}, []string{failed, "2026-10-01\t1\t0\t1", "", missed, "s-l\t2026-10-01T13:00:00Z", "", noRetry}},
		{"a row per day of the window", "2026-10-01", "2026-10-02", []string{
			noStart("2026-09-30T23:00:00Z", "s-z"), noStart("2026-10-01T10:00:00Z", "s-a"),
			noStart("2026-10-02T09:00:00Z", "s-h"), "2026-10-02T09:05:00Z review-agent s-h ok", noStart("2026-10-03T00:00:00Z", "s-y"),
		}, []string{failed, "2026-10-01\t1\t0\t1", "2026-10-02\t1\t1\t0", "", missed, "s-a\t2026-10-01T10:00:00Z", "", noRetry}},
		{"retries and those saved, per day of the window", "2026-10-01", "2026-10-02", []string{
			"2026-09-30T23:30:00Z start-retry conduct-z ok (conduct-z: " + noEnv + ")",
			"2026-10-01T09:00:00Z start-retry conduct-a ok (conduct-a: " + noEnv + ")",
			"2026-10-01T09:30:00Z start-retry ok-b ok-b: " + noEnv,
			"2026-10-02T08:00:00Z start-retry conduct-c ok (conduct-c: " + noEnv + ")",
		}, []string{noFail, "", retried, "2026-10-01\t2\t1", "2026-10-02\t1\t1"}},
		{"an empty window", "2026-10-03", "", []string{
			noStart("2026-10-01T10:00:00Z", "s-a"), "2026-10-01T09:00:00Z start-retry conduct-a ok (conduct-a: " + noEnv + ")",
		}, []string{noFail, "", noRetry}},
	} {
		for _, tail := range []string{"", " ~~ round=2 by=lead"} {
			t.Run(c.name+tail, func(t *testing.T) {
				log := strings.ReplaceAll(flowEventsLog(c.events...), "\n", tail+"\n")
				got := flowEventsOut(t, flowStartFailures, flowEventsRun{since: c.since, until: c.until, files: map[string]string{"events.tsv": log}})
				flowEventsCheck(t, got, c.want...)
			})
		}
	}
}
