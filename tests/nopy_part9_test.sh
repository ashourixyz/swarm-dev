#!/usr/bin/env bash
# nopy_part9_test.sh — part 9 of nopy_test.sh, whose header says what each part runs.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck disable=SC2034 # nopy_test.sh reads it
TEST_PART=9
# shellcheck source=/dev/null # make lint checks it on its own
source "$(dirname "${BASH_SOURCE[0]}")/nopy_test.sh"
