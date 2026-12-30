---
status: active
parent: no-more-bash
depends_on: []
---

# The bash tests of reports, logs, setup and what the docs say are gone, and Go checks what only they did

52 files, 10,057 lines. Go already catches most of what they check: about 159 cases have no Go test, and about 18 of those need the whole program.

**Done when:**
1. Each file on the list below is gone.
2. Each case that had no Go test has one, in the package that holds its rule. Only a case about the whole program starts it.
3. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
4. No package's tests run past 5 min in one CI job, and CI stays inside the parent's times: each PR gives the time before and after.

**Out of scope:** the tests of the starter, the hooks, the test runner and the CI scripts.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. A `cmd/swarm` test goes in a file named after its subject, so this epic and its siblings do not edit one file.
**Areas:** the files below, internal/sections:tests, internal/layers:tests, internal/initproject:tests, internal/doctor:tests, internal/finished:tests, internal/plugin:tests, scripts/test-map.tsv:their rows, .github/workflows/go.yml:go-checks-shard
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): after_key, agent_names, command_names, concurrency_check, config, cost, doc_check, doctor, events, events_fixture, events_tail_stall, features, finished, flow_holds, flow_merges, flow_panes, flow_review_loops, flow_run_times, flow_start_failures, flow_tell_refusals, flow_totals, herdr_big_lists, incidents, init, init_bounds, intervene, llms, model_fit, optimise, outcomes, port_fields, port_locks, port_names, port_swarm_names, prediction_scores, recurring_kinds, removed, report_deadline, retro, retro_reaped, review_yield, rework, roles, skill, status_merge_rows, status_section_budget, status_section_times, status_states, swarms, time_in_state, usage_estimate, workflow_triggers.
