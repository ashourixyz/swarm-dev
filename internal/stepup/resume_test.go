package stepup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// resumeRung is the first line of the marker each resume case starts from.
const resumeRung = "findings sonnet opus code"

// resumeRig is ResumeDeps over the real store in a temp project, with fakes that log each step.
type resumeRig struct {
	ResumeDeps
	marker string
	held   bool     // the lock is another's
	calls  []string // each step, in order, with what it was given
	failed []ResumeFailure
}

// resumeNew is a rig whose marker holds text (none when text is nil), every step passing.
func resumeNew(t *testing.T, text *string) *resumeRig {
	t.Helper()
	dir := t.TempDir()
	r := &resumeRig{marker: filepath.Join(dir, ".swarm", "briefs", "s1.step-up")}
	if err := os.MkdirAll(filepath.Dir(r.marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if text != nil {
		if err := os.WriteFile(r.marker, []byte(*text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r.ResumeDeps = ResumeDeps{
		Store: store.Files{}, ProjectDir: dir, Pid: 4242,
		Lock:   func() bool { r.calls = append(r.calls, "lock"); return !r.held },
		Unlock: func() { r.calls = append(r.calls, "unlock") },
		Marker: func(file, first string, pid int, closed bool) error {
			r.calls = append(r.calls, "marker "+filepath.Base(file)+" "+first)
			if pid != 4242 || !closed {
				t.Errorf("marker pid %d closed %v; want 4242 closed", pid, closed)
			}
			return nil
		},
		Story:   func(context.Context) (string, error) { r.calls = append(r.calls, "story"); return "/src", nil },
		Trusted: func(_ context.Context, src string) error { r.calls = append(r.calls, "trusted "+src); return nil },
		Goal: func(_ context.Context, src string) (string, error) {
			r.calls = append(r.calls, "goal "+src)
			return "the goal", nil
		},
		Rung:   func(_ context.Context, goal string) error { r.calls = append(r.calls, "rung "+goal); return nil },
		Failed: func(f ResumeFailure) { r.calls = append(r.calls, "failed"); r.failed = append(r.failed, f) },
	}
	return r
}

// want fails the test unless Resume gave err (its text, or none), ran calls and handed Failed failed.
func (r *resumeRig) want(t *testing.T, got error, err string, calls []string, failed ...ResumeFailure) {
	t.Helper()
	if (got == nil) != (err == "") || (got != nil && got.Error() != err) {
		t.Errorf("Resume = %v; want %q", got, err)
	}
	if !reflect.DeepEqual(r.calls, calls) {
		t.Errorf("calls %q; want %q", r.calls, calls)
	}
	if !reflect.DeepEqual(r.failed, failed) {
		t.Errorf("failed %+v; want %+v", r.failed, failed)
	}
}

func resumeText(s string) *string { return &s }

// The marker's full form: its rung, a pid and closed.
var resumeMarkerText = resumeText(resumeRung + "\npid 99\nclosed\n")

// If a resume with no marker, or of a bad slug, takes the lock or starts anything, this goes red.
func TestResumeNoMarker(t *testing.T) {
	r := resumeNew(t, nil)
	err := Resume(context.Background(), r.ResumeDeps, "s1")
	r.want(t, err, "step-up --resume: no step-up of 's1' waits to start (no .swarm/briefs/s1.step-up)", nil)

	r = resumeNew(t, resumeMarkerText)
	err = Resume(context.Background(), r.ResumeDeps, "S1")
	r.want(t, err, "step-up --resume: no step-up of 'S1' waits to start (no .swarm/briefs/S1.step-up)", nil)
}

// If a resume whose lock another holds frees that lock or starts anything, this goes red.
func TestResumeLockHeld(t *testing.T) {
	r := resumeNew(t, resumeMarkerText)
	r.held = true
	err := Resume(context.Background(), r.ResumeDeps, "s1")
	r.want(t, err, "step-up --resume: another step-up of s1 is running; nothing was started", []string{"lock"})
}

// If a marker emptied (or removed) under the lock starts a rung, logs a failure or keeps the lock,
// this goes red.
func TestResumeMarkerEmptied(t *testing.T) {
	for name, under := range map[string]func(string) error{
		"emptied": func(m string) error { return os.WriteFile(m, []byte("\npid 7\n"), 0o600) },
		"gone":    os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			r := resumeNew(t, resumeMarkerText)
			r.Lock = func() bool {
				r.calls = append(r.calls, "lock")
				if err := under(r.marker); err != nil {
					t.Fatal(err)
				}
				return true
			}
			err := Resume(context.Background(), r.ResumeDeps, "s1")
			r.want(t, err, "step-up --resume: s1's .swarm/briefs/s1.step-up is gone or empty since the check above (a resume that ran meanwhile started the rung); nothing was started",
				[]string{"lock", "unlock"})
		})
	}
}

// If a resume that starts its rung skips a step, runs them out of order, hands on the wrong source or
// goal, rewrites the marker without closed or this pid, calls Failed or keeps the lock, this goes red.
func TestResumeStarts(t *testing.T) {
	r := resumeNew(t, resumeText(resumeRung+"\npid 99\n"))
	err := Resume(context.Background(), r.ResumeDeps, "s1")
	r.want(t, err, "", []string{"lock", "marker s1.step-up " + resumeRung, "story", "trusted /src", "goal /src", "rung the goal", "unlock"})
}

// If a resume whose rung did not start, or whose story or preflight refuses, is not a failed resume
// (Closed and Resuming set, so it is logged and notes no conductor), or keeps the lock, this goes red.
func TestResumeStartFails(t *testing.T) {
	why := errors.New("step-up: s1's sonnet builder is closed, but the opus builder did not start (see above)")
	r := resumeNew(t, resumeMarkerText)
	r.Rung = func(context.Context, string) error { r.calls = append(r.calls, "rung"); return why }
	err := Resume(context.Background(), r.ResumeDeps, "s1")
	r.want(t, err, why.Error(), []string{"lock", "marker s1.step-up " + resumeRung, "story", "trusted /src", "goal /src", "rung", "failed", "unlock"},
		ResumeFailure{Err: why, Closed: true, Resuming: true})

	refused := errors.New("step-up: s1 is not status: ready; nothing was closed")
	r = resumeNew(t, resumeMarkerText)
	r.Story = func(context.Context) (string, error) { r.calls = append(r.calls, "story"); return "", refused }
	err = Resume(context.Background(), r.ResumeDeps, "s1")
	r.want(t, err, refused.Error(), []string{"lock", "marker s1.step-up " + resumeRung, "story", "failed", "unlock"},
		ResumeFailure{Err: refused, Closed: true, Resuming: true})
}

// If a resume stopped mid-start (the context ended with a signal's name as its cause) is not a failed
// resume, runs a step past the stop, or keeps the lock, this goes red.
func TestResumeStopped(t *testing.T) {
	sig := errors.New("SIGTERM")
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	r := resumeNew(t, resumeMarkerText)
	r.Rung = func(ctx context.Context, _ string) error {
		r.calls = append(r.calls, "rung")
		stop(sig)
		return context.Cause(ctx)
	}
	err := Resume(ctx, r.ResumeDeps, "s1")
	r.want(t, err, "SIGTERM", []string{"lock", "marker s1.step-up " + resumeRung, "story", "trusted /src", "goal /src", "rung", "failed", "unlock"},
		ResumeFailure{Err: sig, Closed: true, Resuming: true})

	// A stop between two steps runs no further step.
	ctx, stop = context.WithCancelCause(context.Background())
	defer stop(nil)
	r = resumeNew(t, resumeMarkerText)
	r.Trusted = func(context.Context, string) error { r.calls = append(r.calls, "trusted"); stop(sig); return nil }
	err = Resume(ctx, r.ResumeDeps, "s1")
	r.want(t, err, "SIGTERM", []string{"lock", "marker s1.step-up " + resumeRung, "story", "trusted", "failed", "unlock"},
		ResumeFailure{Err: sig, Closed: true, Resuming: true})
}
