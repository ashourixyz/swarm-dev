---
status: active
parent: sqlite-store
depends_on: []
---

# The swarm can keep a SQLite store, within the agreed limits

Goal 1 of `sqlite-store` without its `doctor` and printing lines, and the overwriting rule of its goal 5. The parent's Problem section gives the evidence.
It moves nothing: no command writes to the store until `work-requests`.

**Done when:**

1. The driver is `modernc.org/sqlite`, imported by one new adapter under `internal/adapter/`, behind one new interface in `internal/iface`, and linked only by `cmd/swarm`. `internal/layers` and `AGENTS.md` change in that PR.
   A test fails if `ghshim`, `boardonly` or `releaseplan` links it.
2. The standard-library checks in `go.yml` become one check against a file that names the ten modules in the parent's Constraints, and it fails on any other module in any binary. `AGENTS.md` and the docs that state the rule change in the same PR.
3. The limits hold, and the first PR quotes the numbers: each of the four `swarm` release binaries grows by at most 9 MB, and the compile steps of no CI job take more than 60 seconds longer, measured three times before and three times after.
   On a failure the epic stops with nothing moved, and the lead tells the user which limit and by how much.
4. Each release carries every licence file of each module it links, the third-party notices of `modernc.org/sqlite` and `modernc.org/libc` among them.
5. The first command that must write makes one file for the project under `.swarm/`. It and any side file are readable by their owner only, and a test looks at each. The user installs nothing and starts nothing.
6. The store runs in rollback-journal mode. A reader that meets a half-finished write in a read-only folder says that the store cannot be read.
7. A command that only reads never makes or changes the store. A test runs every read-only command with `.swarm/` read-only and again with it writable, and finds no new file and the same exit code as before.
8. Under `SWARM_FORBID_PROJECT` nothing opens the real project's store, and a test holds it.
9. A newer version updates the file's tables the first time it writes, and says in one line that it did.
10. Four processes that write at once lose nothing and store nothing twice. A writer waits for a locked file up to a bound this epic states, then exits non-zero and says that nothing was stored.
11. Every connection has SQLite overwrite what it deletes. A test deletes a marker while a second process has the store open, and finds it in no file of the store.
12. The docs say who bumps the driver and how often, `.github/dependabot.yml` groups it with its `libc`, and CI's download of the modules is either cached or said not to be.

Out of scope: what the store holds, a damaged or newer store, and any command that prints it.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Releases:** none is cut between the merge of `sqlite-adapter` and the merge of `release-licences`. The driver's licences ask for their text in every binary copy, and a release in that gap would leave it out.

**Areas:** go.mod:the require block, go.sum, .github/workflows/go.yml:go.sum is absent or empty, .github/workflows/go.yml:go list -m all, .github/workflows/release.yml:the licence files, .github/dependabot.yml:gomod, internal/layers/imports_test.go:the adapter rows, internal/iface/record.go, internal/adapter/sqlite/sqlite.go, scripts/build.sh:the licence files, AGENTS.md:the standard library rule, docs/reference-building.md:the driver's bumps

**Your part:** none.
