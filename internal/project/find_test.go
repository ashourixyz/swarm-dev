package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// findRoot stands for the fixture's root, its symlinks resolved, in a case.
const findRoot = "{root}"

// TestFind runs Find over the real store and git on findBuild's fixture: each case's dir, and the
// project it answers, or none.
func TestFind(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	findBuild(t, root)
	for _, c := range []struct {
		name, dir, want string
		ok              bool
	}{
		{"a project's own root is the project", "{root}/repo", "{root}/repo", true},
		{"a subdir of a project is the project", "{root}/repo/sub/deep", "{root}/repo", true},
		{"a worktree is its main checkout", "{root}/repo-wt/sub", "{root}/repo", true},
		{"a symlink is the project it resolves into", "{root}/link", "{root}/plainproj", true},
		{"the nearest config wins", "{root}/repo/inner/x", "{root}/repo/inner", true},
		{"a project outside git is its own folder", "{root}/plainproj/sub", "{root}/plainproj", true},
		{"a repo with no config is the dir in its main checkout", "{root}/wt-noconf/sub", "{root}/noconf/sub", true},
		{"a folder in no project and no repo has no answer", "{root}/plain", "", false},
		{"a missing folder has no answer", "{root}/nowhere", "", false},
		{"a file has no answer", "{root}/plain/file", "", false},
		{"an empty dir has no answer", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Find(store.Files{}, git.Repo{}, strings.ReplaceAll(c.dir, findRoot, root))
			want := strings.ReplaceAll(c.want, findRoot, root)
			if got != want || ok != c.ok {
				t.Errorf("Find(%q) = %q, %v; want %q, %v", c.dir, got, ok, want, c.ok)
			}
		})
	}
}

// findBuild makes the fixture under root: repo, a git repo and a project, with sub/deep and a
// project of its own at inner; repo-wt, a worktree of repo with a config of its own; plainproj, a
// project outside git, with sub, and link, a symlink to plainproj/sub; noconf, a git repo with no
// config, and wt-noconf, a worktree of it; plain, a folder in neither, holding a file. git looks no
// higher than root, and reads no config of the user's.
func findBuild(t *testing.T, root string) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, d := range []string{"repo/sub/deep", "repo/inner/x", "noconf/sub", "plainproj/sub", "plain"} {
		findMkdir(t, root+"/"+d)
	}
	for _, p := range []string{"repo", "repo/inner", "plainproj"} {
		findMkdir(t, root+"/"+p+"/.claude/swarm")
		findWrite(t, root+"/"+p+"/.claude/swarm/config")
	}
	findWrite(t, root+"/plain/file")
	for _, r := range []string{"repo", "noconf"} {
		findGit(t, root+"/"+r, "init", "-q")
		findGit(t, root+"/"+r, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "fixture")
	}
	findGit(t, root+"/repo", "worktree", "add", "-q", root+"/repo-wt")
	findMkdir(t, root+"/repo-wt/sub")
	findMkdir(t, root+"/repo-wt/.claude/swarm")
	findWrite(t, root+"/repo-wt/.claude/swarm/config")
	findGit(t, root+"/noconf", "worktree", "add", "-q", root+"/wt-noconf")
	findMkdir(t, root+"/wt-noconf/sub")
	if err := os.Symlink(root+"/plainproj/sub", root+"/link"); err != nil {
		t.Fatal(err)
	}
}

func findMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func findWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// findGit runs git -C dir with args, failing t when it fails.
func findGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
