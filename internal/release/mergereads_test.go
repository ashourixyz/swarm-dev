package release

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// mergereadsJSON holds the cases of Base, QueueEmpty and Parent, each want recorded from
// bin/lib/merge.sh's release_base, release_queue_empty and release_parent under bash 3.2, with a fake
// gh that writes the case's stdout, then its stderr, and exits with its exit, on the fixture
// mergereadsBuild makes. It keeps that fixture's commit SHAs in the recording run: a fixture that no
// longer builds the same commits fails before any case runs.
const mergereadsJSON = "testdata/mergereads.json"

// mergereadsFixtureEnv, when set, names a folder TestMergereads builds the fixture in and keeps, with
// its SHAs in shas.tsv there, for the recording run: it then checks nothing.
const mergereadsFixtureEnv = "MERGEREADS_FIXTURE"

// The reads a case runs, and what its fetch does.
const (
	mergereadsBase   = "base"
	mergereadsQueue  = "queue"
	mergereadsParent = "parent"

	mergereadsFetchReal = "real" // fetches origin's branch into origin/<branch>
	mergereadsFetchOK   = "ok"   // fetches nothing, and succeeds
	mergereadsFetchFail = "fail" // fetches nothing, and fails
)

type mergereadsCase struct {
	Name    string `json:"name"`
	Read    string `json:"read"`
	Fetch   string `json:"fetch,omitempty"`
	Repo    string `json:"repo,omitempty"`
	Base    string `json:"base"`
	PR      string `json:"pr,omitempty"`
	Command string `json:"command,omitempty"`
	Merge   string `json:"merge,omitempty"`
	// Checked is the fixture commit RELEASE_BASE is.
	Checked string `json:"checked,omitempty"`
	// Stdout, Stderr and Exit are the fake gh's answer; each @<name>@ in Stdout is that fixture
	// commit's SHA.
	Stdout string `json:"stdout,omitempty"`
	Stderr string `json:"stderr,omitempty"`
	Exit   int    `json:"exit,omitempty"`
	// Want is Base's commit, QueueEmpty's refusal or Parent's why, "" for none; WantOK is Base's ok.
	Want   string `json:"want"`
	WantOK bool   `json:"want_ok,omitempty"`
	// WantGh is gh's args as bash ran it, and WantFetch each branch fetch_branch was given.
	WantGh    []string `json:"want_gh"`
	WantFetch []string `json:"want_fetch"`
}

type mergereadsData struct {
	Commits map[string]string `json:"commits"`
	Cases   []mergereadsCase  `json:"cases"`
}

// mergereadsRead reads mergereadsJSON, failing the test when it has no cases or commits.
func mergereadsRead(t *testing.T) mergereadsData {
	t.Helper()
	b, err := os.ReadFile(mergereadsJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d mergereadsData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", mergereadsJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", mergereadsJSON, len(d.Cases), len(d.Commits))
	}
	return d
}

// mergereadsBuild makes the fixture under root: the project's clone at root/proj with main at a, b, c
// and d, pushed to a bare origin beside it.
func mergereadsBuild(t *testing.T, root string) *nonfixRulesRepo {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := nonfixRulesEnv(cfg)
	origin := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "origin.git"), env: env}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: env, shas: map[string]string{}}
	for _, r := range []*nonfixRulesRepo{origin, f} {
		if err := os.MkdirAll(r.dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	origin.git("init", "-q", "--bare")
	f.git("init", "-q")
	for _, name := range []string{"a", "b", "c", "d"} {
		f.write("f", name+"\n")
		f.commit(name)
	}
	f.git("remote", "add", "origin", origin.dir)
	f.git("push", "-q", "origin", "main")
	return f
}

// mergereadsStale sets the clone's origin/main back to a, as before each case of the recording run, so
// a fetch that runs moves it and one that does not leaves it.
func mergereadsStale(f *nonfixRulesRepo) {
	f.git("update-ref", "refs/remotes/origin/main", f.shas["a"])
}

// mergereadsHost is the fake gh: it answers with the case's stdout, stderr and exit, or is cut, or
// cannot start. It keeps each call's args and the time left on its context's deadline.
type mergereadsHost struct {
	r     iface.GhResult
	calls *[][]string
	left  *[]time.Duration
}

func (h mergereadsHost) Run(ctx context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, slices.Clone(args))
	left := time.Duration(-1)
	if dl, ok := ctx.Deadline(); ok {
		left = time.Until(dl)
	}
	*h.left = append(*h.left, left)
	return h.r
}

// mergereadsRun is one case's run: its Deps over the fixture, the fake gh and a fetch that does what
// the case says, and what each was given.
type mergereadsRun struct {
	d       Deps
	fetch   func(string) bool
	git     []iface.GitCall
	gh      [][]string
	left    []time.Duration
	fetched []string
	// fetchAfter is how many git calls had run when fetch was first called, -1 for no call.
	fetchAfter int
}

func mergereadsNew(f *nonfixRulesRepo, fetch string, gh iface.GhResult) *mergereadsRun {
	r := &mergereadsRun{fetchAfter: -1}
	r.d = Deps{Repo: tagCallRepo{calls: &r.git}, Host: mergereadsHost{r: gh, calls: &r.gh, left: &r.left}, ProjectDir: f.dir}
	r.fetch = func(branch string) bool {
		if r.fetchAfter < 0 {
			r.fetchAfter = len(r.git)
		}
		r.fetched = append(r.fetched, branch)
		switch fetch {
		case mergereadsFetchReal:
			f.git("fetch", "-q", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
			return true
		case mergereadsFetchOK:
			return true
		case mergereadsFetchFail:
			return false
		}
		panic("no fetch " + fetch)
	}
	return r
}

// check fails t when gh ran with other args than want, or past bound, or a fetch came after a git call
// or for other branches than wantFetch, or a git call ran outside the project or past gitBound.
func (r *mergereadsRun) check(t *testing.T, name string, want, wantFetch []string, bound time.Duration) {
	t.Helper()
	switch {
	case want == nil && len(r.gh) != 0:
		t.Errorf("case %s: gh ran %q; want no gh", name, r.gh)
	case want != nil && (len(r.gh) != 1 || !slices.Equal(r.gh[0], want)):
		t.Errorf("case %s: gh ran %q; want once with %q", name, r.gh, want)
	case want != nil && (r.left[0] <= bound-time.Second || r.left[0] > bound):
		t.Errorf("case %s: gh had %v left; want %v", name, r.left[0], bound)
	}
	if !slices.Equal(r.fetched, wantFetch) {
		t.Errorf("case %s: fetched %q; want %q", name, r.fetched, wantFetch)
	}
	if r.fetchAfter > 0 {
		t.Errorf("case %s: the fetch came after %d git calls; want it first", name, r.fetchAfter)
	}
	tagCheckCalls(t, name, r.d.ProjectDir, r.git)
}

// mergereadsRecordFixture builds the fixture in root and keeps it, for the recording run, with
// shas.tsv: each commit's name and SHA, a tab between, oldest first.
func mergereadsRecordFixture(t *testing.T, root string) {
	t.Helper()
	f := mergereadsBuild(t, root)
	var b strings.Builder
	for _, n := range f.order {
		b.WriteString(n + "\t" + f.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMergereads runs Base, QueueEmpty and Parent over every recorded case, each answer as bash gave
// it, with gh's args as bash ran it and bounded, and fetch given the base before any git call.
// Base: fetched, the fetch failing, rev-parse failing. QueueEmpty: the queue empty, holding only the
// PR, holding two others, 101 entries, no queue on the base, gh failing with a body and an error, gh
// exiting 0 with a stderr warning or a blank line, a number that is no int, a bool number. Parent:
// equal, another commit (named), the fetch failing while git still reads them, git log naming none
// or failing (the range), and the unreadable parents. It goes red when the totalCount is ignored,
// the parent is compared with the merge commit, a failed fetch makes the parent unreadable, or a
// read that exits 0 with stderr text is taken as an answer.
func TestMergereads(t *testing.T) {
	tagSetup(t)
	if root := os.Getenv(mergereadsFixtureEnv); root != "" {
		mergereadsRecordFixture(t, root)
		return
	}
	data := mergereadsRead(t)
	f := mergereadsBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := f.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(f.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(f.shas), len(data.Commits))
	}
	var subs []string
	for n, sha := range f.shas {
		subs = append(subs, "@"+n+"@", sha)
	}
	shas := strings.NewReplacer(subs...)
	for _, c := range data.Cases {
		mergereadsStale(f)
		r := mergereadsNew(f, c.Fetch, iface.GhResult{Stdout: []byte(shas.Replace(c.Stdout)), Stderr: []byte(c.Stderr), Exit: c.Exit})
		got, ok, bound := "", false, time.Duration(0)
		switch c.Read {
		case mergereadsBase:
			got, ok = r.d.Base(c.Base, r.fetch)
		case mergereadsQueue:
			if err := r.d.QueueEmpty(c.Repo, c.Base, c.PR, c.Command); err != nil {
				got = err.Error()
			}
			bound = mergereadsQueueWait
		case mergereadsParent:
			got = r.d.Parent(ParentIn{Repo: c.Repo, Merge: c.Merge, Base: c.Base, Checked: f.shas[c.Checked], Fetch: r.fetch})
			bound = mergereadsParentWait
		default:
			t.Fatalf("case %s: no read %q", c.Name, c.Read)
		}
		if got != c.Want || ok != c.WantOK {
			t.Errorf("case %s: got %q, %v; want %q, %v", c.Name, got, ok, c.Want, c.WantOK)
		}
		r.check(t, c.Name, c.WantGh, c.WantFetch, bound)
	}
}

// TestMergereadsBound checks what bash had no bound for, or no way to give: QueueEmpty refuses a gh
// cut at its bound or that cannot start, naming which; Parent reads either, and a gh that exited 0
// with a signal's mark, as unreadable; and an empty Checked matches no parent, even an unreadable one.
func TestMergereadsBound(t *testing.T) {
	const again = ", so #5 was not enqueued: run swarm.sh merge --release u again"
	for _, tc := range []struct {
		name string
		r    iface.GhResult
		want string
	}{
		{"cut", iface.GhResult{Exit: -1, CutShort: true, Stderr: []byte("partial\n")},
			"--release: cannot read the merge queue on main (gh ran past 30 s)" + again},
		{"no start", iface.GhResult{Exit: -1, NoStart: errors.New("exec: no gh")},
			"--release: cannot read the merge queue on main (gh could not start)" + again},
		{"a signal", iface.GhResult{Exit: -1, Signal: 9, Stderr: []byte("killed\n")},
			"--release: cannot read the merge queue on main (killed)" + again},
	} {
		var gh [][]string
		var left []time.Duration
		d := Deps{Host: mergereadsHost{r: tc.r, calls: &gh, left: &left}}
		if err := d.QueueEmpty("o/r", "main", "5", "swarm.sh merge --release u"); err == nil || err.Error() != tc.want {
			t.Errorf("queue, %s: got %v; want %q", tc.name, err, tc.want)
		}
	}
	const sha = "1111111111111111111111111111111111111111"
	body := []byte(`{"parents":[{"sha":"` + sha + `"}]}`)
	unread := "gh cannot read the first parent of 2222222, so whether it ships commits the release check never read is unknown"
	for _, tc := range []struct {
		name    string
		r       iface.GhResult
		checked string
	}{
		{"cut", iface.GhResult{Exit: -1, CutShort: true, Stdout: body}, sha},
		{"no start", iface.GhResult{Exit: -1, NoStart: errors.New("exec: no gh")}, sha},
		{"a signal", iface.GhResult{Signal: 9, Stdout: body}, sha},
		{"an empty Checked", iface.GhResult{Exit: 1}, ""},
	} {
		var gh [][]string
		var left []time.Duration
		d := Deps{Host: mergereadsHost{r: tc.r, calls: &gh, left: &left}}
		fetch := func(string) bool { t.Errorf("parent, %s: fetched for an unreadable parent", tc.name); return true }
		if got := d.Parent(ParentIn{Repo: "o/r", Merge: "2222222222222222222222222222222222222222", Base: "main", Checked: tc.checked, Fetch: fetch}); got != unread {
			t.Errorf("parent, %s: got %q; want %q", tc.name, got, unread)
		}
	}
}
