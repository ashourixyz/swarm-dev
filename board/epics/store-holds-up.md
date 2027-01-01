---
status: active
parent: sqlite-store
depends_on: [store-driver]
---

# The store survives damage, a full disk and a version change

The `doctor` line of goal 1 of `sqlite-store`, and goal 6 but for its message rules. The parent's Problem section gives the evidence.

**Done when:**

1. `swarm.sh doctor` prints one line for the store: fine with its size, not made yet, damaged, or written by a newer version. The last two name their fix.
2. Where the store cannot be read, `doctor` says so and never prints 0.
3. A binary that finds a store written by a newer version refuses to write to it and names the version to install.
4. On a damaged file, the next write moves it aside under a new name, makes a fresh store, says what it did and puts a line on the lead's list. A command that needs nothing from the store never fails on it.
   `swarm.sh tidy --yes` removes a store that was moved aside once it is 30 days old, and says so.
5. On a full disk the write exits non-zero, the sender is told and keeps the text, and rows already stored are intact. The test has SQLite itself report the disk full.
6. `swarm.sh handover <dir>` writes a whole copy of the store that opens and passes SQLite's own check, taken while another process writes. The copy is readable by its owner only, and handover says in one line that it holds the lead's request lines.
   The docs say that on the machine that takes it, an open request belongs to whoever leads there.

Out of scope: making the store (`store-driver`), and the rules for moving messages.

**Constraints:** the parent's Constraints and Non-goals hold here. Nothing but the adapter opens the store's files.

**Areas:** internal/adapter/sqlite/repair.go, internal/adapter/sqlite/copy.go, internal/doctor/doctor.go:the store line, cmd/swarm/doctor.go:the store line, internal/handover/copy.go:the store's copy, internal/tidy/tidy.go:stores moved aside, cmd/swarm/lead_queue.go:the damaged store line, internal/leadagents/queue.go:the damaged store line

**Your part:** none.
