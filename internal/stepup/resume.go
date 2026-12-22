// This file holds step_up_resume (bin/lib/lifecycle.sh): `step-up --resume`, which starts the rung a
// step-up closed the old builder for but could not start. Nothing runs it yet.

package stepup

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// resumeBriefs and resumeMarker make a story's .step-up marker's path under PROJECT_DIR.
const (
	resumeBriefs = "/.swarm/briefs/"
	resumeMarker = ".step-up"
)

// resumeSlug is the form of a slug step_up_resume takes.
var resumeSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// ResumeDeps is what Resume reads and does. Every step but the marker's read is the caller's.
type ResumeDeps struct {
	// Store reads the story's .step-up marker.
	Store iface.Store
	// ProjectDir is PROJECT_DIR: the marker is <ProjectDir>/.swarm/briefs/<slug>.step-up.
	ProjectDir string
	// Pid is this run's pid, which the rewritten marker names.
	Pid int
	// Lock is step_lock on .swarm/locks/step-up-<slug>, tried once: false when another holds it.
	Lock func() bool
	// Unlock is the rm -rf of that lock.
	Unlock func()
	// Marker is step_up_marker <file> <first> [closed], with pid as its pid line.
	Marker func(file, first string, pid int, closed bool) error
	// Story is step_up_story <slug>: an error is its refusal, and src is STEP_SRC, the story's repo.
	Story func(ctx context.Context) (src string, err error)
	// Trusted is require_trusted on the story's worktree in src.
	Trusted func(ctx context.Context, src string) error
	// Goal is goal_preflight <slug> <src>: the /goal the rung sends, PREFLIGHT_GOAL.
	Goal func(ctx context.Context, src string) (goal string, err error)
	// Rung is start_rung <slug>, which sends goal once the rung runs. An error is a rung that did not
	// start, or a stop, as the context's cause.
	Rung func(ctx context.Context, goal string) error
	// Failed is step_up_failed <slug>, the exit trap of a resume once it rewrote the marker.
	Failed func(f ResumeFailure)
}

// ResumeFailure is what Resume hands Failed: the refusal or stop, and the state step_up_resume set
// before it (STEP_UP_CLOSED, as the step-up that wrote the marker closed the builder, and
// STEP_UP_RESUMING, so no conductor is noted: the lead ran the resume).
type ResumeFailure struct {
	Err              error
	Closed, Resuming bool
}

// Resume is step_up_resume <slug>. A bad slug or no marker is refused; so is the lock held, with
// nothing started. The marker's first line is read under the lock: an empty or gone one (a resume that
// ran meanwhile started the rung) is refused, and nothing is logged. Then the marker is rewritten,
// closed, with this run's pid, so the lead's poll reads the resume as under way, and from there any
// refusal, or a stop (the context's cause), is a failed resume: Failed runs before Resume returns it.
// The lock is freed on every return once taken.
func Resume(ctx context.Context, d ResumeDeps, slug string) error {
	marker := d.ProjectDir + resumeBriefs + slug + resumeMarker
	if !resumeSlug.MatchString(slug) || !d.Store.IsFile(marker) {
		return fmt.Errorf("step-up --resume: no step-up of '%s' waits to start (no .swarm/briefs/%s%s)", slug, slug, resumeMarker)
	}
	if !d.Lock() {
		return fmt.Errorf("step-up --resume: another step-up of %s is running; nothing was started", slug)
	}
	defer d.Unlock()
	data, _ := d.Store.ReadFile(marker) // as head -1 2>/dev/null || rung="": a read that fails is no rung
	rung, _, _ := strings.Cut(string(data), "\n")
	if rung == "" {
		return fmt.Errorf("step-up --resume: %s's .swarm/briefs/%s%s is gone or empty since the check above (a resume that ran meanwhile started the rung); nothing was started", slug, slug, resumeMarker)
	}
	if err := d.Marker(marker, rung, d.Pid, true); err != nil {
		return err
	}
	if err := resumeSteps(ctx, d); err != nil {
		d.Failed(ResumeFailure{Err: err, Closed: true, Resuming: true})
		return err
	}
	return nil
}

// resumeSteps runs step_up_story, the trust and /goal preflights and the rung in turn, stopping at the
// first that fails, or before the next once the context has ended (a stop).
func resumeSteps(ctx context.Context, d ResumeDeps) error {
	var src, goal string
	steps := []func() error{
		func() (err error) { src, err = d.Story(ctx); return err },
		func() error { return d.Trusted(ctx, src) },
		func() (err error) { goal, err = d.Goal(ctx, src); return err },
		func() error { return d.Rung(ctx, goal) },
	}
	for _, step := range steps {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
