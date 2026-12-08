package optimise

import (
	"strconv"
	"strings"
	"time"
)

// tidyOverdue is how many tidy_minutes may pass since the last swarm.sh tidy --yes before a tidy is
// overdue.
const tidyOverdue = 2

// The lines of swarm.sh tidy's list form that TidyCandidates reads (tidy_panes and tidy_worktrees in
// bin/lib/lifecycle.sh): each pane it would close is a line indented by two spaces that ends in
// "[<tab record> <pane>]", before the worktrees heading; each worktree it would remove starts with
// tidyRemove. A kept worktree's line starts "  keep" and is not counted.
const (
	tidyIndent    = "  "
	tidyPaneEnd   = "]"
	tidyWorktrees = "worktrees"
	tidyRemove    = "  remove  "
)

// TidyDue reports whether a tidy is overdue: tidy_minutes is set, and the last ok swarm.sh tidy --yes in
// the events is more than tidyOverdue times tidy_minutes before Now. Events with no tidy line say
// nothing of when the last tidy ran (a new project, or a log moved aside), so they are not overdue.
// Only tidy --yes logs a tidy line, so the list form optimise runs never counts as a tidy. cmd/swarm runs that list only when this says
// yes, so a run with a recent tidy reads no herdr or gh for it.
func TidyDue(in Input) bool {
	_, _, due := lastTidy(parseEvents(in.Events), in)
	return due
}

// lastTidy is the time of the last ok tidy line in ev, tidy_minutes, and whether a tidy is overdue.
func lastTidy(ev []event, in Input) (time.Time, float64, bool) {
	every, ok := minutes(in.Settings["tidy_minutes"])
	if !ok {
		return time.Time{}, 0, false
	}
	var last time.Time
	for _, e := range ev {
		if e.cmd == "tidy" && e.outcome == "ok" && e.at.After(last) {
			last = e.at
		}
	}
	return last, every, !last.IsZero() && in.Now.Sub(last) > time.Duration(tidyOverdue*every)*time.Minute
}

// TidyCandidates is how many panes and worktrees swarm.sh tidy's list form says --yes would tidy.
func TidyCandidates(list []byte) int {
	n, panes := 0, true
	for _, l := range strings.Split(string(list), "\n") {
		switch {
		case strings.HasPrefix(l, tidyWorktrees):
			panes = false
		case strings.HasPrefix(l, tidyRemove):
			n++
		case panes && strings.HasPrefix(l, tidyIndent) && strings.HasSuffix(l, tidyPaneEnd):
			n++
		}
	}
	return n
}

// tidyFindings is the overdue-tidy finding: a tidy is overdue (lastTidy) and swarm.sh tidy lists
// something to tidy (in.TidyCandidates). Its fix is the tidy itself.
func tidyFindings(ev []event, in Input) []Finding {
	last, every, due := lastTidy(ev, in)
	if !due || in.TidyCandidates == 0 {
		return nil
	}
	return []Finding{{Kind: KindTidy,
		What: "the last swarm.sh tidy --yes was " + round(in.Now.Sub(last).Minutes()) + " min ago, more than " + strconv.Itoa(tidyOverdue) + " times tidy_minutes (" + round(every) + " min), and swarm.sh tidy lists " +
			count(in.TidyCandidates, "pane or worktree", "panes or worktrees") + " it would tidy",
		Fix:   "swarm.sh tidy --yes",
		Title: "Tidy the panes and worktrees swarm.sh tidy lists"}}
}
