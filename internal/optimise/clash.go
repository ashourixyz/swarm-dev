package optimise

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// stackWaitLimit is how many minutes a story may wait on a clash with one open PR before optimise
// suggests stack_on_clash.
const stackWaitLimit = 60

// stackSetting is the setting the stack finding suggests, and the value that turns it on.
const (
	stackSetting = "stack_on_clash"
	stackOn      = "on"
)

// stackPR is a PR a hold reason names, as a conductor writes one: a pull request URL, or #<n>.
var stackPR = regexp.MustCompile(`https://github\.com/[^/ ]+/[^/ ]+/pull/([0-9]+)|#([0-9]+)`)

// The words of a hold reason that stackOnePR reads, each standing alone: after the start, a space, a (
// or a , and before the end, a space or ),:; so a slug or file such as run-times-by-load or
// docs/reference-building.md holds none of them. stackOnePR reads them past the shared files, whose
// parts may hold them ("§ Building").
var (
	// stackOpen says the story it clashes with is open or in review, when the reason names no PR.
	stackOpen = regexp.MustCompile(`(^|[ (,])(open|in review)([ ),:;]|$)`)
	// stackBuilding names a build with no PR yet, which still holds the story with stack_on_clash on.
	stackBuilding = regexp.MustCompile(`(^|[ (,])building([ ),:;]|$)`)
	// stackLoad names a load hold, which holds the story whatever stack_on_clash says.
	stackLoad = regexp.MustCompile(`(^|[ (,])load([ ),:;]|$)`)
)

// stackOther is a reason the conductor brief skips a story for whatever stack_on_clash says: the
// give-up rule, closed this wave, or not held:. It is flowHoldsOtherRE in internal/sections/flow_holds.go, which counts such a
// hold as no clash.
var stackOther = regexp.MustCompile(`not held|give[- ]?up|gave up|closed (in )?this wave`)

// stackClash is a hold reason's "clashes with", "clash with" or "clashed with", as a word of its own:
// a slug such as name-clash-all-starts holds none.
var stackClash = regexp.MustCompile(`(^|[ (;,])clash(es|ed)? with `)

// stackClause is the clash a lower-cased hold reason names, from its first stackClash to the first
// " on ", ": " or ";" after it, which start the shared files or another clause: "clashes with x (PR #1,
// open)".
func stackClause(l string) string {
	loc := stackClash.FindStringIndex(l)
	if loc == nil {
		return ""
	}
	c := strings.TrimLeft(l[loc[0]:], " (;,")
	for _, end := range []string{" on ", ": ", ";"} {
		if j := strings.Index(c, end); j >= 0 {
			c = c[:j]
		}
	}
	return c
}

// stackParens is a parenthesised note in a hold reason, such as "(PR #1, open)" or "(epic e)".
var stackParens = regexp.MustCompile(`\([^()]*\)`)

// stackStatus is what may follow the one story a clash clause names, past its notes in parentheses:
// that it is open or in review.
var stackStatus = map[string]bool{"open": true, "which is open": true, "in review": true, "which is in review": true,
	"": true} // the empty piece a comma before " on " leaves, as in "clashes with x (epic e), open, on a:f"

// stackOneStory reports whether a clash clause (stackClause) names one story: past "with " and its
// notes in parentheses, one name, then nothing but a stackStatus after a ", ". So "clashes with x
// (open), y (open)" and "clashes with x and y" name two.
func stackOneStory(clause string) bool {
	_, rest, ok := strings.Cut(clause, "with ")
	if !ok {
		return false
	}
	pieces := strings.Split(strings.ReplaceAll(stackParens.ReplaceAllString(rest, ""), " and ", ", "), ",")
	if strings.TrimSpace(pieces[0]) == "" {
		return false
	}
	for _, p := range pieces[1:] {
		if !stackStatus[strings.TrimSpace(p)] {
			return false
		}
	}
	return true
}

// stackFileStarts are the words a hold reason starts its shared files with: "on <file>:<part>" or "both
// touch <file>:<part>".
var stackFileStarts = []string{" on ", "both touch "}

// stackTwoLists reports whether a lower-cased hold reason starts two lists of shared files (stackFileStarts)
// with no ";" between them, as "x on a:f and y (building) on b:g" does: a second story it clashes with.
func stackTwoLists(l string) bool {
	for _, seg := range strings.Split(l, ";") {
		n := 0
		for _, w := range stackFileStarts {
			n += strings.Count(seg, w)
		}
		if n > 1 {
			return true
		}
	}
	return false
}

// stackOutsideFiles is a lower-cased hold reason less its shared files, each from a stackFileStarts word
// to the next ";" or the end: a part such as "§ Building" or "load step" is no status.
func stackOutsideFiles(l string) string {
	var b strings.Builder
	for {
		i := -1
		for _, w := range stackFileStarts {
			if j := strings.Index(l, w); j >= 0 && (i < 0 || j < i) {
				i = j
			}
		}
		if i < 0 {
			b.WriteString(l)
			return b.String()
		}
		b.WriteString(l[:i])
		j := strings.IndexByte(l[i:], ';')
		if j < 0 {
			return b.String()
		}
		l = l[i+j:]
	}
}

// stackOnePR reports whether a hold reason is a clash with one open PR and nothing else, the one wait
// stack_on_clash = on ends. It is not when the reason, past its shared files (stackOutsideFiles), names
// a build (one with no PR yet still waits), a load hold, a reason the brief skips a story for
// (stackOther), a second "clashes with" or a second open or in
// review (as in "x (open) on a; y (open) on b"), nor when it names a second clash by "and with", by two
// lists of shared files (stackTwoLists) or by a clash clause that names two stories (stackOneStory), or
// two PRs. Otherwise it names one PR, by URL or #<n>, or its clash clause says the story is open or in
// review. A conductor writes the reason as free text, so these rules err toward false: a reason they
// cannot read as one clash, such as a part with " on " in it, is left out, and a suggestion rests only
// on holds stack_on_clash would have started.
func stackOnePR(reason string) bool {
	l := strings.ToLower(reason)
	clause := stackClause(l)
	outside := stackOutsideFiles(l)
	if !stackOneStory(clause) || strings.Contains(l, "and with ") || stackTwoLists(l) || len(stackClash.FindAllString(outside, -1)) > 1 ||
		len(stackOpen.FindAllString(outside, -1)) > 1 || stackBuilding.MatchString(outside) || stackLoad.MatchString(outside) ||
		stackOther.MatchString(outside) {
		return false
	}
	prs := map[string]bool{}
	for _, m := range stackPR.FindAllStringSubmatch(l, -1) {
		prs[m[1]+m[2]] = true // one of the two groups is empty
	}
	return len(prs) == 1 || len(prs) == 0 && stackOpen.MatchString(clause)
}

// stackWait is one story's wait so far: when its first clash with one open PR was held, how many
// minutes such holds have held it, and when the one holding it now began (zero while another reason
// holds it).
type stackWait struct {
	first, since time.Time
	minutes      float64
}

// stackWaits is the minutes each story's build waited on a clash with one open PR (stackOnePR), for
// stories whose first such hold line is at or after since: from each such hold line to the story's next
// ok story line (its build), less any time a later hold line with another reason, such as a load hold,
// held it, as stack_on_clash would not have started it then. An ok drop line ends a wait with no build,
// which is not counted.
func stackWaits(ev []event, since time.Time) []float64 {
	open := map[string]*stackWait{}
	var waits []float64
	for _, e := range ev {
		w := open[e.target]
		switch {
		case e.cmd == "hold" && strings.HasPrefix(e.outcome, "ok ("):
			one := stackOnePR(e.outcome)
			switch {
			case one && w == nil:
				open[e.target] = &stackWait{first: e.at, since: e.at}
			case one && w.since.IsZero():
				w.since = e.at
			case !one && w != nil && !w.since.IsZero():
				w.minutes += e.at.Sub(w.since).Minutes()
				w.since = time.Time{}
			}
		case e.cmd == "story" && e.outcome == "ok" && w != nil:
			delete(open, e.target)
			if !w.since.IsZero() {
				w.minutes += e.at.Sub(w.since).Minutes()
			}
			if !w.first.Before(since) {
				waits = append(waits, w.minutes)
			}
		case e.cmd == "drop" && strings.HasPrefix(e.outcome, "ok"):
			delete(open, e.target)
		}
	}
	return waits
}

// stackFindings suggests stack_on_clash = on while it is off and the longest wait on a clash with one
// open PR (stackWaits) passed stackWaitLimit minutes; the median passing it implies the longest does.
// With it on, it prints nothing.
func stackFindings(settings map[string]string, ev []event, since time.Time) []Finding {
	if settings[stackSetting] == stackOn {
		return nil
	}
	waits := stackWaits(ev, since)
	longest, total := 0.0, 0.0
	for _, w := range waits {
		longest, total = max(longest, w), total+w
	}
	if longest <= stackWaitLimit {
		return nil
	}
	now := settings[stackSetting]
	if now == "" {
		now = "off" // the default, on a project whose settings optimise was not given
	}
	return []Finding{{Kind: KindSettings, Cost: total, Touches: []string{configFile},
		What: stackSetting + " is " + now + ", but " + count(len(waits), "clash hold", "clash holds") + " on one open PR in " + strconv.Itoa(WindowDays) +
			" days kept their stories from building: the longest for " + round(longest) + " min, the median " + round(median(waits)) +
			" min, past the " + strconv.Itoa(stackWaitLimit) + " min a wait may take",
		Fix:   "set " + stackSetting + " = " + stackOn + " (a story that clashes with one open PR starts stacked on it)",
		Title: "Set " + stackSetting + " to " + stackOn + " so a story stops waiting on one open PR"}}
}
