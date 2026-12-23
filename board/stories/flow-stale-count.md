---
kind: code
status: blocked
epic: after-ports-lead-items
depends_on: [stage3-exit, log-finding-stale]
needs: "stage3-exit: the last stage-3 port patch cut, so this report change merges into the minor (docs/reference-merging.md:1721), and scripts/stage-from.txt on stage 4 (its step 11) for the allow entry's folder. log-finding-stale: `swarm.sh log-finding --stale`, which this story's end-to-end case runs, and its outer-loop line in docs/reference-logs.md, which this story rewrites"
touches: ["internal/sections/flow_reviewers.go:flowReviewersCountsHeader", "internal/sections/flow_reviewers.go:findings outcomes const block", "internal/sections/flow_reviewers.go:counts", "internal/sections/flow_reviewers_test.go:stale count cases", "tests/review_yield_test.sh:counts table expectations", "tests/review_yield_test.sh:stale case through log-finding", "docs/reference-logs.md:§ Flow and features reviewers counts paragraph", "docs/reference-logs.md:§ The outer loop stale line", "scripts/allow/stage-4/flow-stale-count.md"]
estimate_lines: 130
easy: false
---

# flow's reviewers table counts stale findings beside fixed and declined

Needs stage3-exit: stage 3's last port patch is cut, so this report change merges into v0.49.0 (docs/reference-merging.md:1721).
scripts/stage-from.txt is then on stage 4 (its step 11), the folder of this story's allow entry.
Needs log-finding-stale: one case here writes its row with the real `swarm.sh log-finding --stale`, so a field or spelling the two stories disagree on goes red here.

flow's reviewers section is the report that shows a stale finding: the lead's decision.
In internal/sections/flow_reviewers.go's counts (:212-300):
- Read FindingRows (:213) with fixed, declined and stale. Today it passes nil, the fixed+declined default (internal/report/findings.go:41-42). The default stays, so internal/report and its compare test are untouched.
- The header (:53) becomes `reviewer kind raised fixed declined stale decline_rate rework deferred`.
- A stale row creates its reviewer and kind cell, through get, for its four keys, and adds 1 to each one's stale count.
  It adds nothing to raised, decline_rate, rework or deferred.
  It sets neither s.counted[key] (:236), which `--epic`'s PR list reads (prs, :573-587), nor got.on[key] (:244), which the rework cell reads.
- A reviewer or kind with only stale rows still gets its row, raised 0 and decline_rate `-`.
- The kinds sort (:288) stays on the declined count, so a stale-only kind sorts with the other kinds that have none, by name.

The other readers stay as they are: the by-round table (FindingRows at :386 keeps its nil default), outcomes, retro, the recurring block, review loops and features read no stale row.
The PR body says so, and that it is the lead's decision: flow's reviewers section is the report that shows it.

Update tests/review_yield_test.sh's H1 (:65) and every counts block it expects.
Docs, in this PR:
- docs/reference-logs.md's reviewers paragraph (:913-920): the header names the stale column, and a new line says raised and decline_rate count fixed and declined only, and a stale row counts in no rework.
- the outer-loop line log-finding-stale added to § The outer loop says only flow's `reviewers` counts a stale row, in its `stale` column.

The header and rows differ in tests/diff_fixtures_flow_reviewers.sh's fixtures (fx_flow_reviewers :71, fx_flow_reviewers_body :82, fx_flow_reviewers_fails :100), and in any other flow fixture `--draft` shows.
Add scripts/allow/stage-4/flow-stale-count.md naming those hunks.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/sections/, over findings.tsv rows in the window:
  - For one reviewer and kind with 2 fixed, 1 declined and 3 stale, the counts table prints the new header and the row `<who> <kind> 3 2 1 3 33% <rework> <deferred>`.
  - A kind with only stale rows gets its row, raised 0, decline_rate `-` and its stale count.
  - A PR whose only rows are stale, and that outcomes shows as reworked, adds to no rework cell.
  - With `--epic`, a PR of the epic whose only rows are stale, and that has no outcomes row, is not in the PR list.
  - A PR with one fixed and one stale row counts once in rework, as with the fixed row alone.
  - The by-round table's output is the same as without the stale rows.
- (2) tests/review_yield_test.sh passes with the stale column in every expected counts block.
  One case writes its row with `swarm.sh log-finding --stale "<why>" <kind> <pr> <text>`, not straight into findings.tsv, then runs `swarm.sh flow` and gets 1 in that reviewer and kind's stale cell.
- (3) On a worktree copy without .git, each goes red, and the PR quotes the FAIL lines: stale counted into raised; the stale cell left out of the row; a stale row's PR set in s.counted; a stale row setting got.on.
- (4) docs/reference-logs.md's reviewers paragraph names the stale column and says raised and decline_rate count fixed and declined only; its outer-loop line names flow's `reviewers` as the one report that counts stale.
- (5) diff-run passes with the allow entry. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
