package touchesrows

// A conductor's unread note. swarm.sh tell <conductor> note appends each note to the conductor's
// inbox, .swarm/inbox/<name>.md, and the conductor reads it between turns by moving it to
// <name>.reading.md. A conductor on its own long background wait can go hours without a turn ending,
// so a note still in <name>.md an hour after it was written was not read, and another note would not
// be read either: only a restart reaches it. next's idle ready line (idle.go) and swarm.sh stalls
// (internal/stalls) both judge it here.

import (
	"strings"
	"time"
)

// UnreadNoteMinutes is how long a note may sit in a conductor's inbox before it counts as unread.
const UnreadNoteMinutes = 60

// The inbox's path and the header swarm.sh tell writes on each note, `From <sender> (<UTC time>):`,
// where the sender is `the lead`, conduct-<epic> or review-<slug>.
const (
	unreadInboxDir  = "inbox"
	unreadInboxExt  = ".md"
	unreadNoteHead  = "From "
	unreadNoteOpen  = " ("
	unreadNoteTail  = "):"
	unreadTimeForm  = "2006-01-02T15:04:05Z"
	unreadSecsInMin = 60
)

// UnreadInbox is the inbox file of the conductor named name in project: .swarm/inbox/<name>.md.
func UnreadInbox(project, name string) string {
	return pyJoin(pyJoin(pyJoin(project, idleSwarmDir), unreadInboxDir), name+unreadInboxExt)
}

// UnreadSince is when the oldest note in an inbox was written, in seconds since the epoch, given the
// inbox's text and its mtime: the time on its first `From <sender> (<time>):` line. A later note's
// append moves the file's mtime, so the mtime counts only when no such line parses.
func UnreadSince(text string, mtime float64) float64 {
	for _, l := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(l, unreadNoteHead)
		if !ok {
			continue
		}
		_, rest, _ = strings.Cut(rest, unreadNoteOpen)
		stamp, ok := strings.CutSuffix(strings.TrimRight(rest, " \r"), unreadNoteTail)
		if !ok {
			continue
		}
		if t, err := time.Parse(unreadTimeForm, stamp); err == nil {
			return float64(t.Unix())
		}
	}
	return mtime
}

// UnreadOver reports whether a note written at since is still unread at now: older than
// UnreadNoteMinutes.
func UnreadOver(since, now float64) bool {
	return now-since > UnreadNoteMinutes*unreadSecsInMin
}

// UnreadRestart is the exit for a conductor that has not read its note: close it, then start the
// epic's conductor again (the backlog's for no epic), as the swarm command's restart rule for a
// conductor gives it. The start hands the lead the notes in the old inbox (internal/conduct's oldInbox).
func UnreadRestart(name, epic string) string {
	arg := epic
	if epic == "" {
		arg = idleBacklogTarget
	}
	return "swarm.sh close " + name + ", then swarm.sh conduct " + arg
}

// unread reports whether the conductor named name has a note in its inbox past UnreadNoteMinutes at
// Now. An inbox that is not there, or cannot be read, has none.
func (r *idleRead) unread(name string) bool {
	path := UnreadInbox(r.b.Project, name)
	text, err := r.st.ReadFile(path)
	if err != nil {
		return false
	}
	info, err := r.st.Stat(path)
	if err != nil {
		return false
	}
	mtime := float64(info.ModTime().Unix()) + float64(info.ModTime().Nanosecond())*idleNanoSecs
	return UnreadOver(UnreadSince(string(text), mtime), r.a.Now)
}
