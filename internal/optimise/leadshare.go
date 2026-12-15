package optimise

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// KindLeadShare is the lead-share row's kind.
const KindLeadShare = "lead share"

// LeadShareMax is the share of the window's working minutes above which the lead does too much of the
// work itself: the lead supervises, and the agents build.
const LeadShareMax = 0.25

// workGap is the longest gap between two entries of one session log that counts as work: a longer gap
// is the session waiting, on its user, a background task or a wake.
const workGap = 5 * time.Minute

// Work is what session logs show of work in the window: the minutes they spent working, the turns they
// started, and how many logs had an entry in the window.
type Work struct {
	Minutes float64
	Turns   int
	Logs    int
}

// Add is w with o's minutes, turns and logs added.
func (w Work) Add(o Work) Work {
	return Work{Minutes: w.Minutes + o.Minutes, Turns: w.Turns + o.Turns, Logs: w.Logs + o.Logs}
}

// logEntry is the part of a Claude Code session log line that SessionWork reads.
type logEntry struct {
	Type        string
	Timestamp   string
	IsSidechain bool
	IsMeta      bool
	Message     struct {
		Content json.RawMessage
	}
}

// SessionWork is the work in one session log's lines from since on. Its minutes are the gaps between
// the log's entries in that time, each gap of workGap or less. Its turns are the user prompts in that
// time, counted as sessions.TurnSince counts a turn start: a user entry that is no sidechain and no
// meta entry, whose content is a string or holds a text block, and whose text (the string, or the
// first text block's) starts with none of sessions.AutomatedPrompts. A line that is no JSON object, or
// has no time that parses, is skipped.
func SessionWork(lines []string, since time.Time) Work {
	var times []time.Time
	turns := 0
	for _, l := range lines {
		if !strings.Contains(l, `"timestamp"`) {
			continue
		}
		var e logEntry
		if json.Unmarshal([]byte(l), &e) != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil || at.Before(since) {
			continue
		}
		times = append(times, at)
		if turnStart(e) {
			turns++
		}
	}
	if len(times) == 0 {
		return Work{}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	var worked time.Duration
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap <= workGap {
			worked += gap
		}
	}
	return Work{Minutes: worked.Minutes(), Turns: turns, Logs: 1}
}

// turnStart reports whether e is a prompt typed or pasted in, as SessionWork says.
func turnStart(e logEntry) bool {
	if e.Type != "user" || e.IsSidechain || e.IsMeta {
		return false
	}
	var text string
	if json.Unmarshal(e.Message.Content, &text) != nil {
		var blocks []struct{ Type, Text string }
		if json.Unmarshal(e.Message.Content, &blocks) != nil {
			return false
		}
		found := false
		for _, b := range blocks {
			if b.Type == "text" {
				text, found = b.Text, true
				break
			}
		}
		if !found {
			return false // a tool result
		}
	}
	for _, p := range sessions.AutomatedPrompts {
		if strings.HasPrefix(text, p) {
			return false
		}
	}
	return true
}

// leadShareFindings is the lead-share row: the lead's working minutes and turns in the window against
// the agents' working minutes. Above LeadShareMax its fix hands the lead's work on, and its cost is the
// lead's minutes above that share; at or under it the row has no fix and no cost. With no log of
// either in the window there is no row, and with no log of the lead's the row says its share is unknown.
func leadShareFindings(lead, agents Work) []Finding {
	if lead.Logs == 0 && agents.Logs == 0 {
		return nil
	}
	if lead.Logs == 0 {
		return []Finding{{Kind: KindLeadShare,
			What: "no session log of the lead's has an entry in " + strconv.Itoa(WindowDays) + " days, so its share of the agents' " +
				round(agents.Minutes) + " working min is unknown"}}
	}
	against := round(agents.Minutes) + " min for the agents"
	if agents.Logs == 0 {
		against += " (no agent's session log has an entry in the window)"
	}
	total := lead.Minutes + agents.Minutes
	share := 0.0
	if total > 0 {
		share = lead.Minutes / total
	}
	what := "the lead worked " + round(lead.Minutes) + " min in " + count(lead.Turns, "turn", "turns") + " in " + strconv.Itoa(WindowDays) +
		" days, against " + against + ": " + strconv.Itoa(int(math.Round(100*share))) + "% of the " + round(total) + " working min"
	level := strconv.Itoa(int(math.Round(100*LeadShareMax))) + "% level"
	if share <= LeadShareMax {
		return []Finding{{Kind: KindLeadShare, What: what + ", at or under the " + level}}
	}
	return []Finding{{Kind: KindLeadShare, Cost: lead.Minutes - LeadShareMax*total,
		What:  what + ", above the " + level,
		Fix:   "hand the lead's work off by Where each job goes in /swarm-dev:swarm: a change bigger than one PR through /epic and /plan-epic, a one-off change as a story with fix: true or its issue, an investigation to a survey agent through swarm.sh agent",
		Title: "Cut the lead's share of the work"}}
}
