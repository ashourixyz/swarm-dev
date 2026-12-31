package merge

// Which of a base's checks a Dependabot update left. When Dependabot updates a package, GitHub runs its
// own workflow on the base's head, and the job's check run lands there beside CI's. It says whether
// Dependabot could make its PR, not whether the base works. A failed one would hold every merge into the base,
// the fix's too. checks (reads.go) and ciItems (rules.go) leave it out here for a base's commit.
// A PR's own head keeps every check.

import (
	"context"
	"slices"
)

const (
	// dependabotCheck is the check run's name. A repo's own job may have it too, so the run's path decides.
	dependabotCheck = "Dependabot"
	// dependabotPath is the path of the update's workflow run. GitHub makes that workflow: no file in a repo has the
	// path. A check run's own fields do not say which workflow it is of, only which run, in its URL.
	dependabotPath = "dynamic/dependabot/dependabot-updates"
)

// requiredRead is required's read of the checks a base requires: checks, and why they could not be
// read, "" when they were.
type requiredRead struct {
	checks []requiredCheck
	why    string
}

// dependabotLess is checks and runs, a base's check runs and workflow runs, less each Dependabot
// update's. A check stays when the base requires it, when the checks it requires could not be read, when
// its run is not among runs, or when it has another name. A run stays while a check of it does.
func dependabotLess(checks, runs []*Object, base requiredRead) (leftChecks, leftRuns []*Object) {
	update := map[string]bool{}
	for _, r := range runs {
		path, err := runPath(r)
		if k, ok, _ := idKey(pyGet(r, "id")); err == nil && ok && path == dependabotPath {
			update[k] = true
		}
	}
	if len(update) == 0 || base.why != "" {
		return checks, runs
	}
	kept := map[string]bool{}
	leftChecks = slices.DeleteFunc(slices.Clone(checks), func(r *Object) bool {
		id, _ := runOf(r) // a URL that is no string names no run
		if !update[id] {
			return false
		}
		if is, err := isReq(r, base.checks); err == nil && !is && dependabotNamed(r) {
			return true
		}
		kept[id] = true
		return false
	})
	leftRuns = slices.DeleteFunc(slices.Clone(runs), func(r *Object) bool {
		k, ok, _ := idKey(pyGet(r, "id"))
		return ok && update[k] && !kept[k]
	})
	return leftChecks, leftRuns
}

// dependabotBase is checks, the check runs on c's base commit, less each Dependabot update's
// (dependabotLess). It makes no read unless leaving one out could change the verdict: a check of that
// name is red or waiting, or there is no other check. Then it takes the commit's workflow runs from runs,
// one read for all of them, and when one is an update's, reads what c.base requires. A read that fails,
// or a c.base of "", leaves every check in.
func (h hostCalls) dependabotBase(ctx context.Context, c checkCall, checks []*Object, runs func() ([]*Object, error)) []*Object {
	matters := func(r *Object) bool { return dependabotNamed(r) && !replacedPassed(r) }
	other := func(r *Object) bool { return !dependabotNamed(r) }
	if c.base == "" || len(checks) == 0 || (!slices.ContainsFunc(checks, matters) && slices.ContainsFunc(checks, other)) {
		return checks
	}
	all, err := runs()
	if err != nil {
		return checks
	}
	if left, _ := dependabotLess(checks, all, requiredRead{}); len(left) == len(checks) {
		return checks
	}
	req, why, err := h.required(ctx, c.repo, c.base)
	if err != nil {
		return checks
	}
	left, _ := dependabotLess(checks, all, requiredRead{checks: req, why: why})
	return left
}

// dependabotNamed reports whether check r has the name of a Dependabot update's.
func dependabotNamed(r *Object) bool { return isStr(pyGet(r, "name"), dependabotCheck) }
