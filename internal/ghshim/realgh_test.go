package ghshim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// realghDirs makes, under a temp root, each folder RealGh must pass over and one real gh, and
// gives the root.
func realghDirs(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"shim/gh-shim", "folder/gh", "plain", "real"} {
		logMust(t, os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	logWriteStub(t, filepath.Join(root, "shim/gh-shim"), "gh", "#!/bin/sh\n")
	logMust(t, os.WriteFile(filepath.Join(root, "plain", "gh"), []byte("#!/bin/sh\n"), 0o644))
	logWriteStub(t, filepath.Join(root, "real"), "gh", "#!/bin/sh\n")
	return root
}

// If RealGh took an empty entry, a gh-shim folder, a folder named gh or a gh with no x bit, it
// would give that one in place of real/gh.
func TestRealGh(t *testing.T) {
	root := realghDirs(t)
	skipped := ":" + root + "/shim/gh-shim:" + root + "/shim/gh-shim/:" + root + "/folder:" + root + "/plain:" + root + "/missing"
	got, err := RealGh(store.Files{}, skipped+":"+root+"/real:/usr/bin")
	if err != nil || got != root+"/real/gh" {
		t.Errorf("RealGh = %q, %v; want %s/real/gh", got, err, root)
	}
	if got, err := RealGh(store.Files{}, skipped); err != ErrNoGh || got != "" {
		t.Errorf("RealGh with no gh = %q, %v; want ErrNoGh", got, err)
	}
	if got, err := RealGh(store.Files{}, root+"/plain\n"+root+"/real"); err != ErrNoGh {
		t.Errorf("RealGh past a newline = %q, %v; want ErrNoGh, as bash's read stops there", got, err)
	}
	want := logReadRecorded(t, "refuse.tsv")["none"]
	if ErrNoGh.Error() != want {
		t.Errorf("ErrNoGh = %q, want bash's %q", ErrNoGh, want)
	}
}

// If Refuse let a depth of 4 or more by, or missed the shim found as itself, these would fail.
func TestRefuse(t *testing.T) {
	root := realghDirs(t)
	found := root + "/real/gh"
	self := root + "/shim/gh-shim/gh"
	recorded := logReadRecorded(t, "refuse.tsv")
	bash := func(name, dir string) string { return strings.ReplaceAll(recorded[name], "<dir>", dir) }

	// The shim found as itself: by its own path, and through a symlink to it.
	link := root + "/link"
	logMust(t, os.MkdirAll(link, 0o755))
	logMust(t, os.Symlink(self, link+"/gh"))
	for _, f := range []string{self, link + "/gh"} {
		dir := strings.TrimSuffix(f, "/gh")
		line, _ := Refuse(store.Files{}, f, self, "0")
		if want := strings.Replace(bash("self", dir), "("+dir+"/gh)", "("+self+")", 1); line != want {
			t.Errorf("Refuse(%s, itself)\n got %q\nwant %q", f, line, want)
		}
	}

	for _, c := range []struct {
		depth, shown string
		next         int
	}{
		{"4", "4", 0},
		{"999", "999", 0},
		{"010", "010", 0},
		{"08", "08", 0}, // bash dies on it, with exit 1
		{"3", "", 4},
		{"0", "", 1},
		{"word", "", 1},
		{"", "", 1},
		{"1234", "", 1},
		{"003", "", 4},
	} {
		line, next := Refuse(store.Files{}, found, self, c.depth)
		want := ""
		if c.shown != "" {
			want = strings.Replace(bash("deep", root+"/real"), " 4 deep", " "+c.shown+" deep", 1)
		}
		if line != want || next != c.next {
			t.Errorf("Refuse(depth %q) = %q, %d; want %q, %d", c.depth, line, next, want, c.next)
		}
	}
}
