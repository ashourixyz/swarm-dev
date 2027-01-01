---
kind: code
status: blocked
epic: store-driver
depends_on: [sqlite-adapter]
needs: "sqlite-adapter (internal/adapter/sqlite/sqlite.go's File, and the driver cmd/swarm/record.go links)"
touches: ["cmd/swarm/moved_store_reads_test.go", "cmd/swarm/testdata/store_reads", "bin/readonly/README.md:a new name", "docs/reference-logs.md:the read-only commands", "cmd/swarm/readonly.go:the comment on readOnly"]
estimate_lines: 400
---

# A test runs every read-only command beside a store and finds it untouched

Needs from sqlite-adapter: File in internal/adapter/sqlite/sqlite.go, and the driver cmd/swarm links, with which the test makes its store.
A test alone, no change to a command. None opens the store yet, so this is the gate the next epics' commands fall under.
The commands are readOnlyNames (cmd/swarm/readonly.go: its list and bin/readonly/), about 100, never a list of the test's own. A folder, cmd/swarm/testdata/store_reads/, holds one small file for each, with arguments that take it past its usage line and the stub answers it needs to end. A name with no row fails.
Each command runs four times as a process: .swarm/ writable and read-only, each with no store and with one. Read-only means the folder and its files have no write bit, as codex's sandbox has them.
`The same exit code as before` is the code of the same command in the same folder mode with no store. It is not writable against read-only: some commands on the list write lines of their own (the comment above readOnly), so those two may differ today.
For the same reason the writable runs look only at files whose name starts store.db: none is new, and the store's bytes, mode and times are as they were. In the read-only runs no file is new at all.
gh, herdr and claude are stubs, SWARM_SLEEP_SCALE is small, and a wait gets the answer that ends it. At most four run at once.
It runs whole commands, so its file is moved_*_test.go and its name starts TestMoved, which keeps it out of the merge queue's macOS run.
Some of them act, such as _pull-board-repo, _fix-main and _upgrade-guard. Each runs in a throwaway project with stub programs alone on its PATH, no login in its environment and no remote but a local folder, and its file says what keeps it harmless.
bin/readonly/README.md, docs/reference-logs.md and the comment in cmd/swarm/readonly.go say that a new read-only command needs such a file.

**Done when:**

1. The test passes, and prints how many commands it ran and how many of them exited 2 with the usage line. That second number is 0, or the PR names each one and why.
2. In a copy, have one command on the list open the store as a writer does: it goes red in the writable run and names the command. Have one exit 3 when there is a store: red. Take one file out of the folder: red, naming it.
3. The PR gives the test's time with -parallel 4, and it is under 3 minutes.
