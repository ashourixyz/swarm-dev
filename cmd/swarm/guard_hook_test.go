package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// guardHookTimeout bounds one run of the hook.
const guardHookTimeout = time.Minute

// guardHookCommand is the command hooks.json runs on a Bash call.
func guardHookCommand(t *testing.T, repo string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, g := range file.Hooks["PreToolUse"] {
		if slices.Contains(strings.Split(g.Matcher, "|"), "Bash") {
			return g.Hooks[0].Command
		}
	}
	t.Fatal("hooks.json runs no hook on Bash")
	return ""
}

// The hook as Claude Code runs it, over the real binary, guard.Rules() and a real repository: a refusal of
// each rule, with its incident line, and a pass. If a rule left guard.Rules(), or a call cut short reached the
// binary as one that does not say merge, a case goes red.
func TestGuardHookRunsTheRules(t *testing.T) {
	base := guardBase(t)
	main, wt := guardCheckouts(t, base)
	guardWrite(t, filepath.Join(main, ".claude", "swarm", "config"), "") // the reset rule reads only a board's main checkout
	guardWrite(t, filepath.Join(main, "f"), "work\n")
	if out, err := exec.Command("git", "-C", main, "add", "f").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	guardWrite(t, filepath.Join(main, ".swarm", "stack", "x"), "") // story/x's record names no other story
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	command := guardHookCommand(t, repo)
	for _, c := range []struct{ name, agent, cwd, input, refusal, incident string }{
		{"a raw merge", "", main, guardStdin(t, main, "gh pr merge 7"),
			"merge-guard: blocked (gh pr merge).", "merge-blocked: gh pr merge"},
		{"a reset over uncommitted work", "", main, guardStdin(t, main, "git reset --hard"),
			"merge-guard: blocked (git reset --hard would drop work in the main checkout).", "guard-blocked: git reset --hard would drop work in the main checkout"},
		{"an agent's merge of another story", "b1", wt, guardStdin(t, wt, "git merge origin/story/p"),
			"merge-guard: blocked (merge of another story's branch).", "guard-blocked: merge of another story's branch"},
		{"an agent's --asked", "b1", wt, guardStdin(t, wt, "grep -- --asked f"),
			"merge-guard: --asked merges past the user's holds", "merge-blocked: --asked"},
		{"a call cut short that says merge", "", main, `{"tool_input": {"command": "gh pr merge`,
			"merge-guard: the check failed (JSONDecodeError), so a call that says merge is refused", ""},
		{"ls", "", main, guardStdin(t, main, "ls"), "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := len(guardLines(t, main))
			ctx, cancel := context.WithTimeout(context.Background(), guardHookTimeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", "-c", command)
			cmd.Env = append(os.Environ(), runMainEnv+"=1", "SWARMDEV_BIN="+os.Args[0], "CLAUDE_PLUGIN_ROOT="+repo, "SWARM_AGENT="+c.agent)
			cmd.Dir, cmd.Stdin = c.cwd, strings.NewReader(c.input)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
				t.Fatalf("the hook did not run to its end: %v, %v\n%s", err, ctx.Err(), out)
			}
			want := 0
			if c.refusal != "" {
				want = 2
			}
			if code := cmd.ProcessState.ExitCode(); code != want || !strings.HasPrefix(string(out), c.refusal) || want == 0 && len(out) != 0 {
				t.Errorf("exit %d, printed %q; want %d and %q", code, out, want, c.refusal)
			}
			var added []string
			for _, line := range guardLines(t, main)[before:] {
				outcome, _, _ := strings.Cut(strings.Split(line, "\t")[4], " ~~ ")
				added = append(added, outcome)
			}
			if got := strings.Join(added, "\n"); got != c.incident {
				t.Errorf("events.tsv gained the outcomes %q, want %q", got, c.incident)
			}
		})
	}
}
