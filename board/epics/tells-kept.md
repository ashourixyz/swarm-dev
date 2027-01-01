---
status: active
parent: nothing-waits-unnoticed
depends_on: []
---

# No tell ends with its text lost

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. A tell to an agent that is waiting on a question, or whose session gives no state, goes to the queue a busy agent's tells already use, and the sender is told it is queued.
2. A test replays the 109 refused nudges of 2026-12-31 and finds one kept message.
3. The queue's rules still hold for it (`docs/reference-building.md:973-995`): it is delivered only to the pane it was queued for, through `tell`'s own checks, and handed to the lead when it cannot be.
4. A note for a conductor that has gone, and a note still unread when a new conductor starts, is handed to the lead with its text.
   It is not given to the new conductor, since the lead decides whether it still applies.
5. Every branch of `tell` that refuses has a test: the text is delivered, queued, handed to the lead, or still with a sender who was told why.
6. A test for the miss this epic fixes: two notes sent to a conductor that has retired reach the lead with their text, and nothing is lost when a new conductor starts.

Out of scope: a new message store, a change to the format of a `.swarm/` file, and giving a gone conductor's note to its replacement.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/tell/tell.go:waiting and the unknown states, internal/tell/tell.go:the note branch, internal/tell/tell.go:find, internal/tell/gone.go:Gone, internal/tellqueue/queue.go:the queue's entries, internal/notes/notes.go:the gone conductor, internal/conduct/start.go:the old inbox, docs/reference-building.md:the tell queue, docs/reference-lead.md:a conductor's notes

**Your part:** none.
