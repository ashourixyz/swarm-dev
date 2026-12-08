---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/review/held.go, internal/review/held_test.go, cmd/swarm/review_held.go, bin/ported/_review-held, bin/lib/board.sh:mark_review held record, bin/lib/board.sh:mark_review pass record drop, tests/review_held_test.sh, scripts/test-map.tsv:internal/review held row]
estimate_lines: 200
easy: false
---

# A review that a parent's merge holds writes a record of its PR, its reviewed head and the hold, in Go

https://github.com/ashourixyz/swarm-dev/issues/1530, step 4 (Refs). mark_review's held branch (bin/lib/board.sh:3497) logs `verdict=held` and a round, then dies. Nothing records the PR URL or the reviewed head, so nothing can record the pass later without guessing the head. New file internal/review/held.go: Held(slug, url, head, parents) gives the record's text, and ParseHeld reads it back, refusing a record with no full 40-character head or no PR URL. Entry `_review-held <slug> <head> <parents> <url>` in cmd/swarm/review_held.go writes .swarm/review-held/<slug> through the store, a temp file renamed over it; marker bin/ported/_review-held. mark_review's held branch runs it only when the review named --head <sha>, before its die. A held review with no --head writes no record. A review pass that later succeeds for the slug removes the record (one line in mark_review's pass path, through the same entry's `--drop` form). Old held rows in events.tsv carry no head and are never read as records. The PR names review-switch (port-reconcile) as the story that moves mark_review to Go. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/review/ passes with Held and ParseHeld cases: a full record round-trips; a short head, no URL and an empty file are refused. (2) New tests/review_held_test.sh, through the public `swarm.sh review <slug> --head <sha> <url>` on a story whose parent is unmerged: the review is held as today and .swarm/review-held/<slug> names the URL, the full head and the parent; the same review with no --head writes no record; a later pass removes it. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
