package optimise

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Run is one completed GitHub Actions run, as gh run list gives it.
type Run struct {
	ID         int64
	Head       string
	Workflow   string // its workflow's name:, which two workflow files may share
	WorkflowID int64  // its workflow's id, which is the workflow's own
	Event      string
	Conclusion string
	Attempt    int
	Minutes    float64 // from its start to its last update
}

// Workflow is what optimise reads of one .github/workflows file.
type Workflow struct {
	File       string   // its path from the repo root
	Name       string   // its name:, or its path when it has none
	MergeGroup bool     // its on: names merge_group
	Checks     []string // the check names its jobs give: each job's name:, or its id with none
}

// CI is what gh gave about the repo's CI. Read is false when gh could not read the runs; every CI
// finding, and each setting that needs them, then prints nothing.
type CI struct {
	Read      bool
	Runs      []Run              // completed runs, newest first
	Slowest   Run                // the run whose jobs and logs were read: the longest of the newest green runs
	Jobs      map[string]float64 // that run's jobs' seconds, by name
	Packages  map[string]float64 // that run's Go packages' test seconds, by import path, from its jobs' logs
	Module    string             // the module path the project's go.mod names; "" when it has none
	Reruns    map[string]int     // a check that was red on a run's attempt and green on its rerun: how many times
	Required  []string           // the default branch's required checks
	Queue     bool               // the default branch has a merge queue
	Workflows []Workflow
	// Unread is true when a workflow file could not be read: it may be the one that gives a check in
	// the queue, so no check is called one the queue never gets.
	Unread  bool
	PRsRead int // merged PRs whose reviews were read; 0 when they could not be
	BotPRs  int // of those, the PRs a bot reviewed
}

// red is the conclusions of a run that failed (never cancelled or skipped).
var red = map[string]bool{"failure": true, "timed_out": true, "startup_failure": true}

// The thresholds the CI findings use.
const (
	slowTop       = 3  // the slowest jobs and Go packages named
	neverFailRuns = 20 // the green runs a required check's workflow needs, and no red one, to call it one that never fails
	minHeads      = 3  // the PR heads the median CI time needs
)

// fileLine is go test's line for a package whose tests ended, ok or FAIL with its seconds, after the
// timestamp a job log puts before each line. An ok line may end with its coverage or [no tests to run].
// A cached result has no seconds, and a package that did not build none either, so neither matches.
var fileLine = regexp.MustCompile(`(?m)^(?:\S+Z )?(?:ok  |FAIL)\t(\S+)\t([0-9]+(?:\.[0-9]+)?)s(?:[ \t].*)?\r?$`)

// FileTimes adds the Go packages' test seconds in a job's log to times, by import path, keeping the
// larger of two.
func FileTimes(log []byte, times map[string]float64) {
	for _, m := range fileLine.FindAllSubmatch(log, -1) {
		if s, _ := strconv.ParseFloat(string(m[2]), 64); s > times[string(m[1])] {
			times[string(m[1])] = s
		}
	}
}

// packageFolder is the folder of the Go package pkg from the root of module, whose go.mod is there, and
// false when pkg is not in module or module is "".
func packageFolder(module, pkg string) (string, bool) {
	if module != "" && pkg == module {
		return ".", true
	}
	folder, in := strings.CutPrefix(pkg, module+"/")
	return folder, in && module != ""
}

// ParseWorkflow reads a workflow file's name, whether its on: names merge_group, and its jobs' check
// names. It reads the block YAML GitHub's own workflows use, line by line, with no YAML parser: a
// top-level key starts in column 0, and a job's keys sit one level under its id.
func ParseWorkflow(file string, data []byte) Workflow {
	w := Workflow{File: file, Name: file}
	section, jobIndent, keyIndent, onIndent, jobID, jobName := "", -1, -1, -1, "", ""
	flow := false // inside an on: [...] list that spans lines
	endJob := func() {
		if jobID != "" {
			check := jobID
			if jobName != "" {
				check = jobName
			}
			w.Checks = append(w.Checks, check)
		}
		jobID, jobName, keyIndent = "", "", -1
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(stripComment(raw), " \t\r")
		text := strings.TrimLeft(line, " ")
		if text == "" {
			continue
		}
		indent := len(line) - len(text)
		key, value, _ := strings.Cut(text, ":")
		key, value = strings.Trim(key, `"' `), strings.Trim(strings.TrimSpace(value), `"'`)
		if indent == 0 && strings.HasPrefix(text, "- ") && (section == "on" || section == "true") {
			// An on: list may sit in column 0, under the key.
			w.MergeGroup = w.MergeGroup || strings.TrimSpace(strings.TrimPrefix(text, "- ")) == "merge_group"
			continue
		}
		if indent == 0 {
			endJob()
			section = key
			switch key {
			case "name":
				w.Name = value
			case "on", "true": // YAML 1.1 reads a bare on as true
				w.MergeGroup = flowHas(value, "merge_group")
				flow = strings.HasPrefix(value, "[") && !strings.Contains(value, "]")
			}
			continue
		}
		switch section {
		case "on", "true":
			if flow { // an on: [...] list that goes on past its first line
				w.MergeGroup = w.MergeGroup || flowHas(text, "merge_group")
				flow = !strings.Contains(text, "]")
				continue
			}
			// An event is a key straight under on: (or a - item of a list there); a path or an input
			// that says merge_group sits deeper.
			if onIndent < 0 {
				onIndent = indent
			}
			if indent == onIndent && strings.Trim(strings.TrimPrefix(key, "- "), `"' `) == "merge_group" {
				w.MergeGroup = true
			}
		case "jobs":
			if jobIndent < 0 {
				jobIndent = indent
			}
			if indent == jobIndent {
				endJob()
				jobID = key
			} else if jobID != "" && indent > jobIndent {
				if keyIndent < 0 {
					keyIndent = indent // the job's own keys; a step's or a with:'s name: sits deeper
				}
				if indent == keyIndent && key == "name" {
					jobName = value
				}
			}
		}
	}
	endJob()
	return w
}

// flowHas reports whether a piece of a flow list or map, such as "[push, merge_group]" or
// "{pull_request: {}, merge_group: {}}", names event: an item, or a map item's key.
func flowHas(piece, event string) bool {
	for _, item := range strings.Split(piece, ",") {
		key, _, _ := strings.Cut(strings.Trim(item, "[]{} "), ":")
		if strings.Trim(key, `"'{[ `) == event {
			return true
		}
	}
	return false
}

// stripComment drops a # comment that starts the line or follows a space.
func stripComment(line string) string {
	for i := 0; i < len(line); i++ {
		if line[i] == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
			return line[:i]
		}
	}
	return line
}

// medianCI is the median, over the PR heads with a green pull_request run, of the longest such run on
// each head: how long a PR waits on CI. ok is false with fewer than minHeads heads.
func medianCI(ci CI) (minutes float64, heads int, ok bool) {
	longest := map[string]float64{}
	for _, r := range ci.Runs {
		if r.Event == "pull_request" && r.Conclusion == "success" && r.Minutes > longest[r.Head] {
			longest[r.Head] = r.Minutes
		}
	}
	xs := make([]float64, 0, len(longest))
	for _, m := range longest {
		xs = append(xs, m)
	}
	return median(xs), len(xs), len(xs) >= minHeads
}

// top is the names of m by value, largest first, at most n of them.
func top(m map[string]float64, n int) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		if m[names[i]] != m[names[j]] {
			return m[names[i]] > m[names[j]]
		}
		return names[i] < names[j]
	})
	if len(names) > n {
		names = names[:n]
	}
	return names
}

func ciFindings(ci CI) []Finding {
	if !ci.Read {
		// The required checks, the queue and the workflow files need no run history; the rest do.
		return requiredFindings(ci)
	}
	var out []Finding
	runsOf := 0 // the runs of the slowest run's workflow: each one waits on its slowest job
	for _, r := range ci.Runs {
		if r.WorkflowID == ci.Slowest.WorkflowID {
			runsOf++
		}
	}
	run := "run " + strconv.FormatInt(ci.Slowest.ID, 10) + " (" + ci.Slowest.Workflow + ")"
	for _, j := range top(ci.Jobs, slowTop) {
		out = append(out, Finding{Kind: KindCI, Cost: ci.Jobs[j] / 60 * float64(runsOf),
			What:  "job " + strconv.Quote(j) + " took " + round(ci.Jobs[j]) + " s in " + run + ", one of its " + strconv.Itoa(len(ci.Jobs)) + " jobs, and the workflow ran " + count(runsOf, "time", "times") + " of the last " + strconv.Itoa(len(ci.Runs)) + " runs",
			Fix:   "split the job, or cut what it waits on",
			Title: "CI's " + j + " job no longer sets the floor of every run"})
	}
	for _, pkg := range top(ci.Packages, slowTop) {
		name, touches := pkg, []string(nil)
		if folder, in := packageFolder(ci.Module, pkg); in {
			touches = []string{folder}
			if folder != "." {
				name = folder
			}
		}
		out = append(out, Finding{Kind: KindCI, Cost: ci.Packages[pkg] / 60 * float64(runsOf), Touches: touches,
			What:  "the tests of package " + name + " took " + round(ci.Packages[pkg]) + " s in " + run + ", of the " + count(len(ci.Packages), "package", "packages") + " its logs timed",
			Fix:   "split the job that runs it into shards, or cut its slowest tests (go test -v prints each one's seconds)",
			Title: name + "'s tests no longer set a floor on every CI run"})
	}
	ciMin, _, _ := medianCI(ci)
	if ciMin == 0 {
		ciMin = ci.Slowest.Minutes
	}
	for _, check := range sortedKeys(ci.Reruns) {
		n := ci.Reruns[check]
		out = append(out, Finding{Kind: KindCI, Cost: float64(n) * ciMin,
			What:  "check " + strconv.Quote(check) + " was red, then green on a rerun of the same head, " + count(n, "time", "times") + " in the last " + strconv.Itoa(len(ci.Runs)) + " runs",
			Fix:   "find why it flakes from a red run's log and fix the test or the code under it",
			Title: "CI's " + check + " check no longer fails and passes on the same head"})
	}
	out = append(out, requiredFindings(ci)...)
	return out
}

// mayGive reports whether any of w's jobs matches check by any of checkWorkflows' ways.
func mayGive(w Workflow, check string) bool {
	return slices.ContainsFunc(w.Checks, func(c string) bool {
		return c == check || filled(c, check) || strings.HasPrefix(check, c+" (")
	})
}

// checkWorkflows is every workflow of the first way of matching that any does, in the order given: a check
// two workflows give, such as one for PRs and one for the queue, has both.
func checkWorkflows(workflows []Workflow, check string) []*Workflow {
	tiers := []func(c string) bool{
		func(c string) bool { return c == check },
		func(c string) bool { return filled(c, check) },
		func(c string) bool { return strings.HasPrefix(check, c+" (") },
	}
	for _, match := range tiers {
		var out []*Workflow
		for i := range workflows {
			if slices.ContainsFunc(workflows[i].Checks, match) {
				out = append(out, &workflows[i])
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// filled reports whether check is name, a job name: with one or more ${{ }}, with each filled in: the
// text around them appears in check whole and in order, from its start to its end.
func filled(name, check string) bool {
	var lits []string
	for rest := name; ; {
		lit, after, found := strings.Cut(rest, "${{")
		lits = append(lits, lit)
		if !found {
			break
		}
		if _, rest, found = strings.Cut(after, "}}"); !found {
			return false
		}
	}
	if len(lits) < 2 || lits[0] == "" && lits[len(lits)-1] == "" || !strings.HasPrefix(check, lits[0]) {
		return false
	}
	at := len(lits[0])
	for _, lit := range lits[1 : len(lits)-1] {
		i := strings.Index(check[at:], lit)
		if i < 0 {
			return false
		}
		at += i + len(lit)
	}
	return strings.HasSuffix(check[at:], lits[len(lits)-1])
}

// requiredFindings is the required checks that come from a workflow the merge queue does not run,
// and those whose workflow never failed in neverFailRuns runs or more.
func requiredFindings(ci CI) []Finding {
	var out []Finding
	for _, check := range ci.Required {
		all := checkWorkflows(ci.Workflows, check)
		if len(all) == 0 {
			continue // a check no workflow file gives, such as an app's
		}
		w := all[0]
		// Any workflow that may give it, by any way of matching, may give it in the queue.
		if ci.Queue && !ci.Unread && !slices.ContainsFunc(ci.Workflows, func(w Workflow) bool { return w.MergeGroup && mayGive(w, check) }) {
			out = append(out, Finding{Kind: KindCI, Cost: Blocking, Touches: []string{w.File},
				What:  "required check " + strconv.Quote(check) + " comes from " + w.File + ", which does not run on merge_group, so the merge queue waits for a check that never comes",
				Fix:   "add merge_group to " + w.File + "'s on:",
				Title: w.File + " runs in the merge queue, where " + check + " is required"})
		}
		// A rerun's earlier attempt may have failed, and gh run list gives only the last attempt's
		// conclusion: a workflow with one is not shown to fail none.
		green, reds := 0, 0
		for _, r := range ci.Runs {
			switch {
			case r.Workflow != w.Name:
			case red[r.Conclusion] || r.Attempt > 1:
				reds++
			case r.Conclusion == "success":
				green++
			}
		}
		// The runs name their workflow by name:, so two files that share one cannot be told apart.
		shared := slices.ContainsFunc(ci.Workflows, func(o Workflow) bool { return o.Name == w.Name && o.File != w.File })
		if green >= neverFailRuns && reds == 0 && !shared {
			out = append(out, Finding{Kind: KindCI, Cost: 0, Touches: []string{w.File},
				What:  "required check " + strconv.Quote(check) + " (" + w.File + "): its workflow passed " + strconv.Itoa(green) + " of the last runs and failed none",
				Fix:   "break what it guards and see it go red; if it cannot, stop requiring it",
				Title: "The required " + check + " check is shown to fail when what it guards breaks"})
		}
	}
	return out
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
