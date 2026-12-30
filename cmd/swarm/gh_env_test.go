package main

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/watch"
)

// If ghEnvHosts dropped the rate file from either host, wait-pr's pauses would not read the budget
// gh-shim leaves; if the plain host made its reads conditional, or the conditional one did not, a
// read bash makes fresh would come from the etag cache, or one bash makes conditional would spend
// the budget.
func TestGhEnvHostsSetRateAndEtag(t *testing.T) {
	plain, conditional := ghEnvHosts("/p")
	rate, etag := "SWARM_GH_RATE=/p/.swarm/gh-rate", "SWARM_GH_ETAG=/p/.swarm/gh-etag"
	if want := []string{rate}; !slices.Equal(plain.Env, want) {
		t.Errorf("plain Env = %q, want %q", plain.Env, want)
	}
	if want := []string{rate, etag}; !slices.Equal(conditional.Env, want) {
		t.Errorf("conditional Env = %q, want %q", conditional.Env, want)
	}
	if plain.Dir != "" || plain.Group || conditional.Dir != "" || conditional.Group {
		t.Errorf("hosts set Dir or Group: %+v, %+v", plain, conditional)
	}
}

// If ghEnvPollGetenv left the cache's names to the process's environment, a read meant fresh would
// take another wait's entry; if it hid every other name, the caller's settings would go unread.
func TestGhEnvPollGetenvOverlays(t *testing.T) {
	env := map[string]string{"SWARM_POLL_CACHE": "/stale", "SWARM_POLL_CACHE_SECONDS": "9",
		"SWARM_POLL_CACHE_AGE": "/stale.age", "OTHER": "kept"}
	getenv := func(k string) string { return env[k] }
	for _, c := range []struct {
		name    string
		seconds int
		age     string
		want    map[string]string
	}{
		{"on with an age note", 4, "/t.age", map[string]string{
			"SWARM_POLL_CACHE": "/p/.swarm/poll-cache", "SWARM_POLL_CACHE_SECONDS": "4",
			"SWARM_POLL_CACHE_AGE": "/t.age", "OTHER": "kept"}},
		{"off, no age note", 0, "", map[string]string{
			"SWARM_POLL_CACHE": "", "SWARM_POLL_CACHE_SECONDS": "0",
			"SWARM_POLL_CACHE_AGE": "/stale.age", "OTHER": "kept"}},
		{"below 0 is off", -1, "", map[string]string{
			"SWARM_POLL_CACHE": "", "SWARM_POLL_CACHE_SECONDS": "0"}},
	} {
		got := ghEnvPollGetenv(getenv, "/p", c.seconds, c.age)
		for k, want := range c.want {
			if v := got(k); v != want {
				t.Errorf("%s: getenv(%s) = %q, want %q", c.name, k, v, want)
			}
		}
	}
}

// ghEnvSharedHosts is a hosts.yml with one login for github.com.
const ghEnvSharedHosts = "github.com:\n    oauth_token: secret-value\n    user: tester\n"

// ghEnvSharedOther is the real store, but one path, other, it reports as another user's.
type ghEnvSharedOther struct {
	store.Files
	other string
}

func (s ghEnvSharedOther) Owned(path string) (bool, error) {
	if path == s.other {
		return false, nil
	}
	return s.Files.Owned(path)
}

// ghEnvSharedSetup gives a fresh HOME with no .swarm, a gh config folder beside it holding
// ghEnvSharedHosts, the environment that names both, and the folder ghEnvShared should give for it.
func ghEnvSharedSetup(t *testing.T) (home string, env map[string]string, want string) {
	t.Helper()
	tmp := t.TempDir()
	home, config := filepath.Join(tmp, "home"), filepath.Join(tmp, "gh")
	for _, d := range []string{home, config} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(config, "hosts.yml"), []byte(ghEnvSharedHosts), 0o600); err != nil {
		t.Fatal(err)
	}
	env = map[string]string{"HOME": home, "GH_CONFIG_DIR": config}
	physical, err := filepath.EvalSymlinks(config)
	if err != nil {
		t.Fatal(err)
	}
	want = watch.SharedDir(filepath.Join(home, ".swarm", "poll-cache"), "github.com", physical, []byte(ghEnvSharedHosts))
	return home, env, want
}

// ghEnvSharedLookup is lookupEnv over env alone.
func ghEnvSharedLookup(env map[string]string) lookupEnv {
	return func(name string) (string, bool) { v, ok := env[name]; return v, ok }
}

// ghEnvSharedMode022 sets the umask to 022 for the test, and back after it. The test must not be
// parallel, as the umask is the process's.
func ghEnvSharedMode022(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
}

// ghEnvSharedPerm is path's permission bits, or 0 when it cannot be read.
func ghEnvSharedPerm(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Errorf("%s: %v", path, err)
		return 0
	}
	return info.Mode().Perm()
}

// If ghEnvShared stopped making a fresh HOME's .swarm, or made any level at the umask's 0755, or set an
// existing .swarm's mode, which also holds what an older make test left there, a case goes red.
func TestGhEnvSharedMakesEachLevelPrivate(t *testing.T) {
	ghEnvSharedMode022(t)
	for _, swarmMode := range []fs.FileMode{0, 0o755} {
		home, env, want := ghEnvSharedSetup(t)
		swarm := filepath.Join(home, ".swarm")
		if swarmMode != 0 {
			if err := os.Mkdir(swarm, swarmMode); err != nil {
				t.Fatal(err)
			}
		}
		if got := ghEnvShared(ghEnvSharedLookup(env), store.Files{}); got != want || want == "" {
			t.Errorf(".swarm at %o: ghEnvShared = %q, want %q", swarmMode, got, want)
			continue
		}
		if got, wantMode := ghEnvSharedPerm(t, swarm), cmp.Or(swarmMode, ghEnvSharedMode); got != wantMode {
			t.Errorf(".swarm at %o: .swarm is at %o, want %o", swarmMode, got, wantMode)
		}
		for _, level := range []string{filepath.Dir(filepath.Dir(want)), filepath.Dir(want), want} {
			if got := ghEnvSharedPerm(t, level); got != ghEnvSharedMode {
				t.Errorf(".swarm at %o: %s is at %o, want %o", swarmMode, level, got, ghEnvSharedMode)
			}
		}
	}
}

// If ghEnvShared read a login while gh takes a token's in its place, kept the cache on when it is set
// empty, read another host than GH_HOST's, or used a level some other user could have written in, a
// case goes red. The control shows the setup alone gives the folder.
func TestGhEnvSharedRefuses(t *testing.T) {
	ghEnvSharedMode022(t)
	_, env, want := ghEnvSharedSetup(t)
	if got := ghEnvShared(ghEnvSharedLookup(env), store.Files{}); got != want || want == "" {
		t.Fatalf("the control: ghEnvShared = %q, want %q", got, want)
	}
	set := map[string]string{ghEnvSharedCache: "", "GH_HOST": "ghe.example.com"}
	for _, name := range ghEnvSharedTokens {
		set[name] = "t"
	}
	for name, v := range set {
		// $HOME/.swarm is there, so a root read as unset would give the default folder, not "".
		home, env, _ := ghEnvSharedSetup(t)
		if err := os.Mkdir(filepath.Join(home, ".swarm"), ghEnvSharedMode); err != nil {
			t.Fatal(err)
		}
		env[name] = v
		if got := ghEnvShared(ghEnvSharedLookup(env), store.Files{}); got != "" {
			t.Errorf("%s=%q: ghEnvShared = %q, want \"\"", name, v, got)
		}
	}
	// up names a level by how far above the login's folder it is: 0 the login's, 1 the host's, 2 the
	// root, 3 $HOME/.swarm, which may be at any mode but must be the caller's own.
	for up := range 4 {
		home, env, want := ghEnvSharedSetup(t)
		levels := []string{want, filepath.Dir(want), filepath.Dir(filepath.Dir(want)), filepath.Join(home, ".swarm")}
		if got := ghEnvShared(ghEnvSharedLookup(env), ghEnvSharedOther{other: levels[up]}); got != "" {
			t.Errorf("%s another user's: ghEnvShared = %q, want \"\"", levels[up], got)
		}
		if up == 3 {
			continue
		}
		// Only the level under test is at 0755: those above it are private, so the case reads its own.
		_, env, want = ghEnvSharedSetup(t)
		wide := []string{want, filepath.Dir(want), filepath.Dir(filepath.Dir(want))}[up]
		if err := os.MkdirAll(filepath.Dir(wide), ghEnvSharedMode); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(wide, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := ghEnvShared(ghEnvSharedLookup(env), store.Files{}); got != "" {
			t.Errorf("%s at 0755: ghEnvShared = %q, want \"\"", wide, got)
		}
	}
}

// If ghEnvShared named the folder by the config folder's path as given, one relative GH_CONFIG_DIR read
// from two working folders, two hosts.yml files that may hold two tokens, would share a folder, and
// this goes red. A config folder that does not resolve gives "".
func TestGhEnvSharedResolvesTheConfigFolder(t *testing.T) {
	ghEnvSharedMode022(t)
	root := filepath.Join(t.TempDir(), "root")
	var got []string
	for range 2 {
		home, env, _ := ghEnvSharedSetup(t)
		t.Chdir(filepath.Dir(home))
		env["GH_CONFIG_DIR"], env[ghEnvSharedCache] = "gh", root
		got = append(got, ghEnvShared(ghEnvSharedLookup(env), store.Files{}))
	}
	if got[0] == "" || got[0] == got[1] {
		t.Errorf("GH_CONFIG_DIR=gh from two folders gave %q and %q, want two folders", got[0], got[1])
	}
	_, env, _ := ghEnvSharedSetup(t)
	env["GH_CONFIG_DIR"] = filepath.Join(env["GH_CONFIG_DIR"], "missing")
	if got := ghEnvShared(ghEnvSharedLookup(env), store.Files{}); got != "" {
		t.Errorf("a missing config folder: ghEnvShared = %q, want \"\"", got)
	}
}

// If ghEnvSharedConfig took gh's three places in another order, or took an empty one, it would read
// another hosts.yml than gh does, and a case goes red.
func TestGhEnvSharedConfigTakesGhsOrder(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"GH_CONFIG_DIR": "/g", "XDG_CONFIG_HOME": "/x"}, "/g"},
		{map[string]string{"GH_CONFIG_DIR": "", "XDG_CONFIG_HOME": "/x"}, "/x/gh"},
		{map[string]string{"XDG_CONFIG_HOME": ""}, "/h/.config/gh"},
	} {
		if got := ghEnvSharedConfig(ghEnvSharedLookup(c.env), "/h"); got != c.want {
			t.Errorf("%v: ghEnvSharedConfig = %q, want %q", c.env, got, c.want)
		}
	}
	if got := ghEnvSharedConfig(ghEnvSharedLookup(nil), ""); got != "" {
		t.Errorf("no HOME: ghEnvSharedConfig = %q, want \"\"", got)
	}
}
