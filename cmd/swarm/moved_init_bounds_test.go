package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// initBoundsWarm is the argument a stub exits 0 on at once. macOS takes 1 to 2 s over the first run of a new
// program, so each stub is run once before init: that first run would pass init's bound of 1 s by itself.
const initBoundsWarm = "warm"

// initBoundsHang is how many seconds a stub's hung call sleeps, and initBoundsLimit how long init may take
// with one: far past its bound of 1 s, as a loaded machine starts init's other programs slowly.
const (
	initBoundsHang  = "60"
	initBoundsLimit = 30 * time.Second
)

// If init read git or make with no bound, a hung one would hang it; if it took a hung read for an answer,
// it would set up a folder that may be no repo, or write a hook where core.hooksPath may forbid it. This
// goes red on each. That the hung program's group is killed is held by TestRunGroupKillsAtBound and
// TestHasMakeTargetKillsMakesWholeGroupAtTheBound.
func TestMovedInitBounds(t *testing.T) {
	realGit, err := exec.LookPath("git")
	initMust(t, err)
	plugin, err := filepath.Abs("../..")
	initMust(t, err)
	hang := func(when string) string {
		return "#!/bin/sh\n[ \"$1\" != " + initBoundsWarm + " ] || exit 0\ncase \"$*\" in " + when + ") exec sleep " + initBoundsHang + " ;; esac\nexec '" + realGit + "' \"$@\"\n"
	}
	for _, c := range []struct {
		name, program, stub string
		code                int
		line                string
		stderr, hook        bool // whether line is on stderr, and whether init wrote the hook
	}{
		{name: "make -n check", program: "make", stub: hang("*"), hook: true,
			line: "make has no check target: add one to the Makefile; until then CI fails every change that is not board-only, and the hook checks nothing"},
		{name: "git rev-parse --show-toplevel", program: "git", stub: hang(`"-C . rev-parse --show-toplevel"`), code: initFailed, stderr: true,
			line: "swarm: init: not in a git repo; run it from your project's root"},
		{name: "git config core.hooksPath", program: "git", stub: hang(`"-C "*" config core.hooksPath"`),
			line: "wrote no hook: cannot read core.hooksPath (git config exited 142); run init again"},
	} {
		t.Run(c.name, func(t *testing.T) {
			proj, _ := initProjectDir(t)
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, c.program), c.stub)
			initMust(t, exec.Command(filepath.Join(bin, c.program), initBoundsWarm).Run())
			t.Chdir(proj)
			start := time.Now()
			code, stdout, stderr := runMain(t, []string{envDispatched + "=1", envHome + "=" + plugin, envProject + "=" + proj, envBoard + "=" + proj + "/docs",
				"PATH=" + bin + string(os.PathListSeparator) + os.Getenv(envPath), initWaitEnv + "=1"}, "", initEntry)
			if took := time.Since(start); took > initBoundsLimit {
				t.Errorf("init took %v with a hung %s, want its bound of 1 s to end the call", took, c.name)
			}
			out := stdout
			if c.stderr {
				out = stderr
			}
			if code != c.code || !strings.Contains("\n"+out, "\n"+c.line+"\n") {
				t.Errorf("init exits %d, want %d and the line %q; stdout:\n%s\nstderr:\n%s", code, c.code, c.line, stdout, stderr)
			}
			if _, err := os.Stat(proj + "/.git/hooks/pre-commit"); (err == nil) != c.hook {
				t.Errorf("the hook is there: %v, want %v", err == nil, c.hook)
			}
		})
	}
}
