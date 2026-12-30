package shim

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// These tests run the real bin/gh-shim/gh under the bash on PATH, with stubs for the programs it runs.

// wrapperBound is how long a run of the wrapper may take, on a slow machine.
const wrapperBound = 30 * time.Second

// wrapperGh is the real gh: it logs its call to CALLS, prints what it was given and exits 5.
const wrapperGh = `#!/bin/sh
echo "gh $*" >> "$CALLS"
echo "args: $*"
echo "vars: ${CLAUDECODE-unset} ${CLAUDE_CODE_ENTRYPOINT-unset} ${AI_AGENT-unset}"
echo "depth: $SWARM_GH_SHIM_DEPTH"
cat
echo "gh's stderr" >&2
exit 5
`

// wrapperRan is what wrapperGh prints when the wrapper ran it as it should, from a depth of 2.
const wrapperRan = "args: pr view 7\nvars: unset unset unset\ndepth: 3\nhello\n"

// wrapperFx is a plugin root whose bin/ files are links to the checkout's, with no swarm or ghshim at it,
// where the checkout's own may hold built ones, a folder with the real gh and a go that logs its calls,
// and a folder to run in.
type wrapperFx struct {
	root, stubs, cwd string
	calls, log       string // the programs run, and the shim's own log
	depth            string // how many shims deep the call is
	bin              string // SWARMDEV_BIN, "" for unset
	shim             string // the wrapper to run
	first            string // the folders before the stubs on PATH
}

// wrapperProgram writes body to path as a program. The lock keeps a child forked meanwhile from holding
// it open, when Linux refuses to run it.
func wrapperProgram(t *testing.T, path, body string) {
	t.Helper()
	ghShimTestMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	ghShimTestMust(t, err)
}

// wrapperSay is a stub that logs name and its arguments to CALLS.
func wrapperSay(name string) string {
	return "#!/bin/sh\necho \"" + name + " $*\" >> \"$CALLS\"\n"
}

// wrapperLink links path to the checkout's file name.
func wrapperLink(t *testing.T, name, path string) {
	t.Helper()
	file, err := filepath.Abs(filepath.Join("../../..", name))
	ghShimTestMust(t, err)
	ghShimTestMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	ghShimTestMust(t, os.Symlink(file, path))
}

func newWrapperFx(t *testing.T) *wrapperFx {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	ghShimTestMust(t, err)
	fx := &wrapperFx{root: dir + "/root", stubs: dir + "/stubs", cwd: dir + "/cwd", calls: dir + "/calls", log: dir + "/log", depth: "2"}
	ghShimTestMust(t, os.MkdirAll(fx.cwd, 0o755))
	fx.shim = fx.root + "/bin/gh-shim/gh"
	fx.first = filepath.Dir(fx.shim)
	wrapperLink(t, "bin/gh-shim/gh", fx.shim)
	wrapperLink(t, "bin/binary.sh", fx.root+"/bin/binary.sh")
	wrapperProgram(t, fx.stubs+"/gh", wrapperGh)
	wrapperProgram(t, fx.stubs+"/go", wrapperSay("go"))
	return fx
}

// run runs the wrapper on pr view 7 with hello on stdin, in an agent's session, and gives its stdout,
// stderr and exit code.
func (fx *wrapperFx) run(t *testing.T) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wrapperBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, fx.shim, "pr", "view", "7")
	cmd.Env = []string{
		"PATH=" + strings.Join([]string{fx.first, fx.stubs, os.Getenv("PATH")}, string(os.PathListSeparator)),
		"HOME=" + fx.cwd, "CALLS=" + fx.calls, agentenv.SwarmGhLog + "=" + fx.log, ghShimDepth + "=" + fx.depth,
		"CLAUDECODE=1", "CLAUDE_CODE_ENTRYPOINT=cli", "AI_AGENT=claude",
	}
	if fx.bin != "" {
		cmd.Env = append(cmd.Env, "SWARMDEV_BIN="+fx.bin)
	}
	var stdout, stderr strings.Builder
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = fx.cwd, strings.NewReader("hello\n"), &stdout, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("the wrapper did not run to its end: %v, %v", err, ctx.Err())
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// wantCalls checks the programs run, a line each.
func (fx *wrapperFx) wantCalls(t *testing.T, want string) {
	t.Helper()
	if got, err := os.ReadFile(fx.calls); string(got) != want || err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("programs run: %q (%v); want %q", got, err, want)
	}
}

// If the wrapper with no binary loses gh's arguments, stdin or exit code, adds a line to its stderr, keeps
// an agent variable, does not raise the depth, builds or downloads a binary, or logs the call, a case goes
// red. The second is an installed copy before its first fetch.
func TestWrapperNoBinary(t *testing.T) {
	for name, bin := range map[string]string{"SWARMDEV_BIN names no file": "/no/such/binary", "none at the root": ""} {
		t.Run(name, func(t *testing.T) {
			fx := newWrapperFx(t)
			fx.bin = bin
			stdout, stderr, code := fx.run(t)
			if stdout != wrapperRan || stderr != "gh's stderr\n" || code != 5 {
				t.Errorf("stdout %q, stderr %q, exit %d; want %q, gh's line, 5", stdout, stderr, code, wrapperRan)
			}
			fx.wantCalls(t, "gh pr view 7\n")
			if data, err := os.ReadFile(fx.log); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the call was logged: %q (%v)", data, err)
			}
		})
	}
}

// If the wrapper with no binary ran itself, or went on past itself to the gh after it, or ran gh past the
// depth cap, a case goes red. The copy is in a folder not named gh-shim, which the search does not skip.
func TestWrapperNoBinaryRefuses(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(t *testing.T, fx *wrapperFx) string // sets the case up and gives the line's start
	}{
		{"itself first on PATH", func(t *testing.T, fx *wrapperFx) string {
			fx.first = fx.root + "/bin/copy"
			fx.shim = fx.first + "/gh"
			wrapperLink(t, "bin/gh-shim/gh", fx.shim)
			return "gh: the next gh on PATH, " + fx.first + ", is this shim itself (" + fx.shim + ")"
		}},
		{"4 deep", func(_ *testing.T, fx *wrapperFx) string {
			fx.depth = "4"
			return "gh: shims are running inside one another 4 deep"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := newWrapperFx(t)
			line := c.set(t, fx)
			stdout, stderr, code := fx.run(t)
			if stdout != "" || !strings.HasPrefix(stderr, line+";") || strings.Count(stderr, "\n") != 1 || code != 1 {
				t.Errorf("stdout %q, stderr %q, exit %d; want nothing, the one line %q, 1", stdout, stderr, code, line)
			}
			fx.wantCalls(t, "")
		})
	}
}

// If the wrapper ran the swarm binary with a ghshim beside it, or gave either other arguments, or took a
// bare SWARMDEV_BIN for a name to look up on PATH, a case goes red.
func TestWrapperRunsTheBinary(t *testing.T) {
	for _, c := range []struct {
		name, bin string
		programs  map[string]string // each program's path under the fixture's folder, and the name it logs
		want      string            // the call, before the wrapper's path and gh's arguments
	}{
		{"the ghshim beside it", "", map[string]string{"root/swarm": "swarm", "root/ghshim": "ghshim"}, "ghshim "},
		{"no ghshim beside it", "", map[string]string{"root/swarm": "swarm"}, "swarm _gh-shim "},
		{"a bare name is the cwd's file", "named", map[string]string{"cwd/named": "cwd's", "stubs/named": "PATH's"}, "cwd's _gh-shim "},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := newWrapperFx(t)
			fx.bin = c.bin
			for path, name := range c.programs {
				wrapperProgram(t, filepath.Join(filepath.Dir(fx.root), path), wrapperSay(name))
			}
			if stdout, stderr, code := fx.run(t); stdout != "" || stderr != "" || code != 0 {
				t.Errorf("stdout %q, stderr %q, exit %d; want nothing, nothing, 0", stdout, stderr, code)
			}
			fx.wantCalls(t, c.want+fx.shim+" pr view 7\n")
		})
	}
}
