---
kind: code
status: ready
fix: true
touches: [internal/merge/carry.go, internal/merge/carry_test.go, cmd/swarm/carry.go, bin/ported/_review-carry, bin/lib/merge.sh:review carry, docs/reference-merging.md:base merged, tests/review_head_test.sh:base only]
estimate_lines: 200
easy: false
---

# A head that only merged main in keeps its review

When a person merges main into a story PR to fix a conflict, the head moves and the review is lost, so the PR needs a new review. Recording a review by hand is rightly refused. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

When a PR's head moved since its reviewed head, and the only new commits are merges of the base whose resolution changed nothing of the PR's own diff, carry the review over to the new head. The test is the one the lead's force-push rule already uses: `git diff-tree -r` from each head's merge base with the base gives the same paths, modes and blob SHAs. Any other change still needs a review. `swarm.sh review --head` and `merge` print `review carried: <old> -> <new> (base merged only)` when they do it.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). Whether a head's new commits only merged the base, with the PR's own diff unchanged, is decided in Go in internal/merge (a protected package: it imports only the other protected packages, internal/iface and internal/clock), from the diff-tree lists cmd/swarm reads through adapter/git. Bash runs it through a `_review-carry` binary entry and prints its line.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- A PR whose new head only merges main, with its own diff unchanged, keeps its review, and merge prints the carried line. This is in tests/review_head_test.sh.
- A merge-in that changes one of the PR's own lines needs a new review, as today.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
