package main

// outside_run.go is _outside-run <plugin id> <file>, the entry the scheduler's job runs every 5 minutes
// (internal/outsidejob), file being Claude Code's installed_plugins.json. The job's copy of the binary hands
// over to the installed version's own, which runs `swarm.sh _outside-check` in each listed project
// (waits_projects.go), all at once. Each run ends in the last-run file. It needs no project, reads none
// itself, calls no gh and sends nothing.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

const (
	outsideRunCheck = "_outside-check" // the command run in each project
	outsideRunVia   = "swarm.sh outside-run"
	outsideRunExec  = 0o111 // the mode bits of a file that can be run
)

// outsideRunPassed are the variables a run hands on beside outsidejob.Env's, each when it is set: whether to
// show notifications, and the project a test forbids.
var outsideRunPassed = []string{"SWARM_NOTIFY", "SWARM_FORBID_PROJECT"}

// outsideRunTimes bounds a run's parts. A cut adds outsideRunGrace, or bridgeProgramGrace for the installed
// version's run.
type outsideRunTimes struct {
	each time.Duration // one project's check
	work time.Duration // all that comes before the last-run file
	hand time.Duration // the installed version's run, longer than that one's own work, cut and file
	file time.Duration // a read or a write of the last-run file
}

// outsideRunBounds end a run within 60 s, and the job's copy within 60 s of its handover, with every wait for a
// cut or for the file at its longest (TestOutsideRunBounds).
var outsideRunBounds = outsideRunTimes{each: 42 * time.Second, work: 45 * time.Second, hand: 50 * time.Second, file: 2 * time.Second}

// outsideRunGrace is how long the bridge takes to end a run it cut.
const outsideRunGrace = 2 * bridgeGrace

// outsideRunStore is the store's methods the run needs: the last-run file's, and the list's.
type outsideRunStore interface {
	outsidejob.Store
	iface.RegularStore
}

func init() {
	register(outsidejob.RunCommand, entry{run: func(c *call) int { return outsideRun(c, outsideRunBounds) }})
}

// outsideRunner is one run. mu guards what the work, which a hung read can leave going, shares with the end.
type outsideRunner struct {
	c               *call
	st              outsideRunStore
	times           outsideRunTimes
	home, id, file  string
	began           time.Time
	mu              sync.Mutex
	last            time.Time // when the last whole run before this one ended
	missed          []string
	failed          bool   // no project could be looked at
	installedBinary string // what the job's copy hands over to, "" in the installed version itself
}

// outsideRun runs the entry. The timer starts before the first read, so nothing that hangs holds the run. It
// exits 0 once each project had its turn, whatever one gave, and 1 when the run was cut, or no installed
// version or list was found. A TERM, HUP or INT ends each child and writes nothing, as --remove sends one, and
// the run then exits 128+N (refsStopped), once every child has ended.
func outsideRun(c *call, times outsideRunTimes) int {
	return refsStopped(func(caught context.Context) int { return outsideRunCaught(caught, c, times) })
}

// outsideRunCaught is outsideRun under caught, which a signal ends. Its own exit code then counts for nothing.
func outsideRunCaught(caught context.Context, c *call, times outsideRunTimes) int {
	ctx, cancel := context.WithTimeout(caught, times.work)
	defer cancel()
	st, ok := c.store.(outsideRunStore)
	home := os.Getenv("HOME")
	switch {
	case len(c.args) != 2:
		return c.die(exitUsage, "usage: "+outsidejob.RunCommand+" <plugin id> <installed_plugins.json>")
	case !ok || !filepath.IsAbs(home):
		return c.die(1, outsidejob.RunCommand+": HOME is not an absolute path, so there is no last-run file")
	}
	r := &outsideRunner{c: c, st: st, times: times, home: home, id: c.args[0], file: c.args[1], began: clock.Real()}
	ended := outsideRunIn(ctx, outsideRunGrace, func() { r.work(ctx) }) && ctx.Err() == nil
	switch {
	case caught.Err() != nil:
		return 1
	case !ended:
		r.mu.Lock()
		r.missed = slices.Insert(r.missed, 0, "the run was cut after "+times.work.String())
		r.mu.Unlock()
		return r.write(false)
	case r.installedBinary != "":
		return r.handOver(caught)
	}
	return r.write(!r.failed)
}

// outsideRunIn runs f and says whether it ended. Once ctx ends, f has grace left, and is then left behind.
func outsideRunIn(ctx context.Context, grace time.Duration, f func()) bool {
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
		return true
	case <-ctx.Done():
	}
	left, stop := context.WithTimeout(context.Background(), grace)
	defer stop()
	select {
	case <-done:
		return true
	case <-left.Done():
		return false
	}
}

// work finds the installed version and, in that version itself, runs every project's check.
func (r *outsideRunner) work(ctx context.Context) {
	if prev, err := outsidejob.ReadRun(r.st, r.home); err == nil {
		r.mu.Lock()
		r.last = prev.Whole
		r.mu.Unlock()
	}
	folder, why := outsideRunInstalled(r.st, r.file, r.id)
	if why != "" {
		r.fail("the installed version of " + r.id + " was not found: " + why)
		return
	}
	if r.isCopy() {
		r.installedBinary = filepath.Join(folder, "swarm")
		return
	}
	file, on, err := waitsProjectsFile(os.LookupEnv, r.st, false)
	var listed []string
	if on && err == nil {
		listed, err = file.List()
	}
	switch {
	case err != nil:
		r.fail("the list of projects could not be read: " + err.Error())
	case !on:
		r.miss(waitsProjectsOff)
	case len(listed) == 0:
		r.miss(waitsProjectsNone)
	default:
		r.projects(ctx, folder, listed)
	}
}

// projects runs the check of each listed project, all at once. Each has its line from the start, which the end
// of its run drops or replaces, so a run that is cut names the ones it did not finish.
func (r *outsideRunner) projects(ctx context.Context, folder string, listed []string) {
	for _, project := range listed {
		r.miss(project + ": not done when the run was cut")
	}
	env := outsideRunEnv(os.LookupEnv)
	set := append(slices.Clone(env), "SWARMDEV_BIN="+filepath.Join(folder, "swarm"), agentenv.SwarmGhVia+"="+outsideRunVia)
	unset := outsideRunOthers(set)
	var all sync.WaitGroup
	for i, project := range listed {
		all.Go(func() {
			sub := &call{stdin: strings.NewReader(""), stderr: &bridgeTail{}, store: r.st,
				frame: frame{home: folder, project: project}, bridgeEnv: set, bridgeUnset: unset}
			why, ok := waitsProjectsSection(ctx, sub, outsideRunCheck, r.times.each)
			if ctx.Err() != nil {
				return // cut, so why names a bound that was not reached
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			r.missed[i] = ""
			if !ok {
				r.missed[i] = project + ": " + strings.TrimSpace(why)
			}
		})
	}
	all.Wait()
}

func (r *outsideRunner) miss(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.missed = append(r.missed, line)
}

func (r *outsideRunner) fail(line string) {
	r.miss(line)
	r.failed = true
}

// isCopy says whether this process runs from the job's own copy of the binary.
func (r *outsideRunner) isCopy() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	program := outsidejob.Program(r.home)
	dir, err := r.st.RealPath(filepath.Dir(self))
	own, ownErr := r.st.RealPath(filepath.Dir(program))
	return err == nil && ownErr == nil && dir == own && filepath.Base(self) == filepath.Base(program)
}

// handOver runs the installed version's binary with the same arguments, on a timer started anew, and gives its
// exit code. One that leaves no record of this run, as a version with no such command does, is recorded here.
func (r *outsideRunner) handOver(caught context.Context) int {
	ctx, cancel := context.WithTimeout(caught, r.times.hand)
	defer cancel()
	code, err := r.c.bridgeProgram(ctx, r.installedBinary, outsideRunEnv(os.LookupEnv), outsidejob.RunCommand, r.id, r.file)
	if caught.Err() != nil {
		return 1
	}
	if r.recorded() {
		return code
	}
	why := ""
	if err != nil {
		why = ": " + err.Error()
	}
	r.miss(r.installedBinary + " recorded no run" + why)
	return r.write(false)
}

// recorded says whether the last-run file holds a run that began no sooner than this one.
func (r *outsideRunner) recorded() bool {
	ctx, stop := context.WithTimeout(context.Background(), r.times.file)
	defer stop()
	var run outsidejob.Run
	var err error
	return outsideRunIn(ctx, 0, func() { run, err = outsidejob.ReadRun(r.st, r.home) }) &&
		err == nil && !run.Began.Before(r.began.Truncate(time.Second)) // the file holds whole seconds
}

// write makes the last-run file hold this run, and gives the entry's exit code.
func (r *outsideRunner) write(whole bool) int {
	r.mu.Lock()
	run := outsidejob.Run{Began: r.began, Whole: r.last, Missed: slices.DeleteFunc(slices.Clone(r.missed), func(s string) bool { return s == "" })}
	r.mu.Unlock()
	if whole {
		run.Whole = clock.Real()
	}
	ctx, stop := context.WithTimeout(context.Background(), r.times.file)
	defer stop()
	var err error
	switch ended := outsideRunIn(ctx, 0, func() { err = outsidejob.WriteRun(r.st, r.home, run) }); {
	case !ended:
		return r.c.die(1, outsidejob.RunCommand+": "+outsidejob.RunFile(r.home)+": the write did not end")
	case err != nil:
		return r.c.die(1, outsidejob.RunCommand+": "+outsidejob.RunFile(r.home)+": "+err.Error())
	case !whole:
		return r.c.die(1, outsidejob.RunCommand+": "+strings.Join(run.Missed, "; "))
	}
	return 0
}

// outsideRunInstalled is the folder that record, Claude Code's own, gives for the plugin id, or why it holds no
// version that can run.
func outsideRunInstalled(st iface.Store, record, id string) (folder, why string) {
	folder, ok := plugin.InstallPath(st, record, id)
	if !ok {
		return "", folder
	}
	if !filepath.IsAbs(folder) {
		return "", folder + " is not an absolute path"
	}
	binary := filepath.Join(folder, "swarm")
	info, err := st.Stat(binary)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", "there is no " + binary
	case err != nil:
		return "", err.Error()
	case !info.Mode().IsRegular() || info.Mode().Perm()&outsideRunExec == 0:
		return "", binary + " is not a program"
	}
	return folder, ""
}

// outsideRunEnv is the whole environment the run gives what it starts.
func outsideRunEnv(lookup lookupEnv) []string {
	env := outsidejob.Env(outsidejob.Lookup(lookup))
	for _, name := range outsideRunPassed {
		if value, set := lookup(name); set {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// outsideRunOthers is each variable of this process that set, NAME=value pairs, does not name.
func outsideRunOthers(set []string) []string {
	var names []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != envSwarmProject && !slices.ContainsFunc(set, func(s string) bool { return strings.HasPrefix(s, name+"=") }) {
			names = append(names, name)
		}
	}
	return names
}
