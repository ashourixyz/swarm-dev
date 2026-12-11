package touchesrows

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The comparison: touches_rows.py --idle, as bash's idle_now runs it, and Idle over the real git,
// each over every case of testdata/idle/cases.json, each wanting the case's lines. It skips once the
// Python has no --idle mode (the next-switch story deletes it), and TestIdle keeps the wants.
const (
	idleCompareScript = "../../bin/lib/touches_rows.py"
	idleCompareNoMode = "no mode"       // what the Python says on a mode it does not have
	idleCompareRun    = 2 * time.Minute // how long one Python or git run may take
	idleCompareHang   = "30"            // seconds a hung git sleeps, past the 5 s bound
	idleCompareGitEnv = "GIT_CONFIG_NOSYSTEM=1"
)

// idleCompareEnv is the git environment both sides run under: no user or system config, so no
// signing or hooks, and no repository found above the fixture's root.
func idleCompareEnv(root string) []string {
	return []string{"GIT_CONFIG_GLOBAL=/dev/null", idleCompareGitEnv, "GIT_CEILING_DIRECTORIES=" + root}
}

// idleCompareGit runs git in dir with args under the fixture's environment, failing the test on an error.
func idleCompareGit(t *testing.T, root, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), idleCompareRun)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), idleCompareEnv(root)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git -C %s %q: %v\n%s", dir, args, err, out)
	}
}

// idleCompareRepos makes the project and each of the case's repos a git repository with one commit,
// in place of the .git folders idleTestBuild leaves, and each of the case's story branches.
func idleCompareRepos(t *testing.T, c idleTestCase, root string) {
	t.Helper()
	for _, r := range append([]string{""}, c.Repos...) {
		dir := idleTestCheckout(root, r)
		if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
			t.Fatal(err)
		}
		idleCompareGit(t, root, dir, "init", "-q")
		idleCompareGit(t, root, dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "base")
		for _, s := range c.Branches[r] {
			idleCompareGit(t, root, dir, "branch", "story/"+s)
		}
	}
}

// idleCompareStub writes a git first on PATH that sleeps past the bound when it reads one of the
// case's hung checkouts, and runs the real git otherwise, and gives the folder it is in ("" for a
// case with none hung).
func idleCompareStub(t *testing.T, c idleTestCase, root string) string {
	t.Helper()
	if len(c.Hang) == 0 {
		return ""
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	var arms strings.Builder
	for _, r := range c.Hang {
		arms.WriteString("    " + strconv.Quote(idleTestCheckout(root, r)) + ") exec sleep " + idleCompareHang + " ;;\n")
	}
	dir := filepath.Join(root, "stub")
	idleTestWrite(t, filepath.Join(dir, "git"), "#!/bin/sh\nfor a in \"$@\"; do\n  case \"$a\" in\n"+arms.String()+
		"  esac\ndone\nexec "+strconv.Quote(real)+" \"$@\"\n")
	if err := os.Chmod(filepath.Join(dir, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// idlePython runs touches_rows.py --idle over the board under root, as idle_now runs it, with the
// case's settings, and gives its lines, its stderr and its error.
func idlePython(c idleTestCase, root, stub string, a IdleArgs) ([]string, string, error) {
	b := idleTestBoard(root)
	path := os.Getenv("PATH")
	if stub != "" {
		path = stub + string(os.PathListSeparator) + path
	}
	ctx, cancel := context.WithTimeout(context.Background(), idleCompareRun)
	defer cancel()
	// -E and -s keep the user's Python settings out; -B writes no bytecode into bin/lib. Not -I, which
	// would drop the script's folder from sys.path, where its imports live.
	cmd := exec.CommandContext(ctx, "python3", "-E", "-s", "-B", idleCompareScript, b.Stories, "--idle", b.Project, b.Repos, b.State)
	cmd.Env = append([]string{"PATH=" + path, "SWARM_AGENT_KINDS=" + strings.Join(a.Kinds, " "),
		"SWARM_QUEUE_MINUTES=" + strconv.Itoa(a.QueueMinutes), "SWARM_BACKLOG_CONDUCTOR=" + c.Backlog}, idleCompareEnv(root)...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	return strings.FieldsFunc(out.String(), func(r rune) bool { return r == '\n' }), stderr.String(), err
}

// idleCompareMode skips the test where the comparison cannot run: no python3, no touches_rows.py, or
// a touches_rows.py with no --idle mode. The probe is a board where the mode prints one line, a
// blocked story that waits on nothing: a touches_rows.py that says it has no such mode skips, and so
// does one that prints nothing, as a module whose __main__ block is gone does.
func idleCompareMode(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3: TestIdle checks the Go against the recorded wants alone")
	}
	if _, err := os.Stat(idleCompareScript); errors.Is(err, os.ErrNotExist) {
		t.Skip("touches_rows.py is gone: TestIdle checks the Go against the recorded wants alone")
	}
	c := idleTestCase{Name: "probe", Stories: []idleTestFile{
		{Slug: "a", Front: []string{"status: blocked", "depends_on: [b]", "touches: [x.go]"}},
		{Slug: "b", Front: []string{"status: blocked", "touches: [y.go]"}},
	}}
	root := idleTestBuild(t, c, float64(time.Now().Unix()))
	idleCompareRepos(t, c, root)
	got, stderr, err := idlePython(c, root, "", c.args(0))
	switch {
	case err != nil && strings.Contains(stderr, idleCompareNoMode), err == nil && len(got) == 0:
		t.Skip("touches_rows.py has no --idle mode: TestIdle checks the Go against the recorded wants alone")
	case err != nil:
		t.Fatalf("touches_rows.py --idle over the probe board: %v\n%s", err, stderr)
	}
}

// TestIdleMatchesPython: if the Go drifted from touches_rows.py --idle on any case, or a recorded
// want stopped being what the Python prints, this goes red. Each case runs the Python first, then
// Idle over the real git at that moment; the hung case's git sleeps past 5 s on both sides.
func TestIdleMatchesPython(t *testing.T) {
	idleCompareMode(t)
	for _, c := range idleTestLoad(t) {
		t.Run(c.Name, func(t *testing.T) { idleCompareCase(t, c) })
	}
}

// idleCompareCase runs one case on both sides. Its environment, a hung git's stub first on PATH
// too, lasts for the case alone.
func idleCompareCase(t *testing.T, c idleTestCase) {
	now := float64(time.Now().Unix())
	root := idleTestBuild(t, c, now)
	idleCompareRepos(t, c, root)
	stub := idleCompareStub(t, c, root)
	py, stderr, err := idlePython(c, root, stub, c.args(now))
	if err != nil {
		t.Fatalf("touches_rows.py --idle: %v\n%s", err, stderr)
	}
	idleTestSame(t, "touches_rows.py --idle", c, py)
	for _, kv := range idleCompareEnv(root) {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	if stub != "" {
		t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	got, err := Idle(store.Files{}, git.Repo{}, idleTestBoard(root), c.args(float64(time.Now().UnixNano())/float64(time.Second)))
	if err != nil {
		t.Fatalf("Idle: %v", err)
	}
	idleTestSame(t, "Idle over git", c, got)
}
