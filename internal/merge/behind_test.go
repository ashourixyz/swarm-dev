package merge

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of the behind and merged tests are python3 3.14's: the Python ci_gate's behind and merged on the
// same answers, with subprocess.run answering gh from a table and time.sleep recording each wait (the
// PR shows the harness and its output). Where Python's text ends with the repr of a TypeError, a want
// marked "own" is the Go's reason after the same prefix, as behind.go's comment says.

// behindHost answers each gh call from its answers for that argv, in order, the last again once all
// are used, as seqHost does. It records each call.
type behindHost struct {
	answers map[string][]iface.GhResult
	calls   []string
}

func (h *behindHost) Run(_ context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls = append(h.calls, key)
	as := h.answers[key]
	if len(as) == 0 {
		return failed(1, "no recorded answer")
	}
	return as[min(len(slices.DeleteFunc(slices.Clone(h.calls), func(c string) bool { return c != key })), len(as))-1]
}

const (
	behindSHA  = "abc1234def56789abc1234def56789abc1234def"
	behindPath = "api repos/o/r/compare/" + behindSHA + "...main"
	behindWait = 2500 * time.Millisecond
	// behindPre is the start of behind's unreadable-compare Err.
	behindPre = "Err 'unreadable compare of abc1234 with main: "
)

// behindShow is behind's result as the harness prints it.
func behindShow(n any, off []string, err error) string {
	var u *Unlisted
	if errors.As(err, &u) {
		return "Unlisted " + Repr(u.Error())
	}
	if err != nil {
		return shown(nil, err)
	}
	return "(" + Repr(n) + ", " + Repr(off) + ")"
}

// behindRun runs behind on o/r's compare of behindSHA with base, the board board/ and retros/*.md,
// and wait, gh answering the call path with answers. It gives the result as the harness prints it, the
// calls and the waits.
func behindRun(base, path string, wait float64, answers ...iface.GhResult) (string, []string, []time.Duration) {
	h := &behindHost{answers: map[string][]iface.GhResult{path: answers}}
	var sleeps []time.Duration
	n, off, err := hostCalls{h}.behind(context.Background(), behindCall{repo: "o/r", sha: behindSHA, base: base,
		board: []string{"board/", "retros/*.md"}, wait: wait, sleep: func(d time.Duration) { sleeps = append(sleeps, d) }})
	return behindShow(n, off, err), h.calls, sleeps
}

const behindCount = `{"ahead_by": 4, "files": [{"filename": "board/stories/a.md", "status": "removed"},` +
	` {"filename": "board/README.md"}, {"filename": "bin/swarm.sh", "previous_filename": "bin/old.sh"},` +
	` {"filename": "board/epics/b.md", "previous_filename": "docs/b.md"}, {"filename": "retros/v1.0.0.md"},` +
	` {"filename": "retros/x.sh"}, {"filename": "x", "previous_filename": ""}, {"filename": "", "previous_filename": null}]}`

// If behind kept a board path, dropped a board README.md, a renamed file's old path or a glob's miss,
// or kept an empty path, the first case goes red. If it quoted the base other than Python's
// quote(base, safe=""), its call has no answer. If it read again after a 404, a failure that is not an
// Err or a wait time.sleep refuses, or did not read again after a transient one, or waited other than
// the wait it was given, the calls or the waits go red.
func TestBehindReadsTheCompare(t *testing.T) {
	const transient502, reset = "HTTP 502: Bad Gateway (https://api.github.com/x)", "read tcp: connection reset by peer"
	const notFound, unavailable = "gh: Not Found (HTTP 404)", "HTTP 503: Service Unavailable"
	one := answered(`{"ahead_by": 1, "files": [{"filename": "a.go"}]}`)
	cases := []struct {
		name, base, path string
		wait             float64
		answers          []iface.GhResult
		want             string
		calls, sleeps    int
	}{
		{"count and off-board paths", "main", behindPath, 2.5, []iface.GhResult{answered(behindCount)},
			"(4, ['board/README.md', 'bin/swarm.sh', 'bin/old.sh', 'docs/b.md', 'retros/x.sh', 'x'])", 1, 0},
		{"a base quoted whole", "release/v1.0 x~ü", "api repos/o/r/compare/" + behindSHA + "...release%2Fv1.0%20x~%C3%BC", 2.5,
			[]iface.GhResult{answered(`{"ahead_by": 0, "files": []}`)}, "(0, [])", 1, 0},
		{"two transient failures, then the answer", "main", behindPath, 2.5,
			[]iface.GhResult{failed(1, transient502+"\n"), failed(1, reset+"\n"), one}, "(1, ['a.go'])", 3, 2},
		{"a 404 is not read again", "main", behindPath, 2.5, []iface.GhResult{failed(1, notFound+"\n")},
			"Err 'gh api repos/o/r/compare/" + behindSHA + "...main: " + notFound + "'", 1, 0},
		{"three transient failures", "main", behindPath, 2.5, []iface.GhResult{failed(1, unavailable+"\n")},
			"Err 'gh api repos/o/r/compare/" + behindSHA + "...main: " + unavailable + "'", 3, 2},
		{"a transient failure, then a 404", "main", behindPath, 2.5, []iface.GhResult{failed(1, "HTTP 502: Bad Gateway\n"), failed(1, notFound+"\n")},
			"Err 'gh api repos/o/r/compare/" + behindSHA + "...main: " + notFound + "'", 2, 1},
		{"stdout not UTF-8", "main", behindPath, 2.5, []iface.GhResult{answered("\xff")}, "not an Err", 1, 0},
		{"a wait time.sleep refuses", "main", behindPath, -1, []iface.GhResult{failed(1, "HTTP 502: Bad Gateway\n"), one},
			"not an Err: sleep length must be non-negative", 1, 0},
		{"not JSON", "main", behindPath, 2.5, []iface.GhResult{answered("not json")}, "not an Err", 1, 0},
	}
	for _, c := range cases {
		got, calls, sleeps := behindRun(c.base, c.path, c.wait, c.answers...)
		if !matches(got, c.want) || len(calls) != c.calls || len(sleeps) != c.sleeps ||
			slices.ContainsFunc(sleeps, func(d time.Duration) bool { return d != behindWait }) {
			t.Errorf("%s: behind = %s, %d calls, waits %v; want %s, %d calls, %d waits of %v",
				c.name, got, len(calls), sleeps, c.want, c.calls, c.sleeps, behindWait)
		}
	}
}

// Each want is the harness's line for the same answer, but those marked own. If behind read the
// compare's parts in another order than Python's, took a float, a string or None as a count, printed a
// bool count other than as Python's str and %d do, checked the 300 files after the paths, or let a path
// that is not a string through, a case goes red.
func TestBehindReadsEachShapeAsPython(t *testing.T) {
	files300 := `{"ahead_by": 2, "files": [` + strings.Repeat(`{"filename": 5}, `, 299) + `{"filename": 5}]}`
	board299 := `{"ahead_by": 1, "files": [` + strings.Repeat(`{"filename": "board/x"}, `, 298) + `{"filename": "board/x"}]}`
	cases := []struct{ name, answer, want string }{
		{"null (own)", `null`, behindPre + "the answer is not an object'"},
		{"a list (own)", `[]`, behindPre + "the answer is not an object'"},
		{"no ahead_by", `{"files": []}`, `Err "unreadable compare of abc1234 with main: KeyError('ahead_by')"`},
		{"no files", `{"ahead_by": 1}`, `Err "unreadable compare of abc1234 with main: KeyError('files')"`},
		{"files null (own)", `{"ahead_by": 1, "files": null}`, behindPre + "files is not a list'"},
		{"a file that is a number (own)", `{"ahead_by": 1, "files": [1]}`, behindPre + "a file is not an object'"},
		{"a file with no filename", `{"ahead_by": 1, "files": [{}]}`, `Err "unreadable compare of abc1234 with main: KeyError('filename')"`},
		{"a file that is a string (own)", `{"ahead_by": 1, "files": ["a"]}`, behindPre + "a file is not an object'"},
		{"files an object (own)", `{"ahead_by": 1, "files": {"a": 1}}`, behindPre + "files is not a list'"},
		{"files an empty object", `{"ahead_by": 0, "files": {}}`, "(0, [])"},
		{"files an empty string", `{"ahead_by": 0, "files": ""}`, "(0, [])"},
		{"ahead_by a string", `{"ahead_by": "3", "files": []}`, `Err "unreadable compare of abc1234 with main: ahead_by '3'"`},
		{"ahead_by a float", `{"ahead_by": 3.0, "files": []}`, behindPre + "ahead_by 3.0'"},
		{"ahead_by null", `{"ahead_by": null, "files": [{"filename": "a"}]}`, behindPre + "ahead_by None'"},
		{"ahead_by true", `{"ahead_by": true, "files": [{"filename": "a"}]}`, "(True, ['a'])"},
		{"ahead_by true and no file", `{"ahead_by": true, "files": []}`,
			"Unlisted 'the compare of abc1234 with main lists no file for 1 commit(s)'"},
		{"a filename that is a number", `{"ahead_by": 2, "files": [{"filename": 5}]}`,
			"not an Err: 'int' object has no attribute 'rsplit'"},
		{"an old path that is a list", `{"ahead_by": 2, "files": [{"filename": "a", "previous_filename": [1]}]}`,
			"not an Err: 'list' object has no attribute 'rsplit'"},
		{"only falsy paths", `{"ahead_by": 2, "files": [{"filename": 0, "previous_filename": false}]}`,
			"Unlisted 'the compare of abc1234 with main lists no file for 2 commit(s)'"},
		{"300 files, none a string", files300, "Unlisted 'the compare of abc1234 with main lists 300 files, so it may be cut short'"},
		{"299 files on the board", board299, "(1, [])"},
		{"ahead_by below zero and no file", `{"ahead_by": -2, "files": []}`,
			"Unlisted 'the compare of abc1234 with main lists no file for -2 commit(s)'"},
		{"ahead_by past 2**64", `{"ahead_by": 123456789012345678901234567890, "files": [{"filename": "a"}]}`,
			"(123456789012345678901234567890, ['a'])"},
		{"every path on the board", `{"ahead_by": 2, "files": [{"filename": "board/x"}]}`, "(2, [])"},
		{"a good file, then one that is a number (own)", `{"ahead_by": 1, "files": [{"filename": "a"}, 1]}`,
			behindPre + "a file is not an object'"},
		{"a file with no filename, then one that is a number", `{"ahead_by": 1, "files": [{}, 1]}`,
			`Err "unreadable compare of abc1234 with main: KeyError('filename')"`},
		{"ahead_by given twice", `{"ahead_by": 1, "ahead_by": 2, "files": [{"filename": "a"}]}`, "(2, ['a'])"},
	}
	for _, c := range cases {
		if got, _, _ := behindRun("main", behindPath, 2.5, answered(c.answer)); got != c.want {
			t.Errorf("%s: behind = %s; want %s", c.name, got, c.want)
		}
	}
}

// merged's reads, by name, as the harness gives them.
const (
	behindH = "1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	behindN = "2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	behindS = "3333333ccccccccccccccccccccccccccccccccc"
)

// behindMergedRun runs merged on o/r with head behindH, new behindN and second behindS, gh answering the
// three compares with hn, hs and sh.
func behindMergedRun(hn, hs, sh iface.GhResult) (string, int) {
	path := func(a, b string) string { return "api repos/o/r/compare/" + a + "..." + b }
	h := &behindHost{answers: map[string][]iface.GhResult{
		path(behindH, behindN): {hn}, path(behindH, behindS): {hs}, path(behindS, behindH): {sh}}}
	extra, err := hostCalls{h}.merged(context.Background(), mergedCall{repo: "o/r", head: behindH, new: behindN, second: behindS})
	if err != nil {
		return shown(nil, err), len(h.calls)
	}
	return Repr(extra), len(h.calls)
}

// behindFiles is a compare's answer listing fs.
func behindFiles(fs ...string) iface.GhResult {
	return answered(`{"files": [` + strings.Join(fs, ", ") + `]}`)
}

// If merged passed a file whose status, old path or blob differs between the merge and the base, one
// only one of them lists, or one the PR changed (by its path, a renamed file's old path, or the PR's
// rename away from it), or kept the first file of a name, counted entries rather than names against
// 300, or read on past a read that failed, a case goes red.
func TestMergedListsWhatTheMergeDoesNotTakeWhole(t *testing.T) {
	const a, b = `{"filename": "a.go", "status": "modified", "sha": "x"}`, `{"filename": "b.go", "status": "renamed", "previous_filename": "old.go", "sha": "y"}`
	var f300, f299, e300 []string
	for i := range 300 {
		f300 = append(f300, `{"filename": "f`+Str(i)+`"}`)
		e300 = append(e300, `{"filename": "f`+Str(min(i, 298))+`"}`)
		if i < 299 {
			f299 = append(f299, f300[i])
		}
	}
	notFound := failed(1, "gh: Not Found (HTTP 404)\n")
	cases := []struct {
		name       string
		hn, hs, sh iface.GhResult
		want       string
		calls      int
	}{
		{"clean", behindFiles(a, b), behindFiles(a, b), behindFiles(`{"filename": "c.go", "status": "modified", "sha": "z"}`), "[]", 3},
		{"a status differs", behindFiles(a), behindFiles(`{"filename": "a.go", "status": "added", "sha": "x"}`), behindFiles(), "['a.go']", 3},
		{"a blob differs", behindFiles(a), behindFiles(`{"filename": "a.go", "status": "modified", "sha": "w"}`), behindFiles(), "['a.go']", 3},
		{"an old path differs", behindFiles(`{"filename": "b.go", "previous_filename": "o1"}`),
			behindFiles(`{"filename": "b.go", "previous_filename": "o2"}`), behindFiles(), "['b.go']", 3},
		{"a file only the merge changes, and one only the base", behindFiles(a, `{"filename": "z.go"}`),
			behindFiles(a, `{"filename": "w.go"}`), behindFiles(), "['w.go', 'z.go']", 3},
		{"a file both sides changed", behindFiles(`{"filename": "p.go", "sha": "x"}`), behindFiles(`{"filename": "p.go", "sha": "x"}`),
			behindFiles(`{"filename": "p.go", "sha": "q"}`), "['p.go']", 3},
		{"a rename whose old path the PR changed", behindFiles(b), behindFiles(b), behindFiles(`{"filename": "old.go"}`), "['b.go']", 3},
		{"a path the PR renamed away", behindFiles(`{"filename": "r.go"}`), behindFiles(`{"filename": "r.go"}`),
			behindFiles(`{"filename": "q.go", "previous_filename": "r.go"}`), "['r.go']", 3},
		{"a missing status and blob are None", behindFiles(`{"filename": "a.go"}`),
			behindFiles(`{"filename": "a.go", "status": null, "sha": null}`), behindFiles(), "[]", 3},
		{"the last file of a name wins", behindFiles(`{"filename": "a.go", "status": "added", "sha": "x"}`, a), behindFiles(a), behindFiles(), "[]", 3},
		{"300 files", behindFiles(f300...), behindFiles(), behindFiles(), "Err 'the compare of 1111111 with 2222222 lists 300 files, so it may be cut short'", 1},
		{"300 entries, 299 names", behindFiles(e300...), behindFiles(f299...), behindFiles(), "[]", 3},
		{"null (own)", answered("null"), behindFiles(), behindFiles(), "Err 'unreadable compare of 1111111 with 2222222: the answer is not an object'", 1},
		{"no files", answered("{}"), behindFiles(), behindFiles(), `Err "unreadable compare of 1111111 with 2222222: KeyError('files')"`, 1},
		{"a file with no filename", behindFiles(`{}`), behindFiles(), behindFiles(), `Err "unreadable compare of 1111111 with 2222222: KeyError('filename')"`, 1},
		{"a file that is a number (own)", behindFiles(`1`), behindFiles(), behindFiles(), "Err 'unreadable compare of 1111111 with 2222222: a file is not an object'", 1},
		{"a filename that is a list (own)", behindFiles(`{"filename": [1]}`), behindFiles(), behindFiles(),
			"Err 'unreadable compare of 1111111 with 2222222: a filename is not a string'", 1},
		// Python gives [] here, keying the files by 5: see merged's comment.
		{"a filename that is a number (own)", behindFiles(`{"filename": 5}`), behindFiles(`{"filename": 5}`), behindFiles(),
			"Err 'unreadable compare of 1111111 with 2222222: a filename is not a string'", 1},
		{"an old path in the PR that is a list", behindFiles(), behindFiles(), behindFiles(`{"filename": "a", "previous_filename": [1]}`), "not an Err", 3},
		{"an old path that is an object, compared", behindFiles(`{"filename": "a", "previous_filename": {"x": 1}}`),
			behindFiles(`{"filename": "a", "previous_filename": {"x": 1}}`), behindFiles(), "not an Err", 3},
		{"an old path that is a list, only in the merge", behindFiles(`{"filename": "a", "previous_filename": [1]}`), behindFiles(), behindFiles(), "['a']", 3},
		{"old paths 5 and 5.0 are one path", behindFiles(`{"filename": "a", "previous_filename": 5}`),
			behindFiles(`{"filename": "a", "previous_filename": 5}`), behindFiles(`{"filename": "b", "previous_filename": 5.0}`), "['a']", 3},
		{"the second read fails", behindFiles(a), notFound, behindFiles(),
			"Err 'gh api repos/o/r/compare/" + behindH + "..." + behindS + ": gh: Not Found (HTTP 404)'", 2},
		{"the third read is not JSON", behindFiles(a), behindFiles(a), answered("not json"), "not an Err", 3},
		{"a NaN blob on both sides", behindFiles(`{"filename": "a", "sha": NaN}`), behindFiles(`{"filename": "a", "sha": NaN}`), behindFiles(), "[]", 3},
	}
	for _, c := range cases {
		if got, calls := behindMergedRun(c.hn, c.hs, c.sh); !matches(got, c.want) || calls != c.calls {
			t.Errorf("%s: merged = %s, %d calls; want %s, %d calls", c.name, got, calls, c.want, c.calls)
		}
	}
}

// The modes through the registry, as the _ci-gate entry runs them. If behind or merged were not
// registered, main would run in their place; if behind split its board at anything but a newline, or
// read its arguments after its gh call, or merged's line named other than the
// first five and how many more, or either exited other than as the Python ci_gate's arms do, a case goes red.
func TestBehindAndMergedModes(t *testing.T) {
	more := behindFiles(`{"filename": "a"}`, `{"filename": "b"}`, `{"filename": "c"}`, `{"filename": "d"}`,
		`{"filename": "e"}`, `{"filename": "f"}`, `{"filename": "g"}`)
	five := behindFiles(`{"filename": "a"}`, `{"filename": "b"}`, `{"filename": "c"}`, `{"filename": "d"}`, `{"filename": "e"}`)
	m := func(a, b string) string { return "api repos/o/r/compare/" + a + "..." + b }
	merges := func(hn iface.GhResult) map[string][]iface.GhResult {
		return map[string][]iface.GhResult{m("h", "n"): {hn}, m("h", "s"): {behindFiles()}, m("s", "h"): {behindFiles()}}
	}
	cases := []struct {
		name    string
		args    []string
		answers map[string][]iface.GhResult
		out     string
		code    int
	}{
		{"behind's count and paths", []string{"behind", "o/r", behindSHA, "main", "board/\n\nretros/*.md", "0.5"},
			map[string][]iface.GhResult{behindPath: {answered(behindCount)}},
			"4\nboard/README.md\nbin/swarm.sh\nbin/old.sh\ndocs/b.md\nretros/x.sh\nx\n", 0},
		{"behind's board is one path a line", []string{"behind", "o/r", behindSHA, "main", "board/ retros/*.md", "0"},
			map[string][]iface.GhResult{behindPath: {answered(`{"ahead_by": 1, "files": [{"filename": "board/a"}]}`)}},
			"1\nboard/a\n", 0},
		{"behind's Unlisted", []string{"behind", "o/r", behindSHA, "main", "board/", "0"},
			map[string][]iface.GhResult{behindPath: {answered(`{"ahead_by": 1, "files": []}`)}},
			"error the compare of abc1234 with main lists no file for 1 commit(s)\n", unlistedExit},
		{"behind's Err", []string{"behind", "o/r", behindSHA, "main", "board/", "0"},
			map[string][]iface.GhResult{behindPath: {failed(1, "gh: Not Found (HTTP 404)")}},
			"error gh api repos/o/r/compare/" + behindSHA + "...main: gh: Not Found (HTTP 404)\n", ciError},
		{"behind's answer that is not JSON", []string{"behind", "o/r", behindSHA, "main", "board/", "0"},
			map[string][]iface.GhResult{behindPath: {answered("not json\n")}},
			"error repos/o/r/compare/" + behindSHA + "...main: not JSON as python3's json.loads reads it: expecting value at byte 0\n", ciError},
		{"behind with no wait", []string{"behind", "o/r", behindSHA, "main", "board/"}, nil, "error list index out of range\n", ciError},
		{"behind with a wait float() refuses", []string{"behind", "o/r", behindSHA, "main", "board/", "x"}, nil,
			"error could not convert string to float: 'x'\n", ciError},
		{"behind with a base that is not UTF-8", []string{"behind", "o/r", behindSHA, "ma\xffin", "board/", "0"}, nil,
			"error the base 'ma\\udcffin' is not UTF-8, so it cannot be quoted\n", ciError},
		{"merged's five and how many more", []string{"merged", "o/r", "h", "n", "s"}, merges(more), "a, b, c, d, e and 2 more\n", mergedListed},
		{"merged's five", []string{"merged", "o/r", "h", "n", "s"}, merges(five), "a, b, c, d, e\n", mergedListed},
		{"merged's none", []string{"merged", "o/r", "h", "n", "s"}, merges(behindFiles()), "", 0},
		{"merged's read that fails", []string{"merged", "o/r", "h", "n", "s"}, merges(failed(1, "HTTP 502: Bad Gateway")),
			"error gh " + m("h", "n") + ": HTTP 502: Bad Gateway\n", ciError},
		{"merged with no second", []string{"merged", "o/r", "h", "n"}, nil, "error list index out of range\n", ciError},
	}
	for _, c := range cases {
		h := &behindHost{answers: c.answers}
		var out bytes.Buffer
		code := CIGate(Deps{Host: h, Stdout: &out, Sleep: func(time.Duration) {}}, c.args)
		if code != c.code || out.String() != c.out || (c.answers == nil && len(h.calls) > 0) {
			t.Errorf("%s: exit %d, printed %q, ran %q; want exit %d, %q", c.name, code, out.String(), h.calls, c.code, c.out)
		}
	}
}
