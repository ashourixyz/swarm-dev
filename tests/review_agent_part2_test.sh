#!/usr/bin/env bash
# review_agent_part2_test.sh — part 2 of review_agent_test.sh, whose header says what each part runs.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck disable=SC2034 # review_agent_test.sh reads it
TEST_PART=2
# shellcheck source=/dev/null # make lint checks it on its own
source "$(dirname "${BASH_SOURCE[0]}")/review_agent_test.sh"
