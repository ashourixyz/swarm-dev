#!/usr/bin/env bash
# wait_lead_drive_test.sh — wait --lead's tick of the drive (lead_drive): one `_drive tick` call a poll,
# with --load-held while load_hold would hold a new build, whose die never ends the wait; a DRIVE_NEED
# exit (10) ends the wait with the entry's need: line, and a 0 exit with drive: lines does not; across
# several polls reconcile and unblock never run from wait --lead's own bash; and the real entry's need:
# line ends the wait as the stub's does, with reconcile and unblock run from the entry.
# The binary is a wrapper (SWARMDEV_BIN) around the one make test built. Its `_drive` logs each call's
# arguments to ${ROOT}/drive.log, then prints ${FX}/drive.out and exits with ${FX}/drive.rc (0 without
# one), or runs the real entry while ${FX}/drive.real exists; every other name runs the real binary.
# gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh), and so is uptime, which gives a load
# of 500, so max_load = 0.5 holds new work on any machine.
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
REAL_BIN="${SWARMDEV_BIN}"
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; [[ -z "${tpid}" ]] || kill "${tpid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"
export SWARM_LEAD_DRIVE=on   # test_helpers.sh turns it off for every other test
mkdir -p "${P}/docs/epics"   # the real entry stops on a board whose epics folder cannot be listed

WRAP="${ROOT}/swarm-bin"
printf '#!/bin/sh\nREAL="%s"; FX="%s"; LOG="%s"\n' "${REAL_BIN}" "${FX}" "${ROOT}/drive.log" > "${WRAP}"
cat >> "${WRAP}" <<'STUB'
[ "$1" = _drive ] || exec "${REAL}" "$@"
echo "$*" >> "${LOG}"
[ ! -e "${FX}/drive.real" ] || exec "${REAL}" "$@"
cat "${FX}/drive.out" 2>/dev/null || true
exit "$(cat "${FX}/drive.rc" 2>/dev/null || echo 0)"
STUB
printf '#!/bin/sh\necho " 10:00  up 1 day, 2 users, load averages: 500.00 400.00 300.00"\n' > "${ROOT}/bin/uptime"
chmod +x "${WRAP}" "${ROOT}/bin/uptime"
export SWARMDEV_BIN="${WRAP}"

# drives — how many _drive calls the wrapper logged. lists — how many herdr agent lists the run read:
# wait --lead reads one a poll (lead_agents), and these boards hold no line that reads a second.
drives() { grep -c '' "${ROOT}/drive.log" 2>/dev/null || true; }
lists() { grep -c '^agent list' "${ROOT}/herdr.log" 2>/dev/null || true; }
last_line() { tail -n 1 "${ROOT}/out"; }
# blank [config line]... — an empty board with the config lines, no events, no board state (an earlier
# case's unblock keeps its story's status there), no earlier run, no drive output, state or log.
blank() {
  stop
  rm -f "${B}"/*.md "${P}/.swarm/events.tsv" "${ROOT}"/*.log "${FX}"/drive.*
  rm -rf "${P}/.swarm/lead" "${P}/.swarm/drive" "${P}/.swarm/board-state"
  again
  printf '%s\n' "$@" > "${P}/.claude/swarm/config"
}

# --- once a poll. If wait --lead stopped calling the tick, or called it on some polls only, the drive's
# steps would wait on a lead's loop again.
blank
lead 6000
check "with nothing new, the run ends at its timeout" test "$(last_line)|$(rc)" == "$(timed_out 1)|1"
check "wait --lead calls the drive's tick once a poll, over several polls" \
  test "$(drives)|$(( $(lists) >= 2 ))" == "$(lists)|1"
check "each call is _drive tick, with no --load-held while max_load is off" test "$(sort -u "${ROOT}/drive.log")" == "_drive tick"

# --- load held. If load_hold's die reached wait --lead's shell, an over-loaded machine would end every
# wait; if --load-held were dropped, the drive would wake conductors to start new work.
blank "max_load = 0.5"
lead 3000
check "with load_hold holding new work, the wait goes on to its timeout, with no wait-failed: line" \
  test "$(last_line)|$(rc)|$(grep -c '^wait-failed: ' "${ROOT}/out" || true)" == "$(timed_out 1)|1|0"
check "each call passes --load-held" test "$(sort -u "${ROOT}/drive.log")|$(( $(drives) >= 1 ))" == "_drive tick --load-held|1"

# --- DRIVE_NEED. If wait --lead went on past the entry's need: line, nobody would read it until the
# timeout, an hour later.
NEED="need: lead: wd-l is a ready kind: lead story, an owner's decision"
blank
printf 'drive: tidy --yes\n%s\n' "${NEED}" > "${FX}/drive.out"; echo 10 > "${FX}/drive.rc"
lead 20000
check "a DRIVE_NEED exit ends the wait on its first poll, exit 0, with the entry's lines and no timeout: line" \
  test "$(out)|$(rc)|$(drives)" == "drive: tidy --yes
${NEED}|0|1"

# --- a 0 exit. If drive: lines ended the wait, every tick that tidied would wake the lead for nothing.
blank
echo 'drive: close conduct-wd' > "${FX}/drive.out"
lead 3000
check "a 0 exit with drive: lines does not end the wait: it goes on to its timeout" test "$(last_line)|$(rc)" == "$(timed_out 1)|1"
check "each poll's drive: line is printed" \
  test "$(grep -c '^drive: close conduct-wd$' "${ROOT}/out" || true)|$(( $(drives) >= 2 ))" == "$(drives)|1"

# --- reconcile and unblock only from the entry. A board where each would act: wd-r, ready with one PR,
# whose state reconcile reads with gh pr view <URL> --json state (pr_state; a repo with one PR to read
# makes no graphql call), and wd-b, blocked on wd-gone, which has no file, so unblock readies it and
# logs `unblock wd-b`. With the stub's tick doing nothing, neither may happen over several polls: if
# wait --lead's own bash ran either, the lead's wait and the drive would both move the board.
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
lead 6000
check "on that board the run ends at its timeout, after several polls, each with one tick" \
  test "$(last_line)|$(rc)|$(drives)|$(( $(lists) >= 2 ))" == "$(timed_out 1)|1|$(lists)|1"
check "over those polls no reconcile ran: gh never read wd-r's PR state" test "$(gh_calls "${RECONCILE_READ}")" == 0
check "and no unblock ran: events.tsv has no unblock line" test "$(unblocked)" == ""
# The same board, with each run by hand: the checks above see them when they run.
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" reconcile > "${ROOT}/rec.out" 2>&1) || true
check "a reconcile by hand on that board reads wd-r's PR state" test "$(gh_calls "${RECONCILE_READ}")" == 1
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" unblock > "${ROOT}/unb.out" 2>&1) || true
check "an unblock by hand readies wd-b and logs its unblock line" \
  test "$(grep -c '^ready: wd-b$' "${ROOT}/unb.out" || true)|$(unblocked)" == "1|wd-b"

# --- the real entry. The stub's exits stand in for cmd/swarm/drive.go's: if its DRIVE_NEED changed, or
# its need: line went somewhere wait --lead does not print, the lead would not hear of a ready kind: lead
# story. Its first tick is due, so it runs reconcile and unblock as forms, on the same board.
blank
board
item wd-l "kind: lead" "status: ready"
: > "${FX}/drive.real"
lead 120000
check "the real _drive tick's need: line ends the wait on its first poll, exit 0, with no timeout: line" \
  test "$(rc)|$(grep -cxF "${NEED}" "${ROOT}/out" || true)|$(grep -c '^timeout: ' "${ROOT}/out" || true)|$(drives)" == "0|1|0|1"
check "the real tick ran reconcile, which read wd-r's PR state, and unblock, which readied wd-b" \
  test "$(( $(gh_calls "${RECONCILE_READ}") >= 1 ))|$(unblocked)" == "1|wd-b"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
