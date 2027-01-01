package next

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const waitageTestURL = "https://github.com/o/r/pull/"

// waitageTestBoard is a project in a real temp git repo with its board in docs/. Each commit is at hour
// tick after releaseTestEpoch, and now is hour 1000.
type waitageTestBoard struct {
	*releaseTestRepo
	ages WaitAges
	repo *waitageTestRepo
}

// waitageTestRepo is the git adapter, its runs counted and what they printed kept, or fail's answer.
type waitageTestRepo struct {
	git.Repo
	runs int
	out  string
	fail *iface.GitResult
}

func (r *waitageTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.runs++
	if r.fail != nil {
		return *r.fail, nil
	}
	got, err := r.Repo.Run(call)
	r.out += got.Stdout
	return got, err
}

func waitageTestHour(h int) time.Time { return time.Unix(releaseTestEpoch+int64(h)*3600, 0) }

func waitageTestNew(t *testing.T) *waitageTestBoard {
	t.Helper()
	releaseTestUnsetGit(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := t.TempDir()
	b := &waitageTestBoard{
		releaseTestRepo: &releaseTestRepo{t: t, dir: dir, board: dir + "/docs", env: releaseTestEnv(os.DevNull)},
		repo:            &waitageTestRepo{},
	}
	b.ages = WaitAges{Reader: frontmatter.Reader{Store: store.Files{}, Board: b.board, ProjectDir: dir},
		Repo: b.repo, Bound: time.Minute, Now: waitageTestHour(1000)}
	b.git("init", "-q", "-b", releaseTestBase)
	b.write(dir+"/.gitignore", ".swarm/\n")
	return b
}

// at commits every change at hour h.
func (b *waitageTestBoard) at(h int) {
	b.t.Helper()
	b.tick = h*3600 - 1 // commit adds the second
	b.commit()
}

func (b *waitageTestBoard) item(name, text string) string {
	b.t.Helper()
	f := b.board + "/" + name + ".md"
	b.write(f, text)
	return f
}

func (b *waitageTestBoard) state(slug, text string) {
	b.t.Helper()
	b.write(b.dir+"/.swarm/board-state/stories/"+slug, text)
}

// events writes events.tsv from rows of an hour, a command, a target and an outcome.
func (b *waitageTestBoard) events(rows ...[4]string) {
	b.t.Helper()
	text := ""
	for _, r := range rows {
		h, err := strconv.Atoi(r[0])
		if err != nil {
			b.t.Fatal(err)
		}
		text += waitageTestHour(h).UTC().Format(time.RFC3339) + "\t" + r[1] + "\t" + r[2] + "\tw1:p1\t" + r[3] + " ~~ version=1\n"
	}
	b.write(b.dir+"/.swarm/events.tsv", text)
}

// waitageTestIs fails unless got is hour want, or not known for a want of 0.
func waitageTestIs(t *testing.T, what string, got time.Time, want int) {
	t.Helper()
	wanted := time.Time{}
	if want != 0 {
		wanted = waitageTestHour(want)
	}
	if !got.Equal(wanted) {
		t.Errorf("%s waits since %v, want %v", what, got, wanted)
	}
}

// Each PR's age is the wait it is in now. If a hold the PR's head has passed still counted, a live hold
// lost to a review, or an older of a review and a kept line won, its case goes red.
func TestWaitAgePRs(t *testing.T) {
	b := waitageTestNew(t)
	u := func(n int) string { return waitageTestURL + strconv.Itoa(n) }
	epoch := func(h int) string { return strconv.FormatInt(waitageTestHour(h).Unix(), 10) }
	b.item("stories/a", "---\nstatus: review\n---\n")
	b.state("a", "protected: "+u(1)+" aaaa "+epoch(10)+" bin/x.sh | "+u(2)+" bbbb "+epoch(10)+" hooks/y.sh | "+
		u(8)+" cccc soon bin/z.sh\n")
	b.write(b.dir+"/held", u(2)+" new2 "+epoch(15)+"\n") // PR 2 has a newer head than its hold's
	b.events(
		[4]string{"20", "review", "a", "ok (" + u(1) + " " + u(2) + ")"},
		[4]string{"30", "review", "a", "ok (" + u(3) + ")"},
		[4]string{"31", "kept", "a", "ok (" + u(3) + "; not green, not reviewed)"},
		[4]string{"32", "kept", "a", "ok (" + u(4) + "; not reviewed)"},
		[4]string{"33", "review", "a", "ok (" + u(4) + ")"},
		[4]string{"34", "review", "a", "review: the head of " + u(4) + " moved"},
		[4]string{"40", "merge", u(5), "held: " + u(5) + " costs money; the user merges it"},
		[4]string{"41", "merge", u(4), "held: release freeze"},
		[4]string{"42", "merge", u(6), "ok"},
		[4]string{"2000", "review", "a", "ok (" + u(7) + ")"},
		[4]string{"43", "review", "a", "ok (" + u(8) + ")"},
	)
	holds, err := ProtectedHolds(ProtectedHoldsDeps{Store: store.Files{}, Board: b.board, ProjectDir: b.dir, Held: b.dir + "/held"}, false)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		pr   int
		want int
	}{
		{"a held PR reviewed after its hold", 1, 10},
		{"a hold a newer head has passed, then a review", 2, 20},
		{"reviewed then kept", 3, 31},
		{"kept then reviewed, then a review refused and a merge held", 4, 33},
		{"a held merge alone", 5, 40},
		{"a merge line that is no hold", 6, 0},
		{"a review dated after now", 7, 0},
		{"a hold whose time cannot be read, then a review", 8, 0},
		{"no record", 9, 0},
	}
	var urls []string
	for _, c := range cases {
		urls = append(urls, u(c.pr))
	}
	got, err := b.ages.PRs(urls, holds)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		waitageTestIs(t, c.name, got[u(c.pr)], c.want)
	}
}

// PRs 33 and 333 each get their own time. If a URL were matched by its prefix, 33 would take 333's.
func TestWaitAgePRWholeURL(t *testing.T) {
	b := waitageTestNew(t)
	b.events([4]string{"5", "review", "a", "ok (" + waitageTestURL + "33)"}, [4]string{"6", "review", "b", "ok (" + waitageTestURL + "333)"})
	got, err := b.ages.PRs([]string{waitageTestURL + "33", waitageTestURL + "333"}, "")
	if err != nil {
		t.Fatal(err)
	}
	waitageTestIs(t, "PR 33", got[waitageTestURL+"33"], 5)
	waitageTestIs(t, "PR 333", got[waitageTestURL+"333"], 6)
}

// An item waits since the commit that changed its status: a later edit of its body, one that adds a
// status: line in a fence too, moves nothing, and one log that reads no body-only commit gives them
// all. Without -G the log holds the body edit; without the front matter's compare the fence moves it.
func TestWaitAgeItemsStatusCommit(t *testing.T) {
	b := waitageTestNew(t)
	s := b.item("stories/s", "---\nkind: lead\nstatus: blocked\n---\n\nbody\n")
	e := b.item("epics/e", "---\nstatus: later\n---\n")
	m := b.item("epics/m", "---\nstatus: later\n---\nmoved, never changed\n")
	h := b.item("hld/h", "---\nstatus: draft\n---\n")
	b.at(1)
	b.item("stories/s", "---\nkind: lead\nstatus: ready\n---\n\nbody\n")
	b.at(2)
	b.item("stories/s", "---\nkind: lead\nstatus: ready\n---\n\nonly the body\n")
	b.at(3)
	b.item("stories/s", "---\nkind: lead\nstatus: ready\n---\n\n```\nstatus: done\nkind: code\n```\n")
	b.at(4)
	b.git("mv", e, b.board+"/epics/e2.md")
	b.git("mv", m, b.board+"/epics/m2.md")
	b.at(5)
	b.item("epics/e2", "---\nstatus: draft\n---\n")
	b.at(6)
	e2, m2 := b.board+"/epics/e2.md", b.board+"/epics/m2.md"
	uncommitted := b.item("stories/new", "---\nstatus: ready\n---\n")
	got, err := b.ages.Items([]string{s, e2, m2, h, uncommitted})
	if err != nil {
		t.Fatal(err)
	}
	waitageTestIs(t, "the story", got[s], 2)
	waitageTestIs(t, "an epic moved, then changed", got[e2], 6)
	waitageTestIs(t, "an epic only moved", got[m2], 5)
	waitageTestIs(t, "the HLD", got[h], 1)
	waitageTestIs(t, "a file with no commit", got[uncommitted], 0)
	if strings.Contains(b.repo.out, "+only the body") {
		t.Error("the log holds a commit that changed only a body")
	}
}

// A new story that is not committed has no age, though a story of its name, status and kind was
// committed and then deleted, or moved away. If the log left deletions out, the old story's age would
// be given for the new one.
func TestWaitAgeItemsReusedName(t *testing.T) {
	b := waitageTestNew(t)
	const text = "---\nkind: lead\nstatus: ready\n---\n"
	deleted, moved := b.item("stories/deleted", text+"one\n"), b.item("stories/moved", text+"two\n")
	b.at(1)
	b.git("rm", "-q", deleted)
	b.git("mv", moved, b.board+"/stories/other.md")
	b.at(2)
	b.item("stories/deleted", text)
	b.item("stories/moved", text)
	got, err := b.ages.Items([]string{deleted, moved})
	if err != nil {
		t.Fatal(err)
	}
	waitageTestIs(t, "a story under a deleted one's name", got[deleted], 0)
	waitageTestIs(t, "a story under a moved one's name", got[moved], 0)
}

// A board of 20 items is one git run. If each item were read on its own it would be 20.
func TestWaitAgeItemsOneGit(t *testing.T) {
	b := waitageTestNew(t)
	var files []string
	for i := range 20 {
		files = append(files, b.item("stories/s"+strconv.Itoa(i), "---\nstatus: later\n---\nitem "+strconv.Itoa(i)+"\n"))
		b.at(i + 1)
	}
	got, err := b.ages.Items(files)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range files {
		waitageTestIs(t, filepath.Base(f), got[f], i+1)
	}
	if b.repo.runs != 1 {
		t.Errorf("git ran %d times for 20 items, want 1", b.repo.runs)
	}
}

// A git that fails or is cut gives no age and says why; a board in no repository gives none and no
// error. If a failed read's output, or an empty one, were read as an answer, this goes red.
func TestWaitAgeGitFails(t *testing.T) {
	b := waitageTestNew(t)
	s := b.item("stories/s", "---\nstatus: later\n---\n")
	b.at(1)
	log := "\x00" + strconv.FormatInt(waitageTestHour(1).Unix(), 10) + "\n\n+++ stories/s.md\n@@ -0,0 +1,3 @@\n+---\n+status: later\n+---\n"
	ref := waitageOrigin + "story/s " + strconv.FormatInt(waitageTestHour(1).Unix(), 10) + "\n"
	for _, c := range []struct {
		name string
		git  iface.GitResult
		err  string
	}{
		{"failed", iface.GitResult{Code: 128, Stdout: log + ref, Stderr: "fatal: bad object\n"}, "git exited 128: fatal: bad object"},
		{"cut", iface.GitResult{Code: -9, Stdout: log + ref, TimedOut: true}, "did not end within 1m0s"},
		{"no commit yet", iface.GitResult{Code: 128, Stderr: "fatal: your current branch 'main' does not have any commits yet\n"}, ""},
		{"in no repository", iface.GitResult{Code: 128, Stderr: "fatal: not a git repository (or any parent)\n"}, ""},
	} {
		b.repo.fail = &c.git
		items, itemsErr := b.ages.Items([]string{s})
		refs, refsErr := b.ages.Branches([]string{"story/s"})
		waitageTestIs(t, c.name+": the item", items[s], 0)
		waitageTestIs(t, c.name+": the branch", refs["story/s"], 0)
		for _, err := range []error{itemsErr, refsErr} {
			if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
			}
		}
		if got := WaitAgeWords(items[s], b.ages.Now); got != "age not known" {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// A ready story waits since the unblock line that readied it, when that is later than its commits and
// nothing moved the story after it. A status or kind that no commit or line dates is not known: if the
// last status commit were given in its place, its case goes red.
func TestWaitAgeItemsNotCommitted(t *testing.T) {
	b := waitageTestNew(t)
	const blocked, ready = "---\nkind: lead\nstatus: blocked\n---\n", "---\nkind: lead\nstatus: ready\n---\n"
	const unblocked = "status: ready\nstatus@base: blocked\n"
	names := []string{"unblocked", "unblocked-early", "reopened", "escalated", "edited", "no-line", "kind-later",
		"kind-then-unblocked", "kind-edited", "held-back"}
	files := map[string]string{}
	for _, n := range names {
		files[n] = b.item("stories/"+n, blocked+n+"\n")
	}
	const code = "---\nkind: code\nstatus: blocked\n---\n"
	b.item("stories/kind-later", code)
	b.item("stories/kind-then-unblocked", code)
	b.item("stories/escalated", code)
	b.at(10)
	b.item("stories/kind-later", blocked)
	b.item("stories/kind-then-unblocked", blocked)
	b.at(20)
	b.item("stories/edited", ready)
	b.item("stories/kind-edited", "---\nkind: docs\nstatus: blocked\n---\n")
	for _, n := range []string{"unblocked", "unblocked-early", "reopened", "no-line", "kind-then-unblocked"} {
		b.state(n, unblocked)
	}
	b.state("escalated", unblocked+"kind: lead\nkind@base: code\n")
	b.events(
		[4]string{"5", "unblock", "unblocked-early", "ok"},
		[4]string{"30", "unblock", "unblocked", "ok"},
		[4]string{"30", "unblock", "reopened", "ok"},
		[4]string{"31", "reconcile", "reopened", "ok (reopened)"},
		[4]string{"31", "reconcile", "unblocked", "reconcile: GitHub refused a read"},
		[4]string{"30", "unblock", "escalated", "ok"},
		[4]string{"30", "unblock", "kind-then-unblocked", "ok"},
		[4]string{"30", "unblock", "held-back", "ok"},
		[4]string{"31", "review", "held-back", "held: held-back waits for p to merge"},
	)
	var all []string
	for _, n := range names {
		all = append(all, files[n])
	}
	got, err := b.ages.Items(all)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"unblocked": 30, "kind-then-unblocked": 30} // every other one is not known
	for _, n := range names {
		waitageTestIs(t, n, got[files[n]], want[n])
	}
}

// Three branches' refs on origin are read in one git run, each with its own commit time, and one with
// no ref there is not known. If each were read alone, or a name matched another under it, it goes red.
func TestWaitAgeBranches(t *testing.T) {
	b := waitageTestNew(t)
	names := []string{"board/plan-h", "board/finish-h", "release/v1.2.3"}
	for i, n := range names {
		b.write(b.dir+"/f", n)
		b.at(i + 1)
		b.git("update-ref", waitageOrigin+n, "HEAD")
	}
	b.git("update-ref", waitageOrigin+"board/gone/below", "HEAD")
	got, err := b.ages.Branches(append(names, "board/gone"))
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		waitageTestIs(t, n, got[n], i+1)
	}
	waitageTestIs(t, "a branch with no ref", got["board/gone"], 0)
	if b.repo.runs != 1 {
		t.Errorf("git ran %d times for %d branches, want 1", b.repo.runs, len(names))
	}
}

// An age reads in one unit, rounded down, and a time nobody recorded is never 0 or empty.
func TestWaitAgeWords(t *testing.T) {
	now := waitageTestHour(1000)
	for _, c := range []struct {
		since time.Time
		want  string
	}{
		{now, "1 min"},
		{now.Add(-12*time.Minute - 59*time.Second), "12 min"},
		{now.Add(-59 * time.Minute), "59 min"},
		{now.Add(-time.Hour), "1 h"},
		{now.Add(-3*time.Hour - 50*time.Minute), "3 h"},
		{now.Add(-24 * time.Hour), "1 d"},
		{now.Add(-71 * time.Hour), "2 d"},
		{now.Add(time.Second), "age not known"},
		{time.Time{}, "age not known"},
	} {
		if got := WaitAgeWords(c.since, now); got != c.want {
			t.Errorf("WaitAgeWords(%v before now) = %q, want %q", now.Sub(c.since), got, c.want)
		}
	}
}
