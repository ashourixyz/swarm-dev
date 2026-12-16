package codexstart

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestDistrusts holds Distrusts to bash's codex_distrusts: each want is what its awk answered on the
// same config.toml and root. It goes red if Distrusts matches any table, a root that only starts like
// <root>, a trust_level past the root's own table, or a value other than "untrusted", or stops
// dropping the space round a header, a key or its =.
func TestDistrusts(t *testing.T) {
	cases := []struct {
		name, root, config string
		want               bool
	}{
		{"no config", "/r", "", false},
		{"the root's table, untrusted", "/r", "[projects.\"/r\"]\ntrust_level = \"untrusted\"\n", true},
		{"the section with spaces round its header and key", "/r",
			"  [projects.\"/r\"]  \t\n  trust_level\t=\t\"untrusted\"\n", true},
		{"a root holding a space", "/a b", "[projects.\"/a b\"]\ntrust_level = \"untrusted\"\n", true},
		{"a trusted root", "/r", "[projects.\"/r\"]\ntrust_level = \"trusted\"\n", false},
		{"another root's section", "/r", "[projects.\"/other\"]\ntrust_level = \"untrusted\"\n", false},
		{"a root below this one", "/r", "[projects.\"/r/sub\"]\ntrust_level = \"untrusted\"\n", false},
		{"a root above this one", "/r/sub", "[projects.\"/r\"]\ntrust_level = \"untrusted\"\n", false},
		{"trust_level in a later section", "/r",
			"[projects.\"/r\"]\nx = 1\n[projects.\"/other\"]\ntrust_level = \"untrusted\"\n", false},
		{"the root's table after another's, no last newline", "/r",
			"[projects.\"/other\"]\ntrust_level = \"untrusted\"\n[projects.\"/r\"]\ntrust_level = \"untrusted\"", true},
		{"at the top level", "/r", "trust_level = \"untrusted\"\n", false},
		{"a dotted key at the top level", "/r", "projects.\"/r\".trust_level = \"untrusted\"\n", false},
		{"a comment after the header", "/r", "[projects.\"/r\"] # mine\ntrust_level = \"untrusted\"\n", false},
		{"no space round the =, a comment after", "/r", "[projects.\"/r\"]\ntrust_level=\"untrusted\" # no\n", true},
		{"CRLF lines", "/r", "[projects.\"/r\"]\r\ntrust_level = \"untrusted\"\r\n", true},
		{"single quotes", "/r", "[projects.\"/r\"]\ntrust_level = 'untrusted'\n", false},
		{"a longer key", "/r", "[projects.\"/r\"]\ntrust_levels = \"untrusted\"\n", false},
		{"another case", "/r", "[projects.\"/r\"]\nTrust_level = \"untrusted\"\n", false},
		{"a commented line", "/r", "[projects.\"/r\"]\n# trust_level = \"untrusted\"\n", false},
		{"a longer value", "/r", "[projects.\"/r\"]\ntrust_level = \"untrustedx\"\n", false},
		{"an array table under the root", "/r",
			"[projects.\"/r\"]\n[[projects.\"/r\".x]]\ntrust_level = \"untrusted\"\n", false},
	}
	for _, c := range cases {
		if got := Distrusts(c.config, c.root); got != c.want {
			t.Errorf("%s: Distrusts(%q, %q) = %v, want %v", c.name, c.config, c.root, got, c.want)
		}
	}
}

// TestOutDir goes red if a planning tab's folder moves, a bare prefix gets one, a path is cleaned, or
// any other tab gets one.
func TestOutDir(t *testing.T) {
	cases := []struct{ tab, want string }{
		{"scope-e", "/p/.swarm/e"},
		{"plan-my-hld", "/p/.swarm/my-hld"},
		{"scope-a/../b", "/p/.swarm/a/../b"},
		{"scope-", ""},
		{"plan-", ""},
		{"t", ""},
		{"xscope-e", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := OutDir("/p", c.tab); got != c.want {
			t.Errorf("OutDir(/p, %q) = %q, want %q", c.tab, got, c.want)
		}
	}
}

// TestMarkPath goes red if a name that is no file name gets a mark, or a planning tab's agent loses
// its own.
func TestMarkPath(t *testing.T) {
	cases := []struct{ tab, name, want string }{
		{"scope-e", "critic-x", "/p/.swarm/e/started/critic-x"},
		{"plan-h", "planner", "/p/.swarm/h/started/planner"},
		{"t", "critic-x", ""},
		{"scope-e", "", ""},
		{"scope-e", "a/b", ""},
		{"scope-e", ".hidden", ""},
		{"scope-e", "..", ""},
	}
	for _, c := range cases {
		if got := MarkPath("/p", c.tab, c.name); got != c.want {
			t.Errorf("MarkPath(/p, %q, %q) = %q, want %q", c.tab, c.name, got, c.want)
		}
	}
}

// TestMark goes red if Mark stops making the started/ folder, stops refreshing an earlier attempt's
// mark to this start's time, writes for a tab that is no planning tab, or hides a write that failed.
func TestMark(t *testing.T) {
	project := t.TempDir()
	mark := filepath.Join(project, ".swarm", "e", "started", "critic-x")

	if err := Mark(store.Files{}, project, "scope-e", "critic-x"); err != nil {
		t.Fatalf("the first mark: %v", err)
	}
	if data, err := os.ReadFile(mark); err != nil || len(data) != 0 {
		t.Fatalf("the mark holds %q (%v), want an empty file", data, err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(mark, old, old); err != nil {
		t.Fatal(err)
	}
	if err := Mark(store.Files{}, project, "scope-e", "critic-x"); err != nil {
		t.Fatalf("the mark again: %v", err)
	}
	if info, err := os.Stat(mark); err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Errorf("an earlier attempt's mark kept its time (%v), want this start's", err)
	}

	if err := Mark(store.Files{}, project, "t", "x"); err != nil {
		t.Errorf("a tab that plans nothing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, ".swarm", "t")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a tab that plans nothing wrote .swarm/t (%v)", err)
	}

	blocked := t.TempDir()
	if err := os.WriteFile(filepath.Join(blocked, ".swarm"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Mark(store.Files{}, blocked, "scope-e", "critic-x"); err == nil {
		t.Error("a mark whose folder cannot be made returned no error")
	}
}
