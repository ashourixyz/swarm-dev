---
status: active
parent: no-more-bash
depends_on: [bash-tests-delete, bash-tests-merge, bash-tests-reports, bash-tests-lead, bash-tests-builds, go-starter-tests, ci-scripts-to-go, speed-run-out]
---

# The bash test runner and the tools around it are gone

scripts/test.sh, test-docker.sh, select-tests.sh, select_tests.py, test-map.tsv, lint, the test helpers and most of the Makefile exist to run bash tests. 21 product Go files read their logs or name them. Their own tests are 14 files, 3,203 lines. Four more, 1,047 lines, came from bash-tests-delete: they check the shell that stays, or the bash runner.

**Done when:**
1. Those files are gone, and `go test ./...` is how a person, a builder and CI run the tests.
2. The product code, settings, guard rules, briefs, AGENTS.md and docs that named them are changed or deleted with them.
3. The required checks keep their names, and each still goes red when what stands behind it fails or never runs.
4. No `tests/*_test.sh`, `tests/diff_fixtures_*.sh` or bash test helper is left, and nothing in the repo names one.
5. For each case of a tool's test it moves to Go, the PR shows a break both tests catch. A test whose tool is deleted goes with it.
6. The parent's CI times hold, measured over 20 PRs and 20 merge queue runs.

**Out of scope:** changing what the starter and hooks do. Go checks of their text are in scope: loose patterns (loose_match), unbounded waits (timeouts) and what agent_state greps. So are two cases of live_logs: merge-guard.sh and lead-stop.sh, run from a worktree under SWARM_FORBID_PROJECT, write no event line.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story.
**Areas:** scripts/test.sh, scripts/test-docker.sh, scripts/select-tests.sh, scripts/select_tests.py, scripts/test-map.tsv, scripts/lint, tests/test_helpers.sh, tests/readonly, tests/claude_stub.sh, tests/merge_fixture.sh, tests/upgrade_fixture.sh, tests/next_fixture.sh, tests/events_tail_helpers.sh, tests/swarm_commands.sh, .github/workflows/ci.yml:shellcheck, .github/workflows/ci.yml:test-shard, .github/workflows/ci.yml:test, Makefile:test, Makefile:test-docker, Makefile:lint, Makefile:check, internal/optimise/testcap.go, internal/optimise/records.go:test runs, internal/sections/flow_test_runs.go, internal/slowmachine, internal/brief/rules.go:test rules, internal/brief/story.go:test rules, internal/brief/conduct_rules.go:test rules, internal/guard/suite.go:make test rule, internal/guard/verdict.go:make test, internal/guard/stop.go:stop_test_group, internal/merge/requeue.go:FAIL lines, internal/cihealth/reads.go:FAIL lines, internal/handover/copy.go:test-runs, internal/listfile/listfile.go:Names, cmd/swarm/slow_machine.go, cmd/swarm/go_cache.go, AGENTS.md:tests, docs/running.md:Test tooling, docs/reference-building.md:make test, docs/reference-logs.md:test-runs, docs/reference-merging.md:guard's make test rule, internal/testrun, internal/optimise/ci.go, internal/cihealth/flaky.go, internal/sections/flow_ci_health.go, internal/touchesrows, cmd/swarm/optimise.go, cmd/swarm/tidy.go, cmd/swarm/union_file.go, cmd/swarm/frame_arms.go, cmd/swarm/main_test.go:TestMain, internal/layers, .github/workflows/go.yml, .github/workflows/macos.yml:SUBSET, docs/features.tsv, docs/port-leftovers, bin/readonly, the files below
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): agent_state, flow_test_runs, go_cache_trim, lint, live_logs, loose_match, runner_binary, select_tests, sleep_scale, test_cap, test_docker, test_file_timeout, test_helpers, test_refusal, test_runner, test_runs_log, test_shard, timeouts.
