package merge

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The pane check: bin/lib/merge.sh's merge_caller, which says whether the pane running swarm.sh merge
// may merge the PR. start_agent's guard blocks only a bare `gh pr merge`, so this is what stops a
// builder merging through swarm.sh. Outside herdr it is the lead's own session. Inside herdr the pane
// must be one this project did not start (the lead's); with merge = agent and no --lead, a
// conductor's; or, under either setting, review-<slug>'s for a PR on story <slug>'s prs: line, with no
// flag. --asked-file merges from neither of those two. A pane it cannot identify may not merge. The
// binary's merge (cmd/swarm/merge.go) fills CallerReads.

// callerMergeAgent is the merge setting under which a conductor's pane may merge.
const callerMergeAgent = "agent"

// callerConductPrefix starts a conductor's herdr name, and callerRetired ends a retired agent's once
// callerDigits, the -done<N> a second retire adds, are cut.
const (
	callerConductPrefix = "conduct-"
	callerRetired       = "-done"
	callerDigits        = "0123456789"
)

// CallerIn is what CallerWhy judges the pane by.
type CallerIn struct {
	URL      string // the PR's URL, as merge was given it
	Flag     string // merge's route flag: "", --board, --lead or --release
	Asked    bool   // merge was given --asked-file, which goes with no route flag
	HerdrEnv string // HERDR_ENV
	PaneID   string // HERDR_PANE_ID
	Merge    string // the merge setting
	StateDir string // the project's state dir, which holds the tab records
}

// CallerReads are CallerWhy's reads. Each is called only where merge_caller reaches it, in its order.
type CallerReads struct {
	Store      iface.Store                        // the state dir's files
	Agents     func() ([]byte, error)             // herdr's agent list, its JSON; an error is a list that failed
	OwnPanes   func() []string                    // the panes this project started (own_panes); none when the read fails
	ReviewPane func(agents []byte) string         // <slug> when the pane is review-<slug>'s by exact record (review_pane), else ""
	PRStories  func(url string) ([]string, error) // each story whose prs: line names url (pr_stories)
}

// CallerWhy is merge_caller: why the pane may not merge in.URL, or "" when it may. Its checks, in
// bash's order (bin/lib/merge.sh:251-277):
//   - outside herdr (no HERDR_ENV) it may, and nothing is read;
//   - with no HERDR_PANE_ID, a state dir it cannot read or a failed agent list, whose pane this is is
//     unknown, so it may not;
//   - a pane this project did not start may;
//   - under merge = agent with no --lead, a conductor's pane may (callerConductor), but not with
//     --asked-file, which has a line of its own;
//   - a review pane may only for its story's PR, with no flag and no --asked-file (callerReviewWhy);
//   - any other pane this project started may not, --lead's with its own line.
func CallerWhy(in CallerIn, r CallerReads) string {
	if in.HerdrEnv == "" {
		return ""
	}
	if in.PaneID == "" {
		return "inside herdr with no HERDR_PANE_ID, the pane running this is unknown"
	}
	if why := callerStateWhy(r.Store, in.StateDir); why != "" {
		return why
	}
	agents, err := r.Agents()
	if err != nil {
		return "herdr cannot list its agents, so whose pane this is is unknown"
	}
	if !slices.Contains(r.OwnPanes(), in.PaneID) {
		return ""
	}
	if in.Merge == callerMergeAgent && in.Flag != LeadFlag && callerConductor(agents, in.PaneID) {
		if in.Asked {
			return "pane " + in.PaneID + " is a conductor's, and " + routeAsked + " merges only from the lead's own pane"
		}
		return ""
	}
	if slug := r.ReviewPane(agents); slug != "" {
		return callerReviewWhy(in, slug, r.PRStories)
	}
	if in.Flag == LeadFlag {
		return "pane " + in.PaneID + " is one this project started, and " + LeadFlag + " merges only from the lead's own pane"
	}
	return "pane " + in.PaneID + " is one this project started, and only a conductor with merge = agent, or review-<slug> for story <slug>'s PR, merges from one"
}

// callerStateWhy is why dir, the state dir, leaves the pane unknown, or "": a dir that is there but
// cannot be read or searched (bash's -r and -x), or a regular file in it, outside its dot names, that
// cannot be read. Any file counts, not only tab records. A dir stat cannot reach is not there (-e),
// and passes. A state dir that is a file is refused, where bash's -x passes one with an execute bit.
func callerStateWhy(st iface.Store, dir string) string {
	if _, err := st.Stat(dir); err != nil {
		return ""
	}
	why := "cannot read " + dir + ", so whose pane this is is unknown"
	entries, err := st.ReadDir(dir)
	if err != nil {
		return why
	}
	if _, err := st.Stat(dir + "/."); err != nil {
		return why
	}
	for _, e := range entries {
		f := dir + "/" + e.Name()
		if strings.HasPrefix(e.Name(), ".") || !st.IsFile(f) {
			continue
		}
		if _, err := st.ReadFile(f); err != nil {
			return "cannot read " + f + ", so whose pane this is is unknown"
		}
	}
	return ""
}

// callerConductor is merge_caller's Python over herdr's agent list: any agent whose pane_id is pane
// and whose name starts conduct- and, its trailing digits cut, does not end -done. No tab record or
// agents.tsv line is read, so it is looser than paneagent's conductor role. Python's any() stops at
// the first match, and what it raises before one (a list that does not parse, a value that is not
// what it subscripts, an agent in pane whose name is no string) reads as no conductor, as bash's
// quiet failure of the json helper does.
func callerConductor(list []byte, pane string) bool {
	d, err := Loads(string(list))
	if err != nil {
		return false
	}
	res, _ := callerGet(d, "result")
	agents, _ := callerGet(res, "agents")
	all, _ := agents.([]any)
	for _, v := range all {
		a, ok := v.(*Object)
		if !ok {
			return false
		}
		if id, _ := callerGet(a, "pane_id"); id != pane {
			continue
		}
		n, has := a.Get("name")
		if !has {
			continue
		}
		name, ok := n.(string)
		if !ok {
			return false
		}
		if strings.HasPrefix(name, callerConductPrefix) && !strings.HasSuffix(strings.TrimRight(name, callerDigits), callerRetired) {
			return true
		}
	}
	return false
}

// callerGet is v[key] for a dict v, with whether v is one that has key.
func callerGet(v any, key string) (any, bool) {
	o, ok := v.(*Object)
	if !ok {
		return nil, false
	}
	return o.Get(key)
}

// callerReviewWhy is why review-<slug>'s pane may not merge in.URL, or "": it merges with no flag,
// --asked-file included, and only a PR on story <slug>'s prs: line. stories is read only past the flag.
func callerReviewWhy(in CallerIn, slug string, stories func(string) ([]string, error)) string {
	flag := in.Flag
	if in.Asked {
		flag = routeAsked
	}
	if flag != "" {
		return "review-" + slug + " merges only story " + slug + "'s PR, never with " + flag
	}
	s, err := stories(in.URL)
	if err != nil {
		return "a story on the board cannot be read, so whether " + in.URL + " is story " + slug + "'s is unknown"
	}
	if !slices.Contains(s, slug) {
		return "review-" + slug + " merges only a PR on story " + slug + "'s prs: line, and " + in.URL + " is not on it"
	}
	return ""
}
