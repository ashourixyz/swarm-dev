package main

import (
	"bytes"
	"net"
	"os"
	"os/signal"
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
// the tab's when LR_HANG is set, waiting on a child whose pid it writes to that file. With LR_TERM set, the
// tab's dies of a TERM.
const leadRenameTestStub = `#!/bin/sh
case "$1 $2" in
  "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w1","label":"mine"}]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab rename") [ -z "$LR_TERM" ] || kill -TERM $$
    [ -z "$LR_HANG" ] || { sleep 60 & echo $! > "$LR_HANG"; }
    echo "$*" >> "$LR_LOG"; wait ;;
  *) echo "$*" >> "$LR_LOG" ;;
esac
`

// leadRenameTestLabelled is what the stub herdr logs for a first command in project app.
const leadRenameTestLabelled = "workspace rename w1 swarm-lead · app\ntab rename w1:t1 swarm-lead · app\n"

// leadRenameTestEnv is the environment of the lead's pane, in <root>/<cwd>, in herdr workspace w1, whose
// herdr is the stub logging to log. The names that would make the run an agent's are empty.
func leadRenameTestEnv(t *testing.T, root, cwd, log string) map[string]string {
	t.Helper()
	return map[string]string{"PATH": root + "/bin:" + os.Getenv("PATH"), "PWD": root + "/" + cwd, "LR_LOG": log, "LR_HANG": "",
		"HERDR_ENV": "1", "HERDR_SOCKET_PATH": leadRenameTestSocket(t),
		"HERDR_WORKSPACE_ID": "w1", "HERDR_TAB_ID": "w1:t1", "SWARM_AGENT": "", "SWARM_GH_CALLER": "", "SWARM_PROJECT": "",
		leadRenameWaitEnv: "", "GIT_CEILING_DIRECTORIES": root}
}

// leadRenameTestSocket binds a socket nothing reads, in a short folder, as a socket's path may have 104
// bytes at most.
func leadRenameTestSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lr")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", dir+"/sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = os.RemoveAll(dir) })
	return dir + "/sock"
}

// leadRenameTestRun runs leadRename before the command args names, for project <root>/app, in <root>/<cwd>,
// with env added, and gives the code a caught signal ended the run with (0 for none), its stderr, the
// renames herdr got and the record.
func leadRenameTestRun(t *testing.T, root, cwd string, env map[string]string, args ...string) (exited int, said, renames, record string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	for _, vars := range []map[string]string{leadRenameTestEnv(t, root, cwd, log), env} {
		for k, v := range vars {
			t.Setenv(k, v)
		}
	}
	p := root + "/app"
	var errOut bytes.Buffer
	c := &call{stdout: &bytes.Buffer{}, stderr: &errOut, store: store.Files{},
		frame: frame{home: root + "/plugin", project: p, board: p + "/docs", env: map[string]string{frameEnvLeadDir: p + "/.swarm/lead"}}}
	leadRename(c, args, git.Repo{}, func(n int) { exited = n })
	got, _ := os.ReadFile(log)
	rec, _ := os.ReadFile(p + "/.swarm/lead/workspace")
	return exited, errOut.String(), string(got), string(rec)
}

// leadRenameTestRoot makes projects app and other, a folder in no project, a plugin with its hooks and
// the stub herdr.
func leadRenameTestRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"app/.claude/swarm/config": "", "other/.claude/swarm/config": "", "kanban/x": "",
		"plugin/hooks/hooks.json": "", "bin/herdr": leadRenameTestStub} {
		if err := os.MkdirAll(filepath.Dir(root+"/"+path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+"/"+path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// If the label took an agent, another project's command or a plugin with no hooks for the lead's, an
// agent's pane would be labelled swarm-lead; if it dropped the folder outside any project, the lead of a
// board kept there would never be.
func TestLeadRenameOwn(t *testing.T) {
	for _, c := range []struct {
		name, cwd, project string // project is SWARM_PROJECT, under the root
		env                map[string]string
		noHook             bool
		want               string
	}{
		{name: "the lead", cwd: "app", want: leadRenameTestLabelled},
		{name: "the lead, in a folder in no project", cwd: "kanban", project: "app", want: leadRenameTestLabelled},
		{name: "a folder in no project, with none set", cwd: "kanban"},
		{name: "a command for this project from another's folder", cwd: "other", project: "app"},
		{name: "a Claude agent", cwd: "app", env: map[string]string{"SWARM_AGENT": "s1"}},
		{name: "any agent", cwd: "app", env: map[string]string{"SWARM_GH_CALLER": "s1"}},
		{name: "a plugin with bin/ alone", cwd: "app", noHook: true},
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
				if err := os.RemoveAll(root + "/plugin/hooks"); err != nil {
					t.Fatal(err)
				}
			}
			record := ""
			if c.want != "" {
				record = "w1\tswarm-lead · app\n"
			}
			code, said, renames, rec := leadRenameTestRun(t, root, c.cwd, env, "config")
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
	code, said, renames, rec := leadRenameTestRun(t, leadRenameTestRoot(t), "app", map[string]string{leadRenameWaitEnv: "7", "LR_HANG": child}, "config")
	// Longer than the fixed bound, so a loaded machine never fails it: load makes a cut later, not sooner.
	// The stub's file dates the hang.
	if hung, err := os.Stat(child); err == nil {
		if took := time.Since(hung.ModTime()); took < 5500*time.Millisecond {
			t.Errorf("a hung tab rename was cut after %s; want 7 s", took)
		}
	}
	if code != 0 || said != "" || rec != "" || !strings.Contains(renames, "tab rename") {
		t.Errorf("exit %d, stderr %q, renames %q, record %q; want 0, nothing said, the tab's rename, no record", code, said, renames, rec)
	}
	leadRenameTestGone(t, child)
}

// If a TERM left the hung herdr running, or its cut were recorded as a refusal, a Ctrl-C would leave a
// rename behind it, or the workspace unlabelled for good; if the run went on, the command would run
// after the stop. swarm.sh starts status with INT ignored and sends it each INT it gets: were that one
// left ignored, a Ctrl-C on the lead's first status would be lost.
func TestLeadRenameSignal(t *testing.T) {
	for _, c := range []struct {
		command string
		sig     syscall.Signal
		ignored bool // the run starts with INT ignored
		code    int
	}{
		{"config", syscall.SIGTERM, false, 143},
		{"config", syscall.SIGINT, false, 130},
		{"status", syscall.SIGINT, true, 130},
	} {
		t.Run(c.command+" "+c.sig.String(), func(t *testing.T) {
			if c.ignored {
				signal.Ignore(syscall.SIGINT)
				t.Cleanup(func() { signal.Reset(syscall.SIGINT, syscall.SIGQUIT) })
			}
			child := filepath.Join(t.TempDir(), "child")
			go func() {
				// The stub writes the file once its rename hangs, so the signal lands with the catch in place.
				for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					if data, err := os.ReadFile(child); err == nil && len(data) > 0 {
						_ = syscall.Kill(os.Getpid(), c.sig)
						return
					}
				}
			}()
			code, said, _, rec := leadRenameTestRun(t, leadRenameTestRoot(t), "app", map[string]string{leadRenameWaitEnv: "20", "LR_HANG": child}, c.command)
			if code != c.code || said != "" || rec != "" {
				t.Errorf("exit %d, stderr %q, record %q; want %d, nothing said, no record", code, said, rec, c.code)
			}
			leadRenameTestGone(t, child)
		})
	}
}

// If the label took a herdr that frameStop's TERM ended for one that refused, a stopped command would say the
// tab was refused and record it, and no later command would label it: this goes red. The test holds the lock
// frameStopEnd holds between its TERMs and the run's end, so that gap lasts.
func TestLeadRenameKeepsQuietOnceTheRunEnds(t *testing.T) {
	root := leadRenameTestRoot(t)
	said := make(chan string, 1)
	frameStopHolds.Lock()
	go func() {
		_, out, _, _ := leadRenameTestRun(t, root, "app", map[string]string{"LR_TERM": "1"}, "config")
		said <- out
	}()
	select {
	case out := <-said:
		t.Errorf("the label went on once the run was ending, and said %q", out)
		said <- out
	case <-time.After(2 * settle):
	}
	if rec, err := os.ReadFile(root + "/app/.swarm/lead/workspace"); err == nil {
		t.Errorf("the label was recorded as %q; want no record", rec)
	}
	frameStopHolds.Unlock()
	if out := <-said; !strings.Contains(out, "would not label its tab") {
		t.Errorf("with no stop, the label said %q; want the tab's refusal, or this test checks nothing", out)
	}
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

// If a setting that is no number were taken as some bound, a typo would label under a bound nobody set, or
// say nothing about it.
func TestLeadRenameBadWait(t *testing.T) {
	_, said, renames, _ := leadRenameTestRun(t, leadRenameTestRoot(t), "app", map[string]string{leadRenameWaitEnv: "soon"}, "config")
	if want := "swarm: SWARM_LEAD_HERDR_WAIT is \"soon\", not a number of seconds, so the lead's workspace is not labelled\n"; said != want || renames != "" {
		t.Errorf("a bad setting: %q, renames %q; want %q, none", said, renames, want)
	}
}

// If a guard went, the label would send herdr renames from a test hook (whose stderr its caller drops) or
// from outside herdr, or again on every command; if the empty and unknown names were refused, the lead's
// first mistyped command would label nothing, as bash's dispatch did not do.
func TestLeadRenameGuards(t *testing.T) {
	for _, c := range []struct {
		name   string
		args   []string
		env    map[string]string
		record string
		want   string
	}{
		{name: "a command", args: []string{"config", "board_dir"}, want: leadRenameTestLabelled},
		{name: "no command", want: leadRenameTestLabelled},
		{name: "an unknown command", args: []string{"cnofig"}, want: leadRenameTestLabelled},
		{name: "another workspace in the record", args: []string{"config"}, record: "w11\tkept\n", want: leadRenameTestLabelled},
		{name: "a _ entry", args: []string{"_name", "s1"}},
		{name: "outside herdr", args: []string{"config"}, env: map[string]string{"HERDR_ENV": ""}},
		{name: "no workspace", args: []string{"config"}, env: map[string]string{"HERDR_WORKSPACE_ID": ""}},
		{name: "no socket set", args: []string{"config"}, env: map[string]string{"HERDR_SOCKET_PATH": ""}},
		{name: "a file for the socket", args: []string{"config"}, env: map[string]string{"HERDR_SOCKET_PATH": os.Args[0]}},
		{name: "a labelled workspace", args: []string{"config"}, record: "w2\tkept\nw1\tswarm-lead · app\n"},
		{name: "a refused workspace", args: []string{"config"}, record: "w1\trefused\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := leadRenameTestRoot(t)
			if c.record != "" {
				if err := os.MkdirAll(root+"/app/.swarm/lead", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(root+"/app/.swarm/lead/workspace", []byte(c.record), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, said, renames, _ := leadRenameTestRun(t, root, "app", c.env, c.args...); said != "" || renames != c.want {
				t.Errorf("stderr %q, renames %q; want nothing, %q", said, renames, c.want)
			}
		})
	}
}
