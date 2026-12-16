package main

import (
	"slices"
	"testing"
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
