package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noteWakeHerdr is a herdr that answers agent list from the file list beside it, hanging on every call
// past the first while the file hang is there, and logs each agent prompt's target to prompts.
const noteWakeHerdr = `#!/usr/bin/env bash
d="$(dirname "$0")"
case "$1 $2" in
  "agent list")
    echo x >> "$d/lists"
    if [[ -f "$d/hang" && "$(wc -l < "$d/lists")" -gt 1 ]]; then sleep 30; fi
    cat "$d/list" ;;
  "agent prompt") echo "$3" >> "$d/prompts" ;;
  *) exit 1 ;;
esac
`

// noteWakeClaude is claude, whose list has no session, and which logs each call to claude-calls: the
// conductor has none on record, so its state is herdr's idle.
const noteWakeClaude = `#!/bin/sh
echo "$*" >> "$(dirname "$0")/claude-calls"
echo '[]'
`

// noteWakeSwarm is a bin/swarm.sh whose arms know the conductor's epic, one.
const noteWakeSwarm = `#!/usr/bin/env bash
case "$1" in
  _conduct-epic) echo one ;;
  *) exit 9 ;;
esac
`

// noteWakeList is herdr's agent list with name held in pane.
func noteWakeList(pane string) string {
	return `{"result":{"agents":[{"name":"conduct-one","pane_id":"` + pane + `","agent_status":"idle"}]}}` + "\n"
}

// noteWakeFixture is one check's project, herdr and swarm.sh.
type noteWakeFixture struct {
	project, base, bin, home string
}

// noteWakeMust stops the test on a setup step's error.
func noteWakeMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func noteWakeSetup(t *testing.T) noteWakeFixture {
	t.Helper()
	f := noteWakeFixture{project: t.TempDir(), bin: t.TempDir()}
	f.base = filepath.Join(f.project, ".swarm", "inbox", "conduct-one")
	f.home = bridgeStub(t, noteWakeSwarm)
	noteWakeMust(t, os.MkdirAll(filepath.Dir(f.base), 0o755))
	noteWakeMust(t, os.MkdirAll(filepath.Join(f.project, ".swarm", "state"), 0o755))
	noteWakeMust(t, os.WriteFile(filepath.Join(f.project, ".swarm", "state", "panes"), []byte("w1:p1 conduct-one\nw1:p2 conduct-one\n"), 0o644))
	noteWakeMust(t, os.WriteFile(f.base+".md", []byte("a note\n"), 0o644))
	noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "herdr"), []byte(noteWakeHerdr), 0o755))
	noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "claude"), []byte(noteWakeClaude), 0o755))
	f.setList(t, "w1:p1")
	t.Setenv("PATH", f.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(noteWakeSecsEnv, "1")
	return f
}

func (f noteWakeFixture) setList(t *testing.T, pane string) {
	t.Helper()
	noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "list"), []byte(noteWakeList(pane)), 0o644))
}

// run runs _note-wake with args before the name, base and token tok.
func (f noteWakeFixture) run(t *testing.T, tok string, args ...string) result {
	t.Helper()
	env := handoff("", "")
	for i, kv := range env {
		switch {
		case strings.HasPrefix(kv, "SWARMDEV_HOME="):
			env[i] = "SWARMDEV_HOME=" + f.home
		case strings.HasPrefix(kv, "SWARMDEV_PROJECT="):
			env[i] = "SWARMDEV_PROJECT=" + f.project
		case strings.HasPrefix(kv, "SWARMDEV_STATE_DIR="):
			env[i] = "SWARMDEV_STATE_DIR=" + filepath.Join(f.project, ".swarm", "state")
		case strings.HasPrefix(kv, "SWARMDEV_AGENTS_LOG="):
			env[i] = "SWARMDEV_AGENTS_LOG=" + filepath.Join(f.project, ".swarm", "agents.tsv")
		case strings.HasPrefix(kv, "SWARMDEV_CLAUDE_PROJECTS="):
			env[i] = "SWARMDEV_CLAUDE_PROJECTS=" + filepath.Join(f.project, "claude")
		}
	}
	return runFixture(t, env, "", append(append([]string{"_note-wake"}, args...), "conduct-one", f.base, tok)...)
}

func (f noteWakeFixture) prompts() string {
	got, _ := os.ReadFile(filepath.Join(f.bin, "prompts"))
	return string(got)
}

// If the check finds the pane before its sleep, it wakes the pane that held the name then, not the one
// that holds it at the end; if the state read stops reading claude's list, this goes red.
func TestNoteWakeGoesToThePaneAtTheEnd(t *testing.T) {
	for _, tc := range []struct {
		args []string
	}{
		{nil},
		{[]string{"--herdr-wait", "5"}},
	} {
		f := noteWakeSetup(t)
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = os.WriteFile(filepath.Join(f.bin, "list"), []byte(noteWakeList("w1:p2")), 0o644) // no t.Fatal off the test's goroutine
		}()
		r := f.run(t, "1.2", tc.args...)
		if r.code != 0 || f.prompts() != "w1:p2\n" {
			t.Errorf("with %q: code %d (stderr %q), prompts %q; want 0 and one to w1:p2", tc.args, r.code, r.stderr, f.prompts())
		}
		if got, _ := os.ReadFile(filepath.Join(f.bin, "claude-calls")); string(got) != "agents --json\n" {
			t.Errorf("with %q, claude was called %q; want one agents --json", tc.args, got)
		}
		if _, err := os.Stat(f.base + ".woke"); err != nil {
			t.Errorf("with %q, no .woke stamp: %v", tc.args, err)
		}
	}
}

// If the check wakes a conductor whose inbox is already read (moved away), this goes red.
func TestNoteWakeNoneOnceTheInboxIsRead(t *testing.T) {
	f := noteWakeSetup(t)
	noteWakeMust(t, os.Remove(f.base+".md"))
	if r := f.run(t, "1.2"); r.code != 0 || f.prompts() != "" {
		t.Errorf("a read inbox: code %d, prompts %q; want 0 and none", r.code, f.prompts())
	}
}

// If a conductor whose session Claude Code lists busy is not woken when its turn ended on its own swarm.sh
// waits, or is woken while its log shows a turn under way or while herdr has it working, this goes red:
// Between answers it, with a --herdr-wait and without.
func TestNoteWakeBetweenTurns(t *testing.T) {
	// A check-in on a background task after the turn's end: only Between reads that as ended.
	checkIn := `{"type":"user","message":{"content":"<task-notification>\n<task-id>bw</task-id>\n</task-notification>"}}` + "\n"
	for _, tc := range []struct {
		name, log, status, want string
	}{
		{"an ended turn", nextAgentsEnded + checkIn, "idle", "w1:p1\n"},
		{"a turn under way", "{}\n", "idle", ""},
		{"herdr working", nextAgentsEnded + checkIn, "working", ""},
	} {
		for _, args := range [][]string{nil, {"--herdr-wait", "5"}} {
			f := noteWakeSetup(t)
			noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "list"), []byte(strings.Replace(noteWakeList("w1:p1"), "idle", tc.status, 1)), 0o644))
			noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "claude"), []byte("#!/bin/sh\necho '[{\"sessionId\":\"s1\",\"status\":\"busy\"}]'\n"), 0o755))
			noteWakeMust(t, os.WriteFile(filepath.Join(f.project, ".swarm", "agents.tsv"), []byte("2026-12-01\tconduct\tconduct-one\tclaude\topus\thigh\ts1\n"), 0o644))
			noteWakeMust(t, os.MkdirAll(filepath.Join(f.project, "claude", "p"), 0o755))
			noteWakeMust(t, os.WriteFile(filepath.Join(f.project, "claude", "p", "s1.jsonl"), []byte(tc.log), 0o644))
			if r := f.run(t, "1.2", args...); r.code != 0 || f.prompts() != tc.want {
				t.Errorf("%s with %q: code %d (stderr %q), prompts %q; want 0 and %q", tc.name, args, r.code, r.stderr, f.prompts(), tc.want)
			}
		}
	}
}

// If the check removes a .later that holds another check's token, or keeps its own, this goes red.
func TestNoteWakeRemovesOnlyItsOwnLater(t *testing.T) {
	for _, tc := range []struct {
		holds string
		kept  bool
	}{{"9.9", true}, {"1.2", false}} {
		f := noteWakeSetup(t)
		noteWakeMust(t, os.WriteFile(f.base+".later", []byte(tc.holds+"\n"), 0o644))
		f.run(t, "1.2")
		if _, err := os.Stat(f.base + ".later"); (err == nil) != tc.kept {
			t.Errorf(".later holding %s: kept %v; want %v", tc.holds, err == nil, tc.kept)
		}
	}
}

// If --herdr-wait stops bounding the upgrade state's list read, a herdr that hangs there holds the check
// for 30 s: this goes red.
func TestNoteWakeHerdrWaitCutsAHungList(t *testing.T) {
	f := noteWakeSetup(t)
	noteWakeMust(t, os.WriteFile(filepath.Join(f.bin, "hang"), nil, 0o644))
	start := time.Now()
	r := f.run(t, "1.2", "--herdr-wait", "1")
	took := time.Since(start)
	if r.code != 0 || took > 4*time.Second || f.prompts() != "" {
		t.Errorf("a hung list: code %d after %v, prompts %q; want 0 within the 1 s sleep and the 1 s cut, and none", r.code, took, f.prompts())
	}
	if _, err := os.Stat(filepath.Join(f.bin, "claude-calls")); err == nil {
		t.Error("the state read ran past a cut list")
	}
}

// If the entry takes a bad --herdr-wait or a wrong count of arguments, this goes red.
func TestNoteWakeRefusesBadArguments(t *testing.T) {
	f := noteWakeSetup(t)
	for _, args := range [][]string{{"--herdr-wait", "0"}, {"--herdr-wait", "x"}, {"extra"}} {
		r := f.run(t, "1.2", args...)
		if r.code != exitUsage || !strings.HasPrefix(r.stderr, "swarm: _note-wake") {
			t.Errorf("args %q: code %d, stderr %q; want %d and one _note-wake line", args, r.code, r.stderr, exitUsage)
		}
	}
}
