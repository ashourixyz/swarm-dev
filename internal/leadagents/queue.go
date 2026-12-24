package leadagents

// queue.go is the lead's queue, from lead_queue in bin/lib/lifecycle.sh: the held: and escalated:
// lines, then every producer's lines in the bash's order, each with the failure rule lead_queue
// gave it. The _lead-queue entry (cmd/swarm/lead_queue.go) runs it, and lead_queue is now that entry's
// one-line wrapper.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The words of the queue's own lines, and the tail its idle warning ends with.
const (
	queueHeld      = "held: "
	queueEscalated = "escalated: "
	queueIdle      = "idle: "
	queueIdleTail  = "the idle: lines the last poll saw stand"
	queueStoryExt  = ".md"
)

// QueueProducer gives a producer's lines, and the status it ended with: 0, or the status of a
// checked call that failed or of a die in its bash.
type QueueProducer func() ([]string, int)

// QueueDeps is what Queue reads: the queue's own reads, then the producers in the order they print.
type QueueDeps struct {
	Store    iface.Store
	LeadSeen string // LEAD_SEEN: the queue wait --lead's last poll read
	// Warn writes one line on stderr.
	Warn func(line string)
	// Holds is protected_holds, with its stderr dropped when quiet is set, and its status.
	Holds func(quiet bool) (string, int)
	// Stories is `board stories`: the story files, in the board's order.
	Stories func() []string
	// HeldFor is `get_fm <story> held_for`: the cause the story is held for, "" for none, and the
	// read's status.
	HeldFor func(story string) (string, int)
	// Escalated is is_escalated: whether a story the lead was handed is ready.
	Escalated func(story string) bool
	// Review is the review items' kept: and merge: lines over the holds (_review-lines).
	Review func(holds string) ([]string, int)
	// Idle is idle_warned with its tail: the idle: lines, or the warning it fails with.
	Idle func(tail string) ([]string, error)
	// NoAgent is `no_agent_lines record`: its status, 2 when it could not check, fails nothing.
	NoAgent QueueProducer
	// Stop, ReviewIdle and Plans are stop_lines, review_idle_lines and plan_lines.
	Stop, ReviewIdle, Plans QueueProducer
	// Stuck is stuck_lines: its lines, the PR URLs they name, and its status.
	Stuck func() (Stuck, int)
	// PRs is pr_lines over the PR URLs Stuck named, which its conflict: lines skip, and the unsettled
	// conflicts Stuck named, whose conflict: lines it holds back.
	PRs func(stuck, unsettled []string) ([]string, int)
	// QueueDropped, Restack, MainRed, Reported, Sign and Unpushed are queue_dropped_lines,
	// restack_lines, main_red_lines, reported_lines, sign_blocked_lines and unpushed_lines.
	QueueDropped, Restack, MainRed, Reported, Sign, Unpushed QueueProducer
	// IdleBuilder is the idle-builder: lines (IdleBuilderLines), given the slugs this poll's stuck: and
	// unpushed: lines named, so a builder one of them names gets only that line.
	IdleBuilder func(named []string) ([]string, int)
	// ToLead is the note: lines of the conductors' notes to the lead (ToLeadLines), which no bash read.
	ToLead QueueProducer
}

// Queue gives one line per item waiting on the lead, as wait --lead prints it, and its status:
//
//   - The holds are read twice, quiet the first time, since a merge's reconcile can remove a state
//     file mid-read; only a second failure fails the queue, with its status.
//   - held: <slug> (<cause>) for each story with held_for:, else escalated: <slug> for one escalated.
//     A held_for: read that fails fails the queue with its status.
//   - Then the review lines over the holds, the idle: lines, the no-agent lines, then stop, review-idle,
//     plan, stuck, PR, queue-dropped, restack, main-red, reported, sign-blocked, unpushed, idle-builder
//     and note lines. The idle-builder: lines get the slugs the stuck: and unpushed: lines named.
//   - A failed idle check warns on stderr and gives the idle: lines LEAD_SEEN has, so the queue keeps
//     what the last poll saw. A no-agent status, whatever it is, fails nothing.
//   - Every other producer's failure fails the queue with its status: no later producer runs.
//
// A failed queue's lines are those printed before it ended, as the bash's stdout had them; its
// caller keeps LEAD_SEEN as the last good read left it.
func Queue(d QueueDeps) ([]string, int) {
	holds, rc := d.Holds(true)
	if rc != 0 {
		if holds, rc = d.Holds(false); rc != 0 {
			return nil, rc
		}
	}
	var out []string
	for _, f := range d.Stories() {
		held, rc := d.HeldFor(f)
		if rc != 0 {
			return out, rc
		}
		slug := queueSlug(f)
		if held != "" {
			out = append(out, queueHeld+slug+" ("+held+")")
		} else if d.Escalated(f) {
			out = append(out, queueEscalated+slug)
		}
	}
	lines, rc := d.Review(holds)
	if out = append(out, lines...); rc != 0 {
		return out, rc
	}
	if lines, err := d.Idle(queueIdleTail); err != nil {
		d.Warn(err.Error())
		out = append(out, queueSeen(d.Store, d.LeadSeen, queueIdle)...)
	} else {
		out = append(out, lines...)
	}
	lines, _ = d.NoAgent()
	out = append(out, lines...)
	for _, p := range []QueueProducer{d.Stop, d.ReviewIdle, d.Plans} {
		if lines, rc = p(); rc != 0 {
			return append(out, lines...), rc
		}
		out = append(out, lines...)
	}
	stuck, rc := d.Stuck()
	if out = append(out, stuck.Lines...); rc != 0 {
		return out, rc
	}
	if lines, rc = d.PRs(stuck.PRs, stuck.Unsettled); rc != 0 {
		return append(out, lines...), rc
	}
	out = append(out, lines...)
	for _, p := range []QueueProducer{d.QueueDropped, d.Restack, d.MainRed, d.Reported, d.Sign, d.Unpushed} {
		if lines, rc = p(); rc != 0 {
			return append(out, lines...), rc
		}
		out = append(out, lines...)
	}
	// lines is the last producer's, the unpushed: lines.
	idle := func() ([]string, int) { return d.IdleBuilder(queueNamed(slices.Concat(stuck.Lines, lines))) }
	for _, p := range []QueueProducer{idle, d.ToLead} {
		if lines, rc = p(); rc != 0 {
			return append(out, lines...), rc
		}
		out = append(out, lines...)
	}
	return out, 0
}

// queueNamed is the slug each line names, its second word: `stuck: <slug> ...`, `unpushed: <slug> ...`.
func queueNamed(lines []string) []string {
	var slugs []string
	for _, l := range lines {
		if f := strings.Fields(l); len(f) > 1 {
			slugs = append(slugs, f[1])
		}
	}
	return slugs
}

// queueSlug is `basename <story> .md`: the file's name less its .md, kept whole when that is all.
func queueSlug(story string) string {
	b := filepath.Base(story)
	if b == queueStoryExt {
		return b
	}
	return strings.TrimSuffix(b, queueStoryExt)
}

// queueSeen is `grep '^<prefix>' <seen>`: the lines of the file that start with prefix, none for a
// file that cannot be read.
func queueSeen(store iface.Store, seen, prefix string) []string {
	var kept []string
	for _, l := range signLines(store, seen) {
		if strings.HasPrefix(l, prefix) {
			kept = append(kept, l)
		}
	}
	return kept
}
