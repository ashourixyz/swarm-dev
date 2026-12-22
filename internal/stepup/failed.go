package stepup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	failedBriefs   = "/.swarm/briefs/"
	failedMarker   = ".step-up"
	failedFindings = ".findings.md"
	failedEvent    = "step-up:failed"
	// failedSignalBase is what the bash's traps add to a signal's number when they exit on it.
	failedSignalBase = 128
	// failedBlanks are what `read -r` trims from each end of the line it reads, under the default IFS.
	failedBlanks = " \t"
)

// failedSignals are the numbers of the signals a stop names, by the name stopContext's cause carries
// (cmd/swarm/signals.go's stops); they are the same on Linux and macOS.
var failedSignals = map[string]int{"SIGHUP": 1, "SIGINT": 2, "SIGTERM": 15}

// FailedRun is the state step_up_failed reads when a step-up ends.
//
// Status is the step-up's exit status, 0 for one that ran its rung. Closed is STEP_UP_CLOSED, set once
// the old builder is closed (and by a resume, whose step-up closed it). PaneKept is CLOSE_PANE_KEPT,
// set when the close kept the old builder's pane. Died is the die's message, empty when none ran.
// Logged is STEP_UP_LOGGED, set once step_up_die logged its line, and LoggedWhy the why it logged
// (STEP_UP_WHY). Resuming is STEP_UP_RESUMING, set for step-up --resume. Auto is STEP_UP_AUTO, set for
// _step-up, and Partway STEP_UP_PARTWAY, the status it exits with.
type FailedRun struct {
	ProjectDir, Slug string
	Status           int
	Closed, PaneKept bool
	Died             string
	Logged           bool
	LoggedWhy        string
	Resuming, Auto   bool
	Partway          int
}

// FailedDeps is what Failed acts through: Store removes the marker and findings, Record is
// record_event <kind> <slug> <outcome>, Note is step_up_note <slug> <why> (it warns of its own
// failures, which never change how the step-up ends), and Out is the step-up's stdout.
type FailedDeps struct {
	Store  iface.Store
	Record func(kind, slug, outcome string)
	Note   func(slug, why string)
	Out    io.Writer
}

// Failed is step_up_failed <slug>, step_up's exit trap once the old builder is closed and
// step_up_resume's once it rewrote the marker; it returns the status the step-up exits with. A status
// of 0 does nothing. One that stopped inside the close with the pane still open (r.Closed unset,
// r.PaneKept set) is a refusal: its marker and findings go, nothing is logged or noted, and the status
// is kept. Otherwise the marker stays for step-up --resume: Failed logs the step-up:failed line unless
// step_up_die did, its why the die's first line or `exit <status>`, and notes the story's conductor
// unless it is a resume. On the auto path it then says so and returns r.Partway; else the status.
func Failed(d FailedDeps, r FailedRun) (int, error) {
	if r.Status == 0 {
		return 0, nil
	}
	if !r.Closed && r.PaneKept {
		return r.Status, failedRemove(d.Store, r)
	}
	why := failedWhy(r.Died)
	if why == "" {
		why = "exit " + strconv.Itoa(r.Status)
	}
	if !r.Logged {
		d.Record(failedEvent, r.Slug, "ok ("+why+")")
	}
	if !r.Resuming {
		noted := r.LoggedWhy
		if noted == "" {
			noted = why
		}
		d.Note(r.Slug, noted)
	}
	if !r.Auto {
		return r.Status, nil
	}
	_, err := fmt.Fprintf(d.Out, "step-up failed: %s stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume %s once the cause is fixed; leave %s alone: do not close, retry, tell or list it\n", r.Slug, r.Slug, r.Slug)
	return r.Partway, err
}

// FailedStatus is the status a step-up whose context ended with cause exits with: 128 plus the
// signal's number for a stop (a cause named SIGTERM, SIGHUP or SIGINT, as stopContext gives it), as the
// bash's traps exit, and false for any other cause.
func FailedStatus(cause error) (int, bool) {
	if cause == nil {
		return 0, false
	}
	n, ok := failedSignals[cause.Error()]
	return failedSignalBase + n, ok
}

// failedWhy is what `read -r why < DIE_FILE` reads from a die's message: its first line, with the
// blanks at each end cut.
func failedWhy(died string) string {
	line, _, _ := strings.Cut(died, "\n")
	return strings.Trim(line, failedBlanks)
}

// failedRemove is the refusal's rm -f of slug's marker and findings: a file that is not there is no
// error.
func failedRemove(st iface.Store, r FailedRun) error {
	var errs []error
	for _, suffix := range []string{failedMarker, failedFindings} {
		err := st.Remove(r.ProjectDir + failedBriefs + r.Slug + suffix)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
