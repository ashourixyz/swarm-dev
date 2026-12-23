package rung

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// briefTestDir holds bash's recorded handover_brief runs. Each <case>.txt is its stdout and each
// <case>.git every git call it made but the diff's (`<exit>\t<args>\t<stdout, base64, - when empty>` a line), which
// the fake Repo replays in order. They were recorded at a0060f02e by a script that sources
// bin/lib/lifecycle.sh with CFG_step_up_findings=3 and runs `handover_brief s1 /tmp/hb/src main
// <trigger> <from> <to> [findings]` per case, in a project at /tmp/hb/p with real git repos (origin,
// src and its worktree src-wt/s1, every commit dated 2026-10-01T00:00:00Z, so the ids hold), and
// stubs: agent_name b-<slug>, story_brief `BRIEF <args>`, story_text the board file, stacked_parents,
// open_pr and gh answering as each case below says. The PR that added them quotes the script.
const briefTestDir = "testdata/briefs"

// The paths the recorded runs used.
const (
	briefTestProject  = "/tmp/hb/p"
	briefTestSrc      = "/tmp/hb/src"
	briefTestWorktree = briefTestSrc + "-wt/s1"
	briefTestFindings = briefTestProject + "/.swarm/briefs/s1.findings.md"
	briefTestReview   = briefTestProject + "/.swarm/reviews/s1.md"
	briefTestAgents   = briefTestProject + "/.swarm/agents.tsv"
	briefTestPR       = "https://github.com/o/r/pull/7"
	briefTestOther    = "0123456789abcdef0123456789abcdef01234567"
)

// briefTestAgentsTSV is agents.tsv as every run had it: b-s1 on sonnet, opus and sonnet again, and
// another agent's line.
const briefTestAgentsTSV = "t\tcode\tb-s1\tclaude\tsonnet\nt\tcode\tb-s2\tclaude\thaiku\nt\tcode\tb-s1\tclaude\topus\nt\tcode\tb-s1\tclaude\tsonnet\n"

// briefTestStory is the board's s1.md.
const briefTestStory = "---\nstatus: ready\n---\n\n# s1\n\n**Done when:**\n- it holds\n\n"

// briefTestChecks is gh pr checks' answer in one run.
type briefTestChecks struct {
	out, err string
	exit     int
}

// briefTestCase is one recorded run: its arguments, the parents stacked_parents gave, those open_pr
// found open (with their URLs) and those gh lists as merged, the review file (none, head, other or
// unnamed), gh pr checks' answer, and the tree Diff should be handed.
type briefTestCase struct {
	name, trigger, from, to, pr, findings string
	parents                               string
	open                                  map[string]string
	merged                                []string
	review                                string
	checks                                briefTestChecks
	tree                                  string
}

var (
	briefTestNone    = briefTestChecks{}
	briefTestPending = briefTestChecks{exit: briefChecksPending}
)

var briefTestCases = []briefTestCase{
	{name: "findings", trigger: "findings-3", from: "opus", to: "fable", pr: briefTestPR, findings: briefTestFindings,
		review: "head", checks: briefTestChecks{out: "- unit: https://ci/1\n- lint: https://ci/2\n", exit: 1}},
	{name: "ci-red", trigger: "ci-red-2", from: "sonnet", to: "opus", pr: briefTestPR, review: "other", checks: briefTestPending},
	{name: "stalled", trigger: "stalled", from: "sonnet", to: "opus", pr: briefTestPR, review: "none", checks: briefTestNone},
	{name: "no-pr", trigger: "no-pr", from: "sonnet", to: "opus", review: "unnamed"},
	{name: "restart", trigger: "restart", from: "sonnet", to: "sonnet", pr: briefTestPR, review: "none",
		checks: briefTestChecks{err: "no checks reported on the 'story/s1' branch\n", exit: 1}},
	{name: "restart-manual-pr", trigger: "restart-manual", from: "sonnet", to: "sonnet", pr: briefTestPR, review: "none",
		checks: briefTestChecks{err: "HTTP 502: Bad Gateway\n", exit: 1}},
	{name: "restart-manual-nopr", trigger: "restart-manual", from: "sonnet", to: "sonnet", review: "none"},
	{name: "open-parents", trigger: "stalled", from: "sonnet", to: "opus", pr: briefTestPR, review: "none", checks: briefTestNone,
		parents: "pa pb pc", open: map[string]string{"pa": "https://github.com/o/r/pull/1", "pb": "https://github.com/o/r/pull/2"}},
	{name: "merged-clean", trigger: "stalled", from: "sonnet", to: "opus", pr: briefTestPR, review: "none", checks: briefTestNone,
		parents: "pa", merged: []string{"pa"}, tree: "98734190051ff3915bdf840ce58c7c7236193a50"},
	{name: "merged-conflict", trigger: "stalled", from: "sonnet", to: "opus", pr: briefTestPR, review: "none", checks: briefTestNone,
		parents: "pa", merged: []string{"pa"}},
}

// briefTestStore is a Store of files held in memory.
type briefTestStore struct {
	iface.Store
	files map[string]string
}

func (s briefTestStore) IsFile(path string) bool { _, ok := s.files[path]; return ok }

func (s briefTestStore) ReadFile(path string) ([]byte, error) {
	if f, ok := s.files[path]; ok {
		return []byte(f), nil
	}
	return nil, fs.ErrNotExist
}

// briefTestCall is one recorded git call.
type briefTestCall struct {
	code       int
	args, outs string
}

// briefTestRepo replays the recorded git calls in their order, failing the test on any other.
type briefTestRepo struct {
	iface.Repo
	t     *testing.T
	calls []briefTestCall
}

func (r *briefTestRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.t.Helper()
	got := strings.Join(append([]string{"-C", c.Dir}, c.Args...), " ")
	if c.Bound <= 0 {
		r.t.Errorf("git %s: no bound", got)
	}
	if len(r.calls) == 0 {
		r.t.Errorf("git %s: no more calls were recorded", got)
		return iface.GitResult{Code: 1}, nil
	}
	next := r.calls[0]
	r.calls = r.calls[1:]
	if got != next.args {
		r.t.Errorf("git %s, want the recorded git %s", got, next.args)
	}
	return iface.GitResult{Code: next.code, Stdout: next.outs}, nil
}

// briefTestHost answers gh pr checks and gh pr list --state merged as one case's gh stub did.
type briefTestHost struct {
	t      *testing.T
	c      briefTestCase
	called []string
}

func (h *briefTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		h.t.Errorf("gh %v runs with no deadline", args)
	}
	h.called = append(h.called, strings.Join(args, " "))
	switch {
	case len(args) > 1 && args[1] == "checks":
		if want := []string{"pr", "checks", briefTestPR, "--json", "name,bucket,link", "--jq", briefChecksJq}; !slices.Equal(args, want) {
			h.t.Errorf("gh %q, want %q", args, want)
		}
		return iface.GhResult{Stdout: []byte(h.c.checks.out), Stderr: []byte(h.c.checks.err), Exit: h.c.checks.exit}
	case len(args) > 5 && args[1] == "list":
		out := "0\n"
		for _, m := range h.c.merged {
			if args[5] == "story/"+m {
				out = "1\n"
			}
		}
		return iface.GhResult{Stdout: []byte(out)}
	}
	h.t.Errorf("gh %v: no such call in the recorded runs", args)
	return iface.GhResult{Exit: 1}
}

// briefTestRead is the recorded <name><ext>.
func briefTestRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(briefTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// briefTestCalls is the recorded <name>.git.
func briefTestCalls(t *testing.T, name string) []briefTestCall {
	t.Helper()
	var calls []briefTestCall
	for line := range strings.SplitSeq(strings.TrimRight(briefTestRead(t, name+".git"), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("%s.git: %q is no <exit>\t<args>\t<stdout> line", name, line)
		}
		code, err := strconv.Atoi(f[0])
		if err != nil {
			t.Fatal(err)
		}
		out, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(f[2], "-"))
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, briefTestCall{code, f[1], string(out)})
	}
	return calls
}

// briefTestHead is HEAD as the recorded run's rev-parse gave it.
func briefTestHead(t *testing.T, calls []briefTestCall) string {
	t.Helper()
	for _, c := range calls {
		if strings.HasSuffix(c.args, " rev-parse HEAD") {
			return strings.TrimSpace(c.outs)
		}
	}
	t.Fatal("no rev-parse HEAD was recorded")
	return ""
}

// briefTestDiff is the diff the recorded brief pastes: Diff's answer, which brief-diff-go's tests hold.
func briefTestDiff(t *testing.T, want string) string {
	t.Helper()
	_, rest, ok := strings.Cut(want, "\n```diff\n")
	diff, _, found := strings.Cut(rest, "\n```\n\n### Open findings")
	if !ok || !found {
		t.Fatal("the recorded brief has no diff fence")
	}
	return diff + "\n"
}

// briefTestDeps is the BriefDeps one case's run had, and its fakes.
func briefTestDeps(t *testing.T, c briefTestCase, want string) (BriefDeps, *briefTestRepo, *briefTestHost, *[2]string) {
	calls := briefTestCalls(t, c.name)
	files := map[string]string{briefTestAgents: briefTestAgentsTSV, briefTestProject + "/docs/stories/s1.md": briefTestStory,
		briefTestFindings: "- the round-3 finding\n\n"}
	switch c.review {
	case "head":
		files[briefTestReview] = "head: " + briefTestHead(t, calls) + "\n\nPASS: nothing to fix.\n\n"
	case "other":
		files[briefTestReview] = "head: " + briefTestOther + "\n\n- fix the thing\n"
	case "unnamed":
		files[briefTestReview] = "no head line\n"
	}
	var events [][]string
	if c.parents != "" {
		events = [][]string{{"t", "stacked", "s1", "", "ok (on " + c.parents + ")"}}
	}
	repo := &briefTestRepo{t: t, calls: calls}
	host := &briefTestHost{t: t, c: c}
	diffArgs := new([2]string)
	diff := briefTestDiff(t, want)
	d := BriefDeps{
		Store: briefTestStore{files: files}, Repo: repo, Host: host,
		Story: func(slug, src, base string) string { return "BRIEF " + slug + " " + src + " " + base + "\n" },
		OpenPR: func(dir, slug string) (string, bool) {
			if dir != briefTestSrc {
				t.Errorf("open_pr in %s, want %s", dir, briefTestSrc)
			}
			pr, ok := c.open[slug]
			return pr, ok
		},
		Diff: func(wt, from, tree string) (string, string) {
			if wt != briefTestWorktree {
				t.Errorf("the diff of %s, want %s", wt, briefTestWorktree)
			}
			*diffArgs = [2]string{from, tree}
			return diff, "```"
		},
		Project: briefTestProject, Board: briefTestProject + "/docs", AgentsLog: briefTestAgents,
		Events: events, StepUpFindings: 3,
	}
	return d, repo, host, diffArgs
}

// TestBriefRecorded wants bash's bytes from each recorded run, and the same git calls in the same
// order: another head's review pasted, gh's exit 8 read as an error, a model repeated in the models
// line, or any other line that drifts from handover_brief goes red.
func TestBriefRecorded(t *testing.T) {
	for _, c := range briefTestCases {
		t.Run(c.name, func(t *testing.T) {
			want := briefTestRead(t, c.name+".txt")
			d, repo, _, diffArgs := briefTestDeps(t, c, want)
			got, err := d.Brief(BriefArgs{Slug: "s1", Src: briefTestSrc, Base: "main", Trigger: c.trigger,
				From: c.from, To: c.to, Findings: c.findings, PR: c.pr, Agent: "b-s1"})
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("the brief differs from bash's %s.txt:\n%s", c.name, briefTestFirstDiff(want, got))
			}
			if len(repo.calls) > 0 {
				t.Errorf("recorded git calls Brief did not make: %v", repo.calls)
			}
			if diffArgs[1] != c.tree {
				t.Errorf("Diff was handed tree %q, want %q", diffArgs[1], c.tree)
			}
		})
	}
}

// TestBriefGhCut wants a gh cut at its bound read as gh failing, whatever it printed first: the
// checks' error line, and no merged PR.
func TestBriefGhCut(t *testing.T) {
	want := "gh could not list " + briefTestPR + "'s checks: run `gh pr checks " + briefTestPR + "`."
	for _, printed := range []iface.GhResult{
		{Stdout: []byte("- unit: https://ci/1\n")},
		{Stderr: []byte("no checks reported on the 'story/s1' branch\n")},
		{},
	} {
		printed.Exit, printed.CutShort = -1, true
		d := BriefDeps{Host: briefTestCutHost(printed)}
		if got := d.briefChecks("s1", briefTestPR); got != want {
			t.Errorf("checks %q after a cut that printed %q %q, want %q", got, printed.Stdout, printed.Stderr, want)
		}
	}
	d := BriefDeps{Host: briefTestCutHost(iface.GhResult{Stdout: []byte("1\n"), Exit: -1, CutShort: true}),
		Repo: &briefTestRepo{t: t, calls: []briefTestCall{{0, "-C /src remote get-url origin", "/o.git\n"}}}}
	if d.MergedPR("/src", "pa") {
		t.Error("a cut gh's count reads as a merged PR")
	}
}

// briefTestCutHost is a gh that gives one answer to every call.
type briefTestCutHost iface.GhResult

func (h briefTestCutHost) Run(context.Context, ...string) iface.GhResult { return iface.GhResult(h) }

// TestBriefHeadUnread wants a HEAD git cannot read to fail the brief, as set -e stopped bash's.
func TestBriefHeadUnread(t *testing.T) {
	c := briefTestCase{name: "stalled", trigger: "stalled", review: "none"}
	d, repo, _, _ := briefTestDeps(t, c, briefTestRead(t, "stalled.txt"))
	repo.calls[len(repo.calls)-1].code = 128
	_, err := d.Brief(BriefArgs{Slug: "s1", Src: briefTestSrc, Base: "main", Trigger: "stalled", Agent: "b-s1"})
	if err == nil || !strings.Contains(err.Error(), "git cannot read HEAD in "+briefTestWorktree) {
		t.Errorf("error %v, want HEAD unread", err)
	}
}

// TestWhy wants step_trigger's texts, with step_up_findings and STEP_UP_RED_HEADS in them, and none for
// a trigger it does not know.
func TestWhy(t *testing.T) {
	if got := Why("findings-5", "opus", 5); got != "stepped up to you on opus because its builder was sent review findings 5 times" {
		t.Errorf("%s, want %s", got, "stepped up to you on opus because its builder was sent review findings 5 times")
	}
	if got := Why("findings-3", "opus", 5); got != "stepped up to you on opus because " {
		t.Errorf("%s, want %s", got, "stepped up to you on opus because ")
	}
	if got := Why("ci-red-2", "opus", 3); got != "stepped up to you on opus because its PR's CI went red on 2 heads" {
		t.Errorf("%s, want %s", got, "stepped up to you on opus because its PR's CI went red on 2 heads")
	}
	if got := Why("no-pr", "opus", 3); got != "stepped up to you on opus because its builder stopped with no PR" {
		t.Errorf("%s, want %s", got, "stepped up to you on opus because its builder stopped with no PR")
	}
}

// briefTestFirstDiff is the first line where got leaves want, for a failure's message.
func briefTestFirstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range max(len(w), len(g)) {
		wl, gl := "<none>", "<none>"
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return fmt.Sprintf("line %d:\n want %q\n  got %q", i+1, wl, gl)
		}
	}
	return ""
}
