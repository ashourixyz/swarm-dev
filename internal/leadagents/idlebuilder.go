package leadagents

// idlebuilder.go is wait --lead's idle-builder: line: a builder that sits idle with uncommitted edits
// and no background task running, as three sat 3 h on test runs whose end was never delivered.
// Queue runs it after the unpushed: lines, and _lead-queue (cmd/swarm/lead_queue.go) wires its reads.

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The words of the line, the record and the LEAD_SEEN lines it reads.
const (
	idlebuilderPrefix  = "idle-builder: "
	idlebuilderMid     = " (idle "
	idlebuilderTail    = " min with uncommitted edits and no background task running), exit: swarm.sh tell "
	idlebuilderExit    = " nudge <file>"
	idlebuilderPrompt  = "prompt: "
	idlebuilderNoWork  = "-" // the record's own-work field for a builder with no session on record
	idlebuilderFields  = 3   // `<slug> <own work> <first idle poll>`
	idlebuilderSeconds = 60
)

// IdleBuilderCandidate is a ready story of an agent kind: its slug, its builder's name and worktree.
type IdleBuilderCandidate struct {
	Slug, Name, Worktree string
}

// IdleBuilderDeps is what IdleBuilderLines reads.
type IdleBuilderDeps struct {
	Store        iface.Store
	Record       string   // .swarm/lead/idle-builders: `<slug> <own work or -> <first idle poll>` a line
	LeadSeen     string   // LEAD_SEEN: the queue wait --lead's last poll read
	Named        []string // the slugs a stuck: or unpushed: line named this poll
	QueueMinutes int64    // queue_minutes
	Now          int64    // the poll's time, epoch seconds
	AgentsOK     bool     // LEAD_AGENTS_OK: the poll read herdr's agent list
	// Candidates is each ready story of an agent kind, with its builder.
	Candidates func() []IdleBuilderCandidate
	// Pane is `list_field <name> pane_id` over the poll's list: the agent's pane, "" for none.
	Pane func(name string) string
	// Idle is whether the builder's state is idle; an error is a read that failed.
	Idle func(name string) (bool, error)
	// OwnWork is the newest own work of the builder's session, epoch seconds, and false with no
	// session on record; an error is a read that failed.
	OwnWork func(name string) (int64, bool, error)
	// Tasks is whether any background task of the builder's session counts as running.
	Tasks func(name string) (bool, error)
	// TestRun is whether a test suite runs under the pane's shell, read within bound.
	TestRun func(pane string, bound time.Duration) bool
	// Git runs one git read, killing it once its Bound passes, as Repo.Run does.
	Git func(call iface.GitCall) (iface.GitResult, error)
}

// idlebuilderRun is one poll's state: its deps, LEAD_SEEN's lines, the old record by slug, and what
// it gives.
type idlebuilderRun struct {
	d     IdleBuilderDeps
	seen  []string
	old   map[string][]string
	rec   strings.Builder
	lines []string
}

// IdleBuilderLines gives one line for each ready story's builder idle with uncommitted edits and no
// background task running since the poll that first saw it so, QueueMinutes or more ago:
//
//	idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: swarm.sh tell <slug> nudge <file>
//
// N is QueueMinutes, never the minutes that passed, so the line reads the same each poll and wakes the
// lead once. The clock is the lead's own sight of the builder, never its own work's time, so a task
// that ended a moment ago never counts as long idle. Record holds the clock, rewritten each poll that changes it: a
// builder seen working, with a task running, a test run, newer own work or another line to the lead
// loses its record, so its clock starts again. The checks go cheapest first: in the poll's herdr list, idle, named by no stuck:
// or unpushed: line this poll, no prompt: line in LEAD_SEEN, its own work, its tasks; then, once its
// record is due, the test run and its worktree's git status. A state, own-work, task or git read that
// fails keeps LEAD_SEEN's idle-builder: line for that builder and its record as it was. With no herdr
// list it gives LEAD_SEEN's idle-builder: lines and leaves Record as it was.
func IdleBuilderLines(d IdleBuilderDeps) []string {
	r := &idlebuilderRun{d: d, seen: signLines(d.Store, d.LeadSeen), old: map[string][]string{}}
	if !d.AgentsOK {
		for _, l := range r.seen {
			if strings.HasPrefix(l, idlebuilderPrefix) {
				r.lines = append(r.lines, l)
			}
		}
		return r.lines
	}
	was := signLines(d.Store, d.Record)
	for _, l := range was {
		// A line of another form, or whose first idle poll is no number, is no record.
		if f := strings.Fields(l); len(f) == idlebuilderFields && stuckIsNum(f[2]) {
			r.old[f[0]] = f
		}
	}
	for _, c := range d.Candidates() {
		r.check(c)
	}
	// A record the poll leaves as it was is not written, so a poll with no idle builder makes no file.
	if rec := r.rec.String(); rec != idlebuilderJoin(was) && d.Store.MkdirAll(filepath.Dir(d.Record)) == nil {
		_ = d.Store.WriteAtomic(d.Record, []byte(rec))
	}
	return r.lines
}

// check runs c's checks in order, writes its record and gives its line when it is due.
func (r *idlebuilderRun) check(c IdleBuilderCandidate) {
	d := r.d
	pane := d.Pane(c.Name)
	if pane == "" {
		return
	}
	idle, err := d.Idle(c.Name)
	if err != nil {
		r.keep(c.Slug)
		return
	}
	if !idle {
		return
	}
	// Its other line is the lead's to act on, so its clock starts again once that line is gone.
	if slices.Contains(d.Named, c.Slug) || r.prompted(c.Name) {
		return
	}
	at, ok, err := d.OwnWork(c.Name)
	if err != nil {
		r.keep(c.Slug)
		return
	}
	own := idlebuilderNoWork
	if ok {
		own = strconv.FormatInt(at, 10)
	}
	running, err := d.Tasks(c.Name)
	if err != nil {
		r.keep(c.Slug)
		return
	}
	if running {
		return
	}
	first := d.Now
	if o := r.old[c.Slug]; o != nil && o[1] == own {
		first = stuckNum(o[2])
	}
	rec := []string{c.Slug, own, strconv.FormatInt(first, 10)}
	if d.Now-first < d.QueueMinutes*idlebuilderSeconds {
		r.write(rec)
		return
	}
	if d.TestRun(pane, stuckReadWait) {
		return
	}
	dirty, ok := r.dirty(c.Worktree)
	if !ok {
		r.keep(c.Slug)
		return
	}
	r.write(rec)
	if dirty {
		r.lines = append(r.lines, idlebuilderPrefix+c.Slug+idlebuilderMid+strconv.FormatInt(d.QueueMinutes, 10)+
			idlebuilderTail+c.Slug+idlebuilderExit)
	}
}

// dirty is whether wt has a change git status lists, and false for a read that failed or was cut off.
func (r *idlebuilderRun) dirty(wt string) (bool, bool) {
	res, err := r.d.Git(iface.GitCall{Dir: wt, Env: []string{signNoLock}, Bound: signStatusWait,
		Args: []string{"status", "--porcelain", "--untracked-files=normal"}})
	if err != nil || res.TimedOut || res.Code != 0 {
		return false, false
	}
	return strings.TrimSpace(res.Stdout) != "", true
}

// prompted is whether LEAD_SEEN has a prompt: line for the agent name: a stop has its own line.
func (r *idlebuilderRun) prompted(name string) bool {
	return slices.ContainsFunc(r.seen, func(l string) bool { return strings.HasPrefix(l, idlebuilderPrompt+name+" (") })
}

// keep is a failed read: LEAD_SEEN's idle-builder: line for slug, and slug's record as it was.
func (r *idlebuilderRun) keep(slug string) {
	for _, l := range r.seen {
		if strings.HasPrefix(l, idlebuilderPrefix+slug+idlebuilderMid) {
			r.lines = append(r.lines, l)
		}
	}
	r.write(r.old[slug])
}

// idlebuilderJoin is lines as write wrote them, each with its newline.
func idlebuilderJoin(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	return b.String()
}

// write adds a record line, none for an empty one.
func (r *idlebuilderRun) write(f []string) {
	if len(f) > 0 {
		r.rec.WriteString(strings.Join(f, " ") + "\n")
	}
}
