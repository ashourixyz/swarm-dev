package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The schedulers, looked up on PATH when a method starts one.
const (
	jobMacProgram   = "launchctl"
	jobLinuxProgram = "systemctl"
)

// jobNotLoaded is launchctl print's exit code for a label its domain does not hold.
const jobNotLoaded = 113

// How often UnloadJob asks whether the job has gone, and for how long. A run may take a minute to end.
const (
	jobEvery = time.Second
	jobLimit = 70 * time.Second
)

// jobNoExit is jobRun's code for a program that did not exit by itself.
const jobNoExit = -1

// The words of systemctl that UnloadJob and JobLoaded read: is-active's for a unit that does not run,
// and is-enabled's for one that a login starts again and for one that none does.
var (
	jobDownStates    = []string{"inactive", "failed", "unknown"}
	jobEnabledStates = []string{"enabled", "enabled-runtime"}
	jobOffStates     = []string{"disabled", "not-found", "masked", "masked-runtime"}
)

// jobNoFile is what systemctl is-enabled says of a unit with no file, in a systemd that has no
// not-found state (v249 and others). The unit's name takes the place of %s.
const jobNoFile = "Failed to get unit file state for %s: No such file or directory"

// LoadJob runs launchctl bootstrap on the plist, or systemctl's daemon-reload and then enable --now on
// the timer file names.
func (d Desktop) LoadJob(file string) error {
	if why := d.Hidden(); why != "" {
		return fmt.Errorf("the job was not loaded: %s", why)
	}
	if d.mac() {
		_, _, err := d.jobRun("bootstrap", jobDomain(), file)
		return err
	}
	if _, _, err := d.jobRun("daemon-reload"); err != nil {
		return err
	}
	_, _, err := d.jobRun("enable", "--now", filepath.Base(file))
	return err
}

// UnloadJob asks the scheduler to drop the job, then asks each jobEvery, for jobLimit at most, whether
// it has gone.
func (d Desktop) UnloadJob(label string) (iface.JobAnswer, error) {
	return d.jobUnload(label, jobEvery, jobLimit)
}

// jobUnload is UnloadJob with its two times given, so a test can shorten them. The removal's own error
// decides nothing, as launchctl bootout also fails for a job that is not loaded and for one that is
// still ending. It is told only beside a job that is still there, or a scheduler that gave no answer.
func (d Desktop) jobUnload(label string, every, limit time.Duration) (iface.JobAnswer, error) {
	removal := d.jobRemove(label)
	for start := clock.Real(); ; clock.Sleep(every) {
		held, err := d.jobHeld(label)
		switch {
		case err != nil:
			return iface.JobUnasked, errors.Join(err, removal)
		case !held:
			return iface.JobGone, nil
		case clock.Real().Sub(start) >= limit:
			return iface.JobStill, errors.Join(fmt.Errorf("%s was still loaded after %s", label, limit), removal)
		}
	}
}

// JobLoaded asks launchctl print for the label, or systemctl is-active for its timer.
func (d Desktop) JobLoaded(label string) (bool, error) {
	if d.mac() {
		return d.jobPrinted(label)
	}
	return d.jobActive(jobTimer(label))
}

// jobRemove starts the removal: launchctl bootout, which also ends a run under way, or a disable of the
// timer and then a stop of both units. disable --now stops no timer whose unit file is missing, so the
// stop names the timer too.
func (d Desktop) jobRemove(label string) error {
	if d.mac() {
		_, _, err := d.jobRun("bootout", jobDomain()+"/"+label)
		return err
	}
	_, _, disabled := d.jobRun("disable", "--now", jobTimer(label))
	_, _, stopped := d.jobRun("stop", jobTimer(label), jobService(label))
	return errors.Join(disabled, stopped)
}

// jobHeld reports whether the scheduler still holds any part of the job: on Linux a timer or a service
// that is not down, or a timer that a login would start again.
func (d Desktop) jobHeld(label string) (bool, error) {
	if d.mac() {
		return d.jobPrinted(label)
	}
	if active, err := d.jobActive(jobTimer(label), jobService(label)); active || err != nil {
		return active, err
	}
	return d.jobEnabled(jobTimer(label))
}

// jobEnabled reports whether a login starts unit. An answer that is neither a yes nor a no it knows is an
// error, as is any from a read that was cut short, so a failed read never says that the unit is off.
func (d Desktop) jobEnabled(unit string) (bool, error) {
	out, code, err := d.jobRun("is-enabled", unit)
	state := strings.TrimSpace(out)
	switch {
	case code == jobNoExit: // no answer, whatever it printed first
	case slices.Contains(jobEnabledStates, state):
		return true, nil
	case slices.Contains(jobOffStates, state):
		return false, nil
	case state == "" && err != nil && strings.HasSuffix(err.Error(), fmt.Sprintf(jobNoFile, unit)):
		return false, nil
	}
	return false, errors.Join(fmt.Errorf("%s did not say whether %s is enabled", jobLinuxProgram, unit), err)
}

// jobPrinted reports whether launchctl print finds the label. Any failure but jobNotLoaded is no answer.
func (d Desktop) jobPrinted(label string) (bool, error) {
	_, code, err := d.jobRun("print", jobDomain()+"/"+label)
	if code == jobNotLoaded {
		return false, nil
	}
	return err == nil, err
}

// jobActive reports whether any of units is not down, a word it does not know counting as not down.
// is-active prints one word for each unit, and its exit code is not 0 for a unit that is down, so the
// words alone decide.
func (d Desktop) jobActive(units ...string) (bool, error) {
	out, code, err := d.jobRun(append([]string{"is-active"}, units...)...)
	states := strings.Fields(out)
	if code == jobNoExit || len(states) != len(units) {
		return false, errors.Join(fmt.Errorf("%s did not say whether %s runs", jobLinuxProgram, strings.Join(units, " or ")), err)
	}
	return slices.ContainsFunc(states, func(s string) bool { return !slices.Contains(jobDownStates, s) }), nil
}

// jobRun starts launchctl, or systemctl --user, with args and gives its stdout and its exit code,
// jobNoExit when it did not exit by itself. It is killed once d.Bound passes. The error is for any end
// but an exit of 0.
func (d Desktop) jobRun(args ...string) (out string, code int, err error) {
	bound := d.Bound
	if bound == 0 {
		bound = notifyBound
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	name := jobLinuxProgram
	cmd := exec.CommandContext(ctx, jobLinuxProgram, append([]string{"--user"}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C") // jobNoFile is English
	if d.mac() {
		name = jobMacProgram
		cmd = exec.CommandContext(ctx, jobMacProgram, args...)
	}
	if err := jobTestHold(cmd); err != nil {
		return "", jobNoExit, err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = outputGrace
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay): // ErrWaitDelay: it exited 0, and only its output was held open
		return stdout.String(), 0, nil
	case ctx.Err() != nil:
		return stdout.String(), jobNoExit, fmt.Errorf("%s %s did not end within %s", name, args[0], bound)
	case errors.As(err, &exit):
		code = exit.ExitCode() // -1, which is jobNoExit, for one a signal ended
	default:
		code = jobNoExit
	}
	if said := strings.TrimSpace(stderr.String()); said != "" {
		err = fmt.Errorf("%w: %s", err, said)
	}
	return stdout.String(), code, fmt.Errorf("%s %s: %w", name, args[0], err)
}

// jobTestHold keeps every test off the real scheduler: in a test binary, run as its tests or as the command
// they start, it is an error for a cmd whose program is not in the temp folder, where a test's stubs are. It
// reads no variable of swarm.sh's, so one that a test clears or a user sets changes nothing.
func jobTestHold(cmd *exec.Cmd) error {
	if !testing.Testing() || cmd.Err != nil { // a cmd with an Err starts nothing
		return nil
	}
	program, err := filepath.EvalSymlinks(cmd.Path)
	if err != nil {
		return err
	}
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return err
	}
	if !strings.HasPrefix(program, temp+"/") {
		return fmt.Errorf("a test may start only a stub in %s, not %s", temp, program)
	}
	return nil
}

// jobDomain is launchd's domain for what runs in this user's desktop session.
func jobDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func jobTimer(label string) string { return label + ".timer" }

func jobService(label string) string { return label + ".service" }
