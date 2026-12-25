#!/usr/bin/env bash
# upgrade_merge_hold_test.sh — swarm.sh upgrade waits while a swarm.sh merge started from an agent's own
# pane runs, whatever its role: a conductor's background merge --board of its Finish PR, and a review
# agent whose story has no prs: line yet. The merge is a real one (merge_fixture.sh's, gh stubbed), held
# on merge's lock as merge_waiter_test.sh's hold does, so it claims its PR through the binary's
# _merge-waiter and lets go at its end. It runs under a stand-in shell, whose pid herdr's stub gives as
# a pane's shell_pid in pane process-info: the merge runs in that pane. A merge from another pane holds
# neither agent. herdr's and claude's stubs here are the ones upgrade needs, over merge_fixture.sh's.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
live="" shells="" up="" allpids=""
# cleanup — on exit, end every process the test started, then check none is left: each merge runs in a
# group of its own (in_new_group), so stop_groups ends the merge a killed stand-in shell would leave
# running, and stop_named ends one that moved to a group of its own. A process that outlives that
# fails the test, since it could make a lock while the root is removed.
# still_runs <pid> — say " <pid>" if it runs after up to 5 s, reaping it once it is a zombie.
still_runs() {
  local i st
  for ((i = 0; i < 50; i++)); do
    st="$(ps -o stat= -p "$1" 2>/dev/null || true)"
    [[ -n "${st}" ]] || return 0
    [[ "${st}" != Z* ]] || { { wait "$1"; } 2>/dev/null || true; return 0; }
    sleep 0.1
  done
  echo " $1"
}
# shellcheck disable=SC2086 # shells and allpids are lists of pids
cleanup() {
  local rc=$? p left=""
  [[ -z "${live}" ]] || kill "${live}" 2>/dev/null || true
  [[ -z "${up}" ]] || kill "${up}" 2>/dev/null || true
  [[ -z "${shells}" ]] || kill ${shells} 2>/dev/null || true
  stop_groups "${ROOT}/groups"; stop_test_group; stop_named "${ROOT}" || true
  for p in ${allpids}; do left+="$(still_runs "${p}")"; done
  [[ -z "${left}" ]] || { echo "FAIL: processes the test started still run:${left}" >&2; rc=1; }
  rm -rf "${ROOT}"
  exit "${rc}"
}
trap cleanup EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"
NEW="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${REPO}/.claude-plugin/plugin.json")"
OLD=0.21.0
LOCK="${P}/.swarm/merge-o-r-main.lock"
CLAIM="${P}/.swarm/merge-waiters/o/r/7"
LOG="${ROOT}/herdr.log"

# herdr: agent list reads ${ROOT}/agents ("<name> <pane> <session>" lines), each idle; pane process-info
# gives ${ROOT}/argv-<pane> as the pane's foreground claude and ${ROOT}/shell-<pane> as its shell_pid
# (else ${ROOT}/shell-idle's, a shell no merge runs under, and none while ${ROOT}/noshell exists), until a send-keys sends ctrl+c twice (then a shell); agent start brings claude
# back; an agent prompt asking for a handover writes its file. Every call is logged in herdr.log.
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
[ "$1" = --version ] && { echo "herdr 0.9.5"; exit 0; }
{ for a in "$@"; do printf '%s ' "$a"; done; echo; } >> "$R/herdr.log"
case "$1 $2" in
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"idle\",\"agent_session\":{\"value\":\"%s\"}}", (NR > 1 ? "," : ""), $1, $2, $3 }
                     END { print "]}}" }' "$R/agents" ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "pane process-info") p="$4"; s="$(cat "$R/shell-$p" 2>/dev/null || cat "$R/shell-idle")"; [ ! -e "$R/noshell" ] || s=""
                if [ -e "$R/exited-$p" ]; then a='["zsh"]'; else a="$(python3 -c 'import json, sys; print(json.dumps(open(sys.argv[1]).read().splitlines()))' "$R/argv-$p")"; fi
                printf '{"result":{"process_info":{%s"foreground_processes":[{"argv":%s,"cwd":"%s"}]}}}\n' "${s:+\"shell_pid\":$s,}" "$a" "$R" ;;   # vacuous-test: ok, a printf template that fills in the JSON
  "pane send-keys") p="$3"; n=0; shift 3; for k in "$@"; do [ "$k" = ctrl+c ] && n=$((n + 1)); done
                    [ "$n" -lt 2 ] || touch "$R/exited-$p" ;;
  "pane run") : ;;
  "agent start") read -r -t 1 _ 2>/dev/null || true
                 n="$3"; shift 2; while [ "$1" != --pane ]; do shift; done; rm -f "$R/exited-$2"
                 [ ! -x "$R/onstart-$n" ] || "$R/onstart-$n" ;;
  "agent prompt") f="$(printf '%s' "$4" | grep -o '/[^:]*/\.swarm/handover-[^ :]*\.md' | head -1)"
                  case "$4" in *"Write a handover"*) [ -z "$f" ] || echo "PRs and rounds" > "$f" ;; esac
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
esac
exit 0
STUB
# claude agents --json prints ${ROOT}/claude.json; any other call is merge_fixture.sh's claude.
printf '#!/bin/sh\nif [ "$*" = "agents --json" ]; then cat "%s"; exit 0; fi\necho "$*" >> "%s"\n' "${ROOT}/claude.json" "${ROOT}/claude.log" > "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/claude"

# Epic e: its conductor conduct-e in pane w:c, review-rv (story rv, in review with no prs: line) in w:r.
mkdir -p "${P}/docs/epics" "${P}/.swarm/versions" "${ROOT}/tmp"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf -- '---\nkind: code\nstatus: review\nepic: e\n---\n\n# rv\n' > "${P}/docs/stories/rv.md"
printf 'w:c conductor\nw:r review-rv\n' > "${P}/.swarm/state/e"
printf '%s\n' $'2026-10-20\tconduct\tconduct-e\tclaude\topus\thigh\tsc' $'2026-10-20\treview\treview-rv\tclaude\tsonnet\thigh\tsr' > "${P}/.swarm/agents.tsv"
printf 'conduct-e w:c sc\nreview-rv w:r sr\n' > "${ROOT}/agents"
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"sr","status":"idle"}]' > "${ROOT}/claude.json"
argv() { printf '%s\n' claude --model "$2" --effort high "${@:3}" --permission-mode auto --settings "{\"env\":{\"SWARM_AGENT\":\"$1\"}}"; }
argv conduct-e opus --session-id sc > "${ROOT}/argv-w:c"; argv review-rv sonnet --session-id sr > "${ROOT}/argv-w:r"
# The shell of every pane no merge runs in.
sleep 600 & shells+=" $!"; allpids+=" $!"; echo "$!" > "${ROOT}/shell-idle"
versions() { echo "$1" > "${P}/.swarm/versions/conduct-e"; echo "$2" > "${P}/.swarm/versions/review-rv"; }

# hold — a live swarm.sh merge into o/r's main holds merge's lock, so the merge waits for it.
hold() { sleep 120 & live=$!; allpids+=" ${live}"; mkdir -p "${LOCK}"; echo "${live}" > "${LOCK}/pid"; }
unhold() { kill "${live}" 2>/dev/null || true; wait "${live}" 2>/dev/null || true; live=""; rm -rf "${LOCK}"; }
# pane_merge <pane> — fresh, hold, then swarm.sh merge --board of a board-only PR in the background,
# under a stand-in shell: herdr's stub gives that shell's pid as <pane>'s shell_pid (<pane> - for none).
# The merge's output goes to ${ROOT}/pm.out and its exit code to ${ROOT}/pm.rc. Returns once its
# claim is made.
pane_merge() {
  local i
  fresh; rm -f "${S}" "${ROOT}"/shell-w:* "${ROOT}/pm.rc"; hold
  # shellcheck disable=SC2016 # $1 and $@ are the stand-in shell's own
  ( in_new_group bash -c 'cd "$1" || exit 1; shift; "$@" > "'"${ROOT}"'/pm.out" 2>&1; echo $? > "'"${ROOT}"'/pm.rc"' _ "${P}" \
    env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 \
    SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=5 SWARM_RELEASE_WAIT=0 SWARM_MERGE_LOCK_WAIT=120 bash "${SWARM}" merge --board "${URL}" ) &
  shell=$!; shells+=" ${shell}"; allpids+=" ${shell}"; group_record "${shell}" "${ROOT}/groups"
  [[ "$1" == - ]] || echo "${shell}" > "${ROOT}/shell-$1"
  for ((i = 0; i < 300; i++)); do [[ ! -s "${CLAIM}" ]] || return 0; sleep 0.1; done
  echo "the merge made no claim: $(cat "${ROOT}/pm.out")"
}
# merge_ends — let the lock go, then wait for the merge's shell.
merge_ends() { unhold; wait "${shell}" 2>/dev/null || true; shells="${shells/ ${shell}/}"; }
# round_held <pane> — whether herdr's log shows a later round that held <pane>'s agent, read from
# outside the run. Here the first round reads herdr's agent list at most three times before a restart
# sends <pane> its first key: its read, its reread once the conductor is ready, and the restart's read
# of the pane's session. So a fourth read with no key sent to <pane> before it is a later round's: the
# rounds before it held the agent.
round_held() {
  [[ "$(awk -v k="pane send-keys $1 " 'index($0, k) == 1 { exit } /^agent list / { n++ } END { print n + 0 }' "${LOG}" 2>/dev/null)" -ge 4 ]]
}
# held_for <pane> — wait until a later round of the running upgrade has held the agent in <pane>
# (round_held).
held_for() {
  local i
  for ((i = 0; i < 600; i++)); do
    round_held "$1" && return 0
    [[ -z "${up}" ]] || kill -0 "${up}" 2>/dev/null || return 1
    sleep 0.05
  done
  return 1
}
# upgrade_bg — upgrade e --foreground in the background; its output in ${ROOT}/up.out, its exit code in
# ${ROOT}/up.rc. WAIT_MS sets its time limit.
upgrade_bg() {
  : > "${LOG}"; rm -f "${ROOT}/up.rc" "${P}/.swarm/inbox/conduct-e.md" "${P}"/.swarm/handover-*; rm -rf "${ROOT}"/tmp/swarm-upgrade-run.*
  (cd "${P}" && env TMPDIR="${ROOT}/tmp" SWARM_PROJECT="${P}" HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_SLEEP_SCALE=0.01 PATH="${ROOT}/bin:${PATH}" \
    SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS="${WAIT_MS:-60000}" SWARM_UPGRADE_STOP_MS=600000 \
    bash "${SWARM}" upgrade e --foreground > "${ROOT}/up.out" 2>&1 || r=$?; echo "${r:-0}" > "${ROOT}/up.rc") &
  up=$!; allpids+=" ${up}"
}
upgrade_done() { wait "${up}" 2>/dev/null || true; up=""; }
keys() { grep -c "^pane send-keys $1 " "${LOG}" || true; }
starts() { grep -c "^agent start $1 " "${LOG}" || true; }
merge_line() { events | grep '^merge ' || true; }

# --- The same merge with no upgrade: what the merge with an upgrade running must match.
pane_merge -; merge_ends
want_rc="$(cat "${ROOT}/pm.rc")"; want_out="$(cat "${ROOT}/pm.out")"; want_line="$(merge_line)"
is "the merge with no upgrade: merged" 0 "${want_rc}"

# --- A conductor's merge runs in its pane: the upgrade holds it, sends its pane no key, and moves it
# once the merge has ended.
versions "${OLD}" "${NEW}"
pane_merge w:c
upgrade_bg
held_for w:c && h=yes || h=no
is "a conductor whose pane runs a merge: a round holds it" yes "${h}"
is "a conductor whose pane runs a merge: no key reaches its pane while it runs" "0|0" "$(keys w:c)|$(starts conduct-e)"
merge_ends
upgrade_done
is "the merge ends as with no upgrade: exit code" "${want_rc}" "$(cat "${ROOT}/pm.rc")"
is "the merge ends as with no upgrade: output" "${want_out}" "$(cat "${ROOT}/pm.out")"
is "the merge ends as with no upgrade: events.tsv merge line" "${want_line}" "$(merge_line)"
check "the merge let its claim go" test ! -e "${CLAIM}"
is "a later round moves the conductor" "0|1" "$(cat "${ROOT}/up.rc")|$(grep -c -- "^conduct-e: ${OLD} -> ${NEW}" "${ROOT}/up.out")"

# --- A merge that runs past the wait: the conductor is left for it, told to carry on, and sent no key.
versions "${OLD}" "${NEW}"
pane_merge w:c
WAIT_MS=3000 upgrade_bg
upgrade_done
merge_ends
is "a conductor whose merge runs past the wait: left on its line, sent no key" "1|1|0|0" \
  "$(cat "${ROOT}/up.rc")|$(grep -cx "conduct-e: left on ${OLD}: its swarm.sh merge of ${URL} still ran at the end of the wait" "${ROOT}/up.out")|$(keys w:c)|$(starts conduct-e)"
is "a conductor whose merge runs past the wait: told to carry on" 1 "$(grep -c '^agent prompt w:c .*a swarm.sh merge you started still runs' "${LOG}")"

# --- A review agent whose story has no prs: line yet, with a merge running in its pane, is held the
# same way; its conductor, on this version, waits with it.
versions "${NEW}" "${OLD}"
pane_merge w:r
upgrade_bg
held_for w:r && h=yes || h=no
is "a review agent with no prs: line whose pane runs a merge: a round holds it" yes "${h}"
is "a review agent with no prs: line whose pane runs a merge: no key reaches its pane while it runs" "0|0" "$(keys w:r)|$(starts review-rv)"
merge_ends
upgrade_done
is "a review agent with no prs: line: moved once the merge has ended" "0|1|0" \
  "$(cat "${ROOT}/pm.rc")|$(grep -c -- "^review-rv: ${OLD} -> ${NEW}" "${ROOT}/up.out")|$(cat "${ROOT}/up.rc")"

# --- A merge from another pane holds neither agent: both are restarted while it still runs.
versions "${OLD}" "${OLD}"
for n in conduct-e review-rv; do
  printf '#!/bin/sh\nif [ -s "%s" ]; then echo running; else echo ended; fi > "%s"\n' "${CLAIM}" "${ROOT}/at-start-${n}" > "${ROOT}/onstart-${n}"
  chmod +x "${ROOT}/onstart-${n}"
done
pane_merge w:x
WAIT_MS=30000 upgrade_bg
upgrade_done
merge_ends
rm -f "${ROOT}"/onstart-*
is "a merge from another pane: both agents are moved while it runs" "0|1|1|running|running" \
  "$(cat "${ROOT}/up.rc")|$(grep -c -- "^conduct-e: ${OLD} -> ${NEW}" "${ROOT}/up.out")|$(grep -c -- "^review-rv: ${OLD} -> ${NEW}" "${ROOT}/up.out")|$(cat "${ROOT}/at-start-conduct-e" 2>/dev/null)|$(cat "${ROOT}/at-start-review-rv" 2>/dev/null)"

# --- While a merge runs, a pane whose processes cannot be read holds its agent: the merge may be its.
versions "${OLD}" "${NEW}"
pane_merge -
: > "${ROOT}/noshell"
WAIT_MS=3000 upgrade_bg
upgrade_done
merge_ends
rm -f "${ROOT}/noshell"
is "a pane with no shell_pid while a merge runs: its conductor is left for it, sent no key" "1|1|0" \
  "$(cat "${ROOT}/up.rc")|$(grep -cx "conduct-e: left on ${OLD}: a swarm.sh merge of ${URL} still ran at the end of the wait, and its pane's processes could not be read to tell whether that merge ran there" "${ROOT}/up.out")|$(keys w:c)"

finish upgrade_merge_hold
