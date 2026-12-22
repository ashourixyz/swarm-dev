package merge

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of these tests are python3's: the Python ci_gate's main_ci on the same gh answers, with time.time
// and time.sleep on a clock that only the sleep moves (the PR shows the harness and its output).

const (
	waitSHA  = "1234567890abcdef1234567890abcdef12345678"
	waitFlow = ".github/workflows/ci.yml"
	waitJob1 = "https://github.com/o/r/actions/runs/555/job/1"
)

// The lines that set main's poll and its cap (the binary's merge, cmd/swarm/merge.go) and its wait
// (bin/lib/merge.sh's MERGE_CI_SECONDS, which the frame hands the binary), as merge hands them to
// ci_gate main.
var (
	mergePoll    = regexp.MustCompile(`(?m)^\tmergePoll +=\s*([0-9]+)\b`)
	mergePollMax = regexp.MustCompile(`(?m)^\tmergePollMax +=\s*([0-9]+)\b`)
	mergeSeconds = regexp.MustCompile(`(?m)^MERGE_CI_SECONDS=([0-9]+)\b`)
)

// mergeSetting is the whole number the line re finds in sh sets.
func mergeSetting(t *testing.T, sh []byte, re *regexp.Regexp) int {
	t.Helper()
	m := re.FindSubmatch(sh)
	if m == nil {
		t.Fatalf("no line %s", re)
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// budgetHost is the gh of the budget test: base main requires no check, ci.yml is expected, and its
// push run stays in progress for the whole wait. A second run, late.yml's, starts once the clock
// reaches late. Each read of the runs notes when it came.
type budgetHost struct {
	t     *testing.T
	clock *testClock
	late  time.Time
	mu    sync.Mutex
	calls []string
	reads []time.Time
}

func (h *budgetHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	path := args[len(args)-1]
	h.calls = append(h.calls, path)
	run := func(id int, name, status string) string {
		return fmt.Sprintf(`{"id": %d, "name": %q, "path": ".github/workflows/%s.yml", "head_sha": %q, "event": "push", `+
			`"status": %q, "conclusion": null, "html_url": "https://github.com/o/r/actions/runs/%d"}`, id, name, name, waitSHA, status, id)
	}
	switch {
	case strings.Contains(path, "/rules/branches/"):
		return answered("[]")
	case strings.HasSuffix(path, "/protection"):
		return failed(1, "gh: Branch not protected (HTTP 404)")
	case strings.Contains(path, "/contents/.github/workflows?"):
		return answered(`[{"type": "file", "name": "ci.yml", "path": "` + waitFlow + `"}]`)
	case strings.Contains(path, "/contents/"+waitFlow+"?"):
		return answered("on:\n  push:\n    branches: [main]\n")
	case strings.Contains(path, "/pulls/7/files?"):
		return answered(`[{"filename": "src/a.go"}]`)
	case strings.Contains(path, "/actions/runs?"):
		now := h.clock.now()
		h.reads = append(h.reads, now)
		runs := []string{run(1, "ci", "in_progress")}
		if !now.Before(h.late) {
			runs = append(runs, run(2, "late", "queued"))
		}
		return answered(fmt.Sprintf(`{"total_count": %d, "workflow_runs": [%s]}`, len(runs), strings.Join(runs, ", ")))
	case strings.Contains(path, "/check-runs?"):
		return answered(`{"total_count": 0, "check_runs": []}`)
	case strings.Contains(path, "/status?"):
		return answered(`{"total_count": 0, "statuses": []}`)
	}
	h.t.Errorf("gh ran %q, which the budget test does not answer", args)
	return failed(1, "no answer")
}

// mainSetup is how many gh calls main makes before its first read here: the base's rules and its
// protection, then the workflow listing, ci.yml and the PR's files.
const mainSetup = 5

// runMain runs `main o/r <waitSHA> main 7 1 <secs> <poll> 0 <cap>` in-process through CIGate, with no
// poll cache and no records folder.
func runMain(t *testing.T, host iface.CodeHost, clock *testClock, secs, poll, cap int) printed {
	t.Helper()
	t.Setenv(pollCacheVar, "")
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: clock.now, Sleep: clock.sleep}
	code := CIGate(d, []string{"main", "o/r", waitSHA, "main", "7", "1", strconv.Itoa(secs), strconv.Itoa(poll), "0", strconv.Itoa(cap)})
	return printed{code, stdout.String(), stderr.String()}
}

// With merge's own poll, cap and wait, and CI pending for the whole wait, main must end in a
// timeout, back off while nothing changes, and come back to the poll once something does. If the
// reads stopped backing off, it would make more than half the calls a fixed poll makes; if the gap
// stopped growing to the cap, or overshot it; if a new run did not bring the next read back a poll
// later; or if a read made more than its three calls: this goes red.
func TestMainWaitBacksOffInsideTheBudget(t *testing.T) {
	sh, err := os.ReadFile(filepath.Join("..", "..", "bin", "lib", "merge.sh"))
	if err != nil {
		t.Fatal(err)
	}
	wire, err := os.ReadFile(filepath.Join("..", "..", "cmd", "swarm", "merge.go"))
	if err != nil {
		t.Fatal(err)
	}
	poll, cap, span := mergeSetting(t, wire, mergePoll), mergeSetting(t, wire, mergePollMax), mergeSetting(t, sh, mergeSeconds)
	start := time.Unix(1_800_000_000, 0)
	clock := &testClock{at: start}
	host := &budgetHost{t: t, clock: clock, late: start.Add(time.Duration(span) * time.Second / 2)}
	got := runMain(t, host, clock, span, poll, cap)
	if got.code != ciTimeout || !strings.HasPrefix(got.stdout, "timeout (") || got.stderr != "" {
		t.Fatalf("CI pending for %d s: %+v; want exit %d, a timeout line and no stderr", span, got, ciTimeout)
	}
	reads, calls := len(host.reads), len(host.calls)-mainSetup
	if fixed := 3 * (span/poll + 1); calls*2 > fixed {
		t.Errorf("made %d calls; want at most half the %d a fixed %d s poll makes over %d s", calls, fixed, poll, span)
	}
	if calls != 3*reads || reads <= 2 {
		t.Errorf("made %d calls in %d reads; want three a read, and more than two reads", calls, reads)
	}
	var gaps []time.Duration
	for i := 1; i < reads; i++ {
		gaps = append(gaps, host.reads[i].Sub(host.reads[i-1]))
	}
	first := slices.IndexFunc(host.reads, func(at time.Time) bool { return !at.Before(host.late) })
	if first < 1 || first >= len(gaps) {
		t.Fatalf("the first read of the late run is read %d of %d; want one with a read before and after it", first, reads)
	}
	if most := slices.Max(gaps[:first]); most != time.Duration(cap)*time.Second {
		t.Errorf("with nothing changing, the longest gap was %v; want the cap, %d s", most, cap)
	}
	if after := gaps[first]; after != time.Duration(poll)*time.Second {
		t.Errorf("once a run started, the next read came %v later; want the poll, %d s", after, poll)
	}
}

// mainRerunRun is run 555's first attempt, as the Actions runs API lists it with status and
// conclusion.
func mainRerunRun(status, conclusion string) iface.GhResult {
	return answered(`{"total_count": 1, "workflow_runs": [{"id": 555, "name": "CI", "path": "` + waitFlow + `", "head_sha": "` + waitSHA +
		`", "event": "push", "status": "` + status + `", "conclusion": ` + conclusion + `, "run_attempt": 1, "html_url": "https://github.com/o/r/actions/runs/555"}]}`)
}

// mainRerunAnswers are gh's answers while run 555's rerun never shows: base main requires test, no
// workflow is expected, and the test check of run 555 is red. The first read sees run 555 still going,
// and every later one its first attempt finished red, as the rerun never starts a second.
func mainRerunAnswers() []recorded {
	commit := "repos/o/r/commits/" + waitSHA
	runs := []string{"api", "--paginate", "repos/o/r/actions/runs?head_sha=" + waitSHA + "&per_page=100"}
	return []recorded{
		{args: []string{"api", "--paginate", "repos/o/r/rules/branches/main?per_page=100"},
			result: answered(`[{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "test"}]}}]`)},
		{args: []string{"api", "repos/o/r/branches/main/protection"}, result: failed(1, "gh: Branch not protected (HTTP 404)")},
		{args: []string{"api", "repos/o/r/contents/.github/workflows?ref=" + waitSHA}, result: failed(1, "gh: Not Found (HTTP 404)")},
		{args: runs, result: mainRerunRun("in_progress", "null")},
		{args: runs, result: mainRerunRun("completed", `"failure"`)},
		{args: []string{"api", "--paginate", commit + "/check-runs?per_page=100"},
			result: answered(`{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "` + waitJob1 +
				`", "completed_at": "2026-12-08T10:00:00Z"}]}`)},
		{args: []string{"api", "--paginate", commit + "/status?per_page=100"}, result: answered(`{"total_count": 0, "statuses": []}`)},
		{args: []string{"run", "rerun", "555", "--failed", "--repo", "o/r"}, result: answered("")},
	}
}

// A red whose rerun outlasts the wait is red, with a note that the rerun is under way. The red is held
// while its run finishes, the rerun starts 10 s in and gives a fresh wait of the full 15 s, and the
// sleep before the last read is cut to the 5 s left. If the timeout dropped the reds a rerun has not
// cleared, it would print a timeout line and exit 2; if a rerun stopped renewing the wait, the clock
// would run out a read sooner; if the sleep overshot the end, or a read whose runs are as before did
// not double the gap: this goes red.
func TestMainWaitRedWhoseRerunOutlastsTheWait(t *testing.T) {
	clock := &testClock{at: time.Unix(1_800_000_000, 0)}
	host := &seqHost{t: t, answers: mainRerunAnswers()}
	got := runMain(t, host, clock, 15, 10, 60)
	want := printed{ciRed, "red test (failure) " + waitJob1 + "\nnote: A rerun of run 555's failed jobs is under way\n", ""}
	if got != want {
		t.Errorf("a rerun that never shows: %+v; want %+v", got, want)
	}
	if want := []time.Duration{10 * time.Second, 10 * time.Second, 5 * time.Second}; !slices.Equal(clock.sleeps, want) {
		t.Errorf("slept %v; want %v: a poll, a poll once the run finished, then the 5 s left", clock.sleeps, want)
	}
	read := []string{"runs", "check-runs", "status"}
	wantCalls := slices.Concat([]string{"rules", "protection", "workflows"}, read, read, []string{"rerun"}, read, read)
	if got := callKinds(host.calls); !slices.Equal(got, wantCalls) {
		t.Errorf("gh calls %v; want %v", got, wantCalls)
	}
}

// callKinds names each of calls by the part of its path that tells main's reads apart.
func callKinds(calls [][]string) []string {
	var out []string
	for _, c := range calls {
		path := c[len(c)-1]
		switch {
		case c[0] == "run":
			out = append(out, "rerun")
		case strings.Contains(path, "/rules/"):
			out = append(out, "rules")
		case strings.HasSuffix(path, "/protection"):
			out = append(out, "protection")
		case strings.Contains(path, "/contents/"):
			out = append(out, "workflows")
		case strings.Contains(path, "/actions/runs?"):
			out = append(out, "runs")
		case strings.Contains(path, "/check-runs?"):
			out = append(out, "check-runs")
		case strings.Contains(path, "/status?"):
			out = append(out, "status")
		default:
			out = append(out, Repr(c))
		}
	}
	return out
}
