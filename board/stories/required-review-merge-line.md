---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [cmd/swarm/merge_checks.go:droppedHold, internal/next/mergerows.go:MergeRows, internal/prqueue/review.go:MergeShown, internal/stalls/ready.go:unliftedHolds, docs/reference-lead.md:A review item's line, docs/reference-merging.md:hold=review]
estimate_lines: 220
easy: false
---

# A PR held for a required review gives wait --lead a merge: line

**Scope:**

Fixes https://github.com/ashourixyz/swarm-dev/issues/3288, and the PR body says `Fixes #3288`.

`swarm.sh merge` holds a PR GitHub refuses for a required review (`hold=review`, `internal/merge/direct.go:178`), and nothing tells the lead under `merge = agent` or an HLD `merge` grant: the row is plain, and `ReviewItems` drops a plain row there (`internal/prqueue/review.go:133`).

- Where the merge run ends with that hold, record it on the item as the dropped-lines hold is (`merge.ProtectedNote`), with a fixed `what`, `the repo requires an approving review`. The hold stays unlifted by `merge_protected` (add its prefix to `unliftedHolds`, `internal/stalls/ready.go`).
- Give that `what` its own row and why, as `DroppedLinesWhat` does: `awaiting your merge (review required): <slug> <URL>`, and `merge: <slug> <URL> (held: the repo requires an approving review; exit: the user merges it)`.
- Put the kind in the list at `docs/reference-lead.md:952` and in `docs/reference-merging.md`'s hold=review paragraph. Add no event, command or setting.
- The merge queue's own review hold (queue-review-required-hold) ends with the same `hold=review`, so record it by that value, never by route.
- The record goes stale on a new head already, so the line prints again only for a new head.

**Done when:**
- A test where `gh pr merge` says REVIEW_REQUIRED, with `merge = agent`: the item has the record, `wait --lead`'s queue prints the `merge:` line with the `held:` text once, and prints it again for a new head only.
- The same test with `merge = human` prints the same held line.
- `merge_protected = on` does not lift it in `stalls`' `Merger`.
- Break the record call and the test goes red.
