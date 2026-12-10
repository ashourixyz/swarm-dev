#!/usr/bin/env bash
# watch_poll_test.sh — swarm.sh watch naps its watch_poll setting between polls, 60 s by default.
# If watch goes back to a poll fixed in merge.sh, the 180 s case goes red; if the setting's default
# changes, or a config line stops reaching watch, the 60 s case goes red.
# gh answers an empty list of open PRs and sleep is a stub that logs its argument (the scaled nap, in
# seconds) and then sleeps a moment, so a poll that has nothing to say reaches its nap at once.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
REAL_SLEEP="$(command -v sleep)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_named "${ROOT}"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\n' > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
esac
case "$2" in
  graphql) echo "stub gh: unexpected $*" >&2; exit 1 ;;
  --paginate) echo; exit 0 ;;
esac
echo "stub gh: unexpected $*" >&2; exit 1
STUB
# shellcheck disable=SC2016 # $1 is for the stub's shell to expand, not this one
printf '#!/bin/sh\necho "$1" >> "%s/naps"\nexec "%s" 0.2\n' "${ROOT}" "${REAL_SLEEP}" > "${ROOT}/bin/sleep"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/sleep"

p="${ROOT}/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${ROOT}/repos"
git init -q "${ROOT}/repos/svc" && git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/w.md"

# nap_for <config line> — the first nap of a watch --epic e run with that config line: its seconds, as the
# sleep stub got them. The watch runs as a process group of its own, stopped before nap_for returns.
nap_for() {
  local pid i
  printf 'repos_dir = %s\n%s\n' "${ROOT}/repos" "$1" > "${p}/.claude/swarm/config"
  : > "${ROOT}/naps"
  (cd "${p}" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT -u SWARM_SLEEP_SCALE PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" watch --epic e > "${ROOT}/watch.out" 2>&1) &
  pid=$!; group_record "${pid}" "${ROOT}/groups" || true
  for ((i = 0; i < 300; i++)); do
    [[ ! -s "${ROOT}/naps" ]] || break
    kill -0 "${pid}" 2>/dev/null || break
    "${REAL_SLEEP}" 0.2
  done
  stop_group "${pid}" "${ROOT}/groups" || true
  stop_named "${ROOT}" || true
  head -n 1 "${ROOT}/naps"
}

check "watch naps 60 s between polls with no watch_poll line" "60.000" "$(nap_for '')"
check "watch_poll = 180 makes watch nap 180 s" "180.000" "$(nap_for 'watch_poll = 180')"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
