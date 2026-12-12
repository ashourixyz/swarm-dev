package merge

// The workflows a commit should start: the Python ci_gate's expected, for the push a merge makes, and
// pr_tree, inactive and pr_expected, for a PR head's pull_request, with head_expected's memo of
// pr_expected's answer (the Python ci_gate's lines 606-660, :678-686). The binary's _ci-gate entry runs them.
//
// Where Python's Err embeds its exception's text (pr_tree's %r), the Go prints its own words after
// the same prefix. inactive reads through pages, so through the poll cache when the call sets one up,
// as Python's does (reads.go).
//
// Python keeps a workflow's path, and each path a PR changes, as json.loads gave it. GitHub gives
// strings, and the Go takes only strings: a path that is not one is an error that is not an Err.
// For a workflow's path, the error comes where Python would keep the path in want. No run's path can
// match such a path, so Python's wait on it never passes. For the PR's files it comes once they are
// read, where Python fails only when a paths filter reaches that path.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The events expected and prExpected read a workflow's filters for.
const (
	pushEvent = "push"
	prEvent   = "pull_request"
)

// activeState is the state of a workflow Actions runs.
const activeState = "active"

// typesKey is a pull_request trigger's filter of activity types.
const typesKey = "types"

// headTypes are the activity types a PR head's pull_request run has: a PR's first head is opened,
// a later one synchronize. A types filter that lacks either is not waited on.
var headTypes = []string{"opened", "synchronize"}

// expectedStartTypes are the activity types that start a run on a PR's head with no push: a types
// filter that holds one of them and no synchronize checks a first head and never a later one.
var expectedStartTypes = []string{"opened", "reopened", "ready_for_review"}

// expectedSkipNote ends each workflow a not-run line names: its types filter has no synchronize.
const expectedSkipNote = " (its types skip synchronize)"

// missingRef is the HTTP status of a merge ref GitHub has not made, anywhere in gh's Err, as Python's
// re.search has it.
var missingRef = regexp.MustCompile(`HTTP (?:404|422)`)

// Where each of head_expected's arguments sits after <sha>.
const (
	headBaseArg = iota
	headPRArg
	headChangedArg
	headMemoArg
)

// expectCall is what expected and prExpected read: PR n of repo, with its head (for a push, the merge
// commit) at sha, into base, changing changed files (Python's int, as pyInt gives it).
type expectCall struct {
	repo, sha, base, n string
	changed            Int
}

// headCall is head_expected's call: head sha of repo, and the arguments after it, <base> <pr>
// <changed> and, optionally, the memo file. With runsRead set, runs are sha's workflow runs, in the
// shape shaRuns gives them (poll's, from its GraphQL read), and headExpected reads none.
type headCall struct {
	repo, sha string
	args      []string
	runs      []*Object
	runsRead  bool
}

// expected is the Python ci_gate's expected: the workflows at the merge commit c.sha whose push filters
// cover a push of the PR's files to c.base, in the listing's order. The PR's files are read only when
// there is a workflow. A workflow the trigger reader does not read is an Unread, its path put before
// the reader's text, and a pattern glob refuses is its badPattern: either ends the run.
func (h hostCalls) expected(ctx context.Context, c expectCall) ([]string, error) {
	texts, err := h.workflows(ctx, c.repo, c.sha)
	if err != nil {
		return nil, err
	}
	var files fileList
	if len(texts) > 0 {
		if files, err = h.prFileList(ctx, filesCall{repo: c.repo, n: c.n, changed: c.changed}); err != nil {
			return nil, err
		}
	}
	return pushWant(texts, c.base, files)
}

// pushWant is expected's answer from what it read: the workflows of texts whose push filters cover a
// push of files to base, in texts' order, with expected's Unread and badPattern.
func pushWant(texts []workflowFile, base string, files fileList) ([]string, error) {
	want := []string{}
	for _, w := range texts {
		hit, err := triggered(w.text, pushEvent, base, files)
		var u *Unread
		switch {
		case errors.As(err, &u):
			return nil, &Unread{msg: Str(w.path) + ": " + u.msg}
		case err != nil:
			return nil, err
		case hit:
			if want, err = appendPath(want, w.path); err != nil {
				return nil, err
			}
		}
	}
	return want, nil
}

// prTree is the Python ci_gate's pr_tree: the commit GitHub runs PR n's pull_request workflows from, its
// merge commit once that merges sha, else sha. A merge ref GitHub has not made (a 404 or 422) gives
// sha, as does a stale one, whose parents past the first do not hold sha. Any other failed read is
// passed on as it is. An answer that is not text, not JSON or not a commit as Python reads one is the
// Err "unreadable refs/pull/<n>/merge: <why>". So is a merge commit whose sha is not a string, where
// Python would read workflows at that value's text: GitHub's sha is always a string.
func (h hostCalls) prTree(ctx context.Context, repo, sha, n string) (string, error) {
	out, err := h.gh(ctx, "api", "repos/"+repo+"/commits/refs/pull/"+n+"/merge")
	var failed *Err
	var raw *notText
	switch {
	case errors.As(err, &failed) && missingRef.MatchString(failed.Error()):
		return sha, nil
	case errors.As(err, &raw): // Python's UnicodeDecodeError, a ValueError its except arm takes
		return "", errf("unreadable refs/pull/%s/merge: %s", n, raw)
	case err != nil:
		return "", err
	}
	merge, merges, err := mergeOf(out, sha)
	switch {
	case errors.Is(err, ErrTooDeep): // Python's RecursionError, which its except arm does not catch
		return "", err
	case err != nil:
		return "", errf("unreadable refs/pull/%s/merge: %s", n, err)
	case !merges:
		return sha, nil
	}
	s, ok := merge.(string)
	if !ok {
		return "", errf("unreadable refs/pull/%s/merge: its sha is %s, not a string", n, Repr(merge))
	}
	return s, nil
}

// mergeOf reads the merge ref's commit out as pr_tree's try block does: its sha, and whether a parent
// past the first has sha as its sha. A value Python's d["parents"][1:], p.get("sha") or d["sha"]
// cannot read is an error.
func mergeOf(out, sha string) (any, bool, error) {
	v, err := Loads(out)
	if err != nil {
		return nil, false, err
	}
	d, ok := v.(*Object)
	if !ok {
		return nil, false, fmt.Errorf("the answer is %s, not an object", pyTypeName(v))
	}
	parents, ok := d.Get("parents")
	if !ok {
		return nil, false, errors.New("the commit has no parents")
	}
	var rest []any
	switch p := parents.(type) {
	case []any, string: // a string's characters, which Python's slice and loop give
		items, _ := pyIter(p)
		rest = items[min(1, len(items)):]
	default:
		return nil, false, fmt.Errorf("its parents are %s, not a list", pyTypeName(parents))
	}
	merges := false
	for _, p := range rest {
		o, ok := p.(*Object)
		if !ok {
			return nil, false, fmt.Errorf("a parent is %s, not an object", pyTypeName(p))
		}
		merges = merges || isStr(pyGet(o, "sha"), sha)
	}
	merge, ok := d.Get("sha")
	if !ok {
		return nil, false, errors.New("the commit has no sha")
	}
	return merge, merges, nil
}

// inactive is the Python ci_gate's inactive: the pyKey of the path of each workflow whose state is not
// active (disabled by hand, for inactivity, on a fork), which Actions runs none of. A path that is a
// list or an object is Python's TypeError, an error that is not an Err.
func (h hostCalls) inactive(ctx context.Context, repo string) (map[string]bool, error) {
	items, err := h.pages(ctx, "repos/"+repo+"/actions/workflows?per_page=100", "workflows")
	if err != nil {
		return nil, err
	}
	off := map[string]bool{}
	for _, w := range items {
		if isStr(pyGet(w, "state"), activeState) {
			continue
		}
		k, err := setKey(pyGet(w, "path"))
		if err != nil {
			return nil, err
		}
		off[k] = true
	}
	return off, nil
}

// prExpected is the Python ci_gate's pr_expected: the workflows at prTree that a pull_request into c.base,
// with PR n's files at head c.sha, runs and whose activity types hold both headTypes, and a line
// "<path> (triggers not read: <why>)" for each the trigger reader or glob does not read, which is
// not waited on. skipped is the path of each workflow those filters cover whose types start a run on
// a head but skip synchronize (expectedTrigger): it is not waited on either. Only when there is a workflow does it read inactive, leave out each workflow Actions
// has disabled and read the PR's files: from the compare of base...sha up to compareFiles, else from
// the PR files API.
func (h hostCalls) prExpected(ctx context.Context, c expectCall) (want, unread, skipped []string, err error) {
	tree, err := h.prTree(ctx, c.repo, c.sha, c.n)
	if err != nil {
		return nil, nil, nil, err
	}
	texts, err := h.workflows(ctx, c.repo, tree)
	if err != nil {
		return nil, nil, nil, err
	}
	var files fileList
	if len(texts) > 0 {
		if texts, err = h.active(ctx, c.repo, texts); err != nil {
			return nil, nil, nil, err
		}
		fc := filesCall{repo: c.repo, n: c.n, changed: c.changed}
		if !below(compareFiles, c.changed) {
			fc.base, fc.sha = c.base, c.sha
		}
		if files, err = h.prFileList(ctx, fc); err != nil {
			return nil, nil, nil, err
		}
	}
	want, unread, skipped = []string{}, []string{}, []string{}
	for _, w := range texts {
		hit, skips, err := expectedTrigger(w.text, prEvent, c.base, files)
		var u *Unread
		var bad *badPattern
		switch {
		case errors.As(err, &u) || errors.As(err, &bad):
			unread = append(unread, fmt.Sprintf("%s (triggers not read: %s)", Str(w.path), err))
		case err != nil:
			return nil, nil, nil, err
		case hit:
			if want, err = appendPath(want, w.path); err != nil {
				return nil, nil, nil, err
			}
		case skips:
			if skipped, err = appendPath(skipped, w.path); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	return want, unread, skipped, nil
}

// active is texts without the workflows inactive names, as pr_expected's p not in off tests each.
func (h hostCalls) active(ctx context.Context, repo string, texts []workflowFile) ([]workflowFile, error) {
	off, err := h.inactive(ctx, repo)
	if err != nil {
		return nil, err
	}
	var kept []workflowFile
	for _, w := range texts {
		k, err := setKey(w.path)
		if err != nil {
			return nil, err
		}
		if !off[k] {
			kept = append(kept, w)
		}
	}
	return kept, nil
}

// triggered reports whether the workflow text runs on event for a push of files to base: its filters
// cover them and, for a pull_request, its types hold both headTypes. It passes on onFilters' Unread
// and covers' badPattern.
func triggered(text, event, base string, files fileList) (bool, error) {
	hit, _, err := expectedTrigger(text, event, base, files)
	return hit, err
}

// expectedTrigger is triggered's answer, with skips true for a pull_request whose filters cover the
// files and whose types hold one of expectedStartTypes but no synchronize: it runs on a PR's first
// head, or on a reopen or a ready for review, and on no later push.
func expectedTrigger(text, event, base string, files fileList) (hit, skips bool, err error) {
	f, on, err := onFilters(text, event)
	if err != nil || !on {
		return false, false, err
	}
	hit, err = covers(f, base, files)
	if err != nil || !hit || event != prEvent {
		return hit, false, err
	}
	types, ok := f[typesKey]
	if !ok {
		types = headTypes
	}
	holds := func(t string) bool { return slices.Contains(types, t) }
	if holds(headTypes[1]) {
		return holds(headTypes[0]), false, nil
	}
	return false, slices.ContainsFunc(expectedStartTypes, holds), nil
}

// expectedUnchecked is the note for skipped when sha's runs could not be read, so no line can say
// whether each ran: "not checked on <short sha> (its runs could not be read: <why>): <path> (its
// types skip synchronize)", the paths joined by "; ".
func expectedUnchecked(skipped []string, sha string, why error) string {
	named := make([]string, len(skipped))
	for i, p := range skipped {
		named[i] = p + expectedSkipNote
	}
	return fmt.Sprintf("not checked on %s (its runs could not be read: %s): %s", cutRunes(sha, shortSHA), why, strings.Join(named, "; "))
}

// expectedNotRun is the line that names each workflow of skipped with no pull_request run among
// sha's runs, "not run on <short sha>: <path> (its types skip synchronize)", joined by "; ", or ""
// when every one ran (sha is the PR's first head) or skipped is empty.
func expectedNotRun(skipped []string, sha string, runs []*Object) (string, error) {
	if len(skipped) == 0 {
		return "", nil
	}
	newest, err := newestPRRuns(runs)
	if err != nil {
		return "", err
	}
	var named []string
	for _, p := range skipped {
		if _, ran := newest[p]; !ran {
			named = append(named, p+expectedSkipNote)
		}
	}
	if len(named) == 0 {
		return "", nil
	}
	return "not run on " + cutRunes(sha, shortSHA) + ": " + strings.Join(named, "; "), nil
}

// headWant is head_expected's want and unread (the Python ci_gate's lines 678-686), with prExpected's
// skipped: prExpected's answer for c.sha,
// taken from the memo file when one is named and holds it, and else read from GitHub and, for a memo
// named with a path, kept there as json.dump writes [want, unread], or [want, unread, skipped] when
// skipped names a workflow. A memo that cannot be read, or
// that json.loads refuses (Loads refuses text that is not UTF-8, which Python's read cannot decode),
// is read again from GitHub, as Python's except arm has it.
// So is one json.loads reads that is not two or three lists of strings, where Python would go on with
// what its unpacking gives: head_expected writes the memo, and only ever such lists. A memo nested past
// maxDepth is Python's RecursionError, and a memo that cannot be written is Python's OSError: errors
// that are not Errs.
func (h hostCalls) headWant(ctx context.Context, st iface.Store, c headCall) (want, unread, skipped []string, err error) {
	memo := ""
	if len(c.args) > headMemoArg {
		memo = c.args[headMemoArg]
		m, err := readMemo(st, memo)
		if err != nil || m.kept {
			return m.want, m.unread, m.skipped, err
		}
	}
	if len(c.args) <= headChangedArg {
		return nil, nil, nil, errors.New(indexOut)
	}
	changed, err := pyInt(c.args[headChangedArg])
	if err != nil {
		return nil, nil, nil, err
	}
	want, unread, skipped, err = h.prExpected(ctx, expectCall{repo: c.repo, sha: c.sha, base: c.args[headBaseArg], n: c.args[headPRArg], changed: Int(changed)})
	if err != nil || memo == "" {
		return want, unread, skipped, err
	}
	kept := []any{want, unread}
	if len(skipped) > 0 {
		kept = append(kept, skipped)
	}
	if err := st.WriteFile(memo, []byte(Dumps(kept))); err != nil {
		return nil, nil, nil, err
	}
	return want, unread, skipped, nil
}

// expectedMemo is what readMemo read: the memo's want, unread and skipped, and kept true when it holds
// them as headWant reads them.
type expectedMemo struct {
	want, unread, skipped []string
	kept                  bool
}

// readMemo is the memo file path's [want, unread] or [want, unread, skipped]. Its one error is a memo
// nested past maxDepth.
func readMemo(st iface.Store, path string) (expectedMemo, error) {
	data, err := st.ReadFile(path)
	if err != nil {
		return expectedMemo{}, nil
	}
	v, err := Loads(string(data))
	switch {
	case errors.Is(err, ErrTooDeep):
		return expectedMemo{}, err
	case err != nil:
		return expectedMemo{}, nil
	}
	lists, ok := v.([]any)
	if !ok || len(lists) < 2 || len(lists) > 3 {
		return expectedMemo{}, nil
	}
	m, kept := expectedMemo{skipped: []string{}}, true
	for i, dst := range []*[]string{&m.want, &m.unread, &m.skipped}[:len(lists)] {
		var listOK bool
		*dst, listOK = strList(lists[i])
		kept = kept && listOK
	}
	m.kept = kept
	return m, nil
}

// strList is v as a list of strings, and false when it is not one.
func strList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, s := range list {
		str, ok := s.(string)
		if !ok {
			return nil, false
		}
		out = append(out, str)
	}
	return out, true
}

// prFileList is prFiles' answer as covers reads it: not known for Python's None, and an error that is
// not an Err for a path that is not a string.
func (h hostCalls) prFileList(ctx context.Context, c filesCall) (fileList, error) {
	items, known, err := h.prFiles(ctx, c)
	if err != nil || !known {
		return fileList{}, err
	}
	paths := make([]string, 0, len(items))
	for _, p := range items {
		s, ok := p.(string)
		if !ok {
			return fileList{}, fmt.Errorf("the PR's files hold a path that is not a string: %s", Repr(p))
		}
		paths = append(paths, s)
	}
	return fileList{paths: paths, known: true}, nil
}

// appendPath adds the workflow path p to want, or fails, with an error that is not an Err, when p is
// not a string.
func appendPath(want []string, p any) ([]string, error) {
	s, ok := p.(string)
	if !ok {
		return nil, fmt.Errorf("the workflow path %s is not a string, so no run's path can match it", Repr(p))
	}
	return append(want, s), nil
}

// setKey is pyKey for a value Python puts in a set or looks up in one, with python3 3.14's TypeError
// text for a list or an object.
func setKey(v any) (string, error) {
	k, err := pyKey(v)
	if err != nil {
		name := pyTypeName(v)
		return "", fmt.Errorf("cannot use '%s' as a set element (unhashable type: '%s')", name, name)
	}
	return k, nil
}
