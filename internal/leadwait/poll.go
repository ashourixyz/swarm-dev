package leadwait

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// The run's files and folders, under the project folder.
const (
	pollSeen   = ".swarm/lead/seen"  // the queue at the last good poll (LEAD_SEEN)
	pollPRs    = ".swarm/lead/prs"   // the open story PRs the last heads pass read (LEAD_PRS)
	pollReads  = ".swarm/lead/reads" // the poll's pane reads, emptied at its start and end (LEAD_READS)
	pollBriefs = ".swarm/briefs"     // where the .unsent markers sit
	pollTells  = ".swarm/tells"      // the queued tells: the strays step runs only while it is a folder
)

// pollUnsent matches an .unsent marker in pollBriefs.
const pollUnsent = "*.unsent"

// pollPromptLine starts a prompt: line in seen.
const pollPromptLine = "prompt: "

// pollReadWait is RESEND_PASS_WAIT: how long after the reads folder is emptied the resend pass and
// the prompt lines may start a pane read.
const pollReadWait = 20 * time.Second

// The drive tick's warning when it failed with anything but DriveNeed.
const pollTickFailed = "warning: wait --lead: the drive's tick failed (exit %d); the wait goes on\n"

// Reads are the poll's one read folder and read deadline, shared by the resend pass and the prompt
// lines, which read no pane twice in a poll. Dir is "" when the folder could not be made.
type Reads struct {
	Dir      string
	Deadline time.Time
}

// Procs is poll_ps: the poll's one process list, read once and shared. The loop drops it as the
// resend pass starts, so a poll never takes the last one's.
type Procs struct {
	read func() (string, error)
	list string
	ok   bool
}

// List is the poll's process list, read now when the poll has none yet or fresh asks for a new read,
// which the poll's later readers then share. False when the read fails, keeping no list.
func (p *Procs) List(fresh bool) (string, bool) {
	if p.ok && !fresh {
		return p.list, true
	}
	p.ok = false
	list, err := p.read()
	if err != nil {
		return "", false
	}
	p.list, p.ok = list, true
	return list, true
}

// do runs step unless a signal came before it, then takes a signal that came while it ran, as bash runs
// a trap between its commands, once the foreground one ends. Once a signal is kept, no step runs.
func (r *loopRun) do(step func()) {
	r.catch()
	if r.sig != 0 {
		return
	}
	step()
	r.catch()
}

// poll is lead_poll: a tick of the drive, then one read of the queue (wake). end is true when the
// run ends here, with code: 0 when the drive printed a need: line or the queue printed an item, the
// queue's code when it failed, a signal's.
func (r *loopRun) poll(quiet bool) (end bool, code int) {
	need := r.tick()
	printed, queueRC := r.wake(quiet)
	switch {
	case r.sig != 0:
		return true, r.signalled()
	case printed || need:
		return true, 0
	case queueRC != 0:
		return true, queueRC
	}
	return false, 0
}

// tick is lead_drive: one tick unless the drive is off, with the load hold's word. True when it exited
// DriveNeed, having printed a need: line; any other failure is warned, and the poll goes on.
func (r *loopRun) tick() bool {
	if !r.v.drive {
		return false
	}
	held, rc := false, 0
	r.do(func() { held = r.d.LoadHeld() })
	r.do(func() {
		rc = r.d.Tick(held)
		r.ended = r.ended || rc == DriveNeed
	})
	if rc == DriveNeed {
		return true
	}
	if rc != 0 && r.sig == 0 {
		_, _ = fmt.Fprintf(r.d.Stderr, pollTickFailed, rc)
	}
	return false
}

// wake is lead_wake, up to the fold: the steps in their order, each one's failure letting the poll go
// on but the queue's, which ends the poll with its code before the reads and leaves seen as it was.
// printed is the fold's word.
func (r *loopRun) wake(quiet bool) (printed bool, queueRC int) {
	d := r.d
	agentsOK, merged := false, false
	r.do(func() { agentsOK = d.Agents() })
	r.do(func() { merged = d.Events() })
	if r.headsAt < 0 || merged || r.secs()-r.headsAt >= r.v.heads {
		r.headsAt = r.secs()
		r.heads()
	}
	r.do(func() { _ = d.FixRuns() })
	var lines string
	r.do(func() { lines, queueRC = d.Queue(r.prsAt) })
	if r.sig != 0 || queueRC != 0 {
		return false, queueRC
	}
	reads := r.readsStart()
	r.ps.ok = false
	r.do(func() { _ = d.Resend(reads, &r.ps) })
	if r.unsentMarked() {
		r.do(func() { lines = pollJoin(lines, d.Unsent()) })
	}
	wanted := !agentsOK || r.seenPrompt()
	if !wanted {
		r.do(func() { wanted = d.Wanted() })
	}
	if wanted {
		r.do(func() { lines = pollJoin(lines, d.Prompt(reads, &r.ps)) })
	}
	r.readsEnd()
	if r.isDir(pollTells) {
		r.do(func() { lines = pollJoin(lines, d.Strays()) })
	}
	if r.v.usage {
		r.do(func() { lines = pollJoin(lines, d.Usage()) })
	}
	r.do(func() {
		printed = d.Fold(lines, quiet)
		r.ended = r.ended || printed
	})
	return printed, 0
}

// heads is the heads pass: the heads, the open story PRs, the review-bot threads, the dropped PRs and
// the bases. The rows and their time are replaced only after a read that succeeded and a write that
// took; every other read keeps what it last read when it fails.
func (r *loopRun) heads() {
	d := r.d
	r.do(func() { _ = d.Heads() })
	r.do(func() {
		at := d.Now().Unix()
		rows, err := d.OpenPRs()
		if err == nil && d.Store.WriteAtomic(r.path(pollPRs), rows) == nil {
			r.prsAt = at
		}
	})
	r.do(func() { _ = d.Threads() })
	r.do(func() { _ = d.Dropped() })
	r.do(func() { _ = d.Bases() })
}

// readsStart empties the reads folder and starts the read deadline, the folder "" when it cannot be
// made.
func (r *loopRun) readsStart() Reads {
	dir := r.path(pollReads)
	_ = r.d.Store.RemoveAll(dir)
	if r.d.Store.MkdirAll(dir) != nil {
		dir = ""
	}
	return Reads{Dir: dir, Deadline: r.d.Now().Add(pollReadWait)}
}

// readsEnd empties the reads folder at the poll's end.
func (r *loopRun) readsEnd() {
	_ = r.d.Store.RemoveAll(r.path(pollReads))
}

// unsentMarked is true when an .unsent marker sits in the briefs folder.
func (r *loopRun) unsentMarked() bool {
	marks, err := r.d.Store.Glob(r.path(pollBriefs), pollUnsent)
	return err == nil && len(marks) > 0
}

// seenPrompt is true when seen holds a prompt: line, which the prompt lines keep or drop.
func (r *loopRun) seenPrompt() bool {
	data, err := r.d.Store.ReadFile(r.path(pollSeen))
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, pollPromptLine) {
			return true
		}
	}
	return false
}

// isDir is true when rel is a folder, a symlink to one too, as [[ -d ]] reads it.
func (r *loopRun) isDir(rel string) bool {
	info, err := r.d.Store.Stat(r.path(rel))
	return err == nil && info.IsDir()
}

// path is rel under the project folder.
func (r *loopRun) path(rel string) string {
	return filepath.Join(r.d.Project, rel)
}

// pollJoin is bash's `now="${now}${now:+${u:+$'\n'}}${u}"` over a step's $(...) output: u after now on
// a line of its own, with u's trailing newlines cut.
func pollJoin(now, u string) string {
	u = strings.TrimRight(u, "\n")
	if now != "" && u != "" {
		return now + "\n" + u
	}
	return now + u
}
