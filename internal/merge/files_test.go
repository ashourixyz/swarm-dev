package merge

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// The wants of these tests are python3 3.14's: the Python ci_gate's workflows and pr_files, and
// urllib.parse.quote, on the same gh answers, with gh replaced by one that answers from a table (the PR
// shows the harness and its output). Where Python's Err embeds its exception's text, the Go's own words
// follow the same prefix, and the test checks the prefix and that it is an Err. tests/ci_gate_cases/
// files.cases and files-status.cases run the files modes on both sides; these cover what no mode shows:
// workflows, which no Go mode runs yet, None apart from an empty list, the hold's length and the quote.

const (
	wfSHA  = "abc1234def"
	wfList = "repos/o/r/contents/.github/workflows?ref=" + wfSHA
)

// wfListed is the answer to workflows' listing read.
func wfListed(result string) recorded {
	return recorded{args: []string{"api", wfList}, result: answered(result)}
}

// wfRaw is the answer to workflows' raw read of path.
func wfRaw(path, text string) recorded {
	return recorded{args: []string{"api", "-H", "Accept: application/vnd.github.raw", "repos/o/r/contents/" + path + "?ref=" + wfSHA},
		result: answered(text)}
}

// If workflows read a folder, a file of another extension or one named for YAML whose type is not
// "file", read a file other than raw, or lost the listing's order, expected would judge other
// workflows than Python: this goes red.
func TestWorkflowsReadsEachYAMLFileRawInOrder(t *testing.T) {
	host := &seqHost{t: t, answers: []recorded{
		wfListed(`[{"type":"dir","name":"sub.yml","path":".github/workflows/sub.yml"},` +
			`{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"},` +
			`{"type":"file","name":"README.md","path":".github/workflows/README.md"},` +
			`{"type":"file","name":"rel.yaml","path":".github/workflows/rel.yaml"}]`),
		wfRaw(".github/workflows/ci.yml", "on: push\n"),
		wfRaw(".github/workflows/rel.yaml", "on: pull_request\n"),
	}}
	got, err := hostCalls{host}.workflows(t.Context(), "o/r", wfSHA)
	want := []workflowFile{{".github/workflows/ci.yml", "on: push\n"}, {".github/workflows/rel.yaml", "on: pull_request\n"}}
	if err != nil || !slices.Equal(got, want) || len(host.calls) != 3 {
		t.Errorf("workflows gave %q, %v after %d calls; want %q after 3", got, err, len(host.calls), want)
	}
}

// If workflows swallowed a failed listing read other than a 404, a repo whose workflows cannot be read
// would expect none, and a merge would wait on nothing; if it passed a 404 on, a repo with no
// workflows folder could never merge. A 404 anywhere in the Err's text counts, as Python's `in` has
// it. Either goes red.
func TestWorkflowsNoFolderIsNoneAndOtherFailuresPassOn(t *testing.T) {
	for _, c := range []struct {
		name, stderr, want string
	}{
		{"a 404", "HTTP 404: Not Found (https://api.github.com/x)", "[]"},
		{"a 500", "HTTP 500: oops", "Err 'gh api " + wfList + ": HTTP 500: oops'"},
		{"a 404 named in the stderr line", "exit 1 after HTTP 404", "[]"},
	} {
		host := &seqHost{t: t, answers: []recorded{{args: []string{"api", wfList}, result: failed(1, c.stderr)}}}
		files, err := hostCalls{host}.workflows(t.Context(), "o/r", wfSHA)
		if got := shown(asPaths(files), err); got != c.want || len(host.calls) != 1 {
			t.Errorf("%s: workflows gave %s after %d calls; want %s after 1", c.name, got, len(host.calls), c.want)
		}
	}
	host := &seqHost{t: t, answers: []recorded{
		wfListed(`[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"}]`),
		{args: wfRaw(".github/workflows/ci.yml", "").args, result: failed(1, "HTTP 404: Not Found")},
	}}
	_, err := hostCalls{host}.workflows(t.Context(), "o/r", wfSHA)
	if want := "gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=" + wfSHA +
		": HTTP 404: Not Found"; !isErr(err) || err.Error() != want {
		t.Errorf("a raw read's 404 gave %v; want the Err %q, passed on as it is", err, want)
	}
}

// asPaths is each file's path, as a list Repr writes.
func asPaths(files []workflowFile) []any {
	out := []any{}
	for _, f := range files {
		out = append(out, f.path)
	}
	return out
}

// If workflows read a listing Python cannot read as one, or refused one Python reads, expected would
// wait on other workflows than Python, or end where Python goes on: this goes red. Python iterates an
// object's keys and a string's characters, so an empty one is no file. A path that is not a string is
// kept as json.loads gave it, as pr_expected and the memo read it.
func TestWorkflowsReadsTheListingAsPython(t *testing.T) {
	const unreadable = "unreadable .github/workflows listing at abc1234: "
	for _, c := range []struct {
		out  string
		want string // a Repr of the paths, or the Err's prefix
	}{
		{"not json", unreadable}, {"null", unreadable}, {"5", unreadable}, {"true", unreadable},
		{`{"a":1}`, unreadable}, {`"ab"`, unreadable}, {`[5]`, unreadable},
		{`[{"name":"x.yml"}]`, unreadable}, {`[{"type":"file"}]`, unreadable},
		{`[{"type":"file","name":5}]`, unreadable}, {`[{"type":"file","name":"a.yml"}]`, unreadable},
		{"{}", "[]"}, {`""`, "[]"}, {"[]", "[]"}, {`[{"type":"dir"}]`, "[]"},
		{`[{"type":"file","name":"a.md"}]`, "[]"}, {`[{"type":5,"name":5}]`, "[]"},
		{`[{"type":"file","name":"ci.yml","path":5}]`, "[5]"},
	} {
		host := &seqHost{t: t, answers: []recorded{wfListed(c.out), wfRaw("5", "x")}}
		files, err := hostCalls{host}.workflows(t.Context(), "o/r", wfSHA)
		got := shown(asPaths(files), err)
		if want := c.want; want == unreadable {
			if !isErr(err) || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("listing %s: workflows gave %s; want an Err starting %q", c.out, got, want)
			}
		} else if got != want {
			t.Errorf("listing %s: workflows gave %s; want %s", c.out, got, want)
		}
	}
	host := &seqHost{t: t, answers: []recorded{wfListed(strings.Repeat("[", maxDepth+1))}}
	if _, err := (hostCalls{host}).workflows(t.Context(), "o/r", wfSHA); err == nil || isErr(err) {
		t.Errorf("a listing past the decoder's depth gave %v; want an error that is not an Err, as Python's RecursionError", err)
	}
}

const (
	filesPRPath  = "repos/o/r/pulls/12/files?per_page=100"
	filesCmpPath = "repos/o/r/compare/main..." + wfSHA
)

// If prFiles gave a list it read short as an empty list, rather than None, expected would take the PR
// for one that changes no file, and a workflow's paths filter would match nothing: it would not be
// waited on. If it gave None for a PR of no file, or for one whose paths are all empty, a path filter
// would match everything. Either goes red.
func TestPRFilesShortIsNoneApartFromEmpty(t *testing.T) {
	for _, c := range []struct {
		name, out string
		changed   Int
		known     bool
	}{
		{"a short list", `[{"filename":"a"}]`, "2", false},
		{"a long list", `[{"filename":"a"},{"filename":"b"}]`, "1", false},
		{"no file", `[]`, "0", true},
		{"no path", `[{"filename":""}]`, "1", true},
	} {
		host := &seqHost{t: t, answers: []recorded{page(filesPRPath, c.out)}}
		items, known, err := hostCalls{host}.prFiles(t.Context(), filesCall{repo: "o/r", n: "12", changed: c.changed})
		if err != nil || known != c.known || len(items) != 0 {
			t.Errorf("%s: prFiles gave %q, known %v, %v; want no path, known %v", c.name, items, known, err, c.known)
		}
	}
}

// If the hold slept after the last read, or before a read that failed other than transiently, or for
// another length than <hold> seconds, a merge's read of its files would take longer than Python's, or
// read sooner: this goes red. So does a fourth read.
func TestPRFilesHoldSleepsBetweenReads(t *testing.T) {
	fail := func(stderr string) recorded {
		return recorded{args: []string{"api", filesCmpPath}, result: failed(1, stderr)}
	}
	listed := recorded{args: []string{"api", filesCmpPath}, result: answered(`{"files":[{"filename":"a"}]}`)}
	for _, c := range []struct {
		name    string
		answers []recorded
		want    string
		slept   []time.Duration
	}{
		{"three transient failures", []recorded{fail("HTTP 502: Bad"), fail("HTTP 503: Bad"), fail("HTTP 504: Bad"), listed},
			"Err 'gh api " + filesCmpPath + ": HTTP 504: Bad'", []time.Duration{2500 * time.Millisecond, 2500 * time.Millisecond}},
		{"one transient failure", []recorded{fail("HTTP 502: Bad"), listed}, "['a']", []time.Duration{2500 * time.Millisecond}},
		{"a 404", []recorded{fail("HTTP 404: Not Found"), listed}, "Err 'gh api " + filesCmpPath + ": HTTP 404: Not Found'", nil},
	} {
		var slept []time.Duration
		host := &seqHost{t: t, answers: c.answers}
		items, _, err := hostCalls{host}.prFiles(t.Context(), filesCall{repo: "o/r", n: "12", changed: "1", base: "main", sha: wfSHA,
			held: true, hold: 2.5, sleep: func(d time.Duration) { slept = append(slept, d) }})
		if got := shown(items, err); got != c.want || !slices.Equal(slept, c.slept) || len(host.calls) != len(c.slept)+1 {
			t.Errorf("%s: prFiles gave %s, slept %v after %d calls; want %s, %v after %d",
				c.name, got, slept, len(host.calls), c.want, c.slept, len(c.slept)+1)
		}
	}
}

// If the hold's limit counted 300 files as more than the compare lists, a PR of exactly 300 could
// never merge under protected_hold; if it let 301 through, a list GitHub cut short would read as
// whole. Either goes red.
func TestPRFilesHoldListsAtMostThreeHundred(t *testing.T) {
	entries := make([]string, compareFiles)
	for i := range entries {
		entries[i] = fmt.Sprintf(`{"filename":"f%d"}`, i)
	}
	answer := recorded{args: []string{"api", filesCmpPath}, result: answered(`{"files":[` + strings.Join(entries, ",") + `]}`)}
	host := &seqHost{t: t, answers: []recorded{answer}}
	c := filesCall{repo: "o/r", n: "12", changed: "300", base: "main", sha: wfSHA, held: true, sleep: func(time.Duration) {}}
	items, known, err := hostCalls{host}.prFiles(t.Context(), c)
	if err != nil || !known || len(items) != compareFiles || items[0] != "f0" || items[compareFiles-1] != "f299" {
		t.Errorf("300 files: prFiles gave %d paths, known %v, %v; want f0 to f299", len(items), known, err)
	}
	c.changed = "301"
	_, _, err = hostCalls{host}.prFiles(t.Context(), c)
	if want := "the compare of main with abc1234 lists at most 300 files, and the PR changes 301, so it cannot list them all"; !isErr(err) || err.Error() != want || len(host.calls) != 1 {
		t.Errorf("301 files: prFiles gave %v after %d calls; want the Err %q and no read", err, len(host.calls), want)
	}
}

// If pyQuote left a byte as it is that Python quotes (a / above all, which would read another
// compare), quoted one Python leaves, or wrote its hex in small letters, the compare would name
// another base than Python's: this goes red. So does a base that is not UTF-8 read as anything but an
// error that is not an Err, as Python's UnicodeEncodeError is not one.
func TestPyQuoteQuotesAsPython(t *testing.T) {
	var in strings.Builder
	for c := range 128 {
		in.WriteByte(byte(c))
	}
	in.WriteString("é€😀")
	want := "%00%01%02%03%04%05%06%07%08%09%0A%0B%0C%0D%0E%0F%10%11%12%13%14%15%16%17%18%19%1A%1B%1C%1D%1E%1F" +
		"%20%21%22%23%24%25%26%27%28%29%2A%2B%2C-.%2F0123456789%3A%3B%3C%3D%3E%3F%40ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
		"%5B%5C%5D%5E_%60abcdefghijklmnopqrstuvwxyz%7B%7C%7D~%7F%C3%A9%E2%82%AC%F0%9F%98%80"
	if got, err := pyQuote(in.String()); err != nil || got != want {
		t.Errorf("pyQuote gave %q, %v\nwant %q", got, err, want)
	}
	var notErr *Err
	if _, err := pyQuote("main\xff"); err == nil || errors.As(err, &notErr) {
		t.Errorf("a base that is not UTF-8 gave %v; want an error that is not an Err", err)
	}
}
