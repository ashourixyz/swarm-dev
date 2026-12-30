package main

// bin/swarm.sh's version arm, which tests/ held as a bash test. What the binary then prints is
// version_test.go's, and which URL each marketplace reads is internal/plugin's.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// movedVersionURL is the lookup URL the user sets.
const movedVersionURL = "file:///served.json"

// movedVersionCopy is a copy of the plugin's version arm as an install from market leaves it, with no .git:
// bin/'s two files and a plugin.json that names version.
func movedVersionCopy(t *testing.T, root, market, version string) string {
	t.Helper()
	dir := filepath.Join(root, "plugins", "cache", market, "swarm-dev", version)
	tellMust(t, os.MkdirAll(filepath.Join(dir, "bin"), 0o755))
	for _, name := range []string{"swarm.sh", "binary.sh"} {
		text, err := os.ReadFile(filepath.Join(tellRepo(t), "bin", name))
		tellMust(t, err)
		writeExecutable(t, filepath.Join(dir, "bin", name), string(text))
	}
	versionWriteJSON(t, filepath.Join(dir, versionPluginJSON), version)
	return dir
}

// Each kind of copy prints its own plugin.json's version, then hands the binary its root, its marketplace and
// SWARM_LATEST_URL as it is set. If the arm printed another version or gave the binary another argument, a copy
// would be told of another channel's release, or of none: this goes red.
func TestMovedVersionArm(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	bin := filepath.Join(root, "swarm")
	writeExecutable(t, bin, "#!/bin/sh\nprintf '[%s]\\n' \"$@\"\n")
	text, err := os.ReadFile(filepath.Join(tellRepo(t), versionPluginJSON))
	tellMust(t, err)
	version, ok := plugin.Version(text)
	if !ok {
		t.Fatalf("this checkout's plugin.json names no version: %s", text)
	}
	for _, c := range []struct{ name, home, version, market, url string }{
		{"a swarm-dev copy", movedVersionCopy(t, root, "swarm-dev", "1.2.3"), "1.2.3", "swarm-dev", movedVersionURL},
		{"a swarm-dev-pre copy", movedVersionCopy(t, root, "swarm-dev-pre", "4.5.6"), "4.5.6", "swarm-dev-pre", movedVersionURL},
		{"this checkout", tellRepo(t), version, "swarm-dev", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command("bash", filepath.Join(c.home, "bin", "swarm.sh"), "version")
			cmd.Dir = root // no project
			cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
				return strings.HasPrefix(kv, "SWARM") || strings.HasPrefix(kv, "HERDR_")
			}), "SWARMDEV_BIN="+bin)
			if c.url != "" {
				cmd.Env = append(cmd.Env, "SWARM_LATEST_URL="+c.url)
			}
			got, err := cmd.CombinedOutput()
			want := "swarm-dev " + c.version + "\n[version]\n[" + c.home + "]\n[" + c.market + "]\n[" + c.url + "]\n"
			if err != nil || string(got) != want {
				t.Errorf("swarm.sh version: %v, printed %q; want exit 0 and %q", err, got, want)
			}
		})
	}
}
