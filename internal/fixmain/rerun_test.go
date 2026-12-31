package fixmain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// rerunTestJob is a check run of Actions run id on repo that concluded so.
func rerunTestJob(name, conclusion, repo string, id int) string {
	return fmt.Sprintf(`{"name":%q,"status":"completed","conclusion":%q,"html_url":"https://github.com/%s/actions/runs/%d/job/1"}`, name, conclusion, repo, id)
}

// rerunTestAttempt is gh's answer to the read of run id's attempt.
func rerunTestAttempt(id int, attempt string) clearTestAnswer {
	return clearTestAnswer{path: fmt.Sprintf("repos/o/r/actions/runs/%d", id), out: attempt + "\n"}
}

// If a head red only on a cancelled or timed-out job got its story with no rerun, one slow runner would
// freeze every merge until a fix that has nothing to fix; if a run were rerun twice, or a job that failed
// were rerun, or a refused rerun left no story, a red main would wait on no one. Each goes red.
func TestRunRerunsACancelledHeadOnce(t *testing.T) {
	const rerun5, rerun6 = "gh|run rerun 5 --failed --repo o/r", "gh|run rerun 6 --failed --repo o/r"
	const refusedBy = "o/r" // rerun's last argument, which the stub finds its answer by
	slow, cut := rerunTestJob("test", "timed_out", "o/r", 5), rerunTestJob("lint", "cancelled", "o/r", 6)
	accepts := clearTestAnswer{path: refusedBy}
	refuses := clearTestAnswer{path: refusedBy, err: "run 5 cannot be rerun;\nits workflow file may be broken\n", exit: 1}
	for _, c := range []struct {
		name   string
		checks []string
		gh     []clearTestAnswer
		reruns []string
		out    string // what Run prints when it writes no story
		note   string // the story's note when it writes one
	}{
		{name: "a timed-out job at attempt 1", checks: []string{slow}, gh: []clearTestAnswer{rerunTestAttempt(5, "1"), accepts},
			reruns: []string{rerun5}, out: "rerun: https://github.com/o/r/actions/runs/5; no fix-main story written\n"},
		{name: "two runs, one of them with two jobs cut", checks: []string{slow, cut, rerunTestJob("vet", "cancelled", "o/r", 5)},
			gh:     []clearTestAnswer{rerunTestAttempt(5, "1"), rerunTestAttempt(6, "1"), accepts},
			reruns: []string{rerun5, rerun6},
			out:    "rerun: https://github.com/o/r/actions/runs/5 https://github.com/o/r/actions/runs/6; no fix-main story written\n"},
		{name: "a run at attempt 2", checks: []string{slow}, gh: []clearTestAnswer{rerunTestAttempt(5, "2"), accepts},
			note: "Run 5 was cancelled or timed out on attempt 2, and a run gets one rerun"},
		{name: "one run of two at attempt 2", checks: []string{slow, cut}, gh: []clearTestAnswer{rerunTestAttempt(5, "1"), rerunTestAttempt(6, "2"), accepts},
			note: "Run 6 was cancelled or timed out on attempt 2, and a run gets one rerun"},
		{name: "an attempt gh cannot read", checks: []string{slow}, gh: []clearTestAnswer{accepts},
			note: "Run 5 was cancelled or timed out, and was not rerun, as its attempt could not be read: gh: Not Found (HTTP 404)"},
		{name: "a rerun GitHub refuses", checks: []string{slow}, gh: []clearTestAnswer{rerunTestAttempt(5, "1"), refuses},
			reruns: []string{rerun5}, note: "A rerun of run 5's failed jobs was refused: run 5 cannot be rerun; its workflow file may be broken"},
		{name: "a job that failed", checks: []string{rerunTestJob("test", "failure", "o/r", 5)}, gh: []clearTestAnswer{rerunTestAttempt(5, "1"), accepts}},
		{name: "a job that failed beside a timed-out one", checks: []string{slow, rerunTestJob("lint", "failure", "o/r", 6)},
			gh: []clearTestAnswer{rerunTestAttempt(5, "1"), rerunTestAttempt(6, "1"), accepts}},
		{name: "a timed-out check that is no Actions job", checks: []string{clearTestCheck("test", "timed_out")}, gh: []clearTestAnswer{accepts}},
		{name: "a job of another repo's run", checks: []string{rerunTestJob("test", "timed_out", "o/other", 5)}, gh: []clearTestAnswer{rerunTestAttempt(5, "1"), accepts}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newClearTestWorld(t, clearTestCase{gh: clearTestGhs([]clearTestAnswer{clearTestHead("main", clearTestA)},
				clearTestRules("main", "test"), clearTestCI(clearTestA, "a.go", clearTestD, c.checks...), c.gh)})
			if err := w.Clear.Run(".", "main", clearTestA); err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			var reruns []string
			for _, l := range w.trace {
				if strings.HasPrefix(l, "gh|run rerun ") {
					reruns = append(reruns, l)
				}
			}
			if !slices.Equal(reruns, c.reruns) {
				t.Errorf("reran %q; want %q", reruns, c.reruns)
			}
			wrote := slices.ContainsFunc(w.trace, func(l string) bool { return strings.HasPrefix(l, "write|o/r|"+clearTestA+"|main|") })
			if wrote != (c.out == "") {
				t.Errorf("wrote a story: %v; want %v", wrote, c.out == "")
			}
			if got := w.out.String(); got != c.out {
				t.Errorf("printed %q; want %q", got, c.out)
			}
			if w.note != c.note {
				t.Errorf("the story's note is %q; want %q", w.note, c.note)
			}
		})
	}
}

// If the note of a partly refused rerun left out the run whose rerun had started, the story's builder would
// take that run's jobs, still going, for a red to fix: this goes red.
func TestRunNotesTheRerunUnderWay(t *testing.T) {
	w := newClearTestWorld(t, clearTestCase{gh: clearTestGhs([]clearTestAnswer{clearTestHead("main", clearTestA)}, clearTestRules("main", "test"),
		clearTestCI(clearTestA, "a.go", clearTestD, rerunTestJob("test", "timed_out", "o/r", 5), rerunTestJob("lint", "cancelled", "o/r", 6)),
		[]clearTestAnswer{rerunTestAttempt(5, "1"), rerunTestAttempt(6, "1"), {path: "o/r"}})})
	w.refuse = "run rerun 6 "
	if err := w.Clear.Run(".", "main", clearTestA); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	want := "A rerun of run 6's failed jobs was refused: no; A rerun of run 5's failed jobs is under way"
	if w.note != want {
		t.Errorf("the story's note is %q; want %q", w.note, want)
	}
}
