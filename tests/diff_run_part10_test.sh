#!/usr/bin/env bash
# diff_run_part10_test.sh — part 10 of diff_run_test.sh, whose header says what each part runs.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck disable=SC2034 # diff_run_test.sh reads it
TEST_PART=10
# shellcheck source=/dev/null # make lint checks it on its own
source "$(dirname "${BASH_SOURCE[0]}")/diff_run_test.sh"
