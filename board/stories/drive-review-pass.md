---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [drive-entry-go, review-held-record, ]
needs: drive-entry-go: cmd/swarm/drive.go's inputs and Plan's held-review input, which this fills. review-held-record: the .swarm/review-held/ records and ParseHeld.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/drive_review.go, cmd/swarm/drive_review_test.go, cmd/swarm/drive.go:held review input, docs/reference-lead.md:wait --lead drive review line]
estimate_lines: 180
easy: false
---

# The drive records a review pass that review held, once the hold cleared and the PR's head is the reviewed one

Needs drive-entry-go: cmd/swarm/drive.go's inputs, which this adds one to. Needs review-held-record: the .swarm/review-held/<slug> records and ParseHeld. https://github.com/ashourixyz/swarm-dev/issues/1530, step 4: the lead records by hand a review pass that `swarm.sh review` held until a parent story finished. New file cmd/swarm/drive_review.go reads each .swarm/review-held/ record (ParseHeld; one that fails to parse is skipped and named in a need). It also reads whether its parents are done on the board, and each PR's current head through the code host under a context.WithTimeout deadline. It hands them to Plan's held-review input. Plan names `review <slug> --head <recorded head> <url>` only when every parent is done and the current head is the recorded one; it never takes the head from the current read. A head that moved is a need line (the review agent must look again). A hold not yet cleared gives nothing. A failed gh read skips that PR for the tick. The review form's pass removes the record (review-held-record), so a record is used once. The PR body says Closes #1530 when the other two #1530 stories (reconcile-combined and drive-wire) show merged on gh, else Refs #1530. A PR that says Closes posts one comment on https://github.com/ashourixyz/swarm-dev/issues/1530 saying that step 7 (close superseded do-not-merge PRs) is left out by the user's call of 2026-12-08, and quotes that comment's URL in its body. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./cmd/swarm/ passes with drive cases: a record whose parents are done and whose head is unchanged gives `drive: review <slug> --head <sha> <url>` once, and not on the next tick once the record is gone; a record whose parent is still open gives nothing and keeps the record; one whose head moved gives a need line and no review; a failed gh read gives neither; a record with no head is refused. (2) docs/reference-lead.md's wait --lead entry lists the drive's review line, its own item. (3) The PR body follows the #1530 rule in the scope. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
