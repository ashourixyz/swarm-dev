package merge

// The queue-main mode, `queue-main <owner/repo> <sha> <base> <seconds> <poll>`: after a
// merge through the merge queue, whether the queue's run on the merge commit already stands for CI on
// the base, and which push runs are left to wait for. The queue tests the very commit that lands, so
// a second full run on it repeats what the queue ran. The Python ci_gate had no such mode. queue_main (bin/lib/merge.sh) runs it, through the binary's _ci-gate entry.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

func init() { registerMode("queue-main", queueMainMode) }

// queueMainFull is queue-main's exit when the queue's run does not stand for CI on the base: the
// caller waits for it as it did before. Its ok exit is ciOK.
const queueMainFull = 5

// mergeGroupEvent is the event of a workflow run the merge queue starts. A push's event is
// expected.go's pushEvent.
const mergeGroupEvent = "merge_group"

// groupGreen is the one conclusion queueMain takes as a green run in the merge group. A skipped or
// neutral check ran nothing, so it shows nothing about the commit.
const groupGreen = "success"

// The arguments queue-main reads after <owner/repo>, in order.
const (
	qmSHA = iota
	qmBase
	qmSeconds
	qmPoll
	qmArgs
)

// fullSHA is the form queue-main takes a sha in, its own and the push's before: 40 lowercase hex
// digits, as merge_pr passes it. A sha goes into gh's API paths, so anything else is refused before it
// is read.
var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// noSHA is the before of a push that made its branch: all zeros, no commit.
var noSHA = strings.Repeat("0", 40)

// queueMergeActivity is the activity_type of a push the merge queue makes.
const queueMergeActivity = "merge_queue_merge"

// queueInputs is what queueMain decides on, each as GitHub's REST API gives it.
type queueInputs struct {
	sha      string
	group    []*Object       // the workflow runs on sha that the merge queue started
	checks   []*Object       // sha's check runs, from every suite: the queue's and the push's
	statuses []*Object       // sha's commit statuses
	req      []requiredCheck // the checks the base requires
	unread   string          // why req could not be read, "" when it was
	want     []string        // the workflows a push of sha should start (expected's pushWant)
}

// queueEnd is how queueMain ends. The zero value is queueFull, so a verdict left unset waits as before.
type queueEnd int

const (
	queueFull    queueEnd = iota // the queue's run does not stand for the base's: wait as before
	queueCovered                 // it stands for every run a push of sha starts
	queueWait                    // it stands for all but paths' push runs, which are left to wait for
)

// queueVerdict is queueMain's answer: covered, wait with the workflows left, or full with why.
type queueVerdict struct {
	end   queueEnd
	paths []string
	why   string
}

// fullFor is the full verdict with why, as one line.
func fullFor(format string, args ...any) queueVerdict {
	return queueVerdict{end: queueFull, why: pyWords(fmt.Sprintf(format, args...))}
}

// queueMain decides whether the merge queue's run on in.sha stands for CI on the base. It is full when
// the base's required checks are none or not read, when no merge_group run has sha as its head, when a
// required check comes from an app with no workflow run (a commit status included), when a finished
// check run of a required check on sha is red (a push run's included), or when a required check has no
// completed, successful check run in a merge_group run's check suite. Otherwise each expected push
// workflow whose merge_group runs on sha all passed is covered, and the rest are left: covered when
// none are, else wait with them, in in.want's order. A value Python's hashing would refuse (a list or
// an object for an id or a name) is full too, with what it was.
func queueMain(in queueInputs) queueVerdict {
	sha7 := cutRunes(in.sha, shortSHA)
	switch {
	case in.unread != "":
		return fullFor("the base's required checks could not be read: %s", in.unread)
	case len(in.req) == 0:
		return fullFor("the base requires no checks, so no check shows what the merge queue's run passed")
	}
	group, suites, err := groupSuites(in.group, in.sha)
	switch {
	case err != nil:
		return fullFor("unreadable merge_group run: %s", err)
	case len(group) == 0:
		return fullFor("%s is the head of no merge_group run", sha7)
	}
	if v, done := queueChecks(in, suites); done {
		return v
	}
	var left []string
	for _, w := range in.want {
		ok, err := groupPassed(group, w)
		if err != nil {
			return fullFor("unreadable merge_group run: %s", err)
		}
		if !ok {
			left = append(left, w)
		}
	}
	if len(left) == 0 {
		return queueVerdict{end: queueCovered}
	}
	return queueVerdict{end: queueWait, paths: left}
}

// groupSuites gives the runs of runs that the merge queue started on sha, and the pyKey of each one's
// check suite id, which ties a check run to it.
func groupSuites(runs []*Object, sha string) ([]*Object, map[string]bool, error) {
	var group []*Object
	suites := map[string]bool{}
	for _, r := range runs {
		if !isStr(pyGet(r, "head_sha"), sha) || !isStr(pyGet(r, "event"), mergeGroupEvent) {
			continue
		}
		k, err := pyKey(pyGet(r, "check_suite_id"))
		if err != nil {
			return nil, nil, err
		}
		group = append(group, r)
		if k != noneKey {
			suites[k] = true
		}
	}
	return group, suites, nil
}

// queueChecks applies queueMain's rules on the required checks, and gives the full verdict and true
// when one fails. The apps with a workflow run are those of the check runs in a merge_group run's
// suite: a check run from any other app, or a commit status, cannot be tied to the queue's run.
func queueChecks(in queueInputs, suites map[string]bool) (queueVerdict, bool) {
	sha7 := cutRunes(in.sha, shortSHA)
	inGroup := make([]bool, len(in.checks))
	apps := map[string]bool{}
	for i, c := range in.checks {
		suite, err := suiteKey(c)
		if err != nil {
			return fullFor("unreadable check run: %s", err), true
		}
		app, err := appKey(c)
		if err != nil {
			return fullFor("unreadable check run: %s", err), true
		}
		if inGroup[i] = suites[suite]; inGroup[i] {
			apps[app] = true
		}
	}
	for _, rc := range in.req {
		name := Str(rc.context)
		bound, err := boundApp(rc)
		switch {
		case err != nil:
			return fullFor("unreadable required check %s: %s", name, err), true
		case bound != "" && !apps[bound]:
			return fullFor("%s is required from app %s, which has no workflow run on %s", name, Str(rc.app), sha7), true
		}
		for _, s := range in.statuses {
			if bound == "" && pyEq(pyGet(s, "context"), rc.context) {
				return fullFor("%s is a commit status on %s, which no workflow run sets", name, sha7), true
			}
		}
		if v, done := requiredRuns(in.checks, inGroup, apps, rc, sha7); done {
			return v, true
		}
	}
	return queueVerdict{}, false
}

// requiredRuns applies queueMain's rules to the check runs that answer the required check rc: full when
// one is from an app with no workflow run or is red, or when none in the merge group passed.
func requiredRuns(checks []*Object, inGroup []bool, apps map[string]bool, rc requiredCheck, sha7 string) (queueVerdict, bool) {
	name := Str(rc.context)
	green := false
	for i, c := range checks {
		is, err := isReq(c, []requiredCheck{rc})
		if err != nil {
			return fullFor("unreadable check run: %s", err), true
		}
		if !is {
			continue
		}
		key, _ := appKey(c) // queueChecks has read every check run's app
		done := isStr(pyGet(c, "status"), "completed")
		switch {
		case !apps[key]:
			app, _ := appID(c)
			return fullFor("%s comes from app %s, which has no workflow run on %s", name, Str(app), sha7), true
		case done && !isOK(pyGet(c, "conclusion")):
			return fullFor("%s is red on %s: %s", name, sha7, judge([]*Object{c}).red[0]), true
		case done && inGroup[i] && isStr(pyGet(c, "conclusion"), groupGreen):
			green = true
		}
	}
	if !green {
		return fullFor("%s has no passed check run in the merge queue's run on %s", name, sha7), true
	}
	return queueVerdict{}, false
}

// suiteKey is the pyKey of check run c's check_suite.id, noneKey when it has none.
func suiteKey(c *Object) (string, error) {
	suite, ok := pyGet(c, "check_suite").(*Object)
	if !ok {
		return noneKey, nil
	}
	return pyKey(pyGet(suite, "id"))
}

// appKey is the pyKey of check run c's app id (appID).
func appKey(c *Object) (string, error) {
	app, err := appID(c)
	if err != nil {
		return "", err
	}
	return pyKey(app)
}

// boundApp is the pyKey of the app rc binds its check to, "" when it binds none (nil or -1), as isReq
// reads it.
func boundApp(rc requiredCheck) (string, error) {
	if rc.app == nil || pyEq(rc.app, Int("-1")) {
		return "", nil
	}
	return pyKey(rc.app)
}

// groupPassed reports whether the merge queue ran workflow w and every run of it completed with
// groupGreen. A run still going, or one that went red, leaves w's push run to wait for.
func groupPassed(group []*Object, w string) (bool, error) {
	ran := false
	for _, r := range group {
		p, err := runPath(r)
		if err != nil {
			return false, err
		}
		if p != w {
			continue
		}
		if !isStr(pyGet(r, "status"), "completed") || !isStr(pyGet(r, "conclusion"), groupGreen) {
			return false, nil
		}
		ran = true
	}
	return ran, nil
}

// queueMainCall is one run of queue-main: its arguments, read.
type queueMainCall struct {
	repo, sha, base string
	secs, poll      float64
}

// queueMainMode is the queue-main mode. It reads queueMain's inputs, then on wait polls only the left
// workflows' push runs on sha until all finish or the seconds pass, every read under a deadline the
// seconds set. It prints `ok queue <sha7>` and exits ciOK when the queue's run is covered and every
// run left is green. Otherwise it prints `full <why>` and exits queueMainFull: red, missing, timed
// out, a read that failed, or not covered. A missing argument, a <seconds> or <poll> float() refuses,
// or a sha not in the form merge_pr passes is an error.
func queueMainMode(d Deps, repo string, args []string) (int, error) {
	c, err := queueMainArgs(repo, args)
	if err != nil {
		return 0, err
	}
	span, err := sleepLength(c.secs)
	if err != nil {
		return 0, err
	}
	if _, err := sleepLength(c.poll); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), span)
	defer cancel()
	end := epochSeconds(d.Now()) + c.secs
	h := hostCalls{d.Host}
	why := ""
	in, err := h.readQueueInputs(ctx, c)
	if err != nil {
		why = readFailed(ctx, c, err)
	} else if v := queueMain(in); v.end == queueFull {
		why = v.why
	} else if v.end == queueWait {
		why = h.pushLeft(ctx, d, c, v.paths, end)
	}
	if why != "" {
		printLine(d, "full "+why)
		return queueMainFull, nil
	}
	printLine(d, "ok queue "+cutRunes(c.sha, shortSHA))
	return ciOK, nil
}

// queueMainArgs reads queue-main's arguments after <owner/repo>.
func queueMainArgs(repo string, args []string) (queueMainCall, error) {
	if len(args) < qmArgs {
		return queueMainCall{}, errors.New(indexOut)
	}
	c := queueMainCall{repo: repo, sha: args[qmSHA], base: args[qmBase]}
	if !fullSHA.MatchString(c.sha) {
		return c, fmt.Errorf("queue-main takes a full commit sha, 40 lowercase hex digits, not %s", Repr(c.sha))
	}
	var err error
	if c.secs, err = pyFloatStr(args[qmSeconds]); err != nil {
		return c, err
	}
	c.poll, err = pyFloatStr(args[qmPoll])
	return c, err
}

// readQueueInputs reads what queueMain decides on: the base's required checks, then, when it requires
// some, the merge_group runs on the sha, its check runs and commit statuses, and the workflows a push
// of it should start, as expected decides them but from the push's own files (pushFiles). It stops
// at the first read that fails.
func (h hostCalls) readQueueInputs(ctx context.Context, c queueMainCall) (queueInputs, error) {
	in := queueInputs{sha: c.sha}
	var err error
	if in.req, in.unread, err = h.required(ctx, c.repo, c.base); err != nil || in.unread != "" || len(in.req) == 0 {
		return in, err
	}
	runs := "repos/" + c.repo + "/actions/runs?head_sha=" + c.sha + "&event=" + mergeGroupEvent + "&per_page=100"
	if in.group, err = h.pages(ctx, runs, "workflow_runs"); err != nil {
		return in, err
	}
	commit := "repos/" + c.repo + "/commits/" + c.sha
	if in.checks, err = h.pages(ctx, commit+"/check-runs?per_page=100", "check_runs"); err != nil {
		return in, err
	}
	if in.statuses, err = h.pages(ctx, commit+"/status?per_page=100", "statuses"); err != nil {
		return in, err
	}
	// expected takes a listing that is a 404, which a token with no contents access gets, as no
	// workflow, which would leave every push run covered. A sha the merge queue ran has workflows, so
	// the listing is read here, once, and a listing with none ends the read.
	texts, err := h.workflows(ctx, c.repo, c.sha)
	switch {
	case err != nil:
		return in, err
	case len(texts) == 0:
		return in, errf("no workflow is listed at %s, so what a push of it runs is not known", cutRunes(c.sha, shortSHA))
	}
	files, err := h.pushFiles(ctx, c)
	if err != nil {
		return in, err
	}
	in.want, err = pushWant(texts, c.base, files)
	return in, err
}

// pushFiles is every file the push that moved the base to the sha changes, a renamed file's old path
// too: the compare of its before with the sha. A merge queue may push several PRs at once, so one
// PR's files would miss a path filter another PR's files hit. The before is the repo's activity entry
// for that push, which must be the merge queue's, among the base's latest 100. With compareFiles
// files or more the list may be cut short, so it is not known, and covers takes every path filter as
// hit. A push not found, or not the queue's, or a compare entry with no path, is an Err.
func (h hostCalls) pushFiles(ctx context.Context, c queueMainCall) (fileList, error) {
	before, err := h.pushBefore(ctx, c)
	if err != nil {
		return fileList{}, err
	}
	list, err := h.filesCompare(ctx, filesCall{repo: c.repo, base: before, sha: c.sha})
	if err != nil || len(list) >= compareFiles {
		return fileList{}, err
	}
	var paths []string
	for i, f := range list {
		o, ok := f.(*Object)
		if !ok || !pyTruthy(pyGet(o, "filename")) {
			return fileList{}, errf("unreadable files for %s...%s: entry %d has no filename", before, cutRunes(c.sha, shortSHA), i+1)
		}
		for _, p := range []any{pyGet(o, "filename"), pyGet(o, "previous_filename")} {
			s, ok := p.(string)
			switch {
			case !pyTruthy(p):
			case !ok:
				return fileList{}, errf("unreadable files for %s...%s: entry %d's path is %s", before, cutRunes(c.sha, shortSHA), i+1, Repr(p))
			default:
				paths = append(paths, s)
			}
		}
	}
	return fileList{paths: paths, known: true}, nil
}

// pushBefore is the commit the base was at before the merge queue pushed the sha to it.
func (h hostCalls) pushBefore(ctx context.Context, c queueMainCall) (string, error) {
	sha7 := cutRunes(c.sha, shortSHA)
	ref, err := urlQuote(c.base)
	if err != nil {
		return "", err
	}
	path := "repos/" + c.repo + "/activity?ref=" + ref + "&per_page=100"
	out, err := h.gh(ctx, "api", path)
	if err != nil {
		return "", err
	}
	v, err := Loads(out)
	if err != nil {
		return "", errf("unreadable answer for %s: %s", path, err)
	}
	list, ok := v.([]any)
	if !ok {
		return "", errf("unreadable answer for %s: it is %s, not a list", path, pyTypeName(v))
	}
	for _, item := range list {
		a, ok := item.(*Object)
		if !ok || !isStr(pyGet(a, "after"), c.sha) {
			continue
		}
		before, _ := pyGet(a, "before").(string)
		switch {
		case !isStr(pyGet(a, "activity_type"), queueMergeActivity):
			return "", errf("the push of %s to %s is a %s, not the merge queue's", sha7, c.base, Str(pyGet(a, "activity_type")))
		case !fullSHA.MatchString(before) || before == noSHA:
			return "", errf("the merge queue's push of %s to %s has no commit before it: %s", sha7, c.base, Repr(pyGet(a, "before")))
		}
		return before, nil
	}
	return "", errf("no push of %s is among %s's latest activity", sha7, c.base)
}

// pushLeft polls each of paths' push runs on the sha, every poll seconds, until every one has a run
// and all have finished green, and gives "" then. Else it gives why, as soon as one is red, when
// readTries rounds in a row hold a failed read, when a read fails otherwise, or once end (in
// time.time()'s seconds) passes. A workflow whose runs have all passed is read no more. A read the
// seconds' deadline cuts short times out with what the round before it waited for.
func (h hostCalls) pushLeft(ctx context.Context, d Deps, c queueMainCall, paths []string, end float64) string {
	sha7 := cutRunes(c.sha, shortSHA)
	missed := 0
	var last []string // what the last whole round waited for
	for {
		var next, waits []string
		var failed error
		for _, p := range paths {
			runs, err := h.pushRuns(ctx, c, p)
			var unread *Err
			switch {
			case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
				return timedOut(c, last)
			case errors.As(err, &unread):
				failed, next = err, append(next, p)
				waits = append(waits, p+" (a read failed)")
				continue
			case err != nil:
				return readFailed(ctx, c, err)
			}
			v := judge(runs)
			switch {
			case len(v.red) > 0:
				return fmt.Sprintf("red on %s: %s", sha7, pyWords(strings.Join(v.red, "; ")))
			case len(runs) == 0:
				next, waits = append(next, p), append(waits, p+" (no push run on "+sha7+")")
			case len(v.wait) > 0:
				next, waits = append(next, p), append(waits, v.wait...)
			}
		}
		if missed++; failed == nil {
			missed = 0
		}
		switch {
		case len(next) == 0:
			return ""
		case failed != nil && missed == readTries:
			return "a read failed " + fmt.Sprint(readTries) + " times in a row: " + pyWords(failed.Error())
		}
		left := end - epochSeconds(d.Now())
		if left <= 0 {
			return timedOut(c, waits)
		}
		nap, _ := sleepLength(min(c.poll, left)) // queueMainMode has checked poll, and left is over 0
		d.Sleep(nap)
		paths, last = next, waits
	}
}

// pushRuns reads workflow p's push runs on the sha, through the workflow's own runs list so that no
// other workflow's runs are read, and gives those whose head is the sha, pushed to the base, and whose
// path is p. A push of the sha to another branch or a tag runs on another ref, which shows nothing
// about the base's run.
func (h hostCalls) pushRuns(ctx context.Context, c queueMainCall, p string) ([]*Object, error) {
	id, err := urlQuote(path.Base(p))
	if err != nil {
		return nil, err
	}
	list := "repos/" + c.repo + "/actions/workflows/" + id + "/runs?head_sha=" + c.sha + "&event=" + pushEvent + "&per_page=100"
	runs, err := h.pages(ctx, list, "workflow_runs")
	if err != nil {
		return nil, err
	}
	var mine []*Object
	for _, r := range runs {
		rp, err := runPath(r)
		if err != nil {
			return nil, err
		}
		if rp == p && isStr(pyGet(r, "head_sha"), c.sha) && isStr(pyGet(r, "event"), pushEvent) && isStr(pyGet(r, "head_branch"), c.base) {
			mine = append(mine, r)
		}
	}
	return mine, nil
}

// readFailed is full's why for a read that failed with err: timed out when the seconds' deadline cut
// it short, else the error.
func readFailed(ctx context.Context, c queueMainCall, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return timedOut(c, nil)
	}
	return "a read failed: " + pyWords(err.Error())
}

// timedOut is full's why once the seconds have passed, with what was still waited for, if known.
func timedOut(c queueMainCall, waits []string) string {
	why := fmt.Sprintf("timed out after %gs", c.secs)
	if len(waits) > 0 {
		why += ": " + strings.Join(slices.Compact(waits), "; ")
	}
	return pyWords(why)
}
