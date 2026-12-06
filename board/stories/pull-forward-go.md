---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [readers-exit, port-wait-pr]
needs: the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/pullforward.go, internal/merge/pullforward_test.go]
estimate_lines: 230
easy: false
---

# Go that nothing runs: after a base merge, merge brings the builder's worktree to the new head, or says what to tell the builder

Needs nothing: whether base_resolved names the head comes in as a func, which pull-forward-switch fills. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it runs git in a builder's worktree during a merge. internal/merge/pullforward.go, rule for rule from pull_forward's git step (bin/lib/merge.sh:1051-1095), given the worktree path, old, new, branch, base and the fetch wait. No worktree folder, or one that already holds <new>, does nothing. A worktree with uncommitted changes (status --porcelain), or at another commit, or whose fetch of origin's <branch> fails or passes the wait, or whose --ff-only merge fails, is left as it is, and it gives the two-sentence message for the builder, with merge's own wording for a head base_resolved names. Otherwise it fast-forwards and gives the `pulled:` line. It never fails. The tell itself, and its `nudged:` and warning lines, stay with the bash that runs swarm.sh tell (contradictions). git through iface.Repo.Run.

**Done when:**
- Go tests on a local origin and worktree, wants recorded from the bash with the commands in the PR: pulled; already at new; no worktree; uncommitted changes; at another commit; a fetch that fails; a fetch past its wait; a fast-forward that fails; the base-resolved wording; both sentences of the message.
- Each goes red on a worktree copy without .git with one rule broken (the porcelain check dropped, the at-old check dropped, the two wordings swapped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
