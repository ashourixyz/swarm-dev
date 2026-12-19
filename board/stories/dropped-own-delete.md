---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/merge/dropped_owncut.go, internal/merge/dropped_test.go:own delete cases]
estimate_lines: 80
easy: false
---

# The dropped-lines hold clears base lines inside code the PR's own commit deleted

The dropped-lines check holds a merge when the PR's merge of its base drops lines the base had (internal/merge/dropped.go:58-75). It clears a removal made by the PR's own commit only when that commit's parent held the line (internal/merge/dropped_owncut.go:3-21). A line the base added that the PR's side never held still prints, so the hold can't tell a lost line from code the PR deleted on purpose. On 2026-12-17, release-upgrade-switch deleted the bash it ported in its own commit, the base then edited lines inside that bash, and merging the base kept the deletion. The hold printed 305 lines. The builder cleared it with a put-back commit followed by a delete commit (the #1649 path), which is extra work for no safety gain.

Clear such a line when the PR's own commit deleted the code the base's line sits in. Two cases count: the PR deleted the whole file, or the PR's own commit removed every line of the base-side hunk's context around it, and the merge kept that deletion. A base line added outside any span the PR deleted still prints. A deletion a later commit undid still clears nothing, as now.

dropped-lines-go and dropped-switch (port-merge-base) move the check's wiring. This changes its rule in internal/merge, so the user decides it.

**Done when:**
- Go tests cover a file the PR deleted whose base side gained lines (clear), a function the PR's own commit deleted with a base edit inside it (clear), a base line added beside the deleted span (prints), and a deletion a later commit put back (prints). Each goes red with its rule broken in a worktree copy without .git, and the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./..., the layer checks and scripts/select-tests.sh --run pass.
