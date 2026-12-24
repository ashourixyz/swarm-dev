#!/usr/bin/env bash
# lead_starts_test.sh — swarm.sh _lead-starts <kind>, the bash arm the binary asks for the detached start
# the lead's poll leaves to bash (lead_bridge_starts, read by cmd/swarm/lead_starts.go). It runs its kind
# on a fixture project from outside: sleep-exit for a new sleep stop (it starts the resume's tell) and
# for one already resumed (it names the tell, starting nothing). The arm logs no command line of its own,
# and refuses review-restart, which the binary runs in-process now (internal/leadstart's Restart).
# gh and herdr are stubs on PATH that fail every call, so the tell stops at once.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# The starts are detached (setsid), so the group stop misses them: each is killed by its pid too.
started=()
trap 'for p in ${started[@]+"${started[@]}"}; do kill "${p}" 2>/dev/null || true; done; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}

mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\necho "stub: no gh" >&2\nexit 1\n' > "${ROOT}/bin/gh"
printf '#!/bin/sh\necho "stub: no herdr" >&2\nexit 1\n' > "${ROOT}/bin/herdr"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"
export PATH="${ROOT}/bin:${PATH}"

P="${ROOT}/p"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/lead"
git -C "${P}" init -q; git -C "${P}" remote add origin https://github.com/o/r.git
: > "${P}/.claude/swarm/config"; touch "${P}/docs/stories/README.md"
EV="${P}/.swarm/events.tsv"; : > "${EV}"
# starts <kind> [arg...] — the arm's record in the project, outside any herdr.
starts() { ( cd "${P}" || exit 1 && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_WORKSPACE_ID bash "${SWARM}" _lead-starts "$@" ); }
# ended <pid> — wait up to 30 s for a start to end; false if it still runs.
ended() {
  local i
  for ((i = 0; i < 300; i++)); do ps -p "$1" > /dev/null 2>&1 || return 0; sleep 0.1; done
  return 1
}
# lines <command> <target> — how many events.tsv lines name that command and target.
lines() { awk -F'\t' -v c="$1" -v t="$2" '$2 == c && $3 == t { n++ } END { print n + 0 }' "${EV}"; }

# --- sleep-exit for a new sleep stop: the resume's tell started, its text the sleep's.
SL="lqs$$"; R="${P}/.swarm/lead/resume"; READ="${ROOT}/read"
printf '%s\n' '⏺ Earlier output.' '❯ Read the brief and follow it.' '⏺ Running the tests.' \
  '⏺ API Error: Your computer went to sleep mid-response. The response above may be incomplete.' '' \
  '────────' '❯ Resend your message to try again' '────────' > "${READ}"
check "sleep-exit for a new sleep stop says it is new and resumed" \
  "$(printf 'sleep-exit\t1\tnone, wait --lead resumed it (swarm.sh tell %s resume <file>)' "${SL}")" \
  "$(starts sleep-exit "${SL}" 1700 "${READ}" w:p8 1 - sleep)"
read -r pid stop _ 2>/dev/null < "${R}/${SL}.pid" || { pid=""; stop=""; }
[[ -z "${pid}" ]] || started+=("${pid}")
check "and started the resume's tell for that stop" "1|1700" "$([[ "${pid}" =~ ^[0-9]+$ ]] && echo 1)|${stop}"
check "with the text that says the machine slept" 1 "$(grep -cF "went to sleep mid-response" "${R}/${SL}.md" 2>/dev/null || true)"
ended "${pid:-0}" || true
check "and the tell logged its own tell:resume line" 1 "$(lines tell:resume "${SL}")"

# --- sleep-exit for the same stop, already resumed, whose tell did not send: it names the tell.
first="$(cat "${R}/${SL}.pid")"
echo "tell: ${SL} was not told: herdr could not list its agents; tell it again" > "${R}/${SL}.out"
check "sleep-exit for a stop already resumed names the tell, as the stop is not new" \
  "$(printf "sleep-exit\t0\tswarm.sh tell %s resume <file>, since wait --lead's resume did not go (%s)" "${SL}" "${R}/${SL}.out")" \
  "$(starts sleep-exit "${SL}" 1700 "${READ}" w:p8 0 sleep sleep)"
check "and starts no second tell" "${first}|1" "$(cat "${R}/${SL}.pid")|$(lines tell:resume "${SL}")"

check "the arm logs no command line of its own" 0 "$(awk -F'\t' '$2 == "_lead-starts" { n++ } END { print n + 0 }' "${EV}")"
rc=0; starts sleep-exit "${SL}" 1700 >/dev/null 2>&1 || rc=$?
check "sleep-exit with too few arguments exits 1" 1 "${rc}"
rc=0; starts review-restart lqs-one https://github.com/o/r/pull/8 2 >/dev/null 2>&1 || rc=$?
check "review-restart, which the binary runs in-process, is no kind of the arm's: exits 1, starting nothing" \
  "1|0|" "${rc}|$(lines review-agent:restart lqs-one)|$(cat "${P}/.swarm/lead/review-lqs-one.restart.pid" 2>/dev/null || true)"
rc=0; starts nosuch >/dev/null 2>&1 || rc=$?
check "an unknown kind exits 1" 1 "${rc}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
