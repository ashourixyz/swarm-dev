package merge

// ci_gate's poll mode: wait-pr's poll of a PR by one GraphQL read, and merge's read of the PR's head
// through it (bin/lib/merge.sh's pr_poll_graphql runs `_ci-gate poll`). It reads the budget, the PR's
// head fields and the commit to judge in one query, turns the commit's checks into the shapes REST's
// reads give, and judges them with head's code: checks (reads.go) and headExpected (head.go). Its
// rules are the Python ci_gate's poll_read, poll_checks and poll, which this replaced.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

func init() { registerMode("poll", pollGQLMode) }

// poll's exits beside head's: it judged no checks, and its GraphQL read failed, so wait-pr reads by
// REST (merge.sh's POLL_UNJUDGED and POLL_REST).
const (
	pollUnjudged = 4
	pollREST     = 5
)

// pollGQLNone is the argument bash passes for an empty one: poll reads "-" as "".
const pollGQLNone = "-"

// poll takes <n> <head> <want> <memo>, and then <base> and <changed> or neither.
const (
	pollGQLMinArgs = 4
	pollGQLMaxArgs = 6
)

// pollConflicting is the mergeable state of a PR that conflicts with its base.
const pollConflicting = "CONFLICTING"

// poll's arguments after <owner/repo>, by place.
const (
	pollArgN = iota
	pollArgHead
	pollArgWant
	pollArgMemo
	pollArgBase
	pollArgChanged
)

// The PR's head fields, by place, as wait-pr's REST head read gives them and poll prints them.
const (
	pollFieldHead = iota
	pollFieldMergeable
	pollFieldBase
	pollFieldState
	pollFieldChanged
	pollFieldBranch
)

// pollFieldNames are the PR's head fields' GraphQL names, in pollField order.
var pollFieldNames = []string{"headRefOid", "mergeable", "baseRefName", "state", "changedFiles", "headRefName"}

// pollCommit is what poll reads of the commit it judges: its check runs and statuses (the rollup
// GitHub shows on the PR, which holds a check run of each workflow run, an old one a newer run replaced
// too, so checks drops those) and its check suites, whose workflow runs are Actions'. One page of each: a commit with more is read by REST.
const pollCommit = "fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename " +
	"... on CheckRun { databaseId name status conclusion permalink } " +
	"... on StatusContext { context state targetUrl } } } } " +
	"checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }"

// The words that start an unpolled error for an answer poll cannot read.
const (
	pollUnreadable       = "unreadable GraphQL answer: "
	pollUnreadableChecks = "unreadable GraphQL checks: "
)

// unpolled is a GraphQL read that failed, or an answer REST's reads might not match: poll prints it
// as `error <text>` and exits pollREST, so wait-pr reads by REST. It is not an Err: poll is the one
// place that reads it.
type unpolled struct{ msg string }

func (e *unpolled) Error() string { return e.msg }

// pollGQLCall is one poll: PR n of repo, the head to judge (else the PR's last commit), the start of
// the SHA the caller waits for, and the memo, base and changed file count head's expected workflows
// read with. Each is "" when bash passed "-" or left it out.
type pollGQLCall struct {
	repo, n, head, want, memo, base, changed string
}

// pollGQLAnswer is what one read gave: the budget as `<remaining> <limit> <reset epoch>`, the PR's
// head fields as wait-pr's REST head read has them (head, mergeable state, base, state, changed file
// count, head branch), and the commit to judge.
type pollGQLAnswer struct {
	rate   string
	fields []string
	commit *Object
}

// pollGQLMode is poll, `poll <owner/repo> <n> <head|-> <want|-> <memo|-> [<base> <changed>]`. Its
// lines are the budget, the head fields, then, when it judged the commit, head's lines for it, and
// its exit is head's. With the memo it judges the expected workflows as head does, with <base> and
// <changed>, else the PR's own. A first read (no head) judges nothing, and exits pollUnjudged, when
// the PR conflicts, its head does not start with <want>, or its last commit is not its head. A read
// that fails, or an answer it cannot read, prints `error <why>` and exits pollREST, after the budget
// line when the read itself came back, since it spent points all the same.
func pollGQLMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < pollGQLMinArgs || len(args) > pollGQLMaxArgs {
		return 0, fmt.Errorf("poll takes <n> <head|-> <want|-> <memo|-> [<base> <changed>], not %d arguments", len(args))
	}
	a := make([]string, pollGQLMaxArgs)
	for i, s := range args {
		if s != pollGQLNone {
			a[i] = s
		}
	}
	p := pollGQLCall{repo: repo, n: a[pollArgN], head: a[pollArgHead], want: a[pollArgWant], memo: a[pollArgMemo],
		base: a[pollArgBase], changed: a[pollArgChanged]} // outcome-scan: ok poll's <base> argument; this line reads no file's column
	ctx, h := cigateContext(d), hostCalls{d.Host}
	got, err := h.pollGQLRead(ctx, p)
	if done, code, err := pollGQLFailed(d, err); done {
		return code, err
	}
	printLine(d, got.rate)
	runs, sts, wf, err := pollGQLChecks(got.commit)
	if done, code, err := pollGQLFailed(d, err); done {
		return code, err
	}
	printLine(d, strings.Join(got.fields, " "))
	head := got.fields[pollFieldHead]
	if p.head == "" && (!isStr(pyGet(got.commit, "oid"), head) || got.fields[pollFieldMergeable] == pollConflicting ||
		(p.want != "" && !strings.HasPrefix(head, p.want))) {
		return pollUnjudged, nil
	}
	sha := cmp.Or(p.head, head)
	v, _, err := h.checks(ctx, checkCall{repo: repo, sha: sha, read: &checkRead{runs: runs, sts: sts}})
	if err != nil {
		return 0, err
	}
	var notes []string
	if p.memo != "" && len(v.red) == 0 {
		expect := []string{cmp.Or(p.base, got.fields[pollFieldBase]), p.n, cmp.Or(p.changed, got.fields[pollFieldChanged]), p.memo} // outcome-scan: ok the PR's changed file count from gh; this line reads no file's column
		var red, wait []string
		c := headCall{repo: repo, sha: sha, args: expect, runs: wf, runsRead: true}
		if red, wait, notes, err = h.headExpected(ctx, d.Store, c); err != nil {
			return 0, err
		}
		v.red, v.wait = append(v.red, red...), append(v.wait, wait...)
	}
	return headVerdict(d, v, notes), nil
}

// pollGQLFailed is poll's answer to err: an unpolled error printed as `error <text>`, exiting
// pollREST; any other error, which ends the run in error; or no answer (done false) for none.
func pollGQLFailed(d Deps, err error) (done bool, code int, _ error) {
	var un *unpolled
	switch {
	case errors.As(err, &un):
		printLine(d, "error "+un.msg)
		return true, pollREST, nil
	case err != nil:
		return true, 0, err
	}
	return false, 0, nil
}

// pollGQLQuery is the one query poll makes: the budget, the PR's head fields, and the commit to judge,
// the head by its SHA ($h) when given, else the PR's last commit.
func pollGQLQuery(head bool) string {
	vars, pr, object := "", " commits(last: 1) { nodes { commit { ...C } } }", ""
	if head {
		vars, pr, object = ", $h: GitObjectID!", "", " object(oid: $h) { ...C }"
	}
	return "query($o: String!, $r: String!, $n: Int!" + vars + ") { rateLimit { remaining limit resetAt } " +
		"repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName" +
		pr + " }" + object + " } } " + pollCommit
}

// pollGQLRead makes poll's one read: gh api graphql with o, r and n (typed), h when there is a head,
// then the query. It runs gh through the code host itself, not through hostCalls' gh, as the Python's
// subprocess.run did: a gh that exits non-zero is unpolled with gh's last stderr line, or "gh exit <n>" when it wrote none (a
// signal's death is minus its number). An answer that is not JSON, or of another shape, is unpolled
// too. A repo that is not <owner>/<name>, a gh that cannot start or is cut short, output that is not
// UTF-8 and an answer nested past maxDepth are errors that end the run in error.
func (h hostCalls) pollGQLRead(ctx context.Context, p pollGQLCall) (pollGQLAnswer, error) {
	owner, name, err := ownerAndName(p.repo)
	if err != nil {
		return pollGQLAnswer{}, err
	}
	args := []string{"api", "graphql", "-f", "o=" + owner, "-f", "r=" + name, "-F", "n=" + p.n}
	if p.head != "" {
		args = append(args, "-f", "h="+p.head)
	}
	args = append(args, "-f", "query="+pollGQLQuery(p.head != ""))
	run := h.host.Run(ctx, args...)
	switch {
	case run.NoStart != nil:
		return pollGQLAnswer{}, fmt.Errorf("gh api graphql: %w", run.NoStart)
	case run.CutShort:
		return pollGQLAnswer{}, fmt.Errorf("gh api graphql: cut short: %w", cmp.Or(context.Cause(ctx), context.Canceled))
	case !utf8.Valid(run.Stdout):
		return pollGQLAnswer{}, &notText{stream: "stdout"}
	case !utf8.Valid(run.Stderr):
		return pollGQLAnswer{}, &notText{stream: "stderr"}
	}
	if code := cmp.Or(-run.Signal, run.Exit); code != 0 {
		line, ok := lastLine(string(run.Stderr))
		if !ok {
			line = fmt.Sprintf("gh exit %d", code)
		}
		return pollGQLAnswer{}, &unpolled{msg: line}
	}
	answer, err := Loads(strings.ReplaceAll(strings.ReplaceAll(string(run.Stdout), "\r\n", "\n"), "\r", "\n"))
	switch {
	case errors.Is(err, ErrTooDeep):
		return pollGQLAnswer{}, err
	case err != nil:
		return pollGQLAnswer{}, &unpolled{msg: pollUnreadable + err.Error()}
	}
	got, err := pollGQLFields(answer, p.head != "")
	if err != nil {
		return pollGQLAnswer{}, &unpolled{msg: pollUnreadable + err.Error()}
	}
	return pollGQLCheck(got, p.n)
}

// pollGQLRaw is the answer's parts before poll checks their types.
type pollGQLRaw struct {
	remaining, limit any
	reset            int64
	fields           []any
	commit           any
}

// pollGQLFields takes the budget, the head fields and the commit out of answer, each read as Python's
// subscripts read it, in the Python's order. A part that is missing or of the wrong kind is an error,
// as Python's KeyError, TypeError, IndexError or ValueError, whose text poll's unpolled error carries.
func pollGQLFields(answer any, head bool) (pollGQLRaw, error) {
	var raw pollGQLRaw
	data, err := pyIndex(answer, "data")
	if err != nil {
		return raw, err
	}
	rl, err := pyIndex(data, "rateLimit")
	if err != nil {
		return raw, err
	}
	repo, err := pyIndex(data, "repository")
	if err != nil {
		return raw, err
	}
	pr, err := pyIndex(repo, "pullRequest")
	if err != nil {
		return raw, err
	}
	if raw.remaining, err = pyIndex(rl, "remaining"); err != nil {
		return raw, err
	}
	if raw.limit, err = pyIndex(rl, "limit"); err != nil {
		return raw, err
	}
	at, err := pyIndex(rl, "resetAt")
	if err != nil {
		return raw, err
	}
	var ok bool
	if raw.reset, ok = ghEpoch(at); !ok {
		return raw, fmt.Errorf("the reset time %s is not %%Y-%%m-%%dT%%H:%%M:%%SZ", Repr(at))
	}
	for _, k := range pollFieldNames {
		v, err := pyIndex(pr, k)
		if err != nil {
			return raw, err
		}
		raw.fields = append(raw.fields, v)
	}
	if head {
		raw.commit, err = pyIndex(repo, "object")
		return raw, err
	}
	commits, err := pyIndex(pr, "commits")
	if err != nil {
		return raw, err
	}
	nodes, err := pyIndex(commits, "nodes")
	if err != nil {
		return raw, err
	}
	last, err := pyLastItem(nodes)
	if err != nil {
		return raw, err
	}
	raw.commit, err = pyIndex(last, "commit")
	return raw, err
}

// pyLastItem is Python's v[-1]: a list's last item, a string's last character, and an IndexError for
// an empty one. An object has no key -1, a KeyError, and any other value is not subscriptable.
func pyLastItem(v any) (any, error) {
	switch v := v.(type) {
	case []any, string:
		items, err := pyIter(v)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, errors.New(indexOut)
		}
		return items[len(items)-1], nil
	case *Object:
		return nil, faultf("-1")
	}
	return nil, faultf("'%s' object is not subscriptable", pyTypeName(v))
}

// pollGQLCheck is the Python's check of the parts' types: the budget's numbers and the changed file
// count ints (a bool is one, as Python's isinstance has it), every other head field a string of
// non-space characters, and the commit an object. Else it is unpolled, "unreadable GraphQL answer
// for #<n>". The fields come back as Python's str prints them.
func pollGQLCheck(raw pollGQLRaw, n string) (pollGQLAnswer, error) {
	bad := &unpolled{msg: "unreadable GraphQL answer for #" + n}
	for _, v := range []any{raw.remaining, raw.limit, raw.fields[pollFieldChanged]} { // outcome-scan: ok the PR's changed file count from gh; this line reads no file's column
		if _, ok := wholeInt(v); !ok {
			return pollGQLAnswer{}, bad
		}
	}
	for i, v := range raw.fields {
		if s, ok := v.(string); i != pollFieldChanged && (!ok || s == "" || strings.IndexFunc(s, pySpace) >= 0) {
			return pollGQLAnswer{}, bad
		}
	}
	commit, ok := raw.commit.(*Object)
	if !ok {
		return pollGQLAnswer{}, bad
	}
	remaining, _ := wholeInt(raw.remaining)
	limit, _ := wholeInt(raw.limit)
	got := pollGQLAnswer{rate: fmt.Sprintf("%s %s %d", remaining, limit, raw.reset), commit: commit}
	for _, v := range raw.fields {
		got.fields = append(got.fields, Str(v))
	}
	return got, nil
}

// pollGQLChecks is commit c's check runs (newest first, as REST lists them), statuses and workflow
// runs, from poll's read, in the shapes REST's reads give, so checks and headExpected judge them as
// they judge REST's. A status GitHub expects but has not had (EXPECTED) is left out, as REST never
// lists one. A list past its first page, a workflow run with no file, or another shape is unpolled:
// each part read as Python's subscripts read it, whose KeyError or TypeError the Python took as
// unpolled. An infinite count past the page is an error that ends the run, as Python's OverflowError
// did.
func pollGQLChecks(c *Object) (runs, sts, wf []*Object, err error) {
	ctxs, suites, err := pollGQLConns(c)
	if err == nil {
		runs, sts, err = pollGQLContexts(ctxs)
	}
	if err == nil {
		wf, err = pollGQLSuites(c, suites)
	}
	if fault := (*pyFault)(nil); errors.As(err, &fault) {
		err = &unpolled{msg: pollUnreadableChecks + fault.msg}
	}
	return runs, sts, wf, err
}

// pollGQLConns is c's contexts and check suites. With no rollup (null, or another falsy value), the
// contexts are none. Either list past its first page is unpolled, naming the count and the commit.
func pollGQLConns(c *Object) (ctxs, suites any, err error) {
	roll, err := pyIndex(c, "statusCheckRollup")
	if err != nil {
		return nil, nil, err
	}
	if suites, err = pyIndex(c, "checkSuites"); err != nil {
		return nil, nil, err
	}
	ctxs = &Object{}
	ctxs.(*Object).Set("totalCount", Int("0"))
	ctxs.(*Object).Set("nodes", []any{})
	if pyTruthy(roll) {
		if ctxs, err = pyIndex(roll, "contexts"); err != nil {
			return nil, nil, err
		}
	}
	for _, conn := range []any{ctxs, suites} {
		total, err := pyIndex(conn, "totalCount")
		if err != nil {
			return nil, nil, err
		}
		nodes, err := pyIndex(conn, "nodes")
		if err != nil {
			return nil, nil, err
		}
		past, err := pollGQLPast(total, nodes)
		if err != nil || !past {
			if err != nil {
				return nil, nil, err
			}
			continue
		}
		count, err := pyD(total)
		if err != nil {
			// Python's OverflowError on an infinite count, which no except arm takes.
			return nil, nil, fmt.Errorf("cannot print the check count %s as a whole number", Repr(total))
		}
		oid, err := pyIndex(c, "oid")
		if err != nil {
			return nil, nil, err
		}
		short, err := first7(oid)
		if err != nil {
			return nil, nil, faultf("%s", err)
		}
		return nil, nil, &unpolled{msg: fmt.Sprintf("%s checks or check suites on %s, past one page", count, short)}
	}
	return ctxs, suites, nil
}

// pollGQLPast is Python's total > len(nodes): a list, an object or a string has a length, and total
// compares as a number. Any other nodes, or a total that is not a number, is a TypeError.
func pollGQLPast(total, nodes any) (bool, error) {
	switch nodes.(type) {
	case []any, *Object, string:
	default:
		return false, faultf("object of type '%s' has no len()", pyTypeName(nodes))
	}
	items, err := pyIter(nodes)
	if err != nil {
		return false, err
	}
	if n, ok := wholeInt(total); ok {
		return intCmp(n, Int(fmt.Sprint(len(items)))) > 0, nil
	}
	if f, ok := total.(float64); ok {
		return f > float64(len(items)), nil
	}
	return false, faultf("'>' not supported between instances of '%s' and 'int'", pyTypeName(total))
}

// pollGQLContexts is the contexts' check runs, sorted newest first by id, and their statuses but
// those still EXPECTED. Each status and conclusion is lowered, as REST gives them.
func pollGQLContexts(ctxs any) (runs, sts []*Object, err error) {
	nodes, err := pyIndex(ctxs, "nodes")
	if err != nil {
		return nil, nil, err
	}
	items, err := pyLoop(nodes)
	if err != nil {
		return nil, nil, err
	}
	for _, x := range items {
		if tn, err := pyIndex(x, "__typename"); err != nil {
			return nil, nil, err
		} else if !isStr(tn, "CheckRun") {
			continue
		}
		r, err := pollGQLObject(x, [][2]string{{"id", "databaseId"}, {"name", "name"}, {"status", "status"},
			{"conclusion", "conclusion"}, {"html_url", "permalink"}})
		if err != nil {
			return nil, nil, err
		}
		runs = append(runs, r)
	}
	if runs, err = pollGQLNewestFirst(runs); err != nil {
		return nil, nil, err
	}
	for _, x := range items {
		if tn, err := pyIndex(x, "__typename"); err != nil {
			return nil, nil, err
		} else if !isStr(tn, "StatusContext") {
			continue
		}
		if state, err := pyIndex(x, "state"); err != nil {
			return nil, nil, err
		} else if isStr(state, "EXPECTED") {
			continue
		}
		s, err := pollGQLObject(x, [][2]string{{"context", "context"}, {"state", "state"}, {"target_url", "targetUrl"}})
		if err != nil {
			return nil, nil, err
		}
		sts = append(sts, s)
	}
	return runs, sts, nil
}

// pollGQLSuites is the suites' workflow runs, in REST's shape, head_sha c's oid. A suite with no
// workflow run (null, or another falsy value) is no Actions run, and is left out.
func pollGQLSuites(c *Object, suites any) ([]*Object, error) {
	nodes, err := pyIndex(suites, "nodes")
	if err != nil {
		return nil, err
	}
	items, err := pyLoop(nodes)
	if err != nil {
		return nil, err
	}
	var wf []*Object
	for _, s := range items {
		w, err := pyIndex(s, "workflowRun")
		if err != nil {
			return nil, err
		}
		if !pyTruthy(w) {
			continue
		}
		r, err := pollGQLObject(w, [][2]string{{"id", "databaseId"}, {"event", "event"}})
		if err != nil {
			return nil, err
		}
		file, err := pyIndex(w, "file")
		if err != nil {
			return nil, err
		}
		path, err := pyIndex(file, "path")
		if err != nil {
			return nil, err
		}
		oid, err := pyIndex(c, "oid")
		if err != nil {
			return nil, err
		}
		r.Set("path", path)
		r.Set("head_sha", oid)
		from, err := pollGQLObject(s, [][2]string{{"status", "status"}, {"conclusion", "conclusion"}})
		if err != nil {
			return nil, err
		}
		r.Set("status", pyGet(from, "status"))
		r.Set("conclusion", pyGet(from, "conclusion"))
		url, err := pyIndex(w, "url")
		if err != nil {
			return nil, err
		}
		r.Set("html_url", url)
		wf = append(wf, r)
	}
	return wf, nil
}

// pollGQLObject is a new object with each pair's first key set to x's value under the second, read in
// order; a status, state or conclusion that is a string is lowered, as the Python's low did.
func pollGQLObject(x any, pairs [][2]string) (*Object, error) {
	o := &Object{}
	for _, p := range pairs {
		v, err := pyIndex(x, p[1])
		if err != nil {
			return nil, err
		}
		if s, ok := v.(string); ok && (p[0] == "status" || p[0] == "state" || p[0] == "conclusion") {
			v = droppedLower(s)
		}
		o.Set(p[0], v)
	}
	return o, nil
}

// pollGQLNewestFirst sorts runs by id, highest first, as Python's sorted(..., reverse=True) does: two
// with one id keep their order. Ids compare as Python's < compares them: numbers (an int, a float or
// a bool) with numbers, strings with strings. Two that cannot compare, a null among them, are a
// TypeError, which poll reads as unpolled. A list id, which Python compares item by item, is one that
// cannot compare here: GitHub gives a check run's id as an int.
func pollGQLNewestFirst(runs []*Object) ([]*Object, error) {
	var bad error
	slices.SortStableFunc(runs, func(a, b *Object) int {
		x, y := pyGet(a, "id"), pyGet(b, "id")
		after, err := pollGQLLess(x, y)
		if err == nil && !after {
			var before bool
			if before, err = pollGQLLess(y, x); err == nil && before {
				return -1
			}
		}
		if err != nil {
			bad = cmp.Or(bad, err)
			return 0
		}
		if after {
			return 1
		}
		return 0
	})
	return runs, bad
}

// pollGQLLess is Python's a < b for two ids: numbers by value, strings by code point, and a TypeError
// for any other pair.
func pollGQLLess(a, b any) (bool, error) {
	if ia, ok := wholeInt(a); ok {
		if ib, ok := wholeInt(b); ok {
			return intCmp(ia, ib) < 0, nil
		}
	}
	if fa, ok := pyFloat(a); ok {
		if fb, ok := pyFloat(b); ok {
			return fa < fb, nil
		}
	}
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			return sa < sb, nil
		}
	}
	return false, faultf("'<' not supported between instances of '%s' and '%s'", pyTypeName(a), pyTypeName(b))
}
