package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// settingsLoadWrite writes each name's text as a file in dir.
func settingsLoadWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// If _settings-load stops running with no frame (load_settings runs it before the frame exists), stops
// printing four lines a setting in the files' name order, prints a line on a bad file, names a folder
// other than the one it was given, takes a folder for a setting file or runs with the wrong number of
// arguments, this goes red. tests/config_test.sh checks what swarm.sh config prints from it.
func TestSettingsLoadEntry(t *testing.T) {
	dir := t.TempDir()
	settingsLoadWrite(t, dir, map[string]string{
		"020-b_key": "default:\ncheck: code\nrow: | `b_key` | empty | b |",
		"010-a":     "default: on\ncheck: one of off on\nrow: | `a` | `on` | a \\ b |\n",
		"README.md": "not a setting",
	})
	want := "a\non\none of off on\n| `a` | `on` | a \\ b |\nb_key\n\ncode\n| `b_key` | empty | b |\n"
	if got := runFixture(t, nil, "", "_settings-load", dir); got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("_settings-load: code %d, stdout %q, stderr %q; want 0, %q and nothing", got.code, got.stdout, got.stderr, want)
	}

	settingsLoadWrite(t, dir, map[string]string{"030-c": "check: maybe\nrow: | `c` | x |\n"})
	line := "swarm: " + dir + "/030-c: check must be positive, non-negative, one of <words> or code, not 'maybe'\n"
	if got := runFixture(t, nil, "", "_settings-load", dir); got.code != settingsLoadExit || got.stdout != "" || got.stderr != line {
		t.Errorf("_settings-load of a bad check: code %d, stdout %q, stderr %q; want %d, nothing, %q", got.code, got.stdout,
			got.stderr, settingsLoadExit, line)
	}
	if err := os.Remove(filepath.Join(dir, "030-c")); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(dir, "040-d"), 0o700); err != nil {
		t.Fatal(err)
	}
	line = "swarm: " + dir + ": no settings: each is a file <NNN>-<key>\n"
	if got := runFixture(t, nil, "", "_settings-load", dir); got.code != settingsLoadExit || got.stdout != "" || got.stderr != line {
		t.Errorf("_settings-load with a folder 040-d: code %d, stdout %q, stderr %q; want %d, nothing, %q", got.code,
			got.stdout, got.stderr, settingsLoadExit, line)
	}

	for _, args := range [][]string{{}, {dir, "extra"}} {
		got := runFixture(t, nil, "", append([]string{"_settings-load"}, args...)...)
		// Written out here, not taken from settings_load.go, so a change there goes red.
		line := "swarm: _settings-load takes <settings dir>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_settings-load %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code, got.stdout,
				got.stderr, exitUsage, line)
		}
	}
}
