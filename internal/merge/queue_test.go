package merge

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of the queue, pushed and urlQuote tests are python3 3.14's: the Python ci_gate's own queue and
// pushed arms on the same gh answers, with gh answering from a table (the last answer again once all
// are used) and time.sleep recording its length, and urllib.parse.quote(s, safe="") on each s, read
// from argv (the PR shows the harness and its output).

// modeRun is what one run printed, the gh calls it made and the sleeps it took.
type modeRun struct {
	printed
	calls  [][]string
	sleeps []time.Duration
}

// runModeOn runs args through CIGate on a seqHost with answers, and a sleep that only records.
func runModeOn(t *testing.T, answers []recorded, args ...string) modeRun {
	t.Helper()
	host := &seqHost{t: t, answers: answers}
	var stdout, stderr bytes.Buffer
	var sleeps []time.Duration
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Sleep: func(d time.Duration) { sleeps = append(sleeps, d) }}
	code := CIGate(d, args)
	return modeRun{printed{code, stdout.String(), stderr.String()}, host.calls, sleeps}
}

// noStart is a gh that cannot start, which Python raises as an OSError neither mode catches.
var noStart = iface.GhResult{Exit: -1, NoStart: errors.New(`exec: "gh": executable file not found in $PATH`)}

// queueArgs is has_queue's read of base on o/r.
func queueArgs(base string) []string {
	return []string{"api", "graphql", "-f", "o=o", "-f", "r=r", "-f", "b=" + base, "-f", "query=" + mergeQueueQuery}
}

// queueRepo is graphql's answer whose repository is repo.
func queueRepo(repo string) recorded {
	return recorded{args: queueArgs("main"), result: answered(`{"data": {"repository": ` + repo + `}}`)}
}

// queueFailed is a read of main whose gh exits 1.
var queueFailed = recorded{args: queueArgs("main"), result: failed(1, "HTTP 502: Bad Gateway (https://api.github.com/graphql)")}

// If queue read null as a queue or a value that is not null as none, retried a read any other number
// of times, slept after its last read or by another length, retried a gh that cannot start, or did
// not retry an answer with no mergeQueue, or quoted the base, this goes red.
func TestQueueAsPython(t *testing.T) {
	gaveUp := "error gh api " + strings.Join(queueArgs("main")[1:], " ") + ": HTTP 502: Bad Gateway (https://api.github.com/graphql)\n"
	five := []time.Duration{5 * time.Second, 5 * time.Second}
	for _, c := range []struct {
		name, base, wait string
		answers          []recorded
		want             printed
		reads            int
		sleeps           []time.Duration
	}{
		{"a queue", "main", "5", []recorded{queueRepo(`{"mergeQueue": {"id": "MQ_1"}}`)}, printed{0, "yes\n", ""}, 1, nil},
		{"null", "main", "5", []recorded{queueRepo(`{"mergeQueue": null}`)}, printed{0, "no\n", ""}, 1, nil},
		{"false is not None", "main", "5", []recorded{queueRepo(`{"mergeQueue": false}`)}, printed{0, "yes\n", ""}, 1, nil},
		{"an empty object", "main", "5", []recorded{queueRepo(`{"mergeQueue": {}}`)}, printed{0, "yes\n", ""}, 1, nil},
		{"zero", "main", "5", []recorded{queueRepo(`{"mergeQueue": 0}`)}, printed{0, "yes\n", ""}, 1, nil},
		{"two failed reads, then a queue", "main", "5", []recorded{queueFailed, queueFailed, queueRepo(`{"mergeQueue": {"id": "MQ_1"}}`)},
			printed{0, "yes\n", ""}, 3, five},
		{"three failed reads", "main", "5", []recorded{queueFailed}, printed{ciError, gaveUp, ""}, 3, five},
		{"no mergeQueue, three times", "main", "2.5", []recorded{queueRepo(`{}`)}, printed{ciError, "error 'mergeQueue'\n", ""}, 3,
			[]time.Duration{2500 * time.Millisecond, 2500 * time.Millisecond}},
		{"no mergeQueue, then null", "main", "2.5", []recorded{queueRepo(`{}`), queueRepo(`{"mergeQueue": null}`)}, printed{0, "no\n", ""}, 2,
			[]time.Duration{2500 * time.Millisecond}},
		{"a repository that is null", "main", "1", []recorded{queueRepo(`null`)},
			printed{ciError, "error unreadable GraphQL answer: no repository\n", ""}, 3, []time.Duration{time.Second, time.Second}},
		{"a negative wait the first read never reaches", "main", "-1", []recorded{queueRepo(`{"mergeQueue": null}`)}, printed{0, "no\n", ""}, 1, nil},
		{"a negative wait after a failed read", "main", "-1", []recorded{queueFailed}, printed{ciError, "error sleep length must be non-negative\n", ""}, 1, nil},
		{"a NaN wait after a failed read", "main", "nan", []recorded{queueFailed}, printed{ciError, "error Invalid value NaN (not a number)\n", ""}, 1, nil},
		{"a base with a / goes to GitHub as it is", "release/1.0", "0", []recorded{{args: queueArgs("release/1.0"),
			result: answered(`{"data": {"repository": {"mergeQueue": null}}}`)}}, printed{0, "no\n", ""}, 1, nil},
	} {
		got := runModeOn(t, c.answers, "queue", "o/r", c.base, c.wait)
		if got.printed != c.want || len(got.calls) != c.reads || !slices.Equal(got.sleeps, c.sleeps) {
			t.Errorf("%s: printed %+v after %d reads, slept %v\nwant %+v after %d, slept %v", c.name, got.printed, len(got.calls), got.sleeps,
				c.want, c.reads, c.sleeps)
		}
	}
}

// Python names gh's OSError in its own words, which the Go cannot match: the Go names the call. If a
// gh that cannot start were read again, or ended the run as anything but an error, this goes red.
func TestQueueAndPushedEndOnAGhThatCannotStart(t *testing.T) {
	for _, c := range []struct {
		args    []string
		answers []recorded
		reads   int
	}{
		{[]string{"queue", "o/r", "main", "5"}, []recorded{{args: queueArgs("main"), result: noStart}}, 1},
		{[]string{"pushed", "o/r", "main", qOid, "5"}, []recorded{{args: branchArgs, result: noStart}}, 1},
		{[]string{"pushed", "o/r", "main", qOid, "5"}, []recorded{branchAt(`"` + qOther + `"`), {args: compareArgs(qOther), result: noStart}}, 2},
	} {
		got := runModeOn(t, c.answers, c.args...)
		want := "error gh " + strings.Join(got.calls[len(got.calls)-1], " ") + `: exec: "gh": executable file not found in $PATH` + "\n"
		if got.printed != (printed{ciError, want, ""}) || len(got.calls) != c.reads || len(got.sleeps) != 0 {
			t.Errorf("%q: printed %+v after %d reads, slept %v\nwant exit 3, %q after %d, no sleep", c.args, got.printed, len(got.calls),
				got.sleeps, want, c.reads)
		}
	}
}

// The commits the pushed tests name: the one a batch was pushed at, and another head.
const (
	qOid   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	qOther = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// branchArgs is pushed's read of main on o/r.
var branchArgs = []string{"api", "repos/o/r/branches/main"}

// compareArgs is pushed's compare of qOid with head, as %s prints it.
func compareArgs(head string) []string {
	return []string{"api", "repos/o/r/compare/" + qOid + "..." + head}
}

// branchAt is the branch read whose commit's sha is the JSON sha.
func branchAt(sha string) recorded {
	return recorded{args: branchArgs, result: answered(`{"name": "main", "commit": {"sha": ` + sha + `}}`)}
}

// compared is the compare of qOid with qOther, answering status.
func compared(status string) recorded {
	return recorded{args: compareArgs(qOther), result: answered(`{"status": "` + status + `", "ahead_by": 1}`)}
}

// If pushed took a status but ahead or identical as holding the commit, compared when the head is the
// commit, gave up before its third read or slept after it, ended on a read Python's try catches, or put
// a head that is not a string in the path or the line other than %s prints it, this goes red.
func TestPushedAsPython(t *testing.T) {
	branch := strings.Join(branchArgs, " ")
	compare := strings.Join(compareArgs(qOther), " ")
	twice := strings.Repeat(branch+"\n", 2)
	thrice := strings.Repeat(branch+"\n", 3)
	both := strings.Repeat(branch+"\n"+compare+"\n", 3)
	five := []time.Duration{5 * time.Second, 5 * time.Second}
	zero := []time.Duration{0, 0}
	notFound := failed(1, "HTTP 404: Not Found (https://api.github.com/repos/o/r/branches/main)")
	branchSays := func(out string) []recorded { return []recorded{{args: branchArgs, result: answered(out)}} }
	compareSays := func(out string) []recorded {
		return []recorded{branchAt(`"` + qOther + `"`), {args: compareArgs(qOther), result: answered(out)}}
	}
	for _, c := range []struct {
		name, wait string
		answers    []recorded
		want       printed
		calls      string
		sleeps     []time.Duration
	}{
		{"the head is the commit", "5", []recorded{branchAt(`"` + qOid + `"`)}, printed{0, qOid + "\n", ""}, branch + "\n", nil},
		{"ahead", "5", []recorded{branchAt(`"` + qOther + `"`), compared("ahead")}, printed{0, qOther + "\n", ""}, branch + "\n" + compare + "\n", nil},
		{"identical", "5", []recorded{branchAt(`"` + qOther + `"`), compared("identical")}, printed{0, qOther + "\n", ""},
			branch + "\n" + compare + "\n", nil},
		{"behind, three times", "5", []recorded{branchAt(`"` + qOther + `"`), compared("behind")}, printed{0, qOid + "\n", ""}, both, five},
		{"diverged, then ahead", "5", []recorded{branchAt(`"` + qOther + `"`), compared("diverged"), compared("ahead")},
			printed{0, qOther + "\n", ""}, strings.Repeat(branch+"\n"+compare+"\n", 2), five[:1]},
		{"a failed read, then the commit", "5", []recorded{{args: branchArgs, result: notFound}, branchAt(`"` + qOid + `"`)},
			printed{0, qOid + "\n", ""}, twice, five[:1]},
		{"three failed reads", "5", []recorded{{args: branchArgs, result: notFound}}, printed{0, qOid + "\n", ""}, thrice, five},
		{"three failed compares", "5", []recorded{branchAt(`"` + qOther + `"`), {args: compareArgs(qOther), result: notFound}},
			printed{0, qOid + "\n", ""}, both, five},
		{"not JSON", "0", branchSays("<html>"), printed{0, qOid + "\n", ""}, thrice, zero},
		{"not UTF-8", "0", branchSays("{\"commit\": {\"sha\": \"\xff\"}}"), printed{0, qOid + "\n", ""}, thrice, zero},
		{"a list", "0", branchSays(`[1]`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"a string", "0", branchSays(`"x"`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"no commit", "0", branchSays(`{}`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"a commit that is a string", "0", branchSays(`{"commit": "x"}`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"a commit that is null", "0", branchSays(`{"commit": null}`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"no sha", "0", branchSays(`{"commit": {}}`), printed{0, qOid + "\n", ""}, thrice, zero},
		{"a compare with no status", "0", compareSays(`{}`), printed{0, qOid + "\n", ""}, both, zero},
		{"a compare that is a list", "0", compareSays(`[]`), printed{0, qOid + "\n", ""}, both, zero},
		{"a status that is not a string", "0", compareSays(`{"status": ["ahead"]}`), printed{0, qOid + "\n", ""}, both, zero},
		{"a head that is a number", "0", []recorded{branchAt(`5`), {args: compareArgs("5"), result: answered(`{"status": "ahead"}`)}},
			printed{0, "5\n", ""}, branch + "\napi repos/o/r/compare/" + qOid + "...5\n", nil},
		{"a head that is null", "0", []recorded{branchAt(`null`), {args: compareArgs("None"), result: answered(`{"status": "ahead"}`)}},
			printed{0, "None\n", ""}, branch + "\napi repos/o/r/compare/" + qOid + "...None\n", nil},
		{"a head that is an object", "0", []recorded{branchAt(`{"x": [1, true]}`),
			{args: compareArgs("{'x': [1, True]}"), result: answered(`{"status": "ahead"}`)}},
			printed{0, "{'x': [1, True]}\n", ""}, branch + "\napi repos/o/r/compare/" + qOid + "...{'x': [1, True]}\n", nil},
		{"a head past the largest float", "0", []recorded{branchAt(`1e400`), {args: compareArgs("inf"), result: answered(`{"status": "identical"}`)}},
			printed{0, "inf\n", ""}, branch + "\napi repos/o/r/compare/" + qOid + "...inf\n", nil},
		{"a negative wait the first read never reaches", "-1", []recorded{branchAt(`"` + qOid + `"`)}, printed{0, qOid + "\n", ""}, branch + "\n", nil},
		{"a negative wait after a read that does not hold it", "-1", []recorded{branchAt(`"` + qOther + `"`), compared("behind")},
			printed{ciError, "error sleep length must be non-negative\n", ""}, branch + "\n" + compare + "\n", nil},
	} {
		got := runModeOn(t, c.answers, "pushed", "o/r", "main", qOid, c.wait)
		var calls strings.Builder
		for _, call := range got.calls {
			calls.WriteString(strings.Join(call, " ") + "\n")
		}
		if got.printed != c.want || calls.String() != c.calls || !slices.Equal(got.sleeps, c.sleeps) {
			t.Errorf("%s: printed %+v, slept %v, after the calls\n%s\nwant %+v, slept %v, after\n%s", c.name, got.printed, got.sleeps, calls.String(),
				c.want, c.sleeps, c.calls)
		}
	}
}

// pushed reads the base's branch at its quoted name, and its repo as it is. If it quoted the base
// other than quote(safe="") does, or split the repo as queue does, this goes red.
func TestPushedQuotesTheBaseAlone(t *testing.T) {
	for _, c := range []struct{ repo, base, path string }{
		{"o/r", "release/1.0+x y~", "repos/o/r/branches/release%2F1.0%2Bx%20y~"},
		{"o", "main", "repos/o/branches/main"},
	} {
		got := runModeOn(t, []recorded{{args: []string{"api", c.path}, result: answered(`{"commit": {"sha": "` + qOid + `"}}`)}},
			"pushed", c.repo, c.base, qOid, "0")
		if got.printed != (printed{0, qOid + "\n", ""}) || len(got.calls) != 1 {
			t.Errorf("%s %s: printed %+v after the calls %q; want %s after one read of %s", c.repo, c.base, got.printed, got.calls, qOid, c.path)
		}
	}
}

// What Python fails on before any gh call: a missing argument, a wait float() refuses, a repo queue
// cannot split, and a base quote cannot encode. Python reads the arguments in order, so a wait it
// refuses comes before the repo's split. If any of these ran a read, or failed with another text,
// this goes red.
func TestQueueAndPushedRefuseTheirArgumentsBeforeAnyCall(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"queue", "o/r"}, "list index out of range"},
		{[]string{"queue", "o/r", "main"}, "list index out of range"},
		{[]string{"queue", "o/r", "main", "soon"}, "could not convert string to float: 'soon'"},
		{[]string{"queue", "o", "main", "1"}, "not enough values to unpack (expected 2, got 1)"},
		{[]string{"queue", "o", "main", "x"}, "could not convert string to float: 'x'"},
		{[]string{"pushed", "o/r"}, "list index out of range"},
		{[]string{"pushed", "o/r", "main"}, "list index out of range"},
		{[]string{"pushed", "o/r", "main", qOid}, "list index out of range"},
		{[]string{"pushed", "o/r", "main", qOid, "1x"}, "could not convert string to float: '1x'"},
		{[]string{"pushed", "o/r", "x\xff", qOid, "0"}, `'utf-8' codec can't encode character '\udcff' in position 1: surrogates not allowed`},
	} {
		got := runModeOn(t, nil, c.args...)
		if got.printed != (printed{ciError, "error " + c.want + "\n", ""}) || len(got.calls) != 0 {
			t.Errorf("%q: printed %+v, ran %q; want exit 3, error %s, no call", c.args, got.printed, got.calls, c.want)
		}
	}
}

// If urlQuote left a byte quote escapes (a / or a +), escaped one it keeps (~), wrote hex in small
// letters, quoted other than UTF-8's bytes, or named a byte that is not UTF-8 other than Python's
// strict encoding of its lone surrogate does, this goes red.
func TestURLQuoteAsPython(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"main", "main"},
		{"release/1.0+x", "release%2F1.0%2Bx"},
		{"a b~c_d-e.f", "a%20b~c_d-e.f"},
		{"", ""},
		{"café", "caf%C3%A9"},
		{"%2F", "%252F"},
		{"\U0001F600!", "%F0%9F%98%80%21"},
		{"�", "%EF%BF%BD"},
		{"x\xff", `error 'utf-8' codec can't encode character '\udcff' in position 1: surrogates not allowed`},
		{"é\xff", `error 'utf-8' codec can't encode character '\udcff' in position 1: surrogates not allowed`},
		{"ab\xff\xfecd\x80", "error 'utf-8' codec can't encode characters in position 2-3: surrogates not allowed"},
		{"\xed\xa0\x80", "error 'utf-8' codec can't encode characters in position 0-2: surrogates not allowed"},
		{"\xe2\x82(", "error 'utf-8' codec can't encode characters in position 0-1: surrogates not allowed"},
	} {
		got, err := urlQuote(c.in)
		if err != nil {
			got = "error " + err.Error()
		}
		if got != c.want {
			t.Errorf("urlQuote(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
