---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [state-writer-go, state-writer-switch, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: state-writer-go: Set and Write. state-writer-switch: the state lock as cmd/swarm/state.go takes it.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/frontmatter/protected.go, internal/frontmatter/protected_test.go, cmd/swarm/protected_record.go, cmd/swarm/protected_record_test.go, docs/port/locks.tsv:protected record Go take site row]
estimate_lines: 200
easy: false
---

# Go that nothing runs: the protected-path record a held merge leaves on its item

Needs state-writer-go (internal/frontmatter's Set and Write) and state-writer-switch (how cmd/swarm/state.go takes the item's state lock, which this takes the same way). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: the record is what the dash and the user see of a hold. No planned story gives protected_record a Go form: state-writer-switch keeps it in bash. protected_record and protected_update (bin/lib/board.sh:1018-1049) rule for rule. The entry rule goes in internal/frontmatter/protected.go: set <pr-url>'s entry in the item's protected: state to `<pr-url> <head> <now, epoch seconds> <what>`, or drop it with no <what>, no write for a drop when it has none, other entries kept in order. The wiring goes in cmd/swarm/protected_record.go: the state path (a refusal `protected_record: <item> is not a story or epic in <board>`), the folder made and writable or `board state: cannot write <s>: ...`, the lock <s>.lock taken as cmd/swarm/state.go takes it, and the time through the clock. Its only bash caller is protected_note (bin/lib/merge.sh:533-537), so merge-switch deletes the bash. The file is unregistered: no entry and no marker, so nothing runs it until merge-switch. Each func's signature holds only strings, []string, []byte, ints, bools and error, the shape this epic's internal/merge stories take, so it needs none of them; merge-switch assigns each one or wraps it in one closure. docs/port/locks.tsv gains the Go take site's row; tests/state_lock_test.sh's bash-against-Go proof covers the lock, as the Go takes it through the same function.

Re-read (2026-12-21, reread-port-merge, main bbcd54de1): the lock is internal/boardlock's now. state_lock and state_unlock (bin/lib/board.sh:1303-1319) run the binary's `_board-lock take` and `release` with a holder, and protected_record frees it with state_unlock where it ran rmdir at the plan (:1031). cmd/swarm/state.go takes it through boardlock.Take (stateLock, :105-114), so the rule (take as state.go takes it) is unchanged, and the bash-against-Go proof is boardlock's. protected_note records nothing with no item in review (--lead), as the plan read lead-pr-merge-route.

**Done when:**
- Go tests over a temp board: a first entry set; a second PR's entry kept beside it; an entry replaced; a drop; a drop with none and no write; an item that is not on the board; an unwritable state folder; two writers at once keep both entries; each want recorded from the bash with the commands in the PR.
- Each goes red on a worktree copy without .git with one rule broken (the other entries dropped on a set, a write on an empty drop, the lock not taken); the PR quotes the FAIL lines.
- tests/port_locks_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
