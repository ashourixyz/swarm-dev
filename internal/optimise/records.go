package optimise

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// event is one events.tsv line: its time, command, target and outcome (with no key=value tail), and
// its tail's fields.
type event struct {
	at                   time.Time
	cmd, target, outcome string
	fields               map[string]string
}

// eventFields is how many columns an events.tsv line has.
const eventFields = 5

// parseEvents reads events.tsv, skipping a line that is torn or has a time that does not parse.
func parseEvents(data []byte) []event {
	var out []event
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != eventFields {
			continue
		}
		at, err := time.Parse(time.RFC3339, f[0])
		if err != nil {
			continue
		}
		out = append(out, event{at: at, cmd: f[1], target: f[2], outcome: eventsoutcome.Outcome(f), fields: eventsoutcome.Fields(f)})
	}
	return out
}

// testRun is one ended run in scripts/test.sh's log, .swarm/test-runs.tsv.
type testRun struct {
	filter, branch string
	seconds        float64
	status         int
}

// The columns of a test-runs.tsv line that optimise reads, and how many a line has.
const (
	trStart, trSeconds, trFilter, trBranch, trStatus, trPID = 0, 2, 4, 5, 9, 10
	trFields                                                = 11
	trInterrupted                                           = 128 // a status from here up is a run a signal stopped
)

// parseTestRuns reads test-runs.tsv's end lines whose start is at or after since, less the
// interrupted and torn ones, as flow's test_runs section does.
func parseTestRuns(data []byte, since time.Time) []testRun {
	var out []testRun
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		f := strings.Split(line, "\t")
		if i == len(lines)-1 || len(f) != trFields || !digits(f[trSeconds]) || !digits(f[trStatus]) || !digits(f[trPID]) {
			continue // the last piece has no newline (torn, or the empty tail), or a start line
		}
		at, err := time.Parse(time.RFC3339, f[trStart])
		status, _ := strconv.Atoi(f[trStatus])
		if err != nil || at.Before(since) || status >= trInterrupted {
			continue
		}
		secs, _ := strconv.Atoi(f[trSeconds])
		out = append(out, testRun{filter: f[trFilter], branch: f[trBranch], seconds: float64(secs), status: status}) // outcome-scan: ok test-runs.tsv's filter, not events.tsv's outcome
	}
	return out
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// UnionFile reports whether path is one of the append-only list files swarm.sh merge keeps both sides
// of in a conflict. It is the same set as internal/listfile's, which merge's Union (internal/merge) reads.
func UnionFile(path string) bool {
	if strings.HasPrefix(path, "docs/port/") {
		rest := strings.TrimPrefix(path, "docs/port/")
		return !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".tsv")
	}
	switch path {
	case "tests/nopy_list.txt", "tests/speed_list.txt", "scripts/test-map.tsv":
		return true
	}
	return false
}

// clashHold is one hold of a ready story on a clash, from its first hold line to the story's build.
type clashHold struct {
	slug    string
	start   time.Time
	minutes float64
	shared  []string // the file:part entries its reason names
	unread  bool     // its reason names something else too, which may be a file
}

// clashTop is how many file:part entries the clash findings name at most.
const clashTop = 5

// manyStories is how many held stories on one shared file make it a file many stories add to.
const manyStories = 3

// clashHolds is the clash holds that ended in a build, started at or after since: flow's holds, an
// episode from a story's first hold line to its next ok story line (an ok drop line ends one with no
// build). A reason counts as a clash when it names the shared files after " on ", as a conductor's
// `clashes with <story> (building) on <file>:<part>` does.
func clashHolds(ev []event, since time.Time, roots map[string]bool) []clashHold {
	open := map[string]*clashHold{}
	var done []clashHold
	for _, e := range ev {
		switch {
		case e.cmd == "hold" && strings.HasPrefix(e.outcome, "ok (") && strings.HasSuffix(e.outcome, ")"):
			if open[e.target] == nil {
				shared, unread := sharedEntries(e.outcome[4:len(e.outcome)-1], roots)
				open[e.target] = &clashHold{slug: e.target, start: e.at, shared: shared, unread: unread}
			}
		case e.cmd == "story" && e.outcome == "ok" && open[e.target] != nil:
			h := open[e.target]
			delete(open, e.target)
			h.minutes = e.at.Sub(h.start).Minutes()
			if len(h.shared) > 0 && !h.start.Before(since) {
				done = append(done, *h)
			}
		case e.cmd == "drop" && strings.HasPrefix(e.outcome, "ok"):
			delete(open, e.target)
		}
	}
	return done
}

// sharedEntries is the file:part entries a hold reason names after " on ", up to a ";": each split on
// ", " and " and ", kept when its file has no space and has a / or a ., or a :part after it, as
// Makefile:test does, or is a file in the project's root (roots), as a bare Makefile is. A bare word such
// as "both" is no file.
// unread is true when a piece is not read as a file: a bare name such as Makefile may be one, so a hold
// with one is never counted as sharing list files only.
func sharedEntries(reason string, roots map[string]bool) (out []string, unread bool) {
	_, after, ok := strings.Cut(reason, " on ")
	if !ok || !strings.Contains(strings.ToLower(reason), "clash") {
		return nil, false
	}
	after, _, _ = strings.Cut(after, ";")
	for _, piece := range strings.Split(strings.ReplaceAll(after, " and ", ", "), ", ") {
		piece = strings.TrimSpace(strings.TrimRight(piece, ")"))
		file, part, hasPart := strings.Cut(piece, ":")
		if file != "" && !strings.ContainsAny(file, " \t") && (strings.ContainsAny(file, "/.") || hasPart && part != "" || roots[file]) {
			out = append(out, piece)
		} else if piece != "" {
			unread = true
		}
	}
	return out, unread
}

// clashTally is the clash holds behind one file:part entry, or behind one list file.
type clashTally struct {
	entry   string
	minutes float64
	holds   int
	stories map[string]bool
}

func clashFindings(ev []event, since time.Time, roots map[string]bool) []Finding {
	tallies := map[string]*clashTally{}
	byFile := map[string]map[string]bool{} // a shared file that is not a list file: the stories held on it
	for _, h := range clashHolds(ev, since, roots) {
		counted := map[string]bool{} // a hold counts once for each key, though it names two parts of a list file
		onlyLists := !h.unread       // a hold that shares a list file and code would still wait on the code
		for _, entry := range h.shared {
			file, _, _ := strings.Cut(entry, ":")
			onlyLists = onlyLists && UnionFile(file)
		}
		for _, entry := range h.shared {
			file, _, _ := strings.Cut(entry, ":")
			key := entry
			if UnionFile(file) {
				if !onlyLists {
					continue
				}
				key = file // merge unions the whole file, whatever the part
			}
			if counted[key] {
				continue
			}
			counted[key] = true
			if !UnionFile(file) {
				if byFile[file] == nil {
					byFile[file] = map[string]bool{}
				}
				byFile[file][h.slug] = true
			}
			t := tallies[key]
			if t == nil {
				t = &clashTally{entry: key, stories: map[string]bool{}}
				tallies[key] = t
			}
			t.minutes += h.minutes
			t.holds++
			t.stories[h.slug] = true
		}
	}
	list := make([]*clashTally, 0, len(tallies))
	for _, t := range tallies {
		list = append(list, t)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].minutes != list[j].minutes {
			return list[i].minutes > list[j].minutes
		}
		return list[i].entry < list[j].entry
	})
	if len(list) > clashTop {
		list = list[:clashTop]
	}
	var out []Finding
	for _, t := range list {
		file, _, _ := strings.Cut(t.entry, ":")
		f := Finding{Kind: KindClash, Cost: t.minutes, Touches: []string{file}, // a list file's fix is in the clash rule: none, below
			What: t.entry + " held " + count(len(t.stories), "story", "stories") + " " + round(t.minutes) + " min in " +
				count(t.holds, "clash hold", "clash holds") + " in " + strconv.Itoa(WindowDays) + " days"}
		switch {
		case UnionFile(file):
			f.What += "; it is a list file swarm.sh merge already unions, so the holds bought nothing"
			f.Fix = "count no clash between two stories whose only shared touches are list files merge unions"
			f.Title = "Stories that only add rows to " + file + " no longer wait on each other"
			f.Touches = nil // the fix is in the clash rule, which the lead scopes before it sets the story ready
		case len(byFile[file]) >= manyStories:
			f.What += "; " + strconv.Itoa(len(byFile[file])) + " stories in all were held on " + file
			f.Fix = "give each entry of " + file + " a file of its own in a folder, as the Go port registers each command from its own file"
			f.Title = "The entries of " + t.entry + " get a file each, so stories no longer clash on them"
		default:
			f.Fix = "split " + file + " along the part these stories share, so each names a part of its own"
			f.Title = "Stories no longer clash on " + t.entry
		}
		out = append(out, f)
	}
	return out
}

// answerHold is the text of a merge hold whose PR's answer decides it: the user reads it and merges
// by hand when the hold was wrong.
const answerHold = "the user reads the PR's answer"

// prURL is a GitHub pull request URL in a review line's outcome.
var prURL = regexp.MustCompile(`https://github\.com/[^/ ]+/[^/ ]+/pull/[0-9]+`)

// onePR is the PR a review line's outcome names, and its other URLs, or "" when it names none, or
// several PRs: the merge line names only the story, so which of them was held is unknown. URLs that
// differ only in their owner may be one PR, named under a repo's old owner and its new one; cmd/swarm
// asks GitHub whether they name one repo before it reads the PR (HoldCase.Aliases).
func onePR(outcome string) (string, []string) {
	urls := prURL.FindAllString(outcome, -1)
	// The repo's name and the number, past the owner: a repo move changes only the owner.
	same := func(u string) string {
		return u[strings.Index(u[len("https://github.com/"):], "/")+len("https://github.com/"):]
	}
	for _, u := range urls[min(1, len(urls)):] {
		if same(u) != same(urls[0]) {
			return "", nil
		}
	}
	if len(urls) == 0 {
		return "", nil
	}
	var aliases []string
	for _, u := range urls[1:] {
		if u != urls[0] && !slices.Contains(aliases, u) {
			aliases = append(aliases, u)
		}
	}
	return urls[0], aliases
}

// HoldCase is a merge hold that asked for the PR's answer and ended with its story finished by its PR,
// with no swarm.sh merge passing after it: the PR was merged by hand. PR is the story's PR, from its
// newest review line before the end, or empty when none names one.
type HoldCase struct {
	Slug, Kind, PR string
	Aliases        []string // the story's review line's other URLs for PR, under another owner
	Start, End     time.Time
}

// holdCases is the merge holds started at or after since that asked for the PR's answer: those merged
// by hand, and how many there were of each kind in all. A story's holds until it merges are one.
func holdCases(ev []event, since time.Time) ([]HoldCase, map[string]int) {
	open, pr, alias := map[string]HoldCase{}, map[string]string{}, map[string][]string{}
	var cases []HoldCase
	handMerged := map[string]int{} // a slug's last case, by index, until another hold opens for it
	all := map[string]int{}
	for _, e := range ev {
		h, isOpen := open[e.target]
		switch {
		case e.cmd == "review" && strings.HasPrefix(e.outcome, "ok"):
			u, aliases := onePR(e.outcome)
			pr[e.target], alias[e.target] = u, aliases
		case e.cmd == "merge" && strings.HasPrefix(e.outcome, "held:") && strings.Contains(e.outcome, answerHold) && e.fields["hold"] != "":
			if !isOpen {
				open[e.target] = HoldCase{Slug: e.target, Kind: e.fields["hold"], Start: e.at}
				delete(handMerged, e.target)
			}
		case e.cmd == "merge" && strings.HasPrefix(e.outcome, "ok") && isOpen:
			delete(open, e.target)
			if !h.Start.Before(since) {
				all[h.Kind]++
			}
		case e.cmd == "merge" && strings.HasPrefix(e.outcome, "ok"):
			// Another session's reconcile can log the finish before swarm.sh merge logs its ok: the merge
			// passed the hold after all, so the case is no hand merge.
			if i, ok := handMerged[e.target]; ok {
				cases[i].Slug = ""
				delete(handMerged, e.target)
			}
		case e.cmd == "reconcile" && e.outcome == "ok (reopened)":
			delete(open, e.target) // its PR closed unmerged: the next build's hold starts its own episode
		case e.cmd == "reconcile" && (e.outcome == "ok (finished by its PR)" || e.outcome == "ok (finished)") && isOpen:
			delete(open, e.target)
			if !h.Start.Before(since) {
				all[h.Kind]++
				h.End, h.PR, h.Aliases = e.at, pr[e.target], alias[e.target]
				handMerged[e.target] = len(cases)
				cases = append(cases, h)
			}
		}
	}
	kept := cases[:0]
	for _, h := range cases {
		if h.Slug != "" {
			kept = append(kept, h)
		}
	}
	return kept, all
}

// HoldCases is the merge holds in the window merged by hand, whose PRs cmd/swarm reads the last commit
// of for Input.LastCommits.
func HoldCases(events []byte, now time.Time) []HoldCase {
	cases, _ := holdCases(parseEvents(events), now.Add(-WindowDays*24*time.Hour))
	return cases
}

// holdFindings is, per kind, the merge holds that asked for the PR's answer, were merged by hand, and
// whose PR had no commit after the hold (lastCommit, by PR URL): nothing changed, so the answer showed
// the hold false. A hold whose PR or last commit is unknown is not counted false.
func holdFindings(ev []event, since time.Time, lastCommit map[string]time.Time) []Finding {
	cases, all := holdCases(ev, since)
	falseN, falseMin := map[string]int{}, map[string]float64{}
	for _, h := range cases {
		if c, ok := lastCommit[h.PR]; ok && h.PR != "" && !c.After(h.Start) {
			falseN[h.Kind]++
			falseMin[h.Kind] += h.End.Sub(h.Start).Minutes()
		}
	}
	kinds := make([]string, 0, len(falseN))
	for k := range falseN {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	var out []Finding
	for _, k := range kinds {
		out = append(out, Finding{Kind: KindHold, Cost: falseMin[k],
			What: strconv.Itoa(falseN[k]) + " of " + strconv.Itoa(all[k]) + " " + k + " holds that ended in " + strconv.Itoa(WindowDays) +
				" days ended in a hand merge after the PR's answer, with no commit after the hold, so the user ruled them false; they waited " + round(falseMin[k]) + " min",
			Fix:   "read those PRs' answers for what the " + k + " check flags that it should pass, and fix the check",
			Title: "The " + k + " merge hold no longer holds PRs its answer shows are fine"})
	}
	return out
}
