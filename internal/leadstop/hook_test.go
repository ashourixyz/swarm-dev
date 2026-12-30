package leadstop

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
)

// These tests run the real hooks/lead-stop.sh under the bash on PATH, with a stub in the binary's place.

// hookBound is how long a run of the hook may take, on a slow machine.
const hookBound = 30 * time.Second

// hookBlock is what the stub binary prints on stdout, before its stdin.
const hookBlock = "the block JSON for "

// The stub binaries: each logs its arguments to CALLS. The first answers as _lead-stop does on a block,
// with a line on stderr too; the second is one older than _lead-stop.
const (
	hookGood  = "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\nprintf '" + hookBlock + "'\ncat\necho noise >&2\n"
	hookStale = "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\necho \"swarm: the binary has no command '$1'\" >&2\nexit 2\n"
)

// hookProgram writes body to path as a program. The lock keeps a child forked meanwhile from holding it
// open, when Linux refuses to run it.
func hookProgram(t *testing.T, path, body string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// hookPlugin makes a plugin root whose files are links to the checkout's: the hook, and what a hook that
// built or fetched a binary would need. The checkout's own root may hold a built swarm; this one holds none.
func hookPlugin(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hooks/lead-stop.sh", "bin/binary.sh", "scripts/build.sh", "go.mod", "cmd"} {
		file, err := filepath.Abs(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(file, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// If the hook starts the binary in an agent's session, builds or fetches a missing one, looks for it
// elsewhere, hands it other arguments or no stdin, loses its stdout, or passes on its exit code (Claude
// Code reads a Stop hook's 2 as a block) or its stderr, a case goes red.
func TestHook(t *testing.T) {
	const input = `{"stop_hook_active": false}`
	for _, c := range []struct {
		name, env string
		beside    string // the program at <root>/swarm, "" for none
		named     string // the program SWARMDEV_BIN names, "" for the variable unset
		runs      bool
		stdout    string
	}{
		{name: "the binary SWARMDEV_BIN names", named: hookGood, beside: hookStale, runs: true, stdout: hookBlock + input},
		{name: "the binary beside the hook", beside: hookGood, runs: true, stdout: hookBlock + input},
		{name: "a Claude agent's session", env: "SWARM_AGENT=builder", named: hookGood},
		{name: "any agent's session", env: "SWARM_GH_CALLER=builder", named: hookGood},
		{name: "no binary"},
		{name: "a stale binary that exits 2", named: hookStale, runs: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, stubs := hookPlugin(t), t.TempDir()
			cwd, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			calls := filepath.Join(stubs, "calls")
			for _, name := range []string{"go", "gh"} {
				hookProgram(t, filepath.Join(stubs, name), "#!/bin/sh\necho \""+name+" $*\" >> \"$CALLS\"\nexit 1\n")
			}
			env := []string{"PATH=" + stubs + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + cwd, "CALLS=" + calls}
			if c.env != "" {
				env = append(env, c.env)
			}
			if c.beside != "" {
				hookProgram(t, filepath.Join(root, "swarm"), c.beside)
			}
			if c.named != "" {
				hookProgram(t, filepath.Join(stubs, "named"), c.named)
				env = append(env, "SWARMDEV_BIN="+filepath.Join(stubs, "named"))
			}

			ctx, cancel := context.WithTimeout(context.Background(), hookBound)
			defer cancel()
			cmd := exec.CommandContext(ctx, filepath.Join(root, "hooks/lead-stop.sh"))
			var stdout, stderr strings.Builder
			cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = cwd, env, strings.NewReader(input), &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Errorf("the hook failed: %v; want exit 0", err)
			}
			if stdout.String() != c.stdout || stderr.String() != "" {
				t.Errorf("stdout %q, stderr %q; want %q and nothing", stdout.String(), stderr.String(), c.stdout)
			}
			want := ""
			if c.runs {
				want = "_lead-stop " + root + " " + cwd + "\n"
			}
			if got, err := os.ReadFile(calls); string(got) != want || err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("programs run: %q (%v); want %q", got, err, want)
			}
		})
	}
}
