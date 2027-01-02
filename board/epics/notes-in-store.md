---
status: later
parent: sqlite-store
depends_on: [work-record-week]
---

# Notes to a conductor live in the store

Goal 3 of `sqlite-store`, and the rules in its goals 5 and 6 for moving a kind of message. It waits for the user's yes in `work-record-week`.

**Done when:**

1. Goal 3 of the parent holds, each of its lines.
2. The parent's goal 6 rules for two versions hold for notes: notes move in a project only when no running agent is on an older version, the unread files are read in once and counted, and until then they stay in files. A project first opened on a later version counts its unread files and names the version that reads them in. The Go that reads a kind's files is deleted in the release after the one that moved it.
   These rules are built so that `tells-in-store` uses them as they are.
3. A note that is done is kept for 30 days and then removed by `swarm.sh tidy --yes`, which says how many. An open note is never removed for its age.
   `swarm.sh messages` prints what was sent to an agent between two dates, with the text.
4. A test sends a note with every credential variable an agent may get set to a marker, and finds no marker in the store.

5. The rollback line in `docs/running.md` says to print the unread messages too.

This is about ten stories. When it is planned after the yes, the raise, `swarm.sh messages`, the 30 days, the deletion and the seven-day count become an epic of their own, and `tells-in-store` waits on that one.

Out of scope: findings, nudges and resumes.

A repair of the store leaves the lead a note in `.swarm/inbox` (`store-damaged-aside`). It cannot rest on the store it has just moved, so this epic keeps that one note a file, or says what replaces it.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/messages/messages.go, internal/adapter/sqlite/messages.go, cmd/swarm/messages.go, internal/notes/notes.go:Note, internal/conduct/start.go:the old inbox, internal/leadagents/tolead.go:the note files, internal/handover/copy.go:the inbox, internal/touchesrows/unread.go:unread notes, internal/stalls/stalls.go:unread-note, internal/brief/conduct.go:conductNotes, internal/notes/wake.go:the inbox lock, cmd/swarm/note_wake.go:the wake, internal/conductornote/note.go:the note, docs/running.md:going back a version, docs/port/locks.tsv:the inbox rows, docs/reference-building.md:a conductor's inbox

**Your part:** none beyond the yes.
