#!/usr/bin/env bash
# wait_pr_test.sh — swarm.sh wait-pr: it polls ci_gate head on a PR's head until nothing is pending,
# exits 0 green (printing the head SHA and each check), 1 red, and 2 on a gh error, retrying only a
# transient one, at most 3 in a row. Checks that stay queued are read less often, and a rate limit
# with its budget spent waits once for the reset. cmd/swarm/moved_wait_test.go holds the rest
# of its cases. gh and sleep are stubs on PATH (wait_pr_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_pr_fixture.sh runs SWARM, and sets rc, took and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_pr_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_pr_fixture.sh"

# --- Pending, then green: exit 0, the head SHA and each check with its state.
fresh; checks "${FX}/checks.1" "$(run test in_progress)" "$(run lint completed success)"; wait_pr
is "pending then green: exits 0" 0 "${rc}"
is "pending then green: two reads" 2 "$(reads)"
check "pending then green: prints the head SHA" said "head ${H}"
check "pending then green: prints what it waits on" said "pending: test (in_progress)"
check "pending then green: prints each check with its state" grep -qxF "  test (success)" "${ROOT}/out"
check "pending then green: prints lint too" grep -qxF "  lint (success)" "${ROOT}/out"

# --- Checks that stay queued (no runner has them) are read less often: each read that finds them all
# queued and unchanged pauses twice the last, from the poll up to the cap (SWARM_WAIT_PR_POLL_MAX). Over
# 10 polls of queued checks the wait makes no more gh calls than that schedule's reads would. Time is
# the stub's clock (the pauses summed) and no pause is slept, so the counts do not hang on the machine.
BPOLL=2; BCAP=8; QUEUED=$((10 * BPOLL))
# schedule <poll> <cap> <window> — the schedule's reads in <window> seconds: one at 0, then one after each
# pause, the first a poll and each next twice the last, up to cap.
schedule() { local p="$1" t=0 n=0; while (( t < $3 )); do n=$((n + 1)); t=$((t + p)); p=$((p * 2 < $2 ? p * 2 : $2)); done; echo "${n}"; }
# calls <phase> — the stub's gh calls in that phase of the timeline.
calls() { grep -c "^$1 " "${FX}/phase.log" || true; }
fresh; : > "${FX}/nosleep"; echo "${QUEUED} queued" > "${FX}/timeline"
checks "${FX}/checks.queued" "$(run test queued)" "$(run lint queued)"
wait_pr SWARM_MERGE_POLL="${BPOLL}" SWARM_WAIT_PR_POLL_MAX="${BCAP}"
is "queued then green: exits 0" 0 "${rc}"
# A read's calls are the last phase's, which is one read; while queued the head read is one more.
per="$(calls last)"
check "queued then green: gh calls while queued are within the back-off schedule's (${per} a read, plus the head read)" \
  test "$(calls queued)" -le $((1 + per * $(schedule "${BPOLL}" "${BCAP}" "${QUEUED}")))
is "queued then green: pauses double from the poll to the cap" "2 4 8 8" "$(paste -sd' ' "${ROOT}/sleeps.log")"
# A check that leaves the queue brings the pause back to a poll, so a red one ends the wait within one
# poll of turning red: test runs from 10 and is red from 17.
fresh; : > "${FX}/nosleep"; printf '10 queued\n17 running\n' > "${FX}/timeline"
checks "${FX}/checks.queued" "$(run test queued)" "$(run lint queued)"
checks "${FX}/checks.running" "$(run test in_progress)" "$(run lint queued)"
checks "${FX}/checks" "$(run test completed failure)" "$(run lint queued)"
wait_pr SWARM_MERGE_POLL="${BPOLL}" SWARM_WAIT_PR_POLL_MAX="${BCAP}"
is "queued, running, then red: exits 1" 1 "${rc}"
check "queued, running, then red: names the red check" said "red: test (failure)"
red_at="$(awk '$1 == "last" { print $2; exit }' "${FX}/phase.log")"
check "queued, running, then red: reads it red within one poll (at ${red_at:-no read})" test "${red_at:-99}" -le $((17 + BPOLL))
# A back-off pause that would end less than two seconds before the deadline is cut to end two seconds
# before it, so the stretch before the deadline still gets a read: the wait's last check read comes within
# those two seconds, and a second for the whole-second clocks, of its end. At 15s, a read about 8s in
# would otherwise pause the 7s left.
fresh; : > "${FX}/stamp"; checks "${FX}/checks" "$(run test queued)"
wait_pr SWARM_MERGE_POLL=1 SWARM_WAIT_PR_POLL_MAX="${PAUSE}" --timeout 15
ended="$(date +%s)"
is "queued to the deadline: exits 2" 2 "${rc}"
check "queued to the deadline: times out" said "timed out after"
check "queued to the deadline: returns at the deadline" test "${took}" -ge 14 -a "${took}" -lt $((15 + SLACK))
check "queued to the deadline: reads within the room a cut leaves (last read $((ended - $(tail -1 "${FX}/stamps")))s before the end)" \
  test $((ended - $(tail -1 "${FX}/stamps"))) -le $((EDGE + 1))
# A pause can end late enough that the whole-second clock reads a second more than it lasted. Every pause
# longer than the deadline's own last one (EDGE, the room a cut leaves) still has a read after it.
# One second of room would be gone by then, and the wait would time out with no read.
fresh; : > "${FX}/late"; : > "${FX}/order"; checks "${FX}/checks" "$(run test queued)"
wait_pr SWARM_MERGE_POLL=1 SWARM_WAIT_PR_POLL_MAX="${PAUSE}" --timeout 15
is "late pauses to the deadline: exits 2" 2 "${rc}"
check "late pauses to the deadline: times out" said "timed out after"
unread="$(awk -v edge="${EDGE}" '$1 == "pause" && $2 > edge { p = $2; next } $1 == "read" { p = "" } END { print p }' "${FX}/order")"
check "late pauses to the deadline: reads after each pause over ${EDGE}s (${unread:-none} had no read after it; $(paste -sd' ' "${FX}/order"))" \
  test -z "${unread}"

# --- Red: exit 1, naming the check.
fresh; checks "${FX}/checks" "$(run test completed failure)" "$(run lint completed success)"; wait_pr
is "red: exits 1" 1 "${rc}"
check "red: names the red check" said "red: test (failure)"

# --- A gh error that is not transient ends it at once, within one poll, never read as pending.
fresh; echo "gh: Bad credentials (HTTP 401)" > "${FX}/checks.1.err"; wait_pr SWARM_MERGE_POLL="${PAUSE}" SWARM_WAIT_PR_RETRY="${PAUSE}"
is "a failing gh: exits 2" 2 "${rc}"
is "a failing gh: one read" 1 "$(reads)"
check "a failing gh: returns within one poll" test "${took}" -lt "${LATE}"
check "a failing gh: says why" said "Bad credentials"

# --- A rate limit is retried: twice (or three times) then green exits 0; a fourth in a row ends it.
fresh; echo "${RATE}" > "${FX}/checks.1.err"; cp "${FX}/checks.1.err" "${FX}/checks.2.err"; wait_pr
is "rate limit twice then green: exits 0" 0 "${rc}"
is "rate limit twice then green: three reads" 3 "$(reads)"
fresh; for n in 1 2 3; do echo "${RATE}" > "${FX}/checks.${n}.err"; done; wait_pr
is "rate limit three times then green: exits 0" 0 "${rc}"
fresh; for n in 1 2 3 4; do echo "${RATE}" > "${FX}/checks.${n}.err"; done; wait_pr
is "rate limit four times: exits 2" 2 "${rc}"
is "rate limit four times: four reads" 4 "$(reads)"
check "rate limit four times: says why" grep -q "^swarm: wait-pr: .*rate limit" "${ROOT}/out"

# --- With a budget spent, a rate limit waits once until it resets, printing when, then reads again;
# a second waits no more, as a transient error.
LIMIT="GraphQL: API rate limit already exceeded for user ID 1."
fresh; echo "${LIMIT}" > "${FX}/head.1.err"; echo "$(($(date +%s) + 2)) 2030-01-01T00:00:02Z" > "${FX}/reset"
wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}"
is "rate limit with a spent budget: exits 0" 0 "${rc}"
check "rate limit with a spent budget: prints the reset time" said "rate limited: GitHub's API budget resets at 2030-01-01T00:00:02Z; waiting until then"
check "rate limit with a spent budget: waits until the reset" test "${took}" -ge 2 -a "${took}" -lt "${LATE}"
is "rate limit with a spent budget: reads the head again" 2 "$(grep -c "^pr view" "${ROOT}/gh.log")"
fresh; for n in 1 2; do echo "${LIMIT}" > "${FX}/checks.${n}.err"; done; echo "$(date +%s) 2030-01-01T00:00:00Z" > "${FX}/reset"
wait_pr
is "two rate limits with a spent budget: exits 0" 0 "${rc}"
is "two rate limits with a spent budget: one wait" 1 "$(grep -c "^rate limited" "${ROOT}/out")"
check "two rate limits with a spent budget: the second is retried" said "retrying after"
is "two rate limits with a spent budget: three reads" 3 "$(reads)"
is "two rate limits with a spent budget: the budget is read once" 1 "$(grep -c "^api rate_limit" "${ROOT}/gh.log")"
# The budget read is the failing call's own: a REST limit with GraphQL's spent, or a GraphQL limit with
# REST's spent, is retried, with no reset wait.
fresh; echo "${RATE}" > "${FX}/checks.1.err"; echo "$(($(date +%s) + HANG)) 2030-01-01T00:00:30Z" > "${FX}/reset.graphql"
wait_pr SWARM_WAIT_PR_RETRY=1
is "a REST rate limit with GraphQL's budget spent: exits 0" 0 "${rc}"
check "a REST rate limit with GraphQL's budget spent: no reset wait" test "${took}" -lt "${LATE}" -a "$(grep -c "^rate limited" "${ROOT}/out")" -eq 0
fresh; echo "${LIMIT}" > "${FX}/head.1.err"; echo "$(($(date +%s) + HANG)) 2030-01-01T00:00:30Z" > "${FX}/reset.core"
wait_pr SWARM_WAIT_PR_RETRY=1
is "a GraphQL rate limit with REST's budget spent: exits 0" 0 "${rc}"
check "a GraphQL rate limit with REST's budget spent: no reset wait" test "${took}" -lt "${LATE}" -a "$(grep -c "^rate limited" "${ROOT}/out")" -eq 0
# The reset wait starts the transient-error count over: two errors, the wait, then two more go on.
fresh; for n in 1 2 4 5; do echo "gh: read: connection reset by peer" > "${FX}/checks.${n}.err"; done
echo "${LIMIT}" > "${FX}/checks.3.err"; echo "$(($(date +%s) + 1)) 2030-01-01T00:00:01Z" > "${FX}/reset"; wait_pr
is "transient errors either side of a reset wait: exits 0" 0 "${rc}"
is "transient errors either side of a reset wait: six reads" 6 "$(reads)"
# The grace for a head with no check runs pauses with the reset wait: a wait longer than the grace,
# then a read still with none, goes on.
fresh; checks "${FX}/checks.1"; echo "${LIMIT}" > "${FX}/checks.2.err"; checks "${FX}/checks.3"
echo "${PAST} 2030-01-01T00:00:10Z" > "${FX}/reset.in"; wait_pr SWARM_WAIT_PR_GRACE="${ROOM}"
is "a reset wait longer than the no-check grace: exits 0" 0 "${rc}"
is "a reset wait longer than the no-check grace: four reads" 4 "$(reads)"
# The wait moves the default deadline: a reset past it is still waited for.
fresh; echo "${LIMIT}" > "${FX}/checks.1.err"; echo "${PAST} 2030-01-01T00:00:10Z" > "${FX}/reset.in"
wait_pr SWARM_MERGE_CI_SECONDS="${ROOM}"
is "rate limit resetting past the default deadline: exits 0" 0 "${rc}"
# An explicit --timeout bounds it: a reset past that ends the wait at once, naming the reset time.
fresh; echo "${LIMIT}" > "${FX}/checks.1.err"; echo "$(($(date +%s) + 2 * HANG)) 2030-01-01T00:01:00Z" > "${FX}/reset"
wait_pr --timeout "${HANG}"
is "rate limit resetting past --timeout: exits 2" 2 "${rc}"
check "rate limit resetting past --timeout: names the reset time" said "resets at 2030-01-01T00:01:00Z, past --timeout ${HANG}s"
check "rate limit resetting past --timeout: ends at once" test "${took}" -lt "${LATE}"
# With the budget left, the same words are GitHub's secondary limit: no wait for the reset, but the
# retry pause and up to half again, ending within SLACK of it. The one pause wait-pr sleeps, read from
# the sleep stub's log, is the retry pause or up to half again, so twice the retry pause shows.
RETRY=2
# backs_off — the last wait_pr took the retry pause and ended within SLACK of it, and slept one pause,
# of RETRY to RETRY * 3 / 2 seconds.
backs_off() {
  local s; s="$(cat "${ROOT}/sleeps.log")"
  [[ "${took}" -ge "${RETRY}" && "${took}" -lt $((RETRY * 3 / 2 + SLACK)) && "${s}" =~ ^[0-9]+$ ]] && ((s >= RETRY && s <= RETRY * 3 / 2))
}
fresh; echo "${LIMIT}" > "${FX}/checks.1.err"; wait_pr SWARM_WAIT_PR_RETRY="${RETRY}"
is "rate limit with the budget left: exits 0" 0 "${rc}"
check "rate limit with the budget left: backs off the retry pause, plus at most half again" backs_off
check "rate limit with the budget left: is retried, with no reset wait" said "retrying after"
# A secondary limit in its own words is retried the same way, with no read of the budget.
fresh; echo "gh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again. (HTTP 403)" > "${FX}/checks.1.err"
echo "$(($(date +%s) + 2 * HANG)) 2030-01-01T00:01:00Z" > "${FX}/reset"; wait_pr SWARM_WAIT_PR_RETRY="${RETRY}"
is "secondary rate limit: exits 0" 0 "${rc}"
is "secondary rate limit: does not read the budget" 0 "$(grep -c "^api rate_limit" "${ROOT}/gh.log")"
check "secondary rate limit: backs off the retry pause, plus at most half again" backs_off
# The read of the reset time is bounded by the deadline too: one that hangs ends the wait there.
fresh; echo "${LIMIT}" > "${FX}/head.1.err"; : > "${FX}/reset.hang"; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "a reset read hanging past --timeout: exits 2" 2 "${rc}"
at_deadline "a reset read hanging past --timeout"


if [[ ${fails} -eq 0 ]]; then echo "all wait-pr tests passed"; else echo "${fails} wait-pr test(s) failed"; exit 1; fi
