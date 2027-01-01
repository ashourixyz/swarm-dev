package reconcile

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readsTestFile holds what the bash gave for each of readsTestCases.
const readsTestFile = "testdata/reads/recorded.json"

// readsTestFrom, when set, is the absolute root of a tree whose bin/lib/board.sh still has pr_batch:
// TestReadsRecord then writes readsTestFile from it.
var readsTestFrom = flag.String("reconcile-reads-record", "", "record "+readsTestFile+" from this repo root's bin/lib/board.sh")

// readsTestGh is one gh call's answer.
type readsTestGh struct {
	out, err string
	exit     int
}

// readsTestCase is one run of a rule: key and nwo take arg (a URL, a folder under the case's root),
// reads the board, batch the reads, and state the reads first and then the URL arg.
type readsTestCase struct {
	rule, name string
	arg        string
	board      map[string]string // a path under the board: the file's text
	trees      []string          // the worktrees that are there, under the case's root
	origins    map[string]string // a repo's folder under the case's root: its origin's URL, "" for none
	reads      []string
	gh         []readsTestGh // each gh call's answer, in turn; one past them fails
}

func readsTestItem(status, prs, repo string) string {
	return "---\nstatus: " + status + "\nprs: " + prs + "\nrepo: " + repo + "\n---\n"
}

func readsTestURL(n string) string { return "https://github.com/o/r/pull/" + n }

// readsTestMany is n reads of kind in o/r, named prefix1 to prefix<n>.
func readsTestMany(kind, prefix string, n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("o/r %s %s%d", kind, prefix, i+1))
	}
	return out
}

// readsTestAnswer is a graphql answer holding aliases.
func readsTestAnswer(aliases string) string {
	return `{"data":{"repository":{` + aliases + `}}}`
}

// readsTestBranch is the two aliases of a branch: its merged PR's URL, "" for none, and its open count.
func readsTestBranch(alias, url string, open int) string {
	node := ""
	if url != "" {
		node = `{"url":"` + url + `","headRefOid":"` + strings.Repeat("a", 40) + `"}`
	}
	return fmt.Sprintf(`"h_%s":{"nodes":[%s]},"o_%s":{"totalCount":%d}`, alias, node, alias, open)
}

func readsTestCases() []readsTestCase {
	const (
		hub  = "https://github.com/o/r.git"
		work = "git@work:o/other.git" // an ssh alias, which only gh can name
	)
	ready := readsTestItem("ready", "", "other")
	partial := readsTestAnswer(`"p1":{"state":"MERGED"},"p2":null`)
	moved := readsTestAnswer(readsTestBranch("a_b", "https://github.com/new/name/pull/7", 0))
	two := []string{"o/r pr 1", "o/r pr 2"}
	none := readsTestGh{"", "HTTP 502\n", 1}
	cases := []readsTestCase{
		{rule: "reads", name: "review, ready and held items, and branches", origins: map[string]string{"project": hub},
			trees: []string{"project-wt/b", "project-wt/c", "project-wt/d", "project-wt/e", "project-wt/f", "project-wt/j", "project-wt/w", "project-wt/y"},
			board: map[string]string{
				"stories/a.md":      readsTestItem("review", readsTestURL("1")+" https://github.com/o/z/pull/9", ""),
				"stories/b.md":      readsTestItem("ready", readsTestURL("2"), ""),
				"stories/c.md":      readsTestItem("blocked", readsTestURL("3")+"  "+readsTestURL("4"), ""),
				"stories/d.md":      readsTestItem("blocked", "", ""),
				"stories/e.md":      readsTestItem("review", "", ""),
				"stories/f.md":      readsTestItem("ready", "", ""),
				"stories/g.md":      readsTestItem("ready", "", ""),
				"stories/h.md":      readsTestItem("done", readsTestURL("5"), ""),
				"stories/j.md":      readsTestItem("review", "not-a-pr "+readsTestURL("6"), ""),
				"stories/README.md": readsTestItem("review", readsTestURL("7"), ""),
				"epics/w.md":        readsTestItem("review", readsTestURL("8"), ""),
				"epics/x.md":        readsTestItem("ready", readsTestURL("10"), ""),
				"epics/y.md":        readsTestItem("review", "", ""),
			}},
		{rule: "reads", name: "one origin read per repo", origins: map[string]string{"project": hub, "repos/other": work},
			trees: []string{"repos/other-wt/a", "repos/other-wt/b", "repos/other-wt/c", "project-wt/p", "project-wt/q"},
			board: map[string]string{"stories/a.md": ready, "stories/b.md": ready, "stories/c.md": ready,
				"stories/p.md": readsTestItem("ready", "", ""), "stories/q.md": readsTestItem("ready", "", "")},
			gh: []readsTestGh{{"o/other\n", "", 0}}},
		{rule: "reads", name: "a repo gh cannot name is asked once", origins: map[string]string{"project": hub, "repos/other": work},
			trees: []string{"repos/other-wt/a", "repos/other-wt/b"},
			board: map[string]string{"stories/a.md": ready, "stories/b.md": ready}, gh: []readsTestGh{none}},
		{rule: "reads", name: "a repo that is not there, or has no origin", origins: map[string]string{"project": ""},
			trees: []string{"project-wt/a", "repos/other-wt/b"},
			board: map[string]string{"stories/a.md": readsTestItem("ready", readsTestURL("1"), ""), "stories/b.md": ready}},

		{rule: "batch", name: "nothing to read"},
		{rule: "batch", name: "1 PR", reads: readsTestMany("pr", "", 1)},
		{rule: "batch", name: "2 PRs", reads: readsTestMany("pr", "", 2), gh: []readsTestGh{{readsTestAnswer(`"p1":{"state":"OPEN"},"p2":{"state":"CLOSED"}`), "", 0}}},
		{rule: "batch", name: "51 PRs", reads: readsTestMany("pr", "", 51),
			gh: []readsTestGh{{readsTestAnswer(`"p1":{"state":"OPEN"}`), "", 0}, {readsTestAnswer(`"p9":{"state":"MERGED"}`), "", 0}}},
		{rule: "batch", name: "1 branch", reads: readsTestMany("branch", "a-b-", 1),
			gh: []readsTestGh{{readsTestAnswer(readsTestBranch("a_b_1", readsTestURL("7"), 0)), "", 0}}},
		{rule: "batch", name: "2 branches", reads: readsTestMany("branch", "a-b-", 2),
			gh: []readsTestGh{{readsTestAnswer(readsTestBranch("a_b_1", "", 0) + "," + readsTestBranch("a_b_2", readsTestURL("7"), 0)), "", 0}}},
		{rule: "batch", name: "51 branches", reads: readsTestMany("branch", "a-b-", 51)},
		{rule: "batch", name: "51 PRs and branches", reads: slices.Concat(readsTestMany("pr", "", 26), readsTestMany("branch", "s", 25))},
		{rule: "batch", name: "a repo with one PR is left out", reads: []string{"o/z pr 9", "o/r pr 2", "o/r pr 1", "a/b branch s"}},
		{rule: "batch", name: "one PR on two items", reads: []string{"o/r pr 1", "o/r pr 1"}},
		{rule: "batch", name: "a null alias", reads: two, gh: []readsTestGh{{partial, "", 0}}},
		{rule: "batch", name: "an open PR hides the merged one", reads: readsTestMany("branch", "a", 1),
			gh: []readsTestGh{{readsTestAnswer(readsTestBranch("a1", readsTestURL("7"), 2)), "", 0}}},
		{rule: "batch", name: "a null count of open PRs", reads: readsTestMany("branch", "a", 1),
			gh: []readsTestGh{{readsTestAnswer(`"h_a1":{"nodes":[{"url":"` + readsTestURL("7") + `","headRefOid":"b"}]},"o_a1":null`), "", 0}}},
		{rule: "batch", name: "a merged PR under a moved repo", reads: []string{"o/r branch a-b"}, gh: []readsTestGh{{moved, "", 0}}},
		{rule: "batch", name: "a failed gh with a partial answer", reads: two, gh: []readsTestGh{{partial, "gh: Could not resolve to a PullRequest\n", 1}}},
		{rule: "batch", name: "a failed gh with no answer", reads: append([]string{"a/b branch s"}, two...), gh: []readsTestGh{none, {partial, "", 0}}},
		{rule: "batch", name: "an answer that is not JSON", reads: two, gh: []readsTestGh{{"<html>", "", 0}}},
		{rule: "batch", name: "a repo GitHub does not have", reads: two, gh: []readsTestGh{{`{"data":{"repository":null}}`, "gh: no repo\n", 1}}},

		{rule: "state", name: "from the batch", arg: readsTestURL("1"), reads: two, gh: []readsTestGh{{partial, "", 1}}},
		{rule: "state", name: "a null alias from gh pr view", arg: readsTestURL("2"), reads: two, gh: []readsTestGh{{partial, "", 1}, {`{"state":"OPEN"}`, "", 0}}},
		{rule: "state", name: "a repo's one PR from gh pr view", arg: readsTestURL("1"), reads: two[:1], gh: []readsTestGh{{`{"state":"CLOSED"}`, "", 0}}},
		{rule: "state", name: "a moved repo's PR from the batch", arg: "https://github.com/new/name/pull/7", reads: []string{"o/r branch a-b"}, gh: []readsTestGh{{moved, "", 0}}},
		{rule: "state", name: "a failed gh pr view", arg: readsTestURL("1"), gh: []readsTestGh{none}},
		{rule: "state", name: "a failed gh pr view with an answer", arg: readsTestURL("1"), gh: []readsTestGh{{`{"state":"OPEN"}`, "", 1}}},
		{rule: "state", name: "an answer with no state", arg: readsTestURL("1"), gh: []readsTestGh{{`{}`, "", 0}}},
		{rule: "state", name: "a URL that is no PR's", arg: "not-a-pr", gh: []readsTestGh{{"", "no pull requests found\n", 1}}},
	}
	for _, url := range []string{readsTestURL("7"), readsTestURL("007"), "https://github.com/a.b/c_d-e/pull/12", readsTestURL("7") + "/files",
		readsTestURL(""), "http://github.com/o/r/pull/7", "https://github.com/o/pull/7", "https://gitlab.com/o/r/pull/7", "x" + readsTestURL("7"), ""} {
		cases = append(cases, readsTestCase{rule: "key", name: "URL " + url, arg: url})
	}
	for _, url := range []string{hub, "https://github.com/o/r", "https://user@github.com/o/r.git", "git@github.com:o/r.git", "ssh://git@github.com/o/r.git",
		"https://github.com/o/.git", "https://github.com/o/r/", work, ""} {
		cases = append(cases, readsTestCase{rule: "nwo", name: "origin " + url, arg: "project", origins: map[string]string{"project": url}, gh: []readsTestGh{{"me/named\n", "", 0}}})
	}
	return append(cases,
		readsTestCase{rule: "nwo", name: "gh names no repo", arg: "project", origins: map[string]string{"project": work}, gh: []readsTestGh{{"\n", "", 0}}},
		readsTestCase{rule: "nwo", name: "gh fails", arg: "project", origins: map[string]string{"project": work}, gh: []readsTestGh{{"o/r\n", "HTTP 502\n", 1}}})
}

// readsTestRow is what one case gave: gh's calls, each argument ended by a tab, then the rule's stdout,
// stderr and exit code.
type readsTestRow struct {
	Name  string   `json:"name"`
	Calls []string `json:"calls"`
	Out   string   `json:"out"`
	Err   string   `json:"err"`
	Code  int      `json:"code"`
}

// readsTestRig is one case's project, and the git and gh its reads go through.
type readsTestRig struct {
	t         *testing.T
	c         readsTestCase
	root      string
	d         ReadsDeps
	err       strings.Builder
	calls     []string
	origins   int               // how many times git ran
	resets    map[string]string // what gh api rate_limit prints, by the budget's key
	deadlines []time.Duration
	block     bool // each gh call runs until its context ends
	iface.Repo
}

func newReadsTestRig(t *testing.T, c readsTestCase) *readsTestRig {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &readsTestRig{t: t, c: c, root: t.TempDir(), Repo: git.Repo{}}
	for dir, url := range c.origins {
		r.git("init", "-q", filepath.Join(r.root, dir))
		if url != "" {
			r.git("-C", filepath.Join(r.root, dir), "remote", "add", "origin", url)
		}
	}
	for _, tree := range c.trees {
		if err := os.MkdirAll(filepath.Join(r.root, tree), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for rel, text := range c.board {
		r.write("project/board/"+rel, text, 0o644)
	}
	project := r.root + "/project"
	r.d = ReadsDeps{FM: frontmatter.Reader{Store: store.Files{}, Board: project + "/board", ProjectDir: project},
		ReposDir: r.root + "/repos", Repo: r, Host: readsTestHost{r}, WorktreeFor: boardstate.WorktreeFor, Err: &r.err}
	return r
}

func (r *readsTestRig) git(args ...string) {
	r.t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		r.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

func (r *readsTestRig) write(rel, text string, mode os.FileMode) {
	r.t.Helper()
	p := filepath.Join(r.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), mode); err != nil {
		r.t.Fatal(err)
	}
}

// Run is git, counted.
func (r *readsTestRig) Run(call iface.GitCall) (iface.GitResult, error) {
	r.origins++
	return r.Repo.Run(call)
}

// readsTestHost is gh giving the case's answers in turn, and api rate_limit the rig's resets.
type readsTestHost struct{ r *readsTestRig }

func (h readsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	r, left := h.r, time.Duration(-1)
	if at, ok := ctx.Deadline(); ok {
		left = time.Until(at)
	}
	r.deadlines = append(r.deadlines, left)
	if args[0] == "api" && args[1] == "rate_limit" {
		for key, reset := range r.resets {
			if strings.HasPrefix(args[3], ".resources."+key+" ") {
				return iface.GhResult{Stdout: []byte(reset)}
			}
		}
		return iface.GhResult{}
	}
	n := len(r.calls)
	r.calls = append(r.calls, strings.Join(args, "\t")+"\t")
	answer := readsTestGh{exit: 1}
	if n < len(r.c.gh) {
		answer = r.c.gh[n]
	}
	res := iface.GhResult{Stdout: []byte(answer.out), Stderr: []byte(answer.err), Exit: answer.exit}
	if r.block {
		<-ctx.Done()
		res.Exit, res.CutShort = -1, true
	}
	return res
}

func (r *readsTestRig) reads() []Read {
	var out []Read
	for _, line := range r.c.reads {
		w := strings.Fields(line)
		out = append(out, Read{w[0], w[1], w[2]})
	}
	return out
}

// run runs the case's rule in Go, its answer written as the bash writes it. A batch is written by
// readsTestStates.
func (r *readsTestRig) run() readsTestRow {
	row := readsTestRow{Name: r.c.name}
	switch r.c.rule {
	case "key":
		if nwo, number, ok := PRKey(r.c.arg); ok {
			row.Out = nwo + " " + number + "\n"
		} else {
			row.Code = 1
		}
	case "nwo":
		nwo, err := r.d.RepoNWO(r.root + "/" + r.c.arg)
		r.ok(err)
		if row.Out = nwo + "\n"; nwo == "" {
			row.Out, row.Code = "", 1
		}
	case "reads":
		reads, err := r.d.Reads()
		r.ok(err)
		for _, one := range reads {
			row.Out += one.String() + "\n"
		}
	case "batch":
		row.Out = readsTestStates(r.d.Batch(r.reads()))
	case "state":
		state, err := r.d.PRState(r.d.Batch(r.reads()), r.c.arg)
		if row.Out = state + "\n"; err != nil {
			row.Out, row.Code = "", 1
		}
	}
	row.Calls, row.Err = r.calls, r.err.String()
	return row
}

func (r *readsTestRig) ok(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

// readsTestStates is all that s holds, sorted: a line for each PR, branch and asked repo.
func readsTestStates(s PRStates) string {
	var lines []string
	for key, state := range s.prs {
		lines = append(lines, key+" "+state)
	}
	for _, slug := range slices.Sorted(maps.Keys(s.branches)) {
		url, head, _ := s.Branch(slug)
		lines = append(lines, "@story/"+slug+" "+url+" "+head)
	}
	for slug := range s.asked {
		_, _, nwo := s.Branch(slug)
		lines = append(lines, "asked "+nwo+" "+slug)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// readsTestDriver runs the rule $3 of a case at $2 with the functions cut out of the tree at $1. fm reads
// the file alone, as no case has board state, and repo_dir is base.RepoDir's rule, which bash asks the
// binary for. A batch's lines lose the queried repo before @, which no reader of them takes.
const readsTestDriver = `set -euo pipefail
src="$1"; export ROOT="$2"; rule="$3"; arg="$4"; reads="$5"
export LC_ALL=C PATH="${ROOT}/bin:${PATH}"
PROJECT_DIR="${ROOT}/project"; BOARD="${PROJECT_DIR}/board"
cut_fn() { sed -n "/^$1() {/,/^}/p" "${src}/bin/lib/board.sh"; }
cut_py() { sed -n "/^PR_BATCH_PY='/,/'\$/p" "${src}/bin/lib/board.sh"; }
for fn in board reconcile_gh pr_key repo_nwo pr_batch pr_batch_read reconcile_reads pr_state; do eval "$(cut_fn "${fn}")"; done
eval "$(grep -E '^(PR_BATCH_MAX|RECONCILE_READ_WAIT)=' "${src}/bin/lib/board.sh")"
eval "$(sed -n '/^within() {/,/^}/p' "${src}/bin/lib/merge.sh")"
eval "$(cut_py)"
eval "$(grep -E '^(json|worktree_for)\(\) ' "${src}/bin/swarm.sh")"
fm() { sed -n "s/^$2: *//p" "$1" | head -1; }
repo_dir() {
  if [[ -z "$1" ]]; then echo "${PROJECT_DIR}"; return 0; fi
  [[ -e "${ROOT}/repos/$1/.git" ]] && echo "${ROOT}/repos/$1"
}
PR_STATES=""; BRANCH_ASKED=""
case "${rule}" in
  key) pr_key "${arg}" ;;
  nwo) repo_nwo "${ROOT}/${arg}" ;;
  reads) reconcile_reads ;;
  batch) pr_batch "${reads}"
    { sed 's/^[^ ]*@/@/' <<< "${PR_STATES}"; sed 's/^./asked &/' <<< "${BRANCH_ASKED}"; } | { grep . || true; } | sort ;;
  state) pr_batch "${reads}"; pr_state "${arg}" ;;
esac
`

// readsTestStub is gh for the bash: it logs its arguments and gives the next answer under ${ROOT}/gh.
const readsTestStub = `#!/bin/bash
n="$(grep -c '' "${ROOT}/calls")"
printf '%s\t' "$@" >> "${ROOT}/calls"; echo >> "${ROOT}/calls"
[[ -e "${ROOT}/gh/${n}.exit" ]] || exit 1
cat "${ROOT}/gh/${n}.out"; cat "${ROOT}/gh/${n}.err" >&2
exit "$(cat "${ROOT}/gh/${n}.exit")"
`

// bash runs the case's rule with the bash of the tree at src. Python's traceback for an answer with no
// state, which Go has no line for, is left out of stderr.
func (r *readsTestRig) bash(src string) readsTestRow {
	r.t.Helper()
	r.write("bin/gh", readsTestStub, 0o755)
	r.write("calls", "", 0o644)
	for n, a := range r.c.gh {
		at := fmt.Sprintf("gh/%d.", n)
		r.write(at+"out", a.out, 0o644)
		r.write(at+"err", a.err, 0o644)
		r.write(at+"exit", fmt.Sprint(a.exit), 0o644)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", readsTestDriver, "reads", src, r.root, r.c.rule, r.c.arg, strings.Join(r.c.reads, "\n"))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		r.t.Fatal(err)
	}
	said, _, _ := strings.Cut(stderr.String(), "Traceback ")
	row := readsTestRow{Name: r.c.name, Out: stdout.String(), Err: said, Code: cmd.ProcessState.ExitCode()}
	if r.c.rule == "batch" {
		row.Out = strings.TrimSuffix(row.Out, "\n")
	}
	calls, err := os.ReadFile(r.root + "/calls")
	r.ok(err)
	for line := range strings.Lines(string(calls)) {
		row.Calls = append(row.Calls, strings.TrimSuffix(line, "\n"))
	}
	return row
}

func TestReadsRecord(t *testing.T) {
	if *readsTestFrom == "" {
		t.Skip("set -reconcile-reads-record <repo root> to record " + readsTestFile)
	}
	var rows []readsTestRow
	for _, c := range readsTestCases() {
		rows = append(rows, newReadsTestRig(t, c).bash(*readsTestFrom))
	}
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(rows); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(readsTestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readsTestFile, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestReadsRecorded runs each rule over each case the bash was recorded on, and wants its gh calls, byte
// for byte, and its stdout, stderr and exit code.
func TestReadsRecorded(t *testing.T) {
	data, err := os.ReadFile(readsTestFile)
	if err != nil {
		t.Fatal(err)
	}
	var want []readsTestRow
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	cases := readsTestCases()
	if len(want) != len(cases) {
		t.Fatalf("%s holds %d cases; want %d: record it again", readsTestFile, len(want), len(cases))
	}
	for i, c := range cases {
		t.Run(c.rule+" "+c.name, func(t *testing.T) {
			r := newReadsTestRig(t, c)
			got, bash := r.run(), want[i]
			if !slices.Equal(got.Calls, bash.Calls) {
				t.Errorf("gh calls\n%q\nbash's\n%q", got.Calls, bash.Calls)
			}
			got.Calls, bash.Calls = nil, nil
			if bash.Code != 0 {
				bash.Out = "" // pr_state prints what gh said and fails; its caller then reads none of it
			}
			if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", bash) {
				t.Errorf("got  %+v\nbash %+v", got, bash)
			}
			if c.rule == "reads" && r.origins > len(c.origins) {
				t.Errorf("git read an origin %d times; want one read for each of %d repos", r.origins, len(c.origins))
			}
		})
	}
}

// readsTestCalls is each rule that asks gh, with a case in which it asks once, and the error it gives
// for a read that failed: none from RepoNWO, Reads and Batch, which read nothing from it. Reads asks for
// a branch only in the repo readsNoName, which a name cut at its deadline gives.
func readsTestCalls() map[string]struct {
	c      readsTestCase
	run    func(r *readsTestRig) error
	unread error
} {
	type call = struct {
		c      readsTestCase
		run    func(r *readsTestRig) error
		unread error
	}
	work := map[string]string{"project": "git@work:o/r.git"}
	return map[string]call{
		"gh repo view": {readsTestCase{origins: work, trees: []string{"project-wt/a", "project-wt/b"},
			board: map[string]string{"stories/a.md": readsTestItem("ready", "", ""), "stories/b.md": readsTestItem("ready", "", "")}},
			func(r *readsTestRig) error {
				reads, err := r.d.Reads()
				if slices.ContainsFunc(reads, func(one Read) bool { return one.NWO != readsNoName }) {
					r.t.Errorf("Reads = %v; want none in a repo gh did not name", reads)
				}
				return err
			}, nil},
		"gh api graphql": {readsTestCase{reads: []string{"o/r pr 1", "o/r pr 2"}},
			func(r *readsTestRig) error {
				if s := r.d.Batch(r.reads()); len(s.prs) > 0 {
					r.t.Errorf("Batch read %v; want nothing", s.prs)
				}
				return nil
			}, nil},
		"gh pr view": {readsTestCase{},
			func(r *readsTestRig) error {
				state, err := r.d.PRState(PRStates{}, readsTestURL("1"))
				if state != "" {
					r.t.Errorf("PRState = %q; want none", state)
				}
				return err
			}, ErrReadsUnread},
	}
}

// TestReadsRateLimit holds a read GitHub's rate limit refused, in GraphQL's form and in REST's, as a
// *RateLimitError that names the spent budget's reset, never as an unread PR, and as the last read made.
// Batch gives no error: it only asks no second repo.
func TestReadsRateLimit(t *testing.T) {
	const (
		until = "GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that"
		soon  = "GitHub's rate limit refused a read of the PRs, and gave no reset time; run it again in a few minutes"
		reset = "1797170700 2026-12-13T14:05:00Z\n"
	)
	forms := []struct {
		name   string
		gh     readsTestGh
		resets map[string]string
		want   string
	}{
		{"graphql", readsTestGh{`{"errors":[{"type":"RATE_LIMIT"}]}`, "gh: API rate limit already exceeded for user ID 1.\n", 1}, map[string]string{"graphql": reset}, until},
		{"graphql, part answered", readsTestGh{readsTestAnswer(`"p1":{"state":"MERGED"}`), "GraphQL: API rate limit already exceeded for user ID 1.\n", 1}, map[string]string{"graphql": reset}, until},
		{"rest", readsTestGh{"", "gh: API rate limit exceeded for user ID 1. (HTTP 403)\n", 1}, map[string]string{"core": reset}, until},
		{"secondary", readsTestGh{"", "HTTP 403: You have exceeded a secondary rate limit.\n", 1}, nil, soon},
	}
	for call, one := range readsTestCalls() {
		for _, f := range forms {
			t.Run(call+" "+f.name, func(t *testing.T) {
				c := one.c
				c.gh = []readsTestGh{f.gh}
				if len(c.reads) > 0 {
					c.reads = append(c.reads, "z/z pr 1", "z/z pr 2") // a second repo, never asked
				}
				r := newReadsTestRig(t, c)
				r.resets = f.resets
				err := one.run(r)
				var limit *RateLimitError
				if call == "gh api graphql" {
					r.ok(err)
				} else if !errors.As(err, &limit) || errors.Is(err, ErrReadsUnread) || err.Error() != f.want {
					t.Errorf("got %v; want the rate-limit error %q", err, f.want)
				}
				if len(r.calls) != 1 {
					t.Errorf("gh was asked %d times; want to stop at the first: %q", len(r.calls), r.calls)
				}
			})
		}
	}
}

// TestReadsDeadline holds each gh call's deadline, the rate_limit reads included, to RECONCILE_READ_WAIT,
// or to ReadWait when that is set.
func TestReadsDeadline(t *testing.T) {
	for call, one := range readsTestCalls() {
		for _, wait := range []time.Duration{0, 5 * time.Second} {
			most := wait
			if wait == 0 {
				most = 60 * time.Second
			}
			r := newReadsTestRig(t, one.c)
			r.c.gh = []readsTestGh{{"", "API rate limit exceeded\n", 1}}
			r.d.ReadWait = wait
			_ = one.run(r)
			if len(r.deadlines) != 3 {
				t.Errorf("%s: gh ran %d times; want the read and each budget's reset", call, len(r.deadlines))
			}
			for i, left := range r.deadlines {
				if left <= 0 || left > most {
					t.Errorf("%s, ReadWait %s: gh call %d had %s left; want a deadline within %s", call, wait, i, left, most)
				}
			}
		}
	}
}

// TestReadsCut holds a gh call its deadline cut as unread, whatever it had printed by then.
func TestReadsCut(t *testing.T) {
	printed := map[string]string{"gh repo view": "o/r\n", "gh api graphql": readsTestAnswer(`"p1":{"state":"MERGED"}`), "gh pr view": `{"state":"MERGED"}`}
	for call, one := range readsTestCalls() {
		t.Run(call, func(t *testing.T) {
			r := newReadsTestRig(t, one.c)
			r.c.gh = []readsTestGh{{printed[call], "", 0}}
			r.block, r.d.ReadWait = true, 10*time.Millisecond
			if err := one.run(r); !errors.Is(err, one.unread) {
				t.Errorf("got %v; want %v", err, one.unread)
			}
		})
	}
}

// If a repo whose name gh did not give in time reads as one that is not on GitHub, its branch is never
// asked for, the pull it should hold is made, and this goes red. Batch asks GitHub nothing of it, and the
// branch is unread; a gh that failed at once names no repo, so it asks for none.
func TestReadsRepoNotNamedInTime(t *testing.T) {
	one := readsTestCalls()["gh repo view"]
	for _, tc := range []struct {
		name string
		cut  bool
		want []Read
	}{
		{"cut at its deadline", true, []Read{{readsNoName, ReadBranch, "a"}, {readsNoName, ReadBranch, "b"}}},
		{"failed at once", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReadsTestRig(t, one.c)
			r.c.gh = []readsTestGh{{"", "HTTP 502\n", 1}}
			if tc.cut {
				r.block, r.d.ReadWait = true, 10*time.Millisecond
			}
			reads, err := r.d.Reads()
			if err != nil || !slices.Equal(reads, tc.want) {
				t.Fatalf("Reads = %v, %v; want %v", reads, err, tc.want)
			}
			asked := len(r.calls)
			s := r.d.Batch(reads)
			if len(r.calls) != asked {
				t.Errorf("Batch asked gh %q; want no call", r.calls[asked:])
			}
			_, err = BuildDeps{Branch: s.Branch}.BranchMerged("stories/a.md")
			if tc.cut && !errors.Is(err, ErrBuildUnread) || !tc.cut && err != nil {
				t.Errorf("BranchMerged's error = %v; want the branch unread only when the name was cut", err)
			}
		})
	}
}
