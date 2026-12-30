package prqueue

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reposTestListArgs is the gh pr list open_story_prs runs, after `pr list -R <owner/repo>`, written
// out here, not taken from the code.
const reposTestListArgs = " --state open --limit 1000 --json url,headRefName,headRefOid,mergeable,statusCheckRollup,createdAt,isCrossRepository,baseRefName"

// reposTestWarn is open_prs_failed's warning for repo svc on its third pass, as the bash printed it.
const reposTestWarn = "warning: wait --lead could not read the open PRs of repo svc on 3 heads passes in a row (gh failed or timed out), " +
	"so its unmerged: and conflict: lines stand as last seen and no new one comes: check gh auth status and that gh can see the repo\n"

// reposTestHost is a CodeHost double: it answers each gh call by its arguments joined by spaces (a
// call it has no answer for exits 1), and logs each call and the time its context left it.
type reposTestHost struct {
	answers map[string]iface.GhResult
	calls   []string
	left    []time.Duration
}

func (h *reposTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if d, ok := ctx.Deadline(); ok {
		h.left = append(h.left, time.Until(d))
	} else {
		h.left = append(h.left, -1)
	}
	if res, ok := h.answers[call]; ok {
		return res
	}
	return iface.GhResult{Exit: 1}
}

// reposTestRepo is a Repo double: it answers git remote get-url origin by the folder it runs in (a
// folder it has no answer for exits 2, as git does with no origin), and logs each call.
type reposTestRepo struct {
	origins map[string]string
	calls   []string
}

func (r *reposTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, call.Dir+": "+strings.Join(call.Args, " ")+" within "+call.Bound.String())
	if o, ok := r.origins[call.Dir]; ok {
		return iface.GitResult{Stdout: o + "\n"}, nil
	}
	return iface.GitResult{Code: 2}, nil
}
func (*reposTestRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("prqueue: Nwo ran something other than git through Run")
}
func (*reposTestRepo) LookPath(string) (string, error) {
	panic("prqueue: Nwo ran something other than git through Run")
}
func (*reposTestRepo) Probe(iface.Probe, time.Duration) (bool, error) {
	panic("prqueue: Nwo ran something other than git through Run")
}

// reposTestWorld is a project with a clone of its own, and a repos folder holding clones svc and
// other, and a clone noorigin that has no origin.
type reposTestWorld struct {
	reads  RepoReads
	host   *reposTestHost
	repo   *reposTestRepo
	stderr *strings.Builder
	proj   string
}

func reposTestNew(t *testing.T) *reposTestWorld {
	t.Helper()
	root := t.TempDir()
	proj, repos := filepath.Join(root, "proj"), filepath.Join(root, "repos")
	for _, d := range []string{proj, repos + "/svc", repos + "/other", repos + "/noorigin"} {
		if err := os.MkdirAll(d+"/.git", 0o755); err != nil {
			t.Fatal(err)
		}
	}
	host := &reposTestHost{answers: map[string]iface.GhResult{
		"repo view git@github.com:o/proj.git --json nameWithOwner -q .nameWithOwner":  {Stdout: []byte("o/proj\n")},
		"repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner":   {Stdout: []byte("o/svc\n")},
		"repo view git@github.com:o/other.git --json nameWithOwner -q .nameWithOwner": {Stdout: []byte("o/svc\n")},
	}}
	repo := &reposTestRepo{origins: map[string]string{
		proj:             "git@github.com:o/proj.git",
		repos + "/svc":   "git@github.com:o/svc.git",
		repos + "/other": "git@github.com:o/other.git",
	}}
	errs := &strings.Builder{}
	return &reposTestWorld{
		reads: RepoReads{Host: host, Repo: repo, Store: store.Files{}, Project: proj, ReposDir: repos, Wait: 30 * time.Second, WarnAfter: 3, Stderr: errs},
		host:  host, repo: repo, stderr: errs, proj: proj,
	}
}

// list makes nwo's gh pr list answer with body, or fail when body is "".
func (w *reposTestWorld) list(nwo, body string) {
	res := iface.GhResult{Stdout: []byte(body)}
	if body == "" {
		res = iface.GhResult{Exit: 1}
	}
	w.host.answers["pr list -R "+nwo+reposTestListArgs] = res
}

// reposTestStories is stories_fm repo's output for stories naming each repo: value.
func reposTestStories(repos ...string) string {
	var b strings.Builder
	for i, r := range repos {
		b.WriteString("s" + strconv.Itoa(i) + "\x1f" + r + "\n")
	}
	return b.String()
}

// If Nwo stopped reading the memory's entry first, asked gh with other arguments or without the
// LEAD_PRS_WAIT bound, kept a name gh answered with no owner/repo or past its bound, failed a gh error as 2 or a
// missing clone or origin as 1, or wrote the memory in another form, a row goes red.
func TestNwo(t *testing.T) {
	for _, tc := range []struct {
		name, repoName, memory, ghAnswer string
		ghExit                           int
		ghCut                            bool
		wantNwo                          string
		wantRC                           int
		wantMemory, wantGit, wantGh      string
	}{
		{name: "a cached name asks nothing", repoName: "svc", memory: ". o/proj\nsvc o/cached\n",
			wantNwo: "o/cached", wantRC: NwoFound, wantMemory: ". o/proj\nsvc o/cached\n"},
		{name: "the project's repo is resolved and kept", repoName: ".", ghAnswer: "o/proj\n",
			wantNwo: "o/proj", wantRC: NwoFound, wantMemory: ". o/proj\n",
			wantGit: "PROJ: remote get-url origin within 1m0s", wantGh: "repo view git@github.com:o/proj.git --json nameWithOwner -q .nameWithOwner"},
		{name: "a named repo is appended", repoName: "svc", memory: ". o/proj\n", ghAnswer: "o/svc\n",
			wantNwo: "o/svc", wantRC: NwoFound, wantMemory: ". o/proj\nsvc o/svc\n",
			wantGit: "REPOS/svc: remote get-url origin within 1m0s", wantGh: "repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner"},
		{name: "gh fails: 1", repoName: "svc", ghAnswer: "o/svc\n", ghExit: 1, wantRC: NwoUnread,
			wantGit: "REPOS/svc: remote get-url origin within 1m0s", wantGh: "repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner"},
		{name: "gh timed out: 1", repoName: "svc", ghAnswer: "o/svc\n", ghCut: true, wantRC: NwoUnread,
			wantGit: "REPOS/svc: remote get-url origin within 1m0s", wantGh: "repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner"},
		{name: "gh answers no owner/repo: 1", repoName: "svc", ghAnswer: "o/svc extra\n", wantRC: NwoUnread,
			wantGit: "REPOS/svc: remote get-url origin within 1m0s", wantGh: "repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner"},
		{name: "no clone: 2", repoName: "nosuch", wantRC: NwoNoClone},
		{name: "no origin: 2", repoName: "noorigin", wantRC: NwoNoClone, wantGit: "REPOS/noorigin: remote get-url origin within 1m0s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := reposTestNew(t)
			w.host.answers = map[string]iface.GhResult{}
			if tc.wantGh != "" {
				w.host.answers[tc.wantGh] = iface.GhResult{Stdout: []byte(tc.ghAnswer), Exit: tc.ghExit, CutShort: tc.ghCut}
			}
			m := Memory{Repos: tc.memory}
			nwo, rc := w.reads.Nwo(&m, tc.repoName)
			if nwo != tc.wantNwo || rc != tc.wantRC {
				t.Errorf("Nwo = %q, %d; want %q, %d", nwo, rc, tc.wantNwo, tc.wantRC)
			}
			if m.Repos != tc.wantMemory {
				t.Errorf("memory = %q; want %q", m.Repos, tc.wantMemory)
			}
			git := strings.Join(w.repo.calls, "\n")
			git = strings.ReplaceAll(strings.ReplaceAll(git, w.reads.ReposDir, "REPOS"), w.proj, "PROJ")
			if git != tc.wantGit {
				t.Errorf("git calls = %q; want %q", git, tc.wantGit)
			}
			if gh := strings.Join(w.host.calls, "\n"); gh != tc.wantGh {
				t.Errorf("gh calls = %q; want %q", gh, tc.wantGh)
			}
			for _, left := range w.host.left {
				if left <= 25*time.Second || left > 30*time.Second {
					t.Errorf("a gh read had %v left; want LEAD_PRS_WAIT's 30s", left)
				}
			}
		})
	}
}

// If a gh read under a second stopped waiting a second, as within floors it, this goes red.
func TestNwoWaitsASecondAtLeast(t *testing.T) {
	w := reposTestNew(t)
	w.reads.Wait = 0
	if _, rc := w.reads.Nwo(&Memory{}, "svc"); rc != NwoFound {
		t.Fatalf("Nwo's code = %d; want %d", rc, NwoFound)
	}
	if len(w.host.left) != 1 || w.host.left[0] <= 500*time.Millisecond || w.host.left[0] > time.Second {
		t.Errorf("the gh read had %v left; want a second", w.host.left)
	}
}

// If OpenStoryPRs stopped cleaning the repo: names as the awk does (quotes dropped, "." for none, a
// bad name left out, each once in byte order), printed its lines in another form or order, listed
// an owner/repo twice, listed one a second name of a failed owner/repo shares, printed a line for a
// repo with no clone, prefixed a row's continuation line or kept its blank one, or cleared a count
// it should not, this goes red. The lines are written out here, not taken from the code.
func TestOpenStoryPRs(t *testing.T) {
	w := reposTestNew(t)
	w.list("o/proj", `[{"url": "https://github.com/o/proj/pull/1\n\nnext", "headRefName": "story/a", "headRefOid": "h1",
		"mergeable": "MERGEABLE", "statusCheckRollup": [{"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "SUCCESS"}],
		"createdAt": "2026-12-01T10:20:30Z", "isCrossRepository": false}]`)
	w.list("o/svc", "")
	m := Memory{PRsFails: "\n. 2\nsvc 1", BaseOf: "o/proj main\n", BaseFails: "o/proj\t1"}
	stories := reposTestStories("", "'svc'", `"svc"`, "nosuch", "../bad", "other", ".") + "no-separator-line"
	got := w.reads.OpenStoryPRs(&m, stories)
	want := "= . o/proj\n" +
		"+ o/proj a https://github.com/o/proj/pull/1\n" +
		"+ o/proj next h1 MERGEABLE green 1796120430\n" +
		"= other o/svc\n" +
		"- other\n" +
		"= svc o/svc\n" +
		"- svc\n"
	if got != want {
		t.Errorf("lines:\n%s\nwant:\n%s", got, want)
	}
	wantGh := []string{
		"repo view git@github.com:o/proj.git --json nameWithOwner -q .nameWithOwner",
		"pr list -R o/proj" + reposTestListArgs,
		"repo view git@github.com:o/other.git --json nameWithOwner -q .nameWithOwner",
		"pr list -R o/svc" + reposTestListArgs,
		"repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner",
	}
	if g := strings.Join(w.host.calls, "\n"); g != strings.Join(wantGh, "\n") {
		t.Errorf("gh calls:\n%s\nwant:\n%s", g, strings.Join(wantGh, "\n"))
	}
	wantMem := Memory{Repos: ". o/proj\nother o/svc\nsvc o/svc\n", PRsFails: "\nother 1\nsvc 2", BaseOf: "o/proj main\n", BaseFails: "o/proj\t1"}
	if m != wantMem {
		t.Errorf("memory = %#v; want %#v", m, wantMem)
	}
	if w.stderr.Len() != 0 {
		t.Errorf("stderr = %q; want nothing before a third failed pass", w.stderr.String())
	}
}

// If two stories naming one repo whose list failed read it twice or printed its lines twice, this
// goes red.
func TestOpenStoryPRsSecondStoryOfAFailedRepo(t *testing.T) {
	w := reposTestNew(t)
	w.list("o/svc", "")
	m := Memory{}
	got := w.reads.OpenStoryPRs(&m, reposTestStories("svc", "svc"))
	if want := "= svc o/svc\n- svc\n"; got != want {
		t.Errorf("lines = %q; want %q", got, want)
	}
	if n := strings.Count(strings.Join(w.host.calls, "\n"), "pr list"); n != 1 {
		t.Errorf("gh pr list ran %d times; want 1", n)
	}
	if m.PRsFails != "\nsvc 1" {
		t.Errorf("counts = %q; want one failed pass", m.PRsFails)
	}
}

// If a name gh could not resolve stopped printing `- <name>` and counting a failed pass, or a pass
// that resolved it from the memory asked gh again, this goes red.
func TestOpenStoryPRsUnresolvedName(t *testing.T) {
	w := reposTestNew(t)
	delete(w.host.answers, "repo view git@github.com:o/svc.git --json nameWithOwner -q .nameWithOwner")
	m := Memory{}
	if got, want := w.reads.OpenStoryPRs(&m, reposTestStories("svc")), "- svc\n"; got != want {
		t.Errorf("lines = %q; want %q", got, want)
	}
	if m.PRsFails != "\nsvc 1" || m.Repos != "" {
		t.Errorf("memory = %#v; want one failed pass and no name", m)
	}
}

// If the warning came on a pass other than the third in a row, came again on the fourth, named the
// repo another way, or a read that worked did not clear the count, this goes red. The counts are
// those bash's open_prs_failed left over the same passes.
func TestOpenStoryPRsWarnsOnTheThirdPass(t *testing.T) {
	w := reposTestNew(t)
	w.list("o/svc", "")
	m := Memory{}
	for pass, want := range []string{"\nsvc 1", "\nsvc 2", "\nsvc 3", "\nsvc 4"} {
		w.stderr.Reset()
		w.reads.OpenStoryPRs(&m, reposTestStories("svc"))
		if m.PRsFails != want {
			t.Errorf("pass %d: counts = %q; want %q", pass+1, m.PRsFails, want)
		}
		wantErr := ""
		if pass == 2 {
			wantErr = reposTestWarn
		}
		if w.stderr.String() != wantErr {
			t.Errorf("pass %d: stderr = %q; want %q", pass+1, w.stderr.String(), wantErr)
		}
	}
	w.list("o/svc", "[]")
	if got := w.reads.OpenStoryPRs(&m, reposTestStories("svc")); got != "= svc o/svc\n" {
		t.Errorf("lines = %q; want the repo's line alone", got)
	}
	if m.PRsFails != "" {
		t.Errorf("counts = %q; want none once a read worked", m.PRsFails)
	}
}

// If the project's own repo were named "repo ." in the warning, this goes red.
func TestOpenStoryPRsWarnsForTheProject(t *testing.T) {
	w := reposTestNew(t)
	w.list("o/proj", "")
	w.reads.WarnAfter = 1
	w.reads.OpenStoryPRs(&Memory{}, reposTestStories(""))
	if !strings.HasPrefix(w.stderr.String(), "warning: wait --lead could not read the open PRs of the project's repo on 1 heads passes") {
		t.Errorf("stderr = %q; want the project's repo named", w.stderr.String())
	}
}

// If reposFailed or a cleared count changed the memory's lines in another way than bash's
// open_prs_failed and its awk did, a row goes red. Each want is what bash left.
func TestReposCounts(t *testing.T) {
	r := RepoReads{WarnAfter: 3, Stderr: &strings.Builder{}}
	m := Memory{}
	for _, step := range []struct{ fail, name, want string }{
		{"fail", "a", "\na 1"},
		{"fail", ".", "\na 1\n. 1"},
		{"fail", "a", "\n. 1\na 2"},
		{"clear", ".", "\na 2"},
		{"fail", "a", "\na 3"},
		{"clear", "a", ""},
		{"clear", "zz", ""},
	} {
		if step.fail == "fail" {
			r.reposFailed(&m, step.name)
		} else {
			m.PRsFails = reposDrop(m.PRsFails, step.name)
		}
		if m.PRsFails != step.want {
			t.Errorf("after %s %s: %q; want %q", step.fail, step.name, m.PRsFails, step.want)
		}
	}
}

// If a row stopped following one of the Python's rules, a row goes red. Each want is what the
// bash's Python printed for the same answer.
func TestReposRowRules(t *testing.T) {
	const check = `{"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "SUCCESS"}`
	pr := func(ref, roll, extra string) string {
		return `[{"url": "u", "headRefName": "` + ref + `", "headRefOid": "h", "statusCheckRollup": [` + roll +
			`], "createdAt": "2026-12-01T10:20:30Z", "mergeable": "MERGEABLE", "isCrossRepository": false` + extra + `}]`
	}
	for _, tc := range []struct {
		name, answer, want string
		ok                 bool
	}{
		{"a story PR", pr("story/a", check, ""), "a u h MERGEABLE green 1796120430\n", true},
		{"a fork PR is left out", pr("story/a", check, `, "isCrossRepository": true`), "", true},
		{"another branch is left out", pr("feature/a", check, ""), "", true},
		{"a rollup with only a StatusContext is not green", pr("story/a", `{"__typename": "StatusContext", "state": "SUCCESS"}`, ""), "a u h MERGEABLE not 1796120430\n", true},
		{"a pending check run is not green", pr("story/a", `{"__typename": "CheckRun", "status": "IN_PROGRESS", "conclusion": null}`, ""), "a u h MERGEABLE not 1796120430\n", true},
		{"a check run not completed does not pass on its conclusion", pr("story/a", `{"__typename": "CheckRun", "status": "IN_PROGRESS", "conclusion": "SUCCESS"}`, ""), "a u h MERGEABLE not 1796120430\n", true},
		{"a red check run is not green", pr("story/a", check+`, {"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "FAILURE"}`, ""), "a u h MERGEABLE not 1796120430\n", true},
		{"a lower-case conclusion passes", pr("story/a", `{"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "neutral"}`, ""), "a u h MERGEABLE green 1796120430\n", true},
		{"no mergeable is UNKNOWN", pr("story/a", check, `, "mergeable": null`), "a u h UNKNOWN green 1796120430\n", true},
		{"an offset and a fraction give the integer epoch", pr("story/a", check, `, "createdAt": "2026-12-01T10:20:30.999999+05:30"`), "a u h MERGEABLE green 1796100630\n", true},
		{"a fraction before the epoch cuts toward zero", pr("story/a", check, `, "createdAt": "1969-12-31T23:59:59.5+00:00"`), "a u h MERGEABLE green 0\n", true},
		{"a malformed createdAt fails the repo", pr("story/a", check, `, "createdAt": "2026-13-01T00:00:00Z"`), "", false},
		{"a malformed createdAt on a fork is never read", pr("story/a", check, `, "createdAt": "x", "isCrossRepository": true`), "", true},
		{"an answer that is not a list fails the repo", `{"a": 1}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := reposRows([]byte(tc.answer))
			if got != tc.want || ok != tc.ok {
				t.Errorf("reposRows = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// reposTestCases is every answer under testdata/repos, each with the Python's output recorded in
// its .want file (testdata/repos/README.md).
var reposTestCases = []string{
	"bad_created", "bad_utf8", "bom", "conclusion_list", "created_missing", "created_number", "empty",
	"no_prs", "not_a_list", "not_json", "ref_number", "roll_dict", "roll_green_then_junk",
	"roll_junk_no_check_run", "roll_red_then_junk", "roll_string", "rows", "state_number", "surrogate",
	"url_missing",
}

// If reposRows read any recorded answer differently from the bash's Python, printing other rows or
// passing an answer the Python failed on, its case goes red.
func TestReposRowsAsPython(t *testing.T) {
	for _, name := range reposTestCases {
		t.Run(name, func(t *testing.T) {
			answer, err := os.ReadFile(filepath.Join("testdata", "repos", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			rec, err := os.ReadFile(filepath.Join("testdata", "repos", name+".want"))
			if err != nil {
				t.Fatal(err)
			}
			head, out, _ := strings.Cut(string(rec), "\n")
			got, ok := reposRows(answer)
			if want := head == "exit 0"; ok != want {
				t.Fatalf("reposRows ok = %v; the Python's %s", ok, head)
			}
			if ok && got != out {
				t.Errorf("rows:\n%s\nthe Python's:\n%s", got, out)
			}
		})
	}
}

// If a malformed createdAt in a story PR stopped failing the repo's whole read, as the Python's
// exception does, the repo's other rows would print and its count of failed passes clear: this goes red.
func TestOpenStoryPRsMalformedCreatedAt(t *testing.T) {
	w := reposTestNew(t)
	answer, err := os.ReadFile(filepath.Join("testdata", "repos", "bad_created.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.list("o/svc", string(answer))
	m := Memory{PRsFails: "\nsvc 1"}
	if got, want := w.reads.OpenStoryPRs(&m, reposTestStories("svc")), "= svc o/svc\n- svc\n"; got != want {
		t.Errorf("lines = %q; want %q", got, want)
	}
	if m.PRsFails != "\nsvc 2" {
		t.Errorf("counts = %q; want a second failed pass", m.PRsFails)
	}
}
