package leadsession

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// leadsessionRoot stands for the fixture's root, its symlinks resolved, in a case.
const leadsessionRoot = "{root}"

// TestProject runs Project over the real store and git on leadsessionBuild's fixture. If an agent's
// name or its gh caller stops ruling a session out, or a linked worktree counts as the lead, or the
// walk or the project setting changes what it answers, a case goes red.
func TestProject(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leadsessionBuild(t, root)
	for _, c := range []struct {
		name string
		s    Session
		want string
		ok   bool
	}{
		{"the lead in its project's root", Session{Dir: "{root}/proj"}, "{root}/proj", true},
		{"and in a folder inside it", Session{Dir: "{root}/proj/sub/deep"}, "{root}/proj", true},
		{"a symlink answers the physical project", Session{Dir: "{root}/link"}, "{root}/proj", true},
		{"a project outside git is the lead's too", Session{Dir: "{root}/plainproj/sub"}, "{root}/plainproj", true},
		{"an agent's session is not the lead", Session{Dir: "{root}/proj", Agent: "builder-a"}, "", false},
		{"nor is a session with only a gh caller", Session{Dir: "{root}/proj", GhCaller: "builder-a"}, "", false},
		{"a linked worktree is not the lead, though it holds a config", Session{Dir: "{root}/proj-wt"}, "", false},
		{"nor with the project setting naming the project", Session{Dir: "{root}/proj-wt/sub", Project: "{root}/proj"}, "", false},
		{"the project setting wins over the walk, as given", Session{Dir: "{root}/plain", Project: "{root}/proj/"}, "{root}/proj/", true},
		{"a project setting with no config is no project", Session{Dir: "{root}/proj", Project: "{root}/plain"}, "", false},
		{"a folder in no project is not the lead", Session{Dir: "{root}/plain"}, "", false},
		{"nor is a missing folder", Session{Dir: "{root}/nowhere"}, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := c.s
			s.Dir = strings.ReplaceAll(s.Dir, leadsessionRoot, root)
			s.Project = strings.ReplaceAll(s.Project, leadsessionRoot, root)
			got, ok := Project(git.Repo{}, store.Files{}, s)
			if want := strings.ReplaceAll(c.want, leadsessionRoot, root); got != want || ok != c.ok {
				t.Errorf("Project(%+v) = %q, %v; want %q, %v", s, got, ok, want, c.ok)
			}
		})
	}
}

// leadsessionHungRepo is a git that never answers within the bound.
type leadsessionHungRepo struct{ git.Repo }

func (leadsessionHungRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound <= 0 || call.Bound > time.Minute {
		return iface.GitResult{}, os.ErrInvalid
	}
	return iface.GitResult{Code: -9, TimedOut: true}, nil
}

// If a git that outruns its bound let the session count as the lead, a hung git would make any folder
// in a project the lead's, worktrees too: this goes red.
func TestProjectGitTimeout(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leadsessionBuild(t, root)
	if got, ok := Project(leadsessionHungRepo{}, store.Files{}, Session{Dir: root + "/proj"}); ok || got != "" {
		t.Errorf("Project with a git that timed out = %q, %v; want no project", got, ok)
	}
}

// leadsessionBuild makes the fixture under root: proj, a git repo and a project, with sub/deep; proj-wt,
// a linked worktree of proj with a config of its own and sub; plainproj, a project outside git, with
// sub; link, a symlink to proj/sub; plain, a folder in no project. git looks no higher than root, and
// reads no config of the user's.
func leadsessionBuild(t *testing.T, root string) {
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
	for _, d := range []string{"proj/sub/deep", "proj/.claude/swarm", "plainproj/sub", "plainproj/.claude/swarm", "plain"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"proj", "plainproj"} {
		if err := os.WriteFile(filepath.Join(root, p, ".claude/swarm/config"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	leadsessionGit(t, root+"/proj", "init", "-q")
	leadsessionGit(t, root+"/proj", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "fixture")
	leadsessionGit(t, root+"/proj", "worktree", "add", "-q", root+"/proj-wt")
	for _, d := range []string{"proj-wt/sub", "proj-wt/.claude/swarm"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(root+"/proj-wt/.claude/swarm/config", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root+"/proj/sub", root+"/link"); err != nil {
		t.Fatal(err)
	}
}

// leadsessionGit runs git -C dir with args, failing t when it fails.
func leadsessionGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
