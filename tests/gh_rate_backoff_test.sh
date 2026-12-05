#!/usr/bin/env bash
# gh_rate_backoff_test.sh — the poll loops slow down as GitHub's REST budget runs low, instead of running it
# to zero. The gh shim writes the X-RateLimit-Remaining, -Limit and -Reset of a conditional read's reply
# (watch's and wait-pr's polls) to the project's .swarm/gh-rate, as `<remaining> <limit> <reset epoch>`.
# watch, wait-pr and wait --lead read that file before each pause: under 20% of the limit the pause is
# twice the loop's interval, under 10% four times, and under 2% it lasts until a few seconds past the
# reset, said once on stderr. A missing file, one that cannot be read or does not parse, and one whose
# reset has passed all mean the normal interval. Merge's own CI wait is never slowed.
# The clock is a stub: sleep logs each pause it is given to ${FX}/sleeps and returns at once, and its
# SLEEPS-th call (1 unless a case says) sends its caller a TERM, which ends the loop. Unscaled, watch's
# interval is 60 s; the runs here scale it by 0.01 (SWARM_SLEEP_SCALE), so watch pauses 0.600, 1.200 or
# 2.400. A wait for the reset is a time of day, so it is never scaled.
# gh is a stub: the open-PR list is empty, the PR's head is H with one check run in progress, and a read
# with -i prints a reply's headers first, as gh 2.101.0 does (checked 2026-12-05): a status line, then
# header lines ending in CR, the rate headers as ${FX}/rate gives them, then a CR line. With no
# ${FX}/rate the stub prints no headers, so the shim writes nothing and gh-rate stays as the case left it.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
unset SWARM_GH_VIA SWARM_GH_CALLER SWARM_GH_LOG SWARM_AGENT SWARM_GH_ETAG SWARM_GH_RATE WAIT_PR_FRESH

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; RATE="${P}/.swarm/gh-rate"
URL=https://github.com/o/svc/pull/3
H=1111111111111111111111111111111111111111
LIMIT=5000
SLACK=10   # the most seconds past the reset a wait for it may last: the loop's few, and room for the clock
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm" "${ROOT}/bin" "${FX}"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q && git -C "${P}" remote add origin https://github.com/o/svc

printf '#!/usr/bin/env bash\nFX="%s"; H="%s"\n' "${FX}" "${H}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
inc="" q="" prev="" path=""
for a in "$@"; do
  [[ "${prev}" != -q && "${prev}" != --jq ]] || q="${a}"
  case "${a}" in -i|--include) inc=1 ;; repos/*) path="${a}" ;; esac
  prev="${a}"
done
case "$1 $2" in
  "repo view") echo o/svc; exit 0 ;;
  "pr view") echo "${H} MERGEABLE main OPEN - story/s1"; exit 0 ;;
esac
case "${path}" in
  */pulls\?state=open*) body='[]' ;;
  */check-runs*) body='{"total_count":1,"check_runs":[{"name":"test","status":"in_progress","conclusion":null}]}' ;;
  */status*) body='{"total_count":0,"statuses":[]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
if [[ -n "${inc}" && -e "${FX}/rate" ]]; then
  read -r left limit reset < "${FX}/rate"
  printf 'HTTP/2.0 200 OK\nEtag: W/"%s"\r\n' "${RANDOM}"
  printf 'X-Ratelimit-Limit: %s\r\nX-Ratelimit-Remaining: %s\r\nX-Ratelimit-Reset: %s\r\nX-Ratelimit-Resource: core\r\nX-Ratelimit-Used: %s\r\n\r\n' \
    "${limit}" "${left}" "${reset}" "$((limit - left))"
fi
if [[ -n "${q}" ]]; then jq -r "${q}" <<< "${body}"; else echo "${body}"; fi
STUB
printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${ROOT}/bin/sleep"
cat >> "${ROOT}/bin/sleep" <<'STUB'
echo "$*" >> "${FX}/sleeps"
[ "$(wc -l < "${FX}/sleeps")" -lt "${SLEEPS:-1}" ] || kill -TERM "${PPID}"
exit 0
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/sleep"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
now() { date +%s; }
# utc <epoch> — that time as the loops say it, by BSD date's -r or GNU date's -d @.
utc() { date -u -r "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ; }
# fresh — no sleeps logged, no reply headers, no budget file and no kept ETags.
fresh() { rm -rf "${FX:?}"/* "${RATE}" "${P}/.swarm/gh-etag" "${P}/.swarm/poll-cache"; }
# budget <remaining> <reset epoch> — the budget file as the shim writes it, of LIMIT calls.
budget() { printf '%s %s %s\n' "$1" "${LIMIT}" "$2" > "${RATE}"; }
# run [VAR=value]... <command>... — swarm.sh <command> in the project, the stubs first on PATH, until the
# sleep stub ends it (a minute at most); its stderr in ${FX}/err.
run() {
  local envs=()
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_SLEEP_SCALE=0.01 \
    ${envs[@]+"${envs[@]}"} timeout 60 bash "${SWARM}" "$@" > "${FX}/out" 2> "${FX}/err") || true
}
sleeps() { paste -sd' ' "${FX}/sleeps" 2>/dev/null || true; }
# past_reset <reset> <t0> <t1> — every pause logged ends after <reset> and within SLACK of it, for a
# loop that read the clock between <t0> and <t1>.
past_reset() {
  local s n=0
  while read -r s; do
    n=$((n + 1))
    if ! [[ "${s}" =~ ^[0-9]+$ ]] || (( s <= $1 - $3 || s > $1 - $2 + SLACK )); then
      echo "  pause '${s}' does not end just past the reset"; return 1
    fi
  done < "${FX}/sleeps"
  (( n > 0 ))
}

# --- watch: twice its interval under 20% of the limit, four times under 10% ---
fresh; budget $((LIMIT * 15 / 100)) $(($(now) + 3600)); run watch
is "watch at 15% of the limit pauses twice its interval" "1.200" "$(sleeps)"
fresh; budget $((LIMIT * 5 / 100)) $(($(now) + 3600)); run watch
is "watch at 5% of the limit pauses four times its interval" "2.400" "$(sleeps)"

# --- watch at 1%: waits until just past the reset, saying so once over two polls ---
fresh; reset=$(($(now) + 120)); budget $((LIMIT / 100)) "${reset}"
t0="$(now)"; run SLEEPS=2 watch; t1="$(now)"
check "watch at 1% of the limit, the reset 120 s ahead, sleeps until just past the reset" past_reset "${reset}" "${t0}" "${t1}"
is "watch at 1% says it waits for the budget once, naming the reset" \
  "swarm: watch: waiting for GitHub's API budget until $(utc "${reset}"), when it resets ($((LIMIT / 100)) of ${LIMIT} REST calls left)" \
  "$(grep -F 'waiting for GitHub' "${FX}/err" || true)"

# --- watch's normal interval: no file, one that cannot be read or parsed, one from before its reset ---
fresh; run watch
is "watch with no budget file pauses its interval" "0.600" "$(sleeps)"
fresh; mkdir "${RATE}"; run watch
is "watch with a budget file it cannot read pauses its interval" "0.600" "$(sleeps)"
fresh; echo 'API rate limit exceeded' > "${RATE}"; run watch
is "watch with a budget file that does not parse pauses its interval" "0.600" "$(sleeps)"
fresh; budget $((LIMIT * 5 / 100)) $(($(now) - 60)); run watch
is "watch with a low budget whose reset has passed pauses its interval" "0.600" "$(sleeps)"
# Under 2% only a reading whose reset is still ahead says the wait: one from before its reset says nothing.
fresh; budget $((LIMIT / 100)) $(($(now) - 60)); run watch
is "watch with a nearly spent budget whose reset has passed pauses its interval" "0.600" "$(sleeps)"
is "a nearly spent reading whose reset has passed says no wait" "" "$(grep -F 'waiting for GitHub' "${FX}/err" || true)"

# --- the shim writes the budget from a reply's headers, on watch's poll, and that poll's pause reads it ---
fresh; reset=$(($(now) + 3600)); echo "$((LIMIT * 15 / 100)) ${LIMIT} ${reset}" > "${FX}/rate"; run watch
is "the shim writes a reply's remaining, limit and reset to .swarm/gh-rate" "$((LIMIT * 15 / 100)) ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
is "watch's pause after that reply reads it" "1.200" "$(sleeps)"

# --- wait-pr: a pending check's pause stretches, and waits out a nearly spent budget past its deadline ---
fresh; budget $((LIMIT * 15 / 100)) $(($(now) + 3600)); run SWARM_MERGE_POLL=7 SWARM_WAIT_PR_RETRY=1 wait-pr "${URL}"
is "wait-pr at 15% of the limit pauses twice its poll" "14" "$(sleeps)"
fresh; budget $((LIMIT * 15 / 100)) $(($(now) + 3600)); run WAIT_PR_FRESH=1 SWARM_MERGE_POLL=7 SWARM_WAIT_PR_RETRY=1 wait-pr "${URL}"
is "merge's own CI wait (WAIT_PR_FRESH) is not slowed" "7" "$(sleeps)"
fresh; reset=$(($(now) + 120)); budget $((LIMIT / 100)) "${reset}"
t0="$(now)"; run SWARM_MERGE_POLL=7 SWARM_WAIT_PR_RETRY=1 SWARM_MERGE_CI_SECONDS=60 wait-pr "${URL}"; t1="$(now)"
check "wait-pr at 1%, its deadline 60 s off, waits until just past the reset 120 s ahead" past_reset "${reset}" "${t0}" "${t1}"
fresh; reset=$(($(now) + 3600)); echo "$((LIMIT * 15 / 100)) ${LIMIT} ${reset}" > "${FX}/rate"
run SWARM_MERGE_POLL=7 SWARM_WAIT_PR_RETRY=1 wait-pr "${URL}"
is "wait-pr's CI reads write their reply's budget to .swarm/gh-rate" "$((LIMIT * 15 / 100)) ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
is "wait-pr's pause after that reply reads it" "14" "$(sleeps)"

# --- wait --lead: twice its poll under 20% ---
fresh; budget $((LIMIT * 15 / 100)) $(($(now) + 3600)); run SWARM_LEAD_POLL=7 wait --lead
is "wait --lead at 15% of the limit pauses twice its poll" "14" "$(sleeps)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
