---
kind: code
status: ready
fix: true
touches: [.github/workflows/ci.yml:on.pull_request.types, .github/workflows/diff-run.yml:on.pull_request.types, .github/workflows/go.yml:on.pull_request.types, .github/workflows/speed.yml:on.pull_request.types, .github/workflows/zizmor.yml:on.pull_request.types, .github/workflows/build-check.yml:on.pull_request.types, tests/workflow_triggers_test.sh]
estimate_lines: 60
---

# Marking a reviewed draft ready no longer runs CI again on the same head

The user caught this on 2026-12-13.
`review-stage-run-from-stable` passed https://github.com/ashourixyz/swarm-dev/pull/2027 on head 6c606fe, which CI had already run green.
Then `swarm.sh _pr-ready` marked the draft ready. GitHub's `ready_for_review` event started every workflow again on that same head, and `diff-run-shard (4)` failed on a timing flake (`STUCK swarms_cut (a)`, https://github.com/ashourixyz/swarm-dev/actions/runs/49105428690/job/151052846825).
The review agent stopped, as its brief says to on a red head, and the PR sat for about 15 minutes until the user asked why the board was quiet.
The conductor re-ran the job and the PR then merged.

The re-run buys nothing: a draft PR already runs every job on its head, and the checks attach to the commit, not to the draft state.
`.github/workflows/macos.yml` already leaves `ready_for_review` out for this reason (its `on:` comment).
It also doubles CI for every story PR, about 17 minutes of `speed` alone.

The fix: drop `ready_for_review` from `on.pull_request.types` in ci.yml, diff-run.yml, go.yml, speed.yml, zizmor.yml and build-check.yml, each with the one-line reason macos.yml gives.
Check first that no job in them skips a draft (`github.event.pull_request.draft`), since a job that skips a draft would then never run on the ready PR; if one does, keep that workflow's trigger and say why in the PR.
Add `tests/workflow_triggers_test.sh`: it fails when any workflow under `.github/workflows/` with a `pull_request` trigger lists `ready_for_review`, and names the file.

**Done when:**
- (1) No workflow lists `ready_for_review`, and the PR quotes the check that no job skips a draft.
- (2) `tests/workflow_triggers_test.sh` passes, and goes red naming the file when `ready_for_review` is put back into one workflow on a worktree copy without `.git`; the PR quotes the FAIL line.
- (3) The test has a row in `scripts/test-map.tsv` for `.github/workflows/`.
- (4) zizmor and `scripts/select-tests.sh --run` pass.
- (5) A line in AGENTS.md's CI paragraph says marking a PR ready starts no workflow, and the test that holds it.
