package main

// drive.go is `_drive tick [--load-held]`: one tick of the drive, the loop that does a lead's
// mechanical steps on a timer. internal/drive decides whether a tick is due, the lock, the tick's
// plan and which need lines are new; this file reads what those rules take, runs each planned form
// through bin/swarm.sh (call.swarm) and prints one line per thing it did and per thing that needs a
// person. wait --lead runs it once a poll (lead_drive in bin/lib/lifecycle.sh).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/collected"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// driveUsage is the entry's usage line.
const driveUsage = "usage: swarm.sh _drive tick [--load-held]"

// The entry's one form and its one option: wait --lead passes --load-held while load_hold holds new work.
const (
	driveTickArg  = "tick"
	driveLoadHeld = "--load-held"
)

// driveNeedExit is DRIVE_NEED, the exit of a tick that printed a need line, so wait --lead can end
// its wait on it. A tick that printed none exits 0.
const driveNeedExit = 10

// The drive's files, under .swarm/drive/: the lock's pid file, the time the last tick began, the need
// lines that tick printed (one a line), the copies of the reports it collected, and the note a wake sends.
const (
	driveDir       = "drive"
	drivePidFile   = "pid"
	driveLastFile  = "last"
	driveSeenFile  = "seen"
	driveReportDir = "reports"
	driveNoteFile  = "wake.md"
	// driveReclaimExt ends the lock a takeover of the pid file holds while it removes a dead holder's.
	driveReclaimExt = ".reclaim"
)

// driveTimeLayout is events.tsv's time column, which the last file holds too: UTC, to the second.
// driveKeptLayout is a kept report's time in its file name.
const (
	driveTimeLayout = "2006-01-02T15:04:05Z"
	driveKeptLayout = "20060102T150405Z"
)

// The events.tsv words the tick reads and writes. Each form it runs is logged as
// `drive <form> ok|failed`, with on=<what it acted on> and, for a failure, exit=<code>; a wake and a
// step-up resume are logged `drive tell started` and `drive step-up started` too, before the form runs.
// A conductor start is logged `drive conduct ok|failed`, and swarm.sh conduct logs its own conduct line.
const (
	driveEvent      = "drive"
	driveOK         = "ok"
	driveFailed     = "failed"
	driveStarted    = "started"
	driveOnField    = "on"
	driveTidyCmd    = "tidy"
	driveCloseCmd   = "close"
	driveConductor  = "conduct-"
	driveBacklog    = "backlog"
	driveReportGlob = "conduct-*.report.md"
	driveReportExt  = ".report.md"
	driveLeadKind   = "lead"
	driveTidyKey    = "tidy_minutes"
	driveTurnIdle   = "idle" // herdr's statuses for an agent whose turn ended, as panecheck's TurnEnded reads them
	driveTurnDone   = "done"
)

// driveNote is the note a wake sends a conductor that stalls shows idle with stories it could start.
const driveNote = "swarm.sh's drive found you idle while stories of your epic are ready to start " +
	"(swarm.sh stalls lists them). Carry on with your loop and start them; if one cannot start, say why in your report.\n"

func init() {
	register("_drive", entry{needsFrame: true, run: func(c *call) int {
		return driveCmd(c, gh.Host{}, git.Repo{}, herdr.Runner{})
	}})
}

// driveCmd is `_drive tick [--load-held]`, in order: (a) when .swarm/drive/last says no tick is due,
// it exits 0 at once, running nothing. (b) It takes .swarm/drive/pid with its own pid; a live holder
// is another tick, so it exits 0 with nothing done, and a dead one's file is taken over (take). It
// holds the file for the whole tick and frees it on every path it returns by; a tick killed mid-way
// leaves it for the next to take over. Under the lock it reads .swarm/drive/last again, and stops
// when a tick that held the lock meanwhile has just run. (c) It runs swarm.sh reconcile, then
// unblock. (d) It reads events.tsv, the board's kind: lead items, the uncollected reports (each kept
// in .swarm/drive/reports/ before anything closes its conductor, and only for a conductor that holds
// nothing open: driveHolds reads the board's stories, gh's open PRs and herdr), the held review records in
// .swarm/review-held/ (each cleared one's PR state, head and mergeable through host, and who merges it), stalls' lines (in-process, through
// host, repo and runner), the drive's resumes of each failed step-up, the epics next's conduct and
// finish lines name (front: each finish with whether a grant lets the drive run it), when the drive last tried each conduct and whether a running conductor stopped
// (driveHolds.stopped), tidy_minutes and --load-held. (e) It prints `need: <line>` for each need
// line the last tick did not print and keeps them in .swarm/drive/seen, before any form runs, so a
// tick killed in a form has said them. (f) It runs each form drive.Plan names, logging
// `drive <form> ok|failed` (a wake and a step-up resume also `started` before it) and printing `drive: <form>`,
// except a merge whose review failed this tick (drive.Runs), which prints `drive: <form> not run (...)` alone; then it
// writes .swarm/drive/last. It exits driveNeedExit when it printed a need line, 0 when it did not,
// and 1 when a read it cannot act without fails.
func driveCmd(c *call, host iface.CodeHost, repo iface.Repo, runner iface.AgentRunner) int {
	loadHeld := len(c.args) == 2 && c.args[1] == driveLoadHeld
	if len(c.args) == 0 || c.args[0] != driveTickArg || len(c.args) > 2 || len(c.args) == 2 && !loadHeld {
		return c.die(exitUsage, driveUsage)
	}
	now, err := clock.Now()
	if err != nil {
		return c.die(1, "_drive: "+err.Error())
	}
	d := driveTick{c: c, now: now, pid: os.Getpid(), log: events.New(c.store, c.frame.project, c.frame.home, c.stderr)}
	last := d.last()
	if !drive.Due(last, now) {
		return 0
	}
	took, err := d.take()
	var stuck driveStuck
	if errors.As(err, &stuck) {
		// Said on every due tick, as nothing ticks until the lead removes the lock.
		_, _ = fmt.Fprintln(c.stdout, "need: "+stuck.need())
		return driveNeedExit
	}
	if err != nil {
		return c.die(1, "_drive: the lock "+d.path(drivePidFile)+" could not be taken: "+err.Error())
	}
	if !took {
		return 0
	}
	defer d.free(d.path(drivePidFile))
	// Read again under the lock: a tick that held it while this one waited may have just run.
	if last = d.last(); !drive.Due(last, now) {
		return 0
	}
	for _, name := range []string{"reconcile", "unblock"} {
		if code := d.form(name); code != 0 {
			d.warn(fmt.Sprintf("swarm.sh %s failed (exit %d); the tick goes on", name, code))
		}
	}
	in, unkept, err := d.inputs(last, loadHeld, driveStalls{host: host, repo: repo, runner: runner})
	if err != nil {
		return c.die(1, "_drive: "+err.Error()+", so the tick did nothing more")
	}
	acts, needs := drive.Plan(in)
	// Said and kept before any form runs, so a tick killed in a form has said them: the next tick
	// re-plans from what the forms changed, and a collect it finds done gives no need line again.
	told := d.needs(append(needs, unkept...))
	var failed []drive.Action
	for _, a := range acts {
		if !drive.Runs(a, failed) {
			_, _ = fmt.Fprintln(d.c.stdout, "drive: "+strings.Join(a.Args(), " ")+" not run (the review before it failed)")
			continue
		}
		if !d.run(a) {
			failed = append(failed, a)
		}
	}
	if why := d.write(d.path(driveLastFile), []byte(d.now.UTC().Format(driveTimeLayout)+"\n")); why != "" {
		d.warn("its time could not be kept, so the next poll ticks again: " + why)
	}
	if told {
		return driveNeedExit
	}
	return 0
}

// driveTick is one tick: its call, its time, the pid it holds the lock with and the events.tsv it
// logs to.
type driveTick struct {
	c   *call
	now time.Time
	pid int
	log *events.Appender
}

// driveStalls is what the in-process stalls run reads through.
type driveStalls struct {
	host   iface.CodeHost
	repo   iface.Repo
	runner iface.AgentRunner
}

// path is a path under the project's .swarm/drive/.
func (d driveTick) path(parts ...string) string {
	return filepath.Join(append([]string{d.c.frame.project, ".swarm", driveDir}, parts...)...)
}

// warn says on stderr what the tick could not do.
func (d driveTick) warn(msg string) { _, _ = fmt.Fprintln(d.c.stderr, "warning: _drive: "+msg) }

// last is when the last tick began, or the zero time (a tick is due) when the file is missing, does
// not parse or is later than now, as after the clock was set back.
func (d driveTick) last() time.Time {
	data, err := d.c.store.ReadFile(d.path(driveLastFile))
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(driveTimeLayout, strings.TrimSpace(string(data)))
	if err != nil || t.After(d.now) {
		return time.Time{}
	}
	return t
}

// pidLine is what the pid file holds while this tick has it.
func (d driveTick) pidLine() []byte { return []byte(strconv.Itoa(d.pid) + "\n") }

// take makes the pid file hold this tick's pid, by the store's create that fails where a file is,
// and reports whether it did. A holder that runs (drive.Take's held) is another tick's, and its file
// is left, as is an empty file under drive.TickMinutes old, whose taker is still writing its pid. A
// dead holder's file, or an older empty one, whose taker died between the create and the write, is
// taken over: reclaim removes it, then the create runs once more. Its error is a driveStuck when a
// dead tick's reclaim lock stops the takeover.
func (d driveTick) take() (bool, error) {
	st, path := d.c.store, d.path(drivePidFile)
	if err := st.MkdirAll(filepath.Dir(path)); err != nil {
		return false, err
	}
	for range 2 {
		err := st.CreateExclusive(path, d.pidLine())
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return false, err
		}
		data, err := st.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // freed since the create
		}
		if err != nil {
			return false, err
		}
		if !d.dead(path, data) {
			return false, nil
		}
		if again, err := d.reclaim(path, data); err != nil || !again {
			return false, err
		}
	}
	return false, nil
}

// reclaim removes the pid file at path while it still holds stale, under the lock <path>.reclaim, as
// bash's pid_lock does: two ticks that both found the holder dead could otherwise both remove a file,
// the second one the first's new one, and both tick. It reports whether the pid file may be created
// again. It is not, this tick, while another tick holds the reclaim lock. As in pid_lock, nothing
// breaks a reclaim lock: one whose holder is dead (or an empty one drive.TickMinutes old) was left by
// a tick killed inside reclaim, and a break could remove a live tick's new one, which the store has no
// atomic step to rule out. It gives a driveStuck error then, whose need line asks the lead to remove it.
func (d driveTick) reclaim(path string, stale []byte) (bool, error) {
	st, lock := d.c.store, path+driveReclaimExt
	err := st.CreateExclusive(lock, d.pidLine())
	if errors.Is(err, fs.ErrExist) {
		if data, err := st.ReadFile(lock); err == nil && d.dead(lock, data) {
			return false, driveStuck{lock: lock, holder: strings.TrimSpace(string(data))}
		}
		return false, nil // another tick reclaims now, or freed the lock since: the next tick tries again
	}
	if err != nil {
		return false, err
	}
	defer d.free(lock)
	return true, d.removeHolding(path, stale)
}

// driveStuck is take's error for a reclaim lock a dead tick left, which stops the drive until the
// lead removes it.
type driveStuck struct{ lock, holder string }

func (e driveStuck) Error() string { return e.lock + " was left by a drive tick that died" }

// need is the need line that asks the lead to remove the lock. It names the holder only by a pid it
// parsed: the lock file may be a link to any file, whose text must not reach the line.
func (e driveStuck) need() string {
	who := "content that is no pid"
	if pid, err := strconv.Atoi(e.holder); err == nil && pid > 0 {
		who = "pid " + strconv.Itoa(pid)
	} else if e.holder == "" {
		who = "an empty file"
	}
	return "lock: " + e.lock + " was left by a drive tick that died (" + who + "), so the drive is stopped: " +
		"remove it once no swarm.sh _drive tick runs"
}

// removeHolding removes path while it still holds data.
func (d driveTick) removeHolding(path string, data []byte) error {
	again, err := d.c.store.ReadFile(path)
	if err != nil || !bytes.Equal(again, data) {
		return nil // gone, or another tick's since it was read
	}
	if err := d.c.store.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// dead reports whether the lock file at path, holding data, is a dead holder's: drive.Take's take
// over for a pid, or an empty file drive.TickMinutes old.
func (d driveTick) dead(path string, data []byte) bool {
	content := strings.TrimSpace(string(data))
	if content == "" {
		return !d.young(path)
	}
	return drive.Take(content, d.alive(content)) == drive.LockTakeOver
}

// alive reports whether a lock file's content names a process that runs.
func (d driveTick) alive(content string) bool {
	pid, err := strconv.Atoi(content)
	return err == nil && d.c.store.Alive(pid)
}

// young reports whether path was made under drive.TickMinutes ago.
func (d driveTick) young(path string) bool {
	info, err := d.c.store.Stat(path)
	return err == nil && d.now.Sub(info.ModTime()) < drive.TickMinutes*time.Minute
}

// free removes the lock file at path while it still holds this tick's pid.
func (d driveTick) free(path string) {
	if data, err := d.c.store.ReadFile(path); err == nil && bytes.Equal(data, d.pidLine()) {
		if err := d.c.store.Remove(path); err != nil {
			d.warn("the lock " + path + " could not be freed: " + err.Error())
		}
	}
}

// form runs swarm.sh's command name with args and returns its exit code. Its stdout goes to stderr
// with its stderr, so the tick's stdout holds only the tick's own lines.
func (d driveTick) form(name string, args ...string) int {
	return d.quiet().swarm(d.c.stderr, name, args...)
}

// quiet is the call a form or a read of the tick runs in: no stdin, and no die or fields file, which
// are the tick's own, so a form that fails leaves no outcome line for the tick.
func (d driveTick) quiet() *call {
	sub := *d.c
	sub.args, sub.stdin = nil, nil
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	return &sub
}

// inputs reads what drive.Plan takes, keeping each uncollected report (reports) and reading the held
// review passes (held, in drive_review.go), and gives the need lines of the reports it could not keep
// and of the held records it could not use. The wakes the last tick sent are those logged since it
// began, or in the last drive.TickMinutes when no last tick is on record.
func (d driveTick) inputs(last time.Time, loadHeld bool, src driveStalls) (drive.Inputs, []string, error) {
	rows, err := d.rows()
	if err != nil {
		return drive.Inputs{}, nil, err
	}
	lead, err := d.lead()
	if err != nil {
		return drive.Inputs{}, nil, err
	}
	holds := &driveHolds{d: d, src: src}
	reports, unkept, err := d.reports(rows, holds)
	if err != nil {
		return drive.Inputs{}, nil, err
	}
	conducts, finishes := d.front()
	stop := ""
	if len(conducts) > 0 && !loadHeld {
		stop = holds.stopped()
	}
	since := last
	if since.IsZero() {
		since = d.now.Add(-drive.TickMinutes * time.Minute)
	}
	held, unheld := d.held(src.host)
	return drive.Inputs{Now: d.now, Reports: reports, Stalls: d.stalls(src), Held: held, Last: driveTimes(rows),
		TidyMinutes: d.tidyMinutes(), OverLoad: loadHeld, Woken: driveWoken(rows, since), Lead: lead,
		Note: d.path(driveNoteFile), Resumes: driveResumes(rows), Conducts: conducts,
		ConductTried: driveConductTried(rows), ConductStop: stop, Finishes: finishes}, append(unkept, unheld...), nil
}

// rows are events.tsv's rows, each split at its tabs; none when it is missing.
func (d driveTick) rows() ([][]string, error) {
	return eventRows(d.c.store, filepath.Join(d.c.frame.project, events.LogFile))
}

// reports are the conductors' reports nobody has collected (collected.Uncollected), neither under
// the conductor's agent name, the cut herdr holds, nor under its full conduct-<epic>. Each is closed
// by its full name: two long epics can share a cut, and close_epic refuses a cut that names two
// recorded conductors. Each is kept first, in .swarm/drive/reports/<epic>-<the report's time>.md, so
// a close that is refused and run again on a later tick keeps it in the same file and its need line
// stays the same. A report that cannot be kept is left out, so its conductor is not closed, and a
// need line says why. So is one whose conductor still holds something open (holds.collectable), with
// no line: it is neither kept nor closed, and next's idle: line for it stays.
func (d driveTick) reports(rows [][]string, holds *driveHolds) ([]drive.Report, []string, error) {
	files, err := d.c.store.Glob(filepath.Join(d.c.frame.project, ".swarm"), driveReportGlob)
	if err != nil {
		return nil, nil, err
	}
	var byName, byFull []collected.Report
	epic, full := map[string]string{}, map[string]string{} // by report file
	for _, f := range files {
		info, err := d.c.store.Stat(f)
		if err != nil {
			continue // gone since the glob
		}
		e := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), driveConductor), driveReportExt)
		name, whole := d.conductor(e)
		if name == "" {
			d.warn("the backlog conductor's name could not be read, so its report " + f + " is not collected")
			continue
		}
		byName = append(byName, collected.Report{Conductor: name, File: f, Time: info.ModTime()})
		byFull = append(byFull, collected.Report{Conductor: whole, File: f, Time: info.ModTime()})
		epic[f], full[f] = e, whole
	}
	open := map[string]bool{}
	for _, r := range collected.Uncollected(byFull, rows) {
		open[r.File] = true
	}
	var out []drive.Report
	var needs []string
	for _, r := range collected.Uncollected(byName, rows) {
		if !open[r.File] || !holds.collectable(epic[r.File], r.Conductor) {
			continue
		}
		kept := d.path(driveReportDir, epic[r.File]+"-"+r.Time.UTC().Format(driveKeptLayout)+boardFileExt)
		if why := d.keep(r.File, kept, d.unreviewed(epic[r.File], r.Time)+d.redRunsLeft(epic[r.File], r.Time)); why != "" {
			needs = append(needs, "report: "+full[r.File]+" reported in "+r.File+", but it could not be kept, so it was not collected: "+why)
			continue
		}
		out = append(out, drive.Report{Conductor: full[r.File], Kept: kept, Epic: epic[r.File]})
	}
	return out, needs, nil
}

// conductor is epic's conductor's agent name and its full name: conduct-<epic> as agent_name cuts it,
// or for the backlog conductor_name's, which bin/swarm.sh _conductor backlog prints ("" when that fails).
func (d driveTick) conductor(epic string) (name, full string) {
	if epic != driveBacklog {
		return agentnames.Cut(driveConductor+epic, report.AgentNameMax), driveConductor + epic
	}
	var out bytes.Buffer
	if d.quiet().swarm(&out, "_conductor", driveBacklog) != 0 {
		return "", ""
	}
	name = strings.TrimSpace(out.String())
	return name, name
}

// driveHolds is what a tick reads to decide whether a reported conductor still holds something open
// (drive.Collectable): the board's stories with their epic:, repo: and prs:, the open PRs of each repo,
// and herdr's conductors. Each is read once a tick, and only when a report waits to be collected.
type driveHolds struct {
	d   driveTick
	src driveStalls

	stories   []driveStory
	storiesOK bool
	read      bool // stories read, whatever came of it

	repos map[string]driveRepoRead // each checkout's owner/repo, by checkout
	open  map[string]driveOpenRead // each owner/repo's open PRs, by owner/repo

	agents   []stalls.Agent
	agentsOK bool
	listed   bool // herdr read, whatever came of it
}

// driveStory is a board story's slug, epic:, repo: and prs:.
type driveStory struct{ slug, epic, repo, prs string }

// driveRepoRead is a checkout's owner/repo, or why it could not be read.
type driveRepoRead struct{ repo, why string }

// driveOpenRead is a repo's open PRs (drive.OpenHeads), or why they could not be read.
type driveOpenRead struct {
	heads map[string]string
	why   string
}

// collectable reports whether the conductor of epic (drive.Backlog for the backlog's), which herdr
// names name, may be closed (drive.Collectable over what reported reads). A read that fails leaves it
// open and says so on stderr.
func (h *driveHolds) collectable(epic, name string) bool {
	r, why := h.reported(epic, name)
	if why != "" {
		h.d.warn(why + ", so conductor " + name + " is not collected")
		return false
	}
	return drive.Collectable(r)
}

// reported reads what drive.Collectable takes for the conductor of epic named name: the stories of its
// epic, with the open PRs of the repo each names and of each repo a PR in its prs: is in, the open PRs
// of the project's repo when the board is in it (the one place a finish PR opens), and herdr's status
// for name. Its string is why a read failed, or why a prs: word is no GitHub PR URL, and "" when none did.
func (h *driveHolds) reported(epic, name string) (drive.Reported, string) {
	r := drive.Reported{Epic: epic, Open: map[string]map[string]string{}}
	stories, ok := h.board()
	if !ok {
		return r, "the board's stories could not be read"
	}
	reader := stallsRead{c: h.d.quiet()}
	for _, s := range stories {
		if s.epic != epic && (epic != drive.Backlog || s.epic != "") {
			continue
		}
		p := drive.StoryPRs{Slug: s.slug, PRs: drive.PRWords(s.prs)}
		var why string
		if p.Repo, why = h.repoOf(reader.checkout(s.repo)); why != "" {
			return r, why
		}
		repos := []string{p.Repo}
		for _, u := range p.PRs {
			in, ok := drive.PRRepo(u)
			if !ok {
				return r, "story " + s.slug + "'s prs: names " + strconv.Quote(u) + ", which is no GitHub PR URL"
			}
			repos = append(repos, in)
		}
		for _, repo := range repos {
			if why := h.heads(r.Open, repo); why != "" {
				return r, why
			}
		}
		r.Stories = append(r.Stories, p)
	}
	if h.d.c.frame.boardInRepo && epic != drive.Backlog {
		var why string
		if r.Board, why = h.repoOf(h.d.c.frame.project); why != "" {
			return r, why
		}
		if why := h.heads(r.Open, r.Board); why != "" {
			return r, why
		}
	}
	agents, ok := h.conductors()
	if !ok {
		return r, "herdr agent list could not be read"
	}
	for _, a := range agents {
		if a.Name == name {
			r.Status = a.Status
		}
	}
	return r, ""
}

// board is the board's stories, read once, and false when the folder or a story cannot be read.
func (h *driveHolds) board() ([]driveStory, bool) {
	if h.read {
		return h.stories, h.storiesOK
	}
	h.read = true
	f := h.d.c.frame
	fm := frontmatter.Reader{Store: h.d.c.store, Board: f.board, ProjectDir: f.project}
	files, err := h.d.c.store.Glob(filepath.Join(f.board, "stories"), "*"+boardFileExt)
	if err != nil {
		return nil, false
	}
	for _, p := range files {
		if filepath.Base(p) == "README.md" {
			continue
		}
		s := driveStory{slug: strings.TrimSuffix(filepath.Base(p), boardFileExt)}
		for key, into := range map[string]*string{"epic": &s.epic, "repo": &s.repo, "prs": &s.prs} {
			v, _, err := fm.GetFM(p, key)
			if err != nil {
				return nil, false
			}
			*into = strings.TrimSpace(string(v))
		}
		s.repo = strings.NewReplacer(`"`, "", "'", "").Replace(s.repo) // quotes dropped, as bash drops them from repo:
		h.stories = append(h.stories, s)
	}
	h.storiesOK = true
	return h.stories, true
}

// repoOf is the owner/repo the GitHub origin of the checkout src names, read once, and why it could
// not be read, or "".
func (h *driveHolds) repoOf(src string) (string, string) {
	if got, ok := h.repos[src]; ok {
		return got.repo, got.why
	}
	var got driveRepoRead
	res, err := h.src.repo.Run(iface.GitCall{Dir: src, Bound: stallsGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || res.Code != 0 || res.TimedOut {
		got.why = src + " has no origin git could read"
	} else if name, ok := stalls.RepoOf(res.Stdout); ok {
		got.repo = name
	} else {
		got.why = src + "'s origin is not on GitHub"
	}
	if h.repos == nil {
		h.repos = map[string]driveRepoRead{}
	}
	h.repos[src] = got
	return got.repo, got.why
}

// heads puts the open PRs of the GitHub repo name (drive.OpenHeads), read once, into open, and says
// why they could not be read, or "": the gh budget .swarm/gh-rate says is spent, or a gh pr list that
// failed.
func (h *driveHolds) heads(open map[string]map[string]string, name string) string {
	got, ok := h.open[name]
	if !ok {
		got = h.readOpen(name)
		if h.open == nil {
			h.open = map[string]driveOpenRead{}
		}
		h.open[name] = got
	}
	open[name] = got.heads
	return got.why
}

// readOpen is heads' one gh pr list of the repo name.
func (h *driveHolds) readOpen(name string) driveOpenRead {
	if why := (stallsRead{c: h.d.quiet()}).spent(float64(h.d.now.UnixNano()) / float64(time.Second)); why != "" {
		return driveOpenRead{why: why}
	}
	ctx, cancel := context.WithTimeout(context.Background(), stallsGhBound)
	defer cancel()
	got := h.src.host.Run(ctx, "pr", "list", "-R", name, "--state", "open", "--limit", stallsPRLimit,
		"--json", "url,headRefName,isCrossRepository")
	if got.NoStart != nil || got.CutShort || got.Exit != 0 {
		return driveOpenRead{why: "gh pr list -R " + name + " failed"}
	}
	heads, err := drive.OpenHeads(got.Stdout)
	if err != nil {
		return driveOpenRead{why: "gh pr list -R " + name + ": " + err.Error()}
	}
	return driveOpenRead{heads: heads}
}

// conductors is the conductors herdr lists in this project's panes, read once, and false when herdr
// could not be read.
func (h *driveHolds) conductors() ([]stalls.Agent, bool) {
	if h.listed {
		return h.agents, h.agentsOK
	}
	h.listed = true
	list, err := h.src.runner.Agents(stallsHerdrBound)
	if err != nil {
		return nil, false
	}
	agents, err := stalls.Conductors(list, stallsRead{c: h.d.quiet()}.ownPanes())
	if err != nil {
		return nil, false
	}
	h.agents, h.agentsOK = agents, true
	return agents, true
}

// lead is each story and epic on the board whose kind: is lead, with its status:. Its error is for a
// stories or epics folder that cannot be listed, or a board file that cannot be read.
func (d driveTick) lead() ([]drive.LeadItem, error) {
	f := d.c.frame
	r := frontmatter.Reader{Store: d.c.store, Board: f.board, ProjectDir: f.project}
	var out []drive.LeadItem
	for _, dir := range []string{"stories", "epics"} {
		// Glob, and stalls' reads, give no match for a folder that cannot be listed, which would read
		// as an epic with no stories left: a folder ReadDir cannot list stops the tick before it plans.
		if _, err := d.c.store.ReadDir(filepath.Join(f.board, dir)); err != nil {
			return nil, fmt.Errorf("the board's %s folder cannot be listed (%w)", dir, err)
		}
		files, err := d.c.store.Glob(filepath.Join(f.board, dir), "*"+boardFileExt)
		if err != nil {
			return nil, err
		}
		for _, p := range files {
			if filepath.Base(p) == "README.md" {
				continue
			}
			kind, _, err := r.GetFM(p, "kind")
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(string(kind)) != driveLeadKind {
				continue
			}
			status, _, err := r.GetFM(p, "status")
			if err != nil {
				return nil, err
			}
			out = append(out, drive.LeadItem{Slug: strings.TrimSuffix(filepath.Base(p), boardFileExt),
				Status: strings.TrimSpace(string(status))})
		}
	}
	return out, nil
}

// stalls is swarm.sh stalls' lines, from its entry run in-process with its stdout kept. A run that
// fails gives the lines it printed, and says so.
func (d driveTick) stalls(src driveStalls) []string {
	var out bytes.Buffer
	sub := d.quiet()
	sub.stdout = &out
	if code := stallsCmd(sub, src.host, src.repo, src.runner); code != 0 {
		d.warn(fmt.Sprintf("swarm.sh stalls failed (exit %d), so no conductor is woken and no step-up resumed from its lines", code))
		return nil
	}
	var lines []string
	for _, l := range strings.Split(out.String(), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// tidyMinutes is the tidy_minutes setting, or its default when the frame holds no whole number above 0.
func (d driveTick) tidyMinutes() int {
	if n, err := strconv.Atoi(d.c.frame.setting(driveTidyKey)); err == nil && n > 0 {
		return n
	}
	s, _ := config.Defaults().Get(driveTidyKey)
	n, _ := strconv.Atoi(s.Value)
	return n
}

// driveTimes is when tidy and a collect last ran, from events.tsv: a tidy is a swarm.sh tidy --yes
// line or the drive's own, whatever its outcome, so a failing tidy waits for the timer like any other;
// a collect is an ok close of a conductor. events.tsv has no line that tells a release from another
// merge, so Release stays zero and the tidy timer covers a release.
func driveTimes(rows [][]string) drive.Times {
	var t drive.Times
	for _, row := range rows {
		at, ok := driveRowTime(row)
		if !ok {
			continue
		}
		cmd, target := row[1], row[2]
		switch {
		case cmd == driveTidyCmd || cmd == driveEvent && target == string(drive.KindTidy):
			if at.After(t.Tidy) {
				t.Tidy = at
			}
		case (cmd == driveCloseCmd || strings.HasPrefix(cmd, driveCloseCmd+":")) && strings.HasPrefix(target, driveConductor) &&
			eventsoutcome.Outcome(row) == driveOK:
			if at.After(t.Collect) {
				t.Collect = at
			}
		}
	}
	return t
}

// driveResumes is how many times the drive resumed each story's failed step-up since it first failed
// (drive.StepUpLogs' Tries), by slug.
func driveResumes(rows [][]string) map[string]int {
	out := map[string]int{}
	for slug, l := range drive.StepUpLogs(rows) {
		if l.Failed {
			out[slug] = l.Tries
		}
	}
	return out
}

// driveWoken is each conductor that a `drive tell` line at or after since names, once, in file order,
// when its last such line is ok, or is started with no ok or failed line after it: the tick that sent
// it was killed while the note landed. A failed tell woke nobody.
func driveWoken(rows [][]string, since time.Time) []string {
	var order []string
	last := map[string]string{}
	for _, row := range rows {
		at, ok := driveRowTime(row)
		if !ok || row[1] != driveEvent || row[2] != string(drive.KindWake) || at.Before(since.Truncate(time.Second)) {
			continue
		}
		c := eventsoutcome.Fields(row)[driveOnField]
		if c == "" {
			continue
		}
		if _, seen := last[c]; !seen {
			order = append(order, c)
		}
		last[c] = eventsoutcome.Outcome(row)
	}
	var out []string
	for _, c := range order {
		if last[c] == driveOK || last[c] == driveStarted {
			out = append(out, c)
		}
	}
	return out
}

// driveConductTried is when the drive last ran each epic's conduct, ok or failed: the time of the last
// `drive conduct` line that names it in on=.
func driveConductTried(rows [][]string) map[string]time.Time {
	out := map[string]time.Time{}
	for _, row := range rows {
		at, ok := driveRowTime(row)
		if !ok || row[1] != driveEvent || row[2] != string(drive.KindConduct) {
			continue
		}
		if e := eventsoutcome.Fields(row)[driveOnField]; e != "" && at.After(out[e]) {
			out[e] = at
		}
	}
	return out
}

// stopped is why no conductor may start now, as conduct_ready reads it, or "": herdr's agent list
// could not be read, so which conductors run is not known; or a conductor in this project's panes
// with no report (by the agent name each report's conductor has, as _next-front reads them, the cut
// one or the backlog's), whose turn ended (herdr shows it idle or done), shows its pane stopped on an
// expired login or an API error (screen.StuckKind), which would stop a new one too. A pane read that
// fails or is cut short stops every start too, as conduct_ready's cut read does: it could hide a stop.
func (h *driveHolds) stopped() string {
	agents, ok := h.conductors()
	if !ok {
		return "herdr agent list could not be read, so which conductors run is not known"
	}
	reports, err := h.d.quiet().nextFrontReports()
	if err != nil {
		return "the conductors' reports could not be listed, so which conductors stopped is not known"
	}
	reported := map[string]bool{}
	for _, r := range reports {
		reported[r.Conductor] = true
	}
	for _, a := range agents {
		if reported[a.Name] || a.Status != driveTurnIdle && a.Status != driveTurnDone {
			continue
		}
		text, cut, err := h.src.runner.ReadPane(a.Name, stallsHerdrBound)
		if err != nil || cut {
			return a.Name + "'s pane could not be read, so whether it stopped on an expired login or an API error is not known"
		}
		switch screen.StuckKind(text) {
		case screen.KindLogin:
			return a.Name + " stopped on an expired login, which would stop a new one too"
		case screen.KindAPIError:
			return a.Name + " stopped on an API error, which would stop a new one too"
		}
	}
	return ""
}

// front is the epics next's conduct and finish lines name (next.FrontConducts and next.FrontFinishes
// over what _next-front reads: the board, the tab records in .swarm/state, the conductors' reports and
// events.tsv). Each conduct has whether its last report is stale (driveStale), and each finish whether
// the drive may finish it (granted). It is every such epic, red main or not: a conductor builds a
// fix-main first, and a finish opens a board PR that nothing merges unasked. A read that fails is
// warned of and gives none, so no conductor starts and no epic is finished.
func (d driveTick) front() ([]drive.Conduct, []drive.Finish) {
	c := d.quiet()
	o, err := unblockscan.NewOpener(unblockscan.Board{
		Reader:  frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Planned: c.epicPlanned,
	})
	if err != nil {
		d.warn("the board could not be read, so no conductor is started and no epic finished: " + err.Error())
		return nil, nil
	}
	records, err := next.FrontReadRecords(c.store, c.frame.project+nextFrontStateDir)
	if err != nil {
		d.warn("the tab records could not be read, so no conductor is started and no epic finished: " + err.Error())
		return nil, nil
	}
	reports, err := c.nextFrontReports()
	if err != nil {
		d.warn("the conductors' reports could not be read, so no conductor is started and no epic finished: " + err.Error())
		return nil, nil
	}
	b := next.FrontBoard{Opener: o, Records: records, Reported: c.nextFrontReported, Reports: reports, Events: c.nextFrontEvents(), Held: c.nextFrontHeld()}
	epics, err := next.FrontConducts(b)
	if err != nil {
		d.warn("the board could not be read, so no conductor is started and no epic finished: " + err.Error())
		return nil, nil
	}
	ends, err := next.FrontFinishes(b)
	if err != nil {
		d.warn("the board could not be read, so no conductor is started and no epic finished: " + err.Error())
		return nil, nil
	}
	var conducts []drive.Conduct
	for _, e := range epics {
		report := c.frame.project + nextFrontReportPrefix + e + nextFrontReportSuffix
		conducts = append(conducts, drive.Conduct{Epic: e, Report: report, Stale: d.stale(o, e, report), Reported: c.nextFrontReported(e)})
	}
	var finishes []drive.Finish
	for _, e := range ends {
		ok, why := d.granted(e)
		finishes = append(finishes, drive.Finish{Epic: e, Granted: ok, Why: why})
	}
	return conducts, finishes
}

// The setting that lets the lead set an epic active alone, the value that turns it on, and the grant
// of an agreed HLD that lets the swarm plan, set active and finish its epics unasked.
const (
	driveLeadEpicsKey = "lead_epics"
	driveSettingOn    = "on"
	driveGrantEpics   = "epics"
)

// granted reports whether the drive may finish epic unasked: lead_epics = on, or swarm.sh grants
// <epic> names epics among the grants of the agreed HLD over it. It says why when the grants could
// not be read, or "".
func (d driveTick) granted(epic string) (bool, string) {
	if d.c.frame.setting(driveLeadEpicsKey) == driveSettingOn {
		return true, ""
	}
	var out bytes.Buffer
	if code := d.quiet().swarm(&out, driveGrantsForm, epic); code != 0 {
		return false, "swarm.sh grants " + epic + " failed (exit " + strconv.Itoa(code) + ")"
	}
	// Its first line is the HLD, or none; each line after it is one grant.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	return lines[0] != driveGrantsNone && slices.Contains(lines[1:], driveGrantEpics), ""
}

// stale is conduct_stop's report rule for epic: true when its report is there and nothing is newer
// than it among the .md files under the board's stories and epics folders, those two folders
// themselves, the epic's board state file and the board state file of each story of it. A folder
// that cannot be listed counts as nothing newer, as bash's find with its errors dropped does.
func (d driveTick) stale(o *unblockscan.Opener, epic, report string) bool {
	st, f := d.c.store, d.c.frame
	info, err := st.Stat(report)
	if err != nil {
		return false
	}
	at := info.ModTime()
	state := filepath.Join(f.project, ".swarm", "board-state")
	paths := []string{filepath.Join(f.board, "stories"), filepath.Join(f.board, "epics"), filepath.Join(state, "epics", epic)}
	for _, s := range o.Stories() {
		if e, err := o.FM(s, "epic"); err == nil && e == epic {
			paths = append(paths, filepath.Join(state, "stories", strings.TrimSuffix(filepath.Base(s), boardFileExt)))
		}
	}
	for _, p := range paths {
		if info, err := st.Stat(p); err == nil && info.ModTime().After(at) {
			return false
		}
	}
	for _, dir := range paths[:2] {
		files, err := st.WalkFiles(dir, boardFileExt)
		if err != nil {
			continue
		}
		for _, t := range files {
			if t.After(at) {
				return false
			}
		}
	}
	return true
}

// driveRowTime is an events.tsv row's time, and false for a row too short to have a target or whose
// time does not parse.
func driveRowTime(row []string) (time.Time, bool) {
	if len(row) < 3 {
		return time.Time{}, false
	}
	t, err := time.Parse(driveTimeLayout, row[0])
	return t, err == nil
}

// run runs one planned action through swarm.sh, logs it and prints its line, and reports whether it
// ran and exited 0. A wake writes its note first; when that fails, the form does not run. A collect's
// report was kept already (reports).
func (d driveTick) run(a drive.Action) bool {
	args := a.Args()
	if len(args) == 0 {
		return false // no kind outside drive.Kinds has a form
	}
	why := ""
	if a.Kind == drive.KindWake || a.Kind == drive.KindStepUp {
		// Logged before the form, so a tick killed while the note lands sends no second one
		// (driveWoken), and one killed in a resume still counts it towards drive.MaxResumes
		// (driveResumes); with no such line a kill could do either, so the form does not run.
		if err := d.log.Append(clock.Real(), driveEvent, string(a.Kind), driveStarted, driveOnField+"="+a.Target); err != nil {
			why = "its started line could not be logged: " + err.Error()
		} else if a.Kind == drive.KindWake {
			why = d.write(a.File, []byte(driveNote))
		}
	}
	outcome, line := driveOK, "drive: "+strings.Join(args, " ")
	var fields []string
	if a.Target != "" {
		fields = append(fields, driveOnField+"="+a.Target)
	}
	if why == "" {
		if code := d.form(args[0], args[1:]...); code != 0 {
			why = "exit " + strconv.Itoa(code)
			fields = append(fields, "exit="+strconv.Itoa(code))
		}
	}
	if why != "" {
		outcome = driveFailed
		line += " failed (" + why + ")"
	}
	if err := d.log.Append(clock.Real(), driveEvent, string(a.Kind), outcome, fields...); err != nil {
		d.warn("its " + string(a.Kind) + " line could not be logged: " + err.Error())
	}
	_, _ = fmt.Fprintln(d.c.stdout, line)
	return why == ""
}

// keep copies the report file to kept, with extra after it, and says why it could not, or "".
func (d driveTick) keep(file, kept, extra string) string {
	data, err := d.c.store.ReadFile(file)
	if err != nil {
		return "it could not be read: " + err.Error()
	}
	return d.write(kept, append(data, extra...))
}

// unreviewed is the section a kept report of epic (driveBacklog for the backlog's), written at at,
// gains for the PRs review-agent recorded in .swarm/unreviewed/ as ones no review agent reviews
// (review.UnreviewedSection): every record of the conductor's group made by at, until the lead
// deletes its file. A record file that cannot be read is warned of and left out, so the report is
// still kept.
func (d driveTick) unreviewed(epic string, at time.Time) string {
	return d.recordSection(unreviewedDir, epic, at, review.UnreviewedSection)
}

// redRunsLeft is the section a kept report of epic, written at at, gains for the red runs a review
// agent's _red-runs recorded in .swarm/red-runs/ as left open (review.RedRunsSection), read as
// unreviewed reads its records.
func (d driveTick) redRunsLeft(epic string, at time.Time) string {
	return d.recordSection(redRunsDir, epic, at, review.RedRunsSection)
}

// recordSection is section's text for the records of epic's group (review.NoEpic for driveBacklog)
// in the files of dir, under the project, made by at. A file that cannot be read is warned of and left
// out, and a dir that cannot be listed gives "", so the report is still kept.
func (d driveTick) recordSection(dir, epic string, at time.Time, section func([]review.Unreviewed, string, time.Time) string) string {
	group := epic
	if epic == driveBacklog {
		group = review.NoEpic
	}
	files, err := d.c.store.Glob(filepath.Join(d.c.frame.project, dir), "*")
	if err != nil {
		d.warn("the records in " + dir + " could not be listed, so the report of " + epic + " names none: " + err.Error())
		return ""
	}
	var records []review.Unreviewed
	for _, f := range files {
		data, err := d.c.store.ReadFile(f)
		if err != nil {
			d.warn("the record " + f + " could not be read, so the report of " + epic + " leaves it out: " + err.Error())
			continue
		}
		records = append(records, review.ParseUnreviewed(filepath.Base(f), string(data))...)
	}
	return section(records, group, at)
}

// write makes path hold data, its folder made first, and says why it could not, or "".
func (d driveTick) write(path string, data []byte) string {
	if err := d.c.store.MkdirAll(filepath.Dir(path)); err != nil {
		return path + " could not be written: " + err.Error()
	}
	if err := d.c.store.WriteAtomic(path, data); err != nil {
		return path + " could not be written: " + err.Error()
	}
	return ""
}

// needs prints `need: <line>` for each of this tick's need lines the last tick did not print, and
// keeps this tick's lines as the seen set. It reports whether it printed one.
func (d driveTick) needs(needs []string) bool {
	seen := map[string]bool{}
	if data, err := d.c.store.ReadFile(d.path(driveSeenFile)); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			seen[l] = l != ""
		}
	}
	fresh, next := drive.NewNeeds(needs, seen)
	for _, n := range fresh {
		_, _ = fmt.Fprintln(d.c.stdout, "need: "+n)
	}
	var keep []string
	for _, n := range needs {
		if next[n] {
			keep = append(keep, n)
			next[n] = false // each once
		}
	}
	text := strings.Join(keep, "\n")
	if text != "" {
		text += "\n"
	}
	if why := d.write(d.path(driveSeenFile), []byte(text)); why != "" {
		d.warn("the need lines it printed could not be kept, so the next tick prints them again: " + why)
	}
	return len(fresh) > 0
}
