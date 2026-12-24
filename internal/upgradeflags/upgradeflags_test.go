package upgradeflags

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// upgradeflagsCodes is claude_flags' exit code for each Outcome.
var upgradeflagsCodes = map[Outcome]int{Found: 0, NoClaude: 1, Control: 3, Unreadable: 4}

// upgradeflagsLoad reads testdata/<name> into v, failing the test when it cannot.
func upgradeflagsLoad(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("testdata/%s: %v", name, err)
	}
}

// testdata/flags.json holds what bash's claude_flags printed and exited with over each process-info
// input. If Flags stopped finding a claude by name, by a claude link or by cli.js under node, kept
// --resume or --session-id or their values, let a control character through, read bad JSON or a
// missing result as anything but unreadable, or gave a claude with no cwd another folder, a case
// goes red.
func TestFlagsIsClaudeFlags(t *testing.T) {
	var rec struct {
		Cases []struct {
			Case, Input, Stdout string
			Code                int
		}
	}
	upgradeflagsLoad(t, "flags.json", &rec)
	if len(rec.Cases) < 40 {
		t.Fatalf("testdata/flags.json holds %d cases, want at least 40", len(rec.Cases))
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) {
			dir, args, out := Flags([]byte(c.Input))
			got := ""
			if out == Found {
				got = strings.Join(append([]string{dir}, args...), "\n") + "\n"
			}
			if upgradeflagsCodes[out] != c.Code || got != c.Stdout {
				t.Errorf("got exit %d %q, bash gave %d %q", upgradeflagsCodes[out], got, c.Code, c.Stdout)
			}
		})
	}
}

// testdata/path.json holds what bash's upgrade_path printed over each PATH, with its files made
// under a temp folder (ROOT). If Path dropped a shared folder with a lone swarm.sh, kept an old
// root's bin or a swarm-dev-pre cache root's, kept an empty entry, or did not put home's bin first,
// a case goes red.
func TestPathIsUpgradePath(t *testing.T) {
	var rec struct {
		Files []struct{ Path, Kind string }
		Cases []struct{ Case, Path, Home, Want string }
	}
	upgradeflagsLoad(t, "path.json", &rec)
	root := t.TempDir()
	at := func(s string) string { return strings.ReplaceAll(s, "ROOT", root) }
	for _, f := range rec.Files {
		upgradeflagsMake(t, at(f.Path), f.Kind)
	}
	files := Files{
		Executable: func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode()&0o111 != 0 },
		Regular:    func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() },
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) {
			if got, want := Path(at(c.Path), at(c.Home), files), strings.TrimSuffix(at(c.Want), "\n"); got != want {
				t.Errorf("got %q, bash gave %q", got, want)
			}
		})
	}
}

// upgradeflagsMake makes p as the record's kind says: a folder (dir), or an empty file, executable
// (exec) or not (plain).
func upgradeflagsMake(t *testing.T, p, kind string) {
	t.Helper()
	if kind == "dir" {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	mode := os.FileMode(0o644)
	if kind == "exec" {
		mode = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, mode); err != nil {
		t.Fatal(err)
	}
}
