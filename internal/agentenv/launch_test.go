package agentenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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

// TestLaunchTextReadBack: /bin/bash runs LaunchText's file, in a folder whose name needs quoting, as
// the pane's clean shell runs it, and execs a shell that prints its environment. Each value comes back
// unchanged: an AGENT_ENV name, every AGENT_PREFIXES name (each value of launchTestValues under its
// own), a story's name; SwarmProject as Project; SHELL as Shell's first word; ZDOTDIR; SwarmGhCaller as
// the ZDOTDIR's last element. Nothing else of Env comes through: a name no list names, a name the story
// names that Env lacks, a name no shell takes, SwarmGhVia, SwarmRunTimed and HERDR_TAB_ID, which the
// pane left empty. The marker is printed first, and the wrapper deleted itself.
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
		"HERDR_PANE_ID": "w:1"}
	env := []string{"HOME=/home/it's me", "HOME=/second", "FX_TOKEN=fx \"token\"\n", "LC_ALL=C", "SWARM_PROJECT=proj",
		"FAKE_SECRET=lead", "SWARM_GH_VIA=lead", "SWARM_RUN_TIMED=1", "SWARM_BAD-NAME=x", "XDG_X;touch " + dir + "/pwned=1"}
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", file)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HERDR_PANE_ID=w:1", "HERDR_TAB_ID="}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("/bin/bash %s: %v\n%s", file, err, text)
	}
	marker, rest, _ := strings.Cut(string(out), "\n")
	if marker != "swarm: agent environment ready 7.1" {
		t.Errorf("the first line is %q, want the marker", marker)
	}
	got := map[string]string{}
	for _, kv := range strings.Split(strings.TrimSuffix(rest, "\x00"), "\x00") {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for n, v := range want {
		if g, ok := got[n]; !ok || g != v {
			t.Errorf("%s came back as %q (set: %v), want %q", n, g, ok, v)
		}
	}
	for _, n := range []string{"FAKE_SECRET", "NOT_SET", "SWARM_GH_VIA", "SWARM_RUN_TIMED", "HERDR_TAB_ID", "GPG_TTY"} {
		if v, ok := got[n]; ok {
			t.Errorf("%s came through as %q, want it unset", n, v)
		}
	}
	for _, f := range []string{file, filepath.Join(dir, "pwned")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s is there, want it gone or never made", f)
		}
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
