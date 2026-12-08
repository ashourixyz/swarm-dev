#!/usr/bin/env bash
# watch_test.sh — a conductor's watch (--epic or --backlog) returns once when a story PR of its own that
# a watch of its scope saw open has merged: `merged: <slug> <PR URL>`. gh is a stub on PATH answering
# from prlist.json, and each PR's state from state<n> (open when there is none); every check run is
# still running, so a watch with nothing to say polls on.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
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
printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "$*" >> "$F/calls"
q=""; for a in "$@"; do [ "$p" = -q ] && q="$a"; p="$a"; done
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
esac
case "$2 $3" in
  # on-list, when there, runs once after the list is read: a change made between two polls.
  "--paginate repos/o/svc/pulls?"*) out="$(jq -r "$q" "$F/prlist.json")" || exit 1
    [ ! -f "$F/on-list" ] || { sh "$F/on-list"; rm -f "$F/on-list"; }; printf '%s\n' "${out}"; exit 0 ;;
esac
case "$2" in
  # The graphql read fails, so the watch reads by REST.
  graphql) echo "stub gh: unexpected $*" >&2; exit 1 ;;
  # A PR's state (watch_merged's read asks for merged_at), else its mergeable state.
  repos/o/svc/pulls/*) n="${2##*/}"
    case "$q" in *merged_at*) if [ -f "$F/state$n" ]; then cat "$F/state$n"; else echo open; fi ;; *) echo MERGEABLE ;; esac ;;
  repos/o/svc/commits/*/check-runs*) echo '1 1' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/gh"

# Epic e has stories a, c and r, the epic other has b; all are built in svc. Every PR is already
# recorded opened, so no watch returns on an opened line. e's story w is ready with no PR, so the epic
# has agent work left and its watch never says epic-done.
p="${ROOT}/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${ROOT}/repos"
echo "repos_dir = ${ROOT}/repos" > "${p}/.claude/swarm/config"
git init -q "${ROOT}/repos/svc" && git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e.md"
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/other.md"
for s in a c r; do printf -- '---\nstatus: review\nkind: code\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/${s}.md"; done
printf -- '---\nstatus: review\nkind: code\nepic: other\nrepo: svc\n---\n' > "${p}/docs/stories/b.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/w.md"
seen="${p}/.swarm/state/watch-seen"
printf 'opened o/svc#%s\n' 1 2 3 4 > "${seen}"
now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# prs <file> <n>:<slug>... — write the open-PR list <file> with those PRs.
prs() {
  local f="$1" e rows=""
  shift
  for e in "$@"; do
    rows+="${rows:+, }{\"number\": ${e%%:*}, \"head\": {\"ref\": \"story/${e#*:}\", \"sha\": \"head${e%%:*}\"}, \"updated_at\": \"${now}\"}" # vacuous-test: ok, one row of the list
  done
  echo "[${rows}]" > "${f}"
}

# watch_for <watch args...> — what watch printed (stdout and stderr), a |, then how it ended: its exit
# code, "polling" once it has listed the PRs three times (two whole polls said nothing), or "timeout".
# The watch runs as a process group of its own, stopped before watch_for returns (stop_group), so no gh
# call of it writes to calls after; calls then holds only this run's gh calls.
WATCH_SECS=60
watch_for() {
  local pid i end=timeout out note=""
  : > "${ROOT}/calls"; rm -f "${ROOT}/watch.out"
  (cd "${p}" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT SWARM_SLEEP_SCALE=0.002 PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" watch "$@" > "${ROOT}/watch.out" 2>&1) &
  pid=$!; group_record "${pid}" "${ROOT}/groups" || note=" (no group ${pid})"
  for ((i = 0; i < WATCH_SECS * 5; i++)); do
    if ! kill -0 "${pid}" 2>/dev/null; then { wait "${pid}"; } 2>/dev/null && end=0 || end=$?; break; fi
    if [[ $(grep -c 'pulls?state=open' "${ROOT}/calls" || true) -ge 3 ]]; then end=polling; break; fi
    sleep 0.2
  done
  out="$(no_rest_note < "${ROOT}/watch.out")"
  stop_group "${pid}" "${ROOT}/groups" || note+=" (group ${pid} not stopped)"
  stop_named "${ROOT}" || note+=" (a process of ${ROOT} not stopped)"
  printf '%s|%s' "${out}" "${end}${note}"
}
# reads <n> — how many times the last watch read PR #<n>'s state.
reads() { grep -c "^api repos/o/svc/pulls/$1 .*merged_at" "${ROOT}/calls" || true; }

# a's PR (#1) merges between the watch's first and second polls: the second poll says so and returns.
prs "${ROOT}/prlist.json" 1:a 2:c 3:r 4:b
prs "${ROOT}/prlist-after.json" 2:c 3:r 4:b
printf 'cp "%s" "%s"\necho merged > "%s"\n' "${ROOT}/prlist-after.json" "${ROOT}/prlist.json" "${ROOT}/state1" > "${ROOT}/on-list"
check "watch --epic says a PR of its own merged between two polls, and exits 0" \
  "merged: a https://github.com/o/svc/pull/1|0" "$(watch_for --epic e)"
check "watch --epic records the merge in watch-seen" "merged o/svc#1" "$(grep '^merged ' "${seen}")"
# The next watch says nothing of it, and never reads it again.
check "the next watch --epic polls on, not saying the merge again" "|polling" "$(watch_for --epic e)"
check "the next watch --epic reads the merged PR no more" "0" "$(reads 1)"

# c's PR (#2) merges while no watch runs, and its merge deleted c's story file, so c is no longer in a
# new watch's heads: the watch of epic e that saw it open still says it, and another epic's never does.
prs "${ROOT}/prlist.json" 3:r 4:b
echo merged > "${ROOT}/state2"; rm -f "${p}/docs/stories/c.md"
check "watch --epic of another epic never says e's merge" "|polling" "$(watch_for --epic other)"
check "watch --epic says a merge made while no watch ran, its story file gone" \
  "merged: c https://github.com/o/svc/pull/2|0" "$(watch_for --epic e)"

# r's PR (#3) closes unmerged: no line, and it is read once, never again.
prs "${ROOT}/prlist.json" 4:b
echo closed > "${ROOT}/state3"
check "watch --epic says nothing of a PR closed unmerged" "|polling|1" "$(watch_for --epic e)|$(reads 3)"
check "the next watch --epic reads the closed PR no more" "|polling|0" "$(watch_for --epic e)|$(reads 3)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
