package sections

import "testing"

// Each case is an events.tsv and the section's whole text over it. A slug counted twice or on an older
// day, a held line under another kind or counted as finished, a refusal counted as held, or a day outside
// the window turns its case red.
func TestFlowMerges(t *testing.T) {
	const (
		finished = "day\tfinished"
		held     = "day\tdropped_lines\tprotected\tmoney\treview\tunmarked"
	)
	for _, c := range []struct {
		name, since string
		events      []string
		want        []string
	}{
		{"each slug once, on the day of its newest finish", "", []string{
			"2026-10-01T08:00:00Z finish s-a ok",
			"2026-10-01T08:10:00Z reconcile s-b ok (finished s-b)",
			"2026-10-01T08:20:00Z finish s-c ok",
			"2026-10-02T10:00:00Z finish s-c ok",
			"2026-10-02T10:10:00Z merge s-a held: s-a costs money; the user merges it ~~ hold=money",
		}, []string{finished, "2026-10-01\t2", "2026-10-02\t1", "", held, "2026-10-02\t0\t0\t1\t0\t0"}},
		{"held lines per day under their kind", "", []string{
			"2026-10-01T09:00:00Z merge s-p held: s-p changes hooks/x.sh, which only the user merges; the user merges it ~~ hold=protected",
			"2026-10-01T09:10:00Z merge s-m held: s-m costs money; the user merges it ~~ hold=money",
			"2026-10-01T09:20:00Z merge s-d held: s-d (dropped base lines: 1, first f: x); the builder restores them ~~ hold=dropped-lines",
			"2026-10-01T09:25:00Z merge s-v held: https://github.com/o/r/pull/9 (the repo requires an approving review); the user merges it ~~ hold=review",
			"2026-10-02T10:10:00Z merge s-x held: s-x (dropped base lines unchecked: gh: HTTP 502); the user checks the merge ~~ hold=dropped-lines",
		}, []string{finished, "", held, "2026-10-01\t1\t1\t1\t1\t0", "2026-10-02\t1\t0\t0\t0\t0"}},
		{"an old held line with no field is unmarked alone", "", []string{
			"2026-10-01T09:30:00Z merge s-o held: s-o costs money; the user merges it",
		}, []string{finished, "", held, "2026-10-01\t0\t0\t0\t0\t1"}},
		{"a refusal and a merge that went through are not held", "", []string{
			"2026-10-01T09:40:00Z merge s-r the head abc1234 is not green: test failed",
			"2026-10-01T09:50:00Z merge s-k ok",
		}, []string{finished, "", held}},
		{"since keeps the window's days in both tables", "2026-10-02", []string{
			"2026-10-01T08:00:00Z finish s-a ok",
			"2026-10-01T09:10:00Z merge s-m held: s-m costs money; the user merges it ~~ hold=money",
			"2026-10-02T10:00:00Z finish s-c ok",
			"2026-10-02T10:10:00Z merge s-x held: s-x (dropped base lines: 1, first f: x); the builder restores them ~~ hold=dropped-lines",
		}, []string{finished, "2026-10-02\t1", "", held, "2026-10-02\t1\t0\t0\t0\t0"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := flowEventsOut(t, flowMerges, flowEventsRun{since: c.since, files: map[string]string{"events.tsv": flowEventsLog(c.events...)}})
			flowEventsCheck(t, got, c.want...)
		})
	}
}
