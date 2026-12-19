// Package tellhandoff is the queued tell's way out of the queue other than a delivery, from
// bin/lib/agents.sh: taking one out (tell_take), taking one on its way away (tell_unsend), putting one
// back (tell_requeue), and handing it to the lead (tell_undelivered, tell_drop, tell_queue_handoff,
// tell_queue_strays and tell_queue_stray). The queue's names, lock, order and live check are
// internal/tells' and come in as Deps, which the binary's queued-tell check entries fill
// (cmd/swarm/tell_check.go).
package tellhandoff

import (
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The suffixes bash adds to a queued tell's entry or to an agent's name in the queue.
const (
	sendingPart     = ".sending."
	claimedPart     = ".claimed."
	triesSuffix     = ".tries"
	lockSuffix      = ".lock"
	undeliveredPart = ".undelivered"
	bodySuffix      = ".md"
)

// timeLayout is date -u +%Y-%m-%dT%H:%M:%SZ.
const timeLayout = "2006-01-02T15:04:05Z"

// The why a stray's tells go to the lead with, and the one a claimed tell gets in Handoff, after the name.
const (
	strayWhy       = "its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent"
	claimedWhyHead = "its check stopped while a delivery of it ran, so "
	claimedWhyTail = " may or may not have the brief"
)

// The words in a why that pick Undelivered's act form, and the act each gives.
const (
	goalWords = "the findings were delivered, but"
	goalWhat  = "tell goal failed"
	goalAct   = "the findings were delivered and count as a round, and only their goal failed, so never send them again"
	plainWhat = "tell undelivered"
	mayAct    = "it may have arrived, so do as that says and never send it again as "
	resendAct = "if it still applies, swarm.sh tell "
	eventWhy  = "undelivered: "
	eventVerb = "tell:"
)

// mayWords are the whys that say herdr may have sent the tell: sent_note's words.
var mayWords = []string{"herdr sent it the brief", "may or may not have the brief", "reply to the brief could not be read"}

// strayPatterns are tell_queue_strays' globs over the queue, in its order: the queued kinds, then
// those on their way and those claimed. A suffix pattern ends the name; a part one is inside it.
var strayPatterns = []struct {
	text   string
	suffix bool
}{{".findings", true}, {".nudge", true}, {".resume", true}, {sendingPart, false}, {claimedPart, false}}

// Deps is what the rules read and write through. Queue is TELL_QUEUE. Lock is note_lock on a base
// (<queue>/<name>): it takes <base>.lock or fails, and the rules let go of it with an rmdir. Queued
// is tell_queued: an agent's queued entries, oldest first. CheckLive is tell_check_live. Events gets
// the undelivered lines, with the time Now gives, which Undelivered's line has too, in UTC.
type Deps struct {
	Store     iface.Store
	Mover     iface.Mover
	Events    *events.Appender
	Now       func() time.Time
	Queue     string
	Lock      func(base string) error
	Queued    func(name string) []string
	CheckLive func(name string) bool
}

// held is one tell taken out of the queue for the lead.
type held struct {
	kind, top, why string
	body           []byte
}

// Take is tell_take: under name's queue lock, take entry out of the queue when its line's pane is
// pane, writing its text after the line to body, and give the line (`<slug> <pane> <from> <born>`).
// With token the entry becomes <entry>.sending.<token>, on its way; with none it is removed. It fails
// with the lock held, the entry gone or for another pane, or a write or move that failed.
func (d Deps) Take(name, entry, body, pane, token string) (string, bool) {
	return d.take(name, entry, pane, token, func(rest []byte) error { return d.Store.WriteFile(body, rest) })
}

// take is Take, giving the text to keep in place of writing it to a file.
func (d Deps) take(name, entry, pane, token string, keep func([]byte) error) (string, bool) {
	if d.Lock(d.base(name)) != nil {
		return "", false
	}
	defer d.unlock(name)
	data, err := d.Store.ReadFile(entry)
	if err != nil {
		return "", false
	}
	top, rest := splitTop(data)
	if field(top, 1) != pane || keep(rest) != nil {
		return "", false
	}
	if token != "" {
		err = d.Store.Rename(entry, entry+sendingPart+token)
	} else {
		err = d.Store.Remove(entry)
	}
	return top, err == nil
}

// Unsend is tell_unsend: under name's queue lock, remove sending. It fails with the lock held, or
// sending gone, which a newer tell replaced.
func (d Deps) Unsend(name, sending string) bool {
	if d.Lock(d.base(name)) != nil {
		return false
	}
	defer d.unlock(name)
	return d.Store.Remove(sending) == nil
}

// Requeue is tell_requeue: put sending (<entry>.sending.<token>) back as entry, keeping its age,
// unless anything is at entry now, a newer tell of its kind, which is kept; sending goes either way.
// It takes name's queue lock, and puts the tell back all the same when the lock is held past its
// wait, leaving that lock to its holder: MoveNew never moves it over a newer one.
func (d Deps) Requeue(name, entry, sending string) {
	if d.Lock(d.base(name)) == nil {
		defer d.unlock(name)
	}
	_ = d.Mover.MoveNew(sending, entry)
	_ = removeGone(d.Store, sending)
}

// Undelivered is tell_undelivered: hand the lead a queued tell no check delivered. Under name's
// queue lock, or without it once its wait is over, it writes body as <name>.<kind>.undelivered.md,
// at 0600 as bash's mv -f of its mktemp file leaves it, and the line wait --lead prints as
// <name>.<kind>.undelivered, replacing both. The line's act follows why: a goal that failed after its
// findings were delivered, a tell herdr may have sent, or one to send again with the path quoted as
// bash's printf %q quotes it. With log it writes `tell:<kind> <slug> undelivered: <why>` to the
// events log, once the lock is let go. A body it cannot write leaves nothing written and nothing logged.
func (d Deps) Undelivered(name, slug, kind string, body []byte, why string, log bool) {
	now := d.Now()
	if d.undeliveredWrite(name, slug, kind, body, why, now) && log {
		_ = d.Events.Append(now, eventVerb+kind, slug, eventWhy+why)
	}
}

// undeliveredWrite is Undelivered's part under the lock: it writes the text and the line, and says
// whether the text was written.
func (d Deps) undeliveredWrite(name, slug, kind string, body []byte, why string, now time.Time) bool {
	m := d.base(name) + "." + kind + undeliveredPart
	if d.Lock(d.base(name)) == nil {
		defer d.unlock(name)
	}
	if d.Store.WritePrivate(m+bodySuffix, body) != nil {
		return false
	}
	q := quote(m)
	what, act := plainWhat, resendAct+slug+" "+kind+" "+q+bodySuffix
	switch {
	case strings.Contains(why, goalWords):
		what, act = goalWhat, goalAct
	case containsAny(why, mayWords):
		act = mayAct + kind
	}
	line := what + ": " + slug + " " + kind + " at " + now.UTC().Format(timeLayout) + " (" + why + "), exit: " + act + "; then rm " + q + " " + q + bodySuffix + "\n"
	_ = d.Store.WriteFile(m, []byte(line))
	return true
}

// Drop is tell_drop: take entry, queued for pane, out of the queue (Take with no token) and hand it to
// the lead with why, logged. One gone, or for another pane, is left alone.
func (d Deps) Drop(name, entry, pane, why string) {
	var body []byte
	top, ok := d.take(name, entry, pane, "", func(rest []byte) error { body = rest; return nil })
	if !ok {
		return
	}
	_ = removeGone(d.Store, entry+triesSuffix)
	d.Undelivered(name, field(top, 0), kindOf(entry), body, why, true)
}

// Handoff is tell_queue_handoff: under name's queue lock, and with live only while CheckLive says no
// check is live, take every tell of name's out of the queue and hand each to the lead with why, never
// sent. A tell on its way is put back first, where no newer one is. A tell a delivery claimed goes
// first, with its own why, as one that may or may not have arrived, so a newer one queued behind it
// is the one the lead sees; then each queued one, oldest first. A tell whose line is empty or that
// cannot be taken out stays.
func (d Deps) Handoff(name, why string, live bool) {
	tells, ok := d.handoffTake(name, live)
	if !ok {
		return
	}
	for _, h := range tells {
		if h.why == "" {
			h.why = why
		}
		d.Undelivered(name, field(h.top, 0), h.kind, h.body, h.why, true)
	}
}

// handoffTake is Handoff's part under the lock: it gives the tells taken out, or false when the lock
// is held or, with live, a check is live.
func (d Deps) handoffTake(name string, live bool) ([]held, bool) {
	if d.Lock(d.base(name)) != nil {
		return nil, false
	}
	defer d.unlock(name)
	if live && d.CheckLive(name) {
		return nil, false
	}
	for _, f := range d.named(name, sendingPart) {
		_ = d.Mover.MoveNew(f, f[:strings.LastIndex(f, sendingPart)])
		_ = removeGone(d.Store, f)
	}
	var tells []held
	for _, f := range d.named(name, claimedPart) {
		entry := f[:strings.LastIndex(f, claimedPart)]
		if h, ok := d.handoffOne(f, ""); ok {
			h.kind, h.why = kindOf(entry), claimedWhyHead+name+claimedWhyTail
			tells = append(tells, h)
		}
	}
	for _, f := range d.Queued(name) {
		if h, ok := d.handoffOne(f, f+triesSuffix); ok {
			h.kind = kindOf(f)
			tells = append(tells, h)
		}
	}
	return tells, true
}

// handoffOne reads f's line and text and removes f, and tries when it is named; it fails, leaving f,
// on a read that fails or an empty line.
func (d Deps) handoffOne(f, tries string) (held, bool) {
	data, err := d.Store.ReadFile(f)
	if err != nil {
		return held{}, false
	}
	top, rest := splitTop(data)
	if top == "" || removeGone(d.Store, f) != nil {
		return held{}, false
	}
	if tries != "" {
		_ = removeGone(d.Store, tries)
	}
	return held{top: top, body: rest}, true
}

// Strays is tell_queue_strays: for wait --lead, hand the lead each queued, on its way or claimed tell
// whose agent's check has stopped (Stray), each agent once, in the order of bash's globs.
func (d Deps) Strays() {
	entries, err := d.Store.ReadDir(d.Queue)
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, p := range strayPatterns {
		for _, e := range entries {
			n := e.Name()
			if !matchStray(n, p.text, p.suffix) {
				continue
			}
			agent, _, _ := strings.Cut(n, ".")
			if seen[agent] {
				continue
			}
			seen[agent] = true
			if !d.CheckLive(agent) {
				d.Stray(agent)
			}
		}
	}
}

// Stray is tell_queue_stray: Handoff for an agent whose check has stopped, while it still has no live check.
func (d Deps) Stray(name string) {
	d.Handoff(name, strayWhy, true)
}

// named is the glob <queue>/<name>.*<part>*: each path in the queue whose name starts with name and a
// dot and has part after it, in name order.
func (d Deps) named(name, part string) []string {
	entries, err := d.Store.ReadDir(d.Queue)
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		if rest, ok := strings.CutPrefix(e.Name(), name+"."); ok && strings.Contains(rest, part) {
			paths = append(paths, d.Queue+"/"+e.Name())
		}
	}
	return paths
}

// base is <queue>/<name>, as bash joins it.
func (d Deps) base(name string) string {
	return d.Queue + "/" + name
}

// unlock lets go of name's queue lock, as rmdir does; a failure is ignored.
func (d Deps) unlock(name string) {
	_ = dirlock.Release(d.Store, d.base(name)+lockSuffix)
}

// matchStray says whether a queue entry's name matches *<text> (suffix) or *<text>*, as a glob that
// matches no name starting with a dot.
func matchStray(n, text string, suffix bool) bool {
	if strings.HasPrefix(n, ".") {
		return false
	}
	if suffix {
		return strings.HasSuffix(n, text)
	}
	return strings.Contains(n, text)
}

// splitTop is head -1 and tail -n +2 of data: its first line, without the newline, and the rest.
func splitTop(data []byte) (string, []byte) {
	top, rest, _ := strings.Cut(string(data), "\n")
	return top, []byte(rest)
}

// field is the i'th word of line, as read -r splits it on spaces and tabs, or empty.
func field(line string, i int) string {
	words := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if i < len(words) {
		return words[i]
	}
	return ""
}

// kindOf is ${entry##*.}: what follows the last dot.
func kindOf(entry string) string {
	return entry[strings.LastIndex(entry, ".")+1:]
}

// containsAny says whether s holds any of words.
func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// removeGone is rm -f of path: a path already gone is no error.
func removeGone(st iface.Store, path string) error {
	if err := st.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
