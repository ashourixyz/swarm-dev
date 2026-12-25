package leadsession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestSessionDir runs SessionDir over the real store on sessiondirBuild's fixture. Each want is what
// bash's session_dir (hooks/lead-session.sh before this port) printed on the same fixture, with the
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
