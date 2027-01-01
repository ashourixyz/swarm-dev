package leadsession

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests run the real hooks/user-caught-reminder.sh under the bash on PATH, with a stub in the
// binary's place, alone and as hooks/hooks.json names it.

// hookBound is how long a run of a hook may take, on a slow machine.
const hookBound = 30 * time.Second

// hookInput is the hook's JSON on stdin, and hookLine what the stub binary prints before it.
const (
	hookInput = `{"prompt": "you missed a red CI run"}`
	hookLine  = "the reminder for "
)

// The stub binaries: each logs its arguments to CALLS. The first answers as _user-caught-reminder does in
// the lead's session, with a line on stderr too; the second is one older than that entry.
const (
	hookGood  = "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\nprintf '" + hookLine + "'\ncat\necho noise >&2\n"
	hookStale = "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\necho \"swarm: the binary has no command '$1'\" >&2\nexit 2\n"
)

// hookFx is a plugin root whose files are links to the checkout's, a folder to run in, the log of the
// programs run, and the environment of a session that is no agent's, with a go and a gh that log their
// calls first on PATH.
type hookFx struct {
	root, cwd, calls string
	env              []string
}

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

// newHookFx makes a hookFx whose SWARMDEV_BIN names binary, or is unset for "". The root has what a hook
// that built or fetched a binary would need, and no swarm, where the checkout's own may hold a built one.
func newHookFx(t *testing.T, binary string) *hookFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hooks/user-caught-reminder.sh", "hooks/agent-state.sh", "bin/binary.sh", "scripts/build.sh", "go.mod", "cmd"} {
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
	stubs := t.TempDir()
	fx := &hookFx{root: root, cwd: cwd, calls: filepath.Join(stubs, "calls")}
	for _, name := range []string{"go", "gh"} {
		hookProgram(t, filepath.Join(stubs, name), "#!/bin/sh\necho \""+name+" $*\" >> \"$CALLS\"\nexit 1\n")
	}
	fx.env = []string{"PATH=" + stubs + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + cwd,
		"CALLS=" + fx.calls, "CLAUDE_PLUGIN_ROOT=" + root}
	if binary != "" {
		hookProgram(t, filepath.Join(stubs, "named"), binary)
		fx.env = append(fx.env, "SWARMDEV_BIN="+filepath.Join(stubs, "named"))
	}
	return fx
}

// run runs command through sh, as Claude Code runs a hook's, on hookInput, and gives its stdout. A
// command that fails, or prints on stderr, fails the test.
func (fx *hookFx) run(t *testing.T, command string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), hookBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	var stdout, stderr strings.Builder
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = fx.cwd, fx.env, strings.NewReader(hookInput), &stdout, &stderr
	if err := cmd.Run(); err != nil || stderr.String() != "" {
		t.Errorf("%s: %v, stderr %q; want exit 0 and nothing", command, err, stderr.String())
	}
	return stdout.String()
}

// wantCalls checks the programs run, a line each.
func (fx *hookFx) wantCalls(t *testing.T, want string) {
	t.Helper()
	if got, err := os.ReadFile(fx.calls); string(got) != want || err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("programs run: %q (%v); want %q", got, err, want)
	}
}

// If the hook builds or fetches a missing binary, hands the binary other arguments or no stdin, loses its
// stdout, or passes on its exit code (a UserPromptSubmit hook's 2 drops the user's prompt) or its stderr,
// a case goes red.
func TestHook(t *testing.T) {
	for _, c := range []struct {
		name, binary string
		runs         bool
		stdout       string
	}{
		{name: "a binary", binary: hookGood, runs: true, stdout: hookLine + hookInput},
		{name: "no binary"},
		{name: "a stale binary that exits 2", binary: hookStale, runs: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := newHookFx(t, c.binary)
			if got := fx.run(t, `"${CLAUDE_PLUGIN_ROOT}/hooks/user-caught-reminder.sh"`); got != c.stdout {
				t.Errorf("stdout %q, want %q", got, c.stdout)
			}
			want := ""
			if c.runs {
				want = "_user-caught-reminder " + fx.cwd + "\n"
			}
			fx.wantCalls(t, want)
		})
	}
}

// If hooks.json drops, reorders or renames a UserPromptSubmit hook, or takes its timeout away, or stops
// running the reminder's hook, which logs the event, on every UserPromptExpansion, or if agent-state.sh
// prints a word into the lead's prompt, this goes red.
func TestHookPromptCommands(t *testing.T) {
	data, err := os.ReadFile("../../hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	type command struct {
		Command string
		Timeout int
	}
	var file struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []command
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var got []command
	for _, entry := range file.Hooks["UserPromptSubmit"] {
		got = append(got, entry.Hooks...)
	}
	reminder := command{`"${CLAUDE_PLUGIN_ROOT}/hooks/user-caught-reminder.sh"`, 30}
	want := []command{{`"${CLAUDE_PLUGIN_ROOT}/hooks/agent-state.sh" working`, 30}, reminder}
	if !slices.Equal(got, want) {
		t.Errorf("hooks.json's UserPromptSubmit hooks are %+v, want %+v", got, want)
	}
	typed := file.Hooks["UserPromptExpansion"]
	if len(typed) != 1 || typed[0].Matcher != "" || !slices.Equal(typed[0].Hooks, []command{reminder}) {
		t.Errorf("hooks.json's UserPromptExpansion entries are %+v, want %+v alone with no matcher", typed, reminder)
	}
	fx, printed := newHookFx(t, hookGood), ""
	for _, c := range got {
		printed += fx.run(t, c.Command)
	}
	if printed != hookLine+hookInput {
		t.Errorf("the prompt's hooks print %q, want the reminder's %q alone", printed, hookLine+hookInput)
	}
}
