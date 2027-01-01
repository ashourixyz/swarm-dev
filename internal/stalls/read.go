package stalls

// The rules for reading what the adapters hand over: herdr's agent list, the tab records that name
// this project's panes, gh's open PR list, an origin URL and the saved API budget.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// paneID is a tab record's pane line, as own_panes reads it.
var paneID = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)

// OwnPanes is the pane of each tab record in texts (the files of .swarm/state), as own_panes reads
// them: the first field of each line with at most two fields whose first field is a pane id.
func OwnPanes(texts []string) []string {
	var out []string
	for _, t := range texts {
		for _, l := range strings.Split(t, "\n") {
			f := strings.Fields(l)
			if len(f) >= 1 && len(f) <= 2 && paneID.MatchString(f[0]) {
				out = append(out, f[0])
			}
		}
	}
	return out
}

// herdrList is the part of herdr agent list's JSON this package reads.
type herdrList struct {
	Result struct {
		Agents []struct {
			Name        string `json:"name"`
			PaneID      string `json:"pane_id"`
			AgentStatus string `json:"agent_status"`
		} `json:"agents"`
	} `json:"result"`
}

// retiredName is a retired agent's name, which retire_agent ends -done, -done2 and so on.
var retiredName = regexp.MustCompile(`-done[0-9]*$`)

// Conductors is each conductor herdr agent list's JSON lists in one of own's panes, as
// running_conductors keeps them: a name that starts conduct- and is not retired.
func Conductors(list []byte, own []string) ([]Agent, error) {
	var l herdrList
	if err := json.Unmarshal(list, &l); err != nil {
		return nil, fmt.Errorf("herdr agent list gave no agent list: %w", err)
	}
	out := []Agent{}
	for _, a := range l.Result.Agents {
		if strings.HasPrefix(a.Name, conductPrefix) && !retiredName.MatchString(a.Name) && slices.Contains(own, a.PaneID) {
			out = append(out, Agent{Name: a.Name, Status: a.AgentStatus})
		}
	}
	return out, nil
}

// Listed is each agent herdr agent list's JSON lists in one of own's panes, with its status.
func Listed(list []byte, own []string) ([]Agent, error) {
	var l herdrList
	if err := json.Unmarshal(list, &l); err != nil {
		return nil, fmt.Errorf("herdr agent list gave no agent list: %w", err)
	}
	out := []Agent{}
	for _, a := range l.Result.Agents {
		if slices.Contains(own, a.PaneID) {
			out = append(out, Agent{Name: a.Name, Status: a.AgentStatus})
		}
	}
	return out, nil
}

// AgentNames is the name of each agent herdr agent list's JSON lists in one of own's panes.
func AgentNames(list []byte, own []string) ([]string, error) {
	var l herdrList
	if err := json.Unmarshal(list, &l); err != nil {
		return nil, fmt.Errorf("herdr agent list gave no agent list: %w", err)
	}
	out := []string{}
	for _, a := range l.Result.Agents {
		if slices.Contains(own, a.PaneID) {
			out = append(out, a.Name)
		}
	}
	return out, nil
}

// StoryBranch is the branch a story's PR comes from.
const StoryBranch = "story/"

// conflicting is gh's mergeable for a PR that conflicts with its base.
const conflicting = "CONFLICTING"

// greenStates are the check results wait --lead's heads pass counts as green.
var greenStates = []string{"SUCCESS", "SKIPPED", "NEUTRAL"}

// check is one entry of gh's statusCheckRollup: a CheckRun's status and conclusion, or a
// StatusContext's state.
type check struct {
	Type       string `json:"__typename"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

// green reports whether a head's checks are green as wait --lead's heads pass reads them: at least one
// CheckRun, and every check's result (a StatusContext's state, a completed CheckRun's conclusion, an
// unfinished one's none) one of greenStates.
func green(roll []check) bool {
	runs := false
	for _, c := range roll {
		res := ""
		if c.Type == "StatusContext" {
			res = c.State
		} else if strings.ToUpper(c.Status) == "COMPLETED" {
			res = c.Conclusion
		}
		if !slices.Contains(greenStates, strings.ToUpper(res)) {
			return false
		}
		runs = runs || c.Type == "CheckRun"
	}
	return runs
}

// OpenPRs is each open PR of gh pr list --json url,headRefName,headRefOid,isCrossRepository on a story
// branch of the repo itself, by its story's slug, with statusCheckRollup, mergeable and isDraft too
// for its Green, Conflicting and Draft. A fork's
// PR is left out, as open_story_prs leaves it: a fork's story/<slug> branch is no build of the board's.
func OpenPRs(list []byte) (map[string]PR, error) {
	var prs []struct {
		URL  string  `json:"url"`
		Ref  string  `json:"headRefName"`
		Head string  `json:"headRefOid"`
		Fork bool    `json:"isCrossRepository"`
		Roll []check `json:"statusCheckRollup"`
		Mrg  string  `json:"mergeable"`
		Drft bool    `json:"isDraft"`
	}
	if err := json.Unmarshal(list, &prs); err != nil {
		return nil, fmt.Errorf("gh pr list gave no PR list: %w", err)
	}
	out := map[string]PR{}
	for _, p := range prs {
		if slug, ok := strings.CutPrefix(p.Ref, StoryBranch); ok && slug != "" && !p.Fork {
			out[slug] = PR{URL: p.URL, Head: p.Head, Green: green(p.Roll), Conflicting: p.Mrg == conflicting, Draft: p.Drft}
		}
	}
	return out, nil
}

// githubRepo is the owner and repo in a GitHub remote URL, in its https, ssh or scp form.
var githubRepo = regexp.MustCompile(`github\.com[:/]+([^/:\s]+)/([^/\s]+?)(\.git)?/?$`)

// RepoOf is the owner/repo a GitHub origin URL names, and false for any other URL.
func RepoOf(origin string) (string, bool) {
	m := githubRepo.FindStringSubmatch(strings.TrimSpace(origin))
	if m == nil {
		return "", false
	}
	return m[1] + "/" + m[2], true
}

// rateStopPercent is the share of a GitHub API budget under which the poll loops wait for its reset
// (bin/lib/merge.sh's RATE_STOP_PERCENT), and stalls reads no PR.
const rateStopPercent = 2

// graphqlWord starts .swarm/gh-rate's GraphQL line.
const graphqlWord = "graphql"

// Spent is why the PR reads wait, given .swarm/gh-rate's text as the gh shim and the poll loops
// leave it: a REST line `<remaining> <limit> <reset epoch>` and a GraphQL line `graphql <remaining>
// <limit> <reset epoch>`, either one alone. The reads go by the budget that has room, so they wait only
// while both are under rateStopPercent of their limits with their resets still ahead, as rate_spent
// judges each, and until the sooner reset. It is "" otherwise; a line that is missing or does not parse is
// not spent.
func Spent(rate string, now float64) string {
	var left []string
	var sooner int64
	for _, line := range strings.Split(rate, "\n") {
		f := strings.Fields(line)
		api := "REST calls"
		if len(f) == 4 && f[0] == graphqlWord {
			f, api = f[1:], "GraphQL points"
		}
		n, limit, reset, ok := budget(f)
		if !ok || n*100 >= rateStopPercent*limit || float64(reset) <= now {
			continue
		}
		left = append(left, fmt.Sprintf("%d of %d %s", n, limit, api))
		if sooner == 0 || reset < sooner {
			sooner = reset
		}
	}
	if len(left) < 2 {
		return ""
	}
	return fmt.Sprintf("GitHub's API budgets are both spent until %s, when the sooner resets (%s left)",
		time.Unix(sooner, 0).UTC().Format("2006-01-02T15:04:05Z"), strings.Join(left, " and "))
}

// budget is the remaining, limit and reset of a budget line's three fields, base 10, and false when
// they do not parse.
func budget(f []string) (left, limit, reset int64, ok bool) {
	if len(f) != 3 {
		return 0, 0, 0, false
	}
	var n [3]int64
	for i, s := range f {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v < 0 {
			return 0, 0, 0, false
		}
		n[i] = v
	}
	return n[0], n[1], n[2], true
}
