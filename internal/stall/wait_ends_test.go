package stall

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// waitEndsListOf is herdr's agent list holding name in pane w1:p9 with herdr's status.
func waitEndsListOf(name, status string) []byte {
	return []byte(`{"result":{"agents":[{"name":"other","agent_status":"working","pane_id":"w1:p1"},` +
		`{"name":"` + name + `","agent_status":"` + status + `","pane_id":"w1:p9"}]}}`)
}

// If WaitEnds let a wait on a done, closed or retired agent, or one whose story left the board, wait
// on, the wait outlives its agent and polls herdr for nothing; if it ended a wait on a working agent,
// or on a list it could not read, a conductor would lose its watch on a live builder: a row goes red.
func TestWaitEndsOnlyOnceItsAgentIsDoneOrGone(t *testing.T) {
	w := WaitEndsWatch{Name: "s-three", Target: "w1:p9", Story: "s-three"}
	for _, tc := range []struct {
		name       string
		list       []byte
		storyThere bool
		stopped    bool
		want       string
	}{
		{"a working agent", waitEndsListOf("s-three", "working"), true, true, ""},
		{"an agent herdr reads done whose turn is not over", waitEndsListOf("s-three", "done"), true, false, ""},
		{"an agent done with nothing live", waitEndsListOf("s-three", "done"), true, true, "done"},
		{"an agent idle with nothing live", waitEndsListOf("s-three", "idle"), true, true, "idle"},
		{"an agent whose pane is gone", []byte(`{"result":{"agents":[]}}`), true, true,
			"ended: s-three was closed (herdr lists no agent in its pane w1:p9)"},
		{"a retired agent", waitEndsListOf("s-three-done2", "idle"), true, true, "ended: s-three was retired as s-three-done2"},
		{"a pane another agent holds", waitEndsListOf("s-four", "working"), true, true,
			`ended: s-three was closed; its pane w1:p9 now holds "s-four"`},
		{"a working agent whose story left the board", waitEndsListOf("s-three", "working"), false, true,
			"ended: its story s-three has left the board"},
		{"a list herdr did not give", nil, false, true, ""},
		{"a list that is no JSON", []byte("herdr: down"), false, true, ""},
		{"a list with no agents", []byte(`{"result":{}}`), false, true, ""},
	} {
		asked := ""
		got := WaitEnds(w, tc.list, tc.storyThere, func(status string) bool { asked = status; return tc.stopped })
		if got != tc.want {
			t.Errorf("%s: WaitEnds = %q, want %q", tc.name, got, tc.want)
		}
		if asked == "working" {
			t.Errorf("%s: asked whether a working agent's turn stopped", tc.name)
		}
	}
	// An agent with no story is never ended for a story gone from the board.
	if got := WaitEnds(WaitEndsWatch{Name: "cx", Target: "w1:p9"}, waitEndsListOf("cx", "working"), false,
		func(string) bool { return false }); got != "" {
		t.Errorf("an agent with no story: WaitEnds = %q, want \"\"", got)
	}
}

// waitEndsStore is the real store, with the pids in dead read as no longer running, and two seams:
// onEmpty runs once a claim file is made and before its pid is written, as another wait could look
// then, and onBreak runs once a break folder is made.
type waitEndsStore struct {
	store.Files
	dead             map[int]bool
	onEmpty, onBreak func()
}

func (s *waitEndsStore) Alive(pid int) bool { return pid > 0 && !s.dead[pid] }

func (s *waitEndsStore) CreateExclusive(path string, data []byte) error {
	if s.onEmpty == nil {
		return s.Files.CreateExclusive(path, data)
	}
	if err := s.Files.CreateExclusive(path, nil); err != nil {
		return err
	}
	hook := s.onEmpty
	s.onEmpty = nil
	hook()
	return s.Files.WriteFile(path, data)
}

func (s *waitEndsStore) MakeDir(path string) error {
	if err := s.Files.MakeDir(path); err != nil {
		return err
	}
	if hook := s.onBreak; hook != nil {
		s.onBreak = nil
		hook()
	}
	return nil
}

// waitEndsAs is the claimer for pid from pane caller over st, in dir, at the real time now.
func waitEndsAs(st *waitEndsStore, dir, caller string, pid int) WaitEndsClaimer {
	return WaitEndsClaimer{Store: st, Dir: dir, Caller: caller, Pid: pid, Now: time.Now()}
}

// If a second claim on the same agent and pane took it while the first's pid runs, two wait --stall
// loops would poll one agent; if a claim a dead wait left blocked the next, or a claim from another
// pane were refused, or a release dropped another wait's claim, a wait would end with no one waiting:
// each step goes red.
func TestWaitEndsClaimLetsOneWaitRunPerAgentAndPane(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "stall-waits")
	st := &waitEndsStore{dead: map[int]bool{}}
	as := func(caller string, pid int) WaitEndsClaimer { return waitEndsAs(st, dir, caller, pid) }
	if held, err := as("w1:p1", 101).Claim("s-three"); held != 0 || err != nil {
		t.Fatalf("the first claim = %d, %v; want 0, nil", held, err)
	}
	if held, err := as("w1:p1", 202).Claim("s-three"); held != 101 || err != nil {
		t.Errorf("a second claim on the same agent and pane = %d, %v; want 101, nil", held, err)
	}
	if held, err := as("w1:p1", 101).Claim("s-three"); held != 0 || err != nil {
		t.Errorf("the holder's own claim again = %d, %v; want 0, nil", held, err)
	}
	if held, err := as("w2:p3", 303).Claim("s-three"); held != 0 || err != nil {
		t.Errorf("a claim from another pane = %d, %v; want 0, nil", held, err)
	}
	if err := as("w1:p1", 202).Release("s-three"); err != nil {
		t.Fatal(err)
	}
	if held, _ := as("w1:p1", 202).Claim("s-three"); held != 101 {
		t.Errorf("after a release by a pid that did not hold it, a claim = %d; want 101", held)
	}
	st.dead[101] = true
	if held, err := as("w1:p1", 202).Claim("s-three"); held != 0 || err != nil {
		t.Errorf("a claim over one whose pid no longer runs = %d, %v; want 0, nil", held, err)
	}
	if err := as("w1:p1", 202).Release("s-three"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, WaitEndsKey("s-three", "w1:p1"))); !os.IsNotExist(err) {
		t.Errorf("after the holder's release the claim file is still there (%v)", err)
	}
	if got := WaitEndsKey("s-three", ""); got != "s-three@-" {
		t.Errorf("WaitEndsKey with no pane = %q, want s-three@-", got)
	}
	if got := WaitEndsHeldLine("s-three", 101); got != "already waiting: a wait --stall on s-three from this pane already runs as pid 101; act on its line when it ends" {
		t.Errorf("WaitEndsHeldLine = %q", got)
	}
}

// If a claim with no pid written yet read as stale, a second wait starting beside the first would
// remove it and both would run; if two waits that find one stale claim could each remove it, the
// later would remove the earlier's new claim and both would run; if an empty claim or a break a
// killed wait left blocked every wait for good, no wait would run: each case goes red.
func TestWaitEndsClaimAdmitsOneOfTwoWaitsStartingTogether(t *testing.T) {
	key := WaitEndsKey("s-three", "w1:p1")

	dir := filepath.Join(t.TempDir(), "stall-waits")
	st := &waitEndsStore{dead: map[int]bool{}}
	second := 0
	st.onEmpty = func() { second, _ = waitEndsAs(st, dir, "w1:p1", 202).Claim("s-three") }
	if held, err := waitEndsAs(st, dir, "w1:p1", 101).Claim("s-three"); held != 0 || err != nil {
		t.Fatalf("the first of two waits starting together = %d, %v; want 0, nil", held, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, key)); second != WaitEndsStarting || string(got) != "101\n" {
		t.Errorf("a claim made as another's file was still empty = %d, the file holds %q; want %d and 101", second, got, WaitEndsStarting)
	}

	dir = filepath.Join(t.TempDir(), "stall-waits")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key), []byte("99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st = &waitEndsStore{dead: map[int]bool{99: true}}
	st.onBreak = func() { second, _ = waitEndsAs(st, dir, "w1:p1", 202).Claim("s-three") }
	if held, err := waitEndsAs(st, dir, "w1:p1", 101).Claim("s-three"); held != 0 || err != nil {
		t.Fatalf("the wait that broke a stale claim = %d, %v; want 0, nil", held, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, key)); second != WaitEndsStarting || string(got) != "101\n" {
		t.Errorf("a claim made while another broke the stale one = %d, the file holds %q; want %d and 101", second, got, WaitEndsStarting)
	}

	// An old empty claim another wait removed and made again, its pid not yet written, as this wait
	// took the break: the new empty claim is not removed.
	dir = filepath.Join(t.TempDir(), "stall-waits")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	claim := filepath.Join(dir, key)
	if err := os.WriteFile(claim, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * WaitEndsGrace)
	if err := os.Chtimes(claim, old, old); err != nil {
		t.Fatal(err)
	}
	st = &waitEndsStore{dead: map[int]bool{}}
	st.onBreak = func() {
		if err := os.Remove(claim); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(claim, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	held, err := waitEndsAs(st, dir, "w1:p1", 101).Claim("s-three")
	if _, serr := os.Stat(claim); held != WaitEndsStarting || err != nil || serr != nil {
		t.Errorf("a claim that met another wait's new empty claim under its break = %d, %v, the claim %v; want %d, nil, still there",
			held, err, serr, WaitEndsStarting)
	}

	// Left by killed waits: an empty claim and a break, each past WaitEndsGrace.
	dir = filepath.Join(t.TempDir(), "stall-waits")
	if err := os.MkdirAll(filepath.Join(dir, key+waitEndsBreak), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, key), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	st = &waitEndsStore{dead: map[int]bool{}}
	later := waitEndsAs(st, dir, "w1:p1", 101)
	later.Now = later.Now.Add(2 * WaitEndsGrace)
	if held, err := later.Claim("s-three"); held != 0 || err != nil {
		t.Errorf("a claim over an empty claim and a break a killed wait left = %d, %v; want 0, nil", held, err)
	}
}
