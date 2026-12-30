package herdr

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// If Sleep paused through time.Sleep, or changed its arg (a 0.600 read as a number and printed back
// as 0.6), the stub sleep that the wait tests put on PATH (cmd/swarm/moved_wait_test.go) would log no
// pause, or another one, and could not steer it.
func TestSleepRunsSleepFromPathWithArg(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	stub(t, "sleep", `printf '%s\n' "$*" >> "`+log+`"`)
	for _, arg := range []string{"20", "0.600"} {
		if err := (Runner{}).Sleep(context.Background(), arg); err != nil {
			t.Errorf("Sleep(%q) = %v, want nil", arg, err)
		}
	}
	got, err := os.ReadFile(log)
	if want := "20\n0.600\n"; err != nil || string(got) != want {
		t.Errorf("stub sleep logged %q, %v; want %q", got, err, want)
	}
}

// If Sleep dropped sleep's failure, a pause cut short (as a test's stub sleep does to end a wait)
// would read as a pause served.
func TestSleepGivesSleepsFailure(t *testing.T) {
	stub(t, "sleep", "exit 3")
	if err := (Runner{}).Sleep(context.Background(), "1"); err == nil {
		t.Error("Sleep() on a sleep that exits 3 gave no error")
	}
}

// If Sleep ran sleep without the caller's context, a wait whose deadline passed would sit out the
// whole pause.
func TestSleepEndsWithItsContext(t *testing.T) {
	stub(t, "sleep", "exec /bin/sleep "+sleepSecs)
	ctx, cancel := context.WithTimeout(context.Background(), cutBound)
	defer cancel()
	timed(t, "Sleep", func() {
		if err := (Runner{}).Sleep(ctx, sleepSecs); err == nil {
			t.Error("Sleep() past its context's deadline gave no error")
		}
	})
}
