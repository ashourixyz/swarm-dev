---
kind: code
status: ready
epic: store-holds-up
depends_on: []
touches: ["internal/adapter/sqlite/release.go", "internal/adapter/sqlite/release_test.go", "internal/adapter/sqlite/sqlite.go:Record", "internal/adapter/sqlite/steps.go:stepsRun", "internal/adapter/sqlite/steps/README.md:the release", "internal/adapter/sqlite/sqlite_test.go:testRecord", "internal/adapter/sqlite/write_test.go:TestWriteToANumberItDoesNotKnow", "internal/adapter/sqlite/sqlite.go:the release write passes"]
estimate_lines: 180
---

# A store that a newer version wrote is left alone, and the error names the version to install

Needs nothing from an open story. stepsRun in internal/adapter/sqlite/steps.go merged with #3446, and already refuses a store whose number is above its steps.
Nothing in the store says which release wrote it, so that refusal can name none. Close the gap with SQLite's PRAGMA application_id, a number in the file's header. It needs no table and no step. 0.57.0 is 57000: major x 1,000,000 + minor x 1,000 + patch.
stepsRun sets it beside user_version, in the same transaction, only when it raises that number. So a write that changes no table pays nothing. VACUUM INTO carries it into a copy.
Record gets a field for this binary's release, which its wiring gives. A write that must raise the number and has no release of the form x.y.z fails and stores nothing, so a later command that forgets the field fails in its first test. testRecord gives one.
The refusal becomes an error type of its own in a new internal/adapter/sqlite/release.go, with both releases in it for store-doctor-line to read. Its text is like: `.swarm/store.db was written by swarm-dev 0.60.0, and this is 0.58.1, which does not write to it. Nothing was stored. Install 0.60.0 or later: swarm.sh update`.
A number below 0 is no newer version's: it keeps today's text. TestWriteToANumberItDoesNotKnow in write_test.go pins that text for both, so its half above the steps changes here.
A recorded number of 0, or one that is not above this binary's own release, names no version to install: main builds with the last release's number until the next one is cut. The text then says that a later build wrote the store, and to install the latest release.
steps/README.md says that a write which raises the number records its release too. No command writes to the store yet, so no user doc changes.

**Done when:**

1. Release 0.60.0 with three steps writes a store. A write by 0.58.1 with two steps fails, names both releases, and leaves the file's bytes as they were. Stop recording the release and it goes red.
2. 0.60.0 writes, then 0.61.0 with the same steps: the store still says 0.60.0. With one step more it says 0.61.0. Record it on every write and it goes red. A step that fails leaves both numbers as they were.
3. A store above the steps with an application_id of 0, and one whose recorded release is this binary's own, each give the text about a later build. Print 0.0.0, or this binary's own release as the one to install, and it goes red. A store at a number below 0 is still refused, and is not called newer.
4. A write that must raise the number fails and makes no table when the release is empty, `1.2`, `1.1000.0` or `x`. Take the check out and it goes red.
