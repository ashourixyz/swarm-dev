package merge

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The wants of these tests are python3 3.14's: the Python ci_gate's expected, pr_tree, inactive,
// pr_expected and head_expected's memo branch on the same gh answers, with subprocess.run replaced by
// one that answers from a table (the PR shows the harness and its output). Where Python's Err embeds
// its exception's text, the test checks the prefix and that it is an Err. Where the Go parts from
// Python on purpose (a bad pattern's words, a merge sha or a memo that holds no strings), the test
// says so and wants the Go's rule.

const (
	exMerge = "fed4321cba" // the PR's merge commit; the head is wfSHA
	exWF    = ".github/workflows/"
)

var (
	exMergeRef  = []string{"api", "repos/o/r/commits/refs/pull/12/merge"}
	exWorkflows = []string{"api", "--paginate", "repos/o/r/actions/workflows?per_page=100"}
	exPRFiles   = []string{"api", "--paginate", filesPRPath}
	exCompare   = []string{"api", filesCmpPath}
	exMissing   = recorded{args: exMergeRef, result: failed(1, "HTTP 404: Not Found")}
)

// exListing is the answer to workflows' listing at ref: a file for each of names.
func exListing(ref string, names ...string) recorded {
	items := make([]string, len(names))
	for i, n := range names {
		items[i] = `{"type": "file", "name": "` + n + `", "path": "` + exWF + n + `"}`
	}
	return recorded{args: []string{"api", "repos/o/r/contents/.github/workflows?ref=" + ref}, result: answered("[" + strings.Join(items, ", ") + "]")}
}

// exRaw is the answer to workflows' raw read of the workflow name at ref.
func exRaw(ref, name, text string) recorded {
	return recorded{args: []string{"api", "-H", "Accept: application/vnd.github.raw", "repos/o/r/contents/" + exWF + name + "?ref=" + ref},
		result: answered(text)}
}

// exFiles is a PR files page or a compare's files list of paths.
func exFiles(paths ...string) string {
	items := make([]string, len(paths))
	for i, p := range paths {
		items[i] = `{"filename": "` + p + `", "status": "modified"}`
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// exPush is a merge commit's workflows: ci.yml on src/**, docs.yml on docs/**, rel.yml on a release
// branch.
func exPush() []recorded {
	return []recorded{exListing(exMerge, "ci.yml", "docs.yml", "rel.yml"),
		exRaw(exMerge, "ci.yml", "on:\n  push:\n    paths: ['src/**']\n"),
		exRaw(exMerge, "docs.yml", "on:\n  push:\n    paths:\n      - 'docs/**'\n"),
		exRaw(exMerge, "rel.yml", "on:\n  push:\n    branches: [release]\n"),
		{args: exPRFiles, result: answered(exFiles("src/a.go"))}}
}

func exCall(sha string, changed Int) expectCall {
	return expectCall{repo: "o/r", sha: sha, base: "main", n: "12", changed: changed}
}

// If expected waited on a workflow whose push filters do not cover the change (paths or branches),
// main would wait for a run that never starts; if a PR files list read short covered no path filter,
// it would not wait on one that does. Either goes red.
func TestExpectedWantsThePushWorkflowsThatCoverTheChange(t *testing.T) {
	for _, c := range []struct {
		name    string
		changed Int
		want    []string
	}{
		{"the PR's one file", "1", []string{exWF + "ci.yml"}},
		{"a list read short, which covers every path filter", "2", []string{exWF + "ci.yml", exWF + "docs.yml"}},
	} {
		host := &seqHost{t: t, answers: exPush()}
		got, err := hostCalls{host}.expected(t.Context(), exCall(exMerge, c.changed))
		if err != nil || !slices.Equal(got, c.want) || len(host.calls) != 5 {
			t.Errorf("%s: expected gave %q, %v after %d calls; want %q after 5", c.name, got, err, len(host.calls), c.want)
		}
	}
	host := &seqHost{t: t, answers: []recorded{{args: exListing(exMerge).args, result: failed(1, "HTTP 404: Not Found")}}}
	if got, err := (hostCalls{host}).expected(t.Context(), exCall(exMerge, "1")); err != nil || got == nil || len(got) != 0 || len(host.calls) != 1 {
		t.Errorf("no workflows folder gave %q, %v after %d calls; want [] after the listing alone", got, err, len(host.calls))
	}
}

// If expected skipped a workflow it cannot read, or a bad pattern, main would not wait on it and
// could call a red merge green; if it made either an Err, main would read it again for ever. If the
// Unread lost its path, the user could not tell which workflow to fix. Each goes red.
func TestExpectedEndsOnAnUnreadWorkflowOrABadPattern(t *testing.T) {
	host := &seqHost{t: t, answers: []recorded{exListing(exMerge, "ci.yml", "odd.yml"), exRaw(exMerge, "ci.yml", "on: push\n"),
		exRaw(exMerge, "odd.yml", "on:\n  push: x\n"), {args: exPRFiles, result: answered(exFiles("src/a.go"))}}}
	_, err := hostCalls{host}.expected(t.Context(), exCall(exMerge, "1"))
	var u *Unread
	if !errors.As(err, &u) || err.Error() != exWF+"odd.yml: push: x is not read" {
		t.Errorf("an unread workflow gave %v; want the Unread %q", err, exWF+"odd.yml: push: x is not read")
	}
	host = &seqHost{t: t, answers: []recorded{exListing(exMerge, "ci.yml"), exRaw(exMerge, "ci.yml", "on:\n  push:\n    paths: ['+x']\n"),
		{args: exPRFiles, result: answered(exFiles("src/a.go"))}}}
	_, err = hostCalls{host}.expected(t.Context(), exCall(exMerge, "1"))
	var bad *badPattern
	if !errors.As(err, &bad) || isErr(err) || errors.As(err, &u) {
		t.Errorf("a bad pattern gave %v; want its badPattern, as Python's re.error ends the run", err)
	}
}

// If prTree took a stale merge ref, or a missing one, for the commit the PR's runs came from, head
// would wait on the wrong workflows; if it read the first parent, or swallowed a failure GitHub
// may clear, it would judge the wrong tree. Each goes red.
func TestPRTreeIsTheMergeCommitOnlyWhenItMergesTheHead(t *testing.T) {
	const unreadable = "unreadable refs/pull/12/merge: "
	for _, c := range []struct {
		name   string
		result string // the answer, or "!" and gh's stderr for a gh that failed
		want   string // the tree, or the Err's text, or its prefix ending ": "
	}{
		{"a merge commit that merges the head", `{"sha": "fed4321cba", "parents": [{"sha": "base000"}, {"sha": "abc1234def"}]}`, exMerge},
		{"a stale one", `{"sha": "fed4321cba", "parents": [{"sha": "base000"}, {"sha": "old0000"}]}`, wfSHA},
		{"a 404", "!HTTP 404: Not Found (https://api.github.com/repos/o/r/commits/refs/pull/12/merge)", wfSHA},
		{"a 422", "!HTTP 422: No commit found for SHA: refs/pull/12/merge", wfSHA},
		{"a 500", "!HTTP 500: oops", "gh api repos/o/r/commits/refs/pull/12/merge: HTTP 500: oops"},
		{"not JSON", "nope", unreadable}, {"a list", "[]", unreadable}, {"no parents", `{"sha": "x"}`, unreadable},
		{"a parent past the first not an object", `{"sha": "x", "parents": [{}, 5]}`, unreadable},
		{"the first parent, not read", `{"sha": "fed4321cba", "parents": [5, {"sha": "abc1234def"}]}`, exMerge},
		{"parents a string", `{"sha": "x", "parents": "ab"}`, unreadable},
		{"parents one character", `{"sha": "x", "parents": "a"}`, wfSHA},
		{"parents an object", `{"sha": "x", "parents": {}}`, unreadable},
		{"no sha", `{"parents": [{}, {"sha": "abc1234def"}]}`, unreadable},
		{"no sha, stale", `{"parents": [{}]}`, unreadable},
		// Python gives 5 and reads workflows at ref=5; the Go reads it again.
		{"a sha that is not a string", `{"sha": 5, "parents": [{}, {"sha": "abc1234def"}]}`, unreadable},
		{"not UTF-8", "\xff", unreadable},
	} {
		result := answered(c.result)
		if stderr, isFail := strings.CutPrefix(c.result, "!"); isFail {
			result = failed(1, stderr)
		}
		host := &seqHost{t: t, answers: []recorded{{args: exMergeRef, result: result}}}
		got, err := hostCalls{host}.prTree(t.Context(), "o/r", wfSHA, "12")
		switch {
		case strings.HasSuffix(c.want, ": "):
			if !isErr(err) || !strings.HasPrefix(err.Error(), c.want) {
				t.Errorf("%s: prTree gave %q, %v; want an Err starting %q", c.name, got, err, c.want)
			}
		case strings.HasPrefix(c.want, "gh "):
			if !isErr(err) || err.Error() != c.want {
				t.Errorf("%s: prTree gave %q, %v; want the Err %q", c.name, got, err, c.want)
			}
		case err != nil || got != c.want:
			t.Errorf("%s: prTree gave %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	host := &seqHost{t: t, answers: []recorded{{args: exMergeRef, result: answered(strings.Repeat("[", maxDepth+1))}}}
	if _, err := (hostCalls{host}).prTree(t.Context(), "o/r", wfSHA, "12"); err == nil || isErr(err) {
		t.Errorf("an answer past the decoder's depth gave %v; want an error that is not an Err, as Python's RecursionError", err)
	}
}

// If inactive kept a disabled workflow (by hand, for inactivity, on a fork, or with no state), head
// would wait on a run Actions never starts; if it took a list path, which Python's set refuses,
// it would go on where Python ends. Either goes red.
func TestInactiveIsEveryWorkflowNotActive(t *testing.T) {
	host := &seqHost{t: t, answers: []recorded{{args: exWorkflows, result: answered(`{"total_count": 4, "workflows": [` +
		`{"path": ".github/workflows/ci.yml", "state": "active"}, {"path": ".github/workflows/old.yml", "state": "disabled_manually"}, ` +
		`{"path": ".github/workflows/fork.yml", "state": "disabled_fork"}, {"path": ".github/workflows/none.yml"}]}`)}}}
	off, err := hostCalls{host}.inactive(t.Context(), "o/r")
	want, _ := pyKeys(exWF+"fork.yml", exWF+"none.yml", exWF+"old.yml")
	got := make([]string, 0, len(off))
	for k := range off {
		got = append(got, k)
	}
	if slices.Sort(got); err != nil || !slices.Equal(got, want) {
		t.Errorf("inactive gave %q, %v; want %q", got, err, want)
	}
	host = &seqHost{t: t, answers: []recorded{{args: exWorkflows, result: answered(`{"total_count": 1, "workflows": [{"path": [1], "state": "x"}]}`)}}}
	const unhashable = "cannot use 'list' as a set element (unhashable type: 'list')"
	if _, err := (hostCalls{host}).inactive(t.Context(), "o/r"); err == nil || isErr(err) || err.Error() != unhashable {
		t.Errorf("a list path gave %v; want the error %q, not an Err", err, unhashable)
	}
}

// exPR is a head's workflows: ci.yml on any pull_request, opened.yml on opened alone, labeled.yml on
// both head types and more, old.yml which Actions disabled, odd.yml with no on: key, and é.yml on
// src/**; with bad, bad.yml on a pattern glob refuses.
func exPR(bad bool) []recorded {
	names := []string{"ci.yml", "opened.yml", "labeled.yml", "old.yml", "odd.yml", "é.yml"}
	if bad {
		names = slices.Insert(names, 5, "bad.yml")
	}
	return []recorded{exMissing, exListing(wfSHA, names...),
		exRaw(wfSHA, "ci.yml", "on: pull_request\n"),
		exRaw(wfSHA, "opened.yml", "on:\n  pull_request:\n    types: [opened]\n"),
		exRaw(wfSHA, "labeled.yml", "on:\n  pull_request:\n    types: [opened, synchronize, labeled]\n"),
		exRaw(wfSHA, "old.yml", "on: [pull_request]\n"),
		exRaw(wfSHA, "odd.yml", "name: odd\n"),
		exRaw(wfSHA, "bad.yml", "on:\n  pull_request:\n    paths: ['+x']\n"),
		exRaw(wfSHA, "é.yml", "on:\n  pull_request:\n    paths: ['src/**']\n"),
		{args: exWorkflows, result: answered(`{"total_count": 2, "workflows": [{"path": ".github/workflows/ci.yml", "state": "active"}, ` +
			`{"path": ".github/workflows/old.yml", "state": "disabled_inactivity"}]}`)},
		{args: exCompare, result: answered(`{"files": ` + exFiles("src/a.go") + `}`)}}
}

// exPRWant is pr_expected's want on exPR, exOdd its unread line for odd.yml and exSkipped its skipped.
var (
	exPRWant  = []string{exWF + "ci.yml", exWF + "labeled.yml", exWF + "é.yml"}
	exOdd     = exWF + "odd.yml (triggers not read: no on: key)"
	exSkipped = []string{exWF + "opened.yml"}
)

// If prExpected waited on a types list without synchronize, or on a workflow Actions disabled, head
// would wait for a run that never comes; if it waited on, skipped or ended at a workflow it cannot
// read, or lost a bad pattern, head would be stricter or quieter than Python. Each goes red. Python's
// line for bad.yml ends with re.error's "nothing to repeat at position 0"; the Go's has glob's words.
func TestPRExpectedWaitsOnlyOnWhatAPRHeadRuns(t *testing.T) {
	host := &seqHost{t: t, answers: exPR(true)}
	want, unread, skipped, err := hostCalls{host}.prExpected(t.Context(), exCall(wfSHA, "1"))
	wantUnread := []string{exOdd, exWF + "bad.yml (triggers not read: bad filter pattern \"+x\": missing argument to repetition operator: `+`)"}
	if err != nil || !slices.Equal(want, exPRWant) || !slices.Equal(unread, wantUnread) || !slices.Equal(skipped, exSkipped) || len(host.calls) != 11 {
		t.Errorf("prExpected gave %q, %q, %q, %v after %d calls; want %q, %q, %q after 11",
			want, unread, skipped, err, len(host.calls), exPRWant, wantUnread, exSkipped)
	}
}

// If prExpected read the head's workflows when the merge commit merges it, or read the compare past
// CompareFiles files, which cannot list them all, or the PR files API up to it, head would judge the
// wrong workflows or files. If it read inactive and the files with no workflow, it would spend reads
// for nothing. Each goes red: last is the read that ends each, the files read or the listing.
func TestPRExpectedReadsTheTreeAndFilesPythonReads(t *testing.T) {
	merges := []recorded{{args: exMergeRef, result: answered(`{"sha": "fed4321cba", "parents": [{"sha": "b"}, {"sha": "abc1234def"}]}`)},
		exListing(exMerge, "ci.yml"), exRaw(exMerge, "ci.yml", "on:\n  pull_request:\n    branches: [main]\n"),
		{args: exWorkflows, result: answered(`{"total_count": 0, "workflows": []}`)}, {args: exCompare, result: answered(`{"files": []}`)}}
	many := make([]string, 0, CompareFiles+1)
	for i := range CompareFiles {
		many = append(many, "docs/"+strconv.Itoa(i)+".md")
	}
	many = append(many, "src/a.go")
	over := []recorded{exMissing, exListing(wfSHA, "ci.yml"), exRaw(wfSHA, "ci.yml", "on:\n  pull_request:\n    paths: ['src/**']\n"),
		{args: exWorkflows, result: answered(`{"total_count": 0, "workflows": []}`)}, {args: exPRFiles, result: answered(exFiles(many...))},
		{args: exCompare, result: answered(`{"files": ` + exFiles(many[:CompareFiles]...) + `}`)}}
	none := []recorded{exMissing, {args: exListing(wfSHA).args, result: failed(1, "HTTP 404: Not Found")}}
	for _, c := range []struct {
		name    string
		answers []recorded
		changed Int
		want    []string
		calls   int
		last    []string
	}{
		{"at the merge commit", merges, "0", []string{exWF + "ci.yml"}, 5, exCompare},
		{"over 300 files", over, "301", []string{exWF + "ci.yml"}, 5, exPRFiles},
		{"at 300 files", over, "300", []string{}, 5, exCompare},
		{"no workflows", none, "1", []string{}, 2, none[1].args},
	} {
		host := &seqHost{t: t, answers: c.answers}
		want, unread, skipped, err := hostCalls{host}.prExpected(t.Context(), exCall(wfSHA, c.changed))
		if err != nil || !slices.Equal(want, c.want) || len(unread) != 0 || len(skipped) != 0 || len(host.calls) != c.calls ||
			!slices.Equal(host.calls[len(host.calls)-1], c.last) {
			t.Errorf("%s: prExpected gave %q, %q, %v after %q; want %q, [] after %d calls, the last %q",
				c.name, want, unread, err, host.calls, c.want, c.calls, c.last)
		}
	}
}

// pyMemo is the memo python3's head_expected wrote for exPR(false) through json.dump, é as its \u
// escape. Python knew no skipped list, so it has two lists; exMemo is the Go's, which adds skipped.
const (
	pyMemo = `[[".github/workflows/ci.yml", ".github/workflows/labeled.yml", ".github/workflows/\u00e9.yml"], ` +
		`[".github/workflows/odd.yml (triggers not read: no on: key)"]]`
	exMemo = `[[".github/workflows/ci.yml", ".github/workflows/labeled.yml", ".github/workflows/\u00e9.yml"], ` +
		`[".github/workflows/odd.yml (triggers not read: no on: key)"], [".github/workflows/opened.yml"]]`
)

// exHeadRun is what one headWant run gave, with its count of gh calls and its store's log.
type exHeadRun struct {
	want, unread, skipped []string
	err                   error
	calls                 int
	log                   []string
}

// exHead runs headWant on args, gh answering from answers, through a spy on the real store.
func exHead(t *testing.T, answers []recorded, args ...string) exHeadRun {
	host := &seqHost{t: t, answers: answers}
	st := &spyStore{}
	want, unread, skipped, err := hostCalls{host}.headWant(t.Context(), st, headCall{repo: "o/r", sha: wfSHA, args: args})
	return exHeadRun{want, unread, skipped, err, len(host.calls), st.log}
}

// fresh reports whether r is exPR(false)'s answer, read from GitHub in 10 calls, with log as its
// store's writes.
func (r exHeadRun) fresh(log ...string) bool {
	return r.err == nil && slices.Equal(r.want, exPRWant) && slices.Equal(r.unread, []string{exOdd}) &&
		slices.Equal(r.skipped, exSkipped) && r.calls == 10 && slices.Equal(r.log, log)
}

// If headWant wrote the memo in other bytes than json.dump's, or dropped its skipped list, a later read
// of the memo would lose the not-run line; if it could not read a two-list memo, Python's, it would
// read the workflows again; if it read them again past a memo, a wait would spend its reads; if it
// took an unreadable memo, it would wait on nothing. Each goes red.
func TestHeadWantKeepsTheMemoAsPythonDoes(t *testing.T) {
	memo := filepath.Join(t.TempDir(), "memo")
	for _, c := range []struct{ name, content string }{
		{"an empty memo, as mktemp leaves it", ""}, {"a truncated one", `[["a"`}, {"one not UTF-8", "[[\"\xff\"], []]"},
		{"one of [5, 6], which Python unpacks", "[5, 6]"}, {"one of [[5], []], which Python takes", "[[5], []]"},
		{"one of four lists", "[[], [], [], []]"}, {"one whose third list holds no strings", "[[], [], [5]]"},
	} {
		if err := os.WriteFile(memo, []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		r := exHead(t, exPR(false), "main", "12", "1", memo)
		if data, _ := os.ReadFile(memo); !r.fresh("write "+memo) || string(data) != exMemo {
			t.Errorf("%s: headWant gave %+v, memo %q; want %q, [%q] after 10 calls, one write, memo %q",
				c.name, r, data, exPRWant, exOdd, exMemo)
		}
	}
	for _, c := range []struct {
		memo    string
		skipped []string
	}{{pyMemo, []string{}}, {exMemo, exSkipped}} {
		if err := os.WriteFile(memo, []byte(c.memo), 0o600); err != nil {
			t.Fatal(err)
		}
		r := exHead(t, nil, "main", "12", "1", memo)
		if r.err != nil || !slices.Equal(r.want, exPRWant) || !slices.Equal(r.unread, []string{exOdd}) ||
			!slices.Equal(r.skipped, c.skipped) || r.calls != 0 || len(r.log) != 0 {
			t.Errorf("the memo %s gave %+v; want %q, [%q], %q with no call and no write", c.memo, r, exPRWant, exOdd, c.skipped)
		}
	}
}

// exSkipAnswers is a head's workflows, one per text, named w0.yml, w1.yml and on, with no merge ref,
// none disabled and one file changed; with no texts, its workflows folder is missing.
func exSkipAnswers(texts ...string) []recorded {
	names := make([]string, len(texts))
	for i := range texts {
		names[i] = "w" + strconv.Itoa(i) + ".yml"
	}
	if len(texts) == 0 {
		return []recorded{exMissing, {args: exListing(wfSHA).args, result: failed(1, "HTTP 404: Not Found")}}
	}
	answers := []recorded{exMissing, exListing(wfSHA, names...)}
	for i, text := range texts {
		answers = append(answers, exRaw(wfSHA, names[i], text))
	}
	return append(answers, recorded{args: exWorkflows, result: answered(`{"total_count": 0, "workflows": []}`)},
		recorded{args: exCompare, result: answered(`{"files": ` + exFiles("src/a.go") + `}`)})
}

// exSkipRuns is sha's workflow runs: a green pull_request run of each of paths.
func exSkipRuns(paths ...string) recorded {
	items := make([]string, len(paths))
	for i, p := range paths {
		items[i] = `{"id": ` + strconv.Itoa(i+1) + `, "path": "` + p + `", "event": "pull_request", "head_sha": "` + wfSHA +
			`", "status": "completed", "conclusion": "success"}`
	}
	return recorded{args: hdRuns, result: answered(`{"total_count": ` + strconv.Itoa(len(paths)) + `, "workflow_runs": [` + strings.Join(items, ", ") + `]}`)}
}

// If headExpected left a workflow whose types skip synchronize out with no word, a review would pass a
// later head that workflow never checked; if it named one that ran on the head (a PR's first head), or
// one that holds synchronize, or spoke or read runs where no workflow skips, it would cry wolf or spend
// reads. If the line changed the wait, a head would wait on a run that never comes, and if a failed
// runs read that only the line needs ended the read, a wait would end on it. Each goes red: the
// want is the notes, red and waiting lines, and the gh calls.
func TestHeadExpectedNamesAWorkflowWhoseTypesSkipALaterHead(t *testing.T) {
	const opened, sync = "on:\n  pull_request:\n    types: [opened, reopened]\n", "on:\n  pull_request:\n    types: [opened, synchronize]\n"
	notRun := "not run on abc1234: " + exWF + "w0.yml (its types skip synchronize)"
	pending := []string{exWF + "w1.yml (no run on abc1234)"}
	for _, c := range []struct {
		name        string
		answers     []recorded
		notes, wait []string
		calls       int
	}{
		{"types [opened] on a later head", append(exSkipAnswers(opened), exSkipRuns()), []string{notRun}, nil, 6},
		{"types [opened] on the head it ran on", append(exSkipAnswers(opened), exSkipRuns(exWF+"w0.yml")), nil, nil, 6},
		{"types [opened] beside a workflow it waits on", append(exSkipAnswers(opened, sync), exSkipRuns()), []string{notRun}, pending, 7},
		{"types with synchronize", append(exSkipAnswers(sync), exSkipRuns()), nil, []string{exWF + "w0.yml (no run on abc1234)"}, 6},
		{"types [synchronize], which never checks a first head", exSkipAnswers("on:\n  pull_request:\n    types: [synchronize]\n"), nil, nil, 5},
		{"types [closed], which never checks a head", exSkipAnswers("on:\n  pull_request:\n    types: [closed]\n"), nil, nil, 5},
		{"a workflow with no types", append(exSkipAnswers("on: pull_request\n"), exSkipRuns()), nil, []string{exWF + "w0.yml (no run on abc1234)"}, 6},
		{"no workflows", exSkipAnswers(), nil, nil, 2},
		{"types [opened], its runs not read", append(exSkipAnswers(opened), recorded{args: hdRuns, result: failed(1, "HTTP 502: Bad Gateway")}),
			[]string{"not checked on abc1234 (its runs could not be read: gh " + strings.Join(hdRuns, " ") + ": HTTP 502: Bad Gateway): " + exWF + "w0.yml (its types skip synchronize)"}, nil, 6},
	} {
		host := &seqHost{t: t, answers: c.answers}
		red, wait, notes, err := hostCalls{host}.headExpected(t.Context(), &spyStore{}, headCall{repo: "o/r", sha: wfSHA, args: []string{"main", "12", "1"}})
		if err != nil || len(red) != 0 || !slices.Equal(wait, c.wait) || !slices.Equal(notes, c.notes) || len(host.calls) != c.calls {
			t.Errorf("%s: headExpected gave %q, %q, %q, %v after %d calls; want no red, %q, %q after %d",
				c.name, red, wait, notes, err, len(host.calls), c.wait, c.notes, c.calls)
		}
	}
	// A workflow it waits on still needs its runs: a failed read there ends the read as before.
	host := &seqHost{t: t, answers: append(exSkipAnswers(opened, sync), recorded{args: hdRuns, result: failed(1, "HTTP 502: Bad Gateway")})}
	_, _, _, err := hostCalls{host}.headExpected(t.Context(), &spyStore{}, headCall{repo: "o/r", sha: wfSHA, args: []string{"main", "12", "1"}})
	if !isErr(err) {
		t.Errorf("a failed runs read beside a waited workflow gave %v; want the Err", err)
	}
}

// If headWant wrote a memo when none is named, or named empty, it would write where the caller keeps
// nothing; if it read past a missing <changed>, a changed int() refuses, a memo that cannot be
// written or one nested past the decoder's depth, it would go on where Python ends. Each goes red.
func TestHeadWantEndsWherePythonEnds(t *testing.T) {
	for _, args := range [][]string{{"main", "12", "1"}, {"main", "12", "1", ""}} {
		if r := exHead(t, exPR(false), args...); !r.fresh() {
			t.Errorf("args %q: headWant gave %+v; want %q, [%q] after 10 calls, no write", args, r, exPRWant, exOdd)
		}
	}
	dir := t.TempDir()
	deep := filepath.Join(dir, "deep")
	if err := os.WriteFile(deep, []byte(strings.Repeat("[", maxDepth+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		args  []string
		want  string // the error's text, or "" for any error that is not an Err
		calls int
	}{
		{"a missing changed", []string{"main", "12"}, indexOut, 0},
		{"changed not an int", []string{"main", "12", "x"}, "invalid literal for int() with base 10: 'x'", 0},
		{"a memo in no folder", []string{"main", "12", "1", filepath.Join(dir, "no", "memo")}, "", 10},
		{"a memo too deep", []string{"main", "12", "1", deep}, "", 0},
	} {
		r := exHead(t, exPR(false), c.args...)
		if r.err == nil || isErr(r.err) || (c.want != "" && r.err.Error() != c.want) || r.calls != c.calls {
			t.Errorf("%s: headWant gave %v after %d calls; want an error that is not an Err, %q, after %d", c.name, r.err, r.calls, c.want, c.calls)
		}
	}
}

// If a workflow path that is not a string reached want, no run's path could match it, and the wait
// would never end; if a PR file path that is not a string reached covers, the Go would match it apart
// from Python's re. Each is an error that is not an Err, so the run ends: if either were kept, or
// read again, this goes red. Python keeps the first in want ([5]) and, with no paths filter, never
// reads the second (['.github/workflows/ci.yml']).
func TestExpectedPathsAreStrings(t *testing.T) {
	none := recorded{args: exWorkflows, result: answered(`{"total_count": 0, "workflows": []}`)}
	for _, c := range []struct {
		name    string
		answers []recorded
		want    string
	}{
		{"a workflow path", []recorded{exMissing, {args: exListing(wfSHA).args, result: answered(`[{"type": "file", "name": "ci.yml", "path": 5}]`)},
			{args: []string{"api", "-H", "Accept: application/vnd.github.raw", "repos/o/r/contents/5?ref=" + wfSHA}, result: answered("on: pull_request\n")},
			none, {args: exCompare, result: answered(`{"files": ` + exFiles("src/a.go") + `}`)}},
			"the workflow path 5 is not a string, so no run's path can match it"},
		{"a PR file path", []recorded{exMissing, exListing(wfSHA, "ci.yml"), exRaw(wfSHA, "ci.yml", "on: pull_request\n"),
			none, {args: exCompare, result: answered(`{"files": [{"filename": 5}]}`)}},
			"the PR's files hold a path that is not a string: 5"},
	} {
		host := &seqHost{t: t, answers: c.answers}
		want, _, _, err := hostCalls{host}.prExpected(t.Context(), exCall(wfSHA, "1"))
		if err == nil || isErr(err) || err.Error() != c.want {
			t.Errorf("%s that is not a string gave %q, %v; want the error %q, not an Err", c.name, want, err, c.want)
		}
	}
}
