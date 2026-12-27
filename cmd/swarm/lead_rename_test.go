package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// leadRenameTestStub is a herdr with workspace w1, mine, that logs each rename to $LR_LOG, and hangs on
// the tab's when LR_HANG is set, waiting on a child whose pid it writes to that file.
const leadRenameTestStub = `#!/bin/sh
case "$1 $2" in
  "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w1","label":"mine"}]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab rename") [ -z "$LR_HANG" ] || { sleep 60 & echo $! > "$LR_HANG"; }
    echo "$*" >> "$LR_LOG"; wait ;;
  *) echo "$*" >> "$LR_LOG" ;;
esac
`

// leadRenameTestRun runs _lead-rename for project <root>/app, in <root>/<cwd>, with env added, and gives
// its exit code (a caught signal's when one ended it), its stderr, the renames herdr got and the record.
func leadRenameTestRun(t *testing.T, root, cwd string, env map[string]string, args ...string) (code int, said, renames, record string) {
	t.Helper()
	exited := 0
	log := filepath.Join(t.TempDir(), "log")
	for k, v := range map[string]string{"PATH": root + "/bin:" + os.Getenv("PATH"), "PWD": root + "/" + cwd, "LR_LOG": log, "LR_HANG": "",
		"HERDR_WORKSPACE_ID": "w1", "HERDR_TAB_ID": "w1:t1", "SWARM_AGENT": "", "SWARM_GH_CALLER": "", "SWARM_PROJECT": "",
		leadRenameWaitEnv: "", "GIT_CEILING_DIRECTORIES": root} {
		t.Setenv(k, v)
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	p := root + "/app"
	var errOut bytes.Buffer
	c := &call{args: args, stdout: &bytes.Buffer{}, stderr: &errOut, store: store.Files{},
		frame: frame{home: root + "/plugin", project: p, board: p + "/docs", env: map[string]string{frameEnvLeadDir: p + "/.swarm/lead"}}}
	code = leadRename(c, git.Repo{}, func(n int) { exited = n })
	got, _ := os.ReadFile(log)
	rec, _ := os.ReadFile(p + "/.swarm/lead/workspace")
	if exited != 0 {
		code = exited
	}
	return code, errOut.String(), string(got), string(rec)
}

// leadRenameTestRoot makes projects app and other, a folder in no project, a plugin with the lead's hook
// and one without, and the stub herdr.
func leadRenameTestRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"app/.claude/swarm/config": "", "other/.claude/swarm/config": "", "kanban/x": "",
		"plugin" + leadRenameHook: "", "bin/herdr": leadRenameTestStub} {
		if err := os.MkdirAll(filepath.Dir(root+"/"+path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+"/"+path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// If _lead-rename took an agent, another project's command or a plugin with no hook for the lead's, an
// agent's pane would be labelled swarm-lead; if it dropped the folder outside any project, the lead of a
// board kept there would never be.
func TestLeadRenameOwn(t *testing.T) {
	const labelled = "workspace rename w1 swarm-lead · app\ntab rename w1:t1 swarm-lead · app\n"
	for _, c := range []struct {
		name, cwd, project string // project is SWARM_PROJECT, under the root
		env                map[string]string
		noHook             bool
		want               string
	}{
		{name: "the lead", cwd: "app", want: labelled},
		{name: "the lead, in a folder in no project", cwd: "kanban", project: "app", want: labelled},
		{name: "a folder in no project, with none set", cwd: "kanban"},
		{name: "a command for this project from another's folder", cwd: "other", project: "app"},
		{name: "a Claude agent", cwd: "app", env: map[string]string{"SWARM_AGENT": "s1"}},
		{name: "any agent", cwd: "app", env: map[string]string{"SWARM_GH_CALLER": "s1"}},
		{name: "a plugin with no lead hook", cwd: "app", noHook: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := leadRenameTestRoot(t)
			env := map[string]string{}
			for k, v := range c.env {
				env[k] = v
			}
			if c.project != "" {
				env["SWARM_PROJECT"] = root + "/" + c.project
			}
			if c.noHook {
				if err := os.Remove(root + "/plugin" + leadRenameHook); err != nil {
					t.Fatal(err)
				}
			}
			record := ""
			if c.want != "" {
				record = "w1\tswarm-lead · app\n"
			}
			code, said, renames, rec := leadRenameTestRun(t, root, c.cwd, env)
			if code != 0 || said != "" || renames != c.want || rec != record {
				t.Errorf("exit %d, stderr %q, renames %q, record %q; want 0, nothing, %q, %q", code, said, renames, rec, c.want, record)
			}
		})
	}
}

// If the tab's rename kept its fixed 5 s bound, or a cut one were recorded, SWARM_LEAD_HERDR_WAIT would
// not hold for it, or a hung herdr would leave the tab unlabelled for good. If the cut killed herdr
// alone, what herdr started would run on past it.
func TestLeadRenameTabCutAtTheSetting(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child")
	start := time.Now()
	code, said, renames, rec := leadRenameTestRun(t, leadRenameTestRoot(t), "app", map[string]string{leadRenameWaitEnv: "1", "LR_HANG": child})
	if took := time.Since(start); took >= 5*time.Second {
		t.Errorf("a hung tab rename took %s; want it cut at 1 s", took)
	}
	if code != 0 || said != "" || rec != "" || !strings.Contains(renames, "tab rename") {
		t.Errorf("exit %d, stderr %q, renames %q, record %q; want 0, nothing said, the tab's rename, no record", code, said, renames, rec)
	}
	leadRenameTestGone(t, child)
}

// If a TERM left the hung herdr running, or its cut were recorded as a refusal, a Ctrl-C would leave a
// rename behind it, or the workspace unlabelled for good; if the exit were 0, bash would run on.
func TestLeadRenameSignal(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child")
	go func() {
		// The stub writes the file once its rename hangs, so the signal lands with the catch in place.
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if data, err := os.ReadFile(child); err == nil && len(data) > 0 {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
		}
	}()
	code, said, _, rec := leadRenameTestRun(t, leadRenameTestRoot(t), "app", map[string]string{leadRenameWaitEnv: "60", "LR_HANG": child})
	if code != 143 || said != "" || rec != "" {
		t.Errorf("exit %d, stderr %q, record %q; want 143, nothing said, no record", code, said, rec)
	}
	leadRenameTestGone(t, child)
}

// leadRenameTestGone fails when the process whose pid file holds is still running after 10 s.
func leadRenameTestGone(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("herdr's child %d still runs", pid)
		}
	}
}

// If a setting that is no number were taken as some bound, or failed the run, a typo would label under a
// bound nobody set, or say nothing about it.
func TestLeadRenameRefusals(t *testing.T) {
	root := leadRenameTestRoot(t)
	code, said, renames, _ := leadRenameTestRun(t, root, "app", map[string]string{leadRenameWaitEnv: "soon"})
	if want := "swarm: SWARM_LEAD_HERDR_WAIT is \"soon\", not a number of seconds, so the lead's workspace is not labelled\n"; code != 0 || said != want || renames != "" {
		t.Errorf("a bad setting: exit %d, %q, renames %q; want 0, %q, none", code, said, renames, want)
	}
	if code, said, renames, _ := leadRenameTestRun(t, root, "app", nil, "w1"); code != exitUsage || said == "" || renames != "" {
		t.Errorf("an argument: exit %d, %q, renames %q; want exitUsage, a line, none", code, said, renames)
	}
}
