---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-damaged-aside, store-in-handover]
needs: "store-damaged-aside (internal/adapter/sqlite/repair.go's names and note), store-in-handover (cmd/swarm/record.go's function that makes the store's Record)"
touches: ["internal/adapter/sqlite/aside.go", "internal/adapter/sqlite/aside_test.go", "internal/adapter/sqlite/repair.go:the note's text", "cmd/swarm/tidy_store.go", "cmd/swarm/tidy_store_test.go", "cmd/swarm/tidy.go:runTidy", "docs/reference-lead.md:swarm.sh tidy --yes and the store", "AGENTS.md:Commands", "cmd/swarm/usage.txt:tidy --yes and the store"]
estimate_lines: 170
risk: high
---

# swarm.sh tidy --yes removes a store that was moved aside 30 days ago, and says so

Needs from store-damaged-aside: the names that Mend gives a store moved aside and its journal, and the note's text, in internal/adapter/sqlite/repair.go. Needs from store-in-handover: the function in cmd/swarm/record.go that makes the store's Record.
Once 30 days have passed since the stamp in its name, tidy --yes removes a store that was moved aside, and the journal moved with it. It prints `store: removed <name>, moved aside <n> days ago` for each file.
The age comes from the stamp, never from the file's time. A rename keeps the time of the last write, so a store that had been quiet for a month would go on the day it was moved aside.
It removes only a name that is exactly .swarm/store.db.damaged-<stamp>, or that with -journal after it, whose stamp parses and gives the same text when it is written out again: Go's parser also takes 20270101T000000.5Z, which no repair makes. Any other file stays, such as one the user named by hand.
A new internal/adapter/sqlite/aside.go holds it, beside the names it reads. It asks fileAllowed first, as it opens no store that would ask it. The wiring gives it the time now. tidy --yes calls it after its worktrees, from a new cmd/swarm/tidy_store.go, as it calls goCacheTrim. A file that is already gone is no failure and gets no line. The journal goes before its store, so a run cut short leaves no lone journal for a repair to pair with another store. The lead's note of the same stamp goes too, when it is still there. A removal that fails is a warning on stderr and leaves tidy's exit code as it was. Plain tidy removes nothing.
The lead's note, docs/reference-lead.md and cmd/swarm/usage.txt say that tidy --yes removes the file after 30 days, and that tidy needs herdr. AGENTS.md's list of what tidy --yes removes gains it.

**Done when:**

1. With the time given: a file stamped 29 days and 23 hours ago stays. One stamped 30 days ago goes with its journal, and each is named once. One stamped today whose file time is 60 days old stays. Use the file's time and it goes red.
2. store.db, store.db-journal, store.db.damaged-mine, store.db.damaged-20270132T000000Z and store.db.damaged-20260101T000000.5Z stay, however old. Match by the start of the name and it goes red.
3. swarm.sh tidy --yes removes an old one and prints its line. Plain tidy leaves it and prints nothing about it. Where the removal fails, tidy --yes prints a warning and exits as it does with none.
4. Mend's note says 30 days.
5. With SWARM_FORBID_PROJECT naming the project, an old file stays. One that goes between the listing and the removal gives no line and no warning.
6. The note with the removed file's stamp is gone, and a note with another stamp stays. With a removal of the store that fails, its journal is already gone. Remove the store first and it goes red.
