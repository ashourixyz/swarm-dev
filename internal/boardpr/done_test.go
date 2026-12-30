package boardpr

// The Go runs each done case over a fixture of its own, built as start's are (a project cloned from a
// local bare origin, real git), with a worktree and branch as the case leaves them, a gh stub that
// prints the case's PR list, and for two cases a git on PATH that fails one call. Its exit, output, die
// line, gh calls and what the fixture holds after are checked against testdata/done/recorded.json,
// which TestDoneRecord wrote from bash's board_pr done over the same fixtures.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// doneRecordFile holds what bash did in each done case, recorded with -boardpr-done-record.
const doneRecordFile = "testdata/done/recorded.json"

// doneRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has board_pr:
// TestDoneRecord then runs it over each case's fixture and writes doneRecordFile.
var doneRecordFrom = flag.String("boardpr-done-record", "", "record "+doneRecordFile+" from this repo root's bin/swarm.sh")

const (
	// doneTestDate is every fixture commit's date, so each commit, and each refusal naming one, is the
	// same in every run.
	doneTestDate = "1767225600 +0000"
	doneTestHLD  = "foo"
	doneTestPlan = "plan-" + doneTestHLD
	doneTestFin  = "finish-" + doneTestHLD
)

// doneCase is one run of board_pr done: the name it is given, base_branches, the git call a git on
// PATH fails (none when empty), and what the case adds to the fixture.
type doneCase struct {
	name     string
	board    string
	branches string
	fail     string
	setup    func(t *testing.T, f startFx, c doneCase)
}

// doneCases are done's refusals, its bare stops and its ways through, as its story lists them.
var doneCases = []doneCase{
	{name: "origin ahead", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneTree(t, f, c.board, true, false)
		startGit(t, f.project, "push", "-q", "origin", startTestBase+":refs/heads/"+branchOf(c.board))
	}},
	{name: "no branch anywhere", board: startTestName},
	{name: "an open PR", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		tip := doneTree(t, f, c.board, true, true)
		donePRList(t, f, donePR{"MERGED", strings.Repeat("0", 40)}, donePR{doneOpen, tip})
	}},
	{name: "no PR and commits past the base", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneTree(t, f, c.board, true, false)
		donePRList(t, f, donePR{"MERGED", strings.Repeat("0", 40)})
	}},
	{name: "no PR and none past the base", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneTree(t, f, c.board, false, false)
		donePRList(t, f)
	}},
	{name: "a dirty worktree", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneWithPR(t, f, c, doneClosed)
		startWrite(t, f.wt(c.board)+"/new.md", "new\n")
	}},
	{name: "a locked worktree", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneWithPR(t, f, c, doneClosed)
		startGit(t, f.project, "worktree", "lock", f.wt(c.board))
	}},
	{name: "the branch checked out elsewhere", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		startGit(t, f.project, "worktree", "add", "-q", "-b", branchOf(c.board), f.root+"/elsewhere", startFrom+startTestBase)
		donePRList(t, f)
	}},
	{name: "a closed plan PR with an older critic", board: doneTestPlan, setup: func(t *testing.T, f startFx, c doneCase) {
		doneCriticAt(t, f, c, doneClosed, -10*time.Second)
	}},
	{name: "a closed plan PR with a critic later in the same second", board: doneTestPlan, setup: func(t *testing.T, f startFx, c doneCase) {
		doneCriticAt(t, f, c, doneClosed, 900*time.Millisecond)
	}},
	{name: "a closed plan PR with a critic a second newer", board: doneTestPlan, setup: func(t *testing.T, f startFx, c doneCase) {
		doneCriticAt(t, f, c, doneClosed, time.Second)
	}},
	{name: "a merged plan PR with a critic", board: doneTestPlan, setup: func(t *testing.T, f startFx, c doneCase) {
		doneCriticAt(t, f, c, doneMerged, -10*time.Second)
	}},
	{name: "a closed finish PR with a critic", board: doneTestFin, setup: func(t *testing.T, f startFx, c doneCase) {
		doneCriticAt(t, f, c, doneClosed, -10*time.Second)
	}},
	{name: "origin's delete failing", board: startTestName, setup: func(t *testing.T, f startFx, c doneCase) {
		doneWithPR(t, f, c, doneClosed)
		startWrite(t, f.origin+"/hooks/pre-receive", "#!/bin/sh\necho refused here >&2\nexit 1\n")
		if err := os.Chmod(f.origin+"/hooks/pre-receive", 0o700); err != nil {
			t.Fatal(err)
		}
	}},
	{name: "a base read failing", board: startTestName, branches: "nope", setup: func(t *testing.T, f startFx, c doneCase) {
		doneTree(t, f, c.board, false, false)
		donePRList(t, f)
	}},
	{name: "the worktree list failing", board: startTestName, fail: "worktree list", setup: func(t *testing.T, f startFx, c doneCase) {
		doneWithPR(t, f, c, doneClosed)
	}},
	{name: "git status failing", board: startTestName, fail: "status --porcelain", setup: func(t *testing.T, f startFx, c doneCase) {
		doneWithPR(t, f, c, doneClosed)
	}},
}

// doneBuild makes c's fixture: start's, with board/hld/foo.md on origin's main so plan-foo is a plan,
// then c's setup and, for a case with a failing call, the git that fails it.
func doneBuild(t *testing.T, c doneCase) startFx {
	t.Helper()
	f := startBuild(t, startCase{branches: c.branches})
	startWrite(t, f.project+"/board/hld/"+doneTestHLD+".md", "# foo\n")
	startGit(t, f.project, "add", "-A")
	startGit(t, f.project, "commit", "-q", "-m", "hld")
	startGit(t, f.project, "push", "-q", "origin", startTestBase)
	if c.setup != nil {
		c.setup(t, f, c)
	}
	if c.fail != "" {
		real, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		startWrite(t, f.root+"/gitstub/git", "#!/bin/bash\ncase \" $* \" in *\" "+c.fail+" \"*) echo \"fatal: no "+c.fail+
			" here\" >&2; exit 128 ;; esac\nexec "+real+" \"$@\"\n")
		if err := os.Chmod(f.root+"/gitstub/git", 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// donePath is PATH for c's run: the failing git's folder first when c has one.
func donePath(f startFx, c doneCase) string {
	if c.fail == "" {
		return os.Getenv("PATH")
	}
	return f.root + "/gitstub:" + os.Getenv("PATH")
}

// doneTree starts board PR name's worktree from origin's main, as Start makes it, with a commit on it
// when commit is set and pushed to origin when push is, and gives the branch's tip.
func doneTree(t *testing.T, f startFx, name string, commit, push bool) string {
	t.Helper()
	wt := f.wt(name)
	startGit(t, f.project, "worktree", "add", "-q", "-b", branchOf(name), wt, startFrom+startTestBase)
	if commit {
		startWrite(t, wt+"/board/stories/"+name+".md", "# "+name+"\n")
		startGit(t, wt, "add", "-A")
		startGit(t, wt, "commit", "-q", "-m", name)
	}
	if push {
		startGit(t, wt, "push", "-q", "origin", branchOf(name))
	}
	return strings.TrimSpace(startGit(t, wt, "rev-parse", "HEAD"))
}

// doneWithPR gives c's board PR a pushed commit and one PR in state on its tip.
func doneWithPR(t *testing.T, f startFx, c doneCase, state string) {
	t.Helper()
	donePRList(t, f, donePR{state, doneTree(t, f, c.board, true, true)})
}

// doneCriticAt is doneWithPR, with .swarm/foo/critic.json written off later than the tip's commit.
func doneCriticAt(t *testing.T, f startFx, c doneCase, state string, off time.Duration) {
	t.Helper()
	doneWithPR(t, f, c, state)
	ct, err := strconv.ParseInt(strings.TrimSpace(startGit(t, f.project, "log", "-1", "--format=%ct", "refs/heads/"+branchOf(c.board))), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	p := f.project + "/" + doneCriticDir + doneTestHLD + doneCriticFile
	startWrite(t, p, "{}\n")
	at := time.Unix(ct, 0).Add(off)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// donePRList writes the PR list the gh stub prints, f's root/prs.json.
func donePRList(t *testing.T, f startFx, prs ...donePR) {
	t.Helper()
	if prs == nil {
		prs = []donePR{}
	}
	b, err := json.Marshal(prs)
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, f.root+"/prs.json", string(b)+"\n")
}

// doneAfter is what the fixture holds once c ran: the worktree, the branch here and on origin, and
// the critic answer c's name would remove.
func doneAfter(t *testing.T, f startFx, c doneCase) []string {
	t.Helper()
	b := "refs/heads/" + branchOf(c.board)
	_, x, _ := strings.Cut(c.board, "-")
	_, wtErr := os.Lstat(f.wt(c.board))
	_, criticErr := os.Lstat(f.project + "/" + doneCriticDir + x + doneCriticFile)
	return []string{
		"worktree: " + strconv.FormatBool(wtErr == nil),
		"branch: " + strconv.FormatBool(startGitOK(f.project, "show-ref", "--verify", "--quiet", b)),
		"origin: " + strconv.FormatBool(startGitOK(f.origin, "show-ref", "--verify", "--quiet", b)),
		"critic: " + strconv.FormatBool(criticErr == nil),
	}
}

// doneRunOf is c's run, f's root written <root>.
func doneRunOf(t *testing.T, f startFx, c doneCase, run startRun) startRun {
	t.Helper()
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, startTestRootTag) }
	run.Name, run.Stdout, run.Stderr, run.Die = c.name, tag(run.Stdout), tag(run.Stderr), tag(run.Die)
	if run.Gh == nil {
		run.Gh = []string{}
	}
	for i := range run.Gh {
		run.Gh[i] = tag(run.Gh[i])
	}
	run.After = doneAfter(t, f, c)
	return run
}

// doneHost is a CodeHost double that logs each gh call and prints prs.json, as the recording's gh stub
// does, failing when there is none.
type doneHost struct {
	prs   string
	calls []string
}

func (h *doneHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	out, err := os.ReadFile(h.prs)
	if err != nil {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: out}
}

// doneGo runs c's Done over f and writes its result as the entry does: what it printed on stdout; a
// Refusal's stderr, then its die line, which the die file keeps the first line of; a Bare's stderr and
// its exit, with no die line.
func doneGo(t *testing.T, f startFx, c doneCase) startRun {
	t.Helper()
	var errs bytes.Buffer
	host := &doneHost{prs: f.root + "/prs.json"}
	d := Deps{Repo: git.Repo{}, CodeHost: host, Store: store.Files{}, NetBound: startTestNet, LocalBound: startTestLocal,
		Project: f.project, BoardInRepo: true, BoardRel: "board/", BaseBranches: c.branches, Stderr: &errs}
	t.Setenv("PATH", donePath(f, c))
	out, err := d.Done(c.board)
	run := startRun{Gh: host.calls, Stdout: out}
	var refusal Refusal
	var bare Bare
	switch {
	case err == nil:
	case errors.As(err, &refusal):
		errs.WriteString(refusal.Stderr + startDiePrefix + refusal.Text + "\n")
		run.RC = 1
		run.Die, _, _ = strings.Cut(refusal.Text, "\n")
	case errors.As(err, &bare):
		errs.WriteString(bare.Stderr)
		run.RC = bare.Code
	default:
		t.Fatalf("%s: Done gave %v, neither a Refusal nor a Bare", c.name, err)
	}
	run.Stderr = errs.String()
	return doneRunOf(t, f, c, run)
}

// doneGitEnv is start's git environment with every commit dated doneTestDate.
func doneGitEnv(t *testing.T) {
	t.Helper()
	startGitEnv(t)
	t.Setenv("GIT_AUTHOR_DATE", doneTestDate)
	t.Setenv("GIT_COMMITTER_DATE", doneTestDate)
}

// TestDone runs each case through the Go and checks it against what bash did in it. It goes red when
// the Go refuses with other words or in another order, takes a die for a set -e stop or the reverse,
// prints what bash did not, or leaves another worktree, branch or critic answer.
func TestDone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := doneLoad(t)
	doneGitEnv(t)
	for i, c := range doneCases {
		t.Run(c.name, func(t *testing.T) {
			got, want := doneGo(t, doneBuild(t, c), c), rec.Dones[i]
			if got.RC != want.RC || got.Stdout != want.Stdout || got.Stderr != want.Stderr || got.Die != want.Die ||
				!slices.Equal(got.Gh, want.Gh) || !slices.Equal(got.After, want.After) {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Errorf("the Go did\n%s\nbash did\n%s", g, w)
			}
		})
	}
}

// doneRecorded is the recording: which bash made it, and each done case's run.
type doneRecorded struct {
	Recorded string     `json:"recorded"`
	Dones    []startRun `json:"dones"`
}

// doneLoad reads the recording, failing when it lacks a case above or holds one they no longer have.
func doneLoad(t *testing.T) doneRecorded {
	t.Helper()
	data, err := os.ReadFile(doneRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec doneRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range doneCases {
		want = append(want, c.name)
	}
	for _, r := range rec.Dones {
		got = append(got, r.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", doneRecordFile, got, want)
	}
	return rec
}

// doneStubs is the driver the recording runs each case through: start's, with a gh that logs its call
// to FX_GH and prints FX_PRS, failing when there is none, and board_pr done in place of start.
const doneStubs = `mkdir -p "${FX_BIN}" || exit 9
printf '#!/bin/bash\necho "$*" >> "${FX_GH}"\n[[ -f "${FX_PRS}" ]] || exit 1\ncat "${FX_PRS}"\n' > "${FX_BIN}/gh" && chmod +x "${FX_BIN}/gh" || exit 9
PATH="${FX_BIN}:${PATH}"
source "$1" || exit 9
(DIE_FILE="${FX_DIE}"; DIE_LEVEL="${BASH_SUBSHELL}"; set -e; board_pr done "$2")`

// TestDoneRecord records doneRecordFile from the bash at -boardpr-done-record: each case's fixture,
// built as TestDone builds it, with board_pr done run over it through doneStubs.
func TestDoneRecord(t *testing.T) {
	if *doneRecordFrom == "" {
		t.Skip("set -boardpr-done-record <repo root> to record " + doneRecordFile)
	}
	from, err := filepath.Abs(*doneRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	doneGitEnv(t)
	tmp := t.TempDir()
	bin := startBinary(t, from, tmp)
	loader := startLoader(t, from, tmp+"/loader")
	var rec doneRecorded
	for _, c := range doneCases {
		rec.Dones = append(rec.Dones, doneBash(t, doneBuild(t, c), c, loader, bin))
	}
	version := startBashOut(t, os.Environ(), "-c", `printf '%s' "${BASH_VERSION}"`)
	rec.Recorded = "bash " + version + "'s board_pr done from bin/swarm.sh, over TestDoneRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, doneRecordFile, string(out)+"\n")
}

// doneBash runs bash's board_pr done for c over f and gives its run.
func doneBash(t *testing.T, f startFx, c doneCase, loader, bin string) startRun {
	t.Helper()
	die, gh := f.root+"/die", f.root+"/gh.log"
	ctx, cancel := context.WithTimeout(context.Background(), startTestBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", doneStubs, "_", loader, c.board)
	cmd.Dir = f.project
	cmd.Env = append(startBashEnv(), "PATH="+donePath(f, c), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "FX_DIE="+die,
		"FX_GH="+gh, "FX_PRS="+f.root+"/prs.json", "FX_BIN="+f.root+"/stubs")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := startRun{}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%s: bash: %v", c.name, err)
		}
		run.RC = exit.ExitCode()
	}
	run.Stdout, run.Stderr = stdout.String(), stderr.String()
	if b, err := os.ReadFile(die); err == nil {
		run.Die = strings.TrimSuffix(string(b), "\n")
	}
	if b, err := os.ReadFile(gh); err == nil {
		run.Gh = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	return doneRunOf(t, f, c, run)
}

// doneRepo is a Repo double: it ends each git call as ends says for its first two arguments (a zero
// GitResult for a pair not named), and logs each call's pair and bound.
type doneRepo struct {
	ends  map[string]iface.GitResult
	calls []string
}

func (r *doneRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	key := strings.Join(call.Args[:min(len(call.Args), 2)], " ")
	r.calls = append(r.calls, key+" "+call.Bound.String())
	return r.ends[key], nil
}

const doneRanOther = "boardpr: Done ran something other than git through Run"

func (*doneRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doneRanOther) }
func (*doneRepo) LookPath(string) (string, error)                        { panic(doneRanOther) }
func (*doneRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doneRanOther) }

// doneHostEnds is a CodeHost double that ends every gh run as end says, and as a run with no deadline
// when it has none.
type doneHostEnds struct{ end iface.GhResult }

func (h doneHostEnds) Run(ctx context.Context, _ ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		return iface.GhResult{Exit: -1, NoStart: errors.New("no deadline")}
	}
	return h.end
}

// If a read that cannot say (killed, cut, failing past "no such ref") passed as an answer, gh's
// failure or a list that is none passed as no PR, a failing rev-list passed as nothing past the base,
// a call ran under the other kind's bound or gh with none, branch -D's failure or a cut prune took a die,
// or the worktree's refusal lost git's first line, a row goes red.
func TestDoneDoubles(t *testing.T) {
	const net, local = 7 * time.Second, 9 * time.Second
	const tip = "abcdef0123"
	closed := iface.GhResult{Stdout: []byte(`[{"state":"CLOSED","headRefOid":"` + tip + `"}]`)}
	through := []string{"remote get-url " + local.String(), "rev-parse -q " + local.String(), "ls-remote origin " + net.String(),
		"worktree list " + local.String(), "push -q " + net.String(), "worktree prune " + local.String(),
		"show-ref -q " + local.String(), "branch -q " + local.String()}
	for _, tc := range []struct {
		name  string
		ends  map[string]iface.GitResult
		gh    iface.GhResult
		tree  bool
		out   string
		want  error
		calls []string
	}{
		{"through", nil, closed, false, "removed <wt> and board/x\n", nil, through},
		{"the tip read killed", map[string]iface.GitResult{"rev-parse -q": {Code: -9, Stderr: "killed\n"}}, closed, false, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here", Stderr: "killed\n"}, through[:2]},
		{"the tip read fails with 128", map[string]iface.GitResult{"rev-parse -q": {Code: 128, Stderr: "fatal\n"}}, closed, false, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here", Stderr: "fatal\n"}, through[:2]},
		{"ls-remote cut", map[string]iface.GitResult{"ls-remote origin": {Code: -9, TimedOut: true}}, closed, false, "",
			Refusal{Text: "board-pr: cannot tell whether origin has board/x"}, through[:3]},
		{"gh fails", nil, iface.GhResult{Exit: 1, Stderr: []byte("gh: no\n")}, false, "",
			Refusal{Text: "board-pr: gh cannot list the PRs on board/x", Stderr: "gh: no\n"}, through[:3]},
		{"gh cut", nil, iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte("[]")}, false, "",
			Refusal{Text: "board-pr: gh cannot list the PRs on board/x"}, through[:3]},
		{"gh prints null", nil, iface.GhResult{Stdout: []byte("null\n")}, false, "",
			Refusal{Text: "board-pr: gh cannot list the PRs on board/x"}, through[:3]},
		{"rev-list fails", map[string]iface.GitResult{"symbolic-ref -q": {Stdout: "origin/main\n"}, "rev-list origin/main.." + tip: {Code: 128}},
			iface.GhResult{Stdout: []byte("[]")}, false, "",
			Refusal{Text: "board-pr: no PR on board/x has its tip abcdef0, and it has commits past origin/main; open it first"},
			append(slices.Clone(through[:3]), "remote set-head "+(5*time.Minute).String(), "symbolic-ref -q "+(5*time.Minute).String(),
				"fetch -q "+(5*time.Minute).String(), "rev-list origin/main.."+tip+" "+local.String())},
		{"show-ref fails before branch -D", map[string]iface.GitResult{"show-ref -q": {Code: 128, Stderr: "bad\n"}}, closed, false, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here", Stderr: "bad\n"}, through[:7]},
		{"branch -D fails", map[string]iface.GitResult{"branch -q": {Code: 1, Stdout: "o\n", Stderr: "e\n"}}, closed, false, "o\n",
			Bare{Stderr: "e\n", Code: 1}, through},
		{"worktree prune cut", map[string]iface.GitResult{"worktree prune": {Code: -9, TimedOut: true}}, closed, false, "",
			Bare{Code: 142}, through[:6]},
		{"the git dir read cut", map[string]iface.GitResult{"symbolic-ref -q": {Stdout: "board/x\n"},
			"rev-parse --absolute-git-dir": {Code: -9, TimedOut: true}},
			closed, true, "", Refusal{Text: "board-pr: cannot tell whether <wt> is locked"},
			append(slices.Clone(through[:3]), "symbolic-ref -q "+local.String(), "status --porcelain "+local.String(),
				"rev-parse --absolute-git-dir "+local.String())},
		{"worktree remove fails", map[string]iface.GitResult{"symbolic-ref -q": {Stdout: "board/x\n"},
			"rev-parse --absolute-git-dir": {Stdout: "/nowhere\n"}, "worktree remove": {Code: 128, Stderr: "fatal: one\nfatal: two\n"}},
			closed, true, "", Refusal{Text: "board-pr: cannot remove <wt>: fatal: one"},
			append(slices.Clone(through[:3]), "symbolic-ref -q "+local.String(), "status --porcelain "+local.String(),
				"rev-parse --absolute-git-dir "+local.String(), "worktree list "+local.String(), "push -q "+net.String(),
				"worktree remove "+local.String())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ends := map[string]iface.GitResult{"rev-parse -q": {Stdout: tip + "\n"}, "ls-remote origin": {Stdout: tip + "\trefs/heads/board/x\n"}}
			for k, v := range tc.ends {
				ends[k] = v
			}
			repo := &doneRepo{ends: ends}
			project := t.TempDir() + "/project"
			wt := project + "-wt/_board-x"
			if tc.tree {
				startMkdir(t, wt)
			}
			var errs bytes.Buffer
			d := Deps{Repo: repo, CodeHost: doneHostEnds{tc.gh}, Store: store.Files{}, NetBound: net, LocalBound: local,
				Project: project, BoardInRepo: true, BoardRel: "board/", Stderr: &errs}
			out, err := d.Done("x")
			if r, ok := err.(Refusal); ok {
				r.Text = strings.ReplaceAll(r.Text, wt, "<wt>")
				err = r
			}
			if strings.ReplaceAll(out, wt, "<wt>") != tc.out || err != tc.want || !slices.Equal(repo.calls, tc.calls) {
				t.Errorf("Done gave %q, %#v with calls\n%q\nwant %q, %#v with\n%q", out, err, repo.calls, tc.out, tc.want, tc.calls)
			}
		})
	}
}

// If done took a worktree at the board PR's path that is on another branch for the board PR's own, it
// would remove a story's worktree; if it dropped a branch only origin has on the word of a PR with
// another head, it would lose commits no PR holds. Each case goes red then.
func TestDoneBranchCases(t *testing.T) {
	doneGitEnv(t)
	c := doneCase{board: startTestName}
	b := branchOf(startTestName)
	want := func(t *testing.T, got startRun, rc int, stdout, die string, after ...string) {
		t.Helper()
		if got.RC != rc || got.Stdout != stdout || got.Die != die || !slices.Equal(got.After[:3], after) {
			t.Errorf("done exits %d, stdout %q, die %q, leaves %q; want %d, %q, %q, %q", got.RC, got.Stdout, got.Die, got.After[:3], rc, stdout, die, after)
		}
	}
	t.Run("a worktree on another branch", func(t *testing.T) {
		f := doneBuild(t, c)
		startGit(t, f.project, "branch", b, startFrom+startTestBase)
		startGit(t, f.project, "worktree", "add", "-q", "-b", "story/q", f.wt(c.board), startFrom+startTestBase)
		donePRList(t, f, donePR{doneMerged, strings.TrimSpace(startGit(t, f.project, "rev-parse", b))})
		want(t, doneGo(t, f, c), 1, "", "board-pr: <root>/project-wt/_board-fix-docs is not a worktree on board/fix-docs; it is left alone",
			"worktree: true", "branch: true", "origin: false")
	})
	t.Run("on origin alone", func(t *testing.T) {
		f := doneBuild(t, c)
		tip := strings.TrimSpace(startGit(t, f.project, "commit-tree", startTestBase+"^{tree}", "-p", startTestBase, "-m", "other"))
		startGit(t, f.project, "push", "-q", "origin", tip+":refs/heads/"+b)
		donePRList(t, f, donePR{doneMerged, strings.Repeat("1", 40)})
		want(t, doneGo(t, f, c), 1, "", "board-pr: no PR on board/fix-docs has its tip "+tip[:doneShortLen]+", and it has commits past origin/main; open it first",
			"worktree: false", "branch: false", "origin: true")
		donePRList(t, f, donePR{doneMerged, tip})
		want(t, doneGo(t, f, c), 0, "removed <root>/project-wt/_board-fix-docs and board/fix-docs\n", "",
			"worktree: false", "branch: false", "origin: false")
	})
}

// doneCheckout is the branch f's main checkout is on and each file in it with its text, less .git and
// .swarm.
func doneCheckout(t *testing.T, f startFx) map[string]string {
	t.Helper()
	got := map[string]string{"the branch": startGit(t, f.project, "symbolic-ref", "HEAD")}
	err := filepath.WalkDir(f.project, func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir() && (e.Name() == ".git" || e.Name() == ".swarm"):
			return filepath.SkipDir
		case e.IsDir():
			return nil
		}
		b, err := os.ReadFile(p)
		got[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// If start, open or done changed a file or the branch of the main checkout, where the lead works, or
// touched the worktree of a story named board-x, which stands beside board PR x's _board-x, with a
// builder's edit not committed in it, this goes red at that step.
func TestACycleTouchesNothingElse(t *testing.T) {
	doneGitEnv(t)
	f := startBuild(t, startCase{})
	story := boardstate.WorktreeFor(f.project, "board-x")
	startGit(t, f.project, "worktree", "add", "-q", "-b", "story/board-x", story, startFrom+startTestBase)
	edit := story + "/board/stories/README.md"
	startWrite(t, edit, "the builder's edit\n")
	startWrite(t, f.root+"/body.md", "The edit.\n")
	before := doneCheckout(t, f)
	host := openHost()
	var errs bytes.Buffer
	d := openDeps(checksFx{root: f.root, project: f.project, rel: "board/"}, host, &errs)
	for _, step := range []struct {
		name string
		run  func() (string, error)
	}{
		{"start", func() (string, error) { return d.Start("x") }},
		{"open", func() (string, error) {
			startWrite(t, f.wt("x")+"/board/stories/README.md", "changed\n")
			return d.Open("x", "An edit", f.root+"/body.md")
		}},
		{"done", func() (string, error) {
			host.gh.list.out = publishPRs(doneMerged, publishTestURL, strings.TrimSpace(startGit(t, f.project, "rev-parse", branchOf("x"))))
			return d.Done("x")
		}},
	} {
		if _, err := step.run(); err != nil {
			t.Fatalf("%s: %v; stderr %q", step.name, err, errs.String())
		}
		if got := doneCheckout(t, f); !maps.Equal(got, before) {
			t.Errorf("after %s the main checkout holds %q; want %q", step.name, got, before)
		}
		if got, err := os.ReadFile(edit); string(got) != "the builder's edit\n" {
			t.Errorf("after %s the story worktree board-x holds %q (%v); want the builder's edit", step.name, got, err)
		}
	}
}
