---
status: active
parent: no-more-bash
depends_on: []
---

# The bash tests of the lead, waiting, telling and choosing the next step are gone, and Go checks what only they did

37 files, 8,840 lines. Go already catches most of what they check: about 89 cases have no Go test, and about 20 of those need the whole program.

**Done when:**
1. Each file on the list below is gone.
2. Each case that had no Go test has one, in the package that holds its rule. Only a case about the whole program starts it.
3. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
4. No package's tests run past 5 min in one CI job, and CI stays inside the parent's times: each PR gives the time before and after.

**Out of scope:** the tests of the starter, the hooks, the test runner and the CI scripts.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. A `cmd/swarm` test goes in a file named after its subject, so this epic and its siblings do not edit one file.
**Areas:** the files below, internal/next:tests, internal/noagent:tests, internal/closepanes:tests, internal/waitagent:tests, scripts/test-map.tsv:their rows, .github/workflows/go.yml:go-checks-shard
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): api_model_error, backlog, close_exact_tab, conductor_close, escalated_block, hold, idle_epic, idle_queue, idle_ready, lead_blocked, lead_bottleneck, lead_cmd, lead_handler, lead_hold, lead_queue_wait, next, next_release, next_watch_cache, no_agent, plan_lines, review_idle, stalls, step_lock_mixed, swarm_lead_gate, swarm_lead_rules, tell_lock, tell_queue, wait_bounds, wait_lead_agents, wait_lead_lines, wait_lead_refused, wait_lead_review, wait_signals, wait_stall, watch, watch_opened, watch_poll.
