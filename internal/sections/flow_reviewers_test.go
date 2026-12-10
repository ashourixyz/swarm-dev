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
