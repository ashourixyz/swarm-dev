---
kind: code
status: blocked
epic: store-driver
depends_on: [linked-modules-check]
needs: "linked-modules-check (internal/layers/modules.txt and TestLinkedModules)"
touches: ["go.mod:the require block", "go.sum", "internal/layers/modules.txt", "internal/layers/classes_test.go:adapterOf", "internal/layers/classes_test.go:classify", "internal/layers/classes_test.go:TestClassify", "internal/layers/classes_test.go:TestAdapterTableMatchesTree", "internal/layers/classes_test.go:TestRealTreeClasses", "internal/layers/imports_test.go:the adapter count", "internal/layers/names_test.go:the adapter count", "internal/layers/doc.go:the adapters", "internal/iface/iface.go:the package comment", "internal/iface/record.go", "internal/adapter/sqlite/sqlite.go", "internal/adapter/sqlite/sqlite_test.go", "cmd/swarm/record.go", "cmd/swarm/signals.go:the package comment", "docs/port/README.md:How swarm.sh runs a command", "docs/port/README.md:Running another command", "AGENTS.md:Working on this repository"]
estimate_lines: 260
risk: high
---

# The swarm binary links modernc.org/sqlite through one adapter, and a check names the ten modules it may link

Needs from linked-modules-check: internal/layers/modules.txt, which this fills with the ten names, and TestLinkedModules, which reads it.
Measure the two limits first, on the smallest link that builds. If one fails, open no PR and push nothing for review: the stop note gives the limit and by how much, and the lead tells the user. A draft is no hold, since a passed review marks a draft ready. Every other story waits for this one, so nothing has moved.
go.mod requires modernc.org/sqlite v1.64.0, with the modernc.org/libc its own go.mod names. go.mod and go.sum will name about 25 modules, and 10 are linked.
internal/iface/record.go: one interface, Record, with one method. It gives the number of the store's tables (PRAGMA user_version) and whether there is a store. Later epics add methods in files of their own.
internal/adapter/sqlite/sqlite.go: the type that implements it, with its project, the store it reads files through, its lock wait and its writer for notices as fields, so no later story changes the type. Beside it, the exported constant File (.swarm/store.db), and unexported open, read and write, which later files of the package call. open builds one connection string for every connection, a `file:` URI with the path escaped by net/url, and sets the lock wait this epic states: 5 seconds (_busy_timeout), a constant and no setting. write runs a function in one transaction.
internal/iface/record.go also declares ErrRecordUnread and ErrRecordBusy, which the next two stories give.
cmd/swarm/record.go is the one file that links it: `var _ iface.Record = ...`. No command calls it. The linker then drops the code behind Driver.Open, so a size measured on this tree reads about 0.45 MB low: take the sizes from a scratch change, never merged, in which cmd/swarm calls the adapter's open, read and write.
internal/layers/modules.txt gets the ten modules of the parent's Constraints.
The layer table gains the sixth adapter: adapterOf, TestClassify, TestAdapterTableMatchesTree and TestRealTreeClasses. Where a comment, an error or a doc says `five adapters` or `five interfaces`, drop the count, so no later adapter changes it again: classes_test.go, imports_test.go, names_test.go, doc.go, iface.go, signals.go:23, docs/port/README.md:95, AGENTS.md:284 and :367. #3371 is the model.
AGENTS.md: the list of adapters (:306) gains sqlite/. Lines :323, :324 and :524 say `the files scripts/build.sh --list names` in place of a list, which stays true when release-licences adds one. docs/port/README.md says a checkout's first build needs the network once.
The PR's body says that no release is cut until release-licences has merged.
A compile step is go vet, staticcheck, errcheck, go build or scripts/build.sh, and for a go test job `go test -run '^$'` over that job's packages. The module download counts, as CI caches nothing. Time them on ubuntu-latest and on the macOS runner, three times at the base and three at the head, each with an empty build cache, from a workflow on a scratch branch that never merges and is deleted after. Sizes come from scripts/build.sh at both commits.

**Done when:**

1. The PR body gives the size of each of the eight binaries at the base and at the head. Each swarm binary grows by at most 9,000,000 bytes. It gives all six times of each compile step for each CI job, and no job's median total grows by more than 60 seconds. A missing number or one over its limit fails this.
2. TestLinkedModules passes on the tree with the ten names, and goes red with one taken out.
3. In a copy, import the adapter from each of cmd/ghshim/shim, cmd/boardonly and cmd/releaseplan in turn: TestLinkedModules goes red each time and names that binary.
4. `go test -v ./internal/layers/` prints `covers internal/adapter/sqlite as Record's adapter`. Take its row out of adapterOf and it goes red.
5. An adapter test writes one row in a temp project and reads it back through a new connection, and the Record method says a store is there. In an empty project it says there is none. Both connections answer 5000 to PRAGMA busy_timeout; drop the wait and it goes red.
6. `grep -rn 'five adapters\|five interfaces\|standard library only'` over AGENTS.md, docs, cmd, internal and .github prints nothing.
7. A store in a project folder whose name holds `?`, `#`, `%` and a space is made at that path and answers 5000 to PRAGMA busy_timeout. Join the path to the URI as plain text and it goes red.
