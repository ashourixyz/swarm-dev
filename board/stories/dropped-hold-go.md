---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [readers-exit, port-wait-pr]
needs: the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/droppedhold.go, internal/merge/droppedhold_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs: merge's hold on a PR whose own merges of the base dropped base lines

Needs nothing: the commit list, the head read and the check come in as funcs, which dropped-switch fills. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it holds or refuses a merge. internal/merge/droppedhold.go, rule for rule from dropped_hold and dropped_note (bin/lib/merge.sh:1387-1442). The list (sha and parent count per commit) holds the PR unchecked when it was cut by its wait, failed, cannot be read, or reaches PR_COMMITS_MAX. A list without the pinned head passes when gh pr view now reads another 40-hex head, and otherwise holds unchecked, with ` yet` after the head when that read gave any answer (the same head, or one that is no SHA) and without it when the read failed (merge.sh:1404-1406). A list where no commit has more than one parent passes with no fetch; an octopus merge counts. Otherwise it runs the check (with --story <slug> on the story route) and reads its exit and lines: 0 passes; 1 with `<sha7> <file>: ` lines holds, counting them and naming the first; the two moved-head lines refuse for a new review with no hold; any other end holds unchecked with its why (its die line, else its last line, control characters dropped). It gives pass, hold (what), unchecked hold (why) or refuse (text), each word for word, and the record's text with each | made ¦, so bash's glue calls protected_note and merge_fail with no rule of its own. The moved-head patterns are constants.

**Done when:**
- Go tests through fakes, wants recorded from the bash with the commands in the PR: each list outcome above; a list cut by its wait; a pass with no fetch; an octopus-only list (scanned); the head read giving the same head (` yet`), a non-SHA (` yet`) and failing (no ` yet`); a hold of three lines naming the first; the ref moved and the list moved; exit 1 with no line; exit 2 with a die line; a | in a file name made ¦.
- Each goes red on a worktree copy without .git with one rule broken (PR_COMMITS_MAX off by one, parents == 2 for > 1, ` yet` on a failed read, the moved-head check skipped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
