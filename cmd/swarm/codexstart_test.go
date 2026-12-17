package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// codexstartRun runs entry name with args, and gives its exit code, stdout and stderr.
func codexstartRun(name string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return entries[name].run(c), out.String(), errs.String()
}

// TestCodexstartEntries goes red if an entry leaves the table, prints its folder without the newline
// bash's echo gave or for a tab that plans nothing, answers distrust for a config it cannot read, or
// stops a start, or keeps quiet, on a mark it cannot write.
func TestCodexstartEntries(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("[projects.\"/r\"]\ntrust_level = \"untrusted\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		args      []string
		code      int
		out, errs string
	}{
		{"_codex-out-dir", []string{"/p", "scope-e"}, 0, "/p/.swarm/e\n", ""},
		{"_codex-out-dir", []string{"/p", "t"}, 0, "", ""},
		{"_codex-distrusts", []string{cfg, "/r"}, 0, "", ""},
		{"_codex-distrusts", []string{cfg, "/other"}, codexstartNotDistrusted, "", ""},
		{"_codex-distrusts", []string{filepath.Join(dir, "none.toml"), "/r"}, codexstartNotDistrusted, "", ""},
		{"_codex-distrusts", []string{dir, "/r"}, codexstartNotDistrusted, "", ""},
		{"_plan-mark", []string{dir, "scope-e", "x"}, 0, "", ""},
		{"_plan-mark", []string{blocked, "scope-e", "x"}, 0, "",
			"swarm: could not write " + blocked + "/.swarm/e/started/x, so wait --lead will not say if x ends without its output\n"},
	}
	for _, tc := range cases {
		code, out, errs := codexstartRun(tc.name, tc.args...)
		if code != tc.code || out != tc.out || errs != tc.errs {
			t.Errorf("%s %q: exit %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, tc.args, code, out, errs,
				tc.code, tc.out, tc.errs)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".swarm", "e", "started", "x")); err != nil {
		t.Errorf("_plan-mark wrote no mark: %v", err)
	}
	for _, name := range []string{"_codex-out-dir", "_plan-mark", "_codex-distrusts"} {
		if code, _, _ := codexstartRun(name); code != exitUsage {
			t.Errorf("%s with no arguments exited %d, want %d", name, code, exitUsage)
		}
	}
}
