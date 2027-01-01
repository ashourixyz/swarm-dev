---
status: later
parent: sqlite-store
depends_on: [notes-in-store]
---

# Findings, nudges and resumes live in the store

Goal 4 of `sqlite-store`. It waits for the user's yes in `work-record-week`, and uses what `notes-in-store` builds.

**Done when:**

1. Goal 4 of the parent holds, each of its lines.
2. Each kind moves by the rules for two versions that `notes-in-store` built, the deletion of the old Go one release later among them, and is kept for 30 days and removed as a note is. `swarm.sh messages` prints each kind.
3. A test sends each kind with every credential variable an agent may get set to a marker, and finds no marker in the store.

Out of scope: a new kind of message, and what `tell` checks before it types into a pane.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/tells/files.go:the queue's files, internal/tell/tell.go:the queue, internal/handover/copy.go:the tells, internal/tellqueue/queue.go:the queue, internal/tellcheck/check.go:the delivery check, internal/telldeliver/deliver.go:the delivery, internal/tellhandoff/handoff.go:the hand-off, internal/tellrounds/rounds.go:the rounds, internal/work/list.go:open messages, docs/port/locks.tsv:the tells rows, docs/reference-building.md:the tell queue

**Your part:** none beyond the yes.
