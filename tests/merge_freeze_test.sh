#!/usr/bin/env bash
# merge_freeze_test.sh — swarm.sh merge under the lead's release freeze (.swarm/release-freeze): a story
# merge with the file there prints the held line, exits 1 and makes no gh call at all, so no pr merge
# and no enqueue; once the file is removed, the same merge merges. internal/merge's TestHoldRelease
# holds the other routes and the unreadable file. On merge_fixture.sh.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

held="held: release freeze for v0.48.11 since 2026-12-25T12:30Z; rerun this merge after the lead lifts it"

# --- Frozen: the held line, exit 1, one merge line, and no gh call.
fresh; mkdir -p "${P}/.swarm"; echo "0.48.11 2026-12-25T12:30Z" > "${P}/.swarm/release-freeze"
merge "${URL}"
refused "frozen" "${held}"
check "frozen: no enqueue" bash -c "! grep -qi enqueue '${ROOT}/gh.log'"
is "frozen: no gh call" "" "$(cat "${ROOT}/gh.log")"
check "frozen: the story stays in review" grep -qx "status: review" "${S}"

# --- Lifted: the same merge merges.
rm "${P}/.swarm/release-freeze"
fresh; merge "${URL}"
is "lifted: exits 0" 0 "${rc}"
check "lifted: pr merge" merged
check "lifted: no held line" bash -c "! grep -qF 'release freeze' '${ROOT}/out'"

finish merge_freeze
