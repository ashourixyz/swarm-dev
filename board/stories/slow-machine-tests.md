---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [slow-machine-go, ]
needs: slow-machine-go: the `_slow-machine` entry and its fast, docker and timeout verdicts, which scripts/test.sh acts on.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [scripts/test.sh:slow machine check, scripts/select-tests.sh:--run slow path, scripts/test-docker.sh:SWARM_IN_DOCKER, tests/select_tests_test.sh:slow machine cases, AGENTS.md:select-tests slow machine sentence]
estimate_lines: 160
easy: false
---

# select-tests.sh --run and make test act on a slow machine: the selection runs in Docker, or with the raised timeout

Needs slow-machine-go: the `_slow-machine` entry and its verdict line. Retires the memory note swarm-dev-local-tests-slow-on-this-mac; the PR says so. scripts/test.sh, once the binary is built and before any file runs, runs `$SWARMDEV_BIN _slow-machine --timeout <TEST_FILE_TIMEOUT> <files>` and prints its lines. On `docker` it runs the same selection (TESTS, JOBS, SHARD as given) through `make test-docker` and exits with its status. On `timeout <n>` it sets TEST_FILE_TIMEOUT to n for the watchdog of this run and goes on. On `fast` it goes on as today. scripts/select-tests.sh --run reaches it through make test, so both entry points act the same. A nested make test (a test inside a run), a run inside Docker (SWARM_IN_DOCKER, which scripts/test-docker.sh sets in the container), and a run with SWARM_SLOW_CHECK=off skip the check, so nothing redirects twice. scripts/ is contributor tooling; the decision is the binary's.

**Done when:**
- (1) tests/select_tests_test.sh, with a git stub that sleeps 0.6 s: select-tests.sh --run with a docker stub runs the mapped files through a stubbed make test-docker with the same TESTS and JOBS and exits with its status; without docker, the watchdog's timeout is three times the given one (a test file that sleeps past the old limit and under the new one passes); a nested run and a run with SWARM_IN_DOCKER set never call the check. (2) The same cases through `make test TESTS=<file>` directly. (3) AGENTS.md's select-tests paragraph says so, its own sentence. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
