// Package notes is tell's note to a conductor (from bash's tell_agent's note branch, bin/lib/agents.sh,
// until tell-switch): the note appended to the conductor's inbox, the queued: heads it marks seen
// (merge.sh's queued_sent), a review agent's stop note's .told marker, and the prompt that wakes the
// conductor to read its inbox now or once the minute is up (wake.go, note_wake's family). The binary's
// tell and _note-wake entries fill its Deps.
package notes

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ErrGone is Note's refusal of a conductor whose Claude session has ended, before the note lands: the
// caller refuses it as tell_gone does, its message the reason tell_gone gives.
var ErrGone = errors.New("its Claude session has ended (gone)")

// The words Note prints, as tell_agent's noted line.
const (
	notesNoted    = "noted "
	notesPrompted = ", and prompted it to read its inbox now"
)

// The upgrade_state words a note reads.
const (
	notesGone = "gone"
	notesIdle = "idle"
	notesBusy = "busy"
)

// notesLead is who a note with no Sender is from.
const notesLead = "the lead"

// notesStamp is the note's header time, date -u +%Y-%m-%dT%H:%M:%SZ.
const notesStamp = "2006-01-02T15:04:05Z"

// Deps are a note's reads and writes. Project is PROJECT_DIR. WakeSecs is NOTE_WAKE_SECS
// (default 60), in seconds; the wiring reads it from the environment. Now and Sleep are the clock (clock.Real, clock.Sleep).
type Deps struct {
	Store    iface.Store
	Now      func() time.Time
	Sleep    func(time.Duration)
	Project  string
	WakeSecs int
	// Sender is the full name of the agent that sends the note, conduct-<epic> or review-<slug>, and ""
	// for the lead.
	Sender string
	// Lock and Unlock are note_lock and its rmdir: tells.Dir's Lock and Unlock over <base>.lock.
	Lock   func(base string) error
	Unlock func(base string) error
	// UpgradeState is upgrade_state <name> <pane> (upgradestate's State): its word, and cut when a
	// read ran past its bound, which reads as busy.
	UpgradeState func(name, pane string) (state string, cut bool)
	// Between is between_turns <name>: herdr reads the conductor done or idle with only swarm.sh waits
	// live.
	Between func(name string) bool
	// ConductEpic is conduct_epic <name> (internal/conductor's Epic): the epic the conductor is for,
	// backlog for the backlog's.
	ConductEpic func(name string) string
	// Deliver is prompt.DeliverOnce: send the conductor in pane the text once, failing only when herdr
	// does.
	Deliver func(name, pane, text string) error
	// Pane is agent_field <name> pane_id: the pane that holds the name now, "" for none.
	Pane func(name string) string
	// StartLater starts Run(name, base, token) apart from this process's session and folder, its output
	// dropped (the `_note-wake` entry).
	StartLater func(name, base, token string) error
	// Rand is bash's $RANDOM, 0 to 32767, for a later check's token.
	Rand func() int
	// Say writes a warning line to stderr.
	Say func(line string)
}

// Inbox is conductor_inbox: the conductor's inbox without its .md, .swarm/inbox/<name>.
func (d Deps) Inbox(name string) string {
	return filepath.Join(d.Project, ".swarm", "inbox", name)
}

// Note is tell_agent's note branch: name is a conductor of this project in pane, file the note. A gone
// state (UpgradeState, not cut) refuses it with ErrGone before anything lands. Otherwise it appends
// `From <sender> (<UTC time>):` (Sender, or `the lead` for none), a blank line, the file and a blank line to the inbox in one write, built
// first so the conductor's mv never takes half a note, marks each queued: head seen (QueuedSent), gives a
// review agent's .swarm/reviews/*.stop.md its .told marker, and wakes the conductor (Wake). It gives the
// noted line, which says when the wake prompt went.
func Note(d Deps, name, pane, file string) (string, error) {
	if st, cut := d.UpgradeState(name, pane); !cut && st == notesGone {
		return "", ErrGone
	}
	body, err := d.Store.ReadFile(file)
	if err != nil {
		return "", err
	}
	base := d.Inbox(name)
	sender := d.Sender
	if sender == "" {
		sender = notesLead
	}
	head := "From " + sender + " (" + d.Now().UTC().Format(notesStamp) + "):\n\n"
	msg := strings.TrimRight(head+string(body), "\n")
	if err := d.Store.AppendLine(base+".md", msg+"\n"); err != nil {
		return "", err
	}
	QueuedSent(d, file)
	notesTold(d, name, file)
	line := notesNoted + name
	if Wake(d, name, base, pane) {
		line += notesPrompted
	}
	return line, nil
}

// notesTold is the stop note's mark: a file under .swarm/reviews/ named *.stop.md gets <file less .md>.told
// holding the conductor's name, so the stopped: lines hide it while that one runs. A failed write is
// ignored.
func notesTold(d Deps, name, file string) {
	reviews := filepath.Join(d.Project, ".swarm", "reviews") + "/"
	if strings.HasPrefix(file, reviews) && strings.HasSuffix(file, ".stop.md") {
		_ = d.Store.WriteLine(strings.TrimSuffix(file, ".md")+".told", name)
	}
}

// QueuedSent is queued_sent: for each `queued: ... with no review on <head>` line in file, the head (what
// follows the last such words up to a space or a paren) goes into .swarm/state/watch-seen as `queued
// <head>`, once, so neither watch nor next sends that line again. watch-seen is made even when file has
// none. A failed read or write is ignored.
func QueuedSent(d Deps, file string) {
	dir := filepath.Join(d.Project, ".swarm", "state")
	seen := filepath.Join(dir, "watch-seen")
	_ = d.Store.MkdirAll(dir)
	_ = d.Store.CreateExclusive(seen, nil)
	body, err := d.Store.ReadFile(file)
	if err != nil {
		return
	}
	old, _ := d.Store.ReadFile(seen)
	have := map[string]bool{}
	for l := range strings.SplitSeq(string(old), "\n") {
		have[l] = true
	}
	for l := range strings.SplitSeq(string(body), "\n") {
		h, ok := notesQueuedHead(l)
		if !ok || have["queued "+h] {
			continue
		}
		have["queued "+h] = true
		_ = d.Store.AppendLine(seen, "queued "+h)
	}
}

// notesQueuedHead is queued_sent's sed: the head a `queued: ` line names after its last ` with no review
// on `, cut at the first space or `(`.
func notesQueuedHead(line string) (string, bool) {
	const lead, words = "queued: ", " with no review on "
	if !strings.HasPrefix(line, lead) {
		return "", false
	}
	i := strings.LastIndex(line[len(lead):], words)
	if i < 0 {
		return "", false
	}
	rest := line[len(lead)+i+len(words):]
	if j := strings.IndexAny(rest, " ("); j >= 0 {
		rest = rest[:j]
	}
	return rest, true
}
