package next

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
)

// stepCacheCallers is how many callers ask for the step at once in TestStepCacheTenCallersShareOneRun.
const stepCacheCallers = 10

// stepCacheWorkTakes is how long the shared run's work takes: long enough that every caller asks
// while it works.
const stepCacheWorkTakes = 300 * time.Millisecond

// stepCacheProject makes a project with a .swarm folder and a board holding one story, and gives a
// StepCache over it on the real clock.
func stepCacheProject(t *testing.T) (StepCache, string) {
	t.Helper()
	root := t.TempDir()
	story := filepath.Join(root, "docs", "stories", "s.md")
	for _, d := range []string{filepath.Join(root, ".swarm"), filepath.Dir(story)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stepCacheWrite(t, story, "status: ready\n")
	return StepCache{
		Store: store.Files{}, Now: clock.Real, Sleep: clock.Sleep, Pid: os.Getpid(),
		Project: root, Board: root + "/docs", Env: []string{"HERDR_ENV=1"},
		Broke: func(dir string, _ int, _ string) { t.Errorf("broke %s, which a live run holds", dir) },
	}, story
}

func stepCacheWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stepCacheCounted is work that counts its runs and prints "step <n>" for the nth.
func stepCacheCounted(runs *atomic.Int32, takes time.Duration) StepWork {
	return func() ([]byte, int) {
		n := runs.Add(1)
		time.Sleep(takes)
		return []byte("step " + strconv.Itoa(int(n)) + "\nwhy\n"), 0
	}
}

// If the lock goes, or a waiter stops reading the answer the run it waited for kept, each of the ten
// callers runs the step's work itself, as 47 _step runs did at once on one board.
func TestStepCacheTenCallersShareOneRun(t *testing.T) {
	s, _ := stepCacheProject(t)
	var runs atomic.Int32
	work := stepCacheCounted(&runs, stepCacheWorkTakes)
	outs := make([]string, stepCacheCallers)
	codes := make([]int, stepCacheCallers)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := range stepCacheCallers {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			out, code := s.Step(work)
			outs[i], codes[i] = string(out), code
		}()
	}
	start.Done()
	done.Wait()
	if n := runs.Load(); n != 1 {
		t.Errorf("ten callers at once ran the work %d times, want 1", n)
	}
	for i := range stepCacheCallers {
		if outs[i] != "step 1\nwhy\n" || codes[i] != 0 {
			t.Errorf("caller %d got %q, exit %d, want the one run's \"step 1\\nwhy\\n\", exit 0", i, outs[i], codes[i])
		}
	}
	if _, err := os.Stat(s.Project + stepCacheLock); !os.IsNotExist(err) {
		t.Errorf("the lock is still there after every caller ended: %v", err)
	}
}

// If the board drops out of the key, a story changed between two calls still gets the answer worked
// out before the change. The call between them, with nothing changed, shows the answer is kept.
func TestStepCacheStoryChangeGetsFreshAnswer(t *testing.T) {
	s, story := stepCacheProject(t)
	var runs atomic.Int32
	work := stepCacheCounted(&runs, 0)
	steps := []string{}
	call := func() {
		out, code := s.Step(work)
		if code != 0 {
			t.Fatalf("exit %d", code)
		}
		steps = append(steps, string(out))
	}
	call()
	call()
	stepCacheWrite(t, story, "status: done\n")
	call()
	want := []string{"step 1\nwhy\n", "step 1\nwhy\n", "step 2\nwhy\n"}
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("call %d (first, again unchanged, after the story changed) got %q, want %q", i+1, steps[i], want[i])
		}
	}
}

// If the age check goes, an answer is shared for ever while herdr's agents and the gh caches move;
// if a failed run's answer is kept, the next caller gets that failure without a run of its own.
func TestStepCacheKeepsOnlyAFreshGoodAnswer(t *testing.T) {
	s, _ := stepCacheProject(t)
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	var runs atomic.Int32
	failing := func() ([]byte, int) { runs.Add(1); return []byte("half\n"), 1 }
	if out, code := s.Step(failing); string(out) != "half\n" || code != 1 {
		t.Fatalf("a failed run gave %q, exit %d, want its own output and exit 1", out, code)
	}
	work := stepCacheCounted(&runs, 0)
	if out, _ := s.Step(work); string(out) != "step 2\nwhy\n" {
		t.Errorf("after a failed run the next call got %q, want a run of its own, \"step 2\\nwhy\\n\"", out)
	}
	now = now.Add(StepCacheTTL - time.Nanosecond)
	if out, _ := s.Step(work); string(out) != "step 2\nwhy\n" {
		t.Errorf("just inside the window the call got %q, want the kept \"step 2\\nwhy\\n\"", out)
	}
	now = now.Add(time.Nanosecond)
	if out, _ := s.Step(work); string(out) != "step 3\nwhy\n" {
		t.Errorf("once the window had passed the call got %q, want a fresh run, \"step 3\\nwhy\\n\"", out)
	}
}
