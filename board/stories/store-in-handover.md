---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-file-rules]
needs: "store-file-rules (internal/adapter/sqlite/sqlite.go's read, and file.go's createStoreFile)"
touches: ["internal/adapter/sqlite/copy.go", "internal/adapter/sqlite/copy_test.go", "internal/handover/copy.go:the store's copy", "internal/handover/copy_test.go:the store's files", "internal/handover/report.go:ReportDeps", "internal/handover/report.go:reportCopy", "internal/handover/report_test.go:the store's copy", "internal/handover/restore_test.go:the store's copy", "cmd/swarm/handover.go:handoverCmd", "cmd/swarm/handover_test.go:TestHandoverEntry", "docs/port/locks.tsv:the store's copy", "docs/reference-logs.md:swarm.sh handover", "cmd/swarm/usage.txt:handover and the store", "cmd/swarm/record.go", "AGENTS.md:handover"]
estimate_lines: 270
---

# swarm.sh handover takes a whole copy of the store, or says there is none

Needs from store-file-rules: read, whose connection is mode=ro and which says whether there is a store, in internal/adapter/sqlite/sqlite.go, and createStoreFile in file.go.
A new method CopyTo(path), in a new internal/adapter/sqlite/copy.go, makes path with createStoreFile and then runs VACUUM INTO it, both inside read. An error of the copy itself, such as a folder it may not write, is returned as its own and never as a store that cannot be read. SQLite fills an empty file that is there and keeps its 0600, where a file it makes itself is 0644. A copy that fails removes the file it made. A writer waits while it runs: the survey measured 12 to 98 ms on 5 MB.
Never read store.db as a plain file: such a copy is torn, and closing the file drops SQLite's locks in this process. CopyTree (internal/handover/copy.go) meets store.db, store.db-journal and later store.lock at the top of .swarm/. It must leave them out, and out of the skipped list in RESTORE.md, which tells the user to copy such a file by hand. A store.db.damaged-* file stays on that list, where that advice is right.
internal/handover may import no adapter, so handoverCmd gives ReportDeps a function that copies the store to a path. reportCopy calls it after Write, for <dir>/swarm/store.db. RESTORE.md's `cp -Rp` then carries the copy with its mode.
handover prints a second line. With a store: `handover: swarm/store.db is a whole copy of the store, with the lead's request lines in it, and only you can read it`. With none: `handover: no store to copy, as .swarm/store.db is not made yet`.
No command writes to the store yet. The lead's requests are the first thing that will be stored (the epic work-requests), so the first line is true whenever a user sees it.
A store that is there and cannot be copied fails handover as any copy that fails does: its reason on stderr, then `copying into <dir> failed; delete it before you try again`, and exit 1. The reason ends by naming swarm.sh doctor, which has the fix.
docs/reference-logs.md says under handover that the copy is whole and only its owner can read it, that nothing is taken out of it as UUIDs are from the other files, and what is printed with no store. It also says: once the store holds the lead's requests, an open one belongs to whoever leads on the machine that takes the copy. cmd/swarm/usage.txt gets a line on the store's copy.
docs/port/locks.tsv gets a row for the new call of createStoreFile, on a path its caller gives.
cmd/swarm/record.go gets the one function that makes the store's Record for a command, with its project, files and notices. This is its first caller, and store-aside-expires and store-doctor-line use it. The file's comment that no command calls the adapter goes.
AGENTS.md says that handover copies only the records it lists. It gains the store's copy.

**Done when:**

1. A child process stores ten rows in each transaction, over and over, while the test takes three copies. Each copy opens, PRAGMA integrity_check gives ok, its rows are a multiple of ten, and its user_version is the store's. The child ends with exit 0 and every row it stored is in the store. Copy the file's bytes in place of VACUUM INTO and it goes red.
2. Under umask 0 the copy is at 0600. Let SQLite make the file and it goes red.
3. A store with an overwritten page gives an error, and no file is left at the path. A copy to a folder that cannot be written gives an error that names that path and is no iface.ErrRecordUnread.
4. swarm.sh handover on a project with a store: the copy is at <dir>/swarm/store.db with its rows, the line is printed, and RESTORE.md's skipped list names none of store.db, its journal and store.lock. List either and it goes red.
5. With no store it prints the line for none, makes no swarm/store.db and exits 0. With a garbage store it exits 1 and gives the reason. Print the line for none there and it goes red.
