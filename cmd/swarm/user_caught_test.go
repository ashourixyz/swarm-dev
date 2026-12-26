package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// userCaughtProject makes dir a swarm project's root.
func userCaughtProject(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir+"/.claude/swarm", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/.claude/swarm/config", nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// If _user-caught-reminder prints in a session that is no lead's (an agent's, outside a project, in a
// plugin copy), stops printing the line in the lead's, reads the session folder from the wrong place
// (the pwd before the input's cwd, the cwd before CLAUDE_PROJECT_DIR, a trimmed cwd), exits other than
// 0, says anything on stderr or writes a file: this goes red. It runs with no frame, as the hook runs it.
func TestUserCaught(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_DIR", "")
	if err := os.Unsetenv("GIT_DIR"); err != nil {
		t.Fatal(err)
	}
	config := root + "/claude-config"
	proj, spaced, other, cache := root+"/proj", root+"/spaced ", root+"/other", config+"/plugins/cache/swarm-dev/swarm-dev/1.0.0"
	for _, dir := range []string{proj, spaced, cache} {
		userCaughtProject(t, dir)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	input := func(cwd string) string { return `{"hook_event_name":"UserPromptSubmit","cwd":"` + cwd + `"}` }
	for _, tc := range []struct {
		name, stdin, pwd string
		env              map[string]string
		reminds          bool
	}{
		{"the lead's session, the input's cwd before the pwd", input(proj), other, nil, true},
		{"the input's cwd outside a project, run from one", input(other), proj, nil, false},
		{"an input that is no JSON falls back to the pwd", "not json", proj, nil, true},
		{"an input with no cwd falls back to the pwd", `{"prompt":"go on"}`, proj, nil, true},
		{"the input's cwd is used untrimmed", input(spaced), other, nil, true},
		{"CLAUDE_PROJECT_DIR before the input's cwd", input(other), other, map[string]string{userCaughtProjectDirEnv: proj}, true},
		{"the project setting as given", input(other), other, map[string]string{agentenv.SwarmProject: proj}, true},
		{"a Claude agent's session", input(proj), proj, map[string]string{agentenv.SwarmAgent: "builder-a"}, false},
		{"an agent's gh caller", input(proj), proj, map[string]string{agentenv.SwarmGhCaller: "builder-a"}, false},
		{"a session in a plugin copy", input(cache), cache, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, name := range []string{agentenv.SwarmAgent, agentenv.SwarmGhCaller, agentenv.SwarmProject, userCaughtProjectDirEnv} {
				t.Setenv(name, tc.env[name])
			}
			t.Setenv(userCaughtConfigDirEnv, config)
			want := ""
			if tc.reminds {
				want = userCaughtReminder + "\n"
			}
			got := runFixture(t, nil, tc.stdin, "_user-caught-reminder", tc.pwd)
			if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
				t.Errorf("code %d, stdout %q, stderr %q, writes %q; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, want)
			}
		})
	}
	for _, args := range [][]string{nil, {proj, proj}} {
		got := runFixture(t, nil, input(proj), append([]string{"_user-caught-reminder"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, userCaughtUsage) || got.stdout != "" {
			t.Errorf("_user-caught-reminder %q: code %d, stdout %q, stderr %q; want %d and the usage line", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}
