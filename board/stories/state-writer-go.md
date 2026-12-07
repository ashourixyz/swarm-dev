---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/frontmatter/writer.go, internal/frontmatter/writer_test.go, internal/frontmatter/testdata/writer/, internal/frontmatter/frontmatter.go:package comment]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: internal/frontmatter writes an item's board state as state_set and state_write do

Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Needs nothing in or out of this epic: the lock comes in as a function, so it does not wait on store-start-methods. internal/frontmatter gains writer.go, beside the Reader, so the state path rule (statePath) and setFMKeys stay one copy. The package comment no longer says writing is not here. Rule for rule from bin/lib/board.sh: Set(item, pairs) is state_set (:3236), with set_fm's key check (:3223) as an option. It refuses an item that is not a story or epic on the board, makes the folder and checks it is writable, then takes <state>.lock through a Lock func the caller gives (take, then an unlock that can fail), and dies with bash's texts: the locked text, `cannot remove <lock>; remove it by hand`, `cannot write <state>`. The wait is a parameter, so internal/ names no SWARM_ name. Write(item, state, pairs) is state_write (:3270), its awk rule for rule: key: and key@base: lines, no line for a value the item already has, a key whose @base no longer matches the item dropped, the first of a duplicate key kept, kept keys before set ones. It writes through Store.WriteAtomic and removes a state file left empty. Write takes no lock, since protected_record (:2771) holds it. A failed WriteAtomic fails Set and Write, leaves the state file's bytes as they were and leaves no temp file, and Set still unlocks. board_snap_written stays bash. writer_test.go's Store doubles embed iface.Store and override only what they fake, so a method another story adds to Store (handover-report-go, store-start-methods, wait-adapters) needs no change here. Testdata is recorded from the bash functions over fixture items, and the PR shows that run.

**Done when:**
- (1) go test ./internal/frontmatter/ passes with cases from the recorded testdata: a new key; a value the item has (no line); a stale @base dropped; two keys in one write; an empty value; a file left empty removed; a duplicate key line; a CRLF item; an epic; a non-board file and an unknown key refused. A write read back through Reader.GetFM gives the value. (2) Set of three pairs calls WriteAtomic once. A double whose WriteAtomic fails makes Set and Write fail with bash's text, leaves the old bytes, and the lock func's unlock was called. A lock that is held makes Set give up with bash's locked text. 8 goroutines each Set a different key on one item through an in-memory lock, and every key is kept. (3) On a worktree copy without .git, FAIL lines with the @base check dropped, with the lock skipped (the goroutine test loses a key), with a failed WriteAtomic reported as success, and with an empty file kept. The PR quotes them. (4) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
