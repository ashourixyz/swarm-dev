// Package tellcheck is the queued-tell check (bin/lib/agents.sh, tell_queue_check and the functions it
// runs): the process a queued tell leaves behind, which looks at one agent's queue every NOTE_WAKE_SECS,
// sends its oldest tell once the agent reads idle, and hands the lead each tell it cannot send. The
// binary's _tell-queue-check entry (cmd/swarm/tell_check.go) fills its Deps from internal/tells and
// internal/tellhandoff.
package tellcheck

import (
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// checkSwarm starts the child's lines that say why it did not send.
const checkSwarm = "swarm: "

// checkNoList is the why for tells handed on after ListTries looks with no agent list.
var checkNoList = "herdr gave its check no agent list for " + strconv.Itoa(tells.ListTries) + " looks in a row, so it was never sent"

// checkStuck is the why for tells handed on after StuckTries looks that found name neither idle nor busy,
// the last in state.
func checkStuck(name, state string) string {
	return "its check found " + name + " neither idle nor busy for " + strconv.Itoa(tells.StuckTries) +
		" looks in a row (last state: " + state + "), so it was never sent; clear that first, see herdr agent read " + name
}

// The texts a claimed delivery's last `swarm: ` line may hold: busy puts the tell back, done ends it.
var (
	checkBusy = []string{
		" was not told: another step-up or a restart of it is running",
		" was not told: a step-up, restart or hold of it is running",
	}
	checkDone = []string{
		"so it was stepped up, with them in its handover brief",
		"is held for the lead (held_for: top-rung",
		"its step-up failed partway, after its builder was closed",
	}
)

// Child is the delivery's tell while it runs: Running is kill -0 on it, and Wait waits for its end and
// gives its exit code and all it printed, stdout and stderr together.
type Child struct {
	Running func() bool
	Wait    func() (rc int, out string)
}

// checkUnstarted is a tell that never started: it exits 127 at once, unclaimed, as bash's background
// tell exits when its swarm.sh cannot run, so it counts as a failed delivery.
var checkUnstarted = Child{
	Running: func() bool { return false },
	Wait:    func() (int, string) { return 127, "" },
}

// Deps is what the check reads and runs through. Store, Path (TELL_QUEUE), Home (SWARM_HOME), Pid ($$)
// and Wake (NOTE_WAKE_SECS) are the check's own; the funcs are internal/tells' and
// internal/tellhandoff's, and the wiring's for herdr and the child.
type Deps struct {
	Store iface.Store
	Path  string
	Home  string
	Pid   int
	Wake  time.Duration
	Now   func() time.Time
	Sleep func(time.Duration)
	// Token is tell_queue_send's `$$.${RANDOM}${RANDOM}`: a delivery's own token.
	Token func() string

	// tells.Dir's Lock, Unlock, Queued and Count, and tells.Reads' State and PaneClear.
	Lock      func(base string) error
	Unlock    func(base string) error
	Queued    func(name string) []string
	Count     func(path string) int
	State     func(name, pane string, list []byte) string
	PaneClear func(pane string) (int, string)

	// Agents is herdr agent list; Pane is list_field <name> pane_id over it.
	Agents func() ([]byte, error)
	Pane   func(list []byte, name string) string

	// tellhandoff's Take (with a token), Requeue, Unsend, Drop, Handoff and Undelivered (with log or not).
	Take        func(name, entry, pane, token string) (top string, body []byte, ok bool)
	Requeue     func(name, entry, sending string)
	Unsend      func(name, sending string) bool
	Drop        func(name, entry, pane, why string)
	Handoff     func(name, why string, live bool)
	Undelivered func(name, slug, kind string, body []byte, why string, log bool)

	// Tell starts `swarm.sh tell <slug> <kind> <body>` with SWARM_TELL_QUEUED set to queued; an error
	// means it never started, which counts as a delivery that exited 127.
	Tell func(slug, kind string, body []byte, queued string) (Child, error)
}

// Check is tell_queue_check <name> <token>: every Wake, while Look holds, one Pass. It starts with no
// stuck looks counted, whatever a check before it left. On the way out it removes <name>.later while that
// still holds tok.
func (d Deps) Check(name, tok string) {
	_ = d.Store.Remove(d.stuck(name))
	defer func() {
		if d.laterTok(name) == tok {
			_ = d.Store.Remove(d.later(name))
		}
	}()
	for {
		d.Sleep(d.Wake)
		if !d.Look(name, tok) {
			return
		}
		d.Pass(name, tok)
	}
}

// Look is tell_queue_look: under name's lock, true while <name>.later holds tok and a tell is queued or
// on its way, stamping `<epoch> <tok> <pid>` there; else false, removing .later when it holds tok but
// nothing is left. With Home's bin/swarm.sh gone it is false. A lock it cannot take skips the stamp, not
// the look: it is true while the queue's folder is there.
func (d Deps) Look(name, tok string) bool {
	if !d.Store.IsFile(d.Home + "/bin/swarm.sh") {
		return false
	}
	base := d.base(name)
	if d.Lock(base) != nil {
		info, err := d.Store.Stat(d.Path)
		return err == nil && info.IsDir()
	}
	defer func() { _ = d.Unlock(base) }()
	if d.laterTok(name) != tok {
		return false
	}
	if len(d.Queued(name)) == 0 && len(d.sendings(name)) == 0 {
		_ = d.Store.Remove(d.later(name))
		return false
	}
	d.stampLater(name, tok)
	return true
}

// Stamp is tell_queue_stamp: under name's lock, while <name>.later holds tok, stamp it again, so the
// check reads live (tells' CheckLive) through a long delivery. A lock it cannot take skips the stamp.
func (d Deps) Stamp(name, tok string) {
	if tok == "" || d.Lock(d.base(name)) != nil {
		return
	}
	if d.laterTok(name) == tok {
		d.stampLater(name, tok)
	}
	_ = d.Unlock(d.base(name))
}

// Pass is tell_queue_pass: one look at name's queue for the check whose token is tok. A tell left on its
// way (.sending.*) is put back first. A look with no agent list counts on <name>.listfail, and the
// ListTries-th in a row hands every tell to the lead; a list clears the count. A tell for a pane that no
// longer holds name, or every tell once its session is gone, is dropped with its why. Idle, or waiting
// or blocked over a clear pane, sends the oldest; any other state waits for the next look. A look that
// finds name neither idle nor busy and sends nothing counts on <name>.stuck, and the StuckTries-th in a
// row hands every tell to the lead (handStuck). Any other look clears that count, but one with no agent
// list, which says nothing of name's state, leaves it. It counts looks and not a tell's age, which a
// newer tell of its kind starts again.
func (d Deps) Pass(name, tok string) {
	for _, f := range d.sendings(name) {
		d.Requeue(name, f[:strings.LastIndex(f, ".sending.")], f)
	}
	list, err := d.Agents()
	if err != nil || !strings.Contains(string(list), `"agents"`) {
		if d.Count(d.listFail(name)) < tells.ListTries {
			return
		}
		_ = d.Store.Remove(d.listFail(name))
		d.Handoff(name, checkNoList, false)
		_ = d.Store.Remove(d.stuck(name))
		return
	}
	_ = d.Store.Remove(d.listFail(name))
	pane, state := d.Pane(list, name), ""
	if pane != "" {
		state = d.State(name, pane, list)
	}
	d.dropMoved(name, pane, state)
	switch {
	case state == "idle" || state == "herdr:idle" || state == "herdr:done":
		d.Send(name, pane, tok)
	case pane == "" || state == "gone" || state == "busy" || state == "herdr:working":
	case strings.HasPrefix(state, "waiting") || state == "herdr:blocked":
		if code, _ := d.PaneClear(pane); code != 0 || !d.Send(name, pane, tok) {
			d.handStuck(name, state)
			return
		}
	default:
		d.handStuck(name, state)
		return
	}
	_ = d.Store.Remove(d.stuck(name))
}

// handStuck counts one look that found name in state, neither idle nor busy, and sent nothing. From the
// StuckTries-th in a row it hands every tell to the lead and clears the count, which stays while a tell is
// still queued (the queue's lock was held), so the next look tries again.
func (d Deps) handStuck(name, state string) {
	if d.Count(d.stuck(name)) < tells.StuckTries {
		return
	}
	d.Handoff(name, checkStuck(name, state), false)
	if len(d.Queued(name)) == 0 {
		_ = d.Store.Remove(d.stuck(name))
	}
}

// dropMoved drops each queued tell for a pane other than pane, or every one once state is gone.
func (d Deps) dropMoved(name, pane, state string) {
	for _, f := range d.Queued(name) {
		at, ok := d.entryPane(f)
		if !ok {
			continue
		}
		if pane == "" || at != pane {
			d.Drop(name, f, at, name+" is no longer in pane "+at)
		} else if state == "gone" {
			d.Drop(name, f, at, name+"'s Claude session in pane "+at+" has ended (gone)")
		}
	}
}

// Send is tell_queue_send: take name's oldest queued tell for pane on its way (.sending.<token>), run
// its tell with SWARM_TELL_QUEUED `<pane> <from> <token>`, stamping the check (tok) live every Wake
// while it runs, then act on what is left (after). It says whether that tell left the queue: sent,
// replaced or handed on, and not put back.
func (d Deps) Send(name, pane, tok string) bool {
	queued := d.Queued(name)
	if len(queued) == 0 {
		return false
	}
	f, own := queued[0], d.Token()
	top, body, ok := d.Take(name, f, pane, own)
	if !ok {
		return false
	}
	words := strings.Fields(top)
	slug, from := checkWord(words, 0), checkWord(words, 2)
	child, err := d.Tell(slug, checkKind(f), body, pane+" "+from+" "+own)
	if err != nil {
		child = checkUnstarted
	}
	for {
		d.Sleep(d.Wake)
		if !child.Running() {
			break
		}
		d.Stamp(name, tok)
	}
	rc, out := child.Wait()
	sent := checkSent{name: name, entry: f, token: own, top: top, slug: slug, body: body, rc: rc, out: out}
	if d.after(sent) {
		return false
	}
	_ = d.Store.Remove(f + ".tries")
	return true
}

// checkSent is one delivery Send ran: the entry, its token, the tell's line and text, and the child's
// exit code and output.
type checkSent struct {
	name, entry, token, top, slug string
	body                          []byte
	rc                            int
	out                           string
}

// after acts on what a delivery left, and says whether the tell went back in the queue. Still on its way
// (never claimed): back while the child exited 0 or under QueueTries failed tries, else handed on with
// the child's last `swarm: ` line. Claimed: done on exit 0, back on the busy texts, done on the done
// texts, else handed on. Neither (a newer tell replaced it): nothing.
func (d Deps) after(s checkSent) bool {
	sending, claimed, kind := s.entry+".sending."+s.token, s.entry+".claimed."+s.token, checkKind(s.entry)
	switch {
	case d.exists(sending) && (s.rc == 0 || d.Count(s.entry+".tries") < tells.QueueTries):
		d.Requeue(s.name, s.entry, sending)
		return true
	case d.exists(sending):
		why := checkWhy(s.out, "its tell exited "+strconv.Itoa(s.rc))
		if d.Unsend(s.name, sending) {
			_ = d.Store.Remove(s.entry + ".tries")
			d.Undelivered(s.name, s.slug, kind, s.body,
				why+"; its delivery failed before sending it "+strconv.Itoa(tells.QueueTries)+" times", true)
		}
	case d.exists(claimed):
		_ = d.Store.Remove(claimed)
		if s.rc == 0 {
			return false
		}
		why := checkWhy(s.out, "its tell failed (exit "+strconv.Itoa(s.rc)+")")
		switch {
		case checkHas(why, checkBusy):
			if d.Store.WriteFile(sending, append([]byte(s.top+"\n"), s.body...)) == nil {
				d.Requeue(s.name, s.entry, sending)
			}
			return true
		case checkHas(why, checkDone):
		default:
			d.Undelivered(s.name, s.slug, kind, s.body, why, false)
		}
	}
	return false
}

// checkWhy is the last `swarm: ` line in out without its prefix, or fallback when there is none or it is
// empty, as bash's ${why:-...} gives.
func checkWhy(out, fallback string) string {
	why := ""
	for line := range strings.SplitSeq(out, "\n") {
		if rest, ok := strings.CutPrefix(line, checkSwarm); ok {
			why = rest
		}
	}
	if why == "" {
		return fallback
	}
	return why
}

// checkHas says whether s holds any of texts.
func checkHas(s string, texts []string) bool {
	for _, t := range texts {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}

// checkKind is ${f##*.}: an entry's kind, after its last dot.
func checkKind(entry string) string { return entry[strings.LastIndex(entry, ".")+1:] }

// checkWord is words[i], or "" past the end, as read leaves a variable with no word.
func checkWord(words []string, i int) string {
	if i < len(words) {
		return words[i]
	}
	return ""
}

// entryPane is `read -r _ at _ < f`: the second word of f's first line, false when f cannot be read or
// that line has no newline, as read fails then.
func (d Deps) entryPane(f string) (string, bool) {
	data, err := d.Store.ReadFile(f)
	if err != nil {
		return "", false
	}
	line, _, whole := strings.Cut(string(data), "\n")
	return checkWord(strings.Fields(line), 1), whole
}

// sendings is name's `<name>.*.sending.*` files in the queue, sorted by name as the glob sorts them.
func (d Deps) sendings(name string) []string {
	entries, err := d.Store.ReadDir(d.Path)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if rest, ok := strings.CutPrefix(n, name+"."); ok && strings.Contains(rest, ".sending.") {
			out = append(out, d.Path+"/"+n)
		}
	}
	return out
}

// laterTok is `cut -d' ' -f2 <name>.later`: the second space-split field of its first line, the whole
// line when it has no space, "" when it cannot be read.
func (d Deps) laterTok(name string) string {
	data, err := d.Store.ReadFile(d.later(name))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")
	f := strings.Split(line, " ")
	if len(f) == 1 {
		return line
	}
	return f[1]
}

// stampLater writes `<epoch> <tok> <pid>` to <name>.later, a failed write ignored.
func (d Deps) stampLater(name, tok string) {
	_ = d.Store.WriteLine(d.later(name), strconv.FormatInt(d.Now().Unix(), 10)+" "+tok+" "+strconv.Itoa(d.Pid))
}

func (d Deps) exists(path string) bool {
	_, err := d.Store.Stat(path)
	return err == nil
}

func (d Deps) base(name string) string     { return d.Path + "/" + name }
func (d Deps) later(name string) string    { return d.base(name) + ".later" }
func (d Deps) listFail(name string) string { return d.base(name) + ".listfail" }
func (d Deps) stuck(name string) string    { return d.base(name) + ".stuck" }
