#!/usr/bin/env bash
# wait_pr_test.sh — swarm.sh wait-pr: it polls ci_gate head on a PR's head until nothing is pending,
# exits 0 green (printing the head SHA and each check), 1 red, and 2 on a gh error, retrying only a
# transient one, at most 3 in a row, on a head whose checks never appear within the grace, and past
# its deadline with a check still pending, and at once on a PR that conflicts with its base. gh is
# a stub on PATH: it logs every call to gh.log, answers pr view with ${H} and the nth check-runs
# read from ${FX}/checks.<n> (else ${FX}/checks); the nth read of either fails with ${FX}/head.<n>.err
# or ${FX}/checks.<n>.err as its stderr. With ${FX}/notice, pr view also prints a notice on stderr;
# pr view's nth answer has the mergeable state in ${FX}/mergeable.<n>, else MERGEABLE, the PR's
# state in ${FX}/state, else OPEN, no changed file count, and its head branch in ${FX}/ref, else feature;
# with ${FX}/head.hang or ${FX}/checks.hang, that read hangs ${HANG}s before it answers, ignoring SIGALRM
# as gh (a Go program) does with ${FX}/ignore-alrm;
# commit statuses come from ${FX}/status, else none; api rate_limit answers ${FX}/reset.<core|graphql>, for
# the budget asked about, else ${FX}/reset ("<epoch> <time>" of a spent budget's reset), else with
# ${FX}/reset.in ("<seconds> <time>") a reset that many seconds after this read, else nothing,
# ${HANG}s late with ${FX}/reset.hang.
# With ${FX}/timeline (lines of "<until> <phase>"), wait-pr's clock is the sum of the pauses in sleeps.log:
# while it is under a line's <until>, the first such line's phase answers the check-runs read with
# ${FX}/checks.<phase>, and past every line ${FX}/checks does; each gh call logs "<phase> <clock>" to
# ${FX}/phase.log (phase last past every line). With ${FX}/nosleep the sleep stub logs a pause and returns.
# With ${FX}/late it returns late enough that wait-pr's whole-second clock reads one second more than the
# pause (see the stub). With ${FX}/stamp each check read logs the epoch second it came at to ${FX}/stamps.
# With ${FX}/order each check read logs "read" and each pause "pause <seconds>" to ${FX}/order, in turn.
# It answers no GraphQL, at once and before any of that, so wait-pr takes the REST reads this test is
# about, says so once on stderr, and the counts here are those reads'.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; URL=https://github.com/o/r/pull/7
H=1111111111111111111111111111111111111111
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${ROOT}/bin"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q

# Wall-clock budgets, in seconds. ROOM is the deadline a case gives its reads: each read gets the time
# left, at least 1s (within). On a Mac at load average 21 on 14 CPUs (2026-10-26), the slowest wait-pr
# call that made a head read and a check read took 2.6s, start-up included, which ROOM does not count.
# A wait that ends at its deadline ends within SLACK of it (LATE); a hung read (HANG) and a pause past
# the deadline (PAUSE) run well past LATE, so a wait that missed its deadline shows. PAST is a reset
# wait or retry pause that must outlast ROOM (a grace or deadline); each starts after the read it
# follows, so swarm.sh's start-up does not eat into it. Only the cases that run to a deadline or wait
# out a pause pay for these.
ROOM=7; SLACK=8; LATE=$((ROOM + SLACK)); HANG=$((LATE + 12)); PAUSE=${HANG}; PAST=$((ROOM + 3))
# The seconds a back-off pause leaves before the deadline for one more read: WAIT_PR_EDGE in bin/lib/merge.sh.
EDGE=2
printf '#!/usr/bin/env bash\nFX="%s"; LOG="%s"; H="%s"; HANG="%s"; SLEEPS="%s"\n' "${FX}" "${ROOT}/gh.log" "${H}" "${HANG}" "${ROOT}/sleeps.log" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in "api graphql") echo "stub: no GraphQL" >&2; exit 1 ;; esac
echo "$*" >> "${LOG}"
phase=""
if [ -e "${FX}/timeline" ]; then
  clock=$(awk '{ s += $1 } END { print s + 0 }' "${SLEEPS}"); phase=last
  while read -r until name; do if [ "${clock}" -lt "${until}" ]; then phase="${name}"; break; fi; done < "${FX}/timeline"
  echo "${phase} ${clock}" >> "${FX}/phase.log"
fi
# fail <key> — count this read of <key>; on the nth, fail with ${FX}/<key>.<n>.err as stderr if there is one.
fail() {
  n=$(( $(cat "${FX}/$1.n" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${FX}/$1.n"
  if [ -e "${FX}/$1.${n}.err" ]; then cat "${FX}/$1.${n}.err" >&2; exit 1; fi
}
case "$*" in
  "pr view"*) fail head; [ ! -e "${FX}/ignore-alrm" ] || trap '' ALRM; [ ! -e "${FX}/head.hang" ] || sleep "${HANG}"
              [ ! -e "${FX}/notice" ] || cat "${FX}/notice" >&2
              echo "${H} $(cat "${FX}/mergeable.${n}" 2>/dev/null || echo MERGEABLE) main $(cat "${FX}/state" 2>/dev/null || echo OPEN) - $(cat "${FX}/ref" 2>/dev/null || echo feature)" ;;
  *check-runs*)
    fail checks; [ ! -e "${FX}/checks.hang" ] || sleep "${HANG}"
    [ ! -e "${FX}/stamp" ] || date +%s >> "${FX}/stamps"
    [ ! -e "${FX}/order" ] || echo read >> "${FX}/order"
    if [ -n "${phase}" ] && [ "${phase}" != last ]; then cat "${FX}/checks.${phase}"
    elif [ -e "${FX}/checks.${n}" ]; then cat "${FX}/checks.${n}"; else cat "${FX}/checks"; fi ;;
  "api rate_limit"*) [ ! -e "${FX}/reset.hang" ] || sleep "${HANG}"
    case "$*" in *resources.graphql*) b=graphql ;; *) b=core ;; esac
    cat "${FX}/reset.${b}" 2>/dev/null || cat "${FX}/reset" 2>/dev/null \
      || { [ ! -e "${FX}/reset.in" ] || { read -r s t < "${FX}/reset.in"; echo "$(($(date +%s) + s)) ${t}"; }; } ;;
  */status*) cat "${FX}/status" 2>/dev/null || echo '{"total_count":0,"statuses":[]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
# sleep: logs each pause it is given to sleeps.log, then sleeps it (unless ${FX}/nosleep), so a case can
# read wait-pr's pause without waiting out a long one to time it.
# With ${FX}/late, a pause of p seconds ends LATE_LAND into the whole second p + 1 after the one it started
# in, so SECONDS, read just before the pause, reads p + 1 after it, as a slow return late in a second does
# on a loaded runner. A start under LATE_EDGE into its second may have crossed into it since wait-pr read
# the clock, so that pause ends LATE_LAND into the second p after: never more than p + 1 either way. Each
# late pause ends LATE_LAND (past LATE_EDGE) into its second, so the next one, after a read shorter than
# the gap to the next second, starts past LATE_EDGE and gets the extra second.
printf '#!/bin/sh\nSLEEPS="%s"; FX="%s"; LATE_EDGE=0.3; LATE_LAND=0.4\n' "${ROOT}/sleeps.log" "${FX}" > "${ROOT}/bin/sleep"
cat >> "${ROOT}/bin/sleep" <<'STUB'
echo "$*" >> "${SLEEPS}"
[ ! -e "${FX}/order" ] || echo "pause $*" >> "${FX}/order"
[ ! -e "${FX}/nosleep" ] || exit 0
[ -e "${FX}/late" ] || exec /bin/sleep "$@"
exec perl -MTime::HiRes=time,sleep -e 'my ($p, $edge, $land) = @ARGV; my $s = time; my $f = $s - int($s);
  my $d = int($s) + $p + ($f >= $edge ? 1 : 0) + $land - time; sleep($d) if $d > 0;' "$1" "${LATE_EDGE}" "${LATE_LAND}"
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/sleep"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
said() { grep -qF -- "$1" "${ROOT}/out"; }
reads() { grep -c check-runs "${ROOT}/gh.log" || true; }
# at_deadline <name> — the last wait_pr ended at its ROOM deadline: not before it (the two whole-second
# clocks can read it up to 1s short), and within SLACK after it.
at_deadline() { check "$1: returns at the deadline" test "${took}" -ge $((ROOM - 1)) -a "${took}" -lt "${LATE}"; }

# run <name> <status> [conclusion] — one check run.
run() { local c=null; [[ -z "${3:-}" ]] || c="\"$3\""; printf '{"name":"%s","status":"%s","conclusion":%s}' "$1" "$2" "${c}"; }
# checks <file> <run>... — a page of check runs.
checks() { local f="$1" IFS=,; shift; printf '{"total_count":%s,"check_runs":[%s]}\n' "$#" "$*" > "${f}"; }
RATE="gh: API rate limit exceeded for user ID 1. (HTTP 403)"
fresh() { rm -rf "${FX}"; mkdir -p "${FX}"; : > "${ROOT}/gh.log"; : > "${ROOT}/sleeps.log"; checks "${FX}/checks" "$(run test completed success)" "$(run lint completed success)"; }
# wait_pr [VAR=value]... [arg]... — swarm.sh wait-pr [arg]... ${URL} with no pause unless VARs say
# otherwise; sets rc and took (seconds), output in ${ROOT}/out.
wait_pr() {
  local t0=${SECONDS} envs=(); rc=0
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_WAIT_PR_RETRY=0 \
    ${envs[@]+"${envs[@]}"} bash "${SWARM}" wait-pr "$@" "${URL}" > "${ROOT}/out" 2>&1) || rc=$?
  took=$((SECONDS - t0))
}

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

# --- The head read is retried the same way: a rate limit twice then a head goes on; any other error ends it.
fresh; echo "${RATE}" > "${FX}/head.1.err"; cp "${FX}/head.1.err" "${FX}/head.2.err"; wait_pr
is "head read rate-limited twice: exits 0" 0 "${rc}"
check "head read rate-limited twice: prints the head SHA" said "head ${H}"
fresh; echo "GraphQL: Could not resolve to a PullRequest with the number of 7." > "${FX}/head.1.err"; wait_pr
is "head read fails: exits 2" 2 "${rc}"
check "head read fails: says why" said "Could not resolve"
is "head read fails: no check read" 0 "$(reads)"

# --- A PR that conflicts with its base runs no checks: exit 2 on the first read, naming the base.
# UNKNOWN (GitHub still computing) is read again each poll, the checks beside it, until MERGEABLE.
fresh; echo CONFLICTING > "${FX}/mergeable.1"; wait_pr SWARM_WAIT_PR_GRACE=300
is "conflicting: exits 2" 2 "${rc}"
is "conflicting: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"
is "conflicting: no check read" 0 "$(reads)"
check "conflicting: prints the conflict line" said "conflicts with main: merge origin/main in, then push"
# The checks are read beside each UNKNOWN read, so a red one ends the wait at once.
fresh; echo UNKNOWN > "${FX}/mergeable.1"; checks "${FX}/checks.1" "$(run test queued)"; wait_pr
is "unknown then mergeable: exits 0" 0 "${rc}"
is "unknown then mergeable: two head reads" 2 "$(grep -c "^pr view" "${ROOT}/gh.log")"
is "unknown then mergeable: two check reads" 2 "$(reads)"
check "unknown then mergeable: prints the head SHA" said "head ${H}"
check "unknown then mergeable: says it waits on the mergeable state" said "pending: test (queued); mergeable state UNKNOWN"
fresh; for n in 1 2 3; do echo UNKNOWN > "${FX}/mergeable.${n}"; done; checks "${FX}/checks" "$(run test completed failure)"; wait_pr
is "unknown with a red check: exits 1" 1 "${rc}"
is "unknown with a red check: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"
check "unknown with a red check: names it" said "red: test (failure)"
# A merged or closed PR stays UNKNOWN: its checks are read at once, not polled to the deadline.
fresh; echo UNKNOWN > "${FX}/mergeable.1"; echo UNKNOWN > "${FX}/mergeable.2"; echo MERGED > "${FX}/state"; wait_pr --timeout "${ROOM}"
is "unknown on a merged PR: exits 0" 0 "${rc}"
is "unknown on a merged PR: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"

# --- No checks yet: past the grace exits 2; filled in within it, it goes on waiting.
# Red from the 6th read, so a grace that never ends shows as exit 1, not a hang.
fresh; checks "${FX}/checks"; checks "${FX}/checks.6" "$(run test completed failure)"; wait_pr SWARM_WAIT_PR_GRACE=0
is "no checks past the grace: exits 2" 2 "${rc}"
is "no checks past the grace: one read" 1 "$(reads)"
check "no checks past the grace: says so" said "no check runs on ${H:0:7}"
fresh; checks "${FX}/checks.1"; checks "${FX}/checks.2" "$(run test queued)"; wait_pr SWARM_WAIT_PR_GRACE=60
is "checks that appear within the grace: exits 0" 0 "${rc}"
is "checks that appear within the grace: three reads" 3 "$(reads)"

# --- No check runs beside a pending commit status is still no checks: the grace applies.
fresh; checks "${FX}/checks"; checks "${FX}/checks.6" "$(run test completed failure)"
echo '{"total_count":1,"statuses":[{"context":"external-ci","state":"pending"}]}' > "${FX}/status"
wait_pr SWARM_WAIT_PR_GRACE=0
is "no check runs beside a pending status past the grace: exits 2" 2 "${rc}"
check "no check runs beside a pending status past the grace: says so" said "no check runs on ${H:0:7}"

# --- The grace starts at the first read that finds no check runs: a head read retried for PAST
# seconds first leaves a ROOM grace whole.
fresh; echo "${RATE}" > "${FX}/head.1.err"; checks "${FX}/checks.1"; wait_pr SWARM_WAIT_PR_RETRY="${PAST}" SWARM_WAIT_PR_GRACE="${ROOM}"
is "grace after a retried head read: exits 0" 0 "${rc}"
is "grace after a retried head read: two check reads" 2 "$(reads)"

# --- A check that stays pending ends at the deadline, naming it (red from the 6th read, so no
# deadline shows as exit 1, not a hang); --timeout sets it, else SWARM_MERGE_CI_SECONDS.
fresh; checks "${FX}/checks" "$(run test queued)"; checks "${FX}/checks.6" "$(run test completed failure)"; wait_pr SWARM_MERGE_POLL="${PAUSE}" --timeout "${ROOM}"
is "stays pending past --timeout: exits 2" 2 "${rc}"
check "stays pending past --timeout: names what is pending" said "still pending: test (queued)"
is "stays pending past --timeout: one read" 1 "$(reads)"
at_deadline "stays pending past --timeout"
fresh; checks "${FX}/checks" "$(run test queued)"; checks "${FX}/checks.6" "$(run test completed failure)"
wait_pr SWARM_MERGE_POLL="${PAUSE}" SWARM_MERGE_CI_SECONDS="${ROOM}"
is "stays pending past the default deadline: exits 2" 2 "${rc}"
check "stays pending past the default deadline: names what is pending" said "still pending: test (queued)"
is "stays pending past the default deadline: one read" 1 "$(reads)"
at_deadline "stays pending past the default deadline"
# A zero deadline ends it at once, timed out, with no read: no read starts at the deadline, so a
# check that would be green or red (a fast gh) cannot end it 0 or 1.
for v in --timeout SWARM_MERGE_CI_SECONDS; do
  for c in "pending:$(run test queued)" "green:$(run test completed success)" "red:$(run test completed failure)"; do
    fresh; checks "${FX}/checks" "${c#*:}"
    if [[ "${v}" == --timeout ]]; then wait_pr --timeout 0; else wait_pr SWARM_MERGE_CI_SECONDS=0; fi
    is "${c%%:*} at a zero ${v}: exits 2" 2 "${rc}"
    check "${c%%:*} at a zero ${v}: says timed out" said "swarm: wait-pr: timed out after "
    is "${c%%:*} at a zero ${v}: no read" 0 "$(grep -c . "${ROOT}/gh.log" || true)"
  done
done
# Past the deadline, a read's time left is below 0: within gives it the 1s floor, as perl would
# otherwise take -1 for a switch and exit 25, which wait-pr reported as "ci_gate failed (exit 25)".
# shellcheck source=/dev/null
# shellcheck disable=SC2034 # merge.sh reads PROJECT_DIR as it loads (RED_HEADS), under set -u
within_rc() { (PROJECT_DIR="${P}"; . "$(dirname "${SWARM}")/lib/merge.sh"; within "$@") > /dev/null 2>&1 && echo 0 || echo $?; }
is "within -1 runs the command: exits 0" 0 "$(within_rc -1 true)"
is "within -1 a command that hangs: the 1s floor kills it" 142 "$(within_rc -1 sleep "${HANG}")"
fresh; wait_pr --timeout soon
is "a --timeout that is not seconds: exits 2" 2 "${rc}"
check "a --timeout that is not seconds: prints usage" said "usage: swarm.sh wait-pr"

# --- Seconds are base 10: a leading 0 is not octal (09 would fail in (( )), 010 would be 8).
fresh; checks "${FX}/checks.1" "$(run test queued)"; wait_pr --timeout 09
is "--timeout 09 with a pending read: exits 0" 0 "${rc}"
fresh; checks "${FX}/checks.1"; wait_pr SWARM_WAIT_PR_GRACE=09
is "SWARM_WAIT_PR_GRACE=09: exits 0" 0 "${rc}"
fresh; wait_pr SWARM_WAIT_PR_GRACE=soon
is "SWARM_WAIT_PR_GRACE that is not seconds: exits 2" 2 "${rc}"
check "SWARM_WAIT_PR_GRACE that is not seconds: says so" said "SWARM_WAIT_PR_GRACE is 'soon'"

# --- The deadline holds on the retry paths too: a retry pause past it ends the wait, with no read
# after it. Three rate limits, then green: with no deadline there, the retries would reach green.
fresh; for n in 1 2 3; do echo "${RATE}" > "${FX}/checks.${n}.err"; done; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "check reads retried past --timeout: exits 2" 2 "${rc}"
at_deadline "check reads retried past --timeout"
is "check reads retried past --timeout: one read" 1 "$(reads)"
check "check reads retried past --timeout: says so" grep -qE "timed out after [0-9]+s, last error: .*rate limit" "${ROOT}/out"
fresh; for n in 1 2 3; do echo "${RATE}" > "${FX}/head.${n}.err"; done; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "head reads retried past --timeout: exits 2" 2 "${rc}"
at_deadline "head reads retried past --timeout"
is "head reads retried past --timeout: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"

# --- A pause is cut at the deadline, and the wait ends there: no read after it, even one that would
# be green.
fresh; checks "${FX}/checks.1" "$(run test queued)"; wait_pr SWARM_MERGE_POLL="${PAUSE}" --timeout "${ROOM}"
is "a poll past a small --timeout, then green: exits 2" 2 "${rc}"
is "a poll past a small --timeout, then green: one read" 1 "$(reads)"
at_deadline "a poll past a small --timeout, then green"
n="$(sed -nE 's/.*timed out after ([0-9]+)s, still pending: test \(queued\)$/\1/p' "${ROOT}/out")"
check "a poll past a small --timeout, then green: says timed out at the deadline" test "${n:-0}" -ge $((ROOM - 1)) -a "${n:-0}" -lt "${LATE}"
fresh; echo "${RATE}" > "${FX}/checks.1.err"; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "a retry past a small --timeout, then green: exits 2" 2 "${rc}"
at_deadline "a retry past a small --timeout, then green"
is "a retry past a small --timeout, then green: one read" 1 "$(reads)"

# --- Pauses and the deadline must be whole seconds, refused up front (exit 2): sleep failing on 20s
# would exit 1, which reads as red. A bad SWARM_MERGE_CI_SECONDS exited 2 as a usage error before,
# so only its message is new.
for v in SWARM_MERGE_POLL=20s SWARM_WAIT_PR_RETRY=1m SWARM_MERGE_CI_SECONDS=soon; do
  fresh; checks "${FX}/checks.1" "$(run test queued)"; echo "${RATE}" > "${FX}/head.1.err"; wait_pr "${v}"
  [[ "${v}" == SWARM_MERGE_CI_SECONDS=* ]] || is "${v}: exits 2" 2 "${rc}"
  check "${v}: names the variable" said "${v%%=*} is '${v#*=}', not whole seconds"
done

# --- Other network blips are transient too.
for e in "dial tcp: lookup api.github.com: no such host" "dial tcp 1.2.3.4:443: connect: network is unreachable" \
         "stream error: stream ID 3; INTERNAL_ERROR" "gh: HTTP 408"; do
  fresh; echo "${e}" > "${FX}/checks.1.err"; wait_pr
  is "${e##*: } then green: exits 0" 0 "${rc}"
done

# --- Only gh's own words count as transient, not a repo path or URL in the error.
fresh; echo "gh: Bad credentials (HTTP 401)" > "${FX}/checks.1.err"
URL=https://github.com/o/geofabrik/pull/7 wait_pr SWARM_WAIT_PR_RETRY=30
is "Bad credentials on repo geofabrik: exits 2" 2 "${rc}"
is "Bad credentials on repo geofabrik: one read" 1 "$(reads)"
fresh; printf 'Get "https://api.github.com/repos/o/r/commits/%s/check-runs": read tcp 10.0.0.1:1->10.0.0.2:443: read: connection reset by peer\n' "${H}" > "${FX}/checks.1.err"
wait_pr
is "connection reset beside a URL: exits 0" 0 "${rc}"
is "connection reset beside a URL: two reads" 2 "$(reads)"

# --- A notice on stderr beside a good head read is not an error.
fresh; echo "A new release of gh is available: 2.80.0 → 2.81.0" > "${FX}/notice"; wait_pr
is "a gh notice beside the head: exits 0" 0 "${rc}"
check "a gh notice beside the head: prints the head SHA" said "head ${H}"

# --- A read that hangs ends at the deadline (the stub answers green HANG seconds on, too late).
for k in checks head; do
  fresh; : > "${FX}/${k}.hang"; wait_pr --timeout "${ROOM}"
  is "a ${k} read hanging past --timeout: exits 2" 2 "${rc}"
  at_deadline "a ${k} read hanging past --timeout"
  check "a ${k} read hanging past --timeout: says so" said "did not return"
done

fresh; : > "${FX}/head.hang"; : > "${FX}/ignore-alrm"; wait_pr --timeout "${ROOM}"
is "a head read ignoring SIGALRM, as gh does: exits 2" 2 "${rc}"
at_deadline "a head read ignoring SIGALRM, as gh does"

# --- Exit 1 is only red: a die inside wait-pr (here a bad config line) exits 2.
fresh; echo "bogus = 1" > "${P}/.claude/swarm/config"; wait_pr
is "a die inside wait-pr: exits 2" 2 "${rc}"
: > "${P}/.claude/swarm/config"

# --- Read-only: no events.tsv line, though many waits above were green, all on a PR on no story branch.
check "wait-pr logs nothing" test ! -s "${P}/.swarm/events.tsv"

# --- first-green: the first green wait on a story PR logs `first-green <slug>` with the head SHA, once per PR.
EV="${P}/.swarm/events.tsv"
# ev_rows <command> <key> — each events.tsv line for <command>: its target, outcome() and the field <key>,
# |-separated, read with bin/lib/events_outcome.py.
ev_rows() {
  python3 -I -c '
import sys; sys.path.insert(0, sys.argv[1]); from events_outcome import fields, outcome
for l in open(sys.argv[2], encoding="utf-8"):
    r = l.rstrip("\n").split("\t")
    if len(r) == 5 and r[1] == sys.argv[3]: print("|".join([r[2], outcome(r), fields(r).get(sys.argv[4], "")]))' \
    "${SWARM%/*}/lib" "${EV}" "$1" "$2" 2>/dev/null || true
}
greens() { ev_rows first-green sha; }
fresh; echo story/s1 > "${FX}/ref"; checks "${FX}/checks" "$(run test completed failure)"; wait_pr
is "a red wait on a story PR: exits 1" 1 "${rc}"
is "a red wait on a story PR: logs no first-green" "" "$(greens)"
fresh; echo story/s1 > "${FX}/ref"; wait_pr
is "a green wait on a story PR: exits 0" 0 "${rc}"
is "a green wait on a story PR: logs first-green: the slug, outcome ok, the head SHA in sha=" "s1|ok|${H}" "$(greens)"
cp "${ROOT}/out" "${ROOT}/green.out"
check "the stall rule's sign_time skips the first-green line" test "$(SWARM_LIB="${SWARM%/*}/lib" python3 -I -c '
import os, sys
sys.path.insert(0, os.environ["SWARM_LIB"]); from stall import sign_time
print(sign_time(sys.argv[1].split("\t")))' "$(tail -1 "${EV}")")" == None
check "the stall rule's sign_time skips a pane-closed line (close_pane's, tidy's)" test "$(SWARM_LIB="${SWARM%/*}/lib" python3 -I -c '
import os, sys
sys.path.insert(0, os.environ["SWARM_LIB"]); from stall import sign_time
print(sign_time(sys.argv[1].split("\t")))' $'2026-10-22T10:05:00Z\tpane-closed\ts1\tw:1\tok ~~ pane=w:9 slug=s1')" == None
fresh; echo story/s1 > "${FX}/ref"; wait_pr
is "a second green wait on that PR: exits 0" 0 "${rc}"
is "a second green wait on that PR: logs no second first-green" "s1|ok|${H}" "$(greens)"
# An events.tsv it cannot write (a directory in its place): another story PR's green wait prints and
# exits as the first did.
mv "${EV}" "${ROOT}/events.keep"; mkdir "${EV}"
fresh; echo story/s1 > "${FX}/ref"; URL=https://github.com/o/r/pull/8 wait_pr
is "a green wait with events.tsv unwritable: exits 0" 0 "${rc}"
is "a green wait with events.tsv unwritable: prints as before" "$(cat "${ROOT}/green.out")" "$(cat "${ROOT}/out")"
rmdir "${EV}"; mv "${ROOT}/events.keep" "${EV}"
fresh; echo story/s1 > "${FX}/ref"; URL=https://github.com/o/r/pull/8 wait_pr
is "the next green wait, events.tsv writable again, logs that PR's first-green" "s1|ok|${H}
s1|ok|${H}" "$(greens)"

if [[ ${fails} -eq 0 ]]; then echo "all wait-pr tests passed"; else echo "${fails} wait-pr test(s) failed"; exit 1; fi
