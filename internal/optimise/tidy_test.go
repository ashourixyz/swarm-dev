package optimise

import (
	"strings"
	"testing"
)

// collects is an events.tsv with a conductor collect every gap minutes, n of them, the last one gap
// minutes ago, and noise around them: a refused close, a close with a cause, and an agent's close.
func collects(n, gap int) string {
	var b strings.Builder
	for i := n; i >= 1; i-- {
		b.WriteString(at(i*gap) + "\tclose\tconduct-e" + string(rune('a'+i)) + "\tp\tok ~~ version=1\n")
		b.WriteString(at(i*gap-1) + "\tclose\tconduct-x\tp\tclose: conduct-x is working\n")
		b.WriteString(at(i*gap-2) + "\tclose:paused\tconduct-y\tp\tok\n")
		b.WriteString(at(i*gap-3) + "\tclose\tbuild-z\tp\tok\n")
	}
	return b.String()
}

// If the tidy_minutes suggestion stops reading the median time between conductor collects, rounding it
// to 15 minutes, keeping it within 15 to 240, holding back while the setting is within half of it, or
// leaves Findings, this goes red.
func TestTidyMinutesFinding(t *testing.T) {
	got := lines(tidyMinutesFinding("60", parseEvents([]byte(collects(8, 30))), testNow))
	want := "1. settings: tidy_minutes is 60, but the median time between conductor collects is 30 min (8 collects in 14 days), " +
		"so the lead's tidy runs out of step with the work it tidies after. Fix: set tidy_minutes = 30 in .claude/swarm/config."
	if got != want {
		t.Errorf("collects every 30 min, tidy_minutes = 60:\n%s\nwant:\n%s", got, want)
	}
	for _, c := range []struct {
		name, setting string
		ev            string
	}{
		{"collects every 45 min, within half of 60", "60", collects(8, 45)},
		{"collects every 80 min, within half of 60", "60", collects(8, 80)},
		{"too few collects", "60", collects(tidyMinGaps, 30)},
		{"collects before the window", "60", strings.ReplaceAll(collects(8, 30), "2026-12-0", "2026-11-0")},
	} {
		if got := tidyMinutesFinding(c.setting, parseEvents([]byte(c.ev)), testNow); len(got) != 0 {
			t.Errorf("%s: %v, want none", c.name, got)
		}
	}
	if got := lines(Findings(Input{Now: testNow, Events: []byte(collects(8, 30)), Settings: map[string]string{"tidy_minutes": "60"}})); got != want {
		t.Errorf("Findings with collects every 30 min:\n%s\nwant:\n%s", got, want)
	}
	for _, c := range []struct {
		setting   string
		gap       int
		suggested string
	}{{"60", 37, "30"}, {"15", 600, "240"}, {"60", 4, "15"}} {
		got := lines(tidyMinutesFinding(c.setting, parseEvents([]byte(collects(8, c.gap))), testNow))
		if !strings.Contains(got, "set tidy_minutes = "+c.suggested+" ") {
			t.Errorf("collects every %d min, tidy_minutes = %s: %q, want the suggestion %s", c.gap, c.setting, got, c.suggested)
		}
	}
}

// tidyList is swarm.sh tidy's list form, with panes and worktrees lines as given.
func tidyList(panes, worktrees []string) string {
	out := "no pane to close\n"
	if len(panes) > 0 {
		out = strings.Join(panes, "\n") + "\n(swarm.sh tidy --yes closes them)\n"
	}
	out += "worktrees under /p-wt:\n" + strings.Join(worktrees, "\n") + "\n"
	return out
}

// If TidyCandidates counts a kept worktree, a heading or a hint, or misses a pane or a worktree to
// remove, this goes red.
func TestTidyCandidates(t *testing.T) {
	pane := "  review-a-done  retired  [tabs-1 w1:p2]"
	remove := "  remove  old  (story/old: nothing uncommitted, HEAD on origin)"
	keep := "  keep    wip  it has uncommitted work"
	for _, c := range []struct {
		list string
		want int
	}{
		{tidyList([]string{pane, "  w1:p3  empty: no agent started  [tabs-2 w1:p3]"}, []string{remove, keep, "(swarm.sh tidy --yes removes the 1 marked remove)"}), 3},
		{tidyList(nil, []string{keep, "no worktree to remove"}), 0},
		{"no pane to close\nworktrees: none under /p-wt\n", 0},
	} {
		if got := TidyCandidates([]byte(c.list)); got != c.want {
			t.Errorf("TidyCandidates(%q) = %d, want %d", c.list, got, c.want)
		}
	}
}

// If the overdue tidy stops needing both a last ok tidy older than twice tidy_minutes and something to
// tidy, counts events with no ok tidy line as overdue, or stops giving swarm.sh tidy --yes as its fix,
// this goes red.
func TestTidyFindings(t *testing.T) {
	tidied := func(minutesAgo int) []byte {
		return []byte(at(minutesAgo) + "\ttidy\t-\tp\tok ~~ version=1\n" + at(10) + "\ttidy\t-\tp\tfailed (exit 1)\n")
	}
	in := Input{Now: testNow, Events: tidied(180), Settings: map[string]string{"tidy_minutes": "60"}, TidyCandidates: 1}
	if !TidyDue(in) {
		t.Errorf("a tidy 180 min ago with tidy_minutes = 60: not due")
	}
	got := lines(tidyFindings(parseEvents(in.Events), in))
	want := "1. tidy: the last swarm.sh tidy --yes was 180 min ago, more than 2 times tidy_minutes (60 min), " +
		"and swarm.sh tidy lists 1 pane or worktree it would tidy. Fix: swarm.sh tidy --yes."
	if got != want {
		t.Errorf("an overdue tidy with a candidate:\n%s\nwant:\n%s", got, want)
	}
	if got := lines(Findings(in)); got != want {
		t.Errorf("Findings with an overdue tidy:\n%s\nwant:\n%s", got, want)
	}
	none := in
	none.TidyCandidates = 0
	recent := in
	recent.Events = tidied(100)
	unset := in
	unset.Settings = map[string]string{}
	for name, c := range map[string]Input{"no candidate": none, "a tidy 100 min ago": recent, "no tidy_minutes": unset} {
		if got := tidyFindings(parseEvents(c.Events), c); len(got) != 0 {
			t.Errorf("%s: %v, want none", name, got)
		}
	}
	if TidyDue(recent) {
		t.Errorf("a tidy 100 min ago with tidy_minutes = 60: due")
	}
	never := in
	never.Events = []byte(at(10) + "\ttidy\t-\tp\tfailed (exit 1)\n")
	if TidyDue(never) || len(tidyFindings(parseEvents(never.Events), never)) != 0 {
		t.Errorf("no ok tidy line, only a failed one: due, want not")
	}
}
