---
kind: code
status: ready
epic: port-story
port: true
depends_on: []
touches: [tests/diff_fixtures_story_refusals.sh, scripts/test-map.tsv:tests/diff_fixtures_story_refusals.sh row]
estimate_lines: 230
easy: false
---

# Differential fixtures for what swarm.sh story refuses and no test covers

Tests only, on the bash (P2 step 1). story-port replaces build_story (bin/lib/build.sh:320-424 at 5038f55a). Most of its refusals have a test; the ones below have none, so a port could lose one and stay green. Each gets an `fx_story_refuse_*` fixture in a new file, tests/diff_fixtures_story_refusals.sh, over the project and stubs that tests/diff_fixtures_start_callers.sh and tests/diff_fixtures_story.sh already use.

**Fixtures:**
- fx_story_refuse_lead_hold: a ready story under `hold --lead`. tests/lead_hold_test.sh covers step-up and close, not a start.
- fx_story_refuse_operator: `kind: operator`.
- fx_story_refuse_args: three arguments.
- The old build's reasons (old_build_hold, :259) that tests/backlog_test.sh does not reach, each on a clean, pushed old worktree: fx_story_refuse_old_agent (its builder still in herdr), fx_story_refuse_old_no_agents (herdr lists no agents), fx_story_refuse_old_no_panes (herdr lists no panes), fx_story_refuse_old_unknown (a folder git does not know), fx_story_refuse_old_locked (a locked worktree), fx_story_refuse_old_no_gh (gh cannot list the PRs).
- The retry loop's two stops, each after a first try that ran nothing: fx_story_refuse_retry_unlisted (herdr cannot list its agents or panes) and fx_story_refuse_retry_pane (the failed try's pane will not close).

**Done when:**
- (1) Each fixture runs `swarm.sh story` from outside, and prints its own refusal, exits non-zero and leaves no worktree, branch or brief that was not there before. The old build ones leave the old build as it was. The retry ones make one start.
- (2) tests/diff_run.sh, head against head, is clean on all eleven.
- (3) On a worktree copy without .git, with that refusal taken out of the bash, each fixture shows a difference. The PR quotes one DIFF line for each.
- (4) The file has a scripts/test-map.tsv row. `git diff --name-only origin/main...HEAD -- tests` lists only tests/diff_fixtures_story_refusals.sh. No file under bin/ changes.
