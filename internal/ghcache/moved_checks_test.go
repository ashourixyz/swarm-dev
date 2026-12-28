package ghcache_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// movedChecksGh is the gh stub of the check moved here from tests/flow_test.sh, and good, an answer
// that is cached.
const movedChecksGh = `#!/bin/sh
case "$1" in
  good) printf '{"t": 1}' ;;
  json) printf '{"t": "\377"}' ;;
  502) printf 'HTTP 502 \377' >&2; exit 1 ;;
  *) printf 'caf\303\251 \377' ;;
esac
`

// movedChecksASCII is v as Python's ascii() prints it: None for nil, or a string in quotes, each
// character past ASCII escaped.
func movedChecksASCII(v any) string {
	s, ok := v.(string)
	if !ok {
		return map[bool]string{true: "None", false: fmt.Sprintf("%#v", v)}[v == nil]
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return "'" + b.String() + "'"
}

// From flow_test.sh: gh's output is UTF-8 whatever the locale, a log's byte that is not UTF-8 is
// U+FFFD, a JSON answer's makes it no JSON and is not cached, and one on a failed call's stderr keeps
// gh's error. If a JSON answer were read as a log is, it would be cached; if a failed call dropped a
// stderr it could not decode, the 502 would go. The good answer shows the cache writes where it looks.
func TestMovedChecksGhOutputIsUTF8(t *testing.T) {
	bin, cache := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(movedChecksGh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LC_ALL", "C")
	t.Setenv("SWARM_SLEEP_SCALE", "0")
	g := &report.GH{Host: gh.Host{}}
	c := ghcache.Cache{Store: store.Files{}, Dir: &cache}
	cached := func(call string) (any, bool) {
		v, err := c.Cached(ghcache.Key{Repo: "o/r", Name: "j"},
			func() any { return g.Call(report.GHSeconds, report.JSON, call) }, func(any) bool { return true }, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = os.Stat(filepath.Join(cache, "o--r", "j.json"))
		return v, err == nil
	}

	log := movedChecksASCII(g.Call(report.GHSeconds, report.Text, "log"))
	v, kept := cached("json")
	json := fmt.Sprintf("%s %s %s", movedChecksASCII(v), g.Error, map[bool]string{true: "True", false: "False"}[kept])
	failed := movedChecksASCII(g.Call(report.GHSeconds, report.JSON, "502"))
	got := log + "\n" + json + "\n" + failed + " " + movedChecksASCII(g.Error)
	if want := `'caf\xe9 \ufffd'
None gh json: an answer that is not JSON False
None 'gh 502: HTTP 502 \ufffd'`; got != want {
		t.Errorf("gh's log, JSON and failed answers:\n%s\nwant\n%s", got, want)
	}
	if v, kept := cached("good"); v == nil || !kept {
		t.Errorf("a JSON answer: %#v, cached %v; want it cached", v, kept)
	}
}
