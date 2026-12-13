---
kind: code
status: ready
epic: stages-and-releases
risk: high
touches: [internal/release/nonfix.go:ChangeRows, internal/release/nonfix_test.go:ChangeRows cases]
estimate_lines: 80
easy: false
---

# internal/release exports the patch gate's per-change rows, with no refusal changed

Needs no story. Carve-out: it changes internal/release, the release gates' protected package. The user's go of 2026-12-13 covers it, and the plan's board PR lists it. Export one reader, `func (d Deps) ChangeRows(repo, from, ref string) ([]NonFixRow, error)`: the rows NonFixChange judges (internal/release/nonfix.go:90-126). It makes the same checks first (board in the repo, repo as owner/name, both commits read as commits, :91-104) and walks through the same nonfixRows (:160-186): the rev-list, the one merged-PR list and the join. So a caller reads each change through its merged PR and head as merge --release does. It changes no refusal: NonFixChange, JudgeChange and every gate merge --release runs are unchanged, and their tests pass untouched. It keeps no cache of its own; patch-kinds keeps the answer. It imports nothing new, so the protected-package checks in internal/layers pass.

**Done when:**
- internal/release tests with a fake repo and host: ChangeRows gives one row per change, oldest first, each with the commit, base, parent, PR number, head and author that NonFixChange's walk joins on the same fake. JudgeChange over each row gives NonFixChange's lines.
- It fails with NonFixChange's error text for a board outside the repo, a repo that is no owner/name, a commit git cannot read, and a gh list that was cut or failed. A range with no change gives no row, no error and no gh call. Each is shown red by breaking it; FAIL lines in the PR body.
- go test ./internal/release/ ./internal/layers/ pass, bash_compare_test.go among them, with no existing test changed.
