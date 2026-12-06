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

# Differential fixtures for the review brief: stacked, codex off, review_verify full, the ladder, merge = agent, a fix-main story and a space in the path

Needs rule-fixtures' `_review-brief` setup in tests/diff_fixtures_rules.sh, which this file reuses; none of its round 1 and round 2 fixtures is repeated. Tests only, on the bash. New tests/diff_fixtures_review_brief.sh runs `swarm.sh _review-brief` on both trees, one fixture per input that changes a line of review_brief (bin/lib/build.sh:1689-1954): fx_review_brief_stacked (a stacked event `ok (on <p>)` then its ok story line, for review_stack_note), fx_review_brief_codex_off (bot_review_gate, with codex_minutes set), fx_review_brief_verify_full on rounds 1 and 2, fx_review_brief_ladder (escalate_ladder set), fx_review_brief_demote (round 1 with demote_kinds=duplicate-code,efficiency, the demote line and its ', ' list), fx_review_brief_merge_agent (review_handoff's merge line), fx_review_brief_fix_main (a fix-main story whose owning conductor is on record, story_conductor), fx_review_brief_repo (a story with a repo: line) and fx_review_brief_space (a project path with a space and an apostrophe, the %q-quoted swarm.sh prefix). These are the whole-brief byte comparisons review-brief-switch is held to.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every new fixture. (2) On a worktree copy without .git, a head tree with review_stack_note's line dropped, bot_review_gate's poll seconds changed, the demote line dropped and story_conductor's fix-main branch dropped makes the matching fixture differ; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
