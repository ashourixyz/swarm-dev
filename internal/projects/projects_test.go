package projects

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// Each case adds /p/b to a file that holds text. If Add wrote a line twice, took a longer path for its own, or
// joined its line to one with no newline, its case goes red.
func TestAdd(t *testing.T) {
	for name, c := range map[string]struct {
		text, want string
		added      bool
	}{
		"an empty file":               {"", "/p/b\n", true},
		"another project":             {"/p/a\n", "/p/a\n/p/b\n", true},
		"listed already":              {"/p/b\n/p/a\n", "/p/b\n/p/a\n", false},
		"a longer path":               {"/p/bc\n/x/p/b\n", "/p/bc\n/x/p/b\n/p/b\n", true},
		"a last line with no newline": {"/p/a", "/p/a\n/p/b\n", true},
		"listed with no newline":      {"/p/b", "/p/b", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := File{Store: store.Files{}, Path: filepath.Join(t.TempDir(), "projects")}
			if err := os.WriteFile(f.Path, []byte(c.text), 0o600); err != nil {
				t.Fatal(err)
			}
			if added, err := f.Add("/p/b"); added != c.added || err != nil {
				t.Errorf("Add = %v, %v; want %v, nil", added, err, c.added)
			}
			if got, err := os.ReadFile(f.Path); err != nil || string(got) != c.want {
				t.Errorf("the file holds %q (%v); want %q", got, err, c.want)
			}
		})
	}
}

// What one line cannot hold as an absolute path is refused, and so is a list at a relative path. If either were
// taken, the file would be made: red.
func TestAddRefuses(t *testing.T) {
	t.Chdir(t.TempDir())
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, project string }{
		{here + "/projects", "p/b"}, {here + "/projects", ""}, {here + "/projects", "/p/b\n/p/c"}, {"projects", "/p/b"}, {"", "/p/b"},
	} {
		if added, err := (File{Store: store.Files{}, Path: c.path}).Add(c.project); added || err == nil {
			t.Errorf("Add(%q) to %q = %v, %v; want it refused", c.project, c.path, added, err)
		}
	}
	if left, err := os.ReadDir(here); err != nil || len(left) > 0 {
		t.Errorf("the folder holds %v (%v); want nothing", left, err)
	}
}

// The list keeps the file's order. If it were sorted, gave a line twice or an empty one, trimmed a path's own
// space, or failed on no file, this goes red.
func TestList(t *testing.T) {
	f := File{Store: store.Files{}, Path: filepath.Join(t.TempDir(), "projects")}
	if got, err := f.List(); err != nil || len(got) > 0 {
		t.Errorf("with no file List = %q, %v; want none", got, err)
	}
	if err := os.WriteFile(f.Path, []byte("/p/b\n\n/p/a \n/p/b\n/p/c"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := f.List(); err != nil || !slices.Equal(got, []string{"/p/b", "/p/a ", "/p/c"}) {
		t.Errorf("List = %q, %v; want each line once, in order", got, err)
	}
}
