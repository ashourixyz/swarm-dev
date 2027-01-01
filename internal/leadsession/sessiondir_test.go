package leadsession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestSessionDir runs SessionDir over the real store on sessiondirBuild's fixture. Each want is what
// bash's session_dir, which this ported, printed on the same fixture, with the
// project dir, config dir and home set as the case gives them. If the project dir stops winning over
// the cwd, or wins when it names no folder, or a folder is compared without resolving it, or the
// cache or marketplaces refusal goes, or the config dir stops replacing <home>/.claude, a case goes red.
func TestSessionDir(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessiondirBuild(t, root)
	home := "{root}/home"
	cache := "{root}/home/.claude/plugins/cache"
	for _, c := range []struct {
		name string
		d    Dirs
		want string
		ok   bool
	}{
		{"the project dir when it names a folder", Dirs{Cwd: "{root}/plain", ProjectDir: "{root}/proj", Home: home}, "{root}/proj", true},
		{"and its physical path through a symlink", Dirs{Cwd: "{root}/plain", ProjectDir: "{root}/projlink", Home: home}, "{root}/proj", true},
		{"the cwd when the project dir is missing", Dirs{Cwd: "{root}/proj/sub", ProjectDir: "{root}/nowhere", Home: home}, "{root}/proj/sub", true},
		{"or names a file", Dirs{Cwd: "{root}/proj/sub", ProjectDir: "{root}/afile", Home: home}, "{root}/proj/sub", true},
		{"or is unset", Dirs{Cwd: "{root}/proj", Home: home}, "{root}/proj", true},
		{"nothing when the cwd is missing too", Dirs{Cwd: "{root}/nowhere", Home: home}, "", false},
		{"nothing in a plugin copy under <home>/.claude/plugins/cache", Dirs{Cwd: "{root}/plain", ProjectDir: cache + "/swarm-dev/swarm-dev/1.0", Home: home}, "", false},
		{"nor in the cache folder itself", Dirs{Cwd: cache, Home: home}, "", false},
		{"nor under plugins/marketplaces", Dirs{Cwd: "{root}/home/.claude/plugins/marketplaces/swarm-dev", Home: home}, "", false},
		{"nor in the cache reached through a symlink", Dirs{Cwd: "{root}/plain", ProjectDir: "{root}/cachelink", Home: home}, "", false},
		{"a folder beside cache whose name starts with it is no copy", Dirs{Cwd: "{root}/home/.claude/plugins/cachex", Home: home}, "{root}/home/.claude/plugins/cachex", true},
		{"nor is the plugins folder itself", Dirs{Cwd: "{root}/home/.claude/plugins", Home: home}, "{root}/home/.claude/plugins", true},
		{"with the config dir set, its own cache is refused", Dirs{Cwd: "{root}/config/plugins/cache/p", ConfigDir: "{root}/config", Home: home}, "", false},
		{"and its marketplaces, the config dir reached through a symlink", Dirs{Cwd: "{root}/config/plugins/marketplaces/m", ConfigDir: "{root}/configlink", Home: home}, "", false},
		{"and the cache under <home>/.claude is no copy then", Dirs{Cwd: cache + "/swarm-dev", ConfigDir: "{root}/config", Home: home}, cache + "/swarm-dev", true},
		{"a config dir with no plugins folder refuses nothing", Dirs{Cwd: "{root}/proj", ConfigDir: "{root}/empty", Home: home}, "{root}/proj", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Dirs{Cwd: sessiondirAt(c.d.Cwd, root), ProjectDir: sessiondirAt(c.d.ProjectDir, root),
				ConfigDir: sessiondirAt(c.d.ConfigDir, root), Home: sessiondirAt(c.d.Home, root)}
			got, ok := SessionDir(store.Files{}, d)
			if want := sessiondirAt(c.want, root); got != want || ok != c.ok {
				t.Errorf("SessionDir(%+v) = %q, %v; want %q, %v", d, got, ok, want, c.ok)
			}
		})
	}
}

// TestSessionProject runs SessionProject over the real store and git, on leadsessionBuild's fixture and a
// plugin copy of its own. If the start folder stops winning over the cwd, or needs the lead check, or the
// cwd is not tried when the start folder is in no project, or is taken with no lead check, or is tried past
// a start folder that is refused, or is taken where it is refused itself, a case goes red.
func TestSessionProject(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leadsessionBuild(t, root)
	pluginCopy := "{root}/config/plugins/cache/p"
	if err := os.MkdirAll(sessiondirAt(pluginCopy, root)+"/.claude/swarm", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessiondirAt(pluginCopy, root)+leadsessionConfig, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, start, cwd string
		s                Session
		leads            bool   // what the lead check says
		asked            string // the project the lead check was asked about, "" when it was not
		want             string
	}{
		{name: "the start folder's project, with no lead check", start: "{root}/proj/sub", cwd: "{root}/plainproj", want: "{root}/proj"},
		{name: "the cwd's when the start folder is in none", start: "{root}", cwd: "{root}/proj/sub", leads: true, asked: "{root}/proj", want: "{root}/proj"},
		{name: "but not one this session does not lead", start: "{root}", cwd: "{root}/proj/sub", asked: "{root}/proj"},
		{name: "the cwd's with no start folder, with no lead check", cwd: "{root}/proj", want: "{root}/proj"},
		{name: "none when the cwd is in none too", start: "{root}", cwd: "{root}/plain", leads: true},
		{name: "nor when the cwd is missing", start: "{root}", cwd: "{root}/nowhere", leads: true},
		{name: "nor from a cwd in a linked worktree", start: "{root}", cwd: "{root}/proj-wt/sub", leads: true},
		{name: "nor from a cwd in a plugin copy", start: "{root}", cwd: pluginCopy, leads: true},
		{name: "nor past a start folder in a linked worktree", start: "{root}/proj-wt", cwd: "{root}/proj", leads: true},
		{name: "nor past a start folder in a plugin copy", start: pluginCopy, cwd: "{root}/proj", leads: true},
		{name: "nor in an agent's session", start: "{root}", cwd: "{root}/proj", s: Session{Agent: "builder-a"}, leads: true},
		{name: "nor in one with a gh caller", start: "{root}", cwd: "{root}/proj", s: Session{GhCaller: "builder-a"}, leads: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := ""
			got, ok := SessionProject(git.Repo{}, store.Files{},
				Dirs{Cwd: sessiondirAt(c.cwd, root), ProjectDir: sessiondirAt(c.start, root), ConfigDir: root + "/config"},
				c.s, func(project string) bool { asked = project; return c.leads })
			if want := sessiondirAt(c.want, root); got != want || ok != (want != "") {
				t.Errorf("SessionProject = %q, %v; want %q", got, ok, want)
			}
			if want := sessiondirAt(c.asked, root); asked != want {
				t.Errorf("the lead check was asked about %q; want %q", asked, want)
			}
		})
	}
}

// sessiondirAt puts root in place of a case's {root}.
func sessiondirAt(path, root string) string {
	return strings.ReplaceAll(path, leadsessionRoot, root)
}

// sessiondirBuild makes TestSessionDir's fixture under root: plain folders, a home whose .claude/plugins
// holds a cache and a marketplaces clone, a config dir with its own, and symlinks to a project, into the
// cache and to the config dir.
func sessiondirBuild(t *testing.T, root string) {
	t.Helper()
	for _, dir := range []string{"plain", "proj/sub", "home/.claude/plugins/cache/swarm-dev/swarm-dev/1.0",
		"home/.claude/plugins/marketplaces/swarm-dev", "home/.claude/plugins/cachex", "config/plugins/cache/p",
		"config/plugins/marketplaces/m", "empty"} {
		if err := os.MkdirAll(root+"/"+dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(root+"/afile", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{"projlink": "proj", "cachelink": "home/.claude/plugins/cache/swarm-dev",
		"configlink": "config"} {
		if err := os.Symlink(root+"/"+target, root+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
}
