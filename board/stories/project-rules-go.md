---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [wait-pr-tests-outside, readers-exit, port-agent-starts]
needs: wait-pr-tests-outside: guard_forms_test.sh's lib() rewritten to run review-agent and conduct from outside.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/project.go, internal/brief/project_test.go, internal/brief/registry.go, cmd/swarm/rule.go, bin/ported/_rule, bin/lib/build.sh:project_rules, tests/diff_fixtures_project_rules.sh, tests/review_handoff_gaps_test.sh:lib harness, tests/nopy_list.txt:project_rules_body line, scripts/test-map.tsv:internal/brief row]
estimate_lines: 260
easy: false
---

# project_rules is Go, printed through a new `_rule` entry

Needs wait-pr-tests-outside: tests/guard_forms_test.sh's lib() driven from outside, since this PR makes review_brief and conduct_brief run the binary. Rules package internal/brief: ProjectRules(store, home, project, briefPath) (bin/lib/build.sh:614-625): rules.md, then the project brief, then the lesson-tagged lines of AGENTS.md, CLAUDE.md and .claude/CLAUDE.md, each once, in order, through iface.Store, with no grep or awk; a missing rules.md keeps its stderr line. New entry `_rule <name> [args]` (marker bin/ported/_rule), one table that each rules file fills from its own init, as cmd/swarm's entries register, so later stories add names without sharing a line. Its first name: `project-rules <brief-path>`; bash passes ${PROJECT_BRIEF}, so the path keeps its one bash copy. Bash project_rules becomes one binary_run line, for story_brief, review_brief, conduct_brief and the two codex fallback prompts. Its own fixtures: new tests/diff_fixtures_project_rules.sh runs `swarm.sh _review-brief` and the codex fallback prompt with rules.md missing, a brief without a final newline, and a lesson line in both AGENTS.md and CLAUDE.md; fx_project_rules_body runs the binary directly with the fixture's frame. tests/review_handoff_gaps_test.sh's lib harness (:58-71, port-tell's row), which calls review_brief and conduct_brief, gets binary_run's frame as lib-tests-frame did. At 9f40661c the only other harnesses that source bin/lib and call a function this epic ports are guard_forms_test.sh's (wait-pr-tests-outside rewrites it) and escalate_ladder_test.sh's (start-unclear-go). risk high: the text reaches all three briefs.

**Done when:**
- (1) project_rules is one binary_run line. tests/diff_run.sh --base <base> <head> is clean on the new fixtures and on tests/diff_fixtures_codex.sh. (2) Go tests from the bash's recorded outputs: no rules.md, a brief with and without a final newline, a lesson line in two files, a CLAUDE.md with none. On a worktree copy without .git they go red with the once-each filter dropped and with the brief read before rules.md; quoted. (3) tests/epic_briefs_test.sh, review_test.sh, review_handoff_gaps_test.sh, guard_forms_test.sh and codex_test.sh pass. (4) tests/nopy_list.txt has `project_rules_body python3 awk`, and tests/nopy_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
