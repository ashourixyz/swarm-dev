package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// configHome is a plugin home whose bin/settings/ holds two setting files, 020-zeta before 030-alpha,
// so the files' order is not the keys' alphabetical order, and a frame that names them.
func configHome(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "bin", "settings")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"010-repos_dir": "default:\ncheck: code\nrow: | `repos_dir` | empty | where the repos are |\n",
		"020-zeta":      "default: 5\ncheck: positive\nrow: | `zeta` | `5` | the first row |\n",
		"030-alpha":     "default:\ncheck: code\nrow: | `alpha` | empty | the second row |\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{
		"SWARMDEV_HOME=" + home, "SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs",
		"SWARMDEV_CFG_repos_dir=/srv/repos", "SWARMDEV_SRC_repos_dir=default",
		"SWARMDEV_CFG_zeta=7", "SWARMDEV_SRC_zeta=/proj/.claude/swarm/config:2",
		"SWARMDEV_CFG_alpha=", "SWARMDEV_SRC_alpha=default",
	}
}

// configRun runs the config entry over the frame in environ with a real store, which reads the setting
// files, and returns what it printed and its exit code.
func configRun(t *testing.T, environ []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	c := &call{stdout: &out, stderr: &errOut, frame: readFrame(environ), store: store.Files{}}
	code = run(entries, append([]string{"config"}, args...), c)
	return out.String(), errOut.String(), code
}

// If config prints the keys in alphabetical order (the frame's) and not the setting files' order, drops
// the project line or a setting's source, or reads a value from anywhere but the frame, this goes red.
func TestConfigPrintsEverySetting(t *testing.T) {
	out, errOut, code := configRun(t, configHome(t))
	want := "project = /proj\nrepos_dir = /srv/repos    (default)\nzeta = 7    (/proj/.claude/swarm/config:2)\nalpha =     (default)\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("config: code %d, stdout %q, stderr %q; want 0, %q and nothing", code, out, errOut, want)
	}
}

// If `config --table` drops its header, takes a row from anywhere but the setting files, or puts the
// rows out of the files' order, this goes red.
func TestConfigTable(t *testing.T) {
	out, _, code := configRun(t, configHome(t), "--table")
	want := "| Key | Default | What it does |\n|---|---|---|\n| `repos_dir` | empty | where the repos are |\n| `zeta` | `5` | the first row |\n| `alpha` | empty | the second row |\n"
	if code != 0 || out != want {
		t.Errorf("config --table: code %d, stdout %q; want 0 and %q", code, out, want)
	}
}

// If `config <key>` prints a source with the value, `config project` prints a setting's line, or a key
// the files do not name prints a value instead of dying, this goes red.
func TestConfigOneKey(t *testing.T) {
	cases := []struct{ key, want string }{{"zeta", "7\n"}, {"alpha", "\n"}, {"project", "/proj\n"}, {"repos_dir", "/srv/repos\n"}}
	for _, tc := range cases {
		out, errOut, code := configRun(t, configHome(t), tc.key)
		if code != 0 || out != tc.want || errOut != "" {
			t.Errorf("config %s: code %d, stdout %q, stderr %q; want 0, %q and nothing", tc.key, code, out, errOut, tc.want)
		}
	}
}

// If an unknown key stops naming itself, or the keys it lists, in the files' order after `project`,
// or exits with anything but 1, or prints on stdout, this goes red. A frame value for a key no
// file names is not a key.
func TestConfigUnknownKey(t *testing.T) {
	environ := append(configHome(t), "SWARMDEV_CFG_stray=x", "SWARMDEV_SRC_stray=default")
	for _, key := range []string{"nokey", "stray"} {
		out, errOut, code := configRun(t, environ, key)
		want := "swarm: unknown key '" + key + "' (known: project repos_dir zeta alpha)\n"
		if code != 1 || out != "" || errOut != want {
			t.Errorf("config %s: code %d, stdout %q, stderr %q; want 1, nothing and %q", key, code, out, errOut, want)
		}
	}
}

// If a setting file the binary cannot read (here, one named for no key) stops config from saying so,
// the run exits 0 with a blank table, and this goes red.
func TestConfigBadSettingFile(t *testing.T) {
	environ := configHome(t)
	home := strings.TrimPrefix(environ[0], "SWARMDEV_HOME=")
	if err := os.WriteFile(filepath.Join(home, "bin", "settings", "040-bad"), []byte("check: positive\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := configRun(t, environ)
	if code != 1 || out != "" || !strings.Contains(errOut, "040-bad") {
		t.Errorf("config with a bad setting file: code %d, stdout %q, stderr %q; want 1, nothing and a line naming 040-bad", code, out, errOut)
	}
}
