package sections

import "testing"

// Each case is an events.tsv, over an agents.tsv that names b1 and a slug herdr's names cut at 32
// characters, and the section's whole text. A tell under the wrong pane or state, a sent, queued or
// replaced tell counted as refused, a line that is no tell counted, a target out of order or a line
// outside the window turns its case red.
func TestFlowTellRefusals(t *testing.T) {
	const (
		header  = "pane\tstate\ttells\trefused"
		targets = "target\tcould_not_reach"
		none    = "no could not reach refusal in the window"
		noAgent = ": no agent this project started holds the name ~~ state=none"
		agents  = "2026-10-01\tcode\tb1\tclaude\topus\thigh\t-\n" +
			"2026-10-01\tcode\ta-story-slug-well-past-the-agent\tclaude\topus\thigh\t-\n"
	)
	oddOn := func(day string) string {
		return day + "T09:08:00Z tell:nudge zz could not reach zz (status 'odd'): is its pane still open?"
	}
	for _, c := range []struct {
		name, since, until string
		events, want       []string
	}{
		{"by pane and state", "", "", []string{
			"2026-10-01T09:01:00Z tell:resume b1 b1: Claude Code gives no state for its session (unknown) ~~ state=unknown",
			"2026-10-01T09:02:00Z tell:nudge b1 tell: b1 was not told: herdr could not list its agents; tell it again",
			"2026-10-01T09:05:30Z tell:nudge a-story-slug-well-past-the-agent-name-cut a-story-slug-well-past-the-agent is waiting on a prompt ~~ state=herdr:blocked",
			"2026-10-01T09:07:30Z tell:nudge ok ok is waiting on dialog open, and its pane shows a prompt or dialog ~~ state=waiting:dialog_open",
		}, []string{header, "agent\tall\t3\t3", "agent\t-\t1\t1", "agent\therdr:blocked\t1\t1", "agent\tunknown\t1\t1",
			"other\tall\t1\t1", "other\twaiting:dialog_open\t1\t1", "", none}},
		{"sent, queued and replaced tells are not refused", "", "", []string{
			"2026-10-01T09:03:00Z tell:findings b1 ok",
			"2026-10-01T09:04:00Z tell:findings b1 queued: b1 (busy); delivered when its turn ends, so do not tell it again",
			"2026-10-01T09:05:00Z tell:findings b1 replaced: b1's findings tell, by a newer one sent or queued meanwhile; not sent",
		}, []string{header, "agent\tall\t3\t0", "agent\t-\t3\t0", "", none}},
		{"findings sent but not seen taken up are delivered", "", "", []string{
			"2026-10-01T09:03:00Z tell:findings b1 b1: herdr sent it the brief once; the findings count as delivered, a findings round of its build, so do not send them again",
		}, []string{header, "agent\tall\t1\t0", "agent\t-\t1\t0", "", none}},
		{"could not reach per target, most first", "", "", []string{
			"2026-10-01T09:00:00Z tell:nudge b1 could not reach b1: its Claude session has ended (gone); this refusal is final ~~ state=gone",
			"2026-10-01T09:06:00Z tell:note ghost could not reach ghost" + noAgent,
			"2026-10-01T09:07:00Z tell ghost could not reach ghost" + noAgent, oddOn("2026-10-01"),
		}, []string{header, "agent\tall\t1\t1", "agent\tgone\t1\t1", "other\tall\t3\t3", "other\t-\t1\t1", "other\tnone\t2\t2",
			"", targets, "ghost\t2", "b1\t1", "zz\t1"}},
		{"a review agent's line is no tell", "", "", []string{"2026-10-01T09:09:00Z review-agent zz could not reach zz" + noAgent},
			[]string{"no tell in the window"}},
		{"a window of one day", "2026-10-02", "2026-10-02", []string{oddOn("2026-10-01"), oddOn("2026-10-02"), oddOn("2026-10-03")},
			[]string{header, "other\tall\t1\t1", "other\t-\t1\t1", "", targets, "zz\t1"}},
		{"a window with no tell", "2026-10-03", "", []string{oddOn("2026-10-01")}, []string{"no tell in the window"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := flowEventsOut(t, flowTellRefusals, flowEventsRun{since: c.since, until: c.until,
				files: map[string]string{"agents.tsv": agents, "events.tsv": flowEventsLog(c.events...)}})
			flowEventsCheck(t, got, c.want...)
		})
	}
}
