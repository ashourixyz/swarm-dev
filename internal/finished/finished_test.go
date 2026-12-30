package finished

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// setupBound bounds each git run that builds a test repo.
const setupBound = 30 * time.Second

// testRepo is a git repo whose board is under board/, built commit by commit.
type testRepo struct {
	t   *testing.T
	dir string
}

// newRepo makes an empty repo on main.
func newRepo(t *testing.T) *testRepo {
	t.Helper()
	r := &testRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

// git runs git in the repo with a fixed author and no signing, and gives its stdout.
func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: r.dir, Bound: setupBound,
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)})
	if err != nil || got.Code != 0 || got.TimedOut {
		r.t.Fatalf("git %q: %v %+v", args, err, got)
	}
	return got.Stdout
}

// write makes each file (path under the repo, then content), and commits every change as subject.
func (r *testRepo) write(subject string, files ...string) {
	r.t.Helper()
	for i := 0; i+1 < len(files); i += 2 {
		p := filepath.Join(r.dir, files[i])
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", subject)
}

// drop deletes board/stories/<slug>.md and commits it as subject, with each file of files written as
// write does.
func (r *testRepo) drop(slug, subject string, files ...string) {
	r.t.Helper()
	r.git("rm", "-q", "board/stories/"+slug+".md")
	r.write(subject, files...)
}

// noEvents is the events.tsv path of a project with none.
const noEvents = "/nonexistent/events.tsv"

// rows runs Rows over the repo's board and the events.tsv at events, and gives each row's line.
func (r *testRepo) rows(events string) []string {
	r.t.Helper()
	got, err := Rows(git.Repo{}, store.Files{}, Input{Board: r.dir + "/board", Prefix: "board/", Ref: "HEAD", Events: events})
	if err != nil {
		r.t.Fatal(err)
	}
	var lines []string
	for _, row := range got {
		lines = append(lines, row.Line())
	}
	return lines
}

// story is a story file in epic with the front-matter lines given, LF line ends.
func story(epic string, lines ...string) string {
	return "---\nepic: " + epic + "\n" + strings.Join(append(lines, "---"), "\n") + "\n\n# s\n"
}

// If Rows counted a slug once per deletion, not once, a slug finished in e-old, added again in e-new
// and finished there would count in both epics. It counts only in its newest deletion's epic.
func TestSlugCountsOnce(t *testing.T) {
	r := newRepo(t)
	r.write("seed", "board/README.md", "# board\n", "board/stories/s.md", story("e-old"), "src/a", "1")
	r.drop("s", "Merge pull request #1 from o/story/s")
	r.write("Add s again", "board/stories/s.md", story("e-new"))
	r.drop("s", "Merge pull request #2 from o/story/s")
	if got, want := r.rows(noEvents), []string{"story\te-new\t-\t-"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// finishedCase is one deleted story of TestRowsCountsAStory: its file's front-matter lines past epic:, the
// subject of the commit that deletes it, the files that commit also writes, and whether the story counts.
type finishedCase struct {
	name, lines, subject string
	files                []string
	want                 bool
}

// If Rows counted a commit that changes only the board's own files or a root note as the story's own work,
// missed work beside them, counted a bookkeeping commit's code, read a failed finish or a finish with a
// k=v tail wrong, or left the deleted file's status or prs unread, its case goes red. Each case is an epic
// of its own, so its row names it.
func TestRowsCountsAStory(t *testing.T) {
	cases := []finishedCase{
		{name: "code", subject: "Ship the code", files: []string{"src/a", "2"}, want: true},
		{name: "beside-the-board", subject: "Ship the runbook", files: []string{"board/operations.md", "# Ops"}, want: true},
		{name: "readme-bak", subject: "Ship the backup", files: []string{"board/README.md.bak", "old"}, want: true},
		{name: "hld-alone", subject: "Edit the plan", files: []string{"board/hld/plan.md", "more"}},
		{name: "obsidian-alone", subject: "Tidy the vault", files: []string{"board/.obsidian/app.json", "{}"}},
		{name: "root-note-alone", subject: "Note the status", files: []string{"STATUS.md", "ok"}},
		{name: "board-branch-code", subject: "Merge pull request #1 from o/board/x", files: []string{"src/a", "3"}},
		{name: "close-branch-code", subject: "Merge pull request #2 from o/close/x", files: []string{"src/a", "4"}},
		{name: "epic-branch-code", subject: "Merge pull request #3 from o/epic/x", files: []string{"src/a", "5"}},
		{name: "finish-ok", subject: "Merge pull request #4 from o/board/y", files: []string{"src/a", "6"}, want: true},
		{name: "finish-ok-tail", subject: "board: tidy", want: true},
		{name: "finish-failed", subject: "Merge pull request #5 from o/board/z", files: []string{"src/a", "7"}},
		{name: "finish-failed-tail", subject: "board: tidy"},
		{name: "reconcile-finished", subject: "Merge pull request #6 from o/epic/y", files: []string{"src/a", "8"}, want: true},
		{name: "reconcile-finished-tail", subject: "board: tidy", want: true},
		{name: "status-done", lines: "status: done", subject: "Drop the done story", want: true},
		{name: "status-review", lines: "status: review", subject: "Drop the story in review", want: true},
		{name: "listed-prs", lines: "status: ready\nprs: [https://github.com/o/r/pull/1]", subject: "Drop the story with a PR", want: true},
		{name: "re-scope", lines: "status: ready", subject: "Merge pull request #7 from o/board/rescope"},
		{name: "added-again", subject: "Merge pull request #8 from o/story/added-again"},
	}
	events := filepath.Join(t.TempDir(), "events.tsv")
	var lines strings.Builder
	for _, e := range [][3]string{
		{"finish", "finish-ok", "ok"}, {"finish", "finish-ok-tail", "ok ~~ k=v"},
		{"finish", "finish-failed", "failed (exit 1)"}, {"finish", "finish-failed-tail", "failed (exit 1) ~~ k=v"},
		{"reconcile", "reconcile-finished", "ok (finished by its PR)"}, {"reconcile", "reconcile-finished-tail", "ok (finished by its PR) ~~ k=v"},
	} {
		lines.WriteString("2026-12-01T00:00:00Z\t" + e[0] + "\t" + e[1] + "\t-\t" + e[2] + "\n")
	}
	if err := os.WriteFile(events, []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	seed := []string{"board/README.md", "# board\n", "src/a", "1"}
	for _, c := range cases {
		seed = append(seed, "board/stories/"+c.name+".md", story("e-"+c.name, c.lines))
	}
	r.write("seed", seed...)
	for _, c := range cases {
		r.drop(c.name, c.subject, c.files...)
	}
	r.write("Add it again", "board/stories/added-again.md", story("e-added-again", "status: done"))
	got := r.rows(events)
	for _, c := range cases {
		row := "story\te-" + c.name + "\t-\t-"
		if slices.Contains(got, row) != c.want {
			t.Errorf("%s: counted %v, want %v", c.name, !c.want, c.want)
		}
	}
}

// If the front matter's reader kept a later line of a key, read keys past the closing ---, or kept a
// CRLF's \r on a value, the row would name another epic, kind or after.
func TestFrontMatterRule(t *testing.T) {
	r := newRepo(t)
	r.write("seed", "board/README.md", "# board\n",
		"board/stories/crlf.md", "---\r\nepic: e-crlf\r\nkind: lead\r\nkind: code\r\n---\r\nafter: e-x\r\n",
		"board/stories/empty.md", "---\nepic: e-empty\nkind:\nkind: code\n---\n",
		"board/stories/late.md", "# late\n---\nepic: e-late\n---\n",
		"board/stories/spaced.md", "---\nepic:    e-spaced\nafter: e-y\n---\n")
	for _, s := range []string{"crlf", "empty", "late", "spaced"} {
		r.drop(s, "Merge pull request #1 from o/story/"+s)
	}
	want := []string{"story\te-spaced\t-\te-y", "story\te-empty\t-\t-", "story\te-crlf\tlead\t-"}
	if got := r.rows(noEvents); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// fakeRepo answers each git run with the next of its results, and records each call.
type fakeRepo struct {
	results []iface.GitResult
	calls   []iface.GitCall
}

func (f *fakeRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	f.calls = append(f.calls, call)
	res := f.results[0]
	f.results = f.results[1:]
	return res, nil
}

// fakeRanOther is the panic of fakeRepo's methods that Rows must never call.
const fakeRanOther = "Rows ran a signer, read PATH or ran a probe"

func (*fakeRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(fakeRanOther) }
func (*fakeRepo) LookPath(string) (string, error)                        { panic(fakeRanOther) }
func (*fakeRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(fakeRanOther) }

// oneDeletion is a git log of one commit that names story/s and deletes its file.
const oneDeletion = "\x00abc\tMerge story/s\n\nD\tboard/stories/s.md\n"

// If Rows took a git cut at the bound, or one that failed, as an empty answer, a slow log would count
// nothing and say nothing; and if it ran git with no bound, or without the quotePath setting, a hung
// git would hang next and a path with bytes past ASCII would read quoted. Each run must fail.
func TestGitFailures(t *testing.T) {
	for _, c := range []struct {
		name    string
		results []iface.GitResult
		want    string
	}{
		{"log cut", []iface.GitResult{{TimedOut: true, Code: -9}}, "git log did not end within 1m0s"},
		{"log failed", []iface.GitResult{{Code: 128}}, "git log exited 128"},
		{"cat-file cut", []iface.GitResult{{Stdout: oneDeletion}, {TimedOut: true}}, "git cat-file did not end within 1m0s"},
	} {
		f := &fakeRepo{results: c.results}
		got, err := Rows(f, store.Files{}, Input{Board: t.TempDir(), Prefix: "board/", Ref: "origin/HEAD"})
		if err == nil || err.Error() != c.want || got != nil {
			t.Errorf("%s: Rows = %q, %v; want no rows and %q", c.name, got, err, c.want)
		}
		for _, call := range f.calls {
			if call.Bound != 60*time.Second || !slices.Equal(call.Args[:2], []string{"-c", "core.quotePath=false"}) {
				t.Errorf("%s: git call %+v, want a 60 s bound and -c core.quotePath=false first", c.name, call)
			}
		}
	}
	f := &fakeRepo{results: []iface.GitResult{{Stdout: oneDeletion}, {Stdout: "abc blob 9\n---\nepic: e\n---\n"}}}
	if _, err := Rows(f, store.Files{}, Input{Board: t.TempDir(), Prefix: "board/", Ref: "origin/HEAD"}); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[1].Stdin; got != "abc^1:board/stories/s.md\n" {
		t.Errorf("cat-file's stdin = %q, want the deleted file's spec and a newline", got)
	}
	if got := f.calls[0].Args[2:]; !slices.Contains(got, "origin/HEAD") || !slices.Contains(got, "HEAD") {
		t.Errorf("git log's args %q, want both origin/HEAD and HEAD read", got)
	}
}

// If Rows dropped the rows it had read when cat-file's answer stops making sense, or went on past it,
// stories_finished would count other stories than finished.py did, which printed each row as it went.
func TestBatchStopsAtABadLine(t *testing.T) {
	log := "\x00abc\tMerge story/a\n\nD\tboard/stories/a.md\nD\tboard/stories/b.md\nD\tboard/stories/c.md\n"
	batch := "x blob 18\n---\nepic: e-a\n---\n\nx ambiguous\nx blob 18\n---\nepic: e-c\n---\n\n"
	f := &fakeRepo{results: []iface.GitResult{{Stdout: log}, {Stdout: batch}}}
	got, err := Rows(f, store.Files{}, Input{Board: t.TempDir(), Prefix: "board/", Ref: "HEAD"})
	if err == nil || !slices.Equal(got, []Row{{Epic: "e-a", Kind: "-", After: "-"}}) {
		t.Errorf("Rows = %q, %v; want e-a's row alone and an error", got, err)
	}
}

// If the bookkeeping check used Go's \s, which has no \v and no \x1c to \x1f, or matched board/ in
// the middle of a word, or the story check let a longer slug or a following letter through, a
// subject would count as finished.py did not count it.
func TestSubjectRules(t *testing.T) {
	for _, c := range []struct {
		subject string
		want    bool
	}{
		{"board/x", true}, {"from o/board/x", true}, {"a\vclose/x", true}, {"a\x1fepic/x", true},
		{"a board/x", true}, {"keyboard/x", false}, {"aboard/", false}, {"boards/x", false},
	} {
		if got := isBookkeeping(c.subject); got != c.want {
			t.Errorf("isBookkeeping(%q) = %v, want %v", c.subject, got, c.want)
		}
	}
	for _, c := range []struct {
		subject string
		want    bool
	}{
		{"from o/story/s", true}, {"story/s\x1c", true}, {"story/s-2 story/s more", true},
		{"story/s-2", false}, {"story/sx", false}, {"story/s.", false},
	} {
		if got := namesStory(c.subject, "s"); got != c.want {
			t.Errorf("namesStory(%q, s) = %v, want %v", c.subject, got, c.want)
		}
	}
}

// If splitLines were bytes.Split on \n alone, a name-status line ended by \r, \v or U+2028 would hold
// the next line's path, as Python's str.splitlines does not.
func TestSplitLines(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil}, {"\n", []string{""}}, {"a\r\nb", []string{"a", "b"}}, {"a\rb\vc d\n", []string{"a", "b", "c", "d"}},
		{"a\n\nb\n", []string{"a", "", "b"}},
	} {
		if got := splitLines(c.in); !slices.Equal(got, c.want) {
			t.Errorf("splitLines(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// If events.tsv were split on \n alone, a row ended by \r\n would keep \r on its outcome, and a finish
// whose outcome is ok would not count; a lone \r ends a row too, as Python's text mode reads it.
func TestFinishedHereNewlines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "events.tsv")
	rows := "t\tfinish\ta\tw\tok\r\nt\tfinish\tb\tw\tok\rt\treconcile\tc\t-\tok (finished by its PR) ~~ k=v\n" +
		"t\tfinish\td\tw\tfailed\nt\treconcile\te\t-\tok\nt\tfinish\tf\tw\tok\textra\n"
	if err := os.WriteFile(p, []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	got := finishedHere(store.Files{}, p)
	if want := map[string]bool{"a": true, "b": true, "c": true}; len(got) != len(want) || !got["a"] || !got["b"] || !got["c"] {
		t.Errorf("finishedHere = %v, want %v", got, want)
	}
}
