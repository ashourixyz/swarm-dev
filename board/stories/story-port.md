---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [brief-go, goal-preflight-go, goal-send-go, overlap-go, touches-rows-go, stack-go, start-retryable-go, tab-pane-go, story-checks-go, build-exists-go, story-frame-fields, story-fixtures, overlap-fixtures, start-agent-go, story-env-go, policy-port, base-port, trust-root-go, graph-go, graph-switch, agent-field-go, runner-calls-go, lead-session-go, name-clash-all-starts, start-caller-fixtures, flowq-holds, flowr-predictions, idle-switch, lq-switch, outcomes-port, release-stage-switch, flow-port, dataset-port, oj-switch, readers-exit, port-agent-starts, story-refusal-fixtures, old-build-go, story-build-go]
needs: story-build-go: internal/story's Build and its Deps. old-build-go: internal/oldbuild's Why and Clear. story-refusal-fixtures: the refusal fixtures. Every other entry is merged; the body names the Go each one left on main.
touches: [cmd/swarm/story.go, cmd/swarm/story_test.go, bin/ported/story, bin/swarm.sh:story arm, bin/lib/build.sh:build_story, bin/lib/build.sh:stack_start, bin/lib/build.sh:stack_brief, bin/lib/build.sh:merge_clash, bin/lib/build.sh:story_unpushed, bin/lib/build.sh:board_text, bin/lib/build.sh:touches_overlap, bin/lib/build.sh:touches_rows, bin/lib/build.sh:old_build_hold, bin/lib/build.sh:clear_old_build, bin/lib/build.sh:story_role, bin/lib/board.sh:clash_parent, docs/reference-models.md:Merge after note, docs/reference-models.md:escalate pairs line, docs/port/exit-codes.tsv:story rows, docs/port/fields.tsv:story attempts row, docs/port/fields.tsv:story epic row, docs/port/fields.tsv:story held_by row, docs/port/fields.tsv:story kind row, docs/port/fields.tsv:story repo row, docs/port/fields.tsv:story status row, scripts/test-map.tsv:cmd/swarm/story.go row, tests/nopy_list.txt:story body lines, tests/speed_list.txt:story line, tests/diff_fixtures_overlap.sh, tests/diff_fixtures_story.sh]
estimate_lines: 300
easy: false
---

# swarm.sh story runs in Go

The switch. story-build-go has the flow (internal/story's Build) and old-build-go the old build's checks (internal/oldbuild), both run by nothing. This story wires them, registers the entry and deletes the bash. risk high: it replaces every builder start.

Re-scoped 2026-12-20 against main at 5038f55a, where build_story is bin/lib/build.sh:320-424. Read that whole function again before you start: the step list below is what it did on that day.

**The entry.** cmd/swarm/story.go: entry `story`, marker bin/ported/story. First require_herdr's die, then the arguments (bin/swarm.sh's story arm): `<slug>`, `--strict <slug>` and `<slug> --strict`, with today's refusals (`story: too many arguments: ...`, `story: unknown argument '...'`, no slug). Then Build, with each of its Deps filled from what is on main:

- fix-main slug: fixmain.Wrote and fixmain.Why. Lead hold: hold.Why over events.tsv, dying when it cannot be read, as under_lead_hold does. Load: loadhold.Hold, with max_load off running nothing.
- clash parent, build exists, started elsewhere: internal/unblock's Board.ClashParent, BuildExists and StartedElsewhere. Overlap: touchesrows.OverlapCheck, its builder state from agentnames.BuilderState.
- role, unpushed: story.Role and story.Unpushed. env: agentenv's StoryEnv. Policy, repo, trust, base: internal/policy, base.RepoDir, trust.Root and trust.Decide, internal/base.
- goal: goal.Preflight, goal.Message and goal.Send. Open parents: graph.OpenParents.
- stacked start: stack's Start and Started.Brief. A Refusal with Blocked set puts the story back to blocked through frontmatter.Writer (internal/frontmatter/writer.go, as cmd/swarm/reset.go uses it), and so does stacked_on.
- the stack record: the run behind `_stack-allow set` (cmd/swarm/stack_allow.go), in process.
- brief: brief.Story's StoryBrief. Start: start.Start with OuterRetry set. Retry: startretry.Retryable and startretry.TabPane, agentnames.Field, the herdr adapter's PaneClose.
- herdr's agent list: iface.AgentRunner's `Agents(bound)`. The plan called it ListAgents; there is no such name.

**What stays in bash**, as other bash still calls it: story_path (goal_preflight, for step_up, step_up_resume and restart_fresh_ready), load_hold (lead_drive), start_retryable and tab_pane (review_start_failed), under_lead_hold, fix_main_wrote, fix_main_slug_why, goal_preflight, send_goal. The `_touches-rows` entry and its marker stay too: tests/board_state_test.sh, tests/concurrency_check_test.sh and tests/diff_fixtures_touches_rows.sh run it. The plan deleted both story_path and `_touches-rows`.

**What goes**, as build_story was its only caller: the twelve functions in touches. Check each again with grep before you delete it. No new bash arm and no `_` entry.

docs/reference-models.md names build_story twice (:411 the Merge after note, :504 the escalate pairs): name the Go. Test and fixture comments that cite bash function names stay as they are.

**Done when:**
- (1) story has its marker, its dispatch arm is gone, and bin/lib/build.sh and bin/lib/board.sh hold none of the twelve functions. tests/diff_fixtures_fix_main_slug.sh still finds story's refusal.
- (2) tests/diff_run.sh --base <base> <head> is clean on the fixtures in tests/diff_fixtures_story.sh, _overlap.sh, _brief.sh, _goal.sh, _clash.sh, _fix_main_slug.sh, _start_callers.sh (fx_start_story) and _story_refusals.sh. The no-PR-parent fixture shows the bash's event lines and no extra one.
- (3) These pass with no line changed: tests/stacked_test.sh, stacked_status_test.sh, stacked_restack_test.sh, epic_overlap_test.sh, epic_briefs_test.sh, start_cold_shell_test.sh, step_up_slow_start_test.sh, flow_start_failures_test.sh, epic_goal_test.sh, env_allowlist_test.sh, board_state_test.sh, events_test.sh, backlog_test.sh, lead_hold_test.sh and concurrency_check_test.sh.
- (4) Each behaviour below goes red when its Go is broken, on a worktree copy without .git; the PR quotes one FAIL or DIFF line for each:
  - the fix-main slug refusal under --strict: fx_fix_main_slug_story_planner, _wrote and _plain
  - the lead hold refusal: fx_story_refuse_lead_hold (story-refusal-fixtures)
  - the load hold under --strict: tests/backlog_test.sh, its three max_load checks
  - stack_on_clash (start on the clash's branch, stacked_on, the brief's line): tests/backlog_test.sh, "stack on clash on, one open PR"
  - started elsewhere: tests/backlog_test.sh, "a story whose only build is origin/story/rf"
  - an old build kept: tests/backlog_test.sh (uncommitted work, an open PR, an open pane, commits not on origin) and story-refusal-fixtures' old build fixtures (the rest)
  - an old build cleared, with the force-with-lease line in the brief: tests/backlog_test.sh, "a reused slug whose old build is clean"
  - the stack record emptied for a build on the base: tests/stacked_test.sh, "its start on the base empties the record"
  - a held story's kept build refused: tests/stacked_test.sh, "child was held until its parents merged"
  - no second start when a pane could not be closed or herdr cannot list: tests/env_allowlist_test.sh's rs-open, and story-refusal-fixtures' two retry fixtures
  - an earlier build's .goal.md dropped: tests/epic_goal_test.sh
  - a retry past STARTS_PER_REVIEW, a stacked retry with no stacked event, a --strict refusal that leaves a worktree, and a no-PR parent left ready
- (5) tests/nopy_list.txt has `story_stacked_body python3 awk sed perl`, `story_goal_body python3 awk sed perl` and `story_strict_body python3 awk sed perl`; tests/speed_list.txt has the clean stacked fixture; docs/port/exit-codes.tsv and fields.tsv name the Go; tests/nopy_test.sh, the speed job, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- (6) `git diff --name-only origin/main...HEAD -- tests` lists only files named in touches. The output is meant to be the same, so no scripts/allow/stage-3 entry is expected: if the run shows a difference you mean to keep, say so in your reply before you add one, so touches can name it.
