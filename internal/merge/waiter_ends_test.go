package merge

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// waiterNow is the tests' stopped clock; waiterURL is the PR they wait on.
var waiterNow = time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)

const waiterURL = "https://github.com/o/r/pull/7"

// waiterStore is the real store with two seams: which pids run, and a hook that runs before each
// removal, for another merge that acts between a look and a removal.
type waiterStore struct {
	store.Files
	alive        map[int]bool
	beforeRemove func(path string)
}

func (s *waiterStore) Alive(pid int) bool { return s.alive[pid] }

func (s *waiterStore) Remove(path string) error {
	if hook := s.beforeRemove; hook != nil {
		s.beforeRemove = nil
		hook(path)
	}
	return s.Files.Remove(path)
}

// waiterHost answers every gh call with result, and counts the calls.
type waiterHost struct {
	result iface.GhResult
	calls  [][]string
}

func (h *waiterHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	return h.result
}

// waiterState is a gh pr view that read the PR in state.
func waiterState(state string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(`{"state":"` + state + `"}` + "\n")}
}

// waiterRig is a Waiter over a fresh folder, at waiterNow, with the real limit.
func waiterRig(t *testing.T, alive ...int) (Waiter, *waiterStore, *waiterHost) {
	t.Helper()
	st := &waiterStore{alive: map[int]bool{}}
	for _, p := range alive {
		st.alive[p] = true
	}
	h := &waiterHost{result: waiterState("OPEN")}
	return Waiter{Store: st, Host: h, Now: func() time.Time { return waiterNow }, Pause: func(time.Duration) {}, Dir: t.TempDir(), Limit: WaitLimit}, st, h
}

func waiterCheck(w Waiter, since time.Time) string {
	return w.WaiterCheck(context.Background(), WaiterPR{Repo: "o/r", N: 7}, since.Unix(), true)
}

// If someone drops the merged arm, a merge waiting on a PR that merged elsewhere keeps waiting: red.
func TestWaiterCheckEndsOnAMergedPR(t *testing.T) {
	w, _, h := waiterRig(t)
	h.result = waiterState("MERGED")
	want := "merged already merged: " + waiterURL + " merged while this run waited, by another swarm.sh merge or by hand; this run merged nothing"
	if got := waiterCheck(w, waiterNow.Add(-time.Minute)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if want := "pr view 7 --repo o/r --json state"; len(h.calls) != 1 || strings.Join(h.calls[0], " ") != want {
		t.Fatalf("gh calls %q, want one: %s", h.calls, want)
	}
}

// If someone drops the closed arm, a merge waiting on a closed PR keeps waiting: red.
func TestWaiterCheckEndsOnAClosedPR(t *testing.T) {
	w, _, h := waiterRig(t)
	h.result = waiterState("CLOSED")
	want := "closed " + waiterURL + " is CLOSED, not open: it closed while this run waited; nothing was merged"
	if got := waiterCheck(w, waiterNow.Add(-time.Minute)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// If someone drops the limit, a wait that has gone on for hours never ends: red.
func TestWaiterCheckEndsPastTheLimit(t *testing.T) {
	w, _, _ := waiterRig(t)
	want := "limit timed out: this run has waited on " + waiterURL + " for 4h0m5s, past merge's limit of 4h0m0s on the whole wait; nothing was merged: run this swarm.sh merge again"
	if got := waiterCheck(w, waiterNow.Add(-WaitLimit-5*time.Second)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// A read that fails reads as open, so the limit still ends the wait.
	w.Host = &waiterHost{result: iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502")}}
	if got := waiterCheck(w, waiterNow.Add(-WaitLimit-5*time.Second)); got != want {
		t.Fatalf("a failed read: got %q, want %q", got, want)
	}
}

// If the limit counted from anything but the start, or the open arm said nothing, the queue's wait
// would get the wrong time: red.
func TestWaiterCheckOpenGivesTheSecondsLeft(t *testing.T) {
	w, _, h := waiterRig(t)
	if got, want := waiterCheck(w, waiterNow.Add(-10*time.Minute)), "on 13800"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	h.result = iface.GhResult{Exit: -1, CutShort: true}
	if got, want := waiterCheck(w, waiterNow.Add(-10*time.Minute)), "on 13800"; got != want {
		t.Fatalf("a read cut short: got %q, want %q", got, want)
	}
	// Without a read, only the clock: a PR that merged reads as open, and the limit still counts.
	h.result = waiterState("MERGED")
	h.calls = nil
	if got, want := w.WaiterCheck(context.Background(), WaiterPR{Repo: "o/r", N: 7}, waiterNow.Add(-10*time.Minute).Unix(), false), "on 13800"; got != want || len(h.calls) != 0 {
		t.Fatalf("no read: got %q with %d gh calls, want %q with none", got, len(h.calls), want)
	}
	// With no start known, there is no limit to pass.
	h.result = waiterState("OPEN")
	if got := w.WaiterCheck(context.Background(), WaiterPR{Repo: "o/r", N: 7}, -1, true); got != "on -" {
		t.Fatalf("no start: got %q, want %q", got, "on -")
	}
}

// If someone drops the claim, a second merge of the same PR waits beside the first: red.
func TestWaiterClaimASecondMergeEndsAtOnceNamingTheFirst(t *testing.T) {
	w, _, _ := waiterRig(t, 100, 200)
	first := WaiterPR{Repo: "o/r", N: 7, Pid: 100}
	got, err := w.WaiterClaim(first, "merge  --board\t"+waiterURL)
	if err != nil || got != "claimed "+strconv.FormatInt(waiterNow.Unix(), 10) {
		t.Fatalf("first claim: got %q, %v", got, err)
	}
	// GitHub's names are not case-sensitive: O/R is the same PR.
	got, err = w.WaiterClaim(WaiterPR{Repo: "O/R", N: 7, Pid: 200}, "merge "+waiterURL)
	want := "held another swarm.sh merge already waits on https://github.com/O/R/pull/7 (pid 100, swarm.sh merge --board " + waiterURL +
		", since 2026-12-10T01:00:00Z): this run did nothing, and that one says how the merge ends"
	if err != nil || got != want {
		t.Fatalf("second claim: got %q, %v, want %q", got, err, want)
	}
	// Another PR is claimed beside it.
	if got, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 8, Pid: 200}, "merge"); err != nil || !strings.HasPrefix(got, WaiterClaimed+" ") {
		t.Fatalf("another PR: got %q, %v", got, err)
	}
}

// If a claim its merge left were never taken over, that PR could never be merged again: red.
func TestWaiterClaimTakesOverALeftClaim(t *testing.T) {
	w, st, _ := waiterRig(t, 200)
	if _, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 100}, "merge"); err != nil {
		t.Fatal(err)
	}
	got, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 200}, "merge")
	if err != nil || !strings.HasPrefix(got, WaiterClaimed+" ") {
		t.Fatalf("pid 100 no longer runs: got %q, %v", got, err)
	}
	if data, _ := os.ReadFile(filepath.Join(w.Dir, "o", "r", "7")); !strings.HasPrefix(string(data), "200 ") {
		t.Fatalf("the claim holds %q, want pid 200's", data)
	}
	// One whose pid runs but is far past the limit is taken over too: the pid is most likely reused.
	st.alive[300] = true
	w.Now = func() time.Time { return waiterNow.Add(WaitLimit + waiterStaleAfter) }
	if got, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 300}, "merge"); err != nil || !strings.HasPrefix(got, WaiterClaimed+" ") {
		t.Fatalf("a claim past its limit: got %q, %v", got, err)
	}
}

// If the takeover of a left claim were not serialized, two merges that found it at once would both
// claim the PR: the second's removal would take the first's fresh claim. Red when the .clear goes.
func TestWaiterClaimTwoTakeoversAtOnceClaimOnce(t *testing.T) {
	w, st, _ := waiterRig(t, 100, 200)
	// The real clock: a .clear's age is read against its file's own time.
	w.Now = time.Now
	if _, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 50}, "merge"); err != nil {
		t.Fatal(err)
	}
	// Pid 50 no longer runs. As pid 100 is about to remove its claim, pid 200 tries to claim too.
	var second string
	var secondErr error
	st.beforeRemove = func(string) {
		second, secondErr = w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 200}, "merge")
	}
	first, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 100}, "merge")
	claimed := 0
	for _, got := range []string{first, second} {
		if strings.HasPrefix(got, WaiterClaimed+" ") {
			claimed++
		}
	}
	if claimed != 1 {
		t.Fatalf("pid 100 got %q (%v), pid 200 got %q (%v): want one claim", first, err, second, secondErr)
	}
	data, _ := os.ReadFile(filepath.Join(w.Dir, "o", "r", "7"))
	if want := "100 "; strings.HasPrefix(first, WaiterClaimed) && !strings.HasPrefix(string(data), want) {
		t.Fatalf("the claim holds %q, want pid 100's", data)
	}
}

// If a repo of .. parts were taken, a claim could land outside its folder, and a takeover could remove
// a file there: red when the check goes.
func TestWaiterClaimRefusesARepoOutsideItsFolder(t *testing.T) {
	w, _, _ := waiterRig(t)
	for _, repo := range []string{"../..", "o/..", "./r", "o"} {
		if got, err := w.WaiterClaim(WaiterPR{Repo: repo, N: 7, Pid: 100}, "merge"); err == nil {
			t.Fatalf("repo %q: got %q, want an error", repo, got)
		}
		if err := w.WaiterRelease(WaiterPR{Repo: repo, N: 7, Pid: 100}); err == nil {
			t.Fatalf("repo %q: release gave no error", repo)
		}
	}
}

// If release removed another's claim, a merge that ends would let a second in beside a live one: red.
func TestWaiterReleaseRemovesOnlyItsOwn(t *testing.T) {
	w, _, _ := waiterRig(t, 100)
	file := filepath.Join(w.Dir, "o", "r", "7")
	if _, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 100}, "merge"); err != nil {
		t.Fatal(err)
	}
	if err := w.WaiterRelease(WaiterPR{Repo: "o/r", N: 7, Pid: 200}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("another's release removed the claim: %v", err)
	}
	// While a takeover holds the .clear, release removes nothing: the takeover may be putting a new claim in place.
	if err := os.Mkdir(file+waiterClear, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.WaiterRelease(WaiterPR{Repo: "o/r", N: 7, Pid: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("a release during a takeover removed the claim: %v", err)
	}
	if err := os.Remove(file + waiterClear); err != nil {
		t.Fatal(err)
	}
	if err := w.WaiterRelease(WaiterPR{Repo: "o/r", N: 7, Pid: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("its own release left the claim: %v", err)
	}
}

// If Waiting stopped reading the claim's liveness, wait --lead would hide a dropped PR behind a dead
// merge's claim, or name one a live merge still waits on: red either way.
func TestWaitingReadsTheClaimAsAMergeDoes(t *testing.T) {
	w, st, _ := waiterRig(t, 42)
	p := WaiterPR{Repo: "O/R", N: 7}
	if got, err := w.Waiting(p); err != nil || got {
		t.Fatalf("no claim: Waiting = %v, %v; want false, nil", got, err)
	}
	if _, err := w.WaiterClaim(WaiterPR{Repo: "o/r", N: 7, Pid: 42}, "swarm.sh merge "+waiterURL); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Waiting(p); err != nil || !got {
		t.Fatalf("a live merge's claim: Waiting = %v, %v; want true, nil", got, err)
	}
	st.alive[42] = false
	if got, err := w.Waiting(p); err != nil || got {
		t.Fatalf("a dead merge's claim: Waiting = %v, %v; want false, nil", got, err)
	}
}
