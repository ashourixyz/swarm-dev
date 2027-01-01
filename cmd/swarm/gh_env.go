package main

import (
	"cmp"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/redscaresu/swarm-dev/cmd/ghshim/shim"
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/watch"
)

// The variables wait-pr and watch hand gh and the poll cache, as bash's wait_pr and queued_line set
// them (bin/lib/merge.sh), and the wait-pr and watch entries (wait_pr.go, watch.go) through ghEnvHosts
// and ghEnvPollGetenv. They live in the wiring, so no rules package names them. The first two are the
// gh shim's, which reads them (cmd/ghshim/shim names them, so the lean ghshim binary has them too), and
// the poll cache reads the other three.
const (
	ghEnvEtag        = shim.EnvEtag               // the folder that makes the gh shim's REST reads conditional
	ghEnvRate        = shim.EnvRate               // the file the gh shim leaves the REST budget in
	ghEnvPollCache   = "SWARM_POLL_CACHE"         // the poll cache's folder; "" is off
	ghEnvPollSeconds = "SWARM_POLL_CACHE_SECONDS" // the oldest entry a reader takes, in whole seconds; 0 is off
	ghEnvPollAge     = "SWARM_POLL_CACHE_AGE"     // the file a reader that took an entry writes its age to
)

// ghEnvHosts gives wait-pr's and watch's two gh hosts for project: plain, whose replies leave the
// REST budget in .swarm/gh-rate, as GH_RATE is, and conditional, whose REST reads are conditional on
// .swarm/gh-etag too, as WATCH_ETAG and wait_pr's env SWARM_GH_ETAG make them. Each is a gh.Host with
// only Env set: the caller sets Dir and Group.
func ghEnvHosts(project string) (plain, conditional gh.Host) {
	swarm := filepath.Join(project, ".swarm")
	rate := ghEnvRate + "=" + filepath.Join(swarm, "gh-rate")
	plain = gh.Host{Env: []string{rate}}
	conditional = gh.Host{Env: []string{rate, ghEnvEtag + "=" + filepath.Join(swarm, "gh-etag")}}
	return plain, conditional
}

// ghEnvConditional is host with its REST reads conditional, as ghEnvHosts' second one's are. A host that
// is no gh.Host, a test's stand-in, is given as it is.
func ghEnvConditional(host iface.CodeHost, project string) iface.CodeHost {
	h, ok := host.(gh.Host)
	if !ok {
		return host
	}
	_, conditional := ghEnvHosts(project)
	h.Env = append(slices.Clone(h.Env), conditional.Env...)
	return h
}

// ghEnvPollGetenv is getenv with the poll cache's names set for one read, the overlay merge.Deps
// passes on as Getenv: the cache on at project's .swarm/poll-cache with entries up to seconds old
// when seconds is above 0, and off (no folder, 0) otherwise, as queued_line sets them; ageFile, when
// not "", names the age note, as wait_pr's WAIT_PR_TMP.age does. Every other name is getenv's.
func ghEnvPollGetenv(getenv func(string) string, project string, seconds int, ageFile string) func(string) string {
	set := map[string]string{ghEnvPollCache: "", ghEnvPollSeconds: "0"}
	if seconds > 0 {
		set[ghEnvPollCache] = filepath.Join(project, ".swarm", "poll-cache")
		set[ghEnvPollSeconds] = strconv.Itoa(seconds)
	}
	if ageFile != "" {
		set[ghEnvPollAge] = ageFile
	}
	return func(key string) string {
		if v, ok := set[key]; ok {
			return v
		}
		return getenv(key)
	}
}

// The machine-wide poll cache's root, and the mode each of its levels must have, as the workflow-file
// cache's folder must (internal/merge/wfcache.go): only its owner may read, write or list it.
const (
	ghEnvSharedCache = "SWARM_SHARED_CACHE" // unset is $HOME/.swarm/poll-cache; "" is off
	ghEnvSharedMode  = 0o700
)

// ghEnvSharedTokens are the variables whose token gh reads in place of hosts.yml's login, so with one
// set the login is the token's, which no file names.
var ghEnvSharedTokens = []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}

// ghEnvShared gives the machine-wide poll cache's folder for this gh host, login and config folder
// (watch.SharedDir), made private, or "" for none. Its root is ghEnvSharedCache, or $HOME/.swarm/poll-cache
// when that is unset, making $HOME/.swarm when it is missing; set empty, it is off. It gives "" while a
// token variable is set and not empty, reading only whether it is. The host is GH_HOST, else github.com,
// and hosts.yml is read from gh's config folder (ghEnvSharedConfig), resolved to its physical path,
// which names the folder too: a relative GH_CONFIG_DIR read from two folders is two config folders, and
// one that does not resolve gives "". It starts no process. Each level
// from root down is made at 0700 when missing, and must be a folder, not a symlink, at 0700 and the
// caller's own, or it gives "". $HOME/.swarm may be at any mode, but must be a folder, not a symlink,
// and the caller's own too, as a symlink's owner says nothing of its target's.
func ghEnvShared(lookup lookupEnv, st iface.OwnerStore) string {
	for _, name := range ghEnvSharedTokens {
		if v, _ := lookup(name); v != "" {
			return ""
		}
	}
	home, _ := lookup("HOME")
	root, set := lookup(ghEnvSharedCache)
	if !set && home != "" {
		root = filepath.Join(home, ".swarm", "poll-cache")
	}
	config := ghEnvSharedConfig(lookup, home)
	if root == "" || config == "" {
		return ""
	}
	config, err := st.RealPath(config)
	if err != nil {
		return ""
	}
	hosts, err := st.ReadFile(filepath.Join(config, "hosts.yml"))
	if err != nil {
		return ""
	}
	host, _ := lookup("GH_HOST")
	dir := watch.SharedDir(root, cmp.Or(host, "github.com"), config, hosts)
	if dir == "" || !set && !ghEnvSharedLevel(st, filepath.Join(home, ".swarm"), false) {
		return ""
	}
	for _, level := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir), dir} {
		if !ghEnvSharedLevel(st, level, true) {
			return ""
		}
	}
	return dir
}

// ghEnvSharedConfig is gh's config folder, in gh's own order: GH_CONFIG_DIR, else $XDG_CONFIG_HOME/gh,
// else $HOME/.config/gh, each taken when not empty; "" when all three are.
func ghEnvSharedConfig(lookup lookupEnv, home string) string {
	if dir, _ := lookup("GH_CONFIG_DIR"); dir != "" {
		return dir
	}
	if xdg, _ := lookup("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "gh")
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "gh")
}

// ghEnvSharedLevel reports whether path is a folder the caller owns, not a symlink, making it with
// MakePrivateDir when nothing is there; with private set it must be at ghEnvSharedMode too. A folder
// already there keeps its mode, so $HOME/.swarm, which also holds what an older make test left there,
// is never set.
func ghEnvSharedLevel(st iface.OwnerStore, path string, private bool) bool {
	info, err := st.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if st.MakePrivateDir(path) != nil {
			return false
		}
		info, err = st.Lstat(path)
	}
	if err != nil || !info.IsDir() || private && info.Mode().Perm() != ghEnvSharedMode {
		return false
	}
	own, err := st.Owned(path)
	return err == nil && own
}
