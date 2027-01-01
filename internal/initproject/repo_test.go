package initproject

// The Go runs each case over a fixture of its own (a project with one commit, a local bare origin
// whose HEAD is trunk, real git) and is checked against testdata/repo/recorded.json, which
// TestRepoRecord wrote from bash's init_check, origin_head, init_ci, init_hook and init_commit_step
// over the same fixtures.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// repoRecordFile holds what bash did in each case, recorded with -initproject-repo-record.
const repoRecordFile = "testdata/repo/recorded.json"

// repoRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has the init steps:
// TestRepoRecord then runs them over each case's fixture and writes repoRecordFile.
var repoRecordFrom = flag.String("initproject-repo-record", "", "record "+repoRecordFile+" from this repo root's bin/swarm.sh")

const (
	repoTestLocal   = time.Minute
	repoTestAsk     = 15 * time.Second
	repoTestSlowAsk = time.Second
	repoTestBash    = 2 * time.Minute
	repoTestRoot    = "<root>"
	repoTestSSH     = "ssh -i /nowhere"
	// repoTestLastLine is bin/swarm.sh's last line, which the loader cuts so sourcing it runs nothing.
	repoTestLastLine = `main "$@"; exit`
)

// repoTestFiles are the paths a step may write, from the project's root; each one there after the
// run is recorded with its bytes and mode.
var repoTestFiles = []string{repoCIPath, repoGatePath, ".github/workflows/other.yml", ".git/hooks/pre-commit",
	".githooks/pre-commit", ".husky/_/pre-commit", ".husky/pre-commit"}

// repoCase is one run of a step: which (check, origin, ci, hook or commit), the board it is given, and
// what the case does to the fixture first.
type repoCase struct {
	name    string
	step    string
	board   string
	sub     string // the folder from the root the step runs in
	project string // the project it is given, from the fixture's root; "p" when empty
	noCheck bool   // the Makefile has no check target
	slow    bool   // ls-remote outlasts its bound
	sshEnv  bool   // the caller's GIT_SSH_COMMAND is set
	setup   func(t *testing.T, f repoFx)
}

var repoCases = []repoCase{
	{name: "not a repo", step: "check", sub: "../plain"},
	{name: "a subdirectory", step: "check", sub: "sub"},
	{name: "another project", step: "check", project: "other"},
	{name: "the root", step: "check"},
	{name: "origin/HEAD cached", step: "origin", setup: repoCached},
	{name: "asked of a local bare origin", step: "origin"},
	{name: "no origin", step: "origin", setup: repoNoOrigin},
	{name: "ls-remote hits its bound", step: "origin", slow: true},
	{name: "core.sshCommand set", step: "origin", setup: func(t *testing.T, f repoFx) {
		f.git(t, "config", "core.sshCommand", "ssh -o X=1")
	}},
	{name: "GIT_SSH_COMMAND set", step: "origin", sshEnv: true},
	{name: "ci: a fresh repo, board in it", step: "ci", board: "docs/"},
	{name: "ci: a fresh repo, board at its root", step: "ci", board: ""},
	{name: "ci: a fresh repo, board outside it", step: "ci", board: repoOutside},
	{name: "ci: a workflow init wrote, with its gate", step: "ci", board: "docs/", setup: repoOurs(true)},
	{name: "ci: a workflow init wrote, without its gate", step: "ci", board: "docs/", setup: repoOurs(false)},
	{name: "ci: a workflow init wrote, board outside", step: "ci", board: repoOutside, setup: repoOurs(false)},
	{name: "ci: other workflows", step: "ci", board: "docs/", setup: repoOther},
	{name: "ci: other workflows, board outside", step: "ci", board: repoOutside, setup: repoOther},
	{name: "ci: no origin", step: "ci", board: "docs/", setup: repoNoOrigin},
	{name: "hook: a fresh hook", step: "hook", board: "docs/"},
	{name: "hook: a fresh hook, board outside", step: "hook", board: repoOutside},
	{name: "hook: an equal hook", step: "hook", board: "docs/", setup: func(t *testing.T, f repoFx) {
		tmpl := repoRead(t, filepath.Join(f.home, repoHookTemplate))
		repoWriteFile(t, f.root+"/p/.git/hooks/pre-commit", strings.Replace(strings.TrimRight(tmpl, "\n"), repoBoardMark, "docs/", 1)+"\n")
	}},
	{name: "hook: a hook already there", step: "hook", board: "docs/", setup: func(t *testing.T, f repoFx) {
		repoWriteFile(t, f.root+"/p/.git/hooks/pre-commit", "#!/bin/sh\necho mine\n")
	}},
	{name: "hook: core.hooksPath global", step: "hook", board: "docs/", setup: func(t *testing.T, f repoFx) {
		repoGit(t, f.root, "config", "--file", f.root+"/gitconfig", "core.hooksPath", f.root+"/global-hooks")
	}},
	{name: "hook: core.hooksPath local", step: "hook", board: "docs/", setup: func(t *testing.T, f repoFx) {
		f.git(t, "config", "core.hooksPath", ".githooks")
	}},
	{name: "hook: core.hooksPath husky's", step: "hook", board: "docs/", setup: func(t *testing.T, f repoFx) {
		f.git(t, "config", "core.hooksPath", ".husky/_")
	}},
	{name: "hook: no check target", step: "hook", board: "docs/", noCheck: true},
	{name: "commit: after a first run", step: "commit", board: "docs/", setup: repoFirstRun},
	{name: "commit: after a commit", step: "commit", board: "docs/", setup: func(t *testing.T, f repoFx) {
		repoFirstRun(t, f)
		f.git(t, "add", "-A")
		f.git(t, "commit", "-qm", "init")
	}},
	{name: "commit: with a changed file", step: "commit", board: "docs/", setup: func(t *testing.T, f repoFx) {
		repoFirstRun(t, f)
		f.git(t, "add", "-A")
		f.git(t, "commit", "-qm", "init")
		repoWriteFile(t, f.root+"/p/.gitignore", ".swarm/\nmore/\n")
	}},
	{name: "commit: board outside", step: "commit", board: repoOutside, setup: repoFirstRun},
}

// repoRun is what one run did: its stdout and stderr with the fixture's root as repoTestRoot, the
// files of repoTestFiles there after it, and the environment each ls-remote was given.
type repoRun struct {
	Name   string              `json:"name"`
	Stdout string              `json:"stdout"`
	Stderr string              `json:"stderr"`
	Files  map[string]repoFile `json:"files,omitempty"`
	Asks   []string            `json:"asks,omitempty"`
}

// repoFile is a file's bytes and permission bits.
type repoFile struct {
	Text string      `json:"text"`
	Mode fs.FileMode `json:"mode"`
}

// repoRecorded is the recording: which bash made it, and each case's run.
type repoRecorded struct {
	Recorded string    `json:"recorded"`
	Runs     []repoRun `json:"runs"`
}

// repoFx is one case's fixture: the root it lives under, holding p (the project), origin.git and
// gitconfig (git's global config for the case), and the plugin's root, whose templates the steps read.
type repoFx struct {
	root string
	home string
}

func (f repoFx) git(t *testing.T, args ...string) string { return repoGit(t, f.root+"/p", args...) }

// repoBuild makes c's fixture, with git's environment pointed at it for the rest of t, then runs c's
// setup.
func repoBuild(t *testing.T, c repoCase) repoFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	repoOK(t, err)
	home, err := filepath.Abs("../..")
	repoOK(t, err)
	f := repoFx{root: root, home: home}
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			repoOK(t, os.Unsetenv(k))
		}
	}
	repoWriteFile(t, root+"/gitconfig", "[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": root + "/gitconfig", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CEILING_DIRECTORIES": root, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t",
		"GIT_COMMITTER_EMAIL": "t@t", "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
	for _, d := range []string{"p/sub", "plain", "other"} {
		repoOK(t, os.MkdirAll(root+"/"+d, 0o755))
	}
	makefile := "check:\n\ttrue\n"
	if c.noCheck {
		makefile = "build:\n\ttrue\n"
	}
	repoWriteFile(t, root+"/p/Makefile", makefile)
	f.git(t, "init", "-q")
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", "first")
	repoGit(t, root, "clone", "-q", "--bare", root+"/p", root+"/origin.git")
	repoGit(t, root+"/origin.git", "branch", "trunk", "main")
	repoGit(t, root+"/origin.git", "symbolic-ref", "HEAD", "refs/heads/trunk")
	f.git(t, "remote", "add", "origin", root+"/origin.git")
	if c.setup != nil {
		c.setup(t, f)
	}
	return f
}

func repoCached(t *testing.T, f repoFx) {
	f.git(t, "fetch", "-q", "origin")
	f.git(t, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

func repoNoOrigin(t *testing.T, f repoFx) { f.git(t, "remote", "remove", "origin") }

func repoOurs(gate bool) func(t *testing.T, f repoFx) {
	return func(t *testing.T, f repoFx) {
		repoWriteFile(t, f.root+"/p/"+repoCIPath, repoCIMark+"; delete it\nname: CI\n")
		if gate {
			repoWriteFile(t, f.root+"/p/"+repoGatePath, "# my gate\n")
		}
	}
}

func repoOther(t *testing.T, f repoFx) {
	repoWriteFile(t, f.root+"/p/.github/workflows/other.yml", "name: other\n")
}

// repoFirstRun leaves what a first init leaves untracked: its own four files and two board templates.
func repoFirstRun(t *testing.T, f repoFx) {
	for _, p := range []string{".gitignore", ".claude/swarm/config", repoCIPath, repoGatePath, "docs/Board.base", "docs/stories/README.md"} {
		repoWriteFile(t, f.root+"/p/"+p, "# "+p+"\n")
	}
}

// repoTemplates is the board's template files under home, relative and C-sorted, as board_templates
// lists them.
func repoTemplates(t *testing.T, home string) []string {
	t.Helper()
	dir := filepath.Join(home, "templates/docs")
	var list []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, p)
			list = append(list, rel)
		}
		return err
	})
	repoOK(t, err)
	slices.Sort(list)
	return list
}

// repoAskGit is git that logs the environment each ls-remote is given, and with slow passes it no
// further and gives a run its bound cut short.
type repoAskGit struct {
	git.Repo
	slow bool
	asks *[]string
}

func (g repoAskGit) Run(call iface.GitCall) (iface.GitResult, error) {
	if !slices.Contains(call.Args, "ls-remote") {
		return g.Repo.Run(call)
	}
	val := func(k string) string {
		for _, kv := range slices.Backward(call.Env) {
			if v, ok := strings.CutPrefix(kv, k+"="); ok {
				return v
			}
		}
		if v, ok := os.LookupEnv(k); ok {
			return v
		}
		return "unset"
	}
	*g.asks = append(*g.asks, "GIT_SSH_COMMAND="+val("GIT_SSH_COMMAND")+" GIT_TERMINAL_PROMPT="+val("GIT_TERMINAL_PROMPT"))
	if g.slow {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return g.Repo.Run(call)
}

// repoGo runs c's step through the Go over f and gives its run.
func repoGo(t *testing.T, f repoFx, c repoCase) repoRun {
	t.Helper()
	if c.sshEnv {
		t.Setenv("GIT_SSH_COMMAND", repoTestSSH)
	}
	var asks []string
	perms := map[string]fs.FileMode{}
	r := Repo{
		Git:   repoAskGit{Repo: git.Repo{Group: true}, slow: c.slow, asks: &asks},
		Store: store.Files{},
		Write: func(p string, data []byte, perm fs.FileMode) error {
			perms[p] = perm
			return os.WriteFile(p, data, perm)
		},
		MakeCheck:  func() bool { return !c.noCheck },
		Dir:        filepath.Join(f.root, "p", c.sub),
		Home:       f.home,
		LocalBound: repoTestLocal,
		AskBound:   repoTestAsk,
	}
	if c.sshEnv {
		r.SSHCommand = repoTestSSH
	}
	if c.slow {
		r.AskBound = repoTestSlowAsk
	}
	var out string
	var err error
	switch c.step {
	case "check":
		err = r.Check(f.project(c))
	case "origin":
		b, ok := r.OriginHead()
		out = map[bool]string{true: b + "\nrc=0\n", false: "rc=1\n"}[ok]
	case "ci":
		out, err = r.CI(c.board)
	case "hook":
		out, err = r.Hook(c.board)
	case "commit":
		out = r.CommitStep(c.board, repoTemplates(t, f.home))
	}
	run := repoRun{Name: c.name, Stdout: out, Asks: asks}
	if err != nil {
		run.Stderr = "swarm: " + err.Error() + "\n"
	}
	return f.after(t, run, perms)
}

func (f repoFx) project(c repoCase) string {
	if c.project != "" {
		return f.root + "/" + c.project
	}
	return f.root + "/p"
}

// after gives run with the root put as repoTestRoot and the files of repoTestFiles there: each one's
// mode is the perm Write was given when perms has it, else the file's own.
func (f repoFx) after(t *testing.T, run repoRun, perms map[string]fs.FileMode) repoRun {
	t.Helper()
	run.Stdout = strings.ReplaceAll(run.Stdout, f.root, repoTestRoot)
	run.Stderr = strings.ReplaceAll(run.Stderr, f.root, repoTestRoot)
	for _, p := range repoTestFiles {
		full := f.root + "/p/" + p
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		mode, ok := perms[full]
		if !ok {
			mode = info.Mode().Perm()
		}
		if run.Files == nil {
			run.Files = map[string]repoFile{}
		}
		run.Files[p] = repoFile{Text: repoRead(t, full), Mode: mode}
	}
	return run
}

// TestRepo runs each case through the Go and checks it against what bash did in it.
func TestRepo(t *testing.T) {
	rec := repoLoad(t)
	for i, c := range repoCases {
		t.Run(c.name, func(t *testing.T) {
			repoSame(t, rec.Runs[i], repoGo(t, repoBuild(t, c), c))
		})
	}
}

// TestRepoAskBound: with AskBound not positive, OriginHead asks origin nothing and has no answer.
func TestRepoAskBound(t *testing.T) {
	f := repoBuild(t, repoCase{})
	var asks []string
	r := Repo{Git: repoAskGit{Repo: git.Repo{}, asks: &asks}, Store: store.Files{}, Dir: f.root + "/p", LocalBound: repoTestLocal}
	b, ok := r.OriginHead()
	if ok || b != "" || len(asks) > 0 {
		t.Errorf("OriginHead with no bound gave %q, %v and asked %q; want no answer and no ask", b, ok, asks)
	}
}

// TestRepoHookPerm: the fresh hook is written whole, last newline included, with perm 0777, as
// chmod +x leaves it.
func TestRepoHookPerm(t *testing.T) {
	rec := repoLoad(t)
	i := slices.IndexFunc(repoCases, func(c repoCase) bool { return c.name == "hook: a fresh hook" })
	hook := rec.Runs[i].Files[".git/hooks/pre-commit"]
	if hook.Mode != repoExecPerm || !strings.HasSuffix(hook.Text, "\nfi\n") {
		t.Errorf("bash's fresh hook has mode %o and ends %q; want 0777 and a last newline", hook.Mode, hook.Text[max(0, len(hook.Text)-8):])
	}
	repoSame(t, rec.Runs[i], repoGo(t, repoBuild(t, repoCases[i]), repoCases[i]))
}

func repoLoad(t *testing.T) repoRecorded {
	t.Helper()
	var rec repoRecorded
	repoOK(t, json.Unmarshal([]byte(repoRead(t, repoRecordFile)), &rec))
	var got, want []string
	for _, r := range rec.Runs {
		got = append(got, r.Name)
	}
	for _, c := range repoCases {
		want = append(want, c.name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", repoRecordFile, got, want)
	}
	return rec
}

// repoDriver runs one step the way init_project calls it: sourced from the loader, in the case's
// folder, with umask 000 so each file's mode is the perm bash asked for, under set -e for the steps
// that run under it.
const repoDriver = `source "$1" || exit 9
PROJECT_DIR="${FX_PROJECT}"; ORIGIN_ASK_SECONDS="${FX_ASK_SECONDS}"
cd "${FX_DIR}" || exit 9
umask 000
case "$2" in
  check) (set -e; init_check) ;;
  origin) if origin_head; then echo rc=0; else echo rc=1; fi ;;
  ci) (set -e; init_ci "$3") ;;
  hook) (set -e; init_hook "$3") ;;
  commit) (set -e; init_commit_step "$3") ;;
esac`

// repoGitStub logs the environment of each ls-remote to FX_ASK, then sleeps past the bound with
// FX_SLOW set, and runs the real git.
const repoGitStub = `#!/bin/bash
for a in "$@"; do
  if [ "$a" = ls-remote ]; then
    echo "GIT_SSH_COMMAND=${GIT_SSH_COMMAND-unset} GIT_TERMINAL_PROMPT=${GIT_TERMINAL_PROMPT-unset}" >> "${FX_ASK}"
    [ -z "${FX_SLOW}" ] || sleep 5
  fi
done
exec "${FX_GIT}" "$@"
`

// TestRepoRecord records repoRecordFile from the bash at -initproject-repo-record.
func TestRepoRecord(t *testing.T) {
	if *repoRecordFrom == "" {
		t.Skip("set -initproject-repo-record <repo root> to record " + repoRecordFile)
	}
	from, err := filepath.Abs(*repoRecordFrom)
	repoOK(t, err)
	tmp := t.TempDir()
	loader := repoLoader(t, from, tmp+"/loader")
	bin := os.Getenv("SWARMDEV_BIN")
	if bin == "" {
		bin = tmp + "/swarm"
		ctx, cancel := context.WithTimeout(context.Background(), repoTestBash)
		defer cancel()
		build := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/swarm")
		build.Dir = from
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
	}
	realGit, err := exec.LookPath("git")
	repoOK(t, err)
	repoWriteFile(t, tmp+"/stub/git", repoGitStub)
	repoOK(t, os.Chmod(tmp+"/stub/git", 0o755))
	rec := repoRecorded{Recorded: "bash's init_check, origin_head, init_ci, init_hook and init_commit_step from bin/swarm.sh, over TestRepoRecord's fixtures"}
	for _, c := range repoCases {
		f := repoBuild(t, c)
		rec.Runs = append(rec.Runs, repoBash(t, f, c, loader, tmp+"/stub", realGit, bin))
	}
	out, err := json.MarshalIndent(rec, "", " ")
	repoOK(t, err)
	repoWriteFile(t, repoRecordFile, string(out)+"\n")
}

// repoBash runs bash's step for c over f and gives its run.
func repoBash(t *testing.T, f repoFx, c repoCase, loader, stub, realGit, bin string) repoRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), repoTestBash)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", repoDriver, "_", loader, c.step, c.board)
	ask, slow := "15", ""
	if c.slow {
		ask, slow = "1", "1"
	}
	cmd.Env = append(repoBashEnv(c.sshEnv), "PATH="+stub+":"+os.Getenv("PATH"), "SWARM_PROJECT="+f.root+"/p", "SWARMDEV_BIN="+bin,
		"FX_PROJECT="+f.project(c), "FX_DIR="+filepath.Join(f.root, "p", c.sub), "FX_ASK_SECONDS="+ask,
		"FX_ASK="+f.root+"/asks", "FX_SLOW="+slow, "FX_GIT="+realGit)
	if c.sshEnv {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND="+repoTestSSH)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() == 9 {
			t.Fatalf("%s: bash: %v, stderr %q", c.name, err, stderr.String())
		}
	}
	run := repoRun{Name: c.name, Stdout: stdout.String(), Stderr: stderr.String()}
	if b, err := os.ReadFile(f.root + "/asks"); err == nil {
		run.Asks = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
	return f.after(t, run, nil)
}

// repoBashEnv is the test's environment without any SWARM_, SWARMDEV_, HERDR_ or GIT_SSH_COMMAND
// setting, so the bash reaches only the fixture's project.
func repoBashEnv(keepSSH bool) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, "SWARM_") && !strings.HasPrefix(k, "SWARMDEV_") && !strings.HasPrefix(k, "HERDR_") &&
			(keepSSH || k != "GIT_SSH_COMMAND") {
			env = append(env, kv)
		}
	}
	return env
}

// repoLoader writes from's bin/swarm.sh less its last line to dir/bin/swarm.sh, beside links to the
// folders it sources and reads, and gives its path.
func repoLoader(t *testing.T, from, dir string) string {
	t.Helper()
	text := strings.TrimSuffix(repoRead(t, from+"/bin/swarm.sh"), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != repoTestLastLine {
		t.Fatalf("bin/swarm.sh no longer ends in %s, so the loader cannot cut it", repoTestLastLine)
	}
	repoWriteFile(t, dir+"/bin/swarm.sh", text[:cut+1])
	for _, d := range []string{"bin/lib", "bin/settings", "bin/readonly", "bin/ported", "templates", "internal"} {
		repoOK(t, os.Symlink(from+"/"+d, dir+"/"+d))
	}
	return dir + "/bin/swarm.sh"
}

// repoGit runs git -C dir args and gives its stdout, failing the test when git fails.
func repoGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), repoTestBash)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func repoRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	repoOK(t, err)
	return string(b)
}

func repoWriteFile(t *testing.T, p, text string) {
	t.Helper()
	repoOK(t, os.MkdirAll(filepath.Dir(p), 0o755))
	repoOK(t, os.WriteFile(p, []byte(text), 0o644))
}

func repoOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// repoSame fails t when the Go's run differs from bash's.
func repoSame(t *testing.T, bash, goRun repoRun) {
	t.Helper()
	if !reflect.DeepEqual(bash, goRun) {
		b, _ := json.MarshalIndent(bash, "", " ")
		g, _ := json.MarshalIndent(goRun, "", " ")
		t.Errorf("the Go did\n%s\nbash did\n%s", g, b)
	}
}

// TestRepoOtherWorkflowsBoardOutside: with workflows of its own and a board outside the repo, CI
// prints the step that refuses files under .swarm/ and nothing of the board-only gate, writes nothing,
// and a second run prints the same. A board in the repo prints the gate step first, as before.
func TestRepoOtherWorkflowsBoardOutside(t *testing.T) {
	want := "left   .github/workflows (it exists); add this step to the job that runs your checks, before them\n" +
		"      - name: Refuse files under .swarm/\n" +
		"        run: |\n" +
		"          paths=\"$(git ls-tree -r --name-only HEAD .swarm/)\"\n" +
		"          [ -n \"${paths}\" ] || exit 0\n" +
		"          echo \"::error::.swarm/ holds the swarm's local state and is never committed. Run git rm -r -f --cached -- :/.swarm/ and commit that. It is tracked here:\"\n" +
		"          printf '%s\\n' \"${paths}\"\n" +
		"          exit 1\n"
	c := repoCase{step: "ci", board: repoOutside, setup: repoOther}
	f := repoBuild(t, c)
	first := repoGo(t, f, c)
	if first.Stdout != want {
		t.Errorf("CI printed %q; want %q", first.Stdout, want)
	}
	if strings.Contains(first.Stdout, "board-only") {
		t.Errorf("CI named the board-only gate for a board outside the repo: %q", first.Stdout)
	}
	if len(first.Files) != 1 || first.Files[".github/workflows/other.yml"].Text != "name: other\n" {
		t.Errorf("CI changed the files to %v; want only the workflow it left", first.Files)
	}
	if second := repoGo(t, f, c); !reflect.DeepEqual(first, second) {
		t.Errorf("a second run gave %v; want %v", second, first)
	}

	in := repoCase{step: "ci", board: "docs/", setup: repoOther}
	got := repoGo(t, repoBuild(t, in), in).Stdout
	if !strings.HasPrefix(got, "wrote  .github/swarm-board-only.sh (CI's board-only gate)\nleft   .github/workflows (it exists); add these steps") {
		t.Errorf("a board in the repo printed %q; want the gate and its steps as before", got)
	}
}
