// Package tellqueue is how a tell goes through the queue for an agent that cannot take it now (bin/lib/agents.sh,
// tell_queue to tell_queue_later, until tell-switch): queueing it, sending one at once past it,
// claiming a queued one for its delivery, and which of two tells of a kind is the newer. The queue's
// names, its lock and its check's liveness come from internal/tells as funcs in Deps, under that
// package's names, and the binary's tell entry (cmd/swarm/tell.go) fills them.
package tellqueue

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Code is what Unqueue and Claim give, as bash's tell_unqueue and tell_claim return it.
type Code int

const (
	// Ok is 0: the tell may go (Unqueue), or it is claimed (Claim).
	Ok Code = 0
	// NotTaken is 1: the queue's lock is held, or for Claim, a newer tell replaced this one first.
	NotTaken Code = 1
	// Older is 2: a newer tell of the kind went or is queued since this one read the state (Unqueue).
	Older Code = 2
	// OnItsWay is 3: a tell of the kind is on its way to the agent, so this one waits behind it.
	OnItsWay Code = 3
)

// Deps is what the queue needs: the store (CreateTemp for mktemp), the queue's folder (TELL_QUEUE),
// internal/tells' names, lock and CheckLive as funcs, the caller's pid ($$), bash's RANDOM, the clock,
// and Start, which starts `swarm.sh _tell-queue-check <name> <token>` detached and gives its pid.
type Deps struct {
	Store iface.StampStore
	Dir   string

	Entry     func(name, kind string) string
	Sending   func(name, kind, token string) string
	Claimed   func(name, kind, token string) string
	Direct    func(name, kind string, pid int) string
	Sent      func(name, kind string) string
	Tries     func(name, kind string) string
	ListFail  func(name string) string
	Later     func(name string) string
	Lock      func(base string) error
	Unlock    func(base string) error
	CheckLive func(name string) bool

	Pid    int
	Random func() int
	Now    func() time.Time
	Start  func(name, token string) (int, error)
}

// QueueTell is one tell_queue call: <slug> <name> <kind> <file> <pane from> <born> [queued].
// PaneFrom is bash's one argument "<pane> <from>"; Queued is the delivery's form, which writes nothing.
// State and Until say why it is queued and when it is delivered, both empty for a busy agent.
type QueueTell struct {
	Slug, Name, Kind, File, PaneFrom, Born string
	Queued                                 bool
	State, Until                           string
}

// held is how a die starts: the agent and what keeps the tell from it.
func (t QueueTell) held() string {
	if t.State == "" {
		return "tell: " + t.Name + " is busy, and"
	}
	return "tell: " + t.Name + " (" + t.State + "):"
}

// QueueError is one of tell_queue's three dies: its text is the die's, word for word for a busy agent.
type QueueError struct{ Text string }

func (e QueueError) Error() string { return e.Text }

// Queue is tell_queue: for t.Name busy, or in t.State, queue t.File as its <name>.<kind>, replacing one of the kind
// not yet sent. The entry, `<slug> <pane from> <born>` then the file, goes to a temp file before the lock
// and is renamed over the entry under it. Under the lock, a tell older than one of its kind sent, queued
// or on its way since (NewerSent) goes nowhere and gives the replaced: line; else the kind's .sending.*
// and .tries go, and Later starts a check. It gives the queued: line, or a QueueError with the die's text.
// The Queued form writes nothing and gives the queued: line.
func Queue(d Deps, t QueueTell) (string, error) {
	if !t.Queued {
		if out, err := queueWrite(d, t); out != "" || err != nil {
			return out, err
		}
	}
	state, until := "busy", "delivered when its turn ends"
	if t.State != "" {
		state, until = t.State, t.Until
	}
	return fmt.Sprintf("queued: %s (%s); %s, so do not tell it again", t.Name, state, until), nil
}

// queueWrite is Queue's write under the lock: the replaced: line when the tell is the older, else ""
// once the entry is in place, or a die.
func queueWrite(d Deps, t QueueTell) (string, error) {
	q := filepath.Join(d.Dir, t.Name)
	body, err := d.Store.ReadFile(t.File)
	tmp := ""
	if err == nil {
		err = d.Store.MkdirAll(d.Dir)
	}
	if err == nil {
		tmp, err = d.Store.CreateTemp(d.Entry(t.Name, t.Kind), append([]byte(t.Slug+" "+t.PaneFrom+" "+t.Born+"\n"), body...))
	}
	if err != nil {
		return "", QueueError{fmt.Sprintf("%s its tell could not be queued in %s", t.held(), d.Dir)}
	}
	if d.Lock(q) != nil {
		_ = d.Store.Remove(tmp)
		return "", QueueError{fmt.Sprintf("%s its queue's lock (%s.lock) is held; tell it again", t.held(), q)}
	}
	defer func() { _ = d.Unlock(q) }()
	if NewerSent(d, t.Name, t.Kind, t.Born) {
		_ = d.Store.Remove(tmp)
		return Replaced(t.Name, t.Kind), nil
	}
	queueRemove(d, t.Name, t.Kind, false)
	if d.Store.Rename(tmp, d.Entry(t.Name, t.Kind)) != nil {
		_ = d.Store.Remove(tmp)
		return "", QueueError{fmt.Sprintf("%s its tell could not be queued as %s", t.held(), d.Entry(t.Name, t.Kind))}
	}
	Later(d, t.Name)
	return "", nil
}

// Replaced is tell_replaced's line: the end of a tell of kind that read name's state before a tell of
// its kind sent at once, queued or on its way since did.
func Replaced(name, kind string) string {
	return fmt.Sprintf("replaced: %s's %s tell, by a newer one sent or queued meanwhile; not sent", name, kind)
}

// queueRemove removes the kind's .sending.* and .tries, and with entry its queued <name>.<kind> too,
// as rm -f does: a missing file is no error.
func queueRemove(d Deps, name, kind string, entry bool) {
	paths := queueMarks(d, d.Sending(name, kind, ""))
	paths = append(paths, d.Tries(name, kind))
	if entry {
		paths = append(paths, d.Entry(name, kind))
	}
	for _, p := range paths {
		_ = d.Store.Remove(p)
	}
}

// queueMarks lists the paths in the queue's folder whose names start with prefix's, as bash's
// "<prefix>"* glob matches them (the bare prefix too, as * matches nothing), sorted by name.
func queueMarks(d Deps, prefix string) []string {
	entries, err := d.Store.ReadDir(d.Dir)
	if err != nil {
		return nil
	}
	base := filepath.Base(prefix)
	var paths []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), base) {
			paths = append(paths, filepath.Join(d.Dir, e.Name()))
		}
	}
	return paths
}

// Unqueue is tell_unqueue: for a tell of kind about to go at once, under the queue's lock, it gives
// Older when NewerSent, OnItsWay when Inflight, and else drops the queued entry, its .sending.* and
// .tries, writes born to <name>.<kind>.sent and makes <name>.<kind>.direct.<pid>, giving Ok. It gives
// NotTaken when it cannot take the lock, and then sends nothing.
func Unqueue(d Deps, name, kind, born string) Code {
	_ = d.Store.MkdirAll(d.Dir)
	q := filepath.Join(d.Dir, name)
	if d.Lock(q) != nil {
		return NotTaken
	}
	defer func() { _ = d.Unlock(q) }()
	if NewerSent(d, name, kind, born) {
		return Older
	}
	if Inflight(d, name, kind) {
		return OnItsWay
	}
	queueRemove(d, name, kind, true)
	_ = d.Store.WriteLine(d.Sent(name, kind), born)
	_ = d.Store.WriteFile(d.Direct(name, kind, d.Pid), nil)
	return Ok
}

// Inflight is tell_inflight, with the lock held: whether a tell of kind is on its way to name, a
// .claimed.<token> whose token's first part, its check's pid, runs, or a .direct.<pid> whose pid runs.
// A .direct whose pid is dead is removed (its tell was killed sending); a dead .claimed is left for the
// lead.
func Inflight(d Deps, name, kind string) bool {
	live := false
	claimed := d.Claimed(name, kind, "")
	for _, f := range queueMarks(d, claimed) {
		pid, _, _ := strings.Cut(f[strings.LastIndex(f, ".claimed.")+len(".claimed."):], ".")
		live = queueAlive(d, pid) || live
	}
	direct := strings.TrimSuffix(d.Direct(name, kind, 0), "0")
	for _, f := range queueMarks(d, direct) {
		if queueAlive(d, f[strings.LastIndex(f, ".")+1:]) {
			live = true
		} else {
			_ = d.Store.Remove(f)
		}
	}
	return live
}

// queueAlive says whether pid is digits and its process runs, as [[ =~ ^[0-9]+$ ]] && kill -0 does.
func queueAlive(d Deps, pid string) bool {
	n, err := strconv.Atoi(pid)
	return queueDigits(pid) && err == nil && d.Store.Alive(n)
}

// NewerSent is tell_newer_sent, with the lock held: whether a tell of kind that read name's state after
// born (digits, nanoseconds) has gone since (the born in <name>.<kind>.sent), or is queued or on its way
// (the fourth word of the entry's or a .sending.*'s first line). A born that is not digits, and a line
// with no such word, count as no newer tell.
func NewerSent(d Deps, name, kind, born string) bool {
	b, err := strconv.ParseInt(born, 10, 64)
	if !queueDigits(born) || err != nil {
		return false
	}
	if queueNewer(b, queueBorn(d, d.Sent(name, kind), 0)) {
		return true
	}
	for _, f := range append([]string{d.Entry(name, kind)}, queueMarks(d, d.Sending(name, kind, ""))...) {
		if queueNewer(b, queueBorn(d, f, 3)) {
			return true
		}
	}
	return false
}

// queueNewer says whether t, a born read from a file, is digits and after b, as
// [[ ! t =~ ^[0-9]+$ ]] || (( t <= b )) fails for it.
func queueNewer(b int64, t string) bool {
	n, err := strconv.ParseInt(t, 10, 64)
	return queueDigits(t) && err == nil && b < n
}

// queueBorn reads the born in path's first line as bash's read does: the line's whole text for word 0
// (.sent's `read -r t`), else what is left past word 3's three before it (`read -r _ _ _ t`), split on
// spaces and tabs. A missing file, a line with no newline (read fails on it), or a line with another
// number of words gives "".
func queueBorn(d Deps, path string, word int) string {
	data, err := d.Store.ReadFile(path)
	if err != nil {
		return ""
	}
	line, _, whole := strings.Cut(string(data), "\n")
	f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if !whole || len(f) != word+1 {
		return ""
	}
	return f[word]
}

// Claim is tell_claim: for a delivery from the queue, under the lock, it renames its own
// <name>.<kind>.sending.<token> to .claimed.<token>, and writes its born to <name>.<kind>.sent unless a
// newer born is there, giving Ok. It gives OnItsWay, leaving it on its way, while another tell of kind is
// in flight; and NotTaken for an empty token, a lock it cannot take, or an entry a newer tell replaced.
func Claim(d Deps, name, kind, token string) Code {
	if token == "" {
		return NotTaken
	}
	q := filepath.Join(d.Dir, name)
	if d.Lock(q) != nil {
		return NotTaken
	}
	defer func() { _ = d.Unlock(q) }()
	sending, claimed := d.Sending(name, kind, token), d.Claimed(name, kind, token)
	if _, err := d.Store.Stat(sending); err != nil {
		return NotTaken
	}
	if Inflight(d, name, kind) {
		return OnItsWay
	}
	if d.Store.Rename(sending, claimed) != nil {
		return NotTaken
	}
	if t := queueBorn(d, claimed, 3); queueDigits(t) && !NewerSent(d, name, kind, t) {
		_ = d.Store.WriteLine(d.Sent(name, kind), t)
	}
	return Ok
}

// Later is tell_queue_later, with name's queue lock held: unless a live check holds <name>.later
// (CheckLive), it removes <name>.listfail, writes `<epoch> <pid>.<random> -` to <name>.later, starts the
// check with that token, and writes the line again with the check's pid. A failed first write starts
// nothing; a start that fails leaves the `-` line, which CheckLive reads as no check.
func Later(d Deps, name string) {
	if d.CheckLive(name) {
		return
	}
	_ = d.Store.Remove(d.ListFail(name))
	tok := fmt.Sprintf("%d.%d", d.Pid, d.Random())
	if d.Store.WriteLine(d.Later(name), fmt.Sprintf("%d %s -", d.Now().Unix(), tok)) != nil {
		return
	}
	pid, err := d.Start(name, tok)
	if err != nil {
		return
	}
	_ = d.Store.WriteLine(d.Later(name), fmt.Sprintf("%d %s %d", d.Now().Unix(), tok, pid))
}

// queueDigits says whether s is one or more ASCII digits, as bash's =~ ^[0-9]+$ does.
func queueDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}
