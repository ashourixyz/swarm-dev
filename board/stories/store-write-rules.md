---
kind: code
status: blocked
epic: store-driver
depends_on: [sqlite-adapter]
needs: "sqlite-adapter (internal/adapter/sqlite/sqlite.go's write, and the lock wait its open sets)"
touches: ["internal/adapter/sqlite/sqlite.go:write", "internal/adapter/sqlite/steps.go", "internal/adapter/sqlite/steps/README.md", "internal/adapter/sqlite/write_test.go"]
estimate_lines: 255
---

# A write updates the store's tables first, and four writers at once lose nothing

Needs from sqlite-adapter: write in internal/adapter/sqlite/sqlite.go, which this changes, and the 5 second lock wait its open sets.
The table changes are a folder, internal/adapter/sqlite/steps/, one file each, `<NNN>-<what>.txt`, run in order and built in with go:embed. AGENTS.md wants a folder for a list many stories add to. The name ends .txt because bin/binary.sh's binary_stale rebuilds a checkout for .go and .txt alone. This story ships its README.md, which gives the form, and no step: the epic stores nothing.
write begins with BEGIN IMMEDIATE. In that one transaction it reads PRAGMA user_version, runs the steps past it, sets the new number and then runs the caller's function. So the tables and the first row land together or not at all.
When it moved a store that had a lower number, it writes one line to the writer its wiring gives, such as stderr: `store: updated the tables of .swarm/store.db from <a> to <b>`. A store numbered 0 is a new one and says nothing.
A store whose number is higher than the steps is left as it is and the write fails. store-holds-up writes that message.
When the lock is not free within the wait, the write rolls back and gives iface.ErrRecordBusy (sqlite-adapter declares it): nothing was stored, and for how long it waited. Both BEGIN and COMMIT can wait: a process in the middle of a read holds up the COMMIT. A test may shorten the wait.
5 seconds because the hooks that will write have 30 (hooks/hooks.json).
Tests that need more processes run this test binary with -test.run and a variable of their own whose name does not start with SWARM_. No TestMain. Four processes at most.
BEGIN IMMEDIATE runs on a held connection, never through the connection string, which store-file-rules owns. A caller's function that fails rolls everything back, and the notice is printed only after COMMIT has succeeded.

**Done when:**

1. A test makes a store with a list of one step, then writes with a list of three: the new tables are there, the line is printed once, and a second write prints nothing. A read in between leaves the file's bytes as they were. Skip the steps, or print on each write, and it goes red.
2. A test with a second step that fails finds the number, the tables and the rows as they were, and the write fails. Run the steps outside the transaction and it goes red. A store numbered above the steps fails a write and keeps its bytes.
3. Four processes start with no store and each write 25 rows to a table with no unique key. All exit 0, each of the 100 rows is there once, and each step ran once. Use a plain BEGIN in place of BEGIN IMMEDIATE and it goes red.
4. A second process holds the write lock past a shortened wait, and in a second case is in the middle of a read. Each time the write gives ErrRecordBusy, its process exits 1 and prints that nothing was stored, and once the lock is free the row is not there. Ignore COMMIT's error and it goes red.
5. A test reads the files of steps/ and fails on two with one number, on a gap and on a name that is not `<NNN>-<what>.txt`, each shown on a made-up list.
6. An upgrade whose caller inserts a row and then returns an error leaves the number, the tables and the rows as they were, prints no notice and returns that error. Commit in spite of the error and it goes red. A COMMIT that fails prints no notice either.
