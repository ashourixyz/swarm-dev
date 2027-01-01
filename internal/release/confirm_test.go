package release

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// confirmJSON holds Confirmed's cases, each recorded from bin/lib/merge.sh's release_confirmed and its
// helpers under bash 3.2: release_confirmed, release_files, release_left, release_on_base and
// release_compare cut from merge.sh, the real json helper, BINARY_NAME_RE and the RELEASE_ constants,
// with gh, within and sleep stood in for and SECONDS read from a fake clock that gh's reads and sleep
// move on. Each case gives what build.sh --list printed (null for no build.sh) and gh's answers for
// each path, in order, the last repeated; want is the exit (ok), RELEASE_UNMET with SWARM_HOME as
// <home>, each gh call with the bound within got, and each sleep.
const confirmJSON = "testdata/confirm.json"

// confirmHomeMark stands for SWARM_HOME in a recorded RELEASE_UNMET.
const confirmHomeMark = "<home>"

// confirmStart is the fake clock's start.
var confirmStart = time.Unix(1_000, 0)

type confirmGh struct {
	Stdout string `json:"stdout"`
	Exit   int    `json:"exit"`
	Takes  int    `json:"takes"` // the seconds the read moves the clock on
}

type confirmCall struct {
	Bound int      `json:"bound"`
	Args  []string `json:"args"`
}

type confirmWant struct {
	OK     bool          `json:"ok"`
	Unmet  string        `json:"unmet"`
	Calls  []confirmCall `json:"calls"`
	Sleeps []float64     `json:"sleeps"`
}

type confirmCase struct {
	Name    string                 `json:"name"`
	Repo    string                 `json:"repo"`
	Merge   string                 `json:"merge"`
	Version string                 `json:"version"`
	Base    string                 `json:"base"`
	Exact   string                 `json:"exact"`
	Wait    string                 `json:"wait"`
	Poll    string                 `json:"poll"`
	Build   *confirmGh             `json:"build"`
	Gh      map[string][]confirmGh `json:"gh"`
	Want    *confirmWant           `json:"want"`
}

// confirmRun is one run's fake clock, gh and sleep, and what each was asked.
type confirmRun struct {
	now    time.Time
	gh     map[string][]confirmGh
	asked  map[string]int
	calls  []confirmCall
	sleeps []float64
}

// Run answers a read with the path's next answer, the last one again once they run out, or an exit 1
// with nothing for a path with none, as a 404 with no body. It keeps the read's bound in whole seconds.
func (r *confirmRun) Run(ctx context.Context, args ...string) iface.GhResult {
	bound := -1
	if dl, ok := ctx.Deadline(); ok {
		bound = int(time.Until(dl).Round(time.Second) / time.Second)
	}
	r.calls = append(r.calls, confirmCall{Bound: bound, Args: slices.Clone(args)})
	answers := r.gh[args[len(args)-1]]
	if len(answers) == 0 {
		return iface.GhResult{Exit: 1}
	}
	a := answers[min(r.asked[args[len(args)-1]], len(answers)-1)]
	r.asked[args[len(args)-1]]++
	r.now = r.now.Add(time.Duration(a.Takes) * time.Second)
	return iface.GhResult{Stdout: []byte(a.Stdout), Exit: a.Exit}
}

func (r *confirmRun) sleep(d time.Duration) {
	r.sleeps = append(r.sleeps, d.Seconds())
	r.now = r.now.Add(d)
}

// confirmIn is c's input with its build.sh under home, written there when c has one.
func confirmIn(t *testing.T, c confirmCase, home string, run *confirmRun) ConfirmIn {
	t.Helper()
	build := filepath.Join(home, "scripts", "build.sh")
	if c.Build != nil {
		if err := os.MkdirAll(filepath.Dir(build), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(build, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ConfirmIn{
		Repo: c.Repo, Merge: c.Merge, Version: c.Version, Base: c.Base, Exact: c.Exact,
		Wait: c.Wait, Poll: c.Poll, Sleep: run.sleep, Build: build,
		List: func() (string, bool) { return c.Build.Stdout, c.Build.Exit == 0 },
	}
}

func confirmDeps(run *confirmRun) Deps {
	return Deps{Host: run, Store: store.Files{}, Clock: func() time.Time { return run.now }}
}

// TestConfirmed runs each recorded case through Confirmed and checks its answer, its gh reads with
// their bounds, and its sleeps against the bash's. It goes red when a draft or prerelease ahead of
// the tag is taken, when a read past the deadline gets less than the floor, when the exact commit is
// ignored, when a tag's commit is judged again before it moves or not again after gh could not tell,
// and when a --list rule or why moves.
func TestConfirmed(t *testing.T) {
	b, err := os.ReadFile(confirmJSON)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Cases []confirmCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatalf("%s: %v", confirmJSON, err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s has no cases", confirmJSON)
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Want == nil {
				t.Fatalf("%s: case %q has no recorded want", confirmJSON, c.Name)
			}
			home := t.TempDir()
			run := &confirmRun{now: confirmStart, gh: c.Gh, asked: map[string]int{}}
			unmet, ok, err := confirmDeps(run).Confirmed(confirmIn(t, c, home, run))
			if err != nil {
				t.Fatalf("Confirmed failed: %v", err)
			}
			got := strings.ReplaceAll(unmet.String(), home, confirmHomeMark)
			if ok != c.Want.OK || got != c.Want.Unmet {
				t.Errorf("got ok %v, unmet %q; want %v, %q", ok, got, c.Want.OK, c.Want.Unmet)
			}
			if !slices.EqualFunc(run.calls, c.Want.Calls, func(a, b confirmCall) bool {
				return a.Bound == b.Bound && slices.Equal(a.Args, b.Args)
			}) {
				t.Errorf("gh reads:\n got %v\nwant %v", run.calls, c.Want.Calls)
			}
			if !slices.Equal(run.sleeps, c.Want.Sleeps) {
				t.Errorf("sleeps: got %v, want %v", run.sleeps, c.Want.Sleeps)
			}
		})
	}
}

// TestConfirmedRaw checks the wait and poll values bash's $(( )) and sleep cannot read, which the
// recorded cases cannot hold, as the bash dies on them or polls with no pause: the wait fails before
// any read, and the poll at the first pause, after one poll's reads; a poll that is never slept is
// never read.
func TestConfirmedRaw(t *testing.T) {
	const m = "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d"
	list := "asset\tx/y\tswarm-x\nchecksums\tSUMS\tsha256\n"
	tag := `{"object": {"sha": "` + m + `"}}`
	done := map[string][]confirmGh{
		"repos/o/r/git/ref/tags/v1.0.0":      {{Stdout: tag}},
		"repos/o/r/releases/tags/v1.0.0":     {{Stdout: `{"draft": false, "assets": [{"name": "swarm-x", "state": "uploaded"}, {"name": "SUMS", "state": "uploaded"}]}`}},
		"repos/o/r/git/ref/heads/prerelease": {{Stdout: tag}},
	}
	for _, tc := range []struct {
		name, wait, poll string
		gh               map[string][]confirmGh
		ok               bool
		reads            int
		err              string
	}{
		{"a wait with a point", "1.5", "5", done, false, 0, `the release wait "1.5" is not a whole number of seconds`},
		{"a wait with a leading 0", "010", "5", done, false, 0, `the release wait "010" is not a whole number of seconds`},
		{"a negative wait", "-5", "5", done, false, 0, `the release wait "-5" is not a whole number of seconds`},
		{"a wait too long for a Duration", "99999999999", "5", done, false, 0, "99999999999 seconds is too long"},
		{"a poll that is a word", "60", "abc", nil, false, 1, `the release poll "abc" is not a number of seconds`},
		{"a poll with a unit", "60", "5m", nil, false, 1, `the release poll "5m" is not a number of seconds`},
		{"a poll never slept", "60", "abc", done, true, 3, ""},
		{"a poll with a fraction", "1", ".5", nil, false, 3, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := &confirmRun{now: confirmStart, gh: tc.gh, asked: map[string]int{}}
			c := confirmCase{Repo: "o/r", Merge: m, Version: "1.0.0", Base: "main", Wait: tc.wait, Poll: tc.poll,
				Build: &confirmGh{Stdout: list}}
			_, ok, err := confirmDeps(run).Confirmed(confirmIn(t, c, t.TempDir(), run))
			if got := ""; err != nil {
				got = err.Error()
				if got != tc.err {
					t.Errorf("got error %q; want %q", got, tc.err)
				}
			} else if tc.err != "" {
				t.Errorf("got no error; want %q", tc.err)
			}
			if ok != tc.ok || len(run.calls) != tc.reads {
				t.Errorf("got ok %v after %d reads; want %v after %d", ok, len(run.calls), tc.ok, tc.reads)
			}
		})
	}
}

// If Files dropped the licences line, a release with no licences file, or one still uploading, would count
// as done, and merge --release would update the plugin onto it: this goes red.
func TestConfirmedLicences(t *testing.T) {
	const m = "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d"
	tag := `{"object": {"sha": "` + m + `"}}`
	for _, tc := range []struct {
		name, asset string // asset is the licences file's in the release, after the two others
		ok          bool
	}{
		{"uploaded", `, {"name": "LICENCES", "state": "uploaded"}`, true},
		{"missing", "", false},
		{"not uploaded", `, {"name": "LICENCES", "state": "starter"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := &confirmRun{now: confirmStart, asked: map[string]int{}, gh: map[string][]confirmGh{
				"repos/o/r/git/ref/tags/v1.0.0": {{Stdout: tag}},
				"repos/o/r/releases/tags/v1.0.0": {{Stdout: `{"draft": false, "assets": [{"name": "swarm-x", "state": "uploaded"},
					{"name": "SUMS", "state": "uploaded"}` + tc.asset + `]}`}},
				"repos/o/r/git/ref/heads/prerelease": {{Stdout: tag}},
			}}
			c := confirmCase{Repo: "o/r", Merge: m, Version: "1.0.0", Base: "main", Wait: "0", Poll: "5",
				Build: &confirmGh{Stdout: "asset\tx/y\tswarm-x\nchecksums\tSUMS\tsha256\nlicences\tLICENCES\nsigner\tx.yml\n"}}
			unmet, ok, err := confirmDeps(run).Confirmed(confirmIn(t, c, t.TempDir(), run))
			if err != nil {
				t.Fatal(err)
			}
			if ok != tc.ok || !ok && unmet.String() != "files LICENCES" {
				t.Errorf("got ok %v, unmet %q; want ok %v, and the licences file unmet when not ok", ok, unmet, tc.ok)
			}
		})
	}
}
