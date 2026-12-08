package optimise

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The thresholds the setting suggestions use.
const (
	minPRs        = 5 // merged PRs whose reviews must be read before codex gets a suggestion
	minBuilderRun = 5 // builder test runs stall_minutes needs before it gets one
	roundTo       = 5 // a suggested number of minutes is rounded up to a multiple of this
)

// configFile is where a project's settings live, which a setting's fix names.
const configFile = ".claude/swarm/config"

// settingFindings suggests a value for each setting the repo's own numbers say does not fit. It never
// changes one. Each names the setting, its value, the value it suggests and the numbers behind it.
// plan_parallel gets none: the swarm records no plan that waited for a free slot.
func settingFindings(settings map[string]string, runs []testRun, ci CI) []Finding {
	var out []Finding
	suggest := func(key, now, want, why string) { out = append(out, settingFinding(key, now, want, why)) }
	if ci.PRsRead >= minPRs {
		codex := settings["codex"]
		bots := strconv.Itoa(ci.BotPRs) + " of " + strconv.Itoa(ci.PRsRead) + " recent merged PRs"
		switch bot := ci.BotPRs*2 > ci.PRsRead; {
		case bot && codex != "off":
			suggest("codex", codex, "off", "a review bot reviewed "+bots+", so codex reviews what the bot already does")
		case !bot && codex == "off" && ci.BotPRs > 0: // with no bot at all, codex gets no line
			suggest("codex", codex, "on", "a review bot reviewed only "+bots+", so most PRs get no review in codex's place")
		}
	}
	if q, ok := minutes(settings["queue_minutes"]); ok {
		if med, heads, enough := medianCI(ci); ci.Read && enough && q < med {
			suggest("queue_minutes", settings["queue_minutes"], strconv.Itoa(roundUp(med)),
				"the median CI time of the last "+strconv.Itoa(heads)+" PR heads is "+round(med)+" min, longer than it")
		}
	}
	if s, ok := minutes(settings["stall_minutes"]); ok {
		var builder []float64
		for _, r := range runs {
			if strings.HasPrefix(r.branch, "story/") && !strings.Contains(r.filter, " shard ") {
				builder = append(builder, r.seconds/60)
			}
		}
		if p := p90(builder); len(builder) >= minBuilderRun && p > s {
			suggest("stall_minutes", settings["stall_minutes"], strconv.Itoa(roundUp(p)),
				"the builders' test runs take "+round(p)+" min at p90 ("+strconv.Itoa(len(builder))+" runs in "+
					strconv.Itoa(WindowDays)+" days), so a builder mid-run can be called stalled")
		}
	}
	return out
}

// settingFinding is the finding that suggests want for setting key, now set to now, and why.
func settingFinding(key, now, want, why string) Finding {
	return Finding{Kind: KindSettings, Touches: []string{configFile},
		What:  key + " is " + now + ", but " + why,
		Fix:   "set " + key + " = " + want + " in " + configFile,
		Title: "Set " + key + " to " + want + " to fit the repo's own numbers"}
}

// The bounds of the tidy_minutes suggestion.
const (
	tidyWindowDays = 14  // how far back the conductor collects are read
	tidyMinGaps    = 5   // the gaps between collects a suggestion needs
	tidyRoundTo    = 15  // the suggestion is rounded to a multiple of this many minutes
	tidyMinSuggest = 15  // the lowest tidy_minutes it suggests
	tidyMaxSuggest = 240 // the highest tidy_minutes it suggests
)

// tidyMinutesFinding suggests a tidy_minutes from the median time between conductor collects (an ok
// swarm.sh close of a conduct- agent, collect's last step) in the last tidyWindowDays days: that
// median rounded to tidyRoundTo minutes, within tidyMinSuggest and tidyMaxSuggest. It suggests one only
// when the setting and the suggestion differ by more than half the smaller of the two, so halving and
// doubling count alike.
func tidyMinutesFinding(setting string, ev []event, now time.Time) []Finding {
	s, ok := minutes(setting)
	if !ok {
		return nil
	}
	since := now.Add(-tidyWindowDays * 24 * time.Hour)
	var collects []time.Time
	for _, e := range ev {
		if e.cmd == "close" && strings.HasPrefix(e.target, "conduct-") && e.outcome == "ok" && !e.at.Before(since) && !e.at.After(now) {
			collects = append(collects, e.at)
		}
	}
	sort.Slice(collects, func(i, j int) bool { return collects[i].Before(collects[j]) })
	var gaps []float64
	for i := 1; i < len(collects); i++ {
		gaps = append(gaps, collects[i].Sub(collects[i-1]).Minutes())
	}
	if len(gaps) < tidyMinGaps {
		return nil
	}
	med := median(gaps)
	want := min(max(math.Round(med/tidyRoundTo)*tidyRoundTo, tidyMinSuggest), tidyMaxSuggest)
	if 2*math.Abs(want-s) <= min(want, s) {
		return nil
	}
	return []Finding{settingFinding("tidy_minutes", setting, strconv.Itoa(int(want)),
		"the median time between conductor collects is "+round(med)+" min ("+count(len(collects), "collect", "collects")+
			" in "+strconv.Itoa(tidyWindowDays)+" days), so the lead's tidy runs out of step with the work it tidies after")}
}

// minutes is a setting's whole number of minutes, and whether it was one.
func minutes(v string) (float64, bool) {
	n, err := strconv.Atoi(v)
	return float64(n), err == nil && n > 0
}

// roundUp is m rounded up to a multiple of roundTo.
func roundUp(m float64) int {
	return int(math.Ceil(m/roundTo)) * roundTo
}
