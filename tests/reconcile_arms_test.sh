#!/usr/bin/env bash
# reconcile_arms_test.sh — the dispatch arms the Go of reconcile and review bridges for bash
# rules it does not own: each is one call of its function, printing and exiting as it does, and none is
# logged: events.tsv gets only the function's own lines. _restack-children (a stacked child whose builder
# is open, and a story with no child), _pull-board-repo (a pull that goes, and one that fails with its
# why on stderr) and _close-idle-start (the waiter given the pid, and swarm.sh's own with none). Last,
# reconcile clears a red main whose base is green now in its own process, where an arm did it once. herdr, gh and claude are stubs on PATH: herdr lists
# the agents in ${ROOT}/agents (`<name> <pane> <status>`) and logs each prompt to ${ROOT}/prompts, and
# gh lists c1's open PR and has every head's checks green. The remote is a bare repo.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
P="${ROOT}/proj"
# stop_waiters — kill each close_when_idle waiter by its pid file: it runs in a session of its own, out
# of stop_test_group's reach.
stop_waiters() {
  local f pid
  for f in "${P}/.swarm/closing"/*.pid; do
    pid="$(cat "${f}" 2>/dev/null)" || continue
    [[ ! "${pid}" =~ ^[0-9]+$ ]] || kill "${pid}" 2>/dev/null || true
  done
}
trap 'stop_waiters; stop_test_group || true; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects" TZ=UTC
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
mkdir -p "${HOME}" "${CLAUDE_PROJECTS_DIR}" "${ROOT}/bin"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" | tee "${ROOT}/bin/gh" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $3, $2 }
                     END { print "]}}" }' "$H/agents" ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent read") echo 'Working on the story.' ;;
  "agent prompt") echo "$3" >> "$H/prompts"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
esac
STUB
G=2222222222222222222222222222222222222222; R=3333333333333333333333333333333333333333
U=https://github.com/o/r/pull
cat >> "${ROOT}/bin/gh" <<STUB
case "\$*" in
  "pr list"*"--head story/c1 "*) echo '[{"url":"${U}/11","headRefOid":"aaa1","body":"Merge after ${U}/1","isCrossRepository":false}]' ;;
  "pr list"*) echo '[]' ;;
  "repo view"*) echo o/r ;;
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2020-01-01T00:00:00Z","html_url":"u"}]}' ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  */protection) echo 'Branch not protected (HTTP 404)' >&2; exit 1 ;;
  */rules/branches/*) echo "stub: no rules" >&2; exit 1 ;;
  *"--jq .sha "*/commits/main) echo ${G} ;;
  */compare/${R}...${G}) echo '{"behind_by":0}' ;;
  */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
  *) echo "stub: unexpected gh \$*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/claude"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# The project, a clone of a bare origin: c1 depends on p and has its builder open in w:1, and z is
# nobody's parent. .swarm/ is ignored, and events.tsv holds one line, a red o/r main.
"${GIT[@]}" init -q --bare "${ROOT}/origin.git"
"${GIT[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
mkdir -p "${P}/docs/stories" "${P}/docs/epics" "${P}/.claude/swarm" "${P}/.swarm/state"
: > "${P}/.claude/swarm/config"; echo ".swarm/" > "${P}/.gitignore"
story() { printf '%s\n' --- "${@:2}" --- "" "# $1" > "${P}/docs/stories/$1.md"; }
story p "status: review" "kind: code" "prs: ${U}/1"
story z "status: review" "kind: code" "prs: ${U}/9"
story c1 "status: blocked" "kind: code" "depends_on: [p]" "held_by: p" "prs: ${U}/11"
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init && "${GIT[@]}" -C "${P}" push -q origin HEAD:main
"${GIT[@]}" clone -q "${ROOT}/origin.git" "${ROOT}/up"
printf 'c1 w:1 idle\nreview-a w:r working\n' > "${ROOT}/agents"
echo "w:1 c1" > "${P}/.swarm/state/c1"
EV="${P}/.swarm/events.tsv"
printf '2026-12-01T00:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "${R}" > "${EV}"

# arm <args...> — swarm.sh <args> in the project: its stdout, a |, its stderr, a |, then its exit code.
# Its pid, which the exec keeps, goes to ${ROOT}/pid.
arm() {
  local rc=0
  # shellcheck disable=SC2016 # the $$, $0 and $@ are the inner shell's
  (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" \
    bash -c 'echo "$$" > "$0"; exec bash "$@"' "${ROOT}/pid" "${SWARM}" "$@") > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  printf '%s|%s|%s' "$(cat "${ROOT}/out")" "$(cat "${ROOT}/err")" "${rc}"
}
# logged — the commands of events.tsv's lines, in order.
logged() { cut -f2 "${EV}" | paste -sd, -; }

# _restack-children: the child is told in its pane; a parent of none says nothing. Neither logs a line.
check "_restack-children of a story with no stacked child prints nothing, exits 0 and logs nothing" "||0|main-red|no" \
  "$(arm _restack-children z "${U}/9")|$(logged)|$([[ -e "${ROOT}/prompts" ]] && echo yes || echo no)"
got="$(arm _restack-children p "${U}/9" "${U}/1")"
check "_restack-children tells the stacked child's builder, says so and exits 0" "yes|0|w:1|p ${U}/1 ${U}/11 aaa1 told" \
  "$([[ "${got}" == "restacked: c1 ${U}/11 (parent p merged): told c1"* ]] && echo yes || echo "${got}")|${got##*|}|$(cat "${ROOT}/prompts" 2>/dev/null)|$(cut -d' ' -f1-5 "${P}/.swarm/restack/c1" 2>/dev/null)"
check "  ... and logs nothing" "main-red" "$(logged)"

# _pull-board-repo: a commit on origin comes in, then a fetch that fails.
echo more > "${ROOT}/up/more"; "${GIT[@]}" -C "${ROOT}/up" add more
"${GIT[@]}" -C "${ROOT}/up" commit -qm more && "${GIT[@]}" -C "${ROOT}/up" push -q origin HEAD:main
before="$(logged)"
check "_pull-board-repo pulls the checkout, prints nothing, exits 0 and logs nothing" \
  "||0|$(git -C "${ROOT}/up" rev-parse HEAD)|${before}" "$(arm _pull-board-repo)|$(git -C "${P}" rev-parse HEAD)|$(logged)"
mv "${ROOT}/origin.git" "${ROOT}/gone.git"
got="$(arm _pull-board-repo)"
check "_pull-board-repo of a pull that fails says why as its last stderr line, exits 1 and logs nothing" \
  "|cannot fetch; pull it by hand|1|${before}" "$(cat "${ROOT}/out")|$(tail -1 "${ROOT}/err")|${got##*|}|$(logged)"
mv "${ROOT}/gone.git" "${ROOT}/origin.git"

# _close-idle-start: the waiter's own command line ends in the pid it waits on. review-a is working, so
# a waiter runs until this test stops it.
# waits_on — what review-a's waiter was started with, from its command line. The pid file is written
# when the child forks, before it execs _close-when-idle, so poll (5 s at most) until the exec shows.
waits_on() {
  local args="" i
  for ((i = 0; i < 50; i++)); do
    args="$(ps -ww -o args= -p "$(cat "${P}/.swarm/closing/review-a.pid" 2>/dev/null)" 2>/dev/null || true)"
    [[ "${args}" == *" _close-when-idle "* ]] && break
    sleep 0.1
  done
  echo "${args##* _close-when-idle }"
}
got="$(arm _close-idle-start review-a w:r "$$")"
check "_close-idle-start with a pid starts the waiter on it, says so, exits 0 and logs nothing" "yes|0|review-a w:r $$|${before}" \
  "$([[ "${got}" == "review-a closes once this command has exited and its turn has ended;"* ]] && echo yes || echo "${got}")|${got##*|}|$(waits_on)|$(logged)"
stop_waiters
got="$(arm _close-idle-start review-a w:r)"
check "_close-idle-start with no pid starts the waiter on its own swarm.sh" "0|review-a w:r $(cat "${ROOT}/pid")" "${got##*|}|$(waits_on)"
stop_waiters

# reconcile's clear of the red mains, in its own process: with every story done it reads no PR, and
# main's head is green, so the red is cleared, with its main-green line alone.
for s in p z c1; do story "${s}" "status: done" "kind: code"; done
check "reconcile clears the red main whose base is green, prints nothing and exits 0" "||0" "$(arm reconcile)"
check "  ... and logs only its main-green line" "${before},main-green|${G}|o/r main ${R}" \
  "$(logged)|$(tail -1 "${EV}" | cut -f3)|$(tail -1 "${EV}" | cut -f5 | no_version)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
