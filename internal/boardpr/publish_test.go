package boardpr

// The Go runs each publish case over a fixture of its own: start's project cloned from a local bare
// origin, with board PR fix-docs's worktree on its branch from origin/main, as Start adds it, and an
// edit in it; real git; and a gh that answers as the case says. Its exit, output, die line, gh calls
// and what the fixture holds after are checked against testdata/publish/recorded.json, which
// TestPublishRecord wrote from bash's board_pr open, cut to the lines Publish ports, over the same
// fixtures, in the frame main gives it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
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
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// publishRecordFile holds what bash did in each publish case, recorded with -boardpr-publish-record.
const publishRecordFile = "testdata/publish/recorded.json"

// publishRecordFrom, when set, names the repo root of a tree whose bin/lib/lifecycle.sh still has
// board_pr open's publish lines: TestPublishRecord then runs them over each case's fixture and writes
// publishRecordFile.
var publishRecordFrom = flag.String("boardpr-publish-record", "", "record "+publishRecordFile+" from this repo root's bin/swarm.sh")

const (
	publishTestTitle = "Fix the docs"
	publishTestURL   = "https://github.com/o/r/pull/7"
	publishTestEpic  = "my-epic"
	publishTestDay   = "<day>"
	publishTestOld   = "2026-01-02"
	// publishCutFrom is the first line of board_pr open that Publish ports, and publishCutTo the
	// split-pr write, whose fi ends the cut.
	publishCutFrom = `remote="$(within "${BOARD_PR_LOCAL_WAIT}" git -C "${PROJECT_DIR}" remote get-url origin)"`
	publishCutTo   = `printf '%s\t%s\n' "$(date +%F)" "${url}" > "${split}/split-pr"`
	publishCutEnd  = "\n      fi\n"
)

// publishAnswer is how the gh double ends one kind of call: its stdout, stderr and exit.
type publishAnswer struct {
	out, err string
	rc       int
}

// publishGh is the gh double's answers to pr list and pr create.
type publishGh struct{ list, create publishAnswer }

// publishCase is one run of the publish lines: the trailers, sign_commits, whether it is a split's
// board PR, whether main gained an earlier use of the name before the worktree started, and what the
// case adds to the fixture and the gh answers before the run.
type publishCase struct {
	name     string
	trailers string
	sign     bool
	split    bool
	main     bool
	setup    func(t *testing.T, f publishFx, gh publishGh) publishGh
}

// publishFx is one case's fixture: start's, the worktree, and the commit main gained when the case
// asks for one.
type publishFx struct {
	startFx
	tree, earlier string
}

func (f publishFx) splitDir() string { return f.project + "/.swarm/" + publishTestEpic }

// opened is an earlier open of the PR: the edit committed and pushed, and the commit's hash.
func (f publishFx) opened(t *testing.T) string {
	t.Helper()
	startGit(t, f.tree, "add", "-A")
	startGit(t, f.tree, "commit", "-q", "-m", "the first open")
	startGit(t, f.tree, "push", "-q", "-u", "origin", branchOf(startTestName))
	return strings.TrimSpace(startGit(t, f.tree, "rev-parse", "HEAD"))
}

// publishPRs is gh pr list's answer of one PR.
func publishPRs(state, url, head string) string {
	return `[{"headRefOid":"` + head + `","state":"` + state + `","url":"` + url + `"}]` + "\n"
}

// publishScript writes an executable shell script at p.
func publishScript(t *testing.T, p, body string) {
	t.Helper()
	startMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
}

// publishLeft is a PR on the branch, opened earlier, that left in state.
func publishLeft(state string) func(*testing.T, publishFx, publishGh) publishGh {
	return func(t *testing.T, f publishFx, gh publishGh) publishGh {
		gh.list.out = publishPRs(state, publishTestURL, f.opened(t))
		return gh
	}
}

// publishCases are the publish lines' ways through and each step's failure.
var publishCases = []publishCase{
	{name: "a first open"},
	{name: "a second open with more edits", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		gh.list.out = publishPRs(publishOpen, publishTestURL, f.opened(t))
		startWrite(t, f.tree+"/board/stories/more.md", "more\n")
		return gh
	}},
	{name: "a second open with nothing new", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		gh.list.out = publishPRs(publishOpen, publishTestURL, f.opened(t))
		return gh
	}},
	{name: "an earlier use of the name that merged before this start", main: true,
		setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
			gh.list.out = publishPRs("MERGED", "https://github.com/o/r/pull/3", f.earlier)
			return gh
		}},
	{name: "this branch's PR merged", setup: publishLeft("MERGED")},
	{name: "this branch's PR closed", setup: publishLeft("CLOSED")},
	{name: "the reflog gone", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		gh = publishLeft("MERGED")(t, f, gh)
		if err := os.Remove(f.project + "/.git/logs/refs/heads/" + branchOf(startTestName)); err != nil {
			t.Fatal(err)
		}
		return gh
	}},
	{name: "a PR head this clone never fetched", setup: func(_ *testing.T, _ publishFx, gh publishGh) publishGh {
		gh.list.out = publishPRs("MERGED", "https://github.com/o/r/pull/3", "0123456789abcdef0123456789abcdef01234567")
		return gh
	}},
	{name: "sign_commits true", sign: true, setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		publishScript(t, f.root+"/gpg", `cat > /dev/null
printf '\n[GNUPG:] SIG_CREATED D 1 8 00 0 0\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\nstub\n-----END PGP SIGNATURE-----\n'
`)
		startGit(t, f.project, "config", "gpg.format", "openpgp")
		startGit(t, f.project, "config", "gpg.program", f.root+"/gpg")
		startGit(t, f.project, "config", "user.signingkey", "K")
		return gh
	}},
	{name: "two trailers", trailers: "Co-Authored-By: A <a@example.com>\nSigned-off-by: B <b@example.com>"},
	{name: "gh pr create printing two lines", setup: func(_ *testing.T, _ publishFx, gh publishGh) publishGh {
		gh.create.out = "Warning: 1 uncommitted change\n" + publishTestURL + "\n"
		return gh
	}},
	{name: "gh writing to stderr and going on", setup: func(_ *testing.T, _ publishFx, gh publishGh) publishGh {
		gh.list.err = "list says\n"
		gh.create.err = "Creating pull request for board/fix-docs into main\n"
		return gh
	}},
	{name: "a split's first open", split: true},
	{name: "a split's second open", split: true, setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		gh.list.out = publishPRs(publishOpen, publishTestURL, f.opened(t))
		startWrite(t, f.splitDir()+"/"+publishSplitFile, publishTestOld+"\t"+publishTestURL+"\n")
		return gh
	}},
	{name: "a split-pr holding the URL inside a longer one", split: true, setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		startWrite(t, f.splitDir()+"/"+publishSplitFile, publishTestOld+"\t"+publishTestURL+"7\n")
		return gh
	}},
	{name: "remote get-url failing", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		startGit(t, f.project, "remote", "remove", "origin")
		return gh
	}},
	// A corrupt index, not a held index.lock: git's words for a bad signature have stood for years,
	// where the lock's advice changed in 2.5x, so the recording would fail on another git.
	{name: "add -A failing", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		startWrite(t, f.project+"/.git/worktrees/"+depsTreePrefix+startTestName+"/index", strings.Repeat("X", 64))
		return gh
	}},
	{name: "gh pr list failing", setup: func(_ *testing.T, _ publishFx, gh publishGh) publishGh {
		gh.list = publishAnswer{err: "HTTP 502: Bad Gateway\n", rc: 1}
		return gh
	}},
	{name: "the commit failing", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		publishScript(t, f.project+"/.git/hooks/pre-commit", "echo 'pre-commit says no' >&2\nexit 1\n")
		return gh
	}},
	{name: "the push failing", setup: func(t *testing.T, f publishFx, gh publishGh) publishGh {
		publishScript(t, f.origin+"/hooks/pre-receive", "echo 'push refused' >&2\nexit 1\n")
		return gh
	}},
	{name: "gh pr create failing", setup: func(_ *testing.T, _ publishFx, gh publishGh) publishGh {
		gh.create = publishAnswer{err: "GraphQL: No commits between main and board/fix-docs\n", rc: 1}
		return gh
	}},
}

// publishBuild makes c's fixture: start's, with main's earlier use of the name when c asks, the
// worktree added as Start adds it, an edit in it, the body file and a split's folder; then c's setup
// over the default answers (no PR on the branch, and pr create printing the URL).
func publishBuild(t *testing.T, c publishCase) (publishFx, publishGh) {
	t.Helper()
	f := publishFx{startFx: startBuild(t, startCase{})}
	if c.main {
		startWrite(t, f.project+"/board/stories/old.md", "old\n")
		startGit(t, f.project, "add", "-A")
		startGit(t, f.project, "commit", "-q", "-m", "an earlier board PR")
		startGit(t, f.project, "push", "-q", "origin", startTestBase)
		f.earlier = strings.TrimSpace(startGit(t, f.project, "rev-parse", "HEAD"))
	}
	f.tree = f.wt(startTestName)
	startGit(t, f.project, "worktree", "add", "-q", "-b", branchOf(startTestName), f.tree, startFrom+startTestBase)
	startWrite(t, f.tree+"/board/stories/fix-docs.md", "the fix\n")
	startWrite(t, f.root+"/body.md", "the body\n")
	if c.split {
		startMkdir(t, f.splitDir())
	}
	gh := publishGh{list: publishAnswer{out: "[]\n"}, create: publishAnswer{out: publishTestURL + "\n"}}
	if c.setup != nil {
		gh = c.setup(t, f, gh)
	}
	return f, gh
}

// in is c's PublishIn over f.
func (f publishFx) in(c publishCase) PublishIn {
	in := PublishIn{Worktree: f.tree, Base: startTestBase, Branch: branchOf(startTestName), Name: startTestName,
		Title: publishTestTitle, BodyFile: f.root + "/body.md", Trailers: c.trailers, SignCommits: c.sign}
	if c.split {
		in.SplitDir = f.splitDir()
	}
	return in
}

// publishRead is git -C dir args' stdout, trimmed, or "fails" when git fails.
func publishRead(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return "fails"
	}
	return strings.TrimSpace(string(out))
}

// after is what the fixture holds once c ran: the branch's commits past main, each message on one
// line; whether origin's branch is ours; the upstream; the worktree's status; whether the tip is
// signed; and a split's split-pr.
func (f publishFx) after(c publishCase) []string {
	b := branchOf(startTestName)
	var msgs []string
	for m := range strings.SplitSeq(publishRead(f.project, "log", "--format=%B%x00", startTestBase+".."+b), "\x00") {
		if m = strings.TrimSpace(m); m != "" {
			msgs = append(msgs, strings.ReplaceAll(m, "\n", `\n`))
		}
	}
	ours := publishRead(f.project, "rev-parse", "refs/heads/"+b)
	out := []string{
		"commits: " + strings.Join(msgs, " | "),
		"origin has ours: " + publishBool(publishRead(f.origin, "rev-parse", "--verify", "-q", "refs/heads/"+b) == ours),
		"upstream: " + publishRead(f.tree, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"),
		"status: " + strings.ReplaceAll(publishRead(f.tree, "status", "--porcelain"), "\n", "; "),
		"signed: " + publishBool(strings.Contains(publishRead(f.project, "cat-file", "commit", ours), "\ngpgsig ")),
	}
	if c.split {
		held, err := os.ReadFile(f.splitDir() + "/" + publishSplitFile)
		if err != nil {
			held = []byte("absent")
		}
		out = append(out, "split-pr: "+string(held))
	}
	return out
}

func publishBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// runOf is c's run, f's root written <root> and today written <day>.
func (f publishFx) runOf(c publishCase, run startRun) startRun {
	day := time.Now().Format(publishDay)
	tag := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, f.root, startTestRootTag), day, publishTestDay)
	}
	run.Name, run.Stdout, run.Stderr, run.Die = c.name, tag(run.Stdout), tag(run.Stderr), tag(run.Die)
	if run.Gh == nil {
		run.Gh = []string{}
	}
	for i := range run.Gh {
		run.Gh[i] = tag(run.Gh[i])
	}
	run.After = f.after(c)
	for i := range run.After {
		run.After[i] = tag(run.After[i])
	}
	return run
}

// publishHost is a CodeHost double: it logs each gh call and how long its context had left, rounded
// to the second, and ends pr list and pr create as gh says.
type publishHost struct {
	gh            publishGh
	calls, bounds []string
}

func (h *publishHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	left := "none"
	if dl, ok := ctx.Deadline(); ok {
		left = time.Until(dl).Round(time.Second).String()
	}
	h.bounds = append(h.bounds, strings.Join(args[:2], " ")+" "+left)
	a := h.gh.create
	if args[1] == "list" {
		a = h.gh.list
	}
	return iface.GhResult{Stdout: []byte(a.out), Stderr: []byte(a.err), Exit: a.rc}
}

// publishOutcome writes Publish's result as the entry does: the URL and a newline on stdout; a
// Refusal's stderr, then its die line, which the die file keeps the first line of; a Bare's stderr
// and its exit, with no die line.
func publishOutcome(t *testing.T, url string, err error, errs *bytes.Buffer) startRun {
	t.Helper()
	var run startRun
	var refusal Refusal
	var bare Bare
	switch {
	case err == nil:
		run.Stdout = url + "\n"
	case errors.As(err, &refusal):
		errs.WriteString(refusal.Stderr + startDiePrefix + refusal.Text + "\n")
		run.RC = 1
		run.Die, _, _ = strings.Cut(refusal.Text, "\n")
	case errors.As(err, &bare):
		errs.WriteString(bare.Stderr)
		run.RC = bare.Code
	default:
		t.Fatalf("Publish gave %v, neither a Refusal nor a Bare", err)
	}
	run.Stderr = errs.String()
	return run
}

// publishGo runs c's Publish over f with gh answering as gh says.
func publishGo(t *testing.T, f publishFx, c publishCase, gh publishGh) startRun {
	t.Helper()
	var errs bytes.Buffer
	host := &publishHost{gh: gh}
	d := Deps{Repo: git.Repo{}, CodeHost: host, Store: store.Files{}, NetBound: startTestNet, LocalBound: startTestLocal,
		Project: f.project, BoardInRepo: true, Stderr: &errs}
	url, err := d.Publish(f.in(c))
	run := publishOutcome(t, url, err, &errs)
	run.Gh = host.calls
	return f.runOf(c, run)
}

// TestPublish runs each case through the Go and checks it against what bash did in it. It goes red
// when the Go refuses with other words or at another step, takes a die for a set -e stop or the
// reverse, lets through other stderr, calls gh otherwise, or leaves other commits, pushes or split-pr.
func TestPublish(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := publishLoad(t)
	startGitEnv(t)
	for i, c := range publishCases {
		t.Run(c.name, func(t *testing.T) {
			f, gh := publishBuild(t, c)
			got, _ := json.MarshalIndent(publishGo(t, f, c, gh), "", " ")
			want, _ := json.MarshalIndent(rec.Runs[i], "", " ")
			if string(got) != string(want) {
				t.Errorf("the Go did\n%s\nbash did\n%s", got, want)
			}
		})
	}
}

// publishRecorded is the recording: which bash made it, the lines of board_pr open it ran, and each
// case's run.
type publishRecorded struct {
	Recorded string     `json:"recorded"`
	Cut      []string   `json:"cut"`
	Runs     []startRun `json:"runs"`
}

// publishLoad reads the recording, failing when it lacks a case above or holds one they no longer
// have.
func publishLoad(t *testing.T) publishRecorded {
	t.Helper()
	data, err := os.ReadFile(publishRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec publishRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range publishCases {
		want = append(want, c.name)
	}
	for _, r := range rec.Runs {
		got = append(got, r.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", publishRecordFile, got, want)
	}
	return rec
}

// publishCutHead and publishCutTail wrap the cut in a function with board_pr open's locals, and its
// positional title and body file, so the cut runs as it does there; the tail prints the URL, as open
// ends.
const (
	publishCutHead = `publish_cut() {
  local name="$1" wt="$2" b="$3" base="$4" split="$5" url remote f prs tip rc msg sign=()
  set -- open "${name}" "$6" "$7"
`
	publishCutTail = `  echo "${url}"
}
`
)

// publishDriver runs one case: the gh stub first on PATH, the loader and the cut sourced, the
// brief's trailers and sign_commits as the case gives them, then the cut in the frame main gives a
// command (its die file and level, set -e) in a subshell, as main's dispatch runs.
const publishDriver = `PATH="${FX_BIN}:${PATH}"
source "$1" || exit 9
source "$2" || exit 9
brief_trailers() { printf '%s' "${FX_TRAILERS}"; }
CFG_sign_commits="${FX_SIGN}"
shift 2
(DIE_FILE="${FX_DIE}"; DIE_LEVEL="${BASH_SUBSHELL}"; set -e; publish_cut "$@")`

// publishStub is the gh the recording puts on PATH: it logs its call to FX_GH, then ends as the
// case's answer files for pr list or pr create say.
const publishStub = `printf '%s\n' "$*" >> "${FX_GH}"
cat "${FX_GHDIR}/$1-$2.err" >&2
cat "${FX_GHDIR}/$1-$2.out"
exit "$(cat "${FX_GHDIR}/$1-$2.rc")"
`

// TestPublishRecord records publishRecordFile from the bash at -boardpr-publish-record: board_pr
// open's publish lines cut from its bin/lib/lifecycle.sh, run over each case's fixture, built as
// TestPublish builds it, through publishDriver.
func TestPublishRecord(t *testing.T) {
	if *publishRecordFrom == "" {
		t.Skip("set -boardpr-publish-record <repo root> to record " + publishRecordFile)
	}
	from, err := filepath.Abs(*publishRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	startGitEnv(t)
	tmp := t.TempDir()
	bin := startBinary(t, from, tmp)
	loader := startLoader(t, from, tmp+"/loader")
	cut := publishCut(t, from)
	startWrite(t, tmp+"/cut.sh", publishCutHead+cut+publishCutTail)
	rec := publishRecorded{Cut: strings.Split(strings.TrimSuffix(cut, "\n"), "\n")}
	for _, c := range publishCases {
		f, gh := publishBuild(t, c)
		rec.Runs = append(rec.Runs, publishBash(t, f, c, gh, loader, tmp+"/cut.sh", bin))
	}
	version := startBashOut(t, os.Environ(), "-c", `printf '%s' "${BASH_VERSION}"`)
	rec.Recorded = "bash " + version + "'s board_pr open from bin/lib/lifecycle.sh, its lines from remote get-url to " +
		"the split-pr write (cut), over TestPublishRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, publishRecordFile, string(out)+"\n")
}

// publishCut is board_pr open's lines in from's bin/lib/lifecycle.sh from publishCutFrom's line to
// the fi after publishCutTo.
func publishCut(t *testing.T, from string) string {
	t.Helper()
	b, err := os.ReadFile(from + "/bin/lib/lifecycle.sh")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	i, j := strings.Index(src, publishCutFrom), strings.Index(src, publishCutTo)
	if i < 0 || j < i {
		t.Fatalf("bin/lib/lifecycle.sh has no %s before %s, so there is no cut to record", publishCutFrom, publishCutTo)
	}
	k := strings.Index(src[j:], publishCutEnd)
	if k < 0 {
		t.Fatalf("bin/lib/lifecycle.sh has no fi after %s", publishCutTo)
	}
	return src[strings.LastIndexByte(src[:i], '\n')+1 : j+k+len(publishCutEnd)]
}

// publishBash runs the cut for c over f, gh answering as gh says, and gives its run.
func publishBash(t *testing.T, f publishFx, c publishCase, gh publishGh, loader, cut, bin string) startRun {
	t.Helper()
	die, log, answers := f.root+"/die", f.root+"/gh.log", f.root+"/gh"
	publishScript(t, f.root+"/stubs/gh", publishStub)
	for k, a := range map[string]publishAnswer{"pr-list": gh.list, "pr-create": gh.create} {
		startWrite(t, answers+"/"+k+".out", a.out)
		startWrite(t, answers+"/"+k+".err", a.err)
		startWrite(t, answers+"/"+k+".rc", strconv.Itoa(a.rc)+"\n")
	}
	in := f.in(c)
	sign := "false"
	if c.sign {
		sign = "true"
	}
	ctx, cancel := context.WithTimeout(context.Background(), startTestBashWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", publishDriver, "_", loader, cut,
		in.Name, in.Worktree, in.Branch, in.Base, in.SplitDir, in.Title, in.BodyFile)
	cmd.Dir = f.project
	cmd.Env = append(startBashEnv(), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "FX_DIE="+die, "FX_GH="+log,
		"FX_GHDIR="+answers, "FX_BIN="+f.root+"/stubs", "FX_TRAILERS="+c.trailers, "FX_SIGN="+sign)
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
	if b, err := os.ReadFile(log); err == nil {
		run.Gh = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	return f.runOf(c, run)
}

// If a call ran under the other kind's bound, a merged-or-closed read killed or cut at its bound
// passed as "no", or one that ended on a Ctrl-C's 130 did, a reflog read that failed went on, a
// staged-changes read cut at its bound or ended on 130 read as "nothing to commit", gh's output that is no list went on, a failed push still opened a PR, or a
// split-pr write that failed passed, a row goes red.
func TestPublishDoubles(t *testing.T) {
	const net, local = 7 * time.Second, 9 * time.Second
	lb, nb := " "+local.String(), " "+net.String()
	tmp := t.TempDir()
	killed := iface.GitResult{Code: -9, Stderr: "killed\n"}
	cut := iface.GitResult{Code: -9, TimedOut: true}
	gone := publishAnswer{out: publishPRs("MERGED", publishTestURL, "h")}
	made := publishAnswer{out: publishTestURL + "\n"}
	for _, tc := range []struct {
		name    string
		ends    map[string]iface.GitResult
		noStart string
		gh      publishGh
		split   string
		want    error
		calls   []string
		bounds  []string
	}{
		{name: "through", gh: publishGh{list: gone, create: made}, split: tmp,
			calls:  []string{"remote" + lb, "reflog" + lb, "merge-base" + lb, "merge-base" + lb, "add" + lb, "diff" + lb, "commit" + lb, "push" + nb},
			bounds: []string{"pr list" + nb, "pr create" + nb}},
		{name: "merge-base killed", ends: map[string]iface.GitResult{"merge-base": killed}, gh: publishGh{list: gone},
			want:   Refusal{Text: "board-pr: cannot tell whether the PR on board/x has merged or closed"},
			calls:  []string{"remote" + lb, "reflog" + lb, "merge-base" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "merge-base cut", ends: map[string]iface.GitResult{"merge-base": cut}, gh: publishGh{list: gone},
			want:   Refusal{Text: "board-pr: cannot tell whether the PR on board/x has merged or closed"},
			calls:  []string{"remote" + lb, "reflog" + lb, "merge-base" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "merge-base ends on a Ctrl-C's 130", ends: map[string]iface.GitResult{"merge-base": {Code: 130}}, gh: publishGh{list: gone},
			want:   Refusal{Text: "board-pr: cannot tell whether the PR on board/x has merged or closed"},
			calls:  []string{"remote" + lb, "reflog" + lb, "merge-base" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "merge-base does not start", noStart: "merge-base", gh: publishGh{list: gone, create: made},
			calls:  []string{"remote" + lb, "reflog" + lb, "merge-base" + lb, "add" + lb, "diff" + lb, "commit" + lb, "push" + nb},
			bounds: []string{"pr list" + nb, "pr create" + nb}},
		{name: "reflog killed", ends: map[string]iface.GitResult{"reflog": killed}, gh: publishGh{list: gone},
			want: Bare{Code: 137}, calls: []string{"remote" + lb, "reflog" + lb}, bounds: []string{"pr list" + nb}},
		{name: "staged changes cut", ends: map[string]iface.GitResult{"diff": {Code: -9, TimedOut: true, Stderr: "cut\n"}},
			gh:     publishGh{list: publishAnswer{out: "[]"}},
			want:   Refusal{Text: "board-pr: cannot tell whether /wt has changes to commit", Stderr: "cut\n"},
			calls:  []string{"remote" + lb, "reflog" + lb, "add" + lb, "diff" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "staged changes end on a Ctrl-C's 130", ends: map[string]iface.GitResult{"diff": {Code: 130}},
			gh:     publishGh{list: publishAnswer{out: "[]"}},
			want:   Refusal{Text: "board-pr: cannot tell whether /wt has changes to commit"},
			calls:  []string{"remote" + lb, "reflog" + lb, "add" + lb, "diff" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "gh pr list gives no list", gh: publishGh{list: publishAnswer{out: "{}"}},
			want:   Bare{Stderr: "gh pr list gave no list of PRs: json: cannot unmarshal object into Go value of type []struct { State string; URL string; HeadRefOid string }\n", Code: 1},
			calls:  []string{"remote" + lb},
			bounds: []string{"pr list" + nb}},
		{name: "the push fails", ends: map[string]iface.GitResult{"push": {Code: 1, Stderr: "rejected\n"}},
			gh:     publishGh{list: publishAnswer{out: "[]"}, create: made},
			want:   Refusal{Text: "board-pr: cannot push board/x", Stderr: "rejected\n"},
			calls:  []string{"remote" + lb, "reflog" + lb, "add" + lb, "diff" + lb, "commit" + lb, "push" + nb},
			bounds: []string{"pr list" + nb}},
		{name: "split-pr cannot be written", gh: publishGh{list: publishAnswer{out: "[]"}, create: made}, split: tmp + "/missing",
			want:   Bare{Stderr: "open " + tmp + "/missing/split-pr: no such file or directory\n", Code: 1},
			calls:  []string{"remote" + lb, "reflog" + lb, "add" + lb, "diff" + lb, "commit" + lb, "push" + nb},
			bounds: []string{"pr list" + nb, "pr create" + nb}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ends := map[string]iface.GitResult{"remote": {Stdout: "/origin.git\n"}, "reflog": {Stdout: "b\na\n"}, "diff": {Code: 1}}
			maps.Copy(ends, tc.ends)
			repo := &startRepo{ends: ends, noStart: map[string]bool{tc.noStart: true}}
			host := &publishHost{gh: tc.gh}
			var errs bytes.Buffer
			d := Deps{Repo: repo, CodeHost: host, Store: store.Files{}, NetBound: net, LocalBound: local, Stderr: &errs}
			url, err := d.Publish(PublishIn{Worktree: "/wt", Base: "main", Branch: "board/x", Name: "x", SplitDir: tc.split})
			if err != tc.want || (err == nil && url != publishTestURL) {
				t.Errorf("Publish gave %q, %#v; want %#v", url, err, tc.want)
			}
			if !slices.Equal(repo.calls, tc.calls) || !slices.Equal(host.bounds, tc.bounds) {
				t.Errorf("git calls %q and gh calls %q; want %q and %q", repo.calls, host.bounds, tc.calls, tc.bounds)
			}
		})
	}
}
