---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [rule-fixtures, readers-exit, port-story]
needs: rule-fixtures: tests/diff_fixtures_rules.sh's `_review-brief` setup, which this file reuses and does not repeat.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_review_brief.sh]
estimate_lines: 190
easy: true
---

# Differential fixtures for the review brief: stacked, codex_minutes, a risk: high story, a fix-main story, a repo: line and a space in the path

Needs rule-fixtures' `_review-brief` setup in tests/diff_fixtures_rules.sh, which this file reuses; none of its round 1 and round 2 fixtures is repeated. Tests only, on the bash. New tests/diff_fixtures_review_brief.sh runs `swarm.sh _review-brief` on both trees, one fixture per input that changes a line of review_brief (bin/lib/build.sh:1189-1471) and that rule-fixtures does not cover: fx_review_brief_stacked (a stacked event `ok (on <p>)` then its ok story line, for review_stack_note), fx_review_brief_codex_minutes (codex = off with codex_minutes set, the bot gate's wait), fx_review_brief_risk_high (a risk: high story under codex on, codex_loop_gate's skip stop), fx_review_brief_fix_main (a fix-main story whose owning conductor is on record, story_conductor), fx_review_brief_repo (a story with a repo: line) and fx_review_brief_space (a project path with a space and an apostrophe, the %q-quoted swarm.sh prefix). These are the whole-brief byte comparisons review-brief-switch is held to.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): rule-fixtures merged (#2454) with more fixtures than this plan assumed. It covers codex = off, builder_codex = off, review_verify = full on rounds 1 and 2, the ladder, demote_kinds on rounds 1 and 2, and merge = agent (fx_rules_review_*, tests/diff_fixtures_rules.sh:38-47), so this file drops its own codex off, review_verify, ladder, demote and merge = agent fixtures. The plan's codex off fixture was for codex_minutes, which rule-fixtures leaves at its default, so it stays as fx_review_brief_codex_minutes. The bot gate it reads is Go now (internal/review's BotGate, through `_review-gate bot`; #1980). A new input changes a line of the brief: a risk: high story's skip stop in codex_loop_gate (bin/lib/build.sh:1112-1116; #2574). review-skip-hold's story named this file as one whose fixtures carry that rule, so fx_review_brief_risk_high is added.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every new fixture. (2) On a worktree copy without .git, a head tree with review_stack_note's line dropped, the bot gate's codex_minutes ignored (internal/review's BotGate), codex_loop_gate's risk: high stop dropped and story_conductor's fix-main branch dropped makes the matching fixture differ; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
