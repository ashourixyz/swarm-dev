package main

// These tests cover next's queued: lines (next_queued.go) on next_arms_test.go's report fixture, whose gh
// stub answers for o/svc. The wire's plugin root holds no swarm.sh, so a read that started bash would fail.

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// nextQueuedWire is nextAgentsWire with the settings the queued: lines read, and what it says on stderr.
func nextQueuedWire(t *testing.T, seconds string) (nextArmsFx, []string, *nextWire, *bytes.Buffer) {
	t.Helper()
	errs := &bytes.Buffer{}
	t.Setenv("SWARM_REPORT_CACHE_SECONDS", "0")
	fx, names, _, w := nextAgentsWire(t, seconds, errs)
	w.c.frame.agentKinds = "code docs chore"
	w.c.frame.settings = []setting{{key: queueMinutesKey, value: "10"}, {key: watchPollKey, value: "60"}}
	return fx, names, w, errs
}

// nextQueuedRe is a queued: line for PR #<n> of story <slug> at head <sha>, any minutes green, for conductor.
func nextQueuedRe(n, slug, sha, conductor string) *regexp.Regexp {
	return regexp.MustCompile(`^queued: o/svc #` + n + ` story/` + slug + ` green [0-9]+m with no review on ` + sha + ` \(` + conductor + `\)$`) // loose-match: ok test fixture values
}

// If next loses an epic's or the backlog's queued: line, gives one conductor another's, names a PR whose
// head its conductor was told of or a review agent has read, or drops the conductor's name, this goes red.
func TestNextQueuedLines(t *testing.T) {
	fx, names, w, errs := nextQueuedWire(t, "120")
	got := w.conductorsQueued()
	want := []*regexp.Regexp{nextQueuedRe("3", "s1", "h1", "conduct-e1"), nextQueuedRe("5", "b1", "h5", names[2])}
	if len(got) != len(want) || !want[0].MatchString(got[0]) || !want[1].MatchString(got[1]) {
		t.Errorf("queued lines %q; want one matching each of %v (stderr %q)", got, want, errs)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/state/watch-seen", "queued h1\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/b1.md", "---\nstatus: review\nkind: lead\n---\n")
	if got := w.conductorsQueued(); len(got) != 0 {
		t.Errorf("queued lines %q for a head its conductor was sent and a lead's story; want none", got)
	}
}

// If a gh read the deadline cut gave no not checked: line, or was not named in the skip file, or next
// waited for it, this goes red: gh sleeps far past the deadline. The three cases cut the origin's read,
// then the PR list's, then the check of how long a head has been green.
func TestNextQueuedDeadline(t *testing.T) {
	for _, c := range []struct{ sleep, line, skip string }{
		{"repo view", "not checked: proj's open PRs waiting for a review (gh repo view cut at 2 s) (conduct-e1)", "gh repo view"},
		{"pr list", "not checked: o/svc's open PRs waiting for a review (gh pr list cut at 2 s) (conduct-e1)", "gh pr list"},
		{"api", "not checked: whether o/svc #3 story/s1 waits for a review (ci_gate age cut at 2 s) (conduct-e1)", "ci_gate age"},
	} {
		t.Run(c.sleep, func(t *testing.T) {
			fx, _, w, _ := nextQueuedWire(t, "120")
			closeTestWrite(t, fx.root+"/bin/gh", strings.Replace(nextArmsGh, `[ ! -e "$NEXT_ARMS_ROOT/gh.sleep" ] ||`, `case "$*" in "`+c.sleep+`"*) ;; *) false ;; esac &&`, 1))
			w.agentList()
			w.window.Seconds = 2 // what the lines say; the window itself is wider, so a loaded machine reaches the read
			w.window.End = strconv.FormatFloat(float64(time.Now().Add(5*time.Second).UnixMilli())/1000, 'f', 3, 64)
			began := time.Now()
			got := w.conductorsQueued()
			if took := time.Since(began); took >= nextArmsGhSleep*time.Second {
				t.Errorf("the queued read took %v, past gh's sleep: its read was not cut", took)
			}
			if !slices.Contains(got, c.line) {
				t.Errorf("queued lines %q; want %q", got, c.line)
			}
			if names := strings.Split(nextAgentsSkipped(t, w), "\n"); !slices.Contains(names, c.skip) {
				t.Errorf("skip file names %q; want %q", names, c.skip)
			}
			if n, err := w.cuts(); err != nil || n == 0 {
				t.Errorf("cuts %d, %v; want the cut counted, so no conductor starts", n, err)
			}
		})
	}
}

// If the round of reads waited past the report's deadline for a slow list, every repo's lines would be
// late, or lost at the grace's end: this goes red. The list outlives the deadline by nextQueuedSlow, and its
// answer is kept once it comes.
func TestNextQueuedPrefetchDeadline(t *testing.T) {
	const nextQueuedSlow = 8 // seconds
	fx, _, w, errs := nextQueuedWire(t, "120")
	t.Setenv(nextCacheEnv, "90")
	t.Setenv(runMainEnv, "1") // the detached copy is this test binary, and must run as the command
	t.Setenv("NEXT_ARMS_GH_SLEEP", strconv.Itoa(nextQueuedSlow))
	closeTestWrite(t, fx.root+"/bin/gh", strings.Replace(nextArmsGh, `[ ! -e "$NEXT_ARMS_ROOT/gh.sleep" ] ||`, `case "$*" in "pr list"*) ;; *) false ;; esac &&`, 1))
	redScanKeep(w.c, "https://github.com/o/svc", "o/svc")
	w.window.Seconds = 2
	w.window.End = strconv.FormatFloat(float64(time.Now().Add(2*time.Second).UnixMilli())/1000, 'f', 3, 64)
	began := time.Now()
	got := nextQueuedLines(w, w.c, []string{"conduct-e1"})[0]
	if took := time.Since(began); took >= nextQueuedSlow*time.Second {
		t.Errorf("the queued read took %v: the round of reads waited for the slow list", took)
	}
	if line := "not checked: o/svc's open PRs waiting for a review (gh pr list cut at 2 s)"; !slices.Contains(got, line) {
		t.Errorf("queued lines %q; want %q (stderr %q)", got, line, errs)
	}
	dir, age, on := w.reportCache()
	for range 60 { // the read runs on in a copy of its own, and must end before the test's folder goes
		if _, ok := w.kept(dir, age, nextQueuedList("o/svc")); ok || !on {
			break
		}
		time.Sleep(time.Second)
	}
	if _, ok := w.kept(dir, age, nextQueuedList("o/svc")); !ok {
		t.Error("the slow list's answer was not kept")
	}
}

// If a repo gh cannot name or list, or a conductor whose epic is gone, stopped the other lines or went
// unsaid, this goes red.
func TestNextQueuedFailedReads(t *testing.T) {
	for _, c := range []struct{ fails, want string }{
		{"repo view", "warning: no GitHub origin for PROJ, so its PRs waiting for a review are unknown"},
		{"pr list", "warning: gh cannot list o/svc's open PRs, so which of them wait for a review is unknown"},
	} {
		fx, _, w, errs := nextQueuedWire(t, "120")
		closeTestWrite(t, fx.root+"/bin/gh", strings.Replace(nextArmsGh, `case "$*" in`, `case "$*" in "`+c.fails+`"*) echo "gh: HTTP 502" >&2; exit 1 ;;`, 1))
		if got := w.conductorsQueued(); len(got) != 0 {
			t.Errorf("%s fails: queued lines %q; want none", c.fails, got)
		}
		if want := strings.ReplaceAll(c.want, "PROJ", fx.proj); !strings.Contains(errs.String(), want+"\n") {
			t.Errorf("%s fails: stderr %q; want %q", c.fails, errs, want)
		}
		// gh's own line comes through for the list alone, as bash gave it.
		if said := strings.Contains(errs.String(), "gh: HTTP 502\n"); said != (c.fails == "pr list") {
			t.Errorf("%s fails: stderr %q; gh's own line there %v", c.fails, errs, said)
		}
	}
	fx, names, w, errs := nextQueuedWire(t, "120")
	if err := os.Remove(fx.proj + "/docs/epics/e1.md"); err != nil {
		t.Fatal(err)
	}
	got := nextQueuedLines(w, w.c, []string{"conduct-e1", names[2]})
	if len(got[0]) != 0 || len(got[1]) != 1 || !strings.Contains(errs.String(), "swarm: watch: no epic "+fx.proj+"/docs/epics/e1.md\n") {
		t.Errorf("a conductor with no epic: lines %q, stderr %q; want its why, and the backlog's line", got, errs)
	}
}

// If the round of reads asked for another PR list than the lines do, or none, each next would read every
// repo twice or one after another: this goes red. It names the reads for a repo whose name is not kept,
// then for one whose name is.
func TestNextQueuedPrefetchRead(t *testing.T) {
	fx, _, w, _ := nextQueuedWire(t, "120")
	q := nextQueued{w: w, c: w.c}
	view := append([]string{"gh"}, redScanView("https://github.com/o/svc")...)
	want := append(append(view, "--then", "gh"), nextQueuedList("{}")...)
	if got := q.prefetchRead("proj"); !slices.Equal(got, want) {
		t.Errorf("an unnamed repo's reads %q; want %q", got, want)
	}
	redScanKeep(w.c, "https://github.com/o/svc", "o/svc")
	if got, want := q.prefetchRead("proj"), append([]string{"gh"}, nextQueuedList("o/svc")...); !slices.Equal(got, want) {
		t.Errorf("a named repo's read %q; want %q", got, want)
	}
	// By REST the list's path holds the repo, which a chained read cannot fill in, so an unnamed repo's is its name alone.
	nextArmsWrite(t, fx.proj+"/.swarm/gh-rate", openPRsRestSpent)
	page, _ := nextQueuedOpen(nil, "o/svc").FirstPage()
	if got, want := q.prefetchRead("proj"), append([]string{"gh"}, page...); !slices.Equal(got, want) {
		t.Errorf("a named repo's read by REST %q; want %q", got, want)
	}
	nextArmsRun(t, fx, "git", "remote", "set-url", "origin", "https://github.com/o/new")
	if got, want := q.prefetchRead("proj"), append([]string{"gh"}, redScanView("https://github.com/o/new")...); !slices.Equal(got, want) {
		t.Errorf("an unnamed repo's reads by REST %q; want %q", got, want)
	}
	nextArmsRun(t, fx, "git", "remote", "remove", "origin")
	if got := q.prefetchRead("proj"); got != nil {
		t.Errorf("a repo with no origin: reads %q; want none", got)
	}
}
