---
status: active
parent: no-more-bash
depends_on: []
---

# The bash tests of starting builds, reviews, conductors and plans are gone, and Go checks what only they did

32 files, 9,687 lines. Go already catches most of what they check: about 77 cases have no Go test, and about 10 of those need the whole program.

**Done when:**
1. Each file on the list below is gone.
2. Each case that had no Go test has one, in the package that holds its rule. Only a case about the whole program starts it.
3. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
4. No package's tests run past 5 min in one CI job, and CI stays inside the parent's times: each PR gives the time before and after.

**Out of scope:** the tests of the starter, the hooks, the test runner and the CI scripts.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. A `cmd/swarm` test goes in a file named after its subject, so this epic and its siblings do not edit one file.
**Areas:** the files below, internal/brief:tests, internal/codexreview:tests, internal/start:tests, internal/nextpane:tests, internal/handover:tests, scripts/test-map.tsv:their rows, .github/workflows/go.yml:go-checks-shard
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): agent_labels, agent_start_retry, codex, codex_off, codex_rate_limit, conduct_backlog, conduct_preflight, epic_briefs, epic_goal, epic_layout, epic_wait, guard_forms, handover, handover_note, hld_command, name_cut, plan_epic, plan_epic_children, plan_hld, plan_names, restart, resume_report, review, review_agent, review_agent_part2, review_fail_lines, review_handoff_gaps, review_held, review_start_ahead, split_critic, start_cold_shell, workspace_labels.
