---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
fix: true
depends_on: [merge-queue-covered-go, ]
needs: merge-queue-covered-go: the `_ci-gate queue-main` form and its ok and full results, which merge_pr runs before ci_gate main.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/merge.sh:merge_pr main CI wait, tests/merge_main_ci_test.sh:queue covered cases, scripts/allow/stage-2/merge-queue-main-ci.md, docs/reference-merging.md:merging queue covered line]
estimate_lines: 150
easy: false
---

# swarm.sh merge takes the merge queue's green run as CI on main, and waits only for the push-only workflows

Needs merge-queue-covered-go: the `_ci-gate queue-main` form and its ok and full results, which merge_pr runs. In merge_pr's main wait (bin/lib/merge.sh:1862-1880), a merge that went through the queue runs `_ci-gate queue-main` first. On ok it skips `ci_gate main`, sets rc to MAIN_CI_OK and why to `ok (queue run on <sha7>)`, and goes on exactly as on a green main. So main_notes, the main-ci event, clear_red_main, the --board step and release_upgrade all see a green main. MAIN_CI_COVERED keeps its one meaning: left to a newer merge's wait. On full, or any other exit, it runs `ci_gate main` as today. A direct (unqueued) merge never runs the form. The skip writes no main-waits record, so an older merge never hands its wait to this one: it waits itself. The new reads change fx_merge_queue's gh calls and main-ci line (tests/diff_fixtures_merge.sh), so the PR adds scripts/allow/stage-2/merge-queue-main-ci.md naming each difference. The change is a small fix to bash not yet ported: the PR names merge-switch (port-merge) as the story that carries the branch into Go. Protected (bin/lib/merge.sh): the user merges it. The PR quotes, as before times, the main-CI wait of the last 10 queued merges from events.tsv, and the queue-covered case's time in its test. The real after time exists only once a queued merge runs this code; the lead quotes it from this PR's own merge in a PR comment.

**Done when:**
- (1) tests/merge_main_ci_test.sh, with a gh stub and a merge queue: an ordinary queued merge whose queue run covers main prints `main-ci: ok (queue run on <sha7>)`, logs it, and polls no workflow it covered; a covered --board merge reaches its ready_tell step; a covered --release merge reaches release_upgrade with a green main; a covered merge clears an earlier red-main record; a full answer, and a pending-then-red push-only run, wait or fail as today with today's wording; a direct merge never runs the form. (2) tests/diff_run.sh --base <base> differs on fx_merge_queue only as the allow entry names. (3) docs/reference-merging.md's merging section says so, its own item. (4) The PR body quotes the before times. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
