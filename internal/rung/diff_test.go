package rung

import (
	"encoding/base64"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// diffTestDir holds the cases testdata/diff/record.sh recorded from bash's pipeline.
const diffTestDir = "testdata/diff/"

// diffTestWorktree is the worktree Diff is given; the recorded calls leave out their -C folder.
const diffTestWorktree = "/wt/s1"

// diffTestRepo answers each git call from the recorded run's whole output, cut at the call's MaxLines
// as the adapter cuts it, and logs the calls. A call the recording lacks, or any call once one was cut,
// fails the test: the budget is spent then, and bash's head had stopped reading.
type diffTestRepo struct {
	iface.Repo
	t      *testing.T
	calls  map[string]iface.GitResult
	log    []string
	cutRun bool
}

func (r *diffTestRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.t.Helper()
	args := strings.Join(c.Args, " ")
	r.log = append(r.log, args)
	if c.Dir != diffTestWorktree || c.Bound <= 0 {
		r.t.Errorf("git %s in %q with bound %v, want %s and a bound", args, c.Dir, c.Bound, diffTestWorktree)
	}
	if r.cutRun {
		r.t.Errorf("git %s ran after the budget was spent", args)
	}
	if isDiff := c.Args[0] == "diff"; isDiff != (c.MaxLines > 0) {
		r.t.Errorf("git %s with MaxLines %d: each diff gets the lines left, and only a diff", args, c.MaxLines)
	}
	res, ok := r.calls[args]
	if !ok {
		r.t.Errorf("git %s: no such call was recorded", args)
		return iface.GitResult{Code: 1}, nil
	}
	if lines := strings.SplitAfter(res.Stdout, "\n"); c.MaxLines > 0 && strings.Count(res.Stdout, "\n") >= c.MaxLines {
		res = iface.GitResult{Code: -int(syscall.SIGKILL), Stdout: strings.Join(lines[:c.MaxLines], ""), Cut: true}
		r.cutRun = true
	}
	return res, nil
}

// diffTestRead is the recorded file.
func diffTestRead(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(diffTestDir + file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// diffTestCalls is the recorded <name>.git, by its args.
func diffTestCalls(t *testing.T, name string) map[string]iface.GitResult {
	t.Helper()
	calls := map[string]iface.GitResult{}
	for line := range strings.SplitSeq(strings.TrimRight(diffTestRead(t, name+".git"), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("%s.git: %q is no <exit>\t<args>\t<stdout> line", name, line)
		}
		code, err := strconv.Atoi(f[0])
		if err != nil {
			t.Fatal(err)
		}
		out, err := base64.StdEncoding.DecodeString(f[2])
		if err != nil {
			t.Fatal(err)
		}
		calls[f[1]] = iface.GitResult{Code: code, Stdout: string(out), Stderr: "a warning git writes\n"}
	}
	return calls
}

// diffTestWant is the recorded <name>.txt: the from and tree bash's pipeline got, its fence and diff.
func diffTestWant(t *testing.T, name string) (from, tree, fence, diff string) {
	t.Helper()
	head, diff, ok := strings.Cut(diffTestRead(t, name+".txt"), "== diff\n")
	f := strings.Split(head, "\n")
	if !ok || len(f) != 4 {
		t.Fatalf("%s.txt has no from, tree and fence lines before == diff", name)
	}
	return strings.TrimPrefix(f[0], "from "), strings.TrimPrefix(f[1], "tree "), strings.TrimPrefix(f[2], "fence "),
		strings.TrimSuffix(diff, "\n")
}

// Diff gives bash's diff and fence for each recorded case: a merged parent's tree and none, untracked
// files past the cut, the budget spent in the first diff, backticks in the diff, a failed first diff
// and no change. If each call got the whole budget, or the cut were at 401, the cut cases would paste
// more lines than bash; if the fence were not lengthened, the backticks case's would differ. Once a
// call is cut, the fake fails any further call.
func TestDiffAsBash(t *testing.T) {
	for _, c := range []struct {
		name string
		cut  bool
		log  []string // the calls Go must make, when the case pins them
	}{
		{name: "plain"},
		{name: "tree"},
		{name: "untracked-cut", cut: true},
		{name: "first-cut", cut: true, log: []string{"diff main"}},
		{name: "backticks"},
		{name: "bad-from"},
		{name: "none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			from, tree, fence, diff := diffTestWant(t, c.name)
			repo := &diffTestRepo{t: t, calls: diffTestCalls(t, c.name)}
			gotDiff, gotFence := Diff(repo, diffTestWorktree, from, tree)
			if gotDiff != diff {
				t.Errorf("the diff differs from bash's (%d lines, want %d):\n%s", strings.Count(gotDiff, "\n")+1,
					strings.Count(diff, "\n")+1, briefTestFirstDiff(diff, gotDiff))
			}
			if gotFence != fence {
				t.Errorf("the fence = %q, want bash's %q", gotFence, fence)
			}
			if repo.cutRun != c.cut {
				t.Errorf("a call was cut: %v, want %v", repo.cutRun, c.cut)
			}
			if c.log != nil && !slices.Equal(repo.log, c.log) {
				t.Errorf("the git calls = %q, want %q", repo.log, c.log)
			}
		})
	}
}
