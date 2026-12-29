package merge

// Which checks of a commit a newer workflow run replaced. GitHub keeps one check run for each workflow
// run on a commit, so an old failed or cancelled one is still listed once a newer run of its workflow
// passed. checks (reads.go) and ciItems (rules.go) drop it here, before anything judges it. What a
// commit's checks say decides what may merge, so a check this cannot place stays.

import (
	"context"
	"slices"
)

// replacedCall is a commit's check runs, whether the commit is a base's, and the read of its workflow
// runs, which replaced makes only when a newer check might replace one.
type replacedCall struct {
	checks []*Object
	base   bool
	runs   func() ([]*Object, error)
}

// replaced gives c's checks less each red or waiting one that a newer run replaced, and the runs
// (runKey) with a check replaced and no other red or waiting one. A newer run replaces a check when it is
// of the same workflow file, and on a PR's head of the same event too, and has a check of the same name
// that is not skipped. The newest such run decides. While it is still going, its own check may have
// passed with more of the run to come: then the old check stays, waiting, with the run's status.
//
// A check stays as it is when its URL names no Actions run (another app's), when either run is not
// among those read, and when the read fails.
func (c replacedCall) replaced() ([]*Object, map[string]bool) {
	ids, newer := replacedNewer(c.checks)
	if len(newer) == 0 {
		return c.checks, nil
	}
	runs, err := c.runs()
	if err != nil {
		return c.checks, nil
	}
	byID := map[string]*Object{}
	for _, r := range runs {
		if k, ok, _ := idKey(pyGet(r, "id")); ok {
			byID[k] = r
		}
	}
	var left []*Object
	gone, held := map[string]bool{}, map[string]bool{}
	for i, r := range c.checks {
		by := -1
		for _, j := range newer[i] {
			if (by < 0 || runCmp(ids[j], ids[by]) > 0) && c.replaces(r, c.checks[j], byID[ids[i]], byID[ids[j]]) {
				by = j
			}
		}
		if by < 0 {
			if left = append(left, r); !replacedPassed(r) {
				held[ids[i]] = true
			}
			continue
		}
		gone[ids[i]] = true
		run := byID[ids[by]]
		if !isStr(pyGet(run, "status"), "completed") && isStr(pyGet(c.checks[by], "status"), "completed") {
			left = append(left, withField(r, "status", pyGet(run, "status")))
		}
	}
	for id := range held {
		delete(gone, id)
	}
	return left, gone
}

// replacedNewer is each check's Actions run (runKey), "" for one placed in none, and for each red or
// waiting check, the checks of its name in a run with a higher id that are not skipped, by place.
func replacedNewer(checks []*Object) (ids []string, newer map[int][]int) {
	ids, newer = make([]string, len(checks)), map[int][]int{}
	named := map[string][]int{}
	for i, r := range checks {
		if name, ok := pyGet(r, "name").(string); ok {
			ids[i], _ = runOf(r) // a URL that is no string names no run
			named[name] = append(named[name], i)
		}
	}
	for i, r := range checks {
		if ids[i] == "" || replacedPassed(r) {
			continue
		}
		for _, j := range named[pyGet(r, "name").(string)] {
			if runCmp(ids[j], ids[i]) > 0 && !replacedSkipped(checks[j]) {
				newer[i] = append(newer[i], j)
			}
		}
	}
	return ids, newer
}

// replaces reports whether run now, whose check is newer, replaces run was, whose check is old: one
// workflow file and, on a PR's head, one event. A re-run keeps its run's id, so the check of a run
// that is not on its first attempt may have come after now's: then newer must be the later check too,
// by its id. Either run is nil when it was not read.
func (c replacedCall) replaces(old, newer, was, now *Object) bool {
	if was == nil || now == nil {
		return false
	}
	from, errFrom := runPath(was)
	to, errTo := runPath(now)
	if errFrom != nil || errTo != nil || from == "" || from != to {
		return false
	}
	if event, ok := pyGet(was, "event").(string); !c.base && (!ok || !isStr(pyGet(now, "event"), event)) {
		return false
	}
	if pyEq(pyGet(was, "run_attempt"), Int("1")) {
		return true
	}
	a, okA, _ := idKey(pyGet(old, "id"))
	b, okB, _ := idKey(pyGet(newer, "id"))
	return okA && okB && runCmp(b, a) > 0
}

// replacedPassed reports whether judge passes check r.
func replacedPassed(r *Object) bool {
	return isStr(pyGet(r, "status"), "completed") && isOK(pyGet(r, "conclusion"))
}

// replacedSkipped reports whether check r was skipped: it ran nothing, so it replaces nothing.
func replacedSkipped(r *Object) bool { return isStr(pyGet(r, "conclusion"), "skipped") }

// replacedRuns reads sha's workflow runs from gh, never the poll cache: an entry there may be older
// than the checks just read, and lack the newer run that replaced one.
func (h hostCalls) replacedRuns(ctx context.Context, repo, sha string) ([]*Object, error) {
	if p, ok := h.host.(pollHost); ok {
		h.host = p.CodeHost
	}
	return h.shaRuns(ctx, repo, sha)
}

// replacedLess is runs less each finished one of gone: every check of it that was red was replaced, so
// the run's own red is too.
func replacedLess(runs []*Object, gone map[string]bool) []*Object {
	return slices.DeleteFunc(slices.Clone(runs), func(r *Object) bool {
		k, ok, _ := idKey(pyGet(r, "id"))
		return ok && gone[k] && isStr(pyGet(r, "status"), "completed")
	})
}
