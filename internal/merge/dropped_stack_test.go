package merge

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The check of a stacked build's merge of its parent's branch that no merged PR lists, on real repos
// with a gh stub.

const (
	droppedStackPR        = "https://github.com/o/r/pull/7" // the PR the check reads (--pr)
	droppedStackParentURL = "https://github.com/o/r/pull/6" // the PR it is stacked on
	droppedStackBody      = "Some words.\n\nMerge after " + droppedStackParentURL + ".\n"
)

// droppedStackGh is a gh stub: each call's answer by its arguments joined with spaces, and a failure
// naming the call for any other. It records each call.
type droppedStackGh struct {
	answers map[string]iface.GhResult
	calls   []string
}

func (h *droppedStackGh) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if got, ok := h.answers[call]; ok {
		return got
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("stub: no answer for gh " + call + "\n")}
}

// droppedStackOut is a gh run that printed out and exited 0.
func droppedStackOut(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }

// droppedStackShape is a stacked build's merge of its parent's branch that gh lists in no PR, as after
// the parent's branch was rewritten. main has f.txt. par, cut from main, adds par.txt; kid, cut from
// par, adds kid.txt. par adds a line to f.txt (p2), and kid merges p2 (own), with git's own merge or
// with f.txt as kidF. With later, par then adds another line to f.txt. par squash-merges into main
// (sq). kid is the PR's head, at own.
type droppedStackShape struct {
	r           *droppedRepo
	p2, own, sq string
}

// droppedStackBuild builds the shape.
func droppedStackBuild(t *testing.T, kidF string, later bool) droppedStackShape {
	t.Helper()
	r := droppedNewRepo(t)
	r.commit("A", "f.txt", "f1\nf2\n")
	r.git("checkout", "-q", "-b", "par")
	r.commit("P1", "par.txt", "par\n")
	r.git("checkout", "-q", "-b", "kid")
	r.commit("K1", "kid.txt", "kid\n")
	r.on("par")
	p2 := r.commit("P2", "f.txt", "f1\nf2\nf-par\n")
	if later {
		r.commit("P3", "f.txt", "f1\nf2\nf-par\nlater\n")
	}
	sq := r.squash("par")
	r.on("kid")
	own := ""
	if kidF == "" {
		own = r.merge(p2)
	} else {
		own = r.resolve(p2, "f.txt", kidF)
	}
	return droppedStackShape{r: r, p2: p2, own: own, sq: sq}
}

// gh is the stub for the shape's reads: the PR's body, the stacked PR merged as merged (none: open),
// and gh's list of the PRs that hold p2.
func (sh droppedStackShape) gh(body, merged, listed string) *droppedStackGh {
	parent := `{"state":"OPEN","mergeCommit":null}`
	if merged != "" {
		parent = `{"state":"MERGED","mergeCommit":{"oid":"` + merged + `"}}`
	}
	return &droppedStackGh{answers: map[string]iface.GhResult{
		"pr view " + droppedStackPR + " --json body":                     droppedStackOut(`{"body":` + body + `}`),
		"pr view " + droppedStackParentURL + " --json state,mergeCommit": droppedStackOut(parent),
		"api repos/o/r/commits/" + sh.p2 + "/pulls?per_page=100":         droppedStackOut(listed),
	}}
}

// check runs the whole check on kid against main, with --pr, over host.
func (sh droppedStackShape) check(t *testing.T, host iface.CodeHost, extra ...string) string {
	t.Helper()
	got, err := Dropped(DroppedDeps{Repo: git.Repo{}, Host: host, Parents: droppedStackParents},
		append([]string{sh.r.dir, "main", "kid"}, extra...))
	if err != nil {
		t.Fatalf("Dropped: %v", err)
	}
	return strings.Join(append(slices.Clone(got.Lines), "exit "+strconv.Itoa(got.Code)), "\n")
}

// droppedStackParents stands in for stackparents.Parents, which this package may not import: every
// PR URL after "Merge after ", its trailing full stop cut.
func droppedStackParents(body, own string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if _, rest, ok := strings.Cut(line, "Merge after "); ok {
			for _, w := range strings.Fields(rest) {
				if w = strings.TrimRight(w, "."); w != own {
					out = append(out, w)
				}
			}
		}
	}
	return out
}

// droppedStackQuote is s as a JSON string.
func droppedStackQuote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "\n", `\n`) + `"`
}

// If the check stopped on a merge whose parent's squash holds what it brought in, or skipped that
// merge in place of scanning it against the squash, these would differ: the first passes, and the
// second, whose resolution drops f2, a line main still has, prints it.
func TestDroppedStackSquashHolds(t *testing.T) {
	body := droppedStackQuote(droppedStackBody)
	sh := droppedStackBuild(t, "", false)
	if got := sh.check(t, sh.gh(body, sh.sq, "[]"), "--pr", droppedStackPR); got != "exit 0" {
		t.Errorf("git's own merge, the squash holding f.txt: got\n%s\nwant exit 0", got)
	}
	sh = droppedStackBuild(t, "f1\nf-par\n", false)
	want := droppedSeven(sh.own) + " f.txt: f2\nexit 1"
	if got := sh.check(t, sh.gh(body, sh.sq, "[]"), "--pr", droppedStackPR); got != want {
		t.Errorf("a merge that drops the parent's line: got\n%s\nwant\n%s", got, want)
	}
}

// If the check passed a merge whose parent's squash differs from what the merge brought in, or its
// stop left out the second parent or the PRs gh lists for it, this would differ.
func TestDroppedStackSquashDiffers(t *testing.T) {
	sh := droppedStackBuild(t, "", true)
	listed := `[{"number":9,"state":"open","merged_at":null,"merge_commit_sha":"` + sh.own + `"},` +
		`{"number":5,"state":"closed","merged_at":null,"merge_commit_sha":null}]`
	want := "merge " + droppedSeven(sh.own) + " is unchecked: neither parent is on main, and gh lists" +
		" https://github.com/o/r/pull/9 (open), https://github.com/o/r/pull/5 (closed) for its second parent " +
		droppedSeven(sh.p2) + "; of the PRs it is stacked on, " + droppedStackParentURL + "'s squash " +
		droppedSeven(sh.sq) + " does not hold f.txt as the merge brought it in\nexit 2"
	host := sh.gh(droppedStackQuote(droppedStackBody), sh.sq, listed)
	if got := sh.check(t, host, "--pr", droppedStackPR); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// If any of these reasons let the merge pass, or the stop named another reason, its case would
// differ. Each stop names the second parent and what gh lists for it. Only the stop of a stacked PR
// still open starts "stacked parent open: ", so on any other stop that start goes red.
func TestDroppedStackStops(t *testing.T) {
	sh := droppedStackBuild(t, "", false)
	body := droppedStackQuote(droppedStackBody)
	head := "merge " + droppedSeven(sh.own) + " is unchecked: neither parent is on main, and gh lists no PR for its second parent " +
		droppedSeven(sh.p2) + "; "
	notOn := sh.r.git("rev-parse", "kid") // a commit on no branch of main
	for _, tc := range []struct {
		name string
		host *droppedStackGh
		want string
	}{
		{"its squash is not on main", sh.gh(body, notOn, "[]"),
			"of the PRs it is stacked on, " + droppedStackParentURL + "'s squash " + droppedSeven(notOn) + " is not on main"},
		{"the body names no stacked PR", sh.gh(`null`, sh.sq, "[]"),
			"the body of " + droppedStackPR + " names no PR it is stacked on (no Merge after line)"},
	} {
		if got := sh.check(t, tc.host, "--pr", droppedStackPR); got != head+tc.want+"\nexit 2" {
			t.Errorf("%s: got\n%s\nwant\n%s", tc.name, got, head+tc.want+"\nexit 2")
		}
	}
	openWhy := "of the PRs it is stacked on, " + droppedStackParentURL + " has not merged (gh says open)"
	if got, want := sh.check(t, sh.gh(body, "", "[]"), "--pr", droppedStackPR), "stacked parent open: "+head+openWhy+"\nexit 2"; got != want {
		t.Errorf("the stacked PR is open: got\n%s\nwant\n%s", got, want)
	}
	noState := sh.gh(body, sh.sq, "[]")
	noState.answers["pr view "+droppedStackParentURL+" --json state,mergeCommit"] = droppedStackOut(`{}`)
	closed := sh.gh(body, sh.sq, "[]")
	closed.answers["pr view "+droppedStackParentURL+" --json state,mergeCommit"] = droppedStackOut(`{"state":"CLOSED","mergeCommit":null}`)
	const second = "https://github.com/o/r/pull/5" // a second stacked PR, merged off main while the first is open
	mixed := sh.gh(droppedStackQuote("Merge after "+droppedStackParentURL+" "+second), "", "[]")
	mixed.answers["pr view "+second+" --json state,mergeCommit"] = droppedStackOut(`{"state":"MERGED","mergeCommit":{"oid":"` + notOn + `"}}`)
	odd := "https://github.com/o$(x)/r/pull/6"
	oddHost := sh.gh(droppedStackQuote("Merge after "+odd), sh.sq, "[]")
	for _, tc := range []struct {
		name string
		host *droppedStackGh
		want string
	}{
		{"gh gives the stacked PR no state", noState, "of the PRs it is stacked on, gh gives no state for " + droppedStackParentURL},
		{"the stacked PR is closed unmerged", closed,
			"of the PRs it is stacked on, " + droppedStackParentURL + " has not merged (gh says closed)"},
		{"one stacked PR is open and one has merged", mixed,
			openWhy + "; " + second + "'s squash " + droppedSeven(notOn) + " is not on main"},
		{"a stacked PR's URL outside the --pr pattern", oddHost, "of the PRs it is stacked on, " + odd + " is not a PR URL the check reads"},
	} {
		if got := sh.check(t, tc.host, "--pr", droppedStackPR); got != head+tc.want+"\nexit 2" {
			t.Errorf("%s: got\n%s\nwant\n%s", tc.name, got, head+tc.want+"\nexit 2")
		}
	}
	if slices.ContainsFunc(oddHost.calls, func(c string) bool { return strings.Contains(c, odd) }) {
		t.Errorf("gh was asked about %s: %q", odd, oddHost.calls)
	}
	broken := sh.gh(body, sh.sq, "[]")
	delete(broken.answers, "pr view "+droppedStackPR+" --json body")
	delete(broken.answers, "api repos/o/r/commits/"+sh.p2+"/pulls?per_page=100")
	want := "merge " + droppedSeven(sh.own) + " is unchecked: neither parent is on main, and gh cannot list the PRs" +
		" that hold its second parent " + droppedSeven(sh.p2) + ": stub: no answer for gh api repos/o/r/commits/" + sh.p2 +
		"/pulls?per_page=100; gh cannot read the body of " + droppedStackPR + ": stub: no answer for gh pr view " +
		droppedStackPR + " --json body\nexit 2"
	if got := sh.check(t, broken, "--pr", droppedStackPR); got != want {
		t.Errorf("gh failing: got\n%s\nwant\n%s", got, want)
	}
}

// If merge's dropped hold took the stop of a stacked PR still open as a pass, a PR nobody could check
// would merge: the hold keeps it unchecked, with the check's own line as its why.
func TestDroppedStackOpenHolds(t *testing.T) {
	sh := droppedStackBuild(t, "", false)
	host := sh.gh(droppedStackQuote(droppedStackBody), "", "[]")
	head := strings.Repeat("a", 40)
	pr := DroppedHoldPR{Repo: "o/r", N: "7", Head: head, Base: "main", URL: droppedStackPR, Wait: "60", Story: "s"}
	got := DroppedHold(pr, DroppedHoldReads{
		Commits: func() (string, int) { return head + " 2\n", 0 },
		Check: func([]string) DroppedHoldRun {
			res, err := Dropped(DroppedDeps{Repo: git.Repo{}, Host: host, Parents: droppedStackParents},
				[]string{sh.r.dir, "main", "kid", "--pr", droppedStackPR})
			if err != nil {
				t.Fatalf("Dropped: %v", err)
			}
			return DroppedHoldRun{Stdout: strings.Join(res.Lines, "\n") + "\n", Exit: res.Code}
		},
	})
	if want := "stacked parent open: merge " + droppedSeven(sh.own) + " is unchecked: "; got.Kind != DroppedHoldUnchecked || !strings.HasPrefix(got.Text, want) {
		t.Errorf("got kind %d, text %q; want kind %d (unchecked), a text that starts %q", got.Kind, got.Text, DroppedHoldUnchecked, want)
	}
}

// If the check read gh without --pr, or its stop there changed, this would differ: with no PR to
// read, the merge stops as it did before the check could read gh.
func TestDroppedStackNoPR(t *testing.T) {
	sh := droppedStackBuild(t, "", false)
	host := sh.gh(droppedStackQuote(droppedStackBody), sh.sq, "[]")
	if got, want := sh.check(t, host), droppedStackedStop(sh.own)+"\nexit 2"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(host.calls) > 0 {
		t.Errorf("gh ran %q with no --pr", host.calls)
	}
}
