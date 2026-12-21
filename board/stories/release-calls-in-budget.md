---
kind: code
status: blocked
epic: port-conduct
risk: high
fix: true
depends_on: [patch-rules-go, patch-walk-go, release-fixes-go, release-stage-go, release-stage-switch, readers-exit, port-story, port-merge]
needs: patch-rules-go: Deps, with SWARM_NON_FIX_WAIT's raw value and the report's deadline. patch-walk-go: the non-fix walk and its gh deadline. release-fixes-go: the origin read under the same rule. release-stage-go: Stage, which runs both. release-stage-switch: the wiring through which `_step` runs Stage.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/stage.go:gh deadline, internal/release/stage_test.go:shared deadline cases, internal/release/nonfix.go:gh deadline, internal/release/fixes.go:origin deadline, tests/next_release_test.sh:lead-stop budget case, docs/port/swarm-names.tsv:SWARM_NON_FIX_WAIT row, scripts/allow/stage-3/release-calls-in-budget.md]
estimate_lines: 180
easy: false
---

# release_stage's gh calls end inside lead-stop's 45 s budget

Uses patch-rules-go's Deps (SWARM_NON_FIX_WAIT's raw value and the report's deadline), patch-walk-go's non-fix walk (its gh deadline: the report's, else SWARM_NON_FIX_WAIT, 60 s; nonfixBound, internal/release/nonfix.go:304-316, nonfixWaitDefault :19), release-fixes-go's origin read under the same rule (OriginNWO and fixesOriginAsk, internal/release/fixes.go:144-229, fixesWaitFor :231-242, fixesWaitDefault :33), release-stage-go's Stage (Deps.ReleaseStage, internal/release/stage.go:67), which runs the origin read and then the walk, and release-stage-switch's cmd/swarm wiring, through which `_step` runs it (next's releaseDeps, cmd/swarm/next.go:1099-1114, sets ReportEnd only on a bounded run). The folded calls-with-deadlines story's third part (#970), which had no test. Under `swarm.sh _step`, which the binary's `_lead-stop` runs inside its 45 s (internal/leadstop's stopSeconds, verdict.go:14, once hooks/lead-stop.sh's LEAD_STOP_SECONDS; cmd/swarm/lead_stop.go:38), no report deadline is set, so each of the two gh calls (origin_nwo's `gh repo view`, non_fix_change's `gh pr list`) may take 60 s, 120 s together, and the hook cuts the lead's stop. Fix: with no report deadline, Stage takes one deadline at its first gh call, SWARM_NON_FIX_WAIT's default 30 s (the report's own default), and both calls share it, the second getting only what is left. Under next and status the report's deadline still rules. Protected package: the user merges this PR. scripts/allow/stage-3/release-calls-in-budget.md names any changed line (P14).

**Done when:**
- (1) Go tests with a fake clock and a fake code host: an uncached origin read that takes 20 s and then succeeds, followed by a PR list that blocks until its context ends: both calls happen, the second's deadline is the 10 s left, and the whole ends by 30 s; with a report deadline both end at it. On a worktree copy without .git the first case goes red with the second call given a fresh deadline; the PR quotes the FAIL line. (2) A new case in tests/next_release_test.sh: under `swarm.sh _step` at the default wait, a gh stub where `gh repo view` answers after 20 s and the non-fix `gh pr list` hangs, every other gh call answering at once, returns within 45 s, and both calls are in the stub's log. (3) docs/port/swarm-names.tsv's SWARM_NON_FIX_WAIT row and every doc line that states the wait say 30 s, shared. (4) internal/layers' protected check, go test ./... and scripts/select-tests.sh --run pass.
