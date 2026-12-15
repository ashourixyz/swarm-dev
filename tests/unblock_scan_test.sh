#!/usr/bin/env bash
# unblock_scan_test.sh — unblock's board read in the binary (_unblock-scan, internal/unblockscan's
# Scan, which the binary's unblock walks). On the rules board of tests/diff_fixtures_unblock_scan.sh,
# _unblock-scan names the stories unblock visits, and unblock --startable readies each of them and
# lists e1's startable stories. On a board outside a git repo, unblock readies a story whose deps
# finish moved to stories/done/ (issue 2138).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck source=tests/diff_fixtures_unblock_scan.sh
source "$(dirname "${BASH_SOURCE[0]}")/diff_fixtures_unblock_scan.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# run <proj> <args>... — swarm.sh in <proj>, stderr dropped, outside any herdr (lead_rename would
# label the workspace the test runs in).
run() { local p="$1"; shift; ( cd "${p}" || exit 1 && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_WORKSPACE_ID bash "${SWARM}" "$@" 2>/dev/null ); }

unblock_scan_board "${ROOT}/bin-run"

# The scan's rows, in board order: each story unblock visits, and the open deps stacked_on is asked about.
check "_unblock-scan names the stories unblock visits, each stacking one with its open deps" \
  "afteronly|free|held|hist|split-closed|stacked-gone|stacked	rev|zchain	free" \
  "$(run "${ROOT}/bin-run" _unblock-scan | sed 's/	$//' | paste -sd'|' -)"

want="ready: afteronly|ready: free|ready: held|ready: hist|ready: split-closed|ready: stacked-gone|ready: stacked (stacked on rev)|startable: free|startable: held|startable: ready-one|startable: stacked-gone|startable: stacked (stacked on rev)"
check "with the binary, unblock --startable readies each story and lists e1's startable ones" "${want}" \
  "$(run "${ROOT}/bin-run" unblock --startable e1 | paste -sd'|' -)"
check "held, with no worktree, loses its held_by and prs as it is readied" \
  "held_by:|held_by@base: other|prs:|prs@base: https://github.com/o/r/pull/2|status: ready|status@base: blocked" \
  "$(paste -sd'|' - < "${ROOT}/bin-run/.swarm/board-state/stories/held")"

# A lead story blocked on a story that has merged (its file gone, as finish leaves it) and on one
# marked done is readied like any other story: no rule skips kind: lead. next then names it with the
# epics it holds: its own epic c, c's split parent p, and x, which waits on p. If the scan or unblock's
# loop skips a lead story, or next drops its lead line, this goes red.
lp="${ROOT}/lead"
unblock_scan_project "${lp}"
printf '# the board\n' > "${lp}/docs/stories/README.md"
unblock_scan_item "${lp}/docs/epics" p "status: split"
unblock_scan_item "${lp}/docs/epics" c "status: active" "parent: p"
unblock_scan_item "${lp}/docs/epics" x "status: later" "depends_on: [p]"
unblock_scan_item "${lp}/docs/stories" merged-done "status: done" "epic: c"
unblock_scan_item "${lp}/docs/stories" lead-after "status: blocked" "kind: lead" "epic: c" "depends_on: [merged-gone, merged-done]"
check "the scan names a lead story blocked on merged stories, with nothing open" "lead-after	" "$(run "${lp}" _unblock-scan)"
check "unblock readies the lead story" "ready: lead-after" "$(run "${lp}" unblock)"
check "the lead story's board state says ready" "status: ready" "$(grep '^status: ' "${lp}/.swarm/board-state/stories/lead-after")"
check "next names the ready lead story and the epics it holds, through c's parent too" \
  "lead lead-after is ready and holds c p x, exit: do its steps, then swarm.sh finish lead-after" \
  "$(run "${lp}" next | grep '^lead ')"

# Issue 2138: on a board outside a git repo, a blocked story whose depends_on have all merged and
# been moved to stories/done/ by finish, in an epic whose own depends_on is done and moved to
# epics/done/, is readied. Live status lives in .swarm/board-state/, so the story's file keeps
# `status: blocked` while its state says ready. A story with a dep still in stories/ stays blocked.
# If openItem reads a dep whose file has left stories/ as open, the first checks go red.
op="${ROOT}/outside"
unblock_scan_project "${op}"
rm -rf "${op}/.git"   # no repo, so BOARD_IN_REPO is 0 and finish moves files to done/
unblock_scan_item "${op}/docs/epics" e0 "status: active"
unblock_scan_item "${op}/docs/epics" e1 "status: active" "depends_on: [e0]"
unblock_scan_item "${op}/docs/stories" d1 "status: ready" "epic: e1"
unblock_scan_item "${op}/docs/stories" d2 "status: ready" "epic: e1"
unblock_scan_item "${op}/docs/stories" open1 "status: blocked" "epic: e1"
unblock_scan_item "${op}/docs/stories" s "status: blocked" "epic: e1" "depends_on: [d1, d2]"
unblock_scan_item "${op}/docs/stories" w "status: blocked" "epic: e1" "depends_on: [d1, open1]"
printf 'status: review\nstatus@base: ready\n' > "${op}/.swarm/board-state/stories/d1"
printf 'status: review\nstatus@base: ready\n' > "${op}/.swarm/board-state/stories/d2"
mkdir -p "${op}/.swarm/board-state/epics"
printf 'status: done\nstatus@base: active\n' > "${op}/.swarm/board-state/epics/e0"
for i in d1 d2 e0; do run "${op}" finish "${i}" > /dev/null; done
check "finish moved the merged deps and the done epic to done/" "docs/epics/done/e0.md|docs/stories/done/d1.md|docs/stories/done/d2.md" \
  "$(cd "${op}" || exit 1 && find docs -path '*/done/*' -type f | sort | paste -sd'|' -)"
check "unblock readies the story whose deps all moved to stories/done/, and leaves the one with a dep in stories/" \
  "ready: s" "$(run "${op}" unblock)"
check "the readied story's board state says ready" "status: ready" "$(grep '^status: ' "${op}/.swarm/board-state/stories/s")"
check "the readied story's file keeps blocked: live status lives in board-state" "status: blocked" "$(grep '^status: ' "${op}/docs/stories/s.md")"
check "the story with a dep still in stories/ stays blocked" "status: blocked" \
  "$(grep -h '^status: ' "${op}/.swarm/board-state/stories/w" "${op}/docs/stories/w.md" 2>/dev/null | head -1)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
