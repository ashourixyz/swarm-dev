package sections

import (
	"maps"
	"slices"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
)

// flowNoticedKinds are the lead-woken kinds that name a problem, each as the line's writer spells it:
// the one copy of the list. Every other kind is left out, plain news (flowNoticedNote) among them.
// TestFlowNoticedKindsAreWritten ties each to its writer.
var flowNoticedKinds = []string{"no-agent", "no-review", "review-idle", "stuck", "stopped", "prompt", "conflict", "main-red",
	"queue-dropped", "unsent brief", "step-up failed", "plan-missing", "plan-stalled", "unpushed", "sign-blocked",
	"tell undelivered", "tell goal failed", "held", "escalated", "no-wait"}

// What the table reads: the event wait --lead's Fold and next's no-wait: line log, its outcome around
// the kind, and the incident kind of what the user found first.
const (
	flowNoticedEvent  = "lead-woken"
	flowNoticedOpen   = "ok ("
	flowNoticedClose  = ")"
	flowNoticedCaught = "user-caught"
	flowNoticedRepeat = 60 * 60 // seconds within which a target and kind come back as the same problem
)

// The table's text.
const (
	flowNoticedHead = "\nnoticed first\tkind or cause\tproblems\n"
	flowNoticedNone = "not measured" // nothing was logged, which is no count of 0
	flowNoticedNote = "swarm counts the lead-woken lines whose kind names a problem, one target and kind again within an hour as one; " +
		"every other kind is left out, plain news (merge, reported, planned, idle, note, usage) among them\n"
)

// flowNoticed is the incidents section's noticed first table, after a blank line: the problems the swarm
// woke the lead for, in all and per kind, then those the user found first, in all and per cause. causes is
// the section's own count per incident kind and cause. A side with no line in since..until prints
// flowNoticedNone in place of a count.
func flowNoticed(lines [][]string, causes map[[2]string]int, since, until string) string {
	swarm, woken := flowNoticedSwarm(lines, since, until)
	user := map[string]int{}
	for k, n := range causes {
		if k[0] == flowNoticedCaught {
			user[k[1]] = n
		}
	}
	return flowNoticedHead + flowNoticedRows("swarm", swarm, woken) + flowNoticedRows("user", user, len(user) > 0) + flowNoticedNote
}

// flowNoticedSwarm counts the problems per kind over the lines in since..until, and says whether any
// lead-woken line, of any kind, is in it. A target and kind within flowNoticedRepeat of their last line is
// the same problem, and counts in the window of its first line alone. A line whose time does not read is
// left out.
func flowNoticedSwarm(lines [][]string, since, until string) (counts map[string]int, woken bool) {
	counts = map[string]int{}
	last := map[[2]string]float64{}
	for _, f := range lines {
		if len(f) != incidentsColumns || f[1] != flowNoticedEvent {
			continue
		}
		t, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		at, err := pyfmt.Timestamp(t)
		if err != nil {
			continue
		}
		day, err := pyfmt.LocalDate(t)
		if err != nil {
			continue
		}
		in := day >= since && day <= until
		woken = woken || in
		outcome := eventsoutcome.Outcome(f)
		i := slices.IndexFunc(flowNoticedKinds, func(k string) bool { return outcome == flowNoticedOpen+k+flowNoticedClose })
		if i < 0 {
			continue
		}
		kind := flowNoticedKinds[i]
		key := [2]string{f[2], kind}
		before, again := last[key]
		last[key] = at
		if in && (!again || at-before > flowNoticedRepeat) {
			counts[kind]++
		}
	}
	return counts, woken
}

// flowNoticedRows is who's rows: the sum under all, then each of counts in order, or flowNoticedNone under
// all when nothing was logged.
func flowNoticedRows(who string, counts map[string]int, logged bool) string {
	if !logged {
		return who + "\tall\t" + flowNoticedNone + "\n"
	}
	all, rows := 0, ""
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		all += counts[k]
		rows += who + "\t" + k + "\t" + strconv.Itoa(counts[k]) + "\n"
	}
	return who + "\tall\t" + strconv.Itoa(all) + "\n" + rows
}
