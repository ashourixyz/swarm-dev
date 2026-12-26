package reconcile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

const (
	endsTestHub = "https://github.com/o/r.git"
	endsTestOld = "board/old\tMERGED\thttps://github.com/o/r/pull/1\tan older run's row\n"
)

var (
	endsTestHead = strings.Repeat("b", 40)
	endsTestName = regexp.MustCompile(`([^\s{]+): pullRequests?\(`) // each alias of a query
)

// endsTestRig is a readsTestRig over a project with a commit and real git worktrees. lists is how many
// times git listed them, and list, when set, answers that list in git's place.
type endsTestRig struct {
	*readsTestRig
	lists int
	list  func() (iface.GitResult, error)
}

// newEndsTestRig makes c's project, .swarm/ in it, and a worktree at each path of trees (under the case's
// root) on a new branch of that name.
func newEndsTestRig(t *testing.T, c readsTestCase, trees map[string]string) *endsTestRig {
	t.Helper()
	if c.origins == nil {
		c.origins = map[string]string{"project": endsTestHub}
	}
	r := &endsTestRig{readsTestRig: newReadsTestRig(t, c)}
	project := r.d.FM.ProjectDir
	r.ok(os.MkdirAll(project+"/.swarm", 0o755))
	r.git("-C", project, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start")
	for path, branch := range trees {
		r.git("-C", project, "worktree", "add", "-q", "-b", branch, filepath.Join(r.root, path))
	}
	r.d.Repo = r
	return r
}

// Run is git, its worktree list counted and answered by list when that is set.
func (r *endsTestRig) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "worktree" {
		r.lists++
		if call.Bound <= 0 || call.Bound > buildGitWait {
			r.t.Errorf("git worktree list may run for %s; want a bound within %s", call.Bound, buildGitWait)
		}
		if r.list != nil {
			return r.list()
		}
	}
	return r.readsTestRig.Run(call)
}

// file is what pr-ends.tsv holds, "none" when it is not there.
func (r *endsTestRig) file() string {
	r.t.Helper()
	b, err := os.ReadFile(r.d.FM.ProjectDir + tidy.EndsFile)
	if errors.Is(err, os.ErrNotExist) {
		return "none"
	}
	r.ok(err)
	return string(b)
}

// aliases is the aliases of the n-th gh call's query.
func (r *endsTestRig) aliases(n int) []string {
	var names []string
	for _, m := range endsTestName.FindAllStringSubmatch(r.calls[n], -1) {
		names = append(names, m[1])
	}
	return names
}

func endsTestPR(alias, state, number string) string {
	return fmt.Sprintf(`"%s":{"nodes":[{"url":"%s","state":"%s","headRefOid":"%s"}]}`, alias, readsTestURL(number), state, endsTestHead)
}

func endsTestRow(branch, state, number string) string {
	return branch + "\t" + state + "\t" + readsTestURL(number) + "\t" + endsTestHead + "\n"
}

// endsTestStories is a story in review with two PRs and a ready one with its worktree: a query for them
// holds p1, p2, h_s and o_s.
func endsTestStories() map[string]string {
	return map[string]string{"stories/a.md": readsTestItem("review", readsTestURL("1")+" "+readsTestURL("2"), ""), "stories/s.md": readsTestItem("ready", "", "")}
}

// If reconcile asks of another branch than the worktrees', names an alias from the branch, records an open
// PR or reads an end as a story's PR, this goes red.
func TestEndsRecordsEachEndedBranch(t *testing.T) {
	answer := readsTestAnswer(strings.Join([]string{endsTestPR("e0", "OPEN", "7"), endsTestPR("e1", "MERGED", "8"), endsTestPR("e2", "CLOSED", "9"),
		readsTestBranch("s", readsTestURL("5"), 0)}, ","))
	r := newEndsTestRig(t, readsTestCase{board: map[string]string{"stories/s.md": readsTestItem("ready", "", "")}, gh: []readsTestGh{{answer, "", 0}}},
		map[string]string{"project-wt/_board-x": "board/x", "project-wt/release-v1.2.3": "release/v1.2.3", "project-wt/_board-scope-a": "board/scope-a.b-c", "project-wt/s": "story/s"})
	s, err := r.d.ReadAll()
	r.ok(err)
	if want := endsTestRow("board/x", "MERGED", "8") + endsTestRow("release/v1.2.3", "CLOSED", "9"); r.file() != want {
		t.Errorf("pr-ends.tsv holds\n%s\nwant\n%s", r.file(), want)
	}
	if len(r.calls) != 1 {
		t.Fatalf("gh ran %d times; want the ends in the stories' call: %q", len(r.calls), r.calls)
	}
	if got, want := r.aliases(0), []string{"e0", "e1", "e2", "h_s", "o_s"}; !slices.Equal(got, want) {
		t.Errorf("the query's aliases are %q; want %q", got, want)
	}
	for i, branch := range []string{"board/scope-a.b-c", "board/x", "release/v1.2.3"} {
		want := fmt.Sprintf(` e%d: pullRequests(headRefName: "%s", first: 1, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { url state headRefOid } }`, i, branch)
		if !strings.Contains(r.calls[0], want) {
			t.Errorf("the query lacks %q: %s", want, r.calls[0])
		}
	}
	if got, want := readsTestStates(s), "@story/s "+readsTestURL("5")+" "+strings.Repeat("a", 40)+"\nasked o/r s\no/r#5 MERGED"; got != want {
		t.Errorf("the stories' reads are\n%s\nwant\n%s", got, want)
	}
}

// If a read that did not say how every end stands writes the file, tidy acts on half an answer; if it fails
// the stories' reads, a merge stops on it. Either way this goes red.
func TestEndsLeavesTheFileOnAFailedRead(t *testing.T) {
	const stories = `"p1":{"state":"MERGED"},"p2":{"state":"OPEN"},` + `"h_s":{"nodes":[]},"o_s":{"totalCount":0}`
	const read = "@story/s - -\nasked o/r s\no/r#1 MERGED\no/r#2 OPEN"
	merged := endsTestPR("e0", "MERGED", "8")
	porcelain := "worktree /x\nHEAD " + endsTestHead + "\nbranch refs/heads/board/x\n"
	failed := func(res iface.GitResult, err error) func() (iface.GitResult, error) {
		return func() (iface.GitResult, error) { return res, err }
	}
	for _, tc := range []struct {
		name string
		gh   readsTestGh
		list func() (iface.GitResult, error)
		cut  bool
		want string // the stories' reads
	}{
		{name: "git fails", list: failed(iface.GitResult{Code: 128, Stdout: porcelain}, nil), gh: readsTestGh{readsTestAnswer(stories), "", 0}, want: read},
		{name: "git does not start", list: failed(iface.GitResult{}, errors.New("no git")), gh: readsTestGh{readsTestAnswer(stories), "", 0}, want: read},
		{name: "git is cut off by its bound", list: failed(iface.GitResult{TimedOut: true, Stdout: porcelain}, nil), gh: readsTestGh{readsTestAnswer(stories), "", 0}, want: read},
		{name: "gh fails", gh: readsTestGh{"", "HTTP 502\n", 1}, want: "asked o/r s"},
		{name: "gh fails with an answer", gh: readsTestGh{readsTestAnswer(stories + "," + merged), "gh: Could not resolve\n", 1}, want: read},
		{name: "gh is cut short with an answer", gh: readsTestGh{readsTestAnswer(stories + "," + merged), "", 0}, cut: true, want: "asked o/r s"},
		{name: "a null alias", gh: readsTestGh{readsTestAnswer(stories + `,"e0":null`), "", 0}, want: read},
		{name: "an alias left out", gh: readsTestGh{readsTestAnswer(stories), "", 0}, want: read},
		{name: "a null list of PRs", gh: readsTestGh{readsTestAnswer(stories + `,"e0":{"nodes":null}`), "", 0}, want: read},
		{name: "a null PR", gh: readsTestGh{readsTestAnswer(stories + `,"e0":{"nodes":[null]}`), "", 0}, want: read},
		{name: "a PR with no head", gh: readsTestGh{readsTestAnswer(stories + `,"e0":{"nodes":[{"url":"u","state":"MERGED"}]}`), "", 0}, want: read},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newEndsTestRig(t, readsTestCase{board: endsTestStories(), gh: []readsTestGh{tc.gh}}, map[string]string{"project-wt/_board-x": "board/x", "project-wt/s": "story/s"})
			r.write("project"+tidy.EndsFile, endsTestOld, 0o644)
			r.list = tc.list
			if tc.cut {
				r.block, r.d.ReadWait = true, 10*time.Millisecond
			}
			s, err := r.d.ReadAll()
			if err != nil || readsTestStates(s) != tc.want {
				t.Errorf("the stories' reads are\n%s (%v)\nwant\n%s", readsTestStates(s), err, tc.want)
			}
			if r.file() != endsTestOld {
				t.Errorf("pr-ends.tsv holds %q; want it as it was", r.file())
			}
			if got := slices.Contains(r.aliases(0), "e0"); got != (tc.list == nil) {
				t.Errorf("the query's aliases are %q; want e0 only when git listed the worktrees", r.aliases(0))
			}
			if said := strings.Contains(r.err.String(), "git could not list the worktrees"); said != (tc.list != nil) {
				t.Errorf("stderr is %q; want a line on the list only when git failed", r.err.String())
			}
		})
	}
}

// If a rate limit that refused the ends' own call ends reconcile, a worktree stops a merge that had nothing
// to read; if one that refused a story's read does not, its PR reads as unread. This goes red.
func TestEndsRateLimited(t *testing.T) {
	refused := readsTestGh{"", "gh: API rate limit already exceeded for user ID 1.\n", 1}
	for name, tc := range map[string]struct {
		board map[string]string
		stops bool
	}{"the ends alone": {nil, false}, "with a story's PRs": {endsTestStories(), true}} {
		t.Run(name, func(t *testing.T) {
			r := newEndsTestRig(t, readsTestCase{board: tc.board, gh: []readsTestGh{refused}}, map[string]string{"project-wt/_board-x": "board/x"})
			r.write("project"+tidy.EndsFile, endsTestOld, 0o644)
			_, err := r.d.ReadAll()
			var limit *RateLimitError
			if errors.As(err, &limit) != tc.stops || !tc.stops && err != nil {
				t.Errorf("ReadAll's error is %v; want a rate limit's: %v", err, tc.stops)
			}
			if r.file() != endsTestOld || len(r.calls) != 1 {
				t.Errorf("pr-ends.tsv holds %q after gh calls %q; want it as it was after one", r.file(), r.calls)
			}
		})
	}
}

// If a branch with no worktree right under project-wt/, or one that is no board/<name> or release/v<rest>
// of plain characters, is asked, a name can break the stories' query: this goes red.
func TestEndsAsksOnlyPlainNamesWithAWorktree(t *testing.T) {
	r := newEndsTestRig(t, readsTestCase{gh: []readsTestGh{{readsTestAnswer(endsTestPR("e0", "MERGED", "8")), "", 0}}}, map[string]string{
		"project-wt/_board-x": "board/x", "elsewhere/y": "board/y", "project-wt/deep/z": "board/z", "project-wt/quote": `board/a"b`, "project-wt/plus": "board/a+b",
		"project-wt/two": "board/a/b", "project-wt/release-1": "release/1", "project-wt/release-gate": "story/release-gate", "project-wt/xboard": "xboard/x"})
	r.git("-C", r.d.FM.ProjectDir, "branch", "board/no-tree")
	r.git("-C", r.d.FM.ProjectDir, "worktree", "add", "-q", "--detach", r.root+"/project-wt/detached")
	_, err := r.d.ReadAll()
	r.ok(err)
	if len(r.calls) != 1 || !slices.Equal(r.aliases(0), []string{"e0"}) || !strings.Contains(r.calls[0], `"board/x"`) {
		t.Errorf("gh calls %q; want one that asks of board/x alone", r.calls)
	}
	if want := endsTestRow("board/x", "MERGED", "8"); r.file() != want {
		t.Errorf("pr-ends.tsv holds %q; want %q", r.file(), want)
	}
}

// If a project-wt/ behind a symlink reads as another folder, its worktrees are never asked of: this goes red.
func TestEndsFollowsASymlink(t *testing.T) {
	r := newEndsTestRig(t, readsTestCase{gh: []readsTestGh{{readsTestAnswer(endsTestPR("e0", "MERGED", "8")), "", 0}}}, nil)
	r.ok(os.MkdirAll(r.root+"/disk", 0o755))
	r.ok(os.Symlink(r.root+"/disk", r.root+"/project-wt"))
	r.git("-C", r.d.FM.ProjectDir, "worktree", "add", "-q", "-b", "board/x", r.root+"/disk/_board-x")
	_, err := r.d.ReadAll()
	r.ok(err)
	if want := endsTestRow("board/x", "MERGED", "8"); r.file() != want {
		t.Errorf("pr-ends.tsv holds %q; want %q", r.file(), want)
	}
}

// If a PR that is open again keeps its row, tidy removes the worktree it is worked on in; if a run with no
// ended PR makes the file, an empty one reads as a record. Either way this goes red.
func TestEndsOfAnOpenPR(t *testing.T) {
	for name, tc := range map[string]struct{ alias, old, want string }{
		"open, no file":  {endsTestPR("e0", "OPEN", "8"), "", "none"},
		"open, a row":    {endsTestPR("e0", "OPEN", "8"), endsTestRow("board/x", "MERGED", "8"), ""},
		"no PR, no file": {`"e0":{"nodes":[]}`, "", "none"},
		"no PR, a row":   {`"e0":{"nodes":[]}`, endsTestRow("board/x", "CLOSED", "8"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newEndsTestRig(t, readsTestCase{gh: []readsTestGh{{readsTestAnswer(tc.alias), "", 0}}}, map[string]string{"project-wt/_board-x": "board/x"})
			if tc.old != "" {
				r.write("project"+tidy.EndsFile, tc.old, 0o644)
			}
			_, err := r.d.ReadAll()
			r.ok(err)
			if r.file() != tc.want {
				t.Errorf("pr-ends.tsv holds %q; want %q", r.file(), tc.want)
			}
		})
	}
}

// If a project with no board or release worktree pays a gh call, changes a query or touches the file, this
// goes red, and so it does when one with no project-wt/ runs git worktree list.
func TestEndsNoWorktreeChangesNothing(t *testing.T) {
	stories := map[string]string{"stories/a.md": readsTestItem("review", readsTestURL("1")+" "+readsTestURL("2"), "")}
	const query = "api\tgraphql\t-f\t" + `query=query { repository(owner: "o", name: "r") { p1: pullRequest(number: 1) { state } p2: pullRequest(number: 2) { state } } }` + "\t"
	for name, tc := range map[string]struct {
		trees map[string]string
		board map[string]string
		calls []string
		lists int
	}{
		"no project-wt/":                    {nil, stories, []string{query}, 0},
		"no project-wt/, nothing to read":   {nil, nil, nil, 0},
		"a story's worktree":                {map[string]string{"project-wt/s": "story/s"}, stories, []string{query}, 1},
		"a story's, and nothing to read":    {map[string]string{"project-wt/s": "story/s"}, nil, nil, 1},
		"a board worktree somewhere else":   {map[string]string{"elsewhere/x": "board/x"}, stories, []string{query}, 0},
		"a name that is not asked, and s's": {map[string]string{"project-wt/s": "story/s", "project-wt/p": "board/a+b"}, stories, []string{query}, 1},
	} {
		for _, old := range []string{"", endsTestOld} {
			t.Run(fmt.Sprintf("%s, file %v", name, old != ""), func(t *testing.T) {
				r := newEndsTestRig(t, readsTestCase{board: tc.board, gh: []readsTestGh{{readsTestAnswer(`"p1":{"state":"OPEN"},"p2":{"state":"OPEN"}`), "", 0}}}, tc.trees)
				want := "none"
				if old != "" {
					want = old
					r.write("project"+tidy.EndsFile, old, 0o644)
				}
				_, err := r.d.ReadAll()
				r.ok(err)
				if !slices.Equal(r.calls, tc.calls) || r.lists != tc.lists || r.file() != want {
					t.Errorf("gh calls %q, %d worktree lists, file %q; want %q, %d and %q", r.calls, r.lists, r.file(), tc.calls, tc.lists, want)
				}
			})
		}
	}
}

// If a story's read and the ends each ask gh for the project's name, an origin under an ssh alias costs a
// second call: this goes red. A project gh cannot name asks for no end.
func TestEndsNamesTheRepoOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		view readsTestGh
		want string
		n    int
	}{
		"named":     {readsTestGh{"o/r\n", "", 0}, endsTestRow("board/x", "MERGED", "8"), 2},
		"not named": {readsTestGh{"", "HTTP 502\n", 1}, "none", 1},
	} {
		t.Run(name, func(t *testing.T) {
			answer := readsTestAnswer(readsTestBranch("s", "", 0) + "," + endsTestPR("e0", "MERGED", "8"))
			r := newEndsTestRig(t, readsTestCase{origins: map[string]string{"project": "git@work:o/r.git"}, board: map[string]string{"stories/s.md": readsTestItem("ready", "", "")},
				gh: []readsTestGh{tc.view, {answer, "", 0}}}, map[string]string{"project-wt/_board-x": "board/x", "project-wt/s": "story/s"})
			_, err := r.d.ReadAll()
			r.ok(err)
			if len(r.calls) != tc.n || r.file() != tc.want {
				t.Errorf("gh calls %q, file %q; want %d and %q", r.calls, r.file(), tc.n, tc.want)
			}
		})
	}
}

// If the ends of a second call are read under the first's names, or a second call that failed leaves its
// branches out of a file written whole, this goes red. 51 ends take two calls.
func TestEndsOverTwoCalls(t *testing.T) {
	first := make([]string, readsBatchMax)
	for i := range first {
		first[i] = fmt.Sprintf(`"e%d":{"nodes":[]}`, i)
	}
	for name, tc := range map[string]struct {
		second readsTestGh
		want   string
	}{
		"both answer":      {readsTestGh{readsTestAnswer(endsTestPR("e0", "CLOSED", "8")), "", 0}, endsTestRow("board/x50", "CLOSED", "8")},
		"the second fails": {readsTestGh{"", "HTTP 502\n", 1}, endsTestOld},
	} {
		t.Run(name, func(t *testing.T) {
			r := newEndsTestRig(t, readsTestCase{trees: []string{"project-wt"}, gh: []readsTestGh{{readsTestAnswer(strings.Join(first, ",")), "", 0}, tc.second}}, nil)
			r.write("project"+tidy.EndsFile, endsTestOld, 0o644)
			r.list = func() (iface.GitResult, error) {
				var out strings.Builder
				for i := range readsBatchMax + 1 {
					fmt.Fprintf(&out, "worktree %s/project-wt/%d\nHEAD %s\nbranch refs/heads/board/x%02d\n\n", r.root, i, endsTestHead, i)
				}
				return iface.GitResult{Stdout: out.String()}, nil
			}
			_, err := r.d.ReadAll()
			r.ok(err)
			if len(r.calls) != 2 || r.file() != tc.want {
				t.Errorf("%d gh calls, file %q; want 2 and %q", len(r.calls), r.file(), tc.want)
			}
		})
	}
}

// If a file that cannot be written fails the read, or says nothing, this goes red.
func TestEndsUnwritableFile(t *testing.T) {
	r := newEndsTestRig(t, readsTestCase{gh: []readsTestGh{{readsTestAnswer(endsTestPR("e0", "MERGED", "8")), "", 0}}}, map[string]string{"project-wt/_board-x": "board/x"})
	r.ok(os.Remove(r.d.FM.ProjectDir + "/.swarm"))
	_, err := r.d.ReadAll()
	if err != nil || !strings.HasPrefix(r.err.String(), "swarm: reconcile: cannot write "+r.d.FM.ProjectDir+tidy.EndsFile+": ") {
		t.Errorf("ReadAll's error is %v and stderr %q; want no error and a line naming the file", err, r.err.String())
	}
}
