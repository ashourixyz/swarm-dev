package merge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gateBound is the most GitHub reads one gate read may make: a page of check runs, then the
// statuses or the counts. Five tries of it are the 10 head reads of the release gate's 14.
const gateBound = 2

// gatePath is the check runs' path on wfSHA.
const gatePath = "repos/o/r/commits/" + wfSHA + "/check-runs?per_page=100"

// pagedHost is GitHub with runs as wfSHA's check runs and no status. It answers head's paginated
// read with every page, the one-page read with the first, and gate's GraphQL read with the runs'
// counts by state, and counts each page and GraphQL query it serves: GitHub's reads, not gh's calls.
type pagedHost struct {
	t     *testing.T
	runs  []map[string]any
	reads int
}

func (h *pagedHost) Run(_ context.Context, args ...string) iface.GhResult {
	switch {
	case slices.Equal(args, []string{"api", "--paginate", gatePath}):
		var out strings.Builder
		for i := 0; i == 0 || i < len(h.runs); i += 100 {
			out.WriteString(h.page(h.runs[i:min(i+100, len(h.runs))]))
		}
		return answered(out.String())
	case slices.Equal(args, []string{"api", gatePath}):
		return answered(h.page(h.runs[:min(100, len(h.runs))]))
	case slices.Equal(args, hdStatus):
		h.reads++
		return answered(`{"total_count": 0, "statuses": []}`)
	case len(args) > 1 && args[1] == "graphql":
		h.reads++
		return answered(h.counts())
	}
	h.t.Errorf("gh ran %q, which the paged host does not answer", args)
	return failed(1, "no answer")
}

// page is one page of runs, total_count all of them, and counts as a read.
func (h *pagedHost) page(runs []map[string]any) string {
	h.reads++
	b, err := json.Marshal(map[string]any{"total_count": len(h.runs), "check_runs": runs})
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

// counts is GitHub's answer to gateCounts for the runs: a run's state is its status until it
// completes, then its conclusion, or COMPLETED with none. Every state is listed, as GitHub lists them.
func (h *pagedHost) counts() string {
	by := map[string]int{}
	for _, r := range h.runs {
		state := r["status"]
		if state == "completed" {
			state = r["conclusion"]
			if state == nil {
				state = "completed"
			}
		}
		by[strings.ToUpper(fmt.Sprint(state))]++
	}
	var states []map[string]any
	for _, s := range []string{"ACTION_REQUIRED", "CANCELLED", "COMPLETED", "FAILURE", "IN_PROGRESS", "NEUTRAL", "PENDING",
		"QUEUED", "SKIPPED", "STALE", "STARTUP_FAILURE", "SUCCESS", "TIMED_OUT", "WAITING"} {
		states = append(states, map[string]any{"state": s, "count": by[s]})
	}
	b, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"object": map[string]any{
		"statusCheckRollup": map[string]any{"contexts": map[string]any{
			"checkRunCount": len(h.runs), "checkRunCountsByState": states,
			"statusContextCount": 0, "statusContextCountsByState": []any{}}}}}}})
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

// gateRuns is n green check runs, with each of odd's statuses and conclusions in place of the last.
func gateRuns(n int, odd ...[2]any) []map[string]any {
	runs := make([]map[string]any, n)
	for i := range runs {
		runs[i] = map[string]any{"name": fmt.Sprintf("job %d", i), "status": "completed", "conclusion": "success", "html_url": "u"}
	}
	for i, o := range odd {
		runs[n-1-i]["status"], runs[n-1-i]["conclusion"] = o[0], o[1]
	}
	return runs
}

// gateRead runs mode on wfSHA over runs, and gives its exit, what it printed and GitHub's reads.
func gateRead(t *testing.T, mode string, runs []map[string]any) (int, string, int) {
	host := &pagedHost{t: t, runs: runs}
	var out bytes.Buffer
	code := CIGate(Deps{Host: host, Stdout: &out, Getenv: func(string) string { return "" }}, []string{mode, "o/r", wfSHA})
	return code, out.String(), host.reads
}

// If gate paged through every check run as head does, a base past 100 would cost the release gate a
// read per page on each try, past its bound; if it judged the counts other than head judges the runs
// (a run still going, a red one past the first page, a skipped or neutral one, a completed run with no
// conclusion), the gate would take the fast path over a red or waiting base, or wait on a green one.
// Each goes red: head over the same 250 runs is the unbounded read, and its reads show the bound
// matters.
func TestGateBoundsItsReadsPast100CheckRunsWithHeadsVerdict(t *testing.T) {
	for _, c := range []struct {
		name string
		odd  [][2]any
		want int
	}{
		{"all green", nil, 0},
		{"one still running past the first page", [][2]any{{"in_progress", nil}}, headWaiting},
		{"one queued past the first page", [][2]any{{"queued", nil}}, headWaiting},
		{"one red past the first page", [][2]any{{"completed", "failure"}}, headRed},
		{"red and running", [][2]any{{"in_progress", nil}, {"completed", "cancelled"}}, headRed},
		{"skipped and neutral pass", [][2]any{{"completed", "skipped"}, {"completed", "neutral"}}, 0},
		{"completed with no conclusion", [][2]any{{"completed", nil}}, headRed},
	} {
		runs := gateRuns(250, c.odd...)
		code, out, reads := gateRead(t, "gate", runs)
		headCode, _, headReads := gateRead(t, "head", runs)
		if code != headCode || code != c.want || reads > gateBound || headReads <= gateBound {
			t.Errorf("%s: gate exited %d after %d reads, printing %q; head exited %d after %d; want both %d, gate within %d and head past %d",
				c.name, code, reads, out, headCode, headReads, c.want, gateBound, gateBound)
		}
	}
}

// If gate's lines for a base past 100 lost a state's count or put it with the wrong verdict, the
// release gate's log would name the wrong reason: this goes red.
func TestGateCountLines(t *testing.T) {
	code, out, _ := gateRead(t, "gate", gateRuns(250, [2]any{"completed", "failure"}, [2]any{"in_progress", nil}))
	if want := "1 check runs (failure); 1 check runs (in_progress)\n"; code != headRed || out != want {
		t.Errorf("gate exited %d printing %q; want %d printing %q", code, out, headRed, want)
	}
	code, out, _ = gateRead(t, "gate", gateRuns(250))
	if want := "250 check runs (success)\n"; code != 0 || out != want {
		t.Errorf("gate exited %d printing %q; want 0 printing %q", code, out, want)
	}
}

// If gate judged a base of one page other than head's bare form, its lines or exit would change for
// every release PR, not only past 100 runs: this goes red.
func TestGateOnOnePageIsHead(t *testing.T) {
	for _, runs := range [][]map[string]any{gateRuns(100), gateRuns(3, [2]any{"completed", "failure"}), gateRuns(2, [2]any{"queued", nil}), {}} {
		code, out, reads := gateRead(t, "gate", runs)
		headCode, headOut, _ := gateRead(t, "head", runs)
		if code != headCode || out != headOut || reads != gateBound {
			t.Errorf("%d runs: gate exited %d printing %q after %d reads; head exited %d printing %q, want the same after %d",
				len(runs), code, out, reads, headCode, headOut, gateBound)
		}
	}
}

// If gate took counts that do not add up to their total, or of another shape, as a verdict, a
// truncated or changed answer could pass a base: each ends in error (exit 3) here.
func TestGateRefusesCountsThatDoNotAddUp(t *testing.T) {
	page := recorded{args: []string{"api", gatePath}, result: answered(`{"total_count": 101, "check_runs": [{"name": "a", "status": "completed", "conclusion": "success"}]}`)}
	for name, answer := range map[string]string{
		"a count short": `{"data": {"repository": {"object": {"statusCheckRollup": {"contexts": {"checkRunCount": 101, ` +
			`"checkRunCountsByState": [{"state": "SUCCESS", "count": 100}], "statusContextCount": 0, "statusContextCountsByState": []}}}}}}`,
		"no rollup":       `{"data": {"repository": {"object": {"statusCheckRollup": null}}}}`,
		"a count of -1":   `{"data": {"repository": {"object": {"statusCheckRollup": {"contexts": {"checkRunCount": -1, "checkRunCountsByState": []}}}}}}`,
		"states not list": `{"data": {"repository": {"object": {"statusCheckRollup": {"contexts": {"checkRunCount": 0, "checkRunCountsByState": null}}}}}}`,
	} {
		host := &gqlAnswerHost{scriptHost: scriptHost{t: t, answers: []recorded{page}}, answer: answer}
		var out bytes.Buffer
		code := CIGate(Deps{Host: host, Stdout: &out, Getenv: func(string) string { return "" }}, []string{"gate", "o/r", wfSHA})
		if code != ciError || !strings.Contains(out.String(), gqlUnreadable) {
			t.Errorf("%s: gate exited %d printing %q; want %d naming %q", name, code, out.String(), ciError, gqlUnreadable)
		}
	}
}

// gqlAnswerHost is a scriptHost that answers any GraphQL read with answer.
type gqlAnswerHost struct {
	scriptHost
	answer string
}

func (h *gqlAnswerHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if len(args) > 1 && args[1] == "graphql" {
		return answered(h.answer)
	}
	return h.scriptHost.Run(ctx, args...)
}

// If gate read the workflow runs to tell an old red check from a current one, each try would cost a third
// read, past the release gate's budget, which CI's token may not make: the paged host answers no such
// read, and this goes red.
func TestGateKeepsAnOldRedCheckWithinItsReads(t *testing.T) {
	runs := gateRuns(2, [2]any{"completed", "failure"})
	for i, r := range runs {
		r["name"], r["html_url"] = "test", fmt.Sprintf("https://github.com/o/r/actions/runs/%d/job/1", 2-i)
	}
	if code, out, reads := gateRead(t, "gate", runs); code != headRed || reads != gateBound {
		t.Errorf("gate exited %d after %d reads, printing %q; want %d after %d", code, reads, out, headRed, gateBound)
	}
}
