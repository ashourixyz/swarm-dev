package merge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of the stop, dequeued, removals, groupCommit, when and pyInt tests are python3 3.14's:
// the Python ci_gate's functions on the same values and gh answers, with gh replaced by one that answers from a
// table (the PR shows the harness and its output). The other tests check the Go's own texts and
// conversions, as each says.

// spanHost is a scriptHost that also records, for each call, whether the ignore span was open, and
// runs onCall before it answers. A call whose context has ended is cut short, as the gh adapter's is.
type spanHost struct {
	scriptHost
	inSpan *bool
	spans  []bool
	onCall func(n int)
}

func (h *spanHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.spans = append(h.spans, *h.inSpan)
	h.onCall(len(h.spans))
	if ctx.Err() != nil {
		h.calls = append(h.calls, args)
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return h.scriptHost.Run(ctx, args...)
}

const (
	stopRead = `{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "OPEN", "isInMergeQueue": true,` +
		` "autoMergeRequest": {"enabledAt": "2026-12-05T10:00:00Z"}}}}}`
	autoOff = "query=mutation($id: ID!) { disablePullRequestAutoMerge(input: {pullRequestId: $id}) { clientMutationId } }"
	dequeue = "query=mutation($id: ID!) { dequeuePullRequest(input: {id: $id}) { clientMutationId } }"
)

// mutation is the answer to the stop step's gh call on PR_1.
func mutation(query string, result iface.GhResult) recorded {
	return recorded{args: []string{"api", "graphql", "-f", "id=PR_1", "-f", query}, result: result}
}

// readArgs is stop_pr's read of PR n on o/r.
func readArgs(n string) []string {
	return []string{"api", "graphql", "-f", "o=o", "-f", "r=r", "-F", "n=" + n, "-f", "query=" + queueQuery}
}

// If the stop mode ran any gh call outside the ignore span, a TERM could end it with auto-merge still
// on; if it ran its calls under a context a signal cancels, the TERM that lands as its first mutation
// starts would cut that mutation short. Either goes red. So does a registry without stop, which runs
// main or nothing in its place.
func TestStopModeRunsInsideTheIgnoreSpanAndFinishes(t *testing.T) {
	inSpan, spans := false, 0
	var made []context.CancelCauseFunc
	host := &spanHost{scriptHost: scriptHost{t: t, answers: []recorded{
		{args: readArgs("12"), result: answered(stopRead)},
		mutation(autoOff, answered("{}")),
		mutation(dequeue, answered("{}")),
	}}, inSpan: &inSpan}
	host.onCall = func(n int) {
		if n == 2 { // a TERM lands as the first mutation starts
			for _, cancel := range made {
				cancel(errors.New("SIGTERM"))
			}
		}
	}
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr,
		IgnoreStops: func(f func()) { spans, inSpan = spans+1, true; f() },
		StopContext: func(parent context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancelCause(parent)
			made = append(made, cancel)
			return ctx, func() { cancel(nil) }
		}}
	code := CIGate(d, []string{"stop", "o/r", "12"})
	if got := (printed{code, stdout.String(), stderr.String()}); got != (printed{0, "auto-merge is off and it is out of the merge queue\n", ""}) {
		t.Errorf("stop o/r 12 printed %+v; want both steps done and exit 0", got)
	}
	if spans != 1 || !slices.Equal(host.spans, []bool{true, true, true}) {
		t.Errorf("the ignore span opened %d times and the calls ran in it %v; want once, and all three in it", spans, host.spans)
	}
}

// The Go's own texts for what Python fails on before any gh call. If a missing PR number ran a read, or
// a repo that is not <owner>/<name> did, this goes red.
func TestStopModeRefusesItsArgumentsBeforeAnyCall(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"stop", "o/r"}, "error list index out of range\n"},
		{[]string{"stop", "o", "12"}, "error not enough values to unpack (expected 2, got 1)\n"},
		{[]string{"stop", "o/r/x", "12"}, "error too many values to unpack (expected 2, got 3)\n"},
		{[]string{"stop", "o/r", "1__2"}, "error invalid literal for int() with base 10: '1__2'\n"},
	} {
		host := &scriptHost{t: t}
		var stdout bytes.Buffer
		code := CIGate(Deps{Host: host, Stdout: &stdout, IgnoreStops: func(f func()) { f() }}, c.args)
		if code != ciError || stdout.String() != c.want || len(host.calls) != 0 {
			t.Errorf("%q: exit %d, printed %q, ran %q; want exit 3, %q, no call", c.args, code, stdout.String(), host.calls, c.want)
		}
	}
}

// loads is s read as json.loads reads it.
func loads(t *testing.T, s string) any {
	t.Helper()
	v, err := Loads(s)
	if err != nil {
		t.Fatalf("Loads(%q): %v", s, err)
	}
	return v
}

// If stop ran a step the read does not show without every, skipped one it shows, joined or ended its
// line other than Python's way, read an Err as anything but a step left by hand, or went on past a
// failure Python does not catch, this goes red.
func TestStopSaysWhatItDid(t *testing.T) {
	cut := ": take it out of the merge queue and turn auto-merge off by hand"
	autoErr := "gh api graphql -f id=PR_1 -f " + autoOff + ": GraphQL: no auto-merge (disablePullRequestAutoMerge)"
	for _, c := range []struct {
		name, pr string
		every    bool
		answers  []recorded
		want     string // the line, or "not an Err" for an error that is not one
		calls    int
	}{
		{"auto-merge alone", `{"id": "PR_1", "autoMergeRequest": {"enabledAt": "x"}, "isInMergeQueue": false}`, false,
			[]recorded{mutation(autoOff, answered("{}"))}, "auto-merge is off", 1},
		{"queued alone", `{"id": "PR_1", "autoMergeRequest": null, "isInMergeQueue": true}`, false,
			[]recorded{mutation(dequeue, answered("{}"))}, "it is out of the merge queue", 1},
		{"neither", `{"id": "PR_1", "autoMergeRequest": null, "isInMergeQueue": false}`, false, nil,
			"it was neither queued nor waiting for auto-merge", 0},
		{"neither, with every", `{"id": "PR_1"}`, true,
			[]recorded{mutation(autoOff, answered("{}")), mutation(dequeue, answered("{}"))}, "auto-merge is off and it is out of the merge queue", 2},
		{"one step fails", `{"id": "PR_1"}`, true,
			[]recorded{mutation(autoOff, failed(1, "GraphQL: no auto-merge (disablePullRequestAutoMerge)\n")), mutation(dequeue, answered("{}"))},
			"it is out of the merge queue; disablePullRequestAutoMerge failed (" + autoErr + ")" + cut, 2},
		{"no read", `null`, true, nil, "its state is unknown" + cut, 0},
		{"an empty read", `{}`, true, nil, "its state is unknown" + cut, 0},
		{"no id", `{"id": "", "isInMergeQueue": true}`, false, nil, "its state is unknown" + cut, 0},
		{"an id not a string, nothing to do", `{"id": 5}`, false, nil, "it was neither queued nor waiting for auto-merge", 0},
		{"an id not a string, queued", `{"id": 5, "isInMergeQueue": true}`, false, nil, "not an Err", 0},
		{"a read that is a list", `[1]`, true, nil, "not an Err", 0},
		{"a step's answer not UTF-8", `{"id": "PR_1"}`, true, []recorded{mutation(autoOff, answered("\xff"))}, "not an Err", 1},
	} {
		host := &scriptHost{t: t, answers: c.answers}
		got, err := hostCalls{host}.stop(context.Background(), loads(t, c.pr), c.every)
		if c.want == "not an Err" {
			if err == nil || isErr(err) {
				t.Errorf("%s: stop = %q, %v; want an error that is not an Err", c.name, got, err)
			}
		} else if got != c.want || err != nil {
			t.Errorf("%s: stop = %q, %v; want %q", c.name, got, err, c.want)
		}
		if len(host.calls) != c.calls {
			t.Errorf("%s: stop ran %q; want %d calls", c.name, host.calls, c.calls)
		}
	}
}

const (
	since    = 1796466030.0 // 2026-12-05T10:20:30Z
	before   = "2026-12-05T10:20:20Z"
	sinceAt  = "2026-12-05T10:20:30Z"
	after    = "2026-12-05T10:20:35Z"
	qHead    = "abc1234def5678"
	runsList = "repos/o/r/actions/runs?event=merge_group&per_page=100"
	redRun   = `{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "https://github.com/o/r/actions/runs/1/job/2"}`
	waitRun  = `{"name": "lint", "status": "in_progress", "conclusion": null}`
	okRun    = `{"name": "vet", "status": "completed", "conclusion": "success"}`
	removed  = `{"timelineItems": {"nodes": [{"reason": "OLDER_RUN", "createdAt": "` + before + `"},` +
		` {"reason": "FAILED_CHECKS", "createdAt": "` + sinceAt + `"}, {"reason": "MERGE_CONFLICT", "createdAt": "` + after + `"}]}}`
)

// commitReads are the answers to checks' two reads of sha with these runs and statuses, each a JSON
// object, on one page with its total_count.
func commitReads(sha string, runs, sts []string) []recorded {
	commit := "repos/o/r/commits/" + sha
	return []recorded{
		page(commit+"/check-runs?per_page=100", fmt.Sprintf(`{"total_count": %d, "check_runs": [%s]}`, len(runs), strings.Join(runs, ", "))),
		page(commit+"/status?per_page=100", fmt.Sprintf(`{"total_count": %d, "statuses": [%s]}`, len(sts), strings.Join(sts, ", "))),
	}
}

// gqlRead is s as graphql gives a read to stop and dequeued: through encoding/json, then gqlValue.
func gqlRead(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("json.Unmarshal(%q): %v", s, err)
	}
	return gqlValue(v)
}

// If dequeued named a removal other than the last since the enqueue, read the checks on another
// commit than Python's (the group queued saw, else the one its runs name, else the head), dropped the
// waiting checks, read the runs when it has a group, or sliced a commit Python never slices, this
// goes red.
func TestDequeuedSaysWhy(t *testing.T) {
	pre := "gh-readonly-queue/main/pr-12-" + qHead
	cases := []struct {
		name, pr string
		group    any
		answers  []recorded
		want     string // the line, or "not an Err" for an error that is not one
		calls    []string
	}{
		{"a removal's reason and the group's red checks", removed, "group0123456789",
			commitReads("group0123456789", []string{redRun, waitRun, okRun}, []string{`{"context": "deploy", "state": "pending"}`}),
			"dequeued (MERGE_CONFLICT): test (failure) https://github.com/o/r/actions/runs/1/job/2; lint (in_progress); deploy (pending)",
			[]string{"repos/o/r/commits/group0123456789/check-runs?per_page=100", "repos/o/r/commits/group0123456789/status?per_page=100"}},
		{"no removal, the group its runs name", `{}`, nil,
			append([]recorded{{args: []string{"api", runsList}, result: answered(`{"workflow_runs": [{"head_branch": "` + pre + `-9", "created_at": "` + after + `", "head_sha": "found0123456789"}]}`)}},
				commitReads("found0123456789", []string{redRun}, nil)...),
			"dequeued (no reason given): test (failure) https://github.com/o/r/actions/runs/1/job/2",
			[]string{runsList, "repos/o/r/commits/found0123456789/check-runs?per_page=100", "repos/o/r/commits/found0123456789/status?per_page=100"}},
		{"no group, a removal with no reason, nothing red on the head", `{"timelineItems": {"nodes": [{"reason": "", "createdAt": "` + after + `"}]}}`, nil,
			append([]recorded{{args: []string{"api", runsList}, result: answered(`{"workflow_runs": []}`)}}, commitReads(qHead, []string{okRun}, nil)...),
			"dequeued (no reason given): no red check on the head abc1234",
			[]string{runsList, "repos/o/r/commits/" + qHead + "/check-runs?per_page=100", "repos/o/r/commits/" + qHead + "/status?per_page=100"}},
		{"the head's checks unreadable", removed, nil,
			[]recorded{{args: []string{"api", runsList}, result: failed(1, "HTTP 502")},
				{args: []string{"api", "--paginate", "repos/o/r/commits/" + qHead + "/check-runs?per_page=100"}, result: failed(1, "HTTP 502")}},
			"dequeued (MERGE_CONFLICT): cannot read the checks on the head abc1234: gh api --paginate repos/o/r/commits/" + qHead + "/check-runs?per_page=100: HTTP 502",
			[]string{runsList, "repos/o/r/commits/" + qHead + "/check-runs?per_page=100"}},
		{"a group that is a list", `{}`, []any{"g1", "g2"}, commitReads("['g1', 'g2']", []string{okRun}, nil),
			"dequeued (no reason given): no red check on the merge group's commit ['g1', 'g2']",
			[]string{"repos/o/r/commits/['g1', 'g2']/check-runs?per_page=100", "repos/o/r/commits/['g1', 'g2']/status?per_page=100"}},
		{"a group that is a number, all green", `{}`, Int("5"), commitReads("5", []string{okRun}, nil), "not an Err",
			[]string{"repos/o/r/commits/5/check-runs?per_page=100", "repos/o/r/commits/5/status?per_page=100"}},
		{"a group that is a number, red", `{}`, Int("5"), commitReads("5", []string{redRun}, nil),
			"dequeued (no reason given): test (failure) https://github.com/o/r/actions/runs/1/job/2",
			[]string{"repos/o/r/commits/5/check-runs?per_page=100", "repos/o/r/commits/5/status?per_page=100"}},
	}
	for _, c := range cases {
		host := &scriptHost{t: t, answers: c.answers}
		got, err := hostCalls{host}.dequeued(context.Background(), dequeueCall{repo: "o/r", base: "main", n: "12", head: qHead,
			group: c.group, pr: gqlRead(t, c.pr), since: since})
		if c.want == "not an Err" {
			if err == nil || isErr(err) {
				t.Errorf("%s: dequeued = %q, %v; want an error that is not an Err", c.name, got, err)
			}
		} else if got != c.want || err != nil {
			t.Errorf("%s: dequeued = %q, %v\nwant %q", c.name, got, err, c.want)
		}
		var paths []string
		for _, call := range host.calls {
			paths = append(paths, call[len(call)-1])
		}
		if !slices.Equal(paths, c.calls) {
			t.Errorf("%s: dequeued read %q; want %q", c.name, paths, c.calls)
		}
	}
}

// If removals kept a removal from before the enqueue, dropped one dated at it, kept one with no
// readable date or a null node, or let a read Python's .get or iteration fails on pass, this goes red.
func TestRemovalsSinceTheEnqueue(t *testing.T) {
	node := func(reason, at string) string { return `{"reason": "` + reason + `", "createdAt": "` + at + `"}` }
	for _, c := range []struct{ name, pr, want string }{
		{"mixed nodes", `{"timelineItems": {"nodes": [null, ` + node("OLD", before) + `, ` + node("AT", sinceAt) + `, ` +
			node("BAD", "x") + `, ` + node("NEW", after) + `, {}]}}`, "AT NEW"},
		{"no timelineItems", `{}`, ""},
		{"timelineItems null", `{"timelineItems": null}`, ""},
		{"nodes an object with only an empty key", `{"timelineItems": {"nodes": {"": 1}}}`, ""},
		{"nodes an object", `{"timelineItems": {"nodes": {"a": 1}}}`, "not an Err"},
		{"nodes a string", `{"timelineItems": {"nodes": "ab"}}`, "not an Err"},
		{"nodes a number", `{"timelineItems": {"nodes": 5}}`, "not an Err"},
		{"a node a string", `{"timelineItems": {"nodes": ["x"]}}`, "not an Err"},
		{"timelineItems a list", `{"timelineItems": [1]}`, "not an Err"},
	} {
		gone, err := removals(gqlRead(t, c.pr), since)
		var reasons []string
		for _, e := range gone {
			reasons = append(reasons, Str(pyGet(e, "reason")))
		}
		got := strings.Join(reasons, " ")
		if err != nil {
			got = "not an Err"
			if isErr(err) {
				got = "an Err: " + err.Error()
			}
		}
		if got != c.want {
			t.Errorf("%s: removals gave %q; want %q", c.name, got, c.want)
		}
	}
}

// If groupCommit took a run of another PR, one from before the enqueue, or read an unreadable answer
// as anything but none, or let runs Python fails on outside its try pass as none, this goes red.
func TestGroupCommitFindsThisEnqueuesGroup(t *testing.T) {
	pre := "gh-readonly-queue/main/pr-12-" + qHead
	for _, c := range []struct {
		name   string
		answer iface.GhResult
		want   string // the head_sha's repr, or "not an Err"
	}{
		{"the first matching run since the enqueue", answered(`{"workflow_runs": [` +
			`{"head_branch": "` + pre + `-1", "created_at": "` + before + `", "head_sha": "old0000"},` +
			`{"head_branch": "gh-readonly-queue/main/pr-13-` + qHead + `-1", "created_at": "` + after + `", "head_sha": "other00"},` +
			`{"head_branch": null, "created_at": "` + after + `", "head_sha": "none000"},` +
			`{"head_branch": "` + pre + `-2", "created_at": "` + sinceAt + `", "head_sha": "group01"}, 5]}`), "'group01'"},
		{"no match", answered(`{"workflow_runs": [{"head_branch": "` + pre + `", "created_at": "` + before + `", "head_sha": "x"}]}`), "None"},
		{"not JSON", answered("<html>"), "None"},
		{"not an object", answered("[1]"), "None"},
		{"workflow_runs null", answered(`{"workflow_runs": null}`), "None"},
		{"a failed read", failed(1, "HTTP 502"), "None"},
		{"a read not UTF-8", answered("\xff"), "None"},
		{"workflow_runs an object", answered(`{"workflow_runs": {"a": 1}}`), "not an Err"},
		{"workflow_runs a number", answered(`{"workflow_runs": 5}`), "not an Err"},
		{"a run a number", answered(`{"workflow_runs": [5]}`), "not an Err"},
		{"a head_branch a number", answered(`{"workflow_runs": [{"head_branch": 5}]}`), "not an Err"},
	} {
		host := &scriptHost{t: t, answers: []recorded{{args: []string{"api", runsList}, result: c.answer}}}
		sha, err := hostCalls{host}.groupCommit(context.Background(), dequeueCall{repo: "o/r", base: "main", n: "12", head: qHead, since: since})
		got := Repr(sha)
		if err != nil {
			got = "not an Err"
			if isErr(err) {
				got = "an Err: " + err.Error()
			}
		}
		if got != c.want || len(host.calls) != 1 {
			t.Errorf("%s: groupCommit = %s after %d calls; want %s after one", c.name, got, len(host.calls), c.want)
		}
	}
}

// If when read a timestamp other than strptime's way (case, single digits, a space before a day or an
// hour, seconds 60 and 61, a digit past ASCII, a day past the month's end, year 0, anything after the
// Z), this goes red.
func TestWhenReadsAsStrptime(t *testing.T) {
	for _, c := range []struct {
		in   any
		want int64
	}{
		{"2026-12-05T10:20:30Z", 1796466030}, {"2026-12-05t10:20:30z", 1796466030}, {"2026-1-5T1:2:3Z", 1767574923},
		{"2026-12- 5T10:20:30Z", 1796466030}, {"2026-12-05T 9:20:30Z", 1796462430}, {"2026-12-05T10:20:60Z", 1796466060},
		{"2026-12-31T23:59:61Z", 1798761601}, {"2024-02-29T00:00:00Z", 1709164800}, {"2026-02-30T00:00:00Z", 0},
		{"0000-01-01T00:00:00Z", 0}, {"0001-01-01T00:00:00Z", -62135596800}, {"9999-12-31T23:59:59Z", 253402300799},
		{"２０２６-12-05T10:20:30Z", 1796466030}, {"2026-12-1٥T10:20:30Z", 1797330030}, {"2026-12-05T٩:20:30Z", 1796462430},
		{"2026-12-05T10:20:30Zx", 0}, {"2026-12-05T10:20:30", 0}, {"2026-12-05T10:20:30.5Z", 0}, {" 2026-12-05T10:20:30Z", 0},
		{"2026-12-05T24:00:00Z", 0}, {"2026-13-05T10:20:30Z", 0}, {"2026-00-05T10:20:30Z", 0}, {"2026-12-05 10:20:30Z", 0},
		{"", 0}, {nil, 0}, {Int("5"), 0}, {[]any{"x"}, 0},
	} {
		if got := when(c.in); got != c.want {
			t.Errorf("when(%s) = %d; want %d", Repr(c.in), got, c.want)
		}
	}
}

// If pyInt read a number int() refuses, refused one it reads, kept a leading zero or a sign on zero, or
// worded or cut its error other than Python's way, stop would read another PR than Python: this goes red.
func TestPyIntReadsAsPython(t *testing.T) {
	refused := func(repr string) string { return "invalid literal for int() with base 10: " + repr }
	for _, c := range []struct{ in, want string }{
		{"12", "12"}, {" 12 ", "12"}, {"+12", "12"}, {"-12", "-12"}, {"-0", "0"}, {"007", "7"}, {"1_2", "12"},
		{"١٢", "12"}, {" 12 ", "12"}, {"０12", "12"},
		{"1__2", refused("'1__2'")}, {"_12", refused("'_12'")}, {"12_", refused("'12_'")}, {"+_1", refused("'+_1'")},
		{"\x1c12", refused(`'\x1c12'`)}, {"12.0", refused("'12.0'")}, {"", refused("''")}, {"1 2", refused("'1 2'")},
		{"+-1", refused("'+-1'")}, {"\x7f1", refused(`'\x7f1'`)}, {"1\x00", refused(`'1\x00'`)},
		{strings.Repeat("x", 300), refused("'" + strings.Repeat("x", 199))},
	} {
		got, err := pyInt(c.in)
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("pyInt(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}

// If gqlValue left an encoding/json object or number as it came, stop and dequeued would read it
// with the wrong truth or print it other than Python's way, and Str would panic on it: this goes red.
func TestGqlValueGivesPythonsValues(t *testing.T) {
	got := Repr(gqlRead(t, `{"b": {"c": "x", "a": -0.0}, "a": [1, 2.5, null, true, 5.0, 9007199254740992]}`))
	if want := "{'a': [1, 2.5, None, True, 5, 9007199254740992.0], 'b': {'a': 0, 'c': 'x'}}"; got != want {
		t.Errorf("gqlValue gave %s; want %s", got, want)
	}
}

// If stoppedBy named the context's own error, queued's line would say "stopped by context canceled"
// where Python's says the signal; if it named a stop before the context ended, it would stop a wait
// no signal reached. Either goes red.
func TestStoppedByNamesTheSignal(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	if s := stoppedBy(ctx); s != nil {
		t.Errorf("stoppedBy a live context = %v; want nil", s)
	}
	cancel(errors.New("SIGHUP"))
	if s := stoppedBy(ctx); s == nil || s.Error() != "SIGHUP" {
		t.Errorf("stoppedBy a context a HUP ended = %v; want SIGHUP", s)
	}
}
