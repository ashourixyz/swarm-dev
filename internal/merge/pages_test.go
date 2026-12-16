package merge

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// pagesAnswer is the stub code host's answer for every call: one page with one check run.
const pagesAnswer = `{"total_count": 1, "check_runs": [{"name": "build"}]}` + "\n"

// stubHost is a code host that answers every gh call with pagesAnswer and records each call's argv.
type stubHost struct{ calls [][]string }

func (h *stubHost) gh(args ...string) (string, error) {
	h.calls = append(h.calls, slices.Clone(args))
	return pagesAnswer, nil
}

// checkRuns is an accept for pagesAnswer's shape: the objects under check_runs.
func checkRuns(s string) ([]*Object, error) {
	v, err := Loads(s)
	if err != nil {
		return nil, err
	}
	page, ok := v.(*Object)
	if !ok {
		return nil, errors.New("not an object")
	}
	list, _ := page.Get("check_runs")
	runs, _ := list.([]any)
	var out []*Object
	for _, r := range runs {
		o, ok := r.(*Object)
		if !ok {
			return nil, errors.New("not an object")
		}
		out = append(out, o)
	}
	return out, nil
}

// readPagesTwice sets the call's environment to dir and secs, "" leaving a setting unset, builds the
// cache from it as the wiring will, and reads pollKeyRows[0]'s path twice. It gives the stub's calls.
func readPagesTwice(t *testing.T, dir, secs string) [][]string {
	t.Helper()
	for name, v := range map[string]string{pollCacheVar: dir, pollSecondsVar: secs, pollAgeVar: ""} {
		t.Setenv(name, v)
		if v == "" {
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	on := newPollOn(Deps{Store: store.Files{}, Getenv: os.Getenv, Pid: lockPid, Sleep: func(time.Duration) { t.Error("a read with no other reader paused") }})
	host := &stubHost{}
	src := pageSource{gh: host.gh, on: on}
	path := pollKeyRows[0].argv[2]
	for i := 1; i <= 2; i++ {
		runs, err := pagesThrough(t.Context(), src, path, checkRuns)
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if len(runs) != 1 || Dumps(runs[0]) != `{"name": "build"}` {
			t.Errorf("read %d gave %d runs, %v; want the one run the stub answered", i, len(runs), runs)
		}
	}
	return host.calls
}

// If pagesThrough read gh without the cache, the second read in the same max age would call gh again;
// if its form were other than the Python ci_gate's (another argv, or a filter), the entry would sit under a
// key Python's pages never reads: this goes red. pollKeyRows[0]'s sum is the key python3 gave for
// pages' argv on this path.
func TestPagesThroughTheCacheCallsGhOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "poll-cache")
	calls := readPagesTwice(t, dir, "60")
	want := [][]string{{"api", "--paginate", pollKeyRows[0].argv[2]}}
	if !slices.EqualFunc(calls, want, slices.Equal[[]string]) {
		t.Errorf("the code host saw %q; want one call, %q", calls, want)
	}
	if got := names(t, dir); !slices.Equal(got, []string{pollKeyRows[0].sum + pollEntry}) {
		t.Errorf("%s holds %q; want only the entry Python's pages reads, %s", dir, got, pollKeyRows[0].sum+pollEntry)
	}
}

// If pagesThrough cached with the cache off, as the Python ci_gate's pages does not when SWARM_POLL_CACHE is
// unset or SWARM_POLL_CACHE_SECONDS is 0, a caller that asked for a fresh read would get a kept one:
// this goes red.
func TestPagesWithTheCacheOffCallsGhEachRead(t *testing.T) {
	for _, c := range []struct {
		name      string
		dir, secs string
	}{
		{"no folder", "", "60"},
		{"no max age", "folder", ""},
		{"a max age of 0", "folder", "0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := ""
			if c.dir != "" {
				dir = filepath.Join(t.TempDir(), c.dir)
			}
			calls := readPagesTwice(t, dir, c.secs)
			if len(calls) != 2 {
				t.Errorf("the code host saw %d calls, %q; want 2, one per read", len(calls), calls)
			}
			if dir != "" {
				if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("stat %s = %v; want no folder, as an off cache makes none", dir, err)
				}
			}
		})
	}
}
