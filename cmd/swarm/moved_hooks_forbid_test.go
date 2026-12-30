package main

// The case of tests/live_logs_test.sh that ran the hooks' scripts: neither writes to the project the tests
// run from, SWARM_FORBID_PROJECT. guard_test.go holds the guard's rule in this process; this shows both
// scripts reach it.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// movedHooksForbidRun runs a hook's script from dir with stdin, over this test's binary, and gives its
// exit code and output.
func movedHooksForbidRun(t *testing.T, dir, script, stdin string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), guardHookTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(tellRepo(t), "hooks", script))
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || ctx.Err() != nil {
		t.Fatalf("%s did not run to its end: %v, %v\n%s", script, err, ctx.Err(), out)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// From a worktree of the project, the guard refuses a raw merge and lead-stop lets the turn end, and
// neither writes a line to the project while SWARM_FORBID_PROJECT names it. With it empty, each writes its
// line, so the first run's none is the refusal and not a hook that did nothing.
func TestMovedHooksForbid(t *testing.T) {
	base := guardBase(t)
	main, wt := guardCheckouts(t, base)
	guardWrite(t, filepath.Join(main, ".claude", "swarm", "config"), "") // lead-stop reads only a session in a board's project
	bin := filepath.Join(base, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gh", "herdr", "claude"} { // lead-stop's step reads them; none answers
		writeExecutable(t, filepath.Join(bin, name), "#!/bin/sh\nexit 1\n")
	}
	for name, value := range map[string]string{
		runMainEnv: "1", "SWARMDEV_BIN": os.Args[0], "PATH": bin + ":" + os.Getenv("PATH"), "HOME": base, "CLAUDE_CONFIG_DIR": base,
		"CLAUDE_PROJECT_DIR": "", "SWARM_GH_CALLER": "", "HERDR_ENV": "", "SWARM_SLEEP_SCALE": "0.05", // a short deadline for lead-stop's step
	} {
		t.Setenv(name, value)
	}
	for _, c := range []struct {
		name, forbid string
		want         []string // the commands of the lines the two hooks add
	}{
		{"forbidden", main, nil},
		{"not forbidden", "", []string{"incident", "lead-stop"}},
	} {
		t.Setenv("SWARM_FORBID_PROJECT", c.forbid)
		if code, out := movedHooksForbidRun(t, wt, "merge-guard.sh", guardStdin(t, wt, "gh pr merge 7")); code != 2 {
			t.Errorf("%s: merge-guard.sh exits %d, printing %q; want 2", c.name, code, out)
		}
		if code, out := movedHooksForbidRun(t, wt, "lead-stop.sh", `{"hook_event_name": "Stop", "cwd": "`+main+`"}`); code != 0 {
			t.Errorf("%s: lead-stop.sh exits %d, printing %q; want 0", c.name, code, out)
		}
		var got []string
		for _, line := range guardLines(t, main) {
			got = append(got, strings.Split(line, "\t")[1])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: events.tsv holds the lines %q; want %q", c.name, got, c.want)
		}
		if lines := guardLines(t, wt); lines != nil {
			t.Errorf("%s: the worktree's events.tsv holds %q; want none", c.name, lines)
		}
	}
}
