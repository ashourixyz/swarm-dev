package main

import (
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
)

// The variables wait-pr and watch hand gh and the poll cache, as bash's wait_pr and queued_line set
// them (bin/lib/merge.sh), and the wait-pr and watch entries (wait_pr.go, watch.go) through ghEnvHosts
// and ghEnvPollGetenv. They live here, in the wiring, so no rules package names them: bin/gh-shim/gh
// reads the first two, and the poll cache the other three.
const (
	ghEnvEtag        = "SWARM_GH_ETAG"            // the file that makes gh-shim's REST reads conditional
	ghEnvRate        = "SWARM_GH_RATE"            // the file gh-shim leaves the REST budget in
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
