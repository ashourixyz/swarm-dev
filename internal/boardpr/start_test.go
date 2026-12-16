package boardpr

// The Go runs each start case over a fixture of its own: a project cloned from a local bare origin,
// real git, and a gh stub. Its exit, output, die line, gh calls and what the fixture holds after are
// checked against testdata/start/recorded.json, which TestStartRecord wrote from bash's board_pr start
// over the same fixtures, run in the frame main gives it (its die file, set -e). It reaches inside the
// bash, so docs/port/tests.tsv lists it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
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
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// startRecordFile holds what bash did in each start case, and the kind cases' answers, recorded with
// -boardpr-start-record.
const startRecordFile = "testdata/start/recorded.json"

// startRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has board_pr:
// TestStartRecord then runs it over each case's fixture and writes startRecordFile. It is how that
// file was recorded while the bash was there.
var startRecordFrom = flag.String("boardpr-start-record", "", "record "+startRecordFile+" from this repo root's bin/swarm.sh")

const (
	startTestBashWait = 2 * time.Minute
	startTestGoBuild  = 5 * time.Minute
	// startTestLastLine is bin/swarm.sh's last line, which the loader cuts so sourcing it runs nothing.
	startTestLastLine = `main "$@"; exit`
	startTestRootTag  = "<root>"
	startTestNet      = time.Minute
	startTestLocal    = 10 * time.Minute
	startTestBase     = "main"
	startTestName     = "fix-docs"
	// startTestAgentLists is the one file outside bin/ the bash frame reads as it is sourced.
	startTestAgentLists = "internal/agentenv/lists.txt"
)

// startCase is one run of board_pr start: the name it is given, whether the board is outside the
// project, base_branches, and what the case adds to the fixture before the run.
type startCase struct {
	name     string
	board    string
	outside  bool
	branches string
	setup    func(t *testing.T, f startFx)
}

// startCases are start's every refusal and its one way through. Each bad name is one the rule refuses
// for a reason of its own.
var startCases = []startCase{
	{name: "a good name", board: startTestName},
	{name: "an empty name", board: ""},
	{name: "a name starting with -", board: "-x"},
	{name: "an upper-case name", board: "Fix"},
	{name: "a name with _", board: "a_b"},
	{name: "a name with /", board: "a/b"},
	{name: "a name with a space", board: "a b"},
	{name: "a name ending in a newline", board: "x\n"},
	{name: "the board outside the repo", board: startTestName, outside: true},
	{name: "a bad name with the board outside the repo", board: "Fix", outside: true},
	{name: "the path through a symlink into the main checkout", board: startTestName, setup: func(t *testing.T, f startFx) {
		startMkdir(t, f.project+"/inside")
		startSymlink(t, f.project+"/inside", f.project+"-wt")
	}},
	{name: "the path there", board: startTestName, setup: func(t *testing.T, f startFx) {
		startMkdir(t, f.wt(startTestName))
	}},
	{name: "the path a dangling symlink", board: startTestName, setup: func(t *testing.T, f startFx) {
		startMkdir(t, f.project+"-wt")
		startSymlink(t, f.root+"/missing", f.wt(startTestName))
	}},
	{name: "the branch here", board: startTestName, setup: func(t *testing.T, f startFx) {
		startGit(t, f.project, "branch", branchOf(startTestName))
	}},
	{name: "the path there and the branch here", board: startTestName, setup: func(t *testing.T, f startFx) {
		startMkdir(t, f.wt(startTestName))
		startGit(t, f.project, "branch", branchOf(startTestName))
	}},
	{name: "origin has the branch", board: startTestName, setup: func(t *testing.T, f startFx) {
		startGit(t, f.project, "push", "-q", "origin", startTestBase+":refs/heads/"+branchOf(startTestName))
	}},
	{name: "ls-remote cannot tell", board: startTestName, setup: func(t *testing.T, f startFx) {
		startGit(t, f.project, "remote", "set-url", "origin", f.root+"/missing.git")
	}},
	{name: "a base read that fails", board: startTestName, branches: "nope"},
	{name: "worktree add fails", board: startTestName, setup: func(t *testing.T, f startFx) {
		startWrite(t, f.project+"-wt", "a file where the worktrees' folder goes\n")
	}},
}

// startFx is one case's fixture.
type startFx struct {
	root, project, origin string
}

func (f startFx) wt(name string) string {
	return boardstate.WorktreeFor(f.project, depsTreePrefix+name)
}

// startRun is one case's run as the recording holds it, the fixture's root written <root>.
type startRun struct {
	Name   string   `json:"name"`
	RC     int      `json:"rc"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr"`
	Die    string   `json:"die"`
	Gh     []string `json:"gh"`
	After  []string `json:"after"`
}

// startRecorded is the recording: which bash made it, the kind cases' answers and each start case's
// run.
type startRecorded struct {
	Recorded string     `json:"recorded"`
	Kinds    []kindRun  `json:"kinds"`
	Starts   []startRun `json:"starts"`
}

// startGitEnv points git at a config of the test's own, with no system config, no GIT_ setting from
// the caller and messages in English, for the rest of t: the fixture's git, the git adapter the Go
// runs and the recording's bash all read the process's environment.
func startGitEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	startWrite(t, cfg, "[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = "+startTestBase+"\n[core]\n\tautocrlf = false\n")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
}

// startBuild makes c's fixture: origin.git, and the project with its config and board committed and
// pushed to origin's main; then c's setup.
func startBuild(t *testing.T, c startCase) startFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := startFx{root: root, project: root + "/project", origin: root + "/origin.git"}
	config := "board_dir = board\n"
	if c.outside {
		config = "board_dir = " + root + "/board\n"
	}
	if c.branches != "" {
		config += "base_branches = " + c.branches + "\n"
	}
	startGit(t, root, "init", "-q", "--bare", f.origin)
	startGit(t, root, "init", "-q", f.project)
	startWrite(t, f.project+"/.claude/swarm/config", config)
	startWrite(t, f.project+"/board/stories/README.md", "# stories\n")
	startGit(t, f.project, "add", "-A")
	startGit(t, f.project, "commit", "-q", "-m", "base")
	startGit(t, f.project, "remote", "add", "origin", f.origin)
	startGit(t, f.project, "push", "-q", "-u", "origin", startTestBase)
	if c.setup != nil {
		c.setup(t, f)
	}
	return f
}

// startAfter is what the fixture holds once c ran: whether the worktree is there, and the branch here
// and on origin, and the branch the worktree is on when it is one.
func (f startFx) startAfter(t *testing.T, c startCase) []string {
	t.Helper()
	wt, b := f.wt(c.board), "refs/heads/"+branchOf(c.board)
	_, err := os.Lstat(wt)
	out := []string{
		"worktree: " + strconv.FormatBool(err == nil),
		"branch: " + strconv.FormatBool(startGitOK(f.project, "show-ref", "--verify", "--quiet", b)),
		"origin: " + strconv.FormatBool(startGitOK(f.origin, "show-ref", "--verify", "--quiet", b)),
	}
	if _, err := os.Lstat(wt + "/.git"); err == nil {
		out = append(out, "on: "+strings.TrimSpace(startGit(t, wt, "symbolic-ref", "--short", "HEAD")))
	}
	return out
}

// startRunOf is c's run, f's root written <root>.
func (f startFx) startRunOf(t *testing.T, c startCase, run startRun) startRun {
	t.Helper()
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, startTestRootTag) }
	run.Name, run.Stdout, run.Stderr, run.Die = c.name, tag(run.Stdout), tag(run.Stderr), tag(run.Die)
	if run.Gh == nil {
		run.Gh = []string{}
	}
	run.After = f.startAfter(t, c)
	for i := range run.After {
		run.After[i] = tag(run.After[i])
	}
	return run
}

// startHost is a CodeHost double that logs each gh call and fails it, as the recording's gh stub does.
type startHost struct{ calls []string }

func (h *startHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	return iface.GhResult{Exit: 1}
}

// startGo runs c's Start over f, and writes its result as the entry does: a path and a newline on
// stdout; a Refusal's stderr, then its die line, which the die file keeps the first line of; a Bare's
// stderr and its exit, with no die line.
func startGo(t *testing.T, f startFx, c startCase) startRun {
	t.Helper()
	var errs bytes.Buffer
	host := &startHost{}
	d := Deps{Repo: git.Repo{}, CodeHost: host, Store: store.Files{}, NetBound: startTestNet, LocalBound: startTestLocal,
		Project: f.project, BoardInRepo: !c.outside, BaseBranches: c.branches, Stderr: &errs}
	wt, err := d.Start(c.board)
	run := startRun{Gh: host.calls}
	var refusal Refusal
	var bare Bare
	switch {
	case err == nil:
		run.Stdout = wt + "\n"
	case errors.As(err, &refusal):
		errs.WriteString(refusal.Stderr + startDiePrefix + refusal.Text + "\n")
		run.RC = 1
		run.Die, _, _ = strings.Cut(refusal.Text, "\n")
	case errors.As(err, &bare):
		errs.WriteString(bare.Stderr)
		run.RC = bare.Code
	default:
		t.Fatalf("%s: Start gave %v, neither a Refusal nor a Bare", c.name, err)
	}
	run.Stderr = errs.String()
	return f.startRunOf(t, c, run)
}

// TestStart runs each case through the Go and checks it against what bash did in it. It goes red when
// the Go refuses with other words or in another order, takes a die for a set -e stop or the reverse,
// prints what bash did not, calls gh, or leaves another worktree or branch.
func TestStart(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := startLoad(t)
	startGitEnv(t)
	for i, c := range startCases {
		t.Run(c.name, func(t *testing.T) {
			got, want := startGo(t, startBuild(t, c), c), rec.Starts[i]
			if got.RC != want.RC || got.Stdout != want.Stdout || got.Stderr != want.Stderr || got.Die != want.Die ||
				!slices.Equal(got.Gh, want.Gh) || !slices.Equal(got.After, want.After) {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Errorf("the Go did\n%s\nbash did\n%s", g, w)
			}
		})
	}
}

// startLoad reads the recording, failing when it lacks a case above or holds one they no longer have.
func startLoad(t *testing.T) startRecorded {
	t.Helper()
	data, err := os.ReadFile(startRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec startRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range startCases {
		want = append(want, c.name)
	}
	for _, r := range rec.Starts {
		got = append(got, r.Name)
	}
	for _, r := range rec.Kinds {
		got = append(got, r.Name)
	}
	if want = append(want, kindCases...); !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", startRecordFile, got, want)
	}
	return rec
}

// startStubs is the driver the recording runs each case through: it puts a gh on PATH that logs its
// call to FX_GH and fails, sources the loader, then runs board_pr start in the frame main gives a
// command (its die file and level, set -e) in a subshell, as main's dispatch runs.
const startStubs = `mkdir -p "${FX_BIN}" || exit 9
printf '#!/bin/bash\necho "$*" >> "${FX_GH}"\nexit 1\n' > "${FX_BIN}/gh" && chmod +x "${FX_BIN}/gh" || exit 9
PATH="${FX_BIN}:${PATH}"
source "$1" || exit 9
(DIE_FILE="${FX_DIE}"; DIE_LEVEL="${BASH_SUBSHELL}"; set -e; board_pr start "$2")`

// TestStartRecord records startRecordFile from the bash at -boardpr-start-record: each start case's
// fixture, built as TestStart builds it, with board_pr start run over it through startStubs, and the
// kind cases through bash's board_pr_kind and board_pr_kind_line.
func TestStartRecord(t *testing.T) {
	if *startRecordFrom == "" {
		t.Skip("set -boardpr-start-record <repo root> to record " + startRecordFile)
	}
	from, err := filepath.Abs(*startRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	startGitEnv(t)
	tmp := t.TempDir()
	bin := startBinary(t, from, tmp)
	loader := startLoader(t, from, tmp+"/loader")
	rec := startRecorded{Kinds: kindRecordAll(t, from)}
	for _, c := range startCases {
		rec.Starts = append(rec.Starts, startBash(t, startBuild(t, c), c, loader, bin))
	}
	version := startBashOut(t, os.Environ(), "-c", `printf '%s' "${BASH_VERSION}"`)
	rec.Recorded = "bash " + version + "'s board_pr start, board_pr_kind and board_pr_kind_line from bin/swarm.sh, over TestStartRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, startRecordFile, string(out)+"\n")
}

// startBash runs bash's board_pr start for c over f and gives its run.
func startBash(t *testing.T, f startFx, c startCase, loader, bin string) startRun {
	t.Helper()
	die, gh := f.root+"/die", f.root+"/gh.log"
	ctx, cancel := context.WithTimeout(context.Background(), startTestBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", startStubs, "_", loader, c.board)
	cmd.Dir = f.project
	cmd.Env = append(startBashEnv(), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "FX_DIE="+die, "FX_GH="+gh,
		"FX_BIN="+f.root+"/stubs")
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
	return f.startRunOf(t, c, run)
}

// startBashEnv is the test's environment without any SWARM_, SWARMDEV_ or HERDR_ setting, so the bash
// reaches only the fixture's project.
func startBashEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "SWARMDEV_") && !strings.HasPrefix(kv, "HERDR_") {
			env = append(env, kv)
		}
	}
	return env
}

// startBashOut runs bash with args and env, and gives its stdout, failing the test when bash does not
// start or exits non-zero.
func startBashOut(t *testing.T, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), startTestBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v, stderr %q", err, stderr.String())
	}
	return string(out)
}

// startBinary is a swarm binary for bash's helpers to run: SWARMDEV_BIN when set, else one built from
// the tree at from into dir.
func startBinary(t *testing.T, from, dir string) string {
	t.Helper()
	if p := os.Getenv("SWARMDEV_BIN"); p != "" {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), startTestGoBuild)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", dir+"/swarm", "./cmd/swarm")
	cmd.Dir = from
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return dir + "/swarm"
}

// startLoader writes from's bin/swarm.sh less its last line to dir/bin/swarm.sh, beside copies of the
// bin/ folders it sources and reads and of the agents' environment lists, and gives its path.
func startLoader(t *testing.T, from, dir string) string {
	t.Helper()
	src, err := os.ReadFile(from + "/bin/swarm.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSuffix(string(src), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != startTestLastLine {
		t.Fatalf("bin/swarm.sh no longer ends in %s, so the loader cannot cut it", startTestLastLine)
	}
	startWrite(t, dir+"/bin/swarm.sh", text[:cut+1])
	for _, d := range []string{"lib", "settings", "readonly", "ported"} {
		entries, err := os.ReadDir(from + "/bin/" + d)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			b, err := os.ReadFile(from + "/bin/" + d + "/" + e.Name())
			if err != nil {
				t.Fatal(err)
			}
			startWrite(t, dir+"/bin/"+d+"/"+e.Name(), string(b))
		}
	}
	// bin/lib/agents.sh reads the agents' environment lists from here as it is sourced.
	b, err := os.ReadFile(from + "/" + startTestAgentLists)
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, dir+"/"+startTestAgentLists, string(b))
	return dir + "/bin/swarm.sh"
}

// startGit runs git -C dir args and gives its stdout, failing the test when git fails.
func startGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %s: %v\n%s", dir, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// startGitOK reports whether git -C dir args exits 0.
func startGitOK(dir string, args ...string) bool {
	return exec.Command("git", append([]string{"-C", dir}, args...)...).Run() == nil
}

func startWrite(t *testing.T, p, text string) {
	t.Helper()
	startMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
}

func startSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// startRepo is a Repo double: it ends each git call as ends says for its subcommand (a zero
// GitResult for one not named; noStart for one that does not start), and logs each call's subcommand
// and bound.
type startRepo struct {
	ends    map[string]iface.GitResult
	noStart map[string]bool
	calls   []string
}

func (r *startRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	sub := call.Args[0]
	r.calls = append(r.calls, sub+" "+call.Bound.String())
	if r.noStart[sub] {
		return iface.GitResult{}, errors.New("exec: no git")
	}
	return r.ends[sub], nil
}

const startRanOther = "boardpr: Start ran something other than git through Run"

func (*startRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(startRanOther) }
func (*startRepo) LookPath(string) (string, error)                        { panic(startRanOther) }
func (*startRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(startRanOther) }

// startEnds is a start whose every read goes through: no branch here or on origin, origin's default
// branch main, and a worktree add that prints a line on each stream.
func startEnds() map[string]iface.GitResult {
	return map[string]iface.GitResult{
		"show-ref":     {Code: 1, Stderr: "show-ref says\n"},
		"ls-remote":    {Code: 2, Stderr: "dropped\n"},
		"symbolic-ref": {Stdout: "origin/main\n"},
		"worktree":     {Stdout: "out\n", Stderr: "err\n"},
	}
}

// If a read that cannot say whether the branch is here or on origin (git failing past "no such ref",
// killed, cut at its bound or not starting) passed as "no", ran under the other kind's bound, lost a
// stderr bash let through, or a call's output reached the path, a row goes red.
func TestStartDoubles(t *testing.T) {
	const net, local = 7 * time.Second, 9 * time.Second
	killed := iface.GitResult{Code: -9, Stderr: "killed\n"}
	cut := iface.GitResult{Code: -9, TimedOut: true}
	for _, tc := range []struct {
		name    string
		ends    map[string]iface.GitResult
		noStart string
		want    error
		stderr  string
		calls   []string
	}{
		{"through", nil, "", nil, "show-ref says\nout\nerr\n", []string{"show-ref " + local.String(), "ls-remote " + net.String(),
			"remote " + base.GitBound.String(), "symbolic-ref " + base.GitBound.String(), "fetch " + base.GitBound.String(),
			"worktree " + local.String()}},
		{"show-ref fails", map[string]iface.GitResult{"show-ref": {Code: 128, Stderr: "fatal\n"}}, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here", Stderr: "fatal\n"}, "", []string{"show-ref " + local.String()}},
		{"show-ref killed", map[string]iface.GitResult{"show-ref": killed}, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here", Stderr: "killed\n"}, "", []string{"show-ref " + local.String()}},
		{"show-ref cut", map[string]iface.GitResult{"show-ref": cut}, "",
			Refusal{Text: "board-pr: cannot tell whether board/x is here"}, "", []string{"show-ref " + local.String()}},
		{"show-ref does not start", nil, "show-ref",
			Refusal{Text: "board-pr: cannot tell whether board/x is here"}, "", []string{"show-ref " + local.String()}},
		{"ls-remote killed", map[string]iface.GitResult{"ls-remote": killed}, "",
			Refusal{Text: "board-pr: cannot tell whether origin has board/x"}, "show-ref says\n",
			[]string{"show-ref " + local.String(), "ls-remote " + net.String()}},
		{"ls-remote cut", map[string]iface.GitResult{"ls-remote": cut}, "",
			Refusal{Text: "board-pr: cannot tell whether origin has board/x"}, "show-ref says\n",
			[]string{"show-ref " + local.String(), "ls-remote " + net.String()}},
		{"ls-remote does not start", nil, "ls-remote",
			Refusal{Text: "board-pr: cannot tell whether origin has board/x"}, "show-ref says\n",
			[]string{"show-ref " + local.String(), "ls-remote " + net.String()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ends := startEnds()
			for k, v := range tc.ends {
				ends[k] = v
			}
			repo := &startRepo{ends: ends, noStart: map[string]bool{tc.noStart: true}}
			var errs bytes.Buffer
			project := t.TempDir() + "/project"
			d := Deps{Repo: repo, Store: store.Files{}, NetBound: net, LocalBound: local, Project: project, BoardInRepo: true, Stderr: &errs}
			wt, err := d.Start("x")
			if tc.want == nil && (err != nil || wt != project+"-wt/_board-x") {
				t.Errorf("Start gave %q, %v; want its worktree", wt, err)
			}
			if tc.want != nil && (err != tc.want || wt != "") {
				t.Errorf("Start gave %q, %#v; want %#v", wt, err, tc.want)
			}
			if errs.String() != tc.stderr || !slices.Equal(repo.calls, tc.calls) {
				t.Errorf("stderr %q with calls %q; want %q with %q", errs.String(), repo.calls, tc.stderr, tc.calls)
			}
		})
	}
}

// startHostEnds is a CodeHost double that ends every gh run as end says.
type startHostEnds struct{ end iface.GhResult }

func (h startHostEnds) Run(ctx context.Context, _ ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		return iface.GhResult{Exit: -2}
	}
	return h.end
}

// If the git or gh helper gave a run that did not end on its own any other exit than within's (127
// not started, 142 cut at its bound, 128+N killed by signal N), lost the exit of one that did, or ran
// gh with no deadline, a row goes red.
func TestDepsHelpers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		end     iface.GitResult
		noStart bool
		want    int
	}{
		{"git exits 3", iface.GitResult{Code: 3}, false, 3},
		{"git killed by signal 15", iface.GitResult{Code: -15}, false, 143},
		{"git cut at its bound", iface.GitResult{Code: -9, TimedOut: true}, false, 142},
		{"git cut as it exited", iface.GitResult{Code: 0, TimedOut: true}, false, 142},
		{"git does not start", iface.GitResult{}, true, 127},
	} {
		repo := &startRepo{ends: map[string]iface.GitResult{"x": tc.end}, noStart: map[string]bool{"x": tc.noStart}}
		if got := (Deps{Repo: repo}).git(time.Second, "/d", "x").Code; got != tc.want {
			t.Errorf("%s: Code %d; want %d", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name string
		end  iface.GhResult
		want int
	}{
		{"gh exits 4", iface.GhResult{Exit: 4}, 4},
		{"gh killed by signal 2", iface.GhResult{Exit: -1, Signal: 2}, 130},
		{"gh cut at its bound", iface.GhResult{Exit: -1, CutShort: true}, 142},
		{"gh does not start", iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}, 127},
	} {
		if got := (Deps{CodeHost: startHostEnds{tc.end}}).gh(time.Second, "x").Exit; got != tc.want {
			t.Errorf("%s: Exit %d; want %d", tc.name, got, tc.want)
		}
	}
}
