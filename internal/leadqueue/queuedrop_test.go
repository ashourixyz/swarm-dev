package leadqueue

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// dropHost answers each GraphQL page in turn, and records each call.
type dropHost struct {
	pages []iface.GhResult
	calls [][]string
}

func (h *dropHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	if len(h.calls) > len(h.pages) {
		return iface.GhResult{Exit: 1, Stderr: []byte("no more pages")}
	}
	return h.pages[len(h.calls)-1]
}

// dropPR is one PR node of the read's answer, its last queue event typename ("" for none).
func dropPR(n, branch string, fork, queued bool, event string) string {
	items := ""
	if event == queueDropRemoved {
		items = `{"__typename":"RemovedFromMergeQueueEvent","createdAt":"2026-12-09T15:31:35Z","reason":"failed_checks"}`
	} else if event != "" {
		items = `{"__typename":"` + event + `"}`
	}
	return `{"number":` + n + `,"url":"https://github.com/o/r/pull/` + n + `","headRefName":"` + branch +
		`","isCrossRepository":` + map[bool]string{true: "true", false: "false"}[fork] +
		`,"isInMergeQueue":` + map[bool]string{true: "true", false: "false"}[queued] +
		`,"timelineItems":{"nodes":[` + items + `]}}`
}

// dropPage is one page of the answer, with its nodes, and the next cursor when there is one.
func dropPage(next string, nodes ...string) iface.GhResult {
	info := `{"hasNextPage":false,"endCursor":null}`
	if next != "" {
		info = `{"hasNextPage":true,"endCursor":"` + next + `"}`
	}
	return iface.GhResult{Stdout: []byte(`{"data":{"repository":{"pullRequests":{"pageInfo":` + info +
		`,"nodes":[` + strings.Join(nodes, ",") + `]}}}}`)}
}

// If someone drops a test of the read, a PR still queued, one only added, a fork's or a non-story
// branch would get a row, or the second page's PR none: red. A PR a story's prs: names (one its PR was
// combined into, on fix/combined) gets a row under that story: red if the named map is not read.
func TestQueueDropReadKeepsOnlyADroppedStoryPR(t *testing.T) {
	h := &dropHost{pages: []iface.GhResult{
		dropPage("c1",
			dropPR("1", "story/a", false, false, queueDropRemoved),
			dropPR("2", "story/b", false, false, "AddedToMergeQueueEvent"),
			dropPR("3", "story/c", false, true, queueDropRemoved),
			dropPR("4", "story/d", false, false, ""),
			dropPR("5", "story/e", true, false, queueDropRemoved),
			dropPR("6", "fix/x", false, false, queueDropRemoved)),
		dropPage("", dropPR("7", "story/g", false, false, queueDropRemoved), dropPR("8", "fix/combined", false, false, queueDropRemoved)),
	}}
	got, err := QueueDropRead(context.Background(), h, "o/r", map[string]string{"https://github.com/o/r/pull/8": "h"})
	if err != nil {
		t.Fatal(err)
	}
	want := []QueueDropRow{
		{Repo: "o/r", N: 1, Slug: "a", URL: "https://github.com/o/r/pull/1", At: "2026-12-09T15:31:35Z", Reason: "failed_checks"},
		{Repo: "o/r", N: 7, Slug: "g", URL: "https://github.com/o/r/pull/7", At: "2026-12-09T15:31:35Z", Reason: "failed_checks"},
		{Repo: "o/r", N: 8, Slug: "h", URL: "https://github.com/o/r/pull/8", At: "2026-12-09T15:31:35Z", Reason: "failed_checks"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("QueueDropRead = %+v, want %+v", got, want)
	}
	if len(h.calls) != 2 || !strings.Contains(strings.Join(h.calls[1], " "), "-f after=c1") ||
		strings.Contains(strings.Join(h.calls[0], " "), "after=") {
		t.Fatalf("calls %q: want two pages, the second after c1", h.calls)
	}
}

// If a failed or unreadable read gave no rows and no error, the heads pass would drop every line for
// the repo and bring it back on the next good read: red.
func TestQueueDropReadFailsOnAReadItCannotTrust(t *testing.T) {
	more := make([]iface.GhResult, queueDropPages)
	for i := range more {
		more[i] = dropPage("next")
	}
	for name, pages := range map[string][]iface.GhResult{
		"gh fails":      {{Exit: 1, Stderr: []byte("HTTP 502")}},
		"cut short":     {{Exit: -1, CutShort: true}},
		"not JSON":      {{Stdout: []byte("oops")}},
		"no repository": {{Stdout: []byte(`{"data":{"repository":null}}`)}},
		"too many PRs":  more,
	} {
		if got, err := QueueDropRead(context.Background(), &dropHost{pages: pages}, "o/r", nil); err == nil || got != nil {
			t.Errorf("%s: QueueDropRead = %v, %v; want an error", name, got, err)
		}
	}
}

// If QueueDropKeep dropped a failed repo's rows, its line would go and wake the lead again once read:
// red. If it kept a repo the pass no longer names, a line would outlive its stories: red. If it dropped
// one a pass could not name, a gh repo view that failed would drop its line: red.
func TestQueueDropKeepHoldsAFailedReposRows(t *testing.T) {
	old := []QueueDropRow{{Repo: "o/r", N: 1}, {Repo: "O/Other", N: 2}, {Repo: "o/gone", N: 3}}
	read := map[string][]QueueDropRow{"o/r": {{Repo: "o/r", N: 4}}}
	got := QueueDropKeep(old, []string{"o/r", "o/other"}, read, false)
	want := []QueueDropRow{{Repo: "o/r", N: 4}, {Repo: "O/Other", N: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("QueueDropKeep = %+v, want %+v", got, want)
	}
	// A pass that could not name a repo (gh repo view failed) keeps the rows of each repo it did not name.
	got = QueueDropKeep(old, []string{"o/r", "o/other"}, read, true)
	want = append(want, QueueDropRow{Repo: "o/gone", N: 3})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keepUnnamed: QueueDropKeep = %+v, want %+v", got, want)
	}
}

// If someone drops the waiting check, wait --lead names a PR a swarm.sh merge is still queueing: red.
// If a failed look counted as no merge, it would name one a merge may hold: red.
func TestQueueDropLinesSkipAPRAMergeWaitsOn(t *testing.T) {
	rows := []QueueDropRow{
		{Repo: "o/r", N: 1, Slug: "a", URL: "https://github.com/o/r/pull/1", At: "2026-12-09T15:31:35Z", Reason: "failed_checks"},
		{Repo: "o/r", N: 2, Slug: "b", URL: "https://github.com/o/r/pull/2", At: "t"},
		{Repo: "o/r", N: 3, Slug: "c", URL: "https://github.com/o/r/pull/3", At: "t"},
		{Repo: "o/r", N: 4, Slug: "d", URL: "https://github.com/o/r/pull/4", At: "t2"},
	}
	lines, errs := QueueDropLines(rows, func(r QueueDropRow) (bool, error) {
		switch r.N {
		case 2:
			return true, nil
		case 3:
			return false, errors.New("unreadable claim")
		}
		return false, nil
	})
	want := []string{
		"queue-dropped: a https://github.com/o/r/pull/1 (the merge queue removed it at 2026-12-09T15:31:35Z: failed_checks, " +
			"and no swarm.sh merge waits on it), exit: find why with gh pr view https://github.com/o/r/pull/1, have its builder fix it, then queue it again",
		"queue-dropped: d https://github.com/o/r/pull/4 (the merge queue removed it at t2: GitHub gave no reason, " +
			"and no swarm.sh merge waits on it), exit: find why with gh pr view https://github.com/o/r/pull/4, have its builder fix it, then queue it again",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines %q, want %q", lines, want)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "pull/3") {
		t.Fatalf("errs %v, want one naming pull/3", errs)
	}
}
