package optimise

import (
	"math"
	"strconv"
	"strings"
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
	suggest := func(key, now, want, why string) {
		out = append(out, Finding{Kind: KindSettings, Touches: []string{configFile},
			What:  key + " is " + now + ", but " + why,
			Fix:   "set " + key + " = " + want + " in " + configFile,
			Title: "Set " + key + " to " + want + " to fit the repo's own numbers"})
	}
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

// minutes is a setting's whole number of minutes, and whether it was one.
func minutes(v string) (float64, bool) {
	n, err := strconv.Atoi(v)
	return float64(n), err == nil && n > 0
}

// roundUp is m rounded up to a multiple of roundTo.
func roundUp(m float64) int {
	return int(math.Ceil(m/roundTo)) * roundTo
}
