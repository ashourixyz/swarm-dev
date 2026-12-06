---
kind: code
status: blocked
epic: port-release-gates
port: true
depends_on: [patch-rules-go, port-board-readers]
needs: patch-rules-go: Deps, gitBound and the Reads methods FM, Files, FMText and FirstSlug; stage-gate-go (port-board-readers): release.VersionGT and release.StageOf in internal/release/version.go; the epics this one waits on (port-board-readers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/stage.go, internal/release/stage_test.go, internal/release/testdata/stage.json]
estimate_lines: 320
easy: false
---

# Go that nothing runs yet: release_stage and staged_chain

Needs patch-rules-go: Deps, gitBound, and Reads' FM, Files, FMText and FirstSlug. From port-board-readers: stage-gate-go's release.VersionGT and release.StageOf (after the edit under contradictions), reused, never copied. Ports release_stage (bin/lib/board.sh:1487-1563) and staged_chain (:1568) rule for rule: nothing on a board outside the repo or for a tag that is not x.y.z; the map from the board's epics first (slug, stage, first parent slug, each through Reads.FM, so a report's snapshot answers), then the epics origin/<base> has that the checkout deleted or changed (git diff --name-only --diff-filter=DM), then one `git log -z --first-parent --diff-merges=first-parent --no-renames --diff-filter=D --name-only` of the deleted epic and story files, each read at its commit's parent; S the lowest stage above the tag; the malformed ones named once each, in board order, an epic read here and on the base being one; staged work from deleted stories and from board stories done now (Reads.FM) but not at the tag; the patch only below S; the patch-or-held choice through a fixes function the caller passes, called only on that branch, so next pays gh only there; the release-held: line as today. The chain stops at 8, so a cycle ends. A git call cut at gitBound reads as that call failing, which the bash skips. Go test on git fixtures with fixed commit dates and identity: next_test.sh's stage cases (:1122-1260) and staged_chain's 8-deep and cycle cases, wants recorded from the bash into internal/release/testdata/stage.json; the PR shows the recording run.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it. On a worktree copy without .git each break fails a case, quoted in the PR: the patch offered at the stage's own version; a deleted epic's malformed stage holding the release; the fixes function called when staged work merged. `go test ./internal/layers/` passes.
