# shellcheck shell=bash
# wait_pr_fixture.sh — sourced by wait_pr_test.sh and wait_pr_deadline_test.sh, so that neither runs long:
# a project, the gh and sleep stubs, and the helpers their cases use. A file that sources it first sets
# SWARM and ROOT, its own mktemp root, and exports CLAUDE_CONFIG_DIR under it (sleep_scale_test reads
# each test file for that).
# gh is a stub on PATH: it logs every call to gh.log, answers pr view with ${H} and the nth check-runs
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
# It answers no GraphQL, at once and before any of that, so wait-pr takes the REST reads these tests are
# about, says so once on stderr, and the counts here are those reads'.
# shellcheck disable=SC2034,SC2153 # the files that source it set ROOT and SWARM, and use these variables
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
