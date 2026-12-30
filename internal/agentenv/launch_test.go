package agentenv

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// launchTestValues are values bash's printf %q and Quote write differently, or that a quote too few
// would change: a quote of both kinds, a newline, a $, a backslash, control characters, non-ASCII
// letters, a ~ where bash expands one, a leading #, glob and brace characters, and the empty value.
var launchTestValues = []string{
	`it's "quoted"`, "two\nlines\n", "$HOME ${PATH} $(id) `id`", `back\slash\n\`, "bell\a esc\x1b tab\t cr\r del\x7f",
	"café ü 日本", "~root", "a:~b=~c", "#hash", "*?[a] {b,c} !x ^y &z ;|<>()", "", "plain/path_1.2-3:4",
	"\xff\xfe not UTF-8",
}

// launchTestAgentEnv is every name AGENT_ENV may hold, written here and not read from lists.txt, so a name
// added there is one no agent should get until it is added here too.
const launchTestAgentEnv = `PATH HOME TERM USER LOGNAME TMPDIR LANG CLAUDE_CONFIG_DIR CLAUDE_PROJECTS_DIR CODEX_HOME GH_CONFIG_DIR
	GIT_CONFIG_GLOBAL GNUPGHOME DBUS_SESSION_BUS_ADDRESS SSH_AUTH_SOCK GIT_SSH_COMMAND HTTPS_PROXY HTTP_PROXY NO_PROXY
	https_proxy http_proxy no_proxy SSL_CERT_FILE NODE_EXTRA_CA_CERTS CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX
	CLAUDE_CODE_USE_FOUNDRY ANTHROPIC_MODEL ANTHROPIC_SMALL_FAST_MODEL AWS_REGION AWS_PROFILE CLOUD_ML_REGION
	ANTHROPIC_VERTEX_PROJECT_ID`

// launchTestDecoys are names of the lead's session that no agent may get.
const launchTestDecoys = `FAKE_SECRET SWARM_GH_VIA SWARM_RUN_TIMED SWARMDEV_BIN SWARMDEV_REPORT_BUDGET SWARMDEV_PROJECT
	SWARMDEV_DISPATCHED CODEX_SANDBOX CODEX_THREAD_ID CLAUDECODE GPG_TTY AWS_SECRET_ACCESS_KEY AWS_BEARER_TOKEN_BEDROCK
	ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_FOUNDRY_API_KEY`

// TestLaunchTextReadBack: /bin/bash runs LaunchText's file, in a folder whose name needs quoting, as
// the pane's clean shell runs it, and execs a shell that prints its environment. Each value comes back
// unchanged: an AGENT_ENV name, every AGENT_PREFIXES name (each value of launchTestValues under its
// own), a story's name; SwarmProject as Project; SHELL as Shell's first word; ZDOTDIR; SwarmGhCaller as
// the ZDOTDIR's last element. The names that come back are those exactly, less the ones bash sets
// itself: none of launchTestDecoys, no name lists.txt adds to launchTestAgentEnv, no name the story names
// that Env lacks, no name no shell takes, and no HERDR_TAB_ID, which the pane left empty. The marker is
// printed first, and the wrapper deleted itself.
func TestLaunchTextReadBack(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), `it's a "dir" $x`)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	printer := filepath.Join(dir, "print.sh")
	if err := os.WriteFile(printer, []byte(`for n in $(compgen -e); do printf '%s=%s\0' "$n" "${!n}"; done`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"HOME": "/home/it's me", "FX_TOKEN": "fx \"token\"\n", "LC_ALL": "C",
		"SWARM_PROJECT": dir + "/proj", "SHELL": "/bin/bash", "ZDOTDIR": dir + "/zdotdir/agent-1", "SWARM_GH_CALLER": "agent-1",
		"HERDR_PANE_ID": "w:1", "PATH": "/usr/bin:/bin"}
	env := []string{"HOME=/home/it's me", "HOME=/second", "FX_TOKEN=fx \"token\"\n", "LC_ALL=C", "SWARM_PROJECT=proj",
		"PATH=/usr/bin:/bin", "SHELL=/lead/shell", "SWARM_BAD-NAME=x", "XDG_X;touch " + dir + "/pwned=1"}
	for _, n := range strings.Fields(launchTestAgentEnv) {
		if _, set := want[n]; !set {
			want[n] = "listed"
		}
	}
	for _, n := range slices.Concat(l.AgentEnv, strings.Fields(launchTestDecoys)) {
		env = append(env, n+"=listed") // the first entry for a name wins
	}
	for i, v := range launchTestValues {
		n := "XDG_T" + string(rune('A'+i))
		want[n] = v
		env = append(env, n+"="+v)
	}
	file := filepath.Join(dir, "launch", "agent-1.1")
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	text := l.LaunchText(Launch{File: file, Env: env, Names: "FX_TOKEN NOT_SET", Project: dir + "/proj",
		Shell: "/bin/bash " + Quote(printer), Zdotdir: dir + "/zdotdir/agent-1", Marker: "swarm: agent environment ready 7.1"})
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	out := launchTestRun(t, file, "PATH=/usr/bin:/bin", "HERDR_PANE_ID=w:1", "HERDR_TAB_ID=")
	marker, rest, _ := strings.Cut(out, "\n")
	if marker != "swarm: agent environment ready 7.1" {
		t.Errorf("the first line is %q, want the marker", marker)
	}
	got := map[string]string{}
	for _, kv := range strings.Split(strings.TrimSuffix(rest, "\x00"), "\x00") {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, n := range []string{"PWD", "OLDPWD", "SHLVL", "_"} { // bash's own
		delete(got, n)
	}
	for n, v := range want {
		if g, ok := got[n]; !ok || g != v {
			t.Errorf("%s came back as %q (set: %v), want %q", n, g, ok, v)
		}
		delete(got, n)
	}
	for _, n := range slices.Sorted(maps.Keys(got)) {
		t.Errorf("%s came through as %q, want it unset", n, got[n])
	}
	for _, f := range []string{file, filepath.Join(dir, "pwned")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s is there, want it gone or never made", f)
		}
	}
}

// launchTestRun runs the wrapper at file as the pane's clean shell does, with env as its whole environment,
// and gives what it printed.
func launchTestRun(t *testing.T, file string, env ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", file)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		text, _ := os.ReadFile(file)
		t.Fatalf("/bin/bash %s: %v\n%s", file, err, text)
	}
	return string(out)
}

// If the wrapper stopped setting ZDOTDIR or SHELL, or its .zshenv and .zprofile stopped putting PATH back
// after macOS's /etc/zprofile, a login shell an agent starts would export what HOME's startup files do, or
// find programs in another order, and this goes red. The agent's own `"$SHELL" -lic` is what is held: bash reads
// HOME's .bash_profile whatever ZDOTDIR says, so only the SHELL the wrapper sets keeps the lead's bash out.
func TestLaunchTextLoginShells(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := dir + "/last:/usr/bin:/bin:" + dir + "/first"
	home, zdotdir, file := filepath.Join(dir, "home"), filepath.Join(dir, "agent-1"), filepath.Join(dir, "launch")
	files := map[string]string{zdotdir + "/.zshenv": l.ZdotEnv, zdotdir + "/.zprofile": l.ZdotProfile}
	for _, name := range []string{".zshenv", ".zprofile", ".zshrc", ".bashrc", ".bash_profile"} {
		files[filepath.Join(home, name)] = "export HOME_LEAK=" + name
	}
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, script, want string }{
		{"zsh -lc", `zsh -lc 'echo "leak ${HOME_LEAK:-none}, PATH $PATH"'`, "leak none, PATH " + path},
		{"$SHELL -lic", `"$SHELL" -lic 'echo "leak ${HOME_LEAK:-none}"'`, "leak none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := exec.LookPath("zsh"); err != nil && c.name == "zsh -lc" {
				t.Skip("no zsh here")
			}
			script := filepath.Join(dir, "agent.sh")
			if err := os.WriteFile(script, []byte(c.script+" 2>/dev/null\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			text := l.LaunchText(Launch{File: file, Env: []string{"HOME=" + home, "PATH=" + path, "SHELL=/bin/bash"},
				Shell: "/bin/sh " + Quote(script), Zdotdir: zdotdir, Marker: "ready"})
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, want := launchTestRun(t, file, "PATH=/usr/bin:/bin"), "ready\n"+c.want+"\n"; got != want {
				t.Errorf("printed %q, want %q", got, want)
			}
		})
	}
}

// TestLaunchLine: the typed line holds no value, each pane variable as the pane's shell expands it, and
// the wrapper's path quoted.
func TestLaunchLine(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := `exec /usr/bin/env -i HERDR_ENV=1 HERDR_PANE_ID="$HERDR_PANE_ID" HERDR_TAB_ID="$HERDR_TAB_ID" ` +
		`HERDR_WORKSPACE_ID="$HERDR_WORKSPACE_ID" HERDR_SOCKET_PATH="$HERDR_SOCKET_PATH" HERDR_BIN_PATH="$HERDR_BIN_PATH" ` +
		`/bin/bash /p/it\'s\ a/s-1.1`
	if got := l.LaunchLine("/p/it's a/s-1.1"); got != want {
		t.Errorf("LaunchLine:\n%s\nwant\n%s", got, want)
	}
}
