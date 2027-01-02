---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-check, store-lock]
needs: "store-check (internal/adapter/sqlite/check.go's check), store-lock (internal/adapter/sqlite/lock.go's lock, taken alone)"
touches: ["internal/adapter/sqlite/repair.go", "internal/adapter/sqlite/repair_test.go", "docs/port/locks.tsv:the repair's lock", "docs/reference-lead.md:a note no conductor will read"]
estimate_lines: 280
risk: high
---

# A damaged store is moved aside with its journal, and the lead is told

Needs from store-check: its check. Needs from store-lock: the lock on .swarm/store.lock, taken alone. fileAllowed, fileInfo, fileJournal and open are on main by then.
A new method Mend, in a new internal/adapter/sqlite/repair.go, moves a damaged store aside. Only store-write-repairs will call it.
Mend does this in order, and asks fileAllowed first.
1. It takes the lock alone, so no write is under way.
2. It looks for the store. With none, or one of 0 bytes, it does nothing. It looks under the lock and before it opens, since an open for a write makes the file.
3. It reads the store's number, then runs the check with integrity_check, which finds a damaged index that a write's quick_check misses. A number above this binary's steps is a newer version's store, which it leaves alone. So are a store that is fine and one that could not be checked, whose error it returns.
4. It closes the connection, writes the lead's note, renames the journal, then renames the store. As with any write, opening it sets the file to 0600. The new names are .swarm/store.db.damaged-<stamp> and the same with -journal after it, so SQLite still pairs them. <stamp> is the UTC time now as 20060102T150405Z, and always a new one: store-aside-expires tells a file's age by it. If either name is taken it moves nothing and fails, since Rename writes over a file. It deletes neither file.
The journal goes before the store, because SQLite deletes a journal it finds beside an empty new store.
The note goes before both, so nothing moves unsaid. A process killed right after it leaves a note whose file is not there, so the note says that a later one holds if its file is missing. When a rename fails, Mend puts the journal back, removes the note and returns the error.
The note is .swarm/inbox/to-lead-store-<stamp>.md. wait --lead already prints `note: <file>: <first line>, exit: read it, then delete it` for each such file (internal/leadagents/tolead.go), and the line goes when the lead deletes it. So internal/leadagents/queue.go and cmd/swarm/lead_queue.go do not change. The note gives the new name and SQLite's words, and says that what was stored is in that file and not in the store made next. It holds no row of the store. Mend says the same in one line on Notices.
docs/reference-lead.md names the note beside the other notes to the lead, and says that a write leaves it. docs/port/locks.tsv gets the row for this take site, and its count goes up by one.
A killed process can also leave a moved journal with no store beside it. Mend gives such a journal the new stamp, when the store it moves has none of its own, so SQLite pairs them again.

**Done when:**

1. For each of store-check's four damaged stores, the file is at its new name with its bytes as they were, nothing is at store.db, Notices got one line, and leadagents.ToLeadLines gives one line that names the new file.
2. A journal whose first byte is 0, which SQLite leaves alone, is beside the garbage store. It ends at the new name with -journal after it, its bytes as they were. Leave it behind and it goes red. With Files that fails from the second rename on, the undo too, the journal is the file that moved and the store the one that did not. Swap the order and it goes red.
3. Mend moves nothing and makes no file but the lock for: a healthy store, one of 0 bytes, no store, a damaged store whose number can be read and is above the steps, and a folder in the store's place, which gives an error. Whatever check.go calls `could not check` moves nothing and is returned: one case, with a page that cannot be read or a stub of the check. Take every failure as damage and it goes red.
4. A second process holds the lock and the test starts Mend on a garbage store. Before it frees the lock, the test puts a healthy store in the garbage's place, and in a second case removes it. The healthy store stays, and no store.db is made. Look before the lock is taken and it goes red.
5. With .swarm/inbox a plain file, Mend fails and the store is where it was. With a rename of the store that fails, the journal is back and no note is left. With a file already at the new name, nothing moves and that file's bytes are as they were.
6. A Files that fails from a step on, the undo too, stands in for a process killed after the journal's rename, and the note is deleted as the lead would. A second Mend ends with one pair under its own stamp. Leave the lone journal and it goes red.
7. With SWARM_FORBID_PROJECT naming the project, Mend fails and moves nothing.
8. A note 31 days old whose file is gone is in .swarm/inbox, and the store is damaged. The store goes aside under a stamp of now, and there is a second note. Use the old note's stamp and it goes red.
9. The damaged index of store-check's test goes aside. Use quick_check in Mend and it goes red.
