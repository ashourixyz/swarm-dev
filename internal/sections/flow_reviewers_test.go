package sections

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// flowReviewersStore is eventsStore with no split-pr record under any folder.
type flowReviewersStore struct{ eventsStore }

func (flowReviewersStore) Glob(string, string) ([]string, error) { return nil, nil }

// flowReviewersHost is a CodeHost that records each call and fails it, as gh with no network does.
type flowReviewersHost struct{ calls [][]string }

func (h *flowReviewersHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	return iface.GhResult{Exit: 1}
}

// flowReviewersURL is the PRs' URL stem, as tests/review_yield_test.sh's U.
const flowReviewersURL = "https://github.com/o/r/pull/"

// The merged-without-codex block reads events.tsv and outcomes' rows alone, so the section makes no
// gh call over tests/review_yield_test.sh's five story PRs merged on 2026-10-05 and prints v, x and z.
// If the block, or anything else the section runs without --epic, asks gh for a PR's head or state,
// the host records the call and this goes red; if the block drops or adds a PR, so does the stdout check.
func TestFlowReviewersCodexBlockCallsNoGH(t *testing.T) {
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex fallback")
	const v = "~~ version=0.30.0"
	events := strings.Join([]string{
		"2026-10-02T10:00:00Z\tcodex-review\tmain\tw:1\tok ~~ slug=w role=review codex=reviewed version=0.30.0",
		"2026-10-03T10:00:00Z\tcodex-review\tmain\tw:1\tok ~~ slug=w role=review codex=reviewed version=0.30.0",
		"2026-10-02T10:00:00Z\treap\tcodex-x\tw:2\ttimed out after 10 min ~~ slug=x role=review version=0.30.0",
		"2026-10-02T10:00:01Z\tcodex-review\tmain\tw:2\tcodex skipped: timed out after 10 min " + v,
		"2026-10-03T10:00:00Z\treap\tcodex-x\tw:5\ttimed out after 10 min ~~ slug=x role=review version=0.30.0",
		"2026-10-03T10:00:01Z\tcodex-review\tmain\tw:5\tcodex skipped: timed out after 10 min ~~ slug=x role=review codex=skipped version=0.30.0",
		"2026-10-06T10:00:00Z\tcodex-review\tmain\tw:5\tok ~~ slug=x role=review codex=reviewed version=0.30.0",
		"2026-10-02T10:00:00Z\tincident\tcodex-y\tw:3\tcodex-unreachable ~~ slug=y role=review version=0.30.0",
		"2026-10-02T10:00:09Z\tcodex-review\tmain\tw:3\tok ~~ slug=y role=review codex=fallback version=0.30.0",
		"2026-10-03T10:00:00Z\tcodex-review\tmain\tw:3\tok ~~ slug=y role=review codex=reviewed version=0.30.0",
		"2026-10-02T10:00:00Z\tincident\tcodex-z\tw:4\tcodex-limit: usage limit ~~ slug=z role=review version=0.30.0",
		"2026-10-02T10:00:09Z\tcodex-review\tmain\tw:4\tok " + v,
		"2026-10-03T10:00:00Z\tcodex-review\tmain\tw:4\tok " + v,
		"2026-10-03T10:00:00Z\tcodex-review\tmain\tw:6\tok ~~ role=conduct codex=reviewed version=0.30.0",
		"2026-10-01T10:00:00Z\tcodex-review\tmain\tw:7\tok ~~ slug=v role=code codex=reviewed version=0.30.0",
		"2026-10-03T10:00:00Z\tcodex-review\tmain\tw:8\tfailed (exit 1) ~~ slug=v role=review codex=skipped version=0.30.0",
	}, "\n") + "\n"
	// outcomes' rows: w, x, y and z built once on 10-01 with no session log; v built twice, each
	// build opening its own PR, the first closed.
	rows := []string{"date\tslug\tpr\tpr_state\tmerged_at\tstarted\ttells_findings"}
	for i, s := range []string{"w", "x", "y", "z"} {
		rows = append(rows, strings.Join([]string{"2026-10-01", s, flowReviewersURL + strconv.Itoa(11+i), "MERGED",
			"2026-10-05T12:00:00Z", "", "0"}, "\t"))
	}
	rows = append(rows,
		"2026-10-01\tv\t"+flowReviewersURL+"15\tCLOSED\t\t2026-10-01T09:00:00Z\t0",
		"2026-10-03\tv\t"+flowReviewersURL+"16\tMERGED\t2026-10-05T12:00:00Z\t2026-10-03T09:00:00Z\t0")
	env := map[string]string{envRows: strings.Join(rows, "\n")}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4], args[5] = "0000-00-00", "9999-12-30", "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv"
	store := flowReviewersStore{eventsStore{fsys: fstest.MapFS{"p/.swarm/events.tsv": &fstest.MapFile{Data: []byte(events)}}}}
	host := &flowReviewersHost{}
	var out, errOut bytes.Buffer
	code := flowReviewers(Input{Name: flowReviewersName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Host: host, Stdout: &out, Stderr: &errOut})
	want := "\nmerged_without_codex\tpr\tmerged\trounds\n" +
		"v\t" + flowReviewersURL + "16\t2026-10-05\tskipped\n" +
		"x\t" + flowReviewersURL + "12\t2026-10-05\tskipped,skipped\n" +
		"z\t" + flowReviewersURL + "14\t2026-10-05\tfallback\n"
	if code != 0 || errOut.Len() != 0 || !strings.HasSuffix(out.String(), want) {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 0, no stderr, stdout ending:\n%s", code, errOut.String(), out.String(), want)
	}
	if len(host.calls) != 0 {
		t.Errorf("the section called gh %d time(s), first %q; want none", len(host.calls), host.calls[0])
	}
}

// flowReviewersStaleRun runs the section over findings.tsv's rows and outcomes' rows for the window
// 2026-10-01 to 2026-10-31, with --epic when epic is not empty, and gives its stdout.
func flowReviewersStaleRun(t *testing.T, epic string, findings, outcomes []string) string {
	t.Helper()
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex lead")
	rows := append([]string{"date\tslug\tepic\tpr\tpr_state\tmerged_at\tstarted\ttells_findings\trework"}, outcomes...)
	env := map[string]string{envRows: strings.Join(rows, "\n")}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[2], args[4], args[5] = "2026-10-01", "2026-10-31", epic, "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv"
	store := flowReviewersStore{eventsStore{fsys: fstest.MapFS{
		"p/.swarm/events.tsv":   &fstest.MapFile{},
		"p/.swarm/findings.tsv": &fstest.MapFile{Data: []byte(strings.Join(findings, "\n") + "\n")}}}}
	var out, errOut bytes.Buffer
	code := flowReviewers(Input{Name: flowReviewersName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Host: &flowReviewersHost{}, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q; want exit 0 and no stderr", code, errOut.String())
	}
	return out.String()
}

// flowReviewersStaleRow is a findings.tsv row on PR n of o/r, in round 1.
func flowReviewersStaleRow(kind string, n int, outcome string) string {
	reason := ""
	if outcome == "declined" {
		reason = "nit"
	}
	return "2026-10-02\t" + kind + "\to/r#" + strconv.Itoa(n) + "\tt\t" + outcome + "\tcodex\t" + reason + "\t1\twhy"
}

// flowReviewersStaleOutcome is an outcomes row of a build in epic e whose PR n of o/r was reworked.
func flowReviewersStaleOutcome(n int) string {
	return "2026-10-02\ts" + strconv.Itoa(n) + "\te\t" + flowReviewersURL + strconv.Itoa(n) + "\tOPEN\t\t\t0\t1"
}

// flowReviewersStaleBlock is the block of out that holds the header h, up to the next blank line.
func flowReviewersStaleBlock(t *testing.T, out, h string) string {
	t.Helper()
	for _, b := range strings.Split(out, "\n\n") {
		if strings.HasPrefix(b, h) {
			return strings.TrimSuffix(b, "\n")
		}
	}
	t.Fatalf("no block %q in:\n%s", h, out)
	return ""
}

// A stale finding counts in its reviewer and kind's stale cell alone. Each PR here is one outcomes
// shows as reworked, so a stale row that reached the rework cell would show.
func TestFlowReviewersStaleCounts(t *testing.T) {
	const header = "reviewer\tkind\traised\tfixed\tdeclined\tstale\tdecline_rate\trework\tdeferred\n"
	row := flowReviewersStaleRow
	for _, c := range []struct {
		name     string
		findings []string
		want     string
	}{
		// PRs 1 and 2 have fixed and declined rows; PR 3 has a stale row alone.
		{"two fixed, one declined and three stale", []string{row("k", 1, "fixed"), row("k", 1, "fixed"), row("k", 2, "declined"),
			row("k", 1, "stale"), row("k", 3, "stale"), row("k", 3, "stale")},
			"codex\tall\t3\t2\t1\t3\t33%\t2\t0\ncodex\tk\t3\t2\t1\t3\t33%\t2\t0\nall\tk\t3\t2\t1\t3\t33%\t2\t0\nall\tall\t3\t2\t1\t3\t33%\t2\t0"},
		{"a kind with only stale rows, on a reworked PR", []string{row("k", 1, "stale"), row("k", 1, "stale")},
			"codex\tall\t0\t0\t0\t2\t-\t0\t0\ncodex\tk\t0\t0\t0\t2\t-\t0\t0\nall\tk\t0\t0\t0\t2\t-\t0\t0\nall\tall\t0\t0\t0\t2\t-\t0\t0"},
		{"one fixed and one stale on one PR count its rework once", []string{row("k", 1, "stale"), row("k", 1, "fixed")},
			"codex\tall\t1\t1\t0\t1\t0%\t1\t0\ncodex\tk\t1\t1\t0\t1\t0%\t1\t0\nall\tk\t1\t1\t0\t1\t0%\t1\t0\nall\tall\t1\t1\t0\t1\t0%\t1\t0"},
		{"a stale-only kind sorts by name among the kinds with no decline", []string{row("b", 1, "stale"), row("c", 1, "fixed"),
			row("a", 1, "fixed"), row("d", 1, "declined")},
			"codex\tall\t3\t2\t1\t1\t33%\t1\t0\ncodex\td\t1\t0\t1\t0\t100%\t1\t0\ncodex\ta\t1\t1\t0\t0\t0%\t1\t0\ncodex\tb\t0\t0\t0\t1\t-\t0\t0\ncodex\tc\t1\t1\t0\t0\t0%\t1\t0\n" +
				"all\td\t1\t0\t1\t0\t100%\t1\t0\nall\ta\t1\t1\t0\t0\t0%\t1\t0\nall\tb\t0\t0\t0\t1\t-\t0\t0\nall\tc\t1\t1\t0\t0\t0%\t1\t0\nall\tall\t3\t2\t1\t1\t33%\t1\t0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := flowReviewersStaleRun(t, "", c.findings, []string{flowReviewersStaleOutcome(1), flowReviewersStaleOutcome(2), flowReviewersStaleOutcome(3)})
			if got := flowReviewersStaleBlock(t, out, "reviewer\t"); got != header+c.want {
				t.Errorf("counts table:\n%s\nwant:\n%s", got, header+c.want)
			}
		})
	}
}

// With --epic, a PR whose only rows in the window are stale is not in the PR list: PR 2's build is
// from before the window, so only a finding could put it there, and PR 4 has no outcomes row at all.
// PR 3, the same but for a fixed row, is listed.
func TestFlowReviewersStaleEpicPRs(t *testing.T) {
	before := func(n int) string {
		return strings.Replace(flowReviewersStaleOutcome(n), "2026-10-02", "2026-09-02", 1)
	}
	out := flowReviewersStaleRun(t, "e", []string{flowReviewersStaleRow("k", 2, "stale"), flowReviewersStaleRow("k", 3, "fixed"),
		flowReviewersStaleRow("k", 4, "stale")}, []string{flowReviewersStaleOutcome(1), before(2), before(3)})
	want := "pr\n" + flowReviewersURL + "1\n" + flowReviewersURL + "3"
	if got := flowReviewersStaleBlock(t, out, "pr\n"); got != want {
		t.Errorf("--epic's PR list:\n%s\nwant:\n%s", got, want)
	}
}

// A stale row, in a round of its own or in another row's, leaves the by-round table and the stopped
// rounds as they are without it.
func TestFlowReviewersStaleByRound(t *testing.T) {
	outcomes := []string{flowReviewersStaleOutcome(1), flowReviewersStaleOutcome(2)}
	rows := []string{flowReviewersStaleRow("k", 1, "fixed"), flowReviewersStaleRow("k", 1, "declined")}
	stale := append(rows[:2:2], flowReviewersStaleRow("k", 1, "stale"), flowReviewersStaleRow("k", 2, "stale"),
		strings.Replace(flowReviewersStaleRow("k", 1, "stale"), "\t1\twhy", "\t7\twhy", 1))
	without, with := flowReviewersStaleRun(t, "", rows, outcomes), flowReviewersStaleRun(t, "", stale, outcomes)
	for _, h := range []string{"round\t", "story\t"} {
		if a, b := flowReviewersStaleBlock(t, without, h), flowReviewersStaleBlock(t, with, h); a != b {
			t.Errorf("block %q with stale rows:\n%s\nwant it as without them:\n%s", h, b, a)
		}
	}
}
