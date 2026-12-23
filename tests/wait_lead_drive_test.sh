#!/usr/bin/env bash
# wait_lead_drive_test.sh — wait --lead's tick of the drive, which the binary runs in-process each poll
# (cmd/swarm/lead_wait.go; its cadence, --load-held and exits are internal/leadwait's and cmd/swarm's
# tests): with the drive off, several polls run neither reconcile nor unblock, so wait --lead's own loop
# moves no board; and with it on, the real tick's need: line ends the wait, with reconcile and unblock
# run from the tick.
# gh, herdr and ps are stubs on PATH (wait_lead_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; [[ -z "${tpid}" ]] || kill "${tpid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"
mkdir -p "${P}/docs/epics"   # the real entry stops on a board whose epics folder cannot be listed

# lists — how many herdr agent lists the run read: wait --lead reads one a poll, and these boards hold
# no line that reads a second.
lists() { grep -c '^agent list' "${ROOT}/herdr.log" 2>/dev/null || true; }
last_line() { tail -n 1 "${ROOT}/out"; }
# blank — an empty board with an empty config, no events, no board state (an earlier case's unblock keeps
# its story's status there), no earlier run, no drive state and no log.
blank() {
  stop
  rm -f "${B}"/*.md "${P}/.swarm/events.tsv" "${ROOT}"/*.log
  rm -rf "${P}/.swarm/lead" "${P}/.swarm/drive" "${P}/.swarm/board-state"
  again
  : > "${P}/.claude/swarm/config"
}

# --- reconcile and unblock only from the drive's tick. A board where each would act: wd-r, ready with one PR,
# whose state reconcile reads with gh pr view <URL> --json state (pr_state; a repo with one PR to read
# makes no graphql call), and wd-b, blocked on wd-gone, which has no file, so unblock readies it and
# logs `unblock wd-b`. With the drive off, neither may happen over several polls: if wait --lead's own
# loop ran either, the lead's wait and the drive would both move the board.
RECONCILE_READ="pr view ${URL} --json state"
# board — that board, its PR's head green.
board() {
  echo "${H}" > "${FX}/head"; checks success
  item wd-r "kind: code" "status: ready" "prs: ${URL}"
  item wd-b "kind: code" "status: blocked" "depends_on: [wd-gone]"
}
# gh_calls <line> — how many of gh's calls were exactly <line>.
gh_calls() { if [[ -f "${ROOT}/gh.log" ]]; then grep -cxF -- "$1" "${ROOT}/gh.log" || true; else echo 0; fi; }
# unblocked — the slugs events.tsv's unblock lines name, one a line.
unblocked() { awk -F'\t' '$2 == "unblock" { print $3 }' "${P}/.swarm/events.tsv" 2>/dev/null || true; }
blank
board
lead SWARM_LEAD_DRIVE=off 6000
check "with the drive off, on that board the run ends at its timeout, after several polls" \
  test "$(last_line)|$(rc)|$(( $(lists) >= 2 ))" == "$(timed_out 1)|1|1"
check "over those polls no reconcile ran: gh never read wd-r's PR state" test "$(gh_calls "${RECONCILE_READ}")" == 0
check "and no unblock ran: events.tsv has no unblock line" test "$(unblocked)" == ""
# The same board, with each run by hand: the checks above see them when they run.
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" reconcile > "${ROOT}/rec.out" 2>&1) || true
check "a reconcile by hand on that board reads wd-r's PR state" test "$(gh_calls "${RECONCILE_READ}")" == 1
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" unblock > "${ROOT}/unb.out" 2>&1) || true
check "an unblock by hand readies wd-b and logs its unblock line" \
  test "$(grep -c '^ready: wd-b$' "${ROOT}/unb.out" || true)|$(unblocked)" == "1|wd-b"

# --- the real tick. If its need: line went somewhere wait --lead does not print, or did not end the wait,
# the lead would not hear of a ready kind: lead story. Its first tick is due, so it runs reconcile and
# unblock as forms, on the same board.
NEED="need: lead: wd-l is a ready kind: lead story, an owner's decision"
blank
board
item wd-l "kind: lead" "status: ready"
lead SWARM_LEAD_DRIVE=on 120000
check "the real drive tick's need: line ends the wait on its first poll, exit 0, with no timeout: line" \
  test "$(rc)|$(grep -cxF "${NEED}" "${ROOT}/out" || true)|$(grep -c '^timeout: ' "${ROOT}/out" || true)" == "0|1|0"
check "the real tick ran reconcile, which read wd-r's PR state, and unblock, which readied wd-b" \
  test "$(( $(gh_calls "${RECONCILE_READ}") >= 1 ))|$(unblocked)" == "1|wd-b"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
