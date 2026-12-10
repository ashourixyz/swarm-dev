#!/usr/bin/env bash
# unblock_scan_test.sh — unblock's board read in the binary (_unblock-scan) and its fallback. On the
# rules board of tests/diff_fixtures_unblock_scan.sh, _unblock-scan names the stories unblock visits,
# and unblock --startable prints the same lines, writes the same board state and logs the same events
# with the scan as with a binary that has no scan, when bash reads the board story by story. Every
# stand-in binary below runs the real one (make test's SWARMDEV_BIN) for any other entry, as each state
# write takes its lock through _board-lock.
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
# state <proj> — every board-state file of <proj>, by name and content.
state() { ( cd "$1/.swarm/board-state" || exit 1 && for f in stories/*; do [[ ! -f "${f}" ]] || { echo "== ${f}"; cat "${f}"; }; done ); }
# events <proj> — events.tsv without its time column.
events() { cut -f2- "$1/.swarm/events.tsv"; }

unblock_scan_board "${ROOT}/bin-run"
unblock_scan_board "${ROOT}/no-bin"

# The scan's rows, in board order: each story unblock visits, and the open deps stacked_on is asked about.
check "_unblock-scan names the stories unblock visits, each stacking one with its open deps" \
  "afteronly|free|held|hist|split-closed|stacked-gone|stacked	rev|zchain	free" \
  "$(run "${ROOT}/bin-run" _unblock-scan | sed 's/	$//' | paste -sd'|' -)"

want="ready: afteronly|ready: free|ready: held|ready: hist|ready: split-closed|ready: stacked-gone|ready: stacked (stacked on rev)|startable: free|startable: held|startable: ready-one|startable: stacked-gone|startable: stacked (stacked on rev)"
check "with the binary, unblock --startable readies each story and lists e1's startable ones" "${want}" \
  "$(run "${ROOT}/bin-run" unblock --startable e1 | paste -sd'|' -)"
# A binary with no _unblock-scan entry, as one built before it: it refuses the name with a usage exit.
# shellcheck disable=SC2016 # the stub's sh expands $1 and $@
printf '#!/bin/sh\n[ "$1" != _unblock-scan ] || exit 2\nexec "%s" "$@"\n' "${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}" > "${ROOT}/no-scan"
chmod +x "${ROOT}/no-scan"
check "with no scan in the binary, unblock falls back to its own loop and prints the same lines" "${want}" \
  "$(SWARMDEV_BIN="${ROOT}/no-scan" run "${ROOT}/no-bin" unblock --startable e1 | paste -sd'|' -)"
check "both runs write the same board state" "$(state "${ROOT}/no-bin")" "$(state "${ROOT}/bin-run")"
check "both runs log the same events" "$(events "${ROOT}/no-bin")" "$(events "${ROOT}/bin-run")"
check "held, with no worktree, loses its held_by and prs as it is readied" \
  "held_by:|held_by@base: other|prs:|prs@base: https://github.com/o/r/pull/2|status: ready|status@base: blocked" \
  "$(paste -sd'|' - < "${ROOT}/bin-run/.swarm/board-state/stories/held")"

# A stand-in binary: its scan names ready-one, which is not blocked, and free. unblock visits only the
# stories a scan names, and reads each one's status again first, so it readies free alone.
unblock_scan_board "${ROOT}/stub"
# shellcheck disable=SC2016 # the stub's sh expands $1 and $@
printf '#!/bin/sh\n[ "$1" = _unblock-scan ] || exec "%s" "$@"\nprintf "ready-one\\t\\nfree\\t\\n"\n' "${SWARMDEV_BIN}" > "${ROOT}/stub-scan"
chmod +x "${ROOT}/stub-scan"
check "unblock readies only what the scan names, and skips a named story that is no longer blocked" "ready: free" \
  "$(SWARMDEV_BIN="${ROOT}/stub-scan" run "${ROOT}/stub" unblock | paste -sd'|' -)"
# A binary whose scan fails: unblock falls back to its own loop, as with no scan.
unblock_scan_board "${ROOT}/fail"
# shellcheck disable=SC2016 # the stub's sh expands $1 and $@
printf '#!/bin/sh\n[ "$1" = _unblock-scan ] || exec "%s" "$@"\nexit 1\n' "${SWARMDEV_BIN}" > "${ROOT}/fail-scan"; chmod +x "${ROOT}/fail-scan"
check "with a scan that fails, unblock falls back and readies every story its own loop does" "${want%%|startable:*}" \
  "$(SWARMDEV_BIN="${ROOT}/fail-scan" run "${ROOT}/fail" unblock | paste -sd'|' -)"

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

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
