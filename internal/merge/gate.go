package merge

// ci_gate's gate mode, `_ci-gate gate <owner/repo> <sha>`: the bare head read with its reads bounded,
// which CI's board-only gate (internal/boardonly) runs on each try of its wait. head pages through
// every 100 check runs, so a base past 100 costs a read per page; gate makes at most two reads
// whatever the base holds.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

func init() { registerMode("gate", gateMode) }

// gateCounts asks for the commit's check runs and statuses counted by state, which GitHub gives in
// one read however many there are: the rollup the commit's checks show. It counts a check run of each
// workflow run, so an old red one that a newer run replaced counts too.
const gateCounts = "query($o: String!, $r: String!, $s: GitObjectID!) { repository(owner: $o, name: $r) { " +
	"object(oid: $s) { ... on Commit { statusCheckRollup { contexts(first: 1) { " +
	"checkRunCount checkRunCountsByState { state count } " +
	"statusContextCount statusContextCountsByState { state count } } } } } } }"

// countKind is how gate reads one half of the counts: its total and by-state fields, the noun its
// lines name, and the states, in lower case, that pass and that wait. Every other state is red, an
// unknown one too, as judge has a conclusion it does not know.
type countKind struct {
	total, byState, noun string
	ok, wait             []string
}

// runCounts judges check runs as judge does: a run not completed waits (its state is its status),
// and a completed one passes with a conclusion in okConclusions (its state is its conclusion).
// COMPLETED, a completed run with no conclusion, is red, as judge has a None conclusion.
var runCounts = countKind{total: "checkRunCount", byState: "checkRunCountsByState", noun: "check runs",
	ok: okConclusions, wait: []string{"queued", "in_progress", "waiting", "pending", "requested"}}

// statusCounts judges statuses as checks does: pending waits, success passes. EXPECTED, a required
// context not yet reported, which REST's statuses never list, waits, so it never passes a commit.
var statusCounts = countKind{total: "statusContextCount", byState: "statusContextCountsByState", noun: "statuses",
	ok: []string{"success"}, wait: []string{"pending", "expected"}}

// gateMode reads sha's first page of check runs, one read. When that page holds them all, it reads
// the statuses and judges both as head's bare form does, but for an old red check that a newer run
// replaced (replaced.go): gate keeps it, red, as telling it apart takes a third read, of workflow runs,
// which CI's token may not make. It keeps a base's failed Dependabot update (dependabot.go) for the same
// reason. A release PR then runs its jobs in full. When the base has more check runs than one page, it judges the commit by gateCounts in place of the other
// pages and the statuses, one read more, with a line per state that has any: "<n> check runs
// (<state>)" or "<n> statuses (<state>)". Its exits are head's either way. It reads gh directly,
// never through the poll cache, which no CI run sets up.
func gateMode(d Deps, repo string, args []string) (int, error) {
	if len(args) != 1 {
		return 0, errors.New("gate takes <owner/repo> <sha>")
	}
	ctx, h, sha := cigateContext(d), hostCalls{d.Host}, args[0]
	commit := "repos/" + repo + "/commits/" + sha
	runs, total, err := h.firstPage(ctx, commit+"/check-runs?per_page=100", "check_runs")
	if err != nil {
		return 0, err
	}
	var v verdict
	if below(len(runs), total) {
		v, err = h.countVerdict(ctx, repo, sha)
	} else {
		v, err = h.onePageVerdict(ctx, commit, checkCall{repo: repo, sha: sha, keepOld: true, read: &checkRead{runs: runs}})
	}
	if err != nil {
		return 0, err
	}
	return headVerdict(d, v, nil), nil
}

// onePageVerdict reads the statuses and judges them with c's runs, as head's bare form does.
func (h hostCalls) onePageVerdict(ctx context.Context, commit string, c checkCall) (verdict, error) {
	sts, err := h.pages(ctx, commit+"/status?per_page=100", "statuses")
	if err != nil {
		return verdict{}, err
	}
	c.read.sts = sts
	v, _, err := h.checks(ctx, c)
	return v, err
}

// firstPage is gh api path's one page: its items under key and its total_count, as pageItems reads
// a page. An answer that is not one such page is the Err "unreadable answer for <path>".
func (h hostCalls) firstPage(ctx context.Context, path, key string) ([]*Object, Int, error) {
	s, err := h.gh(ctx, "api", path)
	if err != nil {
		return nil, "", err
	}
	docs, err := splitDocs(path, s)
	if err != nil {
		return nil, "", err
	}
	if len(docs) == 1 {
		if items, total, ok := pageOf(docs[0], key); ok {
			return items, total, nil
		}
	}
	return nil, "", errf("unreadable answer for %s", path)
}

// countVerdict is sha's verdict from gateCounts. With no check run, "no check runs" waits first, as
// checks has it. An answer of another shape, or whose counts do not add up to their total, is an Err
// that starts "unreadable GraphQL answer: ".
func (h hostCalls) countVerdict(ctx context.Context, repo, sha string) (verdict, error) {
	owner, name, err := ownerAndName(repo)
	if err != nil {
		return verdict{}, err
	}
	r, err := h.graphql(ctx, gateCounts, strVar("o", owner), strVar("r", name), strVar("s", sha))
	if err != nil {
		return verdict{}, err
	}
	var conns any = r
	for _, step := range [][2]string{{"object", "repository"}, {"statusCheckRollup", "object"}, {"contexts", "statusCheckRollup"}} {
		if conns, err = member(conns, step[0], step[1]); err != nil {
			return verdict{}, err
		}
	}
	var v verdict
	runs, err := v.addCounts(conns, runCounts)
	if err == nil && runs == 0 {
		v.wait = append([]string{"no check runs"}, v.wait...)
	}
	if err == nil {
		_, err = v.addCounts(conns, statusCounts)
	}
	return v, err
}

// addCounts adds a line to v for each of k's states with a count, red, waiting or passing as k has
// the state, and gives k's total.
func (v *verdict) addCounts(conns any, k countKind) (int, error) {
	total, err := gqlCount(conns, k.total, "contexts")
	if err != nil {
		return 0, err
	}
	list, err := member(conns, k.byState, "contexts")
	if err != nil {
		return 0, err
	}
	states, ok := list.([]any)
	if !ok {
		return 0, errf("%s%s is not a list", gqlUnreadable, k.byState)
	}
	sum := 0
	for _, s := range states {
		state, n, err := stateCount(s, k.byState)
		if err != nil {
			return 0, err
		}
		if sum += n; n == 0 {
			continue
		}
		line := fmt.Sprintf("%d %s (%s)", n, k.noun, state)
		switch {
		case slices.Contains(k.ok, state):
			v.ok = append(v.ok, line)
		case slices.Contains(k.wait, state):
			v.wait = append(v.wait, line)
		default:
			v.red = append(v.red, line)
		}
	}
	if sum != total {
		return 0, errf("%s%s adds up to %d, not %s's %d", gqlUnreadable, k.byState, sum, k.total, total)
	}
	return total, nil
}

// stateCount is one entry of a by-state list: its state in lower case and its count.
func stateCount(s any, list string) (string, int, error) {
	state, err := member(s, "state", list+"'s entry")
	if err != nil {
		return "", 0, err
	}
	name, ok := state.(string)
	if !ok {
		return "", 0, errf("%sa state in %s is not a string", gqlUnreadable, list)
	}
	n, err := gqlCount(s, "count", list+"'s entry")
	return strings.ToLower(name), n, err
}

// gqlCount is v[key], where what names v, as a whole number of at least 0: encoding/json gives a
// float64.
func gqlCount(v any, key, what string) (int, error) {
	got, err := member(v, key, what)
	if err != nil {
		return 0, err
	}
	f, ok := got.(float64)
	if !ok || f < 0 || f != math.Trunc(f) || f > maxExactWhole {
		return 0, errf("%s%s is not a count", gqlUnreadable, key)
	}
	return int(f), nil
}
