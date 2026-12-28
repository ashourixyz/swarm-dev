.PHONY: hooks test check lint

# Install the gitleaks pre-commit hook into .git/hooks.
hooks:
	cp scripts/pre-commit .git/hooks/pre-commit
	chmod +x .git/hooks/pre-commit
	@echo "Installed .git/hooks/pre-commit"

# Run TESTS (every tests/*_test.sh) through scripts/test.sh: JOBS at a time (one per CPU), then the
# files in SERIAL one at a time, each with a TMPDIR of its own. It prints a "run" line as a file starts,
# ok or FAIL with its seconds as it ends, each failed file's output after its phase, and fails if any
# file failed. swarm.sh's fixed sleeps run at a hundredth (SWARM_SLEEP_SCALE, unless set).
# Before any file runs, it builds ./cmd/swarm once and hands it to every test in SWARMDEV_BIN, so it
# needs go on PATH: with no go, or a build that fails, it fails before any file runs. A make test that
# a test starts of the same tree, while the run that built the binary is going, builds nothing.
# Then, on a machine whose process starts are slow, it runs the files through make test-docker, or
# with three times the timeout when there is no docker (scripts/test.sh: The slow-machine check).
# SERIAL: files whose timing does not hold up beside the others: wait_stall's millisecond slices are
# timed against a poll that slows under load, review_agent's fast waits against a timeout, and
# sleep_scale's own make test runs against a 5 s bound.
TESTS ?= tests/*_test.sh
SERIAL ?= tests/wait_stall_test.sh tests/review_agent_test.sh tests/sleep_scale_test.sh
# SLOW: the files that start first, each on a CI shard of its own: queue, merge_test, three files
# split from merge_test's cases (merge_rules, merge_rules_own_release, merge_queue; all on
# tests/merge_fixture.sh), and diff_run_test, which checks the differential run on two trees.
# CI's SHARD=i/N split gives each SLOW and SERIAL file a shard of its own, so ci.yml's shard count is
# at least the two lists' length (tests/test_shard_test.sh), and a SLOW file has three times the
# TEST_FILE_TIMEOUT. A file joins SLOW when the shard it shares runs longer than the
# SLOW shards do.
# flow_test_runs_test joined diff_run_test after the merge queue timed both out at the plain limit
# (tests/test_shard_test.sh pins both).
# epic_briefs_test, board_pr_test and nopy_test joined after builders' local runs killed them at the
# plain limit (TIMEOUT at 600 s) more than any other file outside SLOW.
# diff_run_test and nopy_test then hit three times the limit too, so each is split: its first part stays
# here, and the others (tests/<name>_part<k>_test.sh) run an equal share of its fixtures each, inside the plain limit.
# watch_cache_test joined when it set CI's floor: about 380 s, started after its shard's SLOW file, so
# that shard ran about 520 s where the next slowest ran about 410 s.
SLOW ?= tests/merge_test.sh tests/merge_rules_test.sh tests/merge_rules_own_release_test.sh \
  tests/merge_queue_test.sh tests/queue_test.sh tests/diff_run_test.sh tests/flow_test_runs_test.sh \
  tests/epic_briefs_test.sh tests/board_pr_test.sh tests/nopy_test.sh tests/watch_cache_test.sh
JOBS ?= $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)
export SWARM_SLEEP_SCALE ?= 0.01
# The recipe's shell execs the runner, so make's own child is scripts/test.sh and the TERM make passes
# on when it is killed (select-tests.sh --run execs make) reaches it. Linux's /bin/sh would otherwise
# stay between them, take that TERM and die, leaving the run going (tests/test_runner_test.sh).
test:
	@exec env JOBS="$(JOBS)" SERIAL="$(SERIAL)" SLOW="$(SLOW)" bash scripts/test.sh $(TESTS)

.PHONY: test-docker
# Run make test inside a Linux container built like CI's test-shard job (scripts/test-docker.sh), for a
# machine where make test runs many times slower than CI. It takes the TESTS, JOBS and SHARD given here,
# JOBS 4 when none is; it writes nothing into the checkout, and with no docker it says so and fails.
test-docker:
	@exec bash scripts/test-docker.sh

SHELLCHECK_FILES ?= bin/swarm.sh bin/binary.sh bin/lib/*.sh bin/gh-shim/gh hooks/*.sh scripts/pre-commit scripts/*.sh \
  tests/*.sh
# Run shellcheck over SHELLCHECK_FILES, the files CI's shellcheck step covers.
lint:
	@shellcheck $(SHELLCHECK_FILES)

# Run scripts/lint over LINT_FILES (every tests/*.sh, the helpers the tests source too; bin/'s shell
# files, for a ' in a comment inside a quoted program or a multi-line $( ); and every bin/lib/*.py, for
# a clock read outside bin/lib/clock.py; a pattern no file matches is left out, so the lint is never
# handed its name): it prints file:line: for each finding and fails if there is one. CI runs it beside
# shellcheck.
LINT_FILES ?= $(wildcard tests/*.sh bin/swarm.sh bin/binary.sh bin/lib/*.sh bin/gh-shim/gh bin/lib/*.py)
check:
	@python3 scripts/lint $(LINT_FILES)
