package restack

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	testPR    = "https://github.com/o/r/pull/"
	testNow   = 1700000000
	testReads = 7 * time.Second
)

// testRig is a project on disk whose git, gh, herdr, guard record and tell are answered in memory. steps
// is what Children did through them, in order.
type testRig struct {
	iface.Repo // Run alone is called
	t          *testing.T
	root       string
	out, errs  bytes.Buffer
	steps      []string

	gitFails map[string]bool           // by the git call's first argument
	prs      map[string]iface.GhResult // by the child's branch; an unlisted one has no PR
	builders map[string]string         // by child; an unlisted one has none
	refuses  bool                      // the guard's record cannot be written
	tells    map[string]testTell       // by child; an unlisted one is told
	onTell   func(child, nudge string) // sees the tell as it goes
	noBound  bool                      // a gh read came with no deadline near testReads
	store    func(iface.Store) iface.Store
}

type testTell struct {
	printed string
	code    int
}

func newTestRig(t *testing.T) *testRig {
	r := &testRig{t: t, root: t.TempDir(), gitFails: map[string]bool{}, prs: map[string]iface.GhResult{},
		builders: map[string]string{}, tells: map[string]testTell{}}
	r.write(".git/HEAD", "ref: refs/heads/main\n") // base.RepoDir wants a checkout
	return r
}

func (r *testRig) step(s string) { r.steps = append(r.steps, s) }

func (r *testRig) Run(c iface.GitCall) (iface.GitResult, error) {
	switch {
	case r.gitFails[c.Args[0]]:
		return iface.GitResult{Code: 1}, nil
	case c.Args[0] == "remote":
		return iface.GitResult{Stdout: "origin-url\n"}, nil
	case c.Args[0] == "ls-remote":
		return iface.GitResult{Stdout: "abc\trefs/heads/main\n"}, nil
	}
	return iface.GitResult{}, nil
}

type testHost struct{ r *testRig }

func (h testHost) Run(ctx context.Context, args ...string) iface.GhResult {
	at, ok := ctx.Deadline()
	if left := time.Until(at); !ok || left > testReads || left < testReads/2 {
		h.r.noBound = true
	}
	h.r.step("gh " + strings.Join(args, " "))
	got, ok := h.r.prs[args[5]]
	if !ok {
		got.Stdout = []byte("[]")
	}
	return got
}

// write puts text in a file under the project.
func (r *testRig) write(path, text string) {
	r.t.Helper()
	path = filepath.Join(r.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// read is a file's text under the project, "" for none.
func (r *testRig) read(path string) string {
	b, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(b)
}

// child is a story stacked on p's PR 1: blocked, waiting on p, with its builder open and its PR n.
func (r *testRig) child(slug, n string) {
	r.t.Helper()
	r.story(slug, "status: blocked", "depends_on: [p]")
	r.pr(slug, `[{"url":"`+testPR+n+`","headRefOid":"head`+n+`","body":"Merge after `+testPR+`1","isCrossRepository":false}]`)
	r.builders[slug] = "open"
}

func (r *testRig) story(slug string, lines ...string) {
	r.write("docs/stories/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
}

func (r *testRig) pr(slug, json string) { r.prs["story/"+slug] = iface.GhResult{Stdout: []byte(json)} }

// run is Children for p, whose PRs 9 and 1 merged, and gives what it printed.
func (r *testRig) run() string {
	r.t.Helper()
	r.out.Reset()
	r.errs.Reset()
	r.steps = nil
	var st iface.Store = store.Files{}
	if r.store != nil {
		st = r.store(st)
	}
	Children(Deps{
		FM:   frontmatter.Reader{Store: st, ProjectDir: r.root, Board: r.root + "/docs"},
		Repo: r, Host: testHost{r}, Branches: "main", ReposDir: r.root + "/repos", ReadWait: testReads,
		BuilderState: func(child string) string {
			if s := r.builders[child]; s != "" {
				return s
			}
			return "none"
		},
		Allow: func(child, branch string) bool {
			r.step("allow " + child + " " + branch)
			return !r.refuses
		},
		Tell: func(child, nudge string) (string, int) {
			r.step("tell " + child + " " + strings.TrimPrefix(nudge, r.root))
			if r.onTell != nil {
				r.onTell(child, nudge)
			}
			if got, ok := r.tells[child]; ok {
				return got.printed, got.code
			}
			return "told " + child + "\n\n", 0
		},
		Now: func() time.Time { return time.Unix(testNow, 0) },
		Out: &r.out, Err: &r.errs,
	}, "p", []string{testPR + "9", testPR + "1"})
	return r.out.String()
}

func (r *testRig) want(what, got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Errorf("%s:\n got %q\nwant %q\nstderr %q", what, got, want, r.errs.String())
	}
}

// record is the line .swarm/restack/<child> gets for p's PR 1.
func record(n, how string) string {
	return "p " + testPR + "1 " + testPR + n + " head" + n + " " + how + " 1700000000\n"
}

// lead is the line a child gets that no builder was told of.
func lead(child, n, why string) string {
	return "restack: " + child + " " + testPR + n + " (parent p merged) " + why + ", so wait --lead lists it\n"
}

// If a child with its builder open is told before its nudge or the guard's record is written, is given
// another text, another file or another branch, or is recorded as anything but told, this goes red. So it
// does when a line is printed for it twice, or its gh read has no bound.
func TestToldChild(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	nudge := ""
	r.onTell = func(_, file string) {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Error(err)
		}
		nudge = string(b)
		r.want("the record while the tell goes", r.read(".swarm/restack/c"), "")
	}
	r.want("stdout", r.run(), "restacked: c "+testPR+"2 (parent p merged): told c\n")
	r.want("steps", strings.Join(r.steps, "\n"), "gh pr list -R origin-url --head story/c --state open --json url,body,headRefOid,isCrossRepository\n"+
		"allow c story/p\ntell c /.swarm/restack/c.nudge.md")
	r.want("the record", r.read(".swarm/restack/c"), record("2", "told"))
	r.want("stderr", r.errs.String(), "")
	if want := "p's PR " + testPR + "1 has merged, and your PR " + testPR + "2 is stacked on it"; !strings.HasPrefix(nudge, want) ||
		!strings.Contains(nudge, "git merge origin/main") {
		t.Errorf("the nudge is %q; want it to start %q and name origin/main", nudge, want)
	}
	if r.noBound {
		t.Error("gh pr list ran without the read's bound")
	}
}

// Each row is one story on the board beside c, which is stacked on p. If the story is told though it is
// not stacked, or passed over though it is, its row goes red.
func TestWhoIsAChild(t *testing.T) {
	pr := func(body, fork string) string {
		return `[{"url":"` + testPR + `3","headRefOid":"head3","body":"` + body + `","isCrossRepository":` + fork + `}]`
	}
	stacked := pr("Does it.\\r\\n\\r\\nSo Merge after ("+testPR+"7, `"+testPR+"1`).\\r\\n", "false")
	for _, tc := range []struct {
		name, slug string
		lines      []string
		pr         string
		told       bool
	}{
		{"ready", "s", []string{"status: ready", "depends_on: [q, p]"}, stacked, true},
		{"blocked", "s", []string{"status: blocked", "depends_on: [p]"}, stacked, true},
		{"in review", "s", []string{"status: review", "depends_on: [p]"}, stacked, true},
		{"done", "s", []string{"status: done", "depends_on: [p]"}, stacked, false},
		{"no status", "s", []string{"depends_on: [p]"}, stacked, false},
		{"does not wait on p", "s", []string{"status: ready", "depends_on: [pp, q]"}, stacked, false},
		{"p itself", "p", []string{"status: review", "depends_on: [p]"}, stacked, false},
		{"a name that is no slug", "S.x", []string{"status: ready", "depends_on: [p]"}, stacked, false},
		{"no open PR", "s", []string{"status: ready", "depends_on: [p]"}, "[]", false},
		{"a PR with no body", "s", []string{"status: ready", "depends_on: [p]"}, `[{"url":"u","headRefOid":"h","body":null}]`, false},
		{"a PR that names p's without Merge after", "s", []string{"status: ready", "depends_on: [p]"}, pr("On "+testPR+"1", "false"), false},
		{"a PR after one p's URL is a prefix of", "s", []string{"status: ready", "depends_on: [p]"}, pr("Merge after "+testPR+"10", "false"), false},
		{"a fork's PR", "s", []string{"status: ready", "depends_on: [p]"}, pr("Merge after "+testPR+"1", "true"), false},
		{"a repo that is not there", "s", []string{"status: ready", "depends_on: [p]", "repo: gone"}, stacked, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRig(t)
			r.child("c", "2")
			r.story(tc.slug, tc.lines...)
			r.pr(tc.slug, tc.pr)
			r.builders[tc.slug] = "open"
			want, held := "restacked: c "+testPR+"2 (parent p merged): told c\n", ""
			if tc.told {
				want += "restacked: s " + testPR + "3 (parent p merged): told s\n"
				held = record("3", "told")
			}
			r.want("stdout", r.run(), want)
			r.want("the story's record", r.read(".swarm/restack/"+tc.slug), held)
		})
	}
}

// If a child already told of this PR is told again, or one told of another parent's PR is not told of
// this one, or its older line is lost, this goes red.
func TestToldOncePerMerge(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	other := "q " + testPR + "8 " + testPR + "2 head1 told 1600000000\n"
	r.write(".swarm/restack/c", other)
	r.run()
	r.want("the record", r.read(".swarm/restack/c"), other+record("2", "told"))
	r.want("the second run's stdout", r.run(), "")
	r.want("the record after it", r.read(".swarm/restack/c"), other+record("2", "told"))
	r.want("the second run's steps", strings.Join(r.steps, "\n"), "gh pr list -R origin-url --head story/c --state open --json url,body,headRefOid,isCrossRepository")
}

// Each row is why a child was not told, or not wholly. If it is told anyway, loses its line, gets
// another's, is recorded as told, or stops the next child from being told, the row goes red.
func TestNotTold(t *testing.T) {
	const unread = "restack: could not read c's open PR, so it was not told that p merged; its Stacked line in swarm.sh status says what to do\n"
	tell := func(printed string, code int) func(*testRig) {
		return func(r *testRig) { r.tells["c"] = testTell{printed, code} }
	}
	for _, tc := range []struct {
		name    string
		set     func(r *testRig)
		out     string
		record  string
		tellsC  bool
		errHas  string
		nextOut string // d's line, "" for the one it gets when it is told
	}{
		{name: "gh fails", set: func(r *testRig) { r.prs["story/c"] = iface.GhResult{Exit: 1, Stdout: []byte("[]")} }, out: unread},
		{name: "gh does not start", set: func(r *testRig) { r.prs["story/c"] = iface.GhResult{Exit: -1, NoStart: errors.New("no gh")} }, out: unread},
		{name: "gh prints no JSON", set: func(r *testRig) { r.pr("c", "oops") }, out: unread},
		{name: "no builder", set: func(r *testRig) { delete(r.builders, "c") },
			out: lead("c", "2", "has no builder to tell"), record: "lead"},
		{name: "herdr cannot say", set: func(r *testRig) { r.builders["c"] = "unknown" },
			out: lead("c", "2", "has no builder to tell"), record: "lead"},
		{name: "a base that cannot be read", set: func(r *testRig) { r.gitFails["ls-remote"] = true },
			out: lead("c", "2", "has a builder, but its base could not be read, so it was not told"), record: "lead",
			nextOut: lead("d", "3", "has a builder, but its base could not be read, so it was not told")},
		{name: "a nudge that cannot be written", set: func(r *testRig) { r.write(".swarm/restack/c.nudge.md/x", "") },
			out: lead("c", "2", "has a builder, but <root>/.swarm/restack/c.nudge.md could not be written, so it was not told"), record: "lead", errHas: "c.nudge.md"},
		{name: "a refused tell", set: tell("herdr said no\nswarm: c is busy\n \n", 1), tellsC: true,
			out: lead("c", "2", "has a builder, but it was not told (swarm: c is busy)"), record: "lead"},
		{name: "a tell that says nothing", set: tell("", 4), tellsC: true,
			out: lead("c", "2", "has a builder, but it was not told (exit 4)"), record: "lead"},
		{name: "a tell that says told and fails", set: tell("told c\n", 1), tellsC: true,
			out: lead("c", "2", "has a builder, but it was not told (told c)"), record: "lead"},
		{name: "a replaced tell", set: tell("replaced: c has a newer nudge; not sent\n", 0), tellsC: true,
			out: lead("c", "2", "has a builder, but it was not told (replaced: c has a newer nudge; not sent)"), record: "lead"},
		{name: "a queued tell counts as told", set: tell("queued: c is busy\n", 0), tellsC: true,
			out: "restacked: c " + testPR + "2 (parent p merged): queued: c is busy\n", record: "told"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRig(t)
			r.child("c", "2")
			r.child("d", "3")
			tc.set(r)
			if tc.nextOut == "" {
				tc.nextOut = "restacked: d " + testPR + "3 (parent p merged): told d\n"
			}
			r.want("stdout", r.run(), strings.ReplaceAll(tc.out, "<root>", r.root)+tc.nextOut)
			if tc.record != "" {
				tc.record = record("2", tc.record)
			}
			r.want("c's record", r.read(".swarm/restack/c"), tc.record)
			if told := strings.Contains(strings.Join(r.steps, "\n"), "tell c "); told != tc.tellsC {
				t.Errorf("c's builder got a tell: %v, want %v", told, tc.tellsC)
			}
			if !strings.Contains(r.errs.String(), tc.errHas) || tc.errHas == "" && r.errs.Len() > 0 {
				t.Errorf("stderr %q, want it to hold %q", r.errs.String(), tc.errHas)
			}
		})
	}
}

// If a repo with no origin is asked of gh all the same, or its child gets no line, this goes red.
func TestNoOrigin(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	r.gitFails["remote"] = true
	r.want("stdout", r.run(), "restack: could not read c's open PR, so it was not told that p merged; its Stacked line in swarm.sh status says what to do\n")
	r.want("steps", strings.Join(r.steps, "\n"), "")
}

// If a guard's record that cannot be written stops the tell, or is not said before the child's own line,
// this goes red.
func TestGuardRecordFails(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	r.refuses = true
	r.want("stdout", r.run(), "restack: could not record story/p in .swarm/stack/c, so the guard refuses c's builder a merge of it\n"+
		"restacked: c "+testPR+"2 (parent p merged): told c\n")
	r.want("the record", r.read(".swarm/restack/c"), record("2", "told"))
}

// testAppendFails is a store that appends to no file.
type testAppendFails struct{ iface.Store }

func (testAppendFails) AppendLine(path, _ string) error {
	return errors.New("append " + path + ": full")
}

// If a record that cannot be written is not said, or takes the child's own line with it, this goes red.
func TestRecordFails(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	delete(r.builders, "c")
	r.store = func(st iface.Store) iface.Store { return testAppendFails{st} }
	r.want("stdout", r.run(), "restack: cannot write "+r.root+"/.swarm/restack/c, so c may be restacked again\n"+lead("c", "2", "has no builder to tell"))
	r.want("stderr", r.errs.String(), "swarm: append "+r.root+"/.swarm/restack/c: full\n")
}

// If a child is told while its merge cannot be recorded, since the folder cannot be made, this goes red.
func TestRecordFolderFails(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	r.write(".swarm/restack", "a file")
	r.want("stdout", r.run(), "restack: cannot create "+r.root+"/.swarm/restack, so c was not restacked\n")
	if len(r.steps) != 1 || r.errs.Len() == 0 {
		t.Errorf("steps %q, stderr %q; want the gh read alone, and why on stderr", r.steps, r.errs.String())
	}
}

// If a story whose file cannot be read ends the run, or is not named on stderr, this goes red.
func TestUnreadableStory(t *testing.T) {
	r := newTestRig(t)
	r.child("c", "2")
	r.write("docs/stories/a.md/x", "")
	r.want("stdout", r.run(), "restacked: c "+testPR+"2 (parent p merged): told c\n")
	if !strings.Contains(r.errs.String(), "docs/stories/a.md") {
		t.Errorf("stderr %q does not name a.md", r.errs.String())
	}
}
