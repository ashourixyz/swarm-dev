package merge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// cmdPid is the pid the command form under test writes in a lock it takes.
const cmdPid = 27182

// cmdHost is a code host that gives one answer to every run, records each run's arguments, and runs
// during, if set, inside each run.
type cmdHost struct {
	t      *testing.T
	answer iface.GhResult
	calls  [][]string
	during func()
}

func (h *cmdHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); ok {
		h.t.Errorf("gh %q ran under a deadline; the Python poll cache's run has none", args)
	}
	h.calls = append(h.calls, args)
	if h.during != nil {
		h.during()
	}
	return h.answer
}

// streams records each write to stdout or stderr that is not empty, in order, as "out <text>" or
// "err <text>", so a test sees which stream came first.
type streams struct{ writes []string }

type tagged struct {
	s   *streams
	tag string
}

func (w tagged) Write(p []byte) (int, error) {
	if len(p) > 0 {
		w.s.writes = append(w.s.writes, w.tag+" "+string(p))
	}
	return len(p), nil
}

// cmdRig is the command form over a cmdHost, the real store and a cache folder that does not yet
// exist. Its pause fails the test: no run here waits on another reader's lock.
type cmdRig struct {
	host *cmdHost
	out  *streams
	dir  string
	d    PollCmd
}

func newCmdRig(t *testing.T, answer iface.GhResult) *cmdRig {
	t.Helper()
	r := &cmdRig{host: &cmdHost{t: t, answer: answer}, out: &streams{}, dir: filepath.Join(t.TempDir(), "poll-cache")}
	r.d = PollCmd{
		Host: r.host, Store: store.Files{}, Pid: cmdPid,
		Pause:  func(time.Duration) { t.Errorf("a run paused for another reader's lock; none holds one") },
		Stdout: tagged{r.out, "out"}, Stderr: tagged{r.out, "err"},
	}
	return r
}

// run is one call of the command form with max age age and gh's arguments args, and what it wrote.
func (r *cmdRig) run(age string, args ...string) (int, []string) {
	r.out.writes = nil
	code := PollCache(r.d, append([]string{r.dir, age, "--", "gh"}, args...))
	return code, r.out.writes
}

// entries is the names of the entries in the rig's folder, sorted.
func (r *cmdRig) entries(t *testing.T) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(r.dir, "*"+pollEntry))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// If the command form took arguments the Python poll cache refuses, or ran a command other than gh, which the
// code host cannot run, a caller's typo would read gh or the cache instead of failing; if it wrote its
// usage anywhere but stderr, or exited with another code, the caller would read the line as gh's
// answer: this goes red.
func TestPollCacheRefusesBadUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"d", "5", "--"},
		{"", "5", "--", "gh", "api", "x"},
		{"d", "5", "-", "gh", "api", "x"},
		{"d", "", "--", "gh", "api", "x"},
		{"d", "1.5", "--", "gh", "api", "x"},
		{"d", "-1", "--", "gh", "api", "x"},
		{"d", "+5", "--", "gh", "api", "x"},
		{"d", "٥", "--", "gh", "api", "x"},
		{"d", "99999999999999999999", "--", "gh", "api", "x"},
		{"d", "5", "--", "python3", "-c", "print(1)"},
		{"d", "5", "--", "/usr/bin/gh", "api", "x"},
	} {
		r := newCmdRig(t, iface.GhResult{})
		if code := PollCache(r.d, args); code != 2 || !slices.Equal(r.out.writes, []string{"err " + pollUsage + "\n"}) {
			t.Errorf("PollCache(%q) = %d, wrote %q; want 2 and only the usage line on stderr", args, code, r.out.writes)
		}
		if len(r.host.calls) != 0 {
			t.Errorf("PollCache(%q) ran gh %q; want no run", args, r.host.calls)
		}
	}
	if pollUsage != "usage: _poll-cache <dir> <max-age seconds> -- gh <args...>" {
		t.Errorf("pollUsage = %q, want the entry's own usage line", pollUsage)
	}
}

// If an exit-0 run's stderr were dropped, or written after its stdout, or a kept read replayed it; if
// the form ran gh with "gh" again as its first argument, under a bound, or with a lock that did not
// hold the process's pid; or if a second call read gh again where the first kept its answer, the
// form would differ from the Python poll cache's: this goes red.
func TestPollCacheKeepsAnExit0Run(t *testing.T) {
	r := newCmdRig(t, iface.GhResult{Stdout: []byte("out\n"), Stderr: []byte("note\n")})
	lock := filepath.Join(r.dir, pollKey(pollForm([]string{"gh", "api", "x"}, ""))+pollLock)
	r.host.during = func() {
		if got, err := os.ReadFile(lock); err != nil || string(got) != strconv.Itoa(cmdPid) {
			t.Errorf("during the read, the lock %s holds %q, %v; want the pid %d", lock, got, err, cmdPid)
		}
	}
	code, writes := r.run("60", "api", "x")
	if want := []string{"err note\n", "out out\n"}; code != 0 || !slices.Equal(writes, want) {
		t.Errorf("a fresh read = %d, wrote %q; want 0, %q", code, writes, want)
	}
	if want := [][]string{{"api", "x"}}; !slices.EqualFunc(r.host.calls, want, slices.Equal[[]string]) {
		t.Errorf("gh ran with %q, want %q", r.host.calls, want)
	}
	code, writes = r.run("60", "api", "x")
	if want := []string{"out out\n"}; code != 0 || !slices.Equal(writes, want) {
		t.Errorf("a kept read = %d, wrote %q; want 0, %q and no stderr", code, writes, want)
	}
	if len(r.host.calls) != 1 {
		t.Errorf("gh ran %d times for two reads within the max age; want 1", len(r.host.calls))
	}
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lock %s is left after the reads (%v); want it released", lock, err)
	}
}

// If a failed run were kept, the next reader would take a failure for gh's answer; if its stdout and
// stderr came in the other order, or its code were not gh's (a signal's 128 + n, 127 for a gh that
// cannot start), watch would say another error: this goes red. Each case runs twice, and gh runs
// both times.
func TestPollCachePassesOnAFailureAndKeepsNothing(t *testing.T) {
	notFound := fmt.Errorf("exec: %q: %w", "gh", errors.New("executable file not found in $PATH"))
	for _, c := range []struct {
		name   string
		answer iface.GhResult
		code   int
		writes []string
	}{
		{"exit 3", iface.GhResult{Stdout: []byte("{\"message\":\"Forbidden\"}\n"), Stderr: []byte("gh: Forbidden (HTTP 403)\n"), Exit: 3},
			3, []string{"out {\"message\":\"Forbidden\"}\n", "err gh: Forbidden (HTTP 403)\n"}},
		{"killed by TERM", iface.GhResult{Stdout: []byte("partial\n"), Stderr: []byte("dying\n"), Exit: -1, Signal: 15},
			143, []string{"out partial\n", "err dying\n"}},
		{"no gh on PATH", iface.GhResult{Exit: -1, NoStart: notFound},
			127, []string{"err poll_cache: gh: executable file not found in $PATH\n"}},
	} {
		r := newCmdRig(t, c.answer)
		for i := 1; i <= 2; i++ {
			if code, writes := r.run("60", "api", "x"); code != c.code || !slices.Equal(writes, c.writes) {
				t.Errorf("%s, run %d = %d, wrote %q; want %d, %q", c.name, i, code, writes, c.code, c.writes)
			}
		}
		if len(r.host.calls) != 2 {
			t.Errorf("%s: gh ran %d times for two reads; want 2, as a failure is not kept", c.name, len(r.host.calls))
		}
		if got := r.entries(t); len(got) != 0 {
			t.Errorf("%s: the folder holds %q; want no entry", c.name, got)
		}
	}
}

// pyBytesOut is the out field the Python poll cache's command form kept for a gh that printed
// "\xffok\xed\xb2\x80\xc3(\n": run by hand with Python 3.14.7 on 2026-12-04, through a stub gh, with
// the form [["gh", "api", "x"], ""]. Each byte that is not part of a UTF-8 character is its
// surrogateescape surrogate, an encoded surrogate (\xed\xb2\x80) among them.
const pyBytesOut = `"\udcffok\udced\udcb2\udc80\udcc3(\n"`

// If a fresh read decoded gh's bytes some other way than surrogateescape, the entry would not be
// Python's; if a kept read wrote its surrogates as UTF-8, or a fresh one turned a raw \xed\xb2\x80
// into one byte, the output would not be gh's bytes; if Python's entry were misread, a Go reader would
// print other bytes than a Python one: this goes red.
func TestPollCacheKeepsEveryByte(t *testing.T) {
	raw := "\xffok\xed\xb2\x80\xc3(\n"
	r := newCmdRig(t, iface.GhResult{Stdout: []byte(raw)})
	for i, what := range []string{"a fresh read", "a kept read"} {
		if code, writes := r.run("60", "api", "x"); code != 0 || !slices.Equal(writes, []string{"out " + raw}) {
			t.Errorf("%s = %d, wrote %q; want 0, %q", what, code, writes, "out "+raw)
		}
		if i == 0 {
			got := r.entries(t)
			if len(got) != 1 {
				t.Fatalf("the folder holds %q after a fresh read; want one entry", got)
			}
			data, err := os.ReadFile(got[0])
			if err != nil || !strings.HasSuffix(string(data), `, "out": `+pyBytesOut+`}`) {
				t.Errorf("the entry is %s, %v; want its out to be Python's %s", data, err, pyBytesOut)
			}
		}
	}
	if len(r.host.calls) != 1 {
		t.Errorf("gh ran %d times; want 1", len(r.host.calls))
	}

	py := newCmdRig(t, iface.GhResult{Exit: 1})
	form := pollForm([]string{"gh", "api", "x"}, "")
	entry := `{"form": ` + form + `, "at": ` + strconv.FormatInt(time.Now().Unix(), 10) + `, "out": ` + pyBytesOut + `}`
	if err := os.MkdirAll(py.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(py.dir, pollKey(form)+pollEntry), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, writes := py.run("60", "api", "x"); code != 0 || !slices.Equal(writes, []string{"out " + raw}) || len(py.host.calls) != 0 {
		t.Errorf("a read of Python's entry = %d, wrote %q, ran gh %q; want 0, %q, no run", code, writes, py.host.calls, "out "+raw)
	}
}

// If a max age of 0 kept a read, or made the folder, a caller that turned the cache off would still
// share reads: this goes red.
func TestPollCacheAgeZeroKeepsNothing(t *testing.T) {
	r := newCmdRig(t, iface.GhResult{Stdout: []byte("out\n")})
	for i := 1; i <= 2; i++ {
		if code, writes := r.run("0", "api", "x"); code != 0 || !slices.Equal(writes, []string{"out out\n"}) {
			t.Errorf("run %d with max age 0 = %d, wrote %q; want 0, %q", i, code, writes, "out out\n")
		}
	}
	if len(r.host.calls) != 2 {
		t.Errorf("gh ran %d times for two reads with max age 0; want 2", len(r.host.calls))
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("max age 0 left %s (%v); want no folder made", r.dir, err)
	}
}
