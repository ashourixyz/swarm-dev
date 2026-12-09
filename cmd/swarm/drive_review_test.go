package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// driveReviewStub is the bin/swarm.sh these tests run each form through: it logs each call, and a
// review removes the story's held record, as mark_review's pass does, unless bin/review-fails is there,
// when it exits 1. A grants prints bin/grants, or none when there is none, and exits 1 while
// bin/grants-fails is there.
const driveReviewStub = `#!/usr/bin/env bash
dir="$(dirname "$0")"
echo "$*" >> "$dir/log"
case "$1" in
  review)
    if [ -e "$dir/review-fails" ]; then exit 1; fi
    rm -f "$SWARM_PROJECT/.swarm/review-held/$2" ;;
  grants)
    if [ -e "$dir/grants-fails" ]; then exit 1; fi
    if [ -e "$dir/grants" ]; then cat "$dir/grants"; else echo none; fi ;;
esac
exit 0
`

// The held PR, the head its review passed and the head it moved to.
const (
	driveReviewURL   = "https://github.com/o/r/pull/9"
	driveReviewHead1 = "1111111111111111111111111111111111111111"
	driveReviewHead2 = "2222222222222222222222222222222222222222"
)

// driveReviewGh is a gh that answers the read of driveReviewURL with state ("" for OPEN), head and
// mergeable ("" for MERGEABLE), or fails it when head is "". It logs each call, and fails the test on
// any other.
type driveReviewGh struct {
	t                      *testing.T
	state, head, mergeable string
	calls                  *[]string
}

func (h driveReviewGh) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	if !slices.Equal(args, []string{"pr", "view", driveReviewURL, "--json", driveReviewFields, "--jq", driveReviewJq}) {
		h.t.Errorf("gh was run: %q", args)
		return iface.GhResult{Exit: 1}
	}
	if h.head == "" {
		return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502")}
	}
	state, mergeable := h.state, h.mergeable
	if state == "" {
		state = driveReviewOpen
	}
	if mergeable == "" {
		mergeable = drive.Mergeable
	}
	return iface.GhResult{Stdout: []byte(state + " " + h.head + " " + mergeable + "\n")}
}

// driveReviewFixture is a project whose story child is held by parent, with child's held record
// holding record, and parent's story file holding parent ("" leaves it off the board: done).
func driveReviewFixture(t *testing.T, record, parent string) driveFixture {
	t.Helper()
	files := map[string]string{
		"docs/stories/child.md":    "---\nstatus: blocked\ndepends_on: [parent]\nheld_by: parent\nkind: code\n---\n\n# child\n",
		".swarm/review-held/child": record,
	}
	if parent != "" {
		files["docs/stories/parent.md"] = parent
	}
	f := newDriveFixture(t, files)
	if err := os.WriteFile(filepath.Join(f.home, "bin", "swarm.sh"), []byte(driveReviewStub), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// driveReviewRecord is child's held record on head driveReviewHead1.
func driveReviewRecord(t *testing.T) string {
	t.Helper()
	text, err := review.Held("child", driveReviewURL, driveReviewHead1, "parent")
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// driveReviewTick runs one tick with gh reading the PR open on head, and gives what it left and the
// gh calls.
func driveReviewTick(f driveFixture, head string) (driveRun, []string) {
	f.t.Helper()
	return driveReviewTickOn(f, driveReviewGh{t: f.t, head: head})
}

// driveReviewTickOn runs one tick with gh as h, and the frame's settings and the merge setting merge
// ("" for none).
func driveReviewTickOn(f driveFixture, h driveReviewGh) (driveRun, []string) {
	f.t.Helper()
	return driveReviewTickMerge(f, h, "")
}

// driveReviewTickMerge runs one tick with gh as h and the merge setting merge, unless that is "".
func driveReviewTickMerge(f driveFixture, h driveReviewGh, merge string) (driveRun, []string) {
	f.t.Helper()
	var out, errs bytes.Buffer
	var calls []string
	h.calls = &calls
	fr := f.frame()
	if merge != "" {
		fr.settings = append(fr.settings, setting{key: mergeSetting, value: merge})
	}
	c := &call{args: []string{driveTickArg}, stdout: &out, stderr: &errs, frame: fr, store: store.Files{}}
	code := driveCmd(c, h, stallsRepo{}, driveHerdr{})
	return driveRun{code: code, stdout: out.String(), stderr: errs.String()}, calls
}

// driveReviewLines are the lines of out that start with prefix.
func driveReviewLines(out, prefix string) []string {
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) {
			got = append(got, l)
		}
	}
	return got
}

// driveReviewKept fails the test when child's held record is gone.
func driveReviewKept(t *testing.T, f driveFixture) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.proj, ".swarm", "review-held", "child")); err != nil {
		t.Errorf("the held record is gone: %v", err)
	}
}

// If the drive stops reading the held records, reads the parents' state wrong, records the pass on
// another head, or records it again once the pass removed the record, the lead must record a held
// pass by hand, or one is recorded twice.
func TestDriveReviewPassOnce(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	r, calls := driveReviewTick(f, driveReviewHead1)
	want := []string{"drive: review child --head " + driveReviewHead1 + " " + driveReviewURL}
	if got := driveReviewLines(r.stdout, "drive: review"); !slices.Equal(got, want) || len(driveReviewLines(r.stdout, "need:")) != 0 {
		t.Errorf("a cleared hold on its head: stdout\n%s\nstderr %q; want %q and no need line", r.stdout, r.stderr, want)
	}
	if !slices.Contains(f.log(), "review child --head "+driveReviewHead1+" "+driveReviewURL) {
		t.Errorf("the review form did not run: %q", f.log())
	}
	if len(calls) != 1 {
		t.Errorf("gh calls %q, want one head read", calls)
	}
	drivePinAfter(t, 11*time.Minute)
	r, calls = driveReviewTick(f, driveReviewHead1)
	if got := driveReviewLines(r.stdout, "drive: review"); len(got) != 0 || len(calls) != 0 {
		t.Errorf("the next tick, its record gone: reviews %q, gh calls %q; want neither", got, calls)
	}
}

// If the drive recorded a pass while a parent is still open, the review would hand the child over
// before its parent; if it read gh or dropped the record then, the hold would cost a gh call a tick
// or be lost.
func TestDriveReviewParentOpen(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "---\nstatus: review\nkind: code\n---\n\n# parent\n")
	r, calls := driveReviewTick(f, driveReviewHead2)
	if r.code != 0 || len(driveReviewLines(r.stdout, "drive: review")) != 0 || len(driveReviewLines(r.stdout, "need:")) != 0 {
		t.Errorf("a hold not cleared: exit %d, stdout\n%s\nwant exit 0, no review and no need line", r.code, r.stdout)
	}
	if len(calls) != 0 {
		t.Errorf("gh calls %q for a hold not cleared, want none", calls)
	}
	driveReviewKept(t, f)
}

// If the drive recorded a pass on a head that moved, an unreviewed push would be handed over; if it
// said nothing, the review agent would never look at the new head.
func TestDriveReviewHeadMoved(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "---\nstatus: done\n---\n\n# parent\n")
	r, _ := driveReviewTick(f, driveReviewHead2)
	want := []string{"need: review: child's held pass was on " + driveReviewHead1 + ", but its head is now " +
		driveReviewHead2 + " (" + driveReviewURL + ")"}
	if got := driveReviewLines(r.stdout, "need:"); r.code != driveNeedExit || !slices.Equal(got, want) ||
		len(driveReviewLines(r.stdout, "drive: review")) != 0 {
		t.Errorf("a moved head: exit %d, stdout\n%s\nwant exit %d, %q and no review", r.code, r.stdout, driveNeedExit, want)
	}
	driveReviewKept(t, f)
}

// If a failed head read gave a need line, a gh outage would page the lead; if it gave a review, the
// pass would be recorded on a head nobody read.
func TestDriveReviewReadFails(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	r, calls := driveReviewTick(f, "")
	if r.code != 0 || len(driveReviewLines(r.stdout, "drive: review")) != 0 || len(driveReviewLines(r.stdout, "need:")) != 0 {
		t.Errorf("a failed head read: exit %d, stdout\n%s\nwant exit 0, no review and no need line", r.code, r.stdout)
	}
	if len(calls) != 1 || !strings.Contains(r.stderr, "the head of "+driveReviewURL+" could not be read") {
		t.Errorf("gh calls %q, stderr %q; want one read and its warning", calls, r.stderr)
	}
	driveReviewKept(t, f)
}

// If the drive took a record with no head, it would record a pass on a head it guessed; if it
// skipped one silently, the lead would never learn the record is broken.
func TestDriveReviewNoHeadRefused(t *testing.T) {
	text := strings.Replace(driveReviewRecord(t), "head: "+driveReviewHead1+"\n", "", 1)
	f := driveReviewFixture(t, text, "")
	r, calls := driveReviewTick(f, driveReviewHead1)
	path := filepath.Join(f.proj, ".swarm", "review-held", "child")
	need := driveReviewLines(r.stdout, "need: review: the held record "+path+" does not parse (")
	if r.code != driveNeedExit || len(need) != 1 || len(driveReviewLines(r.stdout, "drive: review")) != 0 || len(calls) != 0 {
		t.Errorf("a record with no head: exit %d, stdout\n%s\ngh calls %q; want exit %d, its need line, no review and no gh call",
			r.code, r.stdout, calls, driveNeedExit)
	}
}

// If the drive recorded the held pass of a PR that was closed or merged, review would move its story
// back to review; if it skipped one silently, the record would sit there for good.
func TestDriveReviewPRNotOpen(t *testing.T) {
	for _, state := range []string{"CLOSED", "MERGED"} {
		f := driveReviewFixture(t, driveReviewRecord(t), "")
		r, _ := driveReviewTickOn(f, driveReviewGh{t: t, state: state, head: driveReviewHead1})
		path := filepath.Join(f.proj, ".swarm", "review-held", "child")
		want := []string{"need: review: child's held PR " + driveReviewURL + " is " + strings.ToLower(state) +
			", so no pass is recorded from " + path + ": remove it"}
		if got := driveReviewLines(r.stdout, "need:"); r.code != driveNeedExit || !slices.Equal(got, want) ||
			len(driveReviewLines(r.stdout, "drive: review")) != 0 {
			t.Errorf("a %s PR: exit %d, stdout\n%s\nwant exit %d, %q and no review", state, r.code, r.stdout, driveNeedExit, want)
		}
		driveReviewKept(t, f)
	}
}

// driveReviewTouch makes bin/<name> in the fixture's plugin root hold text.
func driveReviewTouch(t *testing.T, f driveFixture, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.home, "bin", name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// driveReviewRoutine are the forms a first tick runs whatever the board holds, and the grants read.
var driveReviewRoutine = []string{"reconcile", "unblock", "tidy", driveGrantsForm}

// driveReviewForms are the forms the stub logged, less driveReviewRoutine, so a review round started
// anew (review-agent, tell) shows among them.
func driveReviewForms(f driveFixture) []string {
	var out []string
	for _, l := range f.log() {
		if name, _, _ := strings.Cut(l, " "); l != "" && !slices.Contains(driveReviewRoutine, name) {
			out = append(out, l)
		}
	}
	return out
}

// driveReviewSteps are out's drive: lines, less the tidy a first tick runs.
func driveReviewSteps(out string) []string {
	var got []string
	for _, l := range driveReviewLines(out, "drive: ") {
		if !strings.HasPrefix(l, "drive: tidy") {
			got = append(got, l)
		}
	}
	return got
}

// The review and the merge of child's held pass on its recorded head, as the drive runs them.
var (
	driveReviewForm = "review child --head " + driveReviewHead1 + " " + driveReviewURL
	driveMergeForm  = "merge --head " + driveReviewHead1 + " " + driveReviewURL
)

// If the drive stops merging a held pass the swarm merges once its parent merged, its PR sits in
// review until the lead merges it by hand; if it merged before the review, merge would meet a story
// not in review; if it merged on another head, an unreviewed push would merge; if it started a new
// review round, a passed head would be reviewed again.
func TestDriveHeldPassMerges(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	r, _ := driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1}, driveMergeAgent)
	want := []string{"drive: " + driveReviewForm, "drive: " + driveMergeForm}
	if got := driveReviewSteps(r.stdout); r.code != 0 || !slices.Equal(got, want) {
		t.Errorf("merge = agent, a clean held pass: exit %d, stdout\n%s\nstderr %q; want exit 0 and %q", r.code, r.stdout, r.stderr, want)
	}
	if got := driveReviewForms(f); !slices.Equal(got, []string{driveReviewForm, driveMergeForm}) {
		t.Errorf("forms run %q, want the review then the merge and nothing else", got)
	}
}

// If the drive merged under merge = human with no merge grant, it would take the user's merge; if it
// stopped merging where the HLD over the story grants merge, that PR would sit unmerged; if it took a
// failed grants read as no grant, the pass would be handed to the user for good, and as a grant, the
// merge would go ahead unchecked.
func TestDriveHeldPassGrant(t *testing.T) {
	for _, c := range []struct {
		name, grants string
		want         []string
	}{
		{"no HLD", "", []string{driveReviewForm}},
		{"an HLD that grants no merge", "docs/hld/h.md\nepics\nstories\n", []string{driveReviewForm}},
		{"an HLD that grants merge", "docs/hld/h.md\nepics\nmerge\n", []string{driveReviewForm, driveMergeForm}},
	} {
		f := driveReviewFixture(t, driveReviewRecord(t), "")
		if c.grants != "" {
			driveReviewTouch(t, f, "grants", c.grants)
		}
		r, _ := driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1}, "human")
		if got := driveReviewForms(f); r.code != 0 || !slices.Equal(got, c.want) {
			t.Errorf("merge = human, %s: exit %d, forms %q, stdout\n%s\nwant exit 0 and %q", c.name, r.code, got, r.stdout, c.want)
		}
	}
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	driveReviewTouch(t, f, "grants-fails", "")
	r, _ := driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1}, "human")
	if got := driveReviewForms(f); r.code != 0 || len(got) != 0 || !strings.Contains(r.stderr, "swarm.sh grants child failed (exit 1)") {
		t.Errorf("a failed grants read: exit %d, forms %q, stderr %q; want exit 0, no form and its warning", r.code, got, r.stderr)
	}
	driveReviewKept(t, f)
}

// If the drive merged a held pass that conflicts with its base, the merge would fail; if it reviewed
// one GitHub has not read yet, its record would go and no later tick would merge it.
func TestDriveHeldPassNotClean(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	r, _ := driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1, mergeable: "CONFLICTING"}, driveMergeAgent)
	if got := driveReviewForms(f); r.code != 0 || !slices.Equal(got, []string{driveReviewForm}) {
		t.Errorf("a conflicting held pass: exit %d, forms %q; want the review alone", r.code, got)
	}
	f = driveReviewFixture(t, driveReviewRecord(t), "")
	r, _ = driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1, mergeable: drive.MergeableUnknown}, driveMergeAgent)
	if got := driveReviewForms(f); r.code != 0 || len(got) != 0 {
		t.Errorf("a held pass GitHub has not read: exit %d, forms %q; want none", r.code, got)
	}
	driveReviewKept(t, f)
}

// If the drive merged after the held pass's review failed, swarm.sh merge would meet a story not in
// review; if it skipped the merge silently, the lead would not know why the PR sat.
func TestDriveHeldPassReviewFails(t *testing.T) {
	f := driveReviewFixture(t, driveReviewRecord(t), "")
	driveReviewTouch(t, f, "review-fails", "")
	r, _ := driveReviewTickMerge(f, driveReviewGh{t: t, head: driveReviewHead1}, driveMergeAgent)
	want := []string{"drive: " + driveReviewForm + " failed (exit 1)", "drive: " + driveMergeForm + " not run (the review before it failed)"}
	if got := driveReviewSteps(r.stdout); !slices.Equal(got, want) {
		t.Errorf("a failed review: stdout\n%s\nwant %q", r.stdout, want)
	}
	if got := driveReviewForms(f); !slices.Equal(got, []string{driveReviewForm}) {
		t.Errorf("forms run %q, want the review alone", got)
	}
	driveReviewKept(t, f)
}
