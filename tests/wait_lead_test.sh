#!/usr/bin/env bash
# wait_lead_test.sh — swarm.sh wait --lead: it returns once the lead's queue gains a held or escalated
# story, or with merge = human a review item whose PR head is green, printing one line per new item and
# logging one lead-woken line each; at its timeout it prints one timeout: line and exits 1 (wait --lead 0, a
# single read, prints nothing), and any other failure prints one wait-failed: line. None of those is a queue
# item. What it last saw is kept across runs, and a new run takes over from an earlier one, which prints one
# replaced: line. gh is a stub on PATH answering the PR's
# head and its check runs from ${FX}; herdr is a stub listing a running conductor, or the agents in
# ${FX}/agents, read once per poll for its agent list (no-agent: lines, no_agent_test.sh), and once more
# before a poll prints a line that says an agent is missing. Both log each call. A review agent whose
# start was cut short is started again by the poll alone, within its three tries, through a real
# swarm.sh review-agent. A live builder whose newest signer incident is
# sign-blocked and whose worktree is dirty gets a sign-blocked: line, with the signers stubbed to show
# the poll calls none.
# ln is a stub that fails while ${FX}/ln.fail exists and waits as many seconds as ${FX}/ln.slow holds.
# ps is the real one. A read of every process (-A) drops the real swarm.sh merge lines, which other tests on the
# machine make, and adds the lines of ${FX}/ps: a fixture process list.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; [[ -z "${tpid}" ]] || kill "${tpid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; B="${P}/docs/stories"
H=1111111111111111111111111111111111111111; H2=2222222222222222222222222222222222222222; URL=https://github.com/o/r/pull/7
mkdir -p "${P}/.claude/swarm" "${B}" "${P}/.swarm/state" "${ROOT}/bin" "${FX}"
git -C "${P}" init -q

# gh: pr view <n> prints ${FX}/head.<n> or else ${FX}/head, waits as many seconds as ${FX}/view.slow
# holds (a slow gh), and fails while ${FX}/view.fail exists; a head's check runs are ${FX}/<sha>.checks
# or else ${FX}/checks; its commit statuses are ${FX}/<sha>.status, else none. For the main-red cases, where
# the project has the origin o/r: repo view names it (and fails while ${FX}/repo.fail exists), pr list lists
# ${FX}/prs.json's PRs, else none, the default branch is ${FX}/default, a branch exists and has the head ${FX}/base.<branch> while that file
# does, and ci_gate fixed reads any commit as one that changes bin/x, any compare as one behind by nothing,
# no workflow run, the base's rules as ${FX}/rules while that file does (else the read fails, so every check
# counts) and no classic protection. run view reads any Actions run as completed, its failed log one FAIL line.
# pr view's --jq filter (the heads pass's read) runs over the head, state OPEN, base main and 1 file changed.
# For the workflows a pull_request runs (ci_gate head with those): no merge ref yet (a 422), so they are
# read at the head, where .github/workflows lists the files in ${FX}/wf (a 404 without that folder), none
# disabled, and the PR changes bin/x. A commit's workflow runs are ${FX}/runs, else none. With
# ${FX}/wf.hang, each read of a workflow file first sleeps two minutes.
printf '#!/bin/sh\nFX="%s"; LOG="%s"\n' "${FX}" "${ROOT}/gh.log" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${LOG}"
for a in "$@"; do path="${a}"; done
case "$1 $2" in
  # It reads a line of stdin, as a real gh may, so a caller that leaves its stdin open loses a line.
  "pr view") read -r _ || true
             sleep "$(cat "${FX}/view.slow" 2>/dev/null || echo 0)"
             [ ! -e "${FX}/view.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             h="$(cat "${FX}/head.$3" 2>/dev/null || cat "${FX}/head")"
             q=""; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
             if [ -z "${q}" ]; then echo "${h}"
             else printf '{"headRefOid":"%s","state":"OPEN","baseRefName":"main","changedFiles":1}\n' "${h}" | jq -r "${q}"; fi ;;
  "run view") case "$*" in *--log-failed*) printf 'test\tstep\t2026-10-29T00:00:00.0000000Z FAIL TestRed\n' ;; *) echo completed ;; esac ;;
  # The heads pass's read of the open story PRs, once the project has an origin (the main-red and stuck: cases).
  "repo view") [ ! -e "${FX}/repo.fail" ] || exit 1; echo o/r ;;
  "pr list") cat "${FX}/prs.json" 2>/dev/null || echo '[]' ;;
  api*) case "$*" in
          *check-runs*) sha="${path#*/commits/}"; sha="${sha%%/*}"
                        cat "${FX}/${sha}.checks" 2>/dev/null || cat "${FX}/checks" ;;
          */status*) sha="${path#*/commits/}"; sha="${sha%%/*}"
                     cat "${FX}/${sha}.status" 2>/dev/null || echo '{"total_count":0,"statuses":[]}' ;;
          */git/matching-refs/heads/*) b="${path#*/matching-refs/heads/}"; [ ! -e "${FX}/base.${b}" ] || echo "refs/heads/${b}" ;;
          *"--jq .default_branch"*) cat "${FX}/default" ;;
          # A fix-main run (it has SWARM_FIX_MAIN_LOG_SECONDS) reads ${FX}/base.<branch>.run when there is one.
          *"--jq .sha "*/commits/*) b="${path#*/commits/}"
                                    if [ -n "${SWARM_FIX_MAIN_LOG_SECONDS:-}" ] && [ -e "${FX}/base.${b}.run" ]; then cat "${FX}/base.${b}.run"
                                    else cat "${FX}/base.${b}"; fi ;;
          */commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
          *"contents/.github/workflows?ref="*) [ -d "${FX}/wf" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
                                               printf '['; s=""
                                               for f in "${FX}"/wf/*; do printf '%s{"type":"file","name":"%s","path":".github/workflows/%s"}' "${s}" "${f##*/}" "${f##*/}"; s=,; done
                                               echo ']' ;;
          */contents/.github/workflows/*) [ ! -e "${FX}/wf.hang" ] || sleep 120; f="${path##*/}"; cat "${FX}/wf/${f%%\?*}" ;;
          *"actions/workflows?"*) echo '{"total_count":0,"workflows":[]}' ;;
          */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
          */compare/main...*) echo '{"files":[{"filename":"bin/x","status":"modified"}]}' ;;
          */compare/*) echo '{"behind_by":0}' ;;
          */actions/runs*) cat "${FX}/runs" 2>/dev/null || echo '{"total_count":0,"workflow_runs":[]}' ;;
          */rules/branches/*) [ -e "${FX}/rules" ] || { echo "stub: no rules" >&2; exit 1; }; cat "${FX}/rules" ;;
          */protection) echo 'Branch not protected (HTTP 404)' >&2; exit 1 ;;
          *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
        esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
# herdr: conduct-e is running, busy, or the agents ${FX}/agents lists; its list fails while that file
# holds FAIL, and ${FX}/agents.then, once there, replaces it after the next list (a list that changes
# between two reads). An agent start (the review agent wait --lead starts again) gets a pane, and its
# brief reads as taken. A pane's process info is ${FX}/pi, and a read of pane <pane> prints ${FX}/pane.<pane>.
printf '#!/bin/sh\necho "$*" >> "%s"\nFX="%s"\n' "${ROOT}/herdr.log" "${FX}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") [ "$(cat "${FX}/agents" 2>/dev/null)" != FAIL ] || exit 1
                cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}'
                [ ! -e "${FX}/agents.then" ] || mv "${FX}/agents.then" "${FX}/agents" ;;
  "pane process-info") cat "${FX}/pi" 2>/dev/null || echo '{"result":{}}' ;;
  "agent read") cat "${FX}/pane.$3" 2>/dev/null || echo '{"result":{}}' ;;
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:r1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:r2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${ROOT}/bin/ln"
cat >> "${ROOT}/bin/ln" <<'STUB'
[ ! -e "${FX}/ln.fail" ] || exit 1
sleep "$(cat "${FX}/ln.slow" 2>/dev/null || echo 0)"
STUB
printf 'exec %s "$@"\n' "$(command -v ln)" >> "${ROOT}/bin/ln"
printf '#!/bin/sh\nFX="%s"; PS="%s"\n' "${FX}" "$(command -v ps)" > "${ROOT}/bin/ps"
cat >> "${ROOT}/bin/ps" <<'STUB'
case " $* " in
  # Less the real swarm.sh merges: other tests on the machine run them on o/r.
  *" -A "*) out="$("${PS}" "$@")" || exit $?
            printf '%s\n' "${out}" | grep -vF 'swarm.sh merge' || true
            cat "${FX}/ps" 2>/dev/null || true ;;
  *) exec "${PS}" "$@" ;;
esac
STUB
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/ln" "${ROOT}/bin/ps" "${ROOT}/bin/claude"
printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"

# checks <conclusion> [sha] — the head's (or <sha>'s) one check run, completed with <conclusion>, or
# in progress for pending.
checks() {
  local st=completed c="\"$1\""; [[ "$1" != pending ]] || { st=in_progress; c=null; }
  printf '{"total_count":1,"check_runs":[{"name":"test","status":"%s","conclusion":%s,"html_url":"u"}]}\n' "${st}" "${c}" \
    > "${FX}/${2:+$2.}checks"
}
item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${B}/$1.md"; }
held() { item "$1" "kind: lead" "status: ready" "escalated_from: code" "held_for: $2"; }
escalated() { item "$1" "kind: lead" "status: ready" "escalated_from: code"; }

# fix_stop — KILL every fix-main run wait --lead started (main_red_fix), with its session, and see each gone
# within 5 s: one left would write into the next case's board, or into ${ROOT} while the test removes it.
fix_stop() {
  local p i
  while read -r p; do
    kill -KILL -- "-${p}" "${p}" 2>/dev/null || true
    for ((i = 0; i < 50; i++)); do kill -0 "${p}" 2>/dev/null || break; sleep 0.1; done
  done < <(awk '$6 ~ /^[0-9]+$/ { print $6 }' "${P}/.swarm/lead/fixes" 2>/dev/null)
}
# fresh [config line]... — a board with one held story, h, and nothing else; no events, no earlier run.
fresh() {
  stop; fix_stop; rm -f "${FX:?}/ps"
  rm -f "${B}"/*.md "${P}/.swarm/events.tsv" "${FX}/view.fail" "${FX}/view.slow" "${FX}/ln.slow" "${FX}/ln.fail" "${FX}"/head.* "${FX}"/*.checks "${FX}/runs" "${FX}/wf.hang"; rm -rf "${P}/.swarm/lead" "${ROOT}"/*.log "${FX}/wf"
  again
  printf '%s\n' "$@" > "${P}/.claude/swarm/config"
  echo "${H}" > "${FX}/head"; checks success
  held h paused
}
# again — forget the last run's output and exit code, keeping what it saw.
again() { rm -f "${ROOT}/out" "${ROOT}/rc"; }
# lead [VAR=value]... <timeout-ms> [arg]... — swarm.sh wait --lead in the foreground, polling every second, inside
# herdr, any further args passed on; output in ${ROOT}/out, exit code in ${ROOT}/rc. Every poll is a heads pass (SWARM_LEAD_HEADS_EVERY=1),
# so the gh counts below are a pass's, unless a case sets it longer.
lead() {
  local envs=()
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    ${envs[@]+"${envs[@]}"} bash "${SWARM}" wait --lead "$@" > "${ROOT}/out" 2>&1) 2>/dev/null && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
}
# must <what> <command>... — count a FAIL when the command is false, and say nothing when it is true.
must() { local what="$1"; shift; "$@" || { echo "FAIL ${what}"; fails=$((fails + 1)); }; }
# seen_id — the inode of the run's seen file, which every read replaces (mv), or nothing before the first.
# shellcheck disable=SC2012 # one fixed path; stat -c and stat -f differ between Linux and macOS
seen_id() { { ls -i "${P}/.swarm/lead/seen" 2>/dev/null || true; } | awk '{ print $1 }'; }
# first_read [seen id] — wait until the run has read the board once more than the id says: its seen file
# is a new one, written when a read ends. A fixed sleep is not that: a slow gh or a loaded runner reads
# later, and a read that lands after the case changed the board, the head or the checks sees the changed
# ones, not the ones the case starts from. False when the run exits (its rc file) or 60 s pass without
# one: a run that dies before it reads is not one that read.
first_read() {
  local i
  for ((i = 0; i < 600; i++)); do
    [[ "$(seen_id)" == "$1" ]] || return 0
    [[ ! -e "${ROOT}/rc" ]] || return 1
    sleep 0.1
  done
  return 1
}
# start [VAR=value]... <timeout-ms> — lead in the background, once it has read the board.
start() {
  local before
  before="$(seen_id)"
  lead "$@" &
  lpid=$!
  must "the run read the board once" first_read "${before}"
}
# reads — how many times the run has read PR 7's head.
reads() { grep -c '^pr view 7 ' "${ROOT}/gh.log" 2>/dev/null || true; }
# polls <n> — wait until the run has begun <n> more reads of PR 7's head; after a change, polls 2 waits
# for a read that began after it to end, and polls n for n - 1 of them. False when 60 s pass first; true
# at once when the run has exited.
polls() {
  local want i
  want=$(( $(reads) + $1 ))
  for ((i = 0; i < 600; i++)); do [[ $(reads) -ge ${want} || -e "${ROOT}/rc" ]] && return 0; sleep 0.1; done
  return 1
}
# logged <text> <n> — true once gh's log holds <n> lines with <text>; false if the run exits first or 30 s
# pass.
logged() {
  local i
  for ((i = 0; i < 300; i++)); do
    [[ "$(grep -c "$1" "${ROOT}/gh.log" 2>/dev/null || true)" -lt $2 ]] || return 0
    [[ ! -e "${ROOT}/rc" ]] || return 1
    sleep 0.1
  done
  return 1
}
# returned <tenths> — true once wait --lead has exited, within <tenths> of a second.
returned() {
  local i
  for ((i = 0; i < $1; i++)); do [[ ! -e "${ROOT}/rc" ]] || { lpid=""; return 0; }; sleep 0.1; done
  return 1
}
# freeze <pid> — stop a process, then everything under it, top down, printing each pid: a stopped
# process forks nothing, so no child is born after its parent's children were listed.
freeze() { local c; kill -STOP "$1" 2>/dev/null || return 0; echo "$1"; for c in $(pgrep -P "$1"); do freeze "${c}"; done; }
# stop — end a background run, swarm.sh and the subshells around it, even one that never took the lock,
# and see each of its processes gone within 5 s. One left would share the next case's .swarm/lead.
stop() {
  local pids i
  [[ -z "${lpid}" ]] && return 0
  pids="$(freeze "${lpid}" | paste -sd, -)"
  # shellcheck disable=SC2086 # one pid per word
  kill -KILL ${pids//,/ } 2>/dev/null || true
  wait "${lpid}" 2>/dev/null || true; lpid=""
  for ((i = 0; i < 50; i++)); do ps -p "${pids}" > /dev/null 2>&1 || return 0; sleep 0.1; done
  echo "FAIL stop left the run's processes alive: ${pids}"; fails=$((fails + 1))
}
out() { cat "${ROOT}/out"; }
rc() { cat "${ROOT}/rc" 2>/dev/null; }
events() { awk -F'\t' '{ print $2 " " $3 }' "${P}/.swarm/events.tsv" 2>/dev/null || true; }

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
nothing_yet() { [[ ! -e "${ROOT}/rc" && -z "$(out)" && -z "$(events)" ]]; }
# timed_out <minutes> — the line a run with no change prints at its timeout.
timed_out() { echo "timeout: nothing new in $1 min, exit: swarm.sh wait --lead"; }
# failed_with <rc> — the run printed exactly one wait-failed: line, for <rc>, no timeout: line, and exited <rc>.
failed_with() {
  [[ "$(grep -c '^wait-failed: ' "${ROOT}/out")|$(grep -c '^timeout: ' "${ROOT}/out")|$(rc)" == "1|0|$1" ]] \
    && grep -qxF "wait-failed: exit $1, exit: swarm.sh wait --lead" "${ROOT}/out"
}
# no_exit_lines — no timeout:, replaced: or wait-failed: line is in .swarm/lead/seen or logged as lead-woken.
no_exit_lines() {
  ! grep -qE '^(timeout|replaced|wait-failed): ' "${P}/.swarm/lead/seen" 2>/dev/null \
    && ! awk -F'\t' '$2 == "lead-woken" && $5 ~ /^ok \((timeout|replaced|wait-failed)\)/ { f = 1 } END { exit !f }' \
      "${P}/.swarm/events.tsv" 2>/dev/null
}

# --- held and escalated stories.
# The run takes its lock 2.5 s late, so its first read is later than a fixed wait after start would be.
fresh; escalated x; echo 2.5 > "${FX}/ln.slow"
start 20000
check "a story held before it started does not wake it" nothing_yet
held x paused
check "an escalated story held since returns within two polls" returned 25
check "it prints held: <slug> (<cause>) and exits 0" test "$(out)|$(rc)" == "held: x (paused)|0"
check "it logs one lead-woken line for it" test "$(events)" == "lead-woken x"
rm -f "${FX}/ln.slow"

# --- what lands between two runs wakes the second at once.
again; held y paused
start 20000
check "an item that appears between two runs wakes the second at once" returned 5
check "the second run prints only that item" test "$(out)|$(rc)" == "held: y (paused)|0"

# --- one run at a time: a new one takes over.
fresh
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_LEAD_POLL=1 bash "${SWARM}" wait --lead 20000 \
  > "${ROOT}/out.a" 2>&1 && echo 0 > "${ROOT}/rc.a" || echo $? > "${ROOT}/rc.a") 2>/dev/null &
apid=$!; must "the earlier run read the board once" first_read ""
# The new run is waited on itself: the earlier one rewrites seen every poll, so start would return on that.
lead 20000 &
lpid=$!
saw() { local i; for ((i = 0; i < 600; i++)); do grep -q "$1" "${ROOT}/out" 2>/dev/null && return 0; sleep 0.1; done; return 1; }
must "the new run took over" saw 'stopping the earlier run'
for ((i = 0; i < 50; i++)); do [[ ! -e "${ROOT}/rc.a" ]] || break; sleep 0.1; done
check "a new wait --lead stops the earlier one within 5 s" test -e "${ROOT}/rc.a"
check "the earlier one prints one replaced: line and exits 143, as a TERM would" \
  test "$(cat "${ROOT}/out.a")|$(cat "${ROOT}/rc.a")" == "replaced: a newer wait --lead watches now|143"
wait "${apid}" 2>/dev/null || true
must "the new run read the board once" first_read "$(seen_id)"
check "the new one says it took over" grep -q 'stopping the earlier run' "${ROOT}/out"
alive() { ps -p "$(cat "$1" 2>/dev/null || echo 0)" > /dev/null 2>&1; }
check "the new one holds the pid file" alive "${P}/.swarm/lead/pid"
held z paused
check "the new one watches" returned 25
check "the new one prints what landed" test "$(grep -v '^swarm:' "${ROOT}/out")" == "held: z (paused)"
check "its pid file is gone once it returns" test ! -e "${P}/.swarm/lead/pid"
check "the replaced: line is no queue item: not in seen, not logged" no_exit_lines
# A TERM from anything but a newer run (a tool's timeout, a kill by hand) is no replacement: nothing else
# watches, so the run says it failed, and the lead starts it again.
fresh
start 20000
# A run that never took its lock has no pid file: that is one FAIL below, not an abort of the whole file.
held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
check "the run holds the pid file" test -n "${held_pid}"
[[ -z "${held_pid}" ]] || kill -TERM "${held_pid}" 2>/dev/null || true
check "a TERM from outside ends the run within 5 s" returned 50
check "it prints one wait-failed: exit 143 line, no replaced: line, and exits 143" failed_with 143
check "it prints no replaced: line" test "$(grep -c '^replaced: ' "${ROOT}/out")" == 0

fresh; touch "${FX}/ln.fail"
lead 20000 &
lpid=$!
check "when the pid file cannot be made, it stops instead of spinning" returned 30
check "it says it cannot write the pid file" grep -q 'cannot write .*/lead/pid' "${ROOT}/out"
check "a lock it cannot take prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
stop; rm -f "${FX}/ln.fail"

# --- a run's first read with no .swarm/lead/seen: a LEAD_QUIET kind is saved unprinted, any other line prints.
# fresh holds h; s waits on d, which it shares no file with, so next has an idle: line for s.
fresh "merge = human"
item s "kind: code" "status: blocked" "depends_on: [d]" "touches: [a.sh]"
item d "kind: code" "status: ready" "touches: [b.sh]"
IDLE="idle: s waits on d but shares no touches part with it and needs nothing from it"
lead 0
check "a held: line prints nothing on a run's first read" test -z "$(grep '^held: ' "${ROOT}/out")"
check "an idle: line prints nothing on a run's first read" test -z "$(grep '^idle: ' "${ROOT}/out")"
check "with nothing else, that first read wakes no one" test "$(out)|$(rc)" == "|1"
check "it saves both lines as seen" test "$(grep -cxF -e "held: h (paused)" -e "${IDLE}" "${P}/.swarm/lead/seen")" == 2
# A started story with a worktree and a builder record, whose builder closed and is not listed: a
# no-agent: line, which is no LEAD_QUIET kind.
rm -rf "${P}/.swarm/lead"; again
item wl-quiet "kind: code" "status: ready" "touches: [c.sh]"
mkdir -p "${ROOT}/proj-wt/wl-quiet"; printf '2026-10-01\tcode\twl-quiet\tclaude\tsonnet\thigh\ts-wl-quiet\n' > "${P}/.swarm/agents.tsv"
printf '%s\t%s\twl-quiet\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" story "$(date -u +%Y-%m-%dT%H:%M:%SZ)" close >> "${P}/.swarm/events.tsv"
lead 0
check "a no-agent: line prints on a run's first read, alone" test "$(out)|$(rc)" == \
  "no-agent: wl-quiet, exit: swarm.sh restart wl-quiet, or swarm.sh hold wl-quiet <reason>|0"
rm -rf "${P}/.swarm/events.tsv" "${P}/.swarm/agents.tsv" "${ROOT}/proj-wt"

# --- a builder stopped on "Not logged in · Please run /login" (prompt_lines' login exit). On Bedrock /login
# renews nothing and a resume keeps the dead token, so the exit closes the pane and restarts the ready
# story, whose new builder takes the lead's live token; without Bedrock it is the /login and resume.
LOGIN_LIST='{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"wl-login","agent_status":"blocked","pane_id":"w:p9"}]}}'
fresh "merge = human"
item wl-login "kind: code" "status: ready" "touches: [d.sh]"
mkdir -p "${ROOT}/proj-wt/wl-login"; printf '2026-10-01\tcode\twl-login\tclaude\tsonnet\thigh\ts-wl-login\n' > "${P}/.swarm/agents.tsv"
echo "w:p9 wl-login" > "${P}/.swarm/state/wl-login"; echo "${LOGIN_LIST}" > "${FX}/agents"
printf '❯ Read the brief and follow it.\n⏺ Not logged in · Please run /login\n\n────────\n❯ \n────────\n' > "${FX}/pane.w:p9"
lead CLAUDE_CODE_USE_BEDROCK=1 0
check "on Bedrock a ready story's logged-out builder gets the pane close and restart" grep -qxF \
  "prompt: wl-login (login), exit: herdr pane close w:p9 then swarm.sh restart wl-login, or swarm.sh hold wl-login <reason>" <<< "$(out)"
check "on Bedrock the login exit names no /login" test -z "$(grep -F /login <<< "$(out)")"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK= 0
check "without Bedrock the same builder gets the /login exit" grep -qxF \
  "prompt: wl-login (login), exit: the user runs /login, then swarm.sh tell wl-login resume <file>" <<< "$(out)"
# A builder whose story is in review, which restart refuses, goes to the user: closing its pane would leave
# no route back. Any other agent (a review agent) is started again by the lead's restart rule.
item wl-login "kind: code" "status: review" "touches: [d.sh]"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK=true 0
check "on Bedrock a logged-out builder of a story in review goes to the user" grep -qxF \
  "prompt: wl-login (login), exit: tell the user: /login renews no Bedrock token, and no command starts a fresh builder for a story that is not ready" <<< "$(out)"
printf '2026-10-01\treview\twl-login\tclaude\tsonnet\thigh\ts-wl-login\n' > "${P}/.swarm/agents.tsv"
rm -rf "${P}/.swarm/lead"; again; lead CLAUDE_CODE_USE_BEDROCK=1 0
check "on Bedrock a logged-out agent that is no builder is started again by the restart rule" grep -qxF \
  "prompt: wl-login (login), exit: start wl-login again by the restart rule in commands/swarm.md, which closes its pane first" <<< "$(out)"
rm -rf "${P}/.swarm/agents.tsv" "${P}/.swarm/state/wl-login" "${FX}/agents" "${FX}/pane.w:p9" "${ROOT}/proj-wt"

# --- an agent whose turn stopped on "Your computer went to sleep mid-response" (prompt_lines' sleep kind):
# wait --lead resumes it itself, once per stop, with a detached swarm.sh tell <agent> resume, which logs
# its tell:resume line and sends herdr one agent prompt. The agent has no session on record, so the tell
# reads herdr's idle and sends at once.
# The agent: a name of this run's own, since resend_busy reads the whole machine's ps, where another run's
# resume tell to the same name would make this agent look busy.
SL="wls$$"
SLEEP_LIST="{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"agent_status\":\"working\",\"pane_id\":\"w:c\"},{\"name\":\"${SL}\",\"agent_status\":\"idle\",\"pane_id\":\"w:p8\"}]}}"
SLEEP_LINE="prompt: ${SL} (sleep), exit: none, wait --lead resumed it (swarm.sh tell ${SL} resume <file>)"
# sleep_pane [line] — the pane on the sleep stop, "Resend your message to try again" in its input box;
# with <line>, that prompt above the stop (a resume the agent took before it stopped there again).
sleep_pane() {
  printf '%s\n' '⏺ Earlier output.' '❯ Read the brief and follow it.' ${1:+"❯ $1"} '⏺ Running the tests.' \
    '⏺ API Error: Your computer went to sleep mid-response. The response above may be incomplete.' '' \
    '────────' '❯ Resend your message to try again' '────────' > "${FX}/pane.w:p8"
}
# resumes — the tell:resume lines for the agent and the agent prompts herdr took, once the last resume
# wait --lead started has ended (30 s at most).
resumes() {
  local pid i
  read -r pid _ 2>/dev/null < "${P}/.swarm/lead/resume/${SL}.pid" || pid=""
  for ((i = 0; i < 300; i++)); do if [[ -z "${pid}" ]] || ! ps -p "${pid}" > /dev/null 2>&1; then break; fi; sleep 0.1; done
  echo "$(grep -c "^tell:resume ${SL}" <<< "$(events)" || true)|$(grep -c '^agent prompt w:p8' "${ROOT}/herdr.log" 2>/dev/null || true)"
}
fresh "merge = human"
echo "w:p8 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST}" > "${FX}/agents"; sleep_pane
lead 0
check "sleep: an agent on the sleep stop gets the resumed line" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
check "sleep: and one resume tell, which reached its pane" test "$(resumes)" == "1|1"
check "sleep: the tell sends the text that says the machine slept" grep -qF "went to sleep mid-response" "${P}/.swarm/lead/resume/${SL}.md"
check "sleep: and that text ends with the resume's time, so no two resumed turns read the same" \
  grep -qE ' \([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\)$' "${P}/.swarm/lead/resume/${SL}.md"
again; lead 0
check "sleep: the next poll, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
check "sleep: and prints no new line" test -z "$(out)"
# Text typed in the input box (or a footer that changes) is no new turn: still no second tell.
perl -pi -e 's/^❯ Resend your message to try again$/❯ Resend your message to try again, typed/' "${FX}/pane.w:p8"
again; lead 0
check "sleep: new text in the input box, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
# The pane scrolls while the agent sits on the same stop: an older line goes off its top, then the prompt
# above the stop does too. Neither is a new turn: no second tell.
sleep_pane; sed -i.bak 1d "${FX}/pane.w:p8"; rm -f "${FX}/pane.w:p8.bak"
again; lead 0
check "sleep: a line scrolled off the pane's top, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
sleep_pane; sed -i.bak 1,2d "${FX}/pane.w:p8"; rm -f "${FX}/pane.w:p8.bak"
again; lead 0
check "sleep: the stop's prompt scrolled off the pane, with no new turn, sends no second tell" test "$(resumes)" == "1|1"
# An overlapping poll whose read of the pane is gone (no sum), on the same stop once its resume has run.
mkdir -p "${P}/.swarm/lead/resume"
first="$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)"; read -r fpid fstop _ <<< "${first}"
echo "${fpid} ${fstop}" > "${P}/.swarm/lead/resume/${SL}.pid"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a resume on record with no pane sum still counts for that stop" test "$(resumes)" == "1|1"
echo "${first}" > "${P}/.swarm/lead/resume/${SL}.pid"
# The resume went on a read whose window had lost the prompt; a later read shows it again: the same stop.
sleep_pane; read -r fpid fstop fsum <<< "${first}"; fsum="${fsum%%/*}/-/${fsum##*/}"
echo "${fpid} ${fstop} ${fsum}" > "${P}/.swarm/lead/resume/${SL}.pid"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a prompt back in the read, after a resume on a read without it, sends no second tell" test "$(resumes)" == "1|1"
echo "${first}" > "${P}/.swarm/lead/resume/${SL}.pid"
sleep_pane
# The resume taken up: a poll sees it working, which ends the stop. A second sleep stop gets one more.
echo "${SLEEP_LIST/\"${SL}\",\"agent_status\":\"idle\"/\"${SL}\",\"agent_status\":\"working\"}" > "${FX}/agents"
again; lead 0
echo "${SLEEP_LIST}" > "${FX}/agents"; sleep_pane "wait --lead: the machine this swarm runs on went to sleep"
again; lead 0
check "sleep: a second sleep stop after the resume gets one more tell" test "$(resumes)" == "2|2"
check "sleep: and its resumed line again" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# A poll that overlapped that one, while a new wait --lead took over, read the same stop on the same pane
# before the record of it was written (no stuck record, no line seen): the resume has run, so it sends none.
first="$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: an overlapping poll on the same stop and pane starts no second resume" test \
  "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(resumes)|$(cat "${P}/.swarm/lead/resume/${SL}.pid" 2>/dev/null || true)" == "1|2|2|${first}"
# That overlapping poll's line said the resume could not start (another poll held the lock) while the
# other poll sent it: the next poll gives the resumed line in its place.
grep -v "^prompt: ${SL} " "${P}/.swarm/lead/seen" > "${P}/.swarm/lead/seen.tmp" || true
echo "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, which wait --lead could not start" >> "${P}/.swarm/lead/seen.tmp"
mv "${P}/.swarm/lead/seen.tmp" "${P}/.swarm/lead/seen"
again; lead 0
check "sleep: a could-not-start line gives way to the resumed line once the resume is on record" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# The resumed turn hit the sleep error again before it did any work of its own, and no poll saw it at work:
# the same own-work time, but its pane shows the resume's prompt above a new error. It gets one more.
sleep_pane "wait --lead: resumed again"
again; lead 0
check "sleep: a new stop on a changed pane with no new work gets one more resume" test "$(resumes)" == "3|3"
check "sleep: and wakes the lead with its resumed line again" grep -qxF "${SLEEP_LINE}" <<< "$(out)"
# A resume whose tell ended without sending it (here herdr's list failed inside the tell): the next poll of
# the same stop names the tell for the lead to run, once.
echo "tell: ${SL} was not told: herdr could not list its agents; tell it again" > "${P}/.swarm/lead/resume/${SL}.out"
again; lead 0
check "sleep: a resume whose tell did not go gives the lead the tell to run" grep -qxF \
  "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, since wait --lead's resume did not go (${P}/.swarm/lead/resume/${SL}.out)" <<< "$(out)"
again; lead 0
check "sleep: and the poll after it is quiet" test -z "$(out)"
# A resume whose tell failed after herdr may have sent it: the lead reads the pane before it tells again.
echo "${SL}: it may or may not have the brief: herdr sent it the brief once, then the read failed; it was not sent again, see herdr agent read ${SL}" > "${P}/.swarm/lead/resume/${SL}.out"
again; lead 0
check "sleep: a resume herdr may have sent has the lead read the pane before it tells again" grep -qxF \
  "prompt: ${SL} (sleep), exit: herdr agent read ${SL}, then swarm.sh tell ${SL} resume <file> only if it is still on the sleep stop, since wait --lead's resume may have reached it (${P}/.swarm/lead/resume/${SL}.out)" <<< "$(out)"
# prompts — the agent prompts herdr took for the agent's pane, with no wait on a tell.
prompts() { grep -c '^agent prompt w:p8' "${ROOT}/herdr.log" 2>/dev/null || true; }
# A new stop while a resume's tell for an earlier stop still runs (a live pid, this shell's): nothing is
# sent, and the lead gets the tell to run. The same live tell for this stop is the resume.
before="$(prompts)"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"; echo "$$ 1999" > "${P}/.swarm/lead/resume/${SL}.pid"
again; lead 0
check "sleep: a new stop behind a tell for an earlier one sends nothing and names the tell" test \
  "$(grep -cxF "prompt: ${SL} (sleep), exit: swarm.sh tell ${SL} resume <file>, which wait --lead could not start" <<< "$(out)")|$(prompts)" == "1|${before}"
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"; echo "$$ -" > "${P}/.swarm/lead/resume/${SL}.pid"
again; lead 0
check "sleep: a live tell for the same stop counts as its resume" test "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(prompts)" == "1|${before}"
# Another poll starting a resume of it holds the lock: this one starts none.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen" "${P}/.swarm/lead/resume/${SL}.pid"; mkdir "${P}/.swarm/lead/resume/${SL}.lock"
again; lead 0
check "sleep: with the resume lock held, nothing is sent" test "$(grep -c "which wait --lead could not start" <<< "$(out)")|$(prompts)" == "1|${before}"
rmdir "${P}/.swarm/lead/resume/${SL}.lock"
# A sleep stop first seen while a swarm.sh wait naming the agent runs (in the fixture ps) is that wait's
# to resume, so the poll sends nothing. Once the wait has gone with the stop still there, the next poll
# resumes it: no resume is on record for that stop.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen" "${P}/.swarm/lead/resume/${SL}.pid"
echo "bash /x/bin/swarm.sh wait ${SL}" > "${FX}/ps"
again; lead 0
check "sleep: a stop a running wait hides gets no resume from wait --lead" test "$(out)|$(test -e "${P}/.swarm/lead/resume/${SL}.pid" && echo pid)" == "|"
rm -f "${FX}/ps"
again; lead 0
check "sleep: once that wait has gone, the next poll resumes it" test \
  "$(grep -cxF "${SLEEP_LINE}" <<< "$(out)")|$(test -e "${P}/.swarm/lead/resume/${SL}.pid" && echo pid)" == "1|pid"
resumes > /dev/null
# The agent started again in a new pane, under the same name, and stopped on the same screen before any
# work of its own: a new stop there, so it gets its own resume, sent to that pane.
rm -f "${P}/.swarm/lead/stuck" "${P}/.swarm/lead/seen"
echo "w:p7 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST//w:p8/w:p7}" > "${FX}/agents"; cp "${FX}/pane.w:p8" "${FX}/pane.w:p7"
again; lead 0; resumes > /dev/null
check "sleep: an agent started again in a new pane gets its own resume there" test "$(grep -c '^agent prompt w:p7' "${ROOT}/herdr.log")" == 1
echo "w:p8 ${SL}" > "${P}/.swarm/state/${SL}"; echo "${SLEEP_LIST}" > "${FX}/agents"; rm -f "${FX}/pane.w:p7"
# An ordinary idle prompt: an empty input box after a finished turn.
rm -rf "${P}/.swarm/lead" "${P}/.swarm/events.tsv" "${ROOT}/herdr.log"
printf '%s\n' '❯ Read the brief and follow it.' '⏺ Done: the PR is open.' '' '────────' '❯ ' '────────' > "${FX}/pane.w:p8"
again; lead 0
check "sleep: an agent at an ordinary idle prompt gets no tell" test "$(resumes)" == "0|0"
check "sleep: and no prompt: line" test -z "$(grep -F "prompt: ${SL}" <<< "$(out)")"
rm -rf "${P}/.swarm/state/${SL}" "${FX}/agents" "${FX}/pane.w:p8"

fresh; lead 0900
check "a timeout with a leading zero is decimal, not octal; 900 ms rounds up to 1 min" test "$(out)|$(rc)" == "$(timed_out 1)|1"
fresh; lead 0; again; lead 0
check "wait --lead 0 with no change prints nothing and exits 1" test "$(out)|$(rc)" == "|1"

# --- SWARM_LEAD_POLL and the timeout.
fresh; lead SWARM_LEAD_POLL=0 1000
check "SWARM_LEAD_POLL=0 is refused" grep -q 'SWARM_LEAD_POLL is whole seconds, at least 1' "${ROOT}/out"
check "SWARM_LEAD_POLL=0 prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; lead 12s
check "a timeout that is no number is refused" grep -q "the timeout is in milliseconds, not '12s'" "${ROOT}/out"
check "it prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
# The wait command refuses --past with --lead before wait_lead runs: its traps go on first (lead_traps).
fresh; lead 0 --past abc
check "--past with --lead is refused by the wait command" grep -q 'it takes no --lead' "${ROOT}/out"
check "a refusal before wait_lead prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; lead SWARM_LEAD_HEADS_EVERY=0 1000
check "SWARM_LEAD_HEADS_EVERY=0 is refused" grep -q 'SWARM_LEAD_HEADS_EVERY is whole seconds, at least 1' "${ROOT}/out"
check "SWARM_LEAD_HEADS_EVERY=0 prints one wait-failed: line, exit 1, and no timeout: line" failed_with 1
fresh; t0=${SECONDS}; lead SWARM_LEAD_POLL=30 2000
check "the last sleep stops at the timeout, not a full poll later" test $((SECONDS - t0)) -le 4 -a "$(rc)" == 1
check "it prints the timeout: line" test "$(out)" == "$(timed_out 1)"

fresh; item c "kind: code" "status: ready"
start 20000
item c "kind: lead" "status: ready" "escalated_from: code"
check "a story turned lead with escalated_from: and no held_for: wakes it" returned 25
check "it prints escalated: <slug>" test "$(out)|$(rc)" == "escalated: c|0"

# --- review items, by merge mode.
fresh "merge = human"; checks failure; item r "kind: code" "status: review" "prs: ${URL}"
start 20000
sleep 1
check "with merge = human, a review story whose head is red does not wake it" nothing_yet
checks success
check "once its head is green, it wakes" returned 25
check "it prints merge: <slug> <PR URL>" test "$(out)|$(rc)" == "merge: r ${URL}|0"
check "it logs lead-woken for the review story" test "$(events)" == "lead-woken r"

# A green check run is not all green needs: pr.yml, which every pull_request runs, has no run on the head,
# so the heads pass does not count it green until it has a green one (heads_green's ci_gate head gets the
# PR's base, number and file count, as wait-pr does). If heads_green drops them, the item wakes it at once.
fresh "merge = human"; checks failure; mkdir -p "${FX}/wf"; printf 'name: pr\non: pull_request\n' > "${FX}/wf/pr.yml"
item r "kind: code" "status: review" "prs: ${URL}"
start 20000
checks success; must "it polled" polls 2
check "with merge = human, a review story whose green head has no run of a pull_request workflow does not wake it" nothing_yet
check "the heads pass does not count that head green" grep -qxF "red merge: r ${URL}" "${P}/.swarm/lead/heads"
printf '{"total_count":1,"workflow_runs":[{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"completed","conclusion":"success"}]}\n' "${H}" > "${FX}/runs"
check "once that workflow's pull_request run on the head is green, it wakes" returned 25
check "it prints merge: <slug> <PR URL>, once that run is green" test "$(out)|$(rc)" == "merge: r ${URL}|0"

# A workflow read that hangs: heads_green's ci_gate head runs within SWARM_LEAD_PRS_WAIT, as pr_head's
# read does, and a read cut off there is unread, never red, so it wakes no one and the next poll comes.
# The limit is 10 s, so pr_head's own read gets its answer, and the hang 120 s. If the call loses its
# bound, the first heads pass waits out the hang: start gives up on it after 60 s, and no verdict is written.
fresh "merge = human"; mkdir -p "${FX}/wf"; printf 'name: pr\non: pull_request\n' > "${FX}/wf/pr.yml"; touch "${FX}/wf.hang"
item r "kind: code" "status: review" "prs: ${URL}"
t0=${SECONDS}; start SWARM_LEAD_PRS_WAIT=10 120000
check "a workflow read that hangs: the first heads pass ends at the limit, not after the hang" test $((SECONDS - t0)) -lt 50
check "a workflow read that hangs: ci_gate reached the workflow file's read" grep -q 'contents/.github/workflows/pr.yml' "${ROOT}/gh.log"
check "a workflow read that hangs: the heads verdict is unread, not red" grep -qxF "unread merge: r ${URL}" "${P}/.swarm/lead/heads"
check "a workflow read that hangs: the next poll reads the head again" polls 2
check "a workflow read that hangs: it does not wake it" nothing_yet
stop

# Each gh pr view takes 1.3 s, longer than the 1 s between polls: the cases below wait for reads (start,
# polls), not for time.
fresh "merge = human"; echo 1.3 > "${FX}/view.slow"; item r "kind: code" "status: review" "prs: ${URL}"
start 120000
must "it polled" polls 3
check "ci_gate reads a green head once, however many polls" test "$(grep -c "${H}/check-runs" "${ROOT}/gh.log")" == 1
echo "${H2}" > "${FX}/head"; must "it polled" polls 2
check "a new head is read again" test "$(grep -c "${H2}/check-runs" "${ROOT}/gh.log")" == 1
touch "${FX}/view.fail"; must "it polled" polls 2; rm -f "${FX}/view.fail"; must "it polled" polls 2
check "a green review item whose head cannot be read for a poll does not wake it after" nothing_yet
check "a cached green head outlives a poll that could not read it" test "$(grep -c "${H2}/check-runs" "${ROOT}/gh.log")" == 1
stop

# The heads pass: PR heads are read on a run's first read and then once every SWARM_LEAD_HEADS_EVERY
# seconds (30 here: room for two polls on a loaded runner), and the polls between read only .swarm/lead/heads.
fresh "merge = human"; checks failure; item r "kind: code" "status: review" "prs: ${URL}"
start SWARM_LEAD_HEADS_EVERY=30 90000
n=$(grep -c '' "${ROOT}/gh.log")
checks success
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "the polls between two heads passes make no gh call" test "$(grep -c '' "${ROOT}/gh.log")" == "${n}"
check "a head that turned green after a heads pass does not wake it before the next pass" nothing_yet
check "it wakes on the next heads pass" returned 600
check "the wake came from that pass, the head's second read, and printed merge:" test "$(reads)|$(out)|$(rc)" == "2|merge: r ${URL}|0"
stop

# A green verdict is dropped once its item leaves review: back in review with a red head before the next
# pass, it waits for that pass instead of waking on the old verdict.
fresh "merge = human"; item r "kind: code" "status: review" "prs: ${URL}"
lead 1000   # a first run only records what it saw: merge: r is in LEAD_SEEN
again; start SWARM_LEAD_HEADS_EVERY=30 90000
check "the run's first heads pass found r green" grep -qxF "green merge: r ${URL}" "${P}/.swarm/lead/heads"
item r "kind: code" "status: ready" "prs: ${URL}"
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
echo "${H2}" > "${FX}/head"; checks failure "${H2}"; item r "kind: code" "status: review" "prs: ${URL}"
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "an item back in review with a red head before the next pass does not wake it" nothing_yet
stop

# A story a close kept (kept:, its PR not reviewed) is listed as kept, never offered to merge, though
# its head is green; once review clears kept:, it is.
fresh "merge = human"; lead 1000   # a first run only records what it saw
again; item k "kind: code" "status: review" "prs: ${URL}" "kept: 2026-10-22 close stalled (not reviewed)"
lead 5000
check "a kept green PR wakes it as kept: <slug> <url> (not reviewed), never as merge:" \
  test "$(grep -c "^kept: k ${URL} (not reviewed)$" "${ROOT}/out")|$(grep -c '^merge: k' "${ROOT}/out")" == "1|0"
(cd "${P}" && env -u SWARM_PROJECT bash "${SWARM}" review k "${URL}" >/dev/null 2>&1) || true
again; lead 5000
check "once review k clears kept:, it is offered to merge" test "$(out)|$(rc)" == "merge: k ${URL}|0"

fresh "merge = human"; echo 1.3 > "${FX}/view.slow"; echo "${H2}" > "${FX}/head.8"; checks pending "${H2}"
item r "kind: code" "status: review" "prs: ${URL} ${URL%/*}/8"
start 120000
# start returned after the first read: it cached the first PR's green head, and the other is pending
checks failure "${H}"; checks success "${H2}"
check "it read the cached head again before it would wake" logged "${H}/check-runs" 2
must "it polled" polls 1   # the read that did it has decided
check "a cached green head that a re-run turned red does not wake it when the item's other PR goes green" nothing_yet
check "a head the fresh re-read finds red is gone from LEAD_GREEN after that poll" \
  test "$(grep -c "^${URL} ${H}$" "${P}/.swarm/lead/green")" == 0
# No longer cached, PR 7's head is read red in each poll's first pass, which then stops before PR 8: a
# fresh re-read comes only after a first pass that read PR 8 green. So PR 8 is read no more, however
# late the counts are taken.
v8=$(grep -c '^pr view 8 ' "${ROOT}/gh.log" || true)
must "a poll ended" first_read "$(seen_id)"; must "a poll ended" first_read "$(seen_id)"
check "the next poll makes no fresh re-read for it" test "$(grep -c '^pr view 8 ' "${ROOT}/gh.log" || true)" == "${v8}"
stop

fresh "merge = human"
start 20000
item r "kind: code" "status: review" "prs: ${URL}"; item r2 "kind: code" "status: review" "prs: ${URL}"
check "two review items turning green at once wake it" returned 25
check "it prints both, so gh never reads the board's lines" test "$(out)" == "merge: r ${URL}"$'\n'"merge: r2 ${URL}"
stop

fresh "merge = human"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = human, a green costs: money review story wakes it too" returned 25
check "it prints merge: <slug> <PR URL> for it" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"
start 4000
item r "kind: code" "status: review" "prs: ${URL}"
check "with merge = agent, a green review story does not wake it, and it times out" returned 60
check "with merge = agent it times out non-zero with one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "with merge = agent nothing is logged" test -z "$(events)"

fresh "merge = agent"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
check "with merge = agent, a green costs: money review story wakes it: the user merges it" returned 25
check "it prints merge: <slug> <PR URL> for it under merge = agent" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop

fresh "merge = agent"; mkdir -p "${P}/docs/epics"
start 20000
item r "kind: code" "status: review" "prs: ${URL}" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR that a story and its epic both list wakes it" returned 25
check "it prints the held PR once, under the story" test "$(out)|$(rc)" == "merge: r ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# The first item listing a held PR is not green (its other PR is red): a later one listing only it still wakes it.
fresh "merge = agent"; mkdir -p "${P}/docs/epics"; echo "${H2}" > "${FX}/head.8"; checks failure "${H2}"
start 20000
item r "kind: code" "status: review" "prs: ${URL} ${URL%/*}/8" "costs: money"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
check "a held PR whose first item is not green still wakes it through a later green one" returned 25
check "it prints the later item" test "$(out)|$(rc)" == "merge: e ${URL}|0"
stop; rm -rf "${P}/docs/epics"

# --- under merge = human, the lead merges a reviewed PR whose HLD grants merge:
# with review-wl-granted gone (herdr lists conduct-e only) after an ok start and its PR open, it needs the
# lead. A slug and URL no other test's processes name: a swarm.sh merge or tell on them anywhere on the
# machine would make the story look busy (no_agent_busy reads the real ps).
GURL=https://github.com/wl-owner/wl-granted/pull/7
# granted <grants> — story wl-granted in review, under epic ge, under the agreed HLD g with grants:
# <grants>; its build, its review agent's ok start and the handover (review, then the builder's close)
# on record, its worktree kept, the review's head pending, no findings yet.
granted() {
  mkdir -p "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs"
  printf -- '---\nstatus: agreed\ngrants: %s\n---\n\n# g\n' "$1" > "${P}/docs/hld/g.md"
  printf -- '---\nstatus: active\nhld: g\n---\n\n# ge\n' > "${P}/docs/epics/ge.md"
  item wl-granted "kind: code" "status: review" "prs: ${GURL}" "epic: ge"
  printf 'Review %s, the PR of story wl-granted, at its head %s, in this worktree.\n' "${GURL}" "${H}" > "${P}/.swarm/briefs/review-wl-granted.md"
  echo "${H}" > "${P}/.swarm/reviews/wl-granted.head"
  printf '2026-10-27T00:00:00Z\tstory\twl-granted\t-\tok\n2026-10-27T00:01:00Z\treview-agent\twl-granted\t-\tok\n' >> "${P}/.swarm/events.tsv"
  printf '2026-10-27T00:02:00Z\treview\twl-granted\t-\tok (%s)\n2026-10-27T00:03:00Z\tclose\twl-granted\t-\tok\n' "${GURL}" >> "${P}/.swarm/events.tsv"
  mkdir -p "${ROOT}/proj-wt/wl-granted"
  checks pending
}
fresh "merge = human"; granted "[merge]"
lead 0
check "a granted review story whose review agent went reaches wait --lead" test "$(out)|$(rc)" == \
  "no-review: wl-granted ${GURL}, exit: swarm.sh review-agent wl-granted ${GURL}, or the fallback reviewer|0"
fresh "merge = human"; granted "[epics, stories]"
lead 0
check "the same story with no merge grant (an ordinary handoff to the user) gives none" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs" "${ROOT}/proj-wt"

# --- sign-blocked: one line for the live builders whose newest sign-blocked or sign-clear incident is a
# sign-blocked one, whose worktree holds uncommitted work and whose last commit is the one the incident
# names. The signers are stubs on the runs' PATH that log any call to ${ROOT}/log (signer_stubs): the poll
# reads only events.tsv, herdr's list and git. git is a wrapper on the runs' PATH that logs each status
# call with its GIT_OPTIONAL_LOCKS to ${ROOT}/git-status.log, then runs the real git.
signer_stubs "${ROOT}"
# shellcheck disable=SC2016 # the stub's own $* and ${GIT_OPTIONAL_LOCKS}, expanded when it runs
printf '#!/bin/sh\ncase " $* " in *" status "*) echo "${GIT_OPTIONAL_LOCKS:-unset} $*" >> "%s" ;; esac\nexec %s "$@"\n' \
  "${ROOT}/git-status.log" "$(command -v git)" > "${ROOT}/bin/git"
chmod +x "${ROOT}/bin/git"
SB_AT=2026-10-29T10:00:00Z
SB_EXIT="(their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
# live <name>... — herdr lists conduct-e and each <name>, working in pane w:<name> of this project's.
live() {
  local n a='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'
  printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"
  for n in "$@"; do a+=",{\"name\":\"${n}\",\"agent_status\":\"working\",\"pane_id\":\"w:${n//-/}\"}"; printf 'w:%s %s\n' "${n//-/}" "${n}" >> "${P}/.swarm/state/e"; done
  printf '{"result":{"agents":[%s]}}\n' "${a}" > "${FX}/agents"
}
# sbwt <slug> [dirty] — <slug>'s worktree with one commit at SB_AT, and with dirty an uncommitted edit on it.
sbwt() {
  local w="${ROOT}/proj-wt/$1"
  rm -rf "${w}"; mkdir -p "${w}"; git -C "${w}" init -q
  sbcommit "$1" "${SB_AT}"
  [[ -z "${2:-}" ]] || echo b >> "${w}/f"
}
# sbcommit <slug> <time> — a commit in <slug>'s worktree, committed at <time>.
sbcommit() {
  local w="${ROOT}/proj-wt/$1"
  echo "$2" > "${w}/f"; git -C "${w}" add f
  (isolate_signer "${ROOT}/sbsign" && GIT_COMMITTER_DATE="$2" git -C "${w}" -c user.name=t -c user.email=t@t commit -qm "$2")
}
# sign <slug> blocked|clear — the incident sign_held logs for <slug>'s builder, naming the commit at SB_AT.
sign() {
  local t="sign-clear: $1"; [[ "$2" == clear ]] || t="sign-blocked: $1 (unsigned work since ${SB_AT})"
  printf '%s\tincident\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${t}" >> "${P}/.swarm/events.tsv"
}
fresh; rm -f "${ROOT}"/log/*; live sb-b sb-a; sbwt sb-a dirty; sbwt sb-b dirty
sign sb-b blocked; sign sb-a clear; sign sb-a blocked
lead 0
check "two live blocked builders with uncommitted edits print one line naming both, slugs sorted" \
  test "$(out)|$(rc)" == "sign-blocked: sb-a, sb-b ${SB_EXIT}|0"
again; sign sb-a clear; lead 0
check "a sign-clear after it drops that builder: the line names the other alone" test "$(out)|$(rc)" == "sign-blocked: sb-b ${SB_EXIT}|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; sign sb-a clear; lead 0
check "a builder whose newest event is sign-clear prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; lead 0
check "a builder whose worktree is clean prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-b; sbwt sb-a dirty; sign sb-a blocked; lead 0
check "a builder not in herdr's list prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty
printf '%s\tincident\tsb-a\t-\tstalled: working 40 min\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${P}/.swarm/events.tsv"
lead 0
check "a builder with no sign-blocked event prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; lead 0; first="$(out)|$(rc)"
again; sign sb-a clear; lead 0; second="$(out)|$(rc)"
again; sign sb-a blocked; lead 0
check "blocked, clear, blocked prints the line, then nothing, then the line again" \
  test "${first}/${second}/$(out)|$(rc)" == "sign-blocked: sb-a ${SB_EXIT}|0/|1/sign-blocked: sb-a ${SB_EXIT}|0"
# A read that fails (the worktree's .git moved aside) keeps the builder the last poll's line named, and
# leaves off one it did not; a worktree that is gone drops it.
SB_LINE="sign-blocked: sb-a ${SB_EXIT}"
mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"
again; lead 0
check "a git read that fails keeps a builder the seen line names: nothing new, and the line stays" \
  test "$(out)|$(rc)|$(grep -cxF "${SB_LINE}" "${P}/.swarm/lead/seen")" == "|1|1"
rm -rf "${ROOT}/proj-wt/sb-a"; again; lead 0
check "a worktree that is gone drops it" test "$(out)|$(rc)|$(grep -c '^sign-blocked: ' "${P}/.swarm/lead/seen")" == "|1|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"; lead 0
check "a git read that fails leaves off a builder the seen line does not name" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; sbcommit sb-a 2026-10-29T10:05:00Z; echo c >> "${ROOT}/proj-wt/sb-a/f"; lead 0
check "a builder that committed since its sign-blocked incident, with a new edit and no sign-clear, prints nothing" \
  test "$(out)|$(rc)" == "|1"
check "no poll called gpg, gpg-connect-agent, ssh-add or ssh-keygen" test -d "${ROOT}/log" -a -z "$(ls -A "${ROOT}/log")"
check "every git status in a worktree ran with GIT_OPTIONAL_LOCKS=0" \
  test "$(awk '/proj-wt\/sb-a status --porcelain/ { print $1 }' "${ROOT}/git-status.log" | sort -u)" == 0
rm -f "${FX}/agents" "${ROOT}"/bin/gpg "${ROOT}"/bin/gpg-connect-agent "${ROOT}"/bin/ssh-add "${ROOT}"/bin/ssh-keygen "${ROOT}/bin/git"
rm -rf "${ROOT}/proj-wt" "${ROOT}/log" "${ROOT}/stub" "${ROOT}/sbsign" "${ROOT}/git-status.log"; printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"

# --- a conductor that reported with agent work left: reported:, with conduct's exit (reported_lines).
# report <group> — a conductor report for <group> (an epic, or backlog), as a conductor leaves it last.
report() { echo "# conduct-$1 report" > "${P}/.swarm/conduct-$1.report.md"; }
# Each case is its own fresh board, whose held h is quiet on a run's first read, so the run prints only alerts.
RE="reported: e (1 stories still an agent's), exit: swarm.sh conduct e|0"
fresh "merge = human"; report e; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a report with a ready story of its epic prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-d]"
item wl-d "kind: code" "status: ready" "epic: other"; lead 0
check "a report with a blocked story of its epic, not lead-held, prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = agent"; report e; item wl-v "kind: code" "status: review" "epic: e"; lead 0
check "a report with a review story of its epic its review agent owns prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-l]"
item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is lead-held prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is a lead story prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-x "kind: code" "status: done" "epic: e"; lead 0
check "a report with no story left prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; rm -f "${P}/.swarm/conduct-e.report.md"; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a ready story with no report prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report backlog; item wl-r "kind: code" "status: ready"; lead 0
check "a backlog report with a ready story of no epic prints conduct --backlog's exit" test "$(out)|$(rc)" == \
  "reported: backlog (1 stories still an agent's), exit: swarm.sh conduct --backlog|0"
rm -f "${P}/.swarm/conduct-backlog.report.md"
fresh "merge = agent"; report e; item wl-r "kind: code" "status: ready" "epic: e"
item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-r]"; item wl-v "kind: code" "status: review" "epic: e"
lead 0
check "a report with three stories still an agent's counts all three" test "$(out)|$(rc)" == \
  "reported: e (3 stories still an agent's), exit: swarm.sh conduct e|0"
rm -f "${P}/.swarm/conduct-e.report.md"

# --- a review agent whose start was cut short: the poll starts its next try, within 3 tries in all.
# One board, a story per case, each ready with no prs: under epic e, whose conductor runs (so next only
# waits on it), built (its story start), its builder listed in a pane of its own, and its review starts
# on record as the case writes them. Their repo svc, beside the
# project, has a worktree for each at the PR's head, so a swarm.sh review-agent the poll runs reaches
# herdr's agent start. One poll reads every case, and a second checks that nothing more starts. Slugs
# and URLs no other test's processes name: no_agent_busy reads the real ps.
RBIN="${ROOT}/rbin"; GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
mkdir -p "${RBIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${RBIN}/claude"   # review-agent reads its version
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
rurl() { echo "https://github.com/wl-owner/$1/pull/7"; }
began() { echo "(try $1 of 3) started"; }
ran() { echo "review-agent: review-$1 did not start; it ran nothing: pane not found (try $2 of 3)"; }
# cutshort <slug> [nobrief] [prs=<url>] <command> <outcome>... — story <slug> as above (with prs: <url>),
# then these review-agent events, a pair of words each; its review brief names its PR (rurl) unless nobrief.
# An initialised board (init's README marker).
fresh; mkdir -p "${P}/.swarm/briefs" "${P}/docs/epics"; git -C "${ROOT}/svc" rev-parse HEAD > "${FX}/head"; : > "${B}/README.md"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
agents='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'; n=0
cutshort() {
  local slug="$1" brief=yes prs=(); shift
  [[ "$1" != nobrief ]] || { brief=""; shift; }
  [[ "$1" != prs=* ]] || { prs=("prs: ${1#prs=}"); shift; }
  n=$((n + 1))
  item "${slug}" "kind: code" "status: ready" "epic: e" "repo: svc" "touches: [x.sh]" ${prs[@]+"${prs[@]}"}
  printf '\n**Done when:**\n- it holds\n' >> "${B}/${slug}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${slug}" "${ROOT}/svc-wt/${slug}"
  agents+=",{\"name\":\"${slug}\",\"agent_status\":\"working\",\"pane_id\":\"w:b${n}\"}"
  printf 'w:b%s %s\n' "${n}" "${slug}" > "${P}/.swarm/state/${slug}"
  [[ -z "${brief}" ]] || printf 'Review %s, the PR of story %s, at its head x, in this worktree.\n' "$(rurl "${slug}")" "${slug}" > "${P}/.swarm/briefs/review-${slug}.md"
  printf '2026-10-29T00:00:00Z\tstory\t%s\t-\tok\n' "${slug}" >> "${P}/.swarm/events.tsv"
  while [[ $# -gt 1 ]]; do printf '2026-10-29T00:01:00Z\t%s\t%s\t-\t%s\n' "$1" "${slug}" "$2" >> "${P}/.swarm/events.tsv"; shift 2; done
}
# Started again: a start that ran nothing on try 1; a command cut off in its nap after that try
# (main_signal's interrupted line), whose PR comes from the brief though prs: still names an older one;
# a restart killed before its command logged a line, which still spends try 2.
cutshort wlr-one review-agent:try "$(began 1)" review-agent "$(ran wlr-one 1)"
cutshort wlr-cut prs=https://github.com/wl-owner/wlr-cut/pull/6 review-agent:try "$(began 1)" review-agent "$(ran wlr-cut 1)" review-agent interrupted
cutshort wlr-killed review-agent:try "$(began 1)" review-agent "$(ran wlr-killed 1)" review-agent:restart "started (try 2 of 3)"
# Never started again: three tries spent; a failure outside the retry class (no (try suffix); no PR
# known (no prs:, no brief); two restarts killed so; and try 2 begun (its brief may have gone), then
# its command interrupted.
cutshort wlr-spent review-agent:try "$(began 1)" review-agent "$(ran wlr-spent 1)" review-agent:try "$(began 2)" \
  review-agent "$(ran wlr-spent 2)" review-agent:try "$(began 3)" review-agent "$(ran wlr-spent 3)"
cutshort wlr-out review-agent:try "$(began 1)" review-agent "review-agent: review-wlr-out did not start; herdr could not start the agent: agent_name_taken"
cutshort wlr-nourl nobrief review-agent:try "$(began 1)" review-agent "$(ran wlr-nourl 1)"
cutshort wlr-twice review-agent:try "$(began 1)" review-agent "$(ran wlr-twice 1)" review-agent:restart "started (try 2 of 3)" \
  review-agent:restart "started (try 3 of 3)"
cutshort wlr-mid review-agent:try "$(began 1)" review-agent "$(ran wlr-mid 1)" review-agent:try "$(began 2)" review-agent interrupted
# Nor while another poll holds the story's restart lock (polls overlap while a new wait --lead takes
# over), or the last restart's command still runs (its pid file names a live process: this test's own).
cutshort wlr-locked review-agent:try "$(began 1)" review-agent "$(ran wlr-locked 1)"
mkdir -p "${P}/.swarm/lead/review-wlr-locked.restart.lock"
cutshort wlr-running review-agent:try "$(began 1)" review-agent "$(ran wlr-running 1)" review-agent:restart "started (try 2 of 3)"
echo "$$" > "${P}/.swarm/lead/review-wlr-running.restart.pid"
printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${FX}/agents"

# poll — one wait --lead read; a review agent it starts inherits its PATH, with the claude stub first.
poll() { again; lead PATH="${RBIN}:${ROOT}/bin:${PATH}" 0; }
# run <command>... — swarm.sh in the project, as the lead runs it, with the same stubs. A report deadline
# of 10 minutes: at 30 s, a loaded machine cuts status's herdr read, and status then shows no case at all.
run() { (cd "${P}" && env -u SWARM_PROJECT PATH="${RBIN}:${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me COLUMNS=400 SWARM_REPORT_SECONDS=600 bash "${SWARM}" "$@" 2>&1); }
# starts [slug] — herdr's agent starts, of review-<slug> or of any agent.
starts() { grep -c "^agent start ${1:+review-$1 }" "${ROOT}/herdr.log" 2>/dev/null || true; }
restarts() { awk -F'\t' '$2 == "review-agent:restart"' "${P}/.swarm/events.tsv" | wc -l | tr -d ' '; }
said() { grep "^no-review: $1[ ,]" "${ROOT}/out" || true; }
today() { echo "no-review: $1 $(rurl "$1"), exit: swarm.sh review-agent $1 $(rurl "$1"), or the fallback reviewer"; }
again_at() { echo "no-review: $1 $(rurl "$1") (started $2 of 3), exit: swarm.sh review-agent $1 $(rurl "$1"), or the fallback reviewer"; }
# revents <slug> — its review-agent lines' commands and outcomes, without the round= tail
revents() { awk -F'\t' -v s="$1" '$3 == s && $2 ~ /^review-agent/ { o = $5; sub(/ ~~ .*/, "", o); print $2 " " o }' "${P}/.swarm/events.tsv"; }
# restarted <slug> — the output file of the review-agent the poll started detached for <slug>, once that
# command has logged its outcome (main logs it as it exits) after the poll's restart line; at most 60 s.
# A command still running then is killed, by its pid, and it fails.
restarted() {
  local i pid
  for ((i = 0; i < 600; i++)); do
    if awk -F'\t' -v s="$1" '$3 == s && $2 == "review-agent:restart" { r = 1; d = 0; next }
                             r && $3 == s && $2 == "review-agent" { d = 1 } END { exit !d }' "${P}/.swarm/events.tsv"; then
      cat "${P}/.swarm/lead/review-$1.restart"; return 0
    fi
    sleep 0.1
  done
  for pid in $(pgrep -f "swarm.sh review-agent $1 " || true); do kill "${pid}" 2>/dev/null || true; done
  return 1
}

for c in next status; do run "${c}" > "${ROOT}/${c}.out" || true; done
check "next and status read every case and start no agent, logging no restart" test "$(starts)|$(restarts)" == "0|4"
check "status prints a start cut short as today" grep -qxF "  $(today wlr-one)" "${ROOT}/status.out"

poll
check "after a start that ran nothing on try 1, the poll starts try 2 and says so" test "$(said wlr-one)" == "$(again_at wlr-one 2)"
check "it ran swarm.sh review-agent detached, with its output in a file that has the agent's start" \
  grep -q '^review-wlr-one w:r[12] ' <<< "$(restarted wlr-one)"
check "herdr's log has one agent start, and the command's first try is 2 (SWARM_START_TRY), after the restart line" \
  test "$(starts wlr-one)|$(revents wlr-one | tail -3)" == "1|review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok"
check "a command cut off after try 1: the poll starts try 2, on its brief's PR" test "$(said wlr-cut)" == "$(again_at wlr-cut 2)"
check "and writes its restart line before the start's own lines; herdr's log has one agent start" \
  test "$(restarted wlr-cut > /dev/null; revents wlr-cut)|$(starts wlr-cut)" == "review-agent:try $(began 1)
review-agent $(ran wlr-cut 1)
review-agent interrupted
review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok|1"
check "a restart that left no line of its own still spent try 2: the poll starts try 3, once" \
  test "$(said wlr-killed)|$(restarted wlr-killed > /dev/null && starts wlr-killed)" == "$(again_at wlr-killed 3)|1"
check "after try 3 of 3 the poll starts nothing, and the line is as today" test "$(said wlr-spent)|$(starts wlr-spent)" == "$(today wlr-spent)|0"
check "a failure outside the retry class starts nothing, and the line is as today" test "$(said wlr-out)|$(starts wlr-out)" == "$(today wlr-out)|0"
check "with no PR URL known, nothing is started and the exit finds the PR first, as today" test "$(said wlr-nourl)|$(starts wlr-nourl)" == \
  "no-review: wlr-nourl, exit: gh pr list -R ${ROOT}/svc.git --head story/wlr-nourl, then swarm.sh review-agent wlr-nourl <PR URL>, or the fallback reviewer|0"
check "two restarts killed before a line of their own: the poll stops at 3 in all, and the line is as today" \
  test "$(said wlr-twice)|$(starts wlr-twice)" == "$(today wlr-twice)|0"
check "a restart lock another poll holds: nothing is started, and the line is as today" \
  test "$(said wlr-locked)|$(starts wlr-locked)" == "$(today wlr-locked)|0"
check "a last restart whose command still runs: no next try, and the line is as today" \
  test "$(said wlr-running)|$(starts wlr-running)" == "$(today wlr-running)|0"
check "a try cut off mid-start starts no agent and names the lead's check" test "$(said wlr-mid)|$(starts wlr-mid)" == \
  "no-review: wlr-mid $(rurl wlr-mid) (try 2 of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds review-wlr-mid (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent wlr-mid $(rurl wlr-mid), or the fallback reviewer|0"
poll
check "a second poll starts nothing more, for any case" test "$(starts)|$(restarts)" == "3|7"
rm -rf "${P}/.swarm/briefs" "${P}/.swarm/reviews" "${P}/.swarm/agents.tsv" "${P}/.swarm/state"/wlr-* "${FX}/agents" "${B}/README.md" "${P}/docs/epics"

# --- no change: a short timeout.
fresh
start 3000
check "with no change it returns at its timeout" returned 50
check "at its timeout it exits 1 and prints exactly one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "events.tsv gains no line while it waits" test -z "$(events)"
check "the timeout: line is no queue item: not in seen, not logged" no_exit_lines

# --- a failed queue read: a copy of the plugin whose lead_queue prints a line, then fails with 7. The run
# ends on that poll with lead_queue's own status and one wait-failed: line on stdout, never as a timeout,
# and seen keeps the last good read, not the failed read's line.
QF="${ROOT}/plugin-qf"; mkdir -p "${QF}"
cp -R "${SWARM%/bin/swarm.sh}/bin" "${SWARM%/bin/swarm.sh}/.claude-plugin" "${QF}/"
printf '\nlead_queue() { echo "held: qf (a partial read)"; return 7; }\n' >> "${QF}/bin/lib/lifecycle.sh"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
t0=${SECONDS}
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
  bash "${QF}/bin/swarm.sh" wait --lead 20000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
check "a poll whose lead_queue fails ends the run on that poll, with lead_queue's status" test "$(rc)" == 7 -a $((SECONDS - t0)) -le 10
check "it prints one wait-failed: line on stdout, and nothing else there" test "$(out)" == "wait-failed: exit 7, exit: swarm.sh wait --lead"
check "seen keeps the last good read, without the failed read's line" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
check "the wait-failed: line is no queue item: not in seen, not logged" no_exit_lines

# --- a failed read inside the real lead_queue, no stub: each file below cannot be read, so a $(...) in it fails
# (a die, or awk's error), and the poll ends as above, with that read's status, never on a queue missing what
# it skipped.
# failed_nonzero — failed_with, for whatever non-zero status the run exited with: the failed read's own
# (state_value's die is 1, awk's open error 2), never a timeout's 1 with its line.
failed_nonzero() { [[ "$(rc)" =~ ^[1-9][0-9]*$ ]] && failed_with "$(rc)"; }
# unread <what> <file> — make <file> unreadable after a good first read, run wait --lead, and check the run.
unread() {
  lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
  chmod 000 "$2"
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    bash "${SWARM}" wait --lead 3000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
  chmod 644 "$2"
  check "$1: one wait-failed: line for its non-zero exit, no timeout: line" failed_nonzero
  check "$1: seen stays as the last good read left it" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
}
# A story's board-state file: protected_holds' awk fails on it, and so would held_for's read (state_value's die).
fresh; mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: ready\nstatus@base: ready\n' > "${P}/.swarm/board-state/stories/h"
unread "a story's board-state file it cannot read" "${P}/.swarm/board-state/stories/h"
check "its stderr names the file" grep -q '.swarm/board-state/stories/h' "${ROOT}/err"
rm -rf "${P}/.swarm/board-state"
# An epic's board-state file: protected_holds reads it first and fails the queue. waiting_on_user's fm read of the
# epic's status, later in lead_queue, also dies on it, but inside a $(...) whose failure lead_queue never sees.
fresh; mkdir -p "${P}/docs/epics" "${P}/.swarm/board-state/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf 'status: active\nstatus@base: active\n' > "${P}/.swarm/board-state/epics/e"
unread "an epic's board-state file it cannot read" "${P}/.swarm/board-state/epics/e"
rm -rf "${P}/.swarm/board-state" "${P}/docs/epics"
# A story file: only held_for's read fails on it (get_fm's awk; protected_holds reads no story file).
fresh; unread "a story file it cannot read" "${B}/h.md"
# A state file a merge's reconcile removes between protected_holds' list and its awk is gone, not unreadable: the
# poll reads the holds again and goes on. A poll's protected_holds reads with urls= empty are the heads pass's
# (lead_heads, every poll here) and then lead_queue's: the awk stub counts them in ${ROOT}/gonest/n and removes
# the file at the second, never at the heads pass's read of the hold URLs (urls=urls).
fresh; mkdir -p "${P}/.swarm/board-state/stories" "${ROOT}/gonest"; ST_H="${P}/.swarm/board-state/stories/h"
printf 'status: ready\nstatus@base: ready\n' > "${ST_H}"
printf '#!/bin/sh\nREAL="%s"; V="%s"; N="%s"\n' "$(command -v awk)" "${ST_H}" "${ROOT}/gonest/n" > "${ROOT}/gonest/awk"
cat >> "${ROOT}/gonest/awk" <<'STUB'
u=""; v=""
for a in "$@"; do [ "${a}" != "urls=" ] || u=1; [ "${a}" != "${V}" ] || v=1; done
if [ -n "${u}" ] && [ -n "${v}" ]; then
  echo x >> "${N}"
  [ "$(wc -l < "${N}")" -ne 2 ] || rm -f "${V}"
fi
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/gonest/awk"
lead 0; again
lead PATH="${ROOT}/gonest:${ROOT}/bin:${PATH}" 0
check "a state file gone at protected_holds' read: it went at lead_queue's read" test ! -e "${ST_H}" -a "$(wc -l < "${ROOT}/gonest/n" | tr -d ' ')" == 2
check "a state file gone at protected_holds' read: the poll goes on, with nothing new" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/.swarm/board-state" "${ROOT}/gonest"

# --- INT and HUP from outside end a run as a TERM does: one wait-failed: line, the signal's exit code, and no pid
# file left. Untrapped, bash 3.2 ran its EXIT trap with the wrong $?: an INT gave `wait-failed: exit 129` and exit
# 129, a HUP no line. A job a script starts with & ignores INT, which bash cannot then trap: perl puts both back
# to the default first.
for sig in INT:130 HUP:129; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 > "${ROOT}/out" 2>&1) 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} from outside ends the run within 5 s" returned 50
  check "it prints one wait-failed: exit ${sig#*:} line and exits ${sig#*:}" failed_with "${sig#*:}"
  check "it leaves no pid file after ${sig%:*}" test ! -e "${P}/.swarm/lead/pid"
done
# A closed terminal leaves the run no stdout, so its exit line cannot be written: the run still exits with the
# signal's code, never set -e's 1 for the failed write. HUP (lead_exit's wait-failed: line) and USR1 (lead_signal's
# replaced: line) each write one.
for sig in HUP:129 USR1:143; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 >&- 2> "${ROOT}/err") 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run with no stdout read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run with no stdout holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} to a run with no stdout ends it within 5 s" returned 50
  check "${sig%:*} to a run with no stdout still exits ${sig#*:}" test "$(rc)" == "${sig#*:}"
done

# --- a running conductor does not hide a new held story, and a poll asks herdr only for its agent list.
fresh
start 20000
held n cleared-on-error
check "with a conductor running, a new held story still wakes it" returned 25
check "it prints the new held story" test "$(out)" == "held: n (cleared-on-error)"
# wait --lead 0 reads the queue exactly once.
rm -f "${ROOT}/herdr.log"; again; lead 0; again; lead 0
check "one herdr agent list per poll, no per-pane read" test "$(cat "${ROOT}/herdr.log")" == "agent list"$'\n'"agent list"

# --- close still finds a story's pane by its tab record, with that slug in wait --lead's seen file.
printf 'w:c conduct-e\nw:n n\n' > "${P}/.swarm/state/tab-n"
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me bash "${SWARM}" close n > /dev/null 2>&1) || true
check "close on a slug wait --lead saw still closes its pane" grep -qx 'pane close w:n' "${ROOT}/herdr.log"
check "and leaves wait --lead's seen file as it was" grep -qx 'held: n (cleared-on-error)' "${P}/.swarm/lead/seen"
rm -f "${P}/.swarm/state/tab-n"

# --- stuck: a builder idle on findings told to it on an unchanged PR head.
# Story wl-stuck is building PR 9 (head H), its builder live in pane w:b; Claude Code lists its session
# idle. stuck <head> <first seen, minutes ago> <tell, minutes ago or -> sets the PR's head, the head wait
# --lead first saw and when, and the findings tell; poll [VAR=value]... reads the queue once, as a run
# with no seen file, and prints its stuck: lines.
SURL=https://github.com/o/r/pull/9
SLINE="stuck: wl-stuck ${SURL} (findings pending 60 min), exit: swarm.sh tell wl-stuck resume <file>"
mins() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 60 * shift))' "$1"; }
stuck() {
  printf '[{"url":"%s","headRefName":"story/wl-stuck","headRefOid":"%s","mergeable":"MERGEABLE","createdAt":"%s","statusCheckRollup":[]}]\n' \
    "${SURL}" "$1" "$(mins 600)" > "${FX}/prs.json"
  mkdir -p "${P}/.swarm/lead"; echo "wl-stuck ${H} $(( $(date +%s) - 60 * $2 )) -" > "${P}/.swarm/lead/pr-heads"
  rm -f "${P}/.swarm/events.tsv"
  [[ "$3" == - ]] || printf '%s\ttell:findings\twl-stuck\tw:r\tok\n' "$(mins "$3")" > "${P}/.swarm/events.tsv"
}
poll() { rm -f "${P}/.swarm/lead/seen"; again; lead "$@" CLAUDE_STUB_AGENTS="${FX}/claude.json" 0; grep '^stuck: ' "${ROOT}/out" || true; }
fresh "merge = human"
git -C "${P}" remote add origin https://github.com/o/r.git
item wl-stuck "kind: code" "status: ready" "touches: [s.sh]"
printf 'w:b wl-stuck\n' > "${P}/.swarm/state/wl-stuck"
printf '2026-10-01\tcode\twl-stuck\tclaude\tsonnet\thigh\ts-wl-stuck\n' > "${P}/.swarm/agents.tsv"
echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"wl-stuck","agent_status":"idle","pane_id":"w:b"}]}}' > "${FX}/agents"
echo '[{"sessionId":"s-wl-stuck","status":"idle"}]' > "${FX}/claude.json"
stuck "${H}" 90 61
check "an idle builder whose findings tell is past SWARM_STUCK_MINUTES on an unchanged head is stuck:" test "$(poll)" == "${SLINE}"
check "the line names N, the threshold, never the minutes elapsed" test "$(poll SWARM_STUCK_MINUTES=30)" == "${SLINE/pending 60 /pending 30 }"
first="$(poll)"; second="$(poll)"
check "two polls in a row print the same stuck: line text" test "${first}|${second}" == "${SLINE}|${SLINE}"
check "and the head's first sighting is kept, not reset" grep -q "^wl-stuck ${H} " "${P}/.swarm/lead/pr-heads"
stuck "${H}" 90 5
check "findings told 5 minutes ago on a head seen 90 minutes ago: no stuck: line" test -z "$(poll)"
stuck "${H}" 90 61
check "the same findings told 61 minutes ago: a stuck: line" test "$(poll)" == "${SLINE}"
stuck "${H2}" 90 61
check "a head that changed since the tell: no stuck: line" test -z "$(poll)"
check "and the new head is kept as first seen now" grep -q "^wl-stuck ${H2} " "${P}/.swarm/lead/pr-heads"
stuck "${H}" 90 -
check "no findings tell and no conflict: no stuck: line" test -z "$(poll)"
stuck "${H}" 90 61; printf '%s\tstory\twl-stuck\t-\tok\n' "$(mins 30)" >> "${P}/.swarm/events.tsv"
check "findings told to a build that has since been started again: no stuck: line" test -z "$(poll)"
# The builder declined every finding and the review passed on the same head: the PR waits on its merge.
stuck "${H}" 90 61; mkdir -p "${P}/.swarm/reviews"
printf 'head: %s\n\n## Findings\n\nnone\n' "${H}" > "${P}/.swarm/reviews/wl-stuck.md"
check "findings told on a head whose review has since passed: no stuck: line" test -z "$(poll)"
rm -f "${P}/.swarm/reviews/wl-stuck.md"
# GitHub reads mergeable UNKNOWN for a while: the same head keeps the line the lead saw, a new one drops it.
stuck "${H}" 90 61; poll > /dev/null
sed -i.bak 's/"MERGEABLE"/"UNKNOWN"/' "${FX}/prs.json"; again; lead CLAUDE_STUB_AGENTS="${FX}/claude.json" 0
check "an UNKNOWN mergeable on the same head keeps the stuck: line" grep -qxF "${SLINE}" "${P}/.swarm/lead/seen"
sed -i.bak "s/${H}/${H2}/" "${FX}/prs.json"; again; lead CLAUDE_STUB_AGENTS="${FX}/claude.json" 0
check "an UNKNOWN mergeable on a new head drops it" test -z "$(grep '^stuck: ' "${P}/.swarm/lead/seen")"
rm -f "${FX}/prs.json.bak"
stuck "${H}" 90 61
echo '[{"sessionId":"s-wl-stuck","status":"busy"}]' > "${FX}/claude.json"
check "a busy builder: no stuck: line" test -z "$(poll)"
echo '[{"sessionId":"s-wl-stuck","status":"idle"}]' > "${FX}/claude.json"
# A selected test run (make test, as select-tests.sh --run execs it) under the builder's pane shell, which is this shell.
bash -c 'exec -a make perl -e "sleep 600" test' & tpid=$!
printf '{"result":{"process_info":{"pane_id":"w:b","shell_pid":%s}}}\n' "$$" > "${FX}/pi"
check "a builder whose pane runs a test suite: no stuck: line" test -z "$(poll)"
kill "${tpid}" 2>/dev/null || true; wait "${tpid}" 2>/dev/null || true; tpid=""; rm -f "${FX}/pi"
mkdir -p "${CLAUDE_CONFIG_DIR}/projects/p"
# bg_launch <minutes ago> — the builder's transcript: one background task launched that long ago, with no end.
bg_launch() {
  printf '{"type":"user","timestamp":"%s","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"bx-1"}}\n' \
    "$(python3 -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 60 * int(sys.argv[1]))))' "$1")" \
    > "${CLAUDE_CONFIG_DIR}/projects/p/s-wl-stuck.jsonl"
}
bg_launch 0
check "a builder whose transcript has a live background task: no stuck: line" test -z "$(poll)"
# Past 3 times stall_minutes (30), a task with no end, as a shell hung for good (#891), hides nothing.
bg_launch 180
check "a background task launched 3 hours ago with no end: the stuck: line is back" test "$(poll)" == "${SLINE}"
rm -rf "${CLAUDE_CONFIG_DIR}/projects/p"
check "with the task gone, the line is back" test "$(poll)" == "${SLINE}"
rm -f "${FX}/agents" "${FX}/prs.json" "${FX}/claude.json" "${P}/.swarm/state/wl-stuck" "${P}/.swarm/agents.tsv"
git -C "${P}" remote remove origin

# --- Gone story case (#691): a story file a merge deletes during a poll, between the board's list and its
# read, prints no sed: or awk: line, and the poll's other lines are as before. The race happens every
# time: first on PATH, ${ROOT}/gone/<tool> is the real awk or sed, except that the first call naming
# ${B}/v.md deletes it. Each tool in turn, so the poll's first awk read of v (stories_fm) and its first
# sed read (fm) each meet a file that is gone.
mkdir -p "${ROOT}/gone"
for t in awk sed; do
  rm -f "${ROOT}/gone"/*
  printf '#!/bin/sh\nREAL="%s"; V="%s"\n' "$(command -v "${t}")" "${B}/v.md" > "${ROOT}/gone/${t}"
  cat >> "${ROOT}/gone/${t}" <<'STUB'
for a in "$@"; do [ "${a}" != "${V}" ] || rm -f "${V}"; done
exec "${REAL}" "$@"
STUB
  chmod +x "${ROOT}/gone/${t}"
  fresh; lead 0   # a first run only records what it saw
  again; held y paused; item v "kind: code" "status: ready"
  lead PATH="${ROOT}/gone:${ROOT}/bin:${PATH}" 0
  check "a story gone at the poll's first ${t} read of it: it went" test ! -e "${B}/v.md"
  check "a story gone at the poll's first ${t} read of it: no sed: or awk: line" test -z "$(grep -E '(sed|awk):' "${ROOT}/out")"
  check "a story gone at the poll's first ${t} read of it: its other lines as before" test "$(out)|$(rc)" == "held: y (paused)|0"
done
# A story made unreadable at that first awk read (lead_queue's held_for read) is not gone: that poll names it in
# awk's error, whose wording differs between awks, and ends the run with that read's status, as any failed read
# inside lead_queue does, leaving seen as the last good read left it.
rm -f "${ROOT}/gone"/*
printf '#!/bin/sh\nREAL="%s"; V="%s"\n' "$(command -v awk)" "${B}/v.md" > "${ROOT}/gone/awk"
cat >> "${ROOT}/gone/awk" <<'STUB'
for a in "$@"; do [ "${a}" != "${V}" ] || chmod 000 "${V}"; done
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/gone/awk"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again; held y paused; item v "kind: code" "status: ready"
lead PATH="${ROOT}/gone:${ROOT}/bin:${PATH}" 0
check "a story made unreadable during a poll: that poll names it" grep -qF "${B}/v.md" "${ROOT}/out"
check "a story made unreadable during a poll: one wait-failed: line for its non-zero exit" failed_nonzero
check "a story made unreadable during a poll: seen stays as the last good read left it" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
chmod 644 "${B}/v.md"
rm -rf "${ROOT}/gone"

# --- main-red cases: each heads pass reads every base's head and its CI (lead_bases), and each poll prints one
# main-red: line per red base, from events.tsv or else from what the pass wrote (main_red_lines). The project's
# origin is o/r here, whose default branch is main. A swarm.sh merge of a PR in o/r runs throughout (the ps
# fixture), so no fix-main run starts (main_red_fix), except where a case takes it away.
B1=3333333333333333333333333333333333333333; B2=4444444444444444444444444444444444444444; B3=5555555555555555555555555555555555555555
git -C "${P}" remote add origin https://github.com/o/r.git
# merging <owner/repo> — ps lists a swarm.sh merge of PR 9 in <owner/repo>.
merging() { printf '99999 bash /x/bin/swarm.sh merge --head %s https://github.com/%s/pull/9\n' "${H}" "$1" > "${FX}/ps"; }
# based [config line]... — fresh, main the default branch, no branch on GitHub yet, no build of a fix, and a
# merge into o/r running.
based() { fresh "$@"; rm -f "${FX}"/base.* "${FX}"/*.status "${FX}/repo.fail" "${FX}/rules"; rm -rf "${ROOT}/proj-wt"; echo main > "${FX}/default"; merging o/r; }
# red_line <sha> <base> [exit] — the main-red: line for <sha> on <base> of o/r with test failed, its exit by
# default the one a red head gets while a fix-main run would write its story.
red_line() { echo "main-red: ${1:0:7} o/r $2 (test (failure)), exit: ${3:-wait for fix-main-${1:0:7}, which a fix-main run is writing and next then names first}"; }
# red_out — the main-red: lines the run printed; red_seen — those in the queue the last poll saved.
red_out() { grep '^main-red: ' "${ROOT}/out" || true; }
red_seen() { grep '^main-red: ' "${P}/.swarm/lead/seen" || true; }
# no_red_line — no main-red: line in the queue the last poll saved.
no_red_line() { ! grep -q '^main-red: ' "${P}/.swarm/lead/seen"; }
# status_only <state> <sha> — <sha>'s CI is one commit status, ci, in <state>, and no check run.
status_only() {
  echo '{"total_count":0,"check_runs":[]}' > "${FX}/$2.checks"
  printf '{"total_count":1,"statuses":[{"context":"ci","state":"%s","target_url":"u"}]}\n' "$1" > "${FX}/$2.status"
}
# test_and_build <sha> <status> [conclusion] — <sha>'s two check runs: test failed, and build in <status>.
test_and_build() {
  local c=null; [[ -z "${3:-}" ]] || c="\"$3\""
  printf '{"total_count":2,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"u"},{"name":"build","status":"%s","conclusion":%s,"html_url":"u"}]}\n' \
    "$2" "${c}" > "${FX}/$1.checks"
}
# test_and_opt <sha> — <sha>'s two check runs, both finished: test passed, and opt failed.
test_and_opt() {
  printf '{"total_count":2,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"},{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}]}\n' > "${FX}/$1.checks"
}
# woken <sha> — the lead-woken lines events.tsv holds for <sha>'s main-red: line.
woken() { grep -c "^lead-woken ${1:0:7}$" <<< "$(events)" || true; }
# logged_red <sha> [base] — the main-red line fix_main writes for a red at <sha> on o/r <base> (main) with test failed.
logged_red() { printf '%s\tmain-red\t%s\t-\to/r %s test (failure)\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${2:-main}" >> "${P}/.swarm/events.tsv"; }
# red_run <sha> — <sha>'s one check run, test, failed in Actions run 99.
red_run() {
  printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"%s"}]}\n' \
    https://github.com/o/r/actions/runs/99/job/1 > "${FX}/$1.checks"
}
# fix_runs <sha> — how many runs wait --lead started for <sha>, from their log.
fix_runs() { local n; n="$(grep -c '^run ' "${P}/.swarm/lead/fix-main-${1:0:7}.log" 2>/dev/null)" || true; echo "${n:-0}"; }
# fix_pid <sha> — the pid of <sha>'s last run, as wait --lead wrote it.
fix_pid() { awk -v s="$1" '$3 == s { print $6 }' "${P}/.swarm/lead/fixes" 2>/dev/null; }
# fix_done <sha> — true once <sha>'s last run has exited; false when it has not within 60 s, or there is none.
fix_done() {
  local i p
  p="$(fix_pid "$1")"; [[ "${p}" =~ ^[0-9]+$ ]] || return 1
  for ((i = 0; i < 600; i++)); do kill -0 "${p}" 2>/dev/null || return 0; sleep 0.1; done
  return 1
}
# fix_kill <sha> — KILL <sha>'s last run with its session, and see it gone.
fix_kill() {
  local p
  p="$(fix_pid "$1")"; [[ ! "${p}" =~ ^[0-9]+$ ]] || kill -KILL -- "-${p}" "${p}" 2>/dev/null || true
  must "the run was killed" fix_done "$1"
}
# one_of <value> <a> <b> — <value> is <a> or <b>.
one_of() { [[ "$1" == "$2" || "$1" == "$3" ]]; }
# main_reds <sha> — how many main-red lines events.tsv holds for <sha>.
main_reds() { awk -F'\t' -v s="$1" '$2 == "main-red" && $3 == s' "${P}/.swarm/events.tsv" 2>/dev/null | wc -l | tr -d ' '; }
F="${B}/fix-main-${B1:0:7}.md"

based; echo "${B1}" > "${FX}/base.main"; checks pending "${B1}"
lead 0
check "a base head whose CI is pending prints no main-red: line" test "$(out)|$(rc)" == "|1"
check "the heads pass read the default branch's head" grep -qxF "api --jq .sha repos/o/r/commits/main" "${ROOT}/gh.log"
again; test_and_build "${B1}" in_progress; lead 0
check "once its CI concludes red, the next poll prints one main-red: line naming the red check alone" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"
check "it logs lead-woken for that line" test "$(woken "${B1}")" == 1
again; test_and_build "${B1}" completed failure; lead 0
check "a red head whose other check fails later wakes no one a second time" test "$(out)|$(rc)|$(woken "${B1}")" == "|1|1"
# A run whose gh repo view fails cannot name the project's repo: the red the last pass found stands.
again; touch "${FX}/repo.fail"; lead 0; rm -f "${FX}/repo.fail"
check "a run that cannot name the repo keeps the red the last pass found, and wakes no one" \
  test "$(out)|$(rc)|$(grep -c '^main-red: ' "${P}/.swarm/lead/seen")" == "|1|1"
again; checks success "${B1}"; lead 0
check "a red the read found goes once a rerun turns the same head green" no_red_line

# The base moves to a head whose CI cannot be read (an answer that is not JSON): the red stands until it is.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"; lead 0
again; echo "${B2}" > "${FX}/base.main"; echo nope > "${FX}/${B2}.checks"; lead 0
check "a red the read found stays while the base's new head's CI cannot be read" \
  test "$(out)|$(rc)|$(red_seen)" == "|1|$(red_line "${B1}" main)"
again; checks success "${B2}"; lead 0
check "and goes once that head's CI is read green" no_red_line

based; echo "${B2}" > "${FX}/base.main"; checks success "${B2}"
lead 0
check "a green base head prints no main-red: line" test "$(out)|$(rc)" == "|1"
again; checks failure "${B2}"; lead 0
check "a head read green that a rerun turns red prints main-red: on the next poll" test "$(out)|$(rc)" == "$(red_line "${B2}" main)|0"

# A green head whose rerun is still running when the 2-hour recheck window ends: the rerun is read until it
# concludes. The window's end is the line's epoch set back, in the file the pass wrote.
based; echo "${B1}" > "${FX}/base.main"; checks success "${B1}"; lead 0
again; checks pending "${B1}"; lead 0
sed -i.bak -E 's/ [0-9]+$/ 1/' "${P}/.swarm/lead/bases" && rm -f "${P}/.swarm/lead/bases.bak"
again; checks failure "${B1}"; lead 0
check "a rerun under way on a green head is read past the recheck window: its red prints main-red:" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"

# A red main a merge logged (fix_main's main-red line and story): the exit follows the story, a later red
# head on the base adds no line, and once the base's head goes green, with no main-green written by anyone
# else, the read clears it.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
lead 0
check "a red main merge logged prints one main-red: line naming its fix-main story" \
  test "$(out)|$(rc)" == "$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names first")|0"
again; mkdir -p "${ROOT}/proj-wt/fix-main-${B1:0:7}"; lead 0
check "once the fix-main story's build has begun, its exit is to wait for that build's merge" \
  test "$(red_out)" == "$(red_line "${B1}" main "wait for fix-main-${B1:0:7}, whose build has started, to merge")"
again; rm -rf "${ROOT}/proj-wt"; item "fix-main-${B1:0:7}" "kind: code" "status: review" "touches: [.]"; lead 0
check "a fix-main story in review keeps the exit to wait for its merge" \
  test "$(red_seen)" == "$(red_line "${B1}" main "wait for fix-main-${B1:0:7}, whose build has started, to merge")"
again; held "fix-main-${B1:0:7}" "runner down"; lead 0
check "a held fix-main story's exit sends the lead to its held: line" \
  test "$(red_out)" == "$(red_line "${B1}" main "fix-main-${B1:0:7} waits on the lead: handle its held: or escalated: line")"
again; echo "${B2}" > "${FX}/base.main"; checks failure "${B2}"; lead 0
check "a second red head on a base with a logged red adds no line of its own" \
  test "$(out)|$(rc)|$(grep -c '^main-red: ' "${P}/.swarm/lead/seen")" == "|1|1"
again; echo "${B3}" > "${FX}/base.main"; checks success "${B3}"; lead 0
check "once the base's head reads green, the read logs main-green for that red" \
  grep -qx "main-green ${B3} o/r main ${B1}" <<< "$(awk -F'\t' '{ print $2, $3, $5 }' "${P}/.swarm/events.tsv" | no_version)"
check "and the line is gone from the queue" no_red_line
check "the red's unstarted fix-main story is retired" test ! -e "${B}/fix-main-${B1:0:7}.md"

# Two logged reds, on main and dev, each with a buildable fix-main story: next names the newest (main_red), and
# the older red's exit says so.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"; echo "${B2}" > "${FX}/base.dev"; checks failure "${B2}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
item "fix-main-${B2:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B2}" dev
lead 0
check "with two buildable fix-main stories, the newest red's exit is the one next names first" \
  grep -qxF "$(red_line "${B2}" dev "build fix-main-${B2:0:7}, which next names first")" "${ROOT}/out"
check "and the older red's exit names the story next names before it" \
  grep -qxF "$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names after fix-main-${B2:0:7}")" "${ROOT}/out"

# A base that requires its test check, with a logged red: a later head whose test passes while an optional check
# fails shows the red fixed, as ci_gate fixed judges it for reconcile, so the pass clears it; that poll prints the
# head's own line for the optional check, which no story covers.
based; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
item "fix-main-${B1:0:7}" "kind: code" "status: ready" "touches: [.]"; logged_red "${B1}"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
lead 0
# With no merge running, that poll starts a fix-main run for the head, which finds it red only on the optional
# check, as ci_gate fixed reads it, so it writes no story, and no run starts for it again.
again; echo "${B2}" > "${FX}/base.main"; test_and_opt "${B2}"; rm -f "${FX:?}/ps"; lead 0
check "a head red only on a check the base does not require clears the logged red, as reconcile does" \
  grep -qx "main-green ${B2} o/r main ${B1}" <<< "$(awk -F'\t' '{ print $2, $3, $5 }' "${P}/.swarm/events.tsv" | no_version)"
check "and the red's unstarted fix-main story is retired by that pass" test ! -e "${B}/fix-main-${B1:0:7}.md"
check "the fix-main run for the optional check's red ends" fix_done "${B2}"
check "having written no story" test ! -e "${B}/fix-main-${B2:0:7}.md"
check "its log says the base does not require that check" \
  grep -qx "not required: CI on main at ${B2:0:7} is red only on checks main does not require; no fix-main story written" \
  "${P}/.swarm/lead/fix-main-${B2:0:7}.log"
again; lead 0
check "then the head's own main-red: line for the optional check has the by-hand exit" \
  test "$(red_seen)" == "main-red: ${B2:0:7} o/r main (opt (failure)), exit: fix main by hand, as no fix-main story covers it yet"
check "and no other run starts for that head" test "$(fix_runs "${B2}")" == 1

# An optional check failed while the check the base requires still runs: whether the red is one the base
# requires is not known yet, so the run writes nothing, its log ends stale:, and it counts as no run.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
printf '{"total_count":2,"check_runs":[%s,%s]}\n' '{"name":"test","status":"in_progress","conclusion":null,"html_url":"u"}' \
  '{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}' > "${FX}/${B1}.checks"
lead 0
check "with the required check still running, the run for the optional check's red ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "and logged no main-red" test "$(main_reds "${B1}")" == 0
check "its log ends stale:, as the required check has not finished" test "$(tail -n 1 "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == \
  "stale: CI on main at ${B1:0:7} has a check main requires still running; no fix-main story written"
# The next heads pass's file must be newer than the log, and bash 3.2's -nt compares whole seconds.
sleep 1; again; lead 0
check "it counts as no run: the next heads pass's run is run 1 again" \
  test "$(grep -c '^run 1 of 2,' "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == 2
must "that run ends too" fix_done "${B1}"

# A required check failed while another required check has no run yet: the red is one the base requires, so the
# run writes the story, though fixed still waits on the absent check.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"build"}]}}]' > "${FX}/rules"
lead 0
check "a required check red and another with no run: the run ends" fix_done "${B1}"
check "having written the story" test -f "${F}"
check "and logged one main-red" test "$(main_reds "${B1}")" == 1

# A required check that never reports on the base, and only an optional check red: each run ends absent:, which
# counts, so after LEAD_FIX_TRIES runs, a heads pass apart, the line is the lead's check, never an endless wait.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
printf '{"total_count":1,"check_runs":[{"name":"opt","status":"completed","conclusion":"failure","html_url":"u"}]}\n' > "${FX}/${B1}.checks"
lead 0
check "a required check with no run and only an optional one red: the run ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "its log ends absent:, naming the required check" test "$(tail -n 1 "${P}/.swarm/lead/fix-main-${B1:0:7}.log")" == \
  "absent: CI on main at ${B1:0:7} has no run yet of test, which main requires, and no check it requires has failed; no fix-main story written"
# Each next run waits for a heads pass newer than the log, and bash 3.2's -nt compares whole seconds.
sleep 1; again; lead 0
check "the next heads pass starts the second run" test "$(fix_runs "${B1}")" == 2
must "the second run ends" fix_done "${B1}"
sleep 1; again; lead 0
check "after LEAD_FIX_TRIES absent: runs the line is the lead's check, not a wait" test "$(red_seen)" == \
  "main-red: ${B1:0:7} o/r main (opt (failure)), exit: read .swarm/lead/fix-main-${B1:0:7}.log, as no run wrote fix-main-${B1:0:7}, then fix main by hand"
check "and no third run starts" test "$(fix_runs "${B1}")" == 2

# A base whose CI posts only commit statuses: no check run is needed for its head to read green.
based; echo "${B1}" > "${FX}/base.main"; status_only failure "${B1}"
lead 0
check "a base whose only CI is a failed commit status prints main-red:" test "$(out)|$(rc)" == \
  "main-red: ${B1:0:7} o/r main (ci (failure)), exit: wait for fix-main-${B1:0:7}, which a fix-main run is writing and next then names first|0"
again; status_only success "${B1}"; lead 0
check "once a rerun passes that status, with no check run, the line goes" no_red_line

based "base_branches = dev main"; echo "${B1}" > "${FX}/base.main"; echo "${B2}" > "${FX}/base.dev"
checks success "${B1}"; checks failure "${B2}"
lead 0
check "with base_branches = dev main, it reads dev, red here" test "$(out)|$(rc)" == "$(red_line "${B2}" dev)|0"
check "and reads neither the default branch nor main" bash -c "! grep -qE 'default_branch|commits/main' '${ROOT}/gh.log'"
# The default branch is trunk here, so a read of main can only come from base_branches.
based "base_branches = dev main"; echo trunk > "${FX}/default"; echo "${B1}" > "${FX}/base.main"; checks failure "${B1}"
lead 0
check "with no dev on GitHub, it reads main, the next base_branches entry" test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"

# The configured base changes to one GitHub lacks: the repo's lines stand, and the branch it had is not read,
# so a red there now is no alert.
based "base_branches = dev"; echo "${B1}" > "${FX}/base.dev"; checks success "${B1}"; lead 0
again; echo 'base_branches = main' > "${P}/.claude/swarm/config"; checks failure "${B1}"; lead 0
check "a base it cannot tell is not read on the branch it had: a red there now prints nothing" test "$(out)|$(rc)" == "|1"
check "and that branch's head was read once, in the run that had it as the base" test "$(grep -c 'commits/dev' "${ROOT}/gh.log")" == 1

# Reads that keep failing warn once on stderr, at SWARM_LEAD_PRS_WARN_AFTER heads passes in a row.
based; lead 0   # main has no head on GitHub: the head read fails
check "one failed base read under SWARM_LEAD_PRS_WARN_AFTER's default of 3 warns nothing" bash -c "! grep -q '^warning: ' '${ROOT}/out'"
again; lead SWARM_LEAD_PRS_WARN_AFTER=1 0
check "a base head it cannot read warns at SWARM_LEAD_PRS_WARN_AFTER failed passes" \
  grep -qF "warning: wait --lead could not read CI on main of o/r on 1 heads passes in a row" "${ROOT}/out"
again; rm -f "${FX}/default"; lead SWARM_LEAD_PRS_WARN_AFTER=1 0
check "a base it cannot tell warns the same way" grep -qF "warning: wait --lead could not tell the base of o/r on 1 heads passes in a row" "${ROOT}/out"

based; echo "${B1}" > "${FX}/base.main"; checks pending "${B1}"
lead SWARM_LEAD_HEADS_EVERY=30 4000
check "the polls between heads passes read no base head" test "$(grep -c 'commits/main' "${ROOT}/gh.log")" == 1

# --- main-red fix cases: each poll starts swarm.sh _fix-main, detached, for a red base head that no main-red
# covers (main_red_fix), and the run writes the fix-main story (main_red_run, fix_main).

based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
built="$(red_line "${B1}" main "build fix-main-${B1:0:7}, which next names first")"
lead 0
# A run that writes the story before the poll reads the board gives the build exit at once.
check "a red head no main-red covers prints main-red:, waiting on its story or naming it" \
  one_of "$(out)|$(rc)" "$(red_line "${B1}" main)|0" "${built}|0"
check "the poll started one _fix-main run" test "$(fix_runs "${B1}")" == 1
check "the run ends" fix_done "${B1}"
check "the run wrote fix-main-<sha>" test -f "${F}"
check "and logged one main-red for that head" test "$(main_reds "${B1}")" == 1
check "the story names the failed check" grep -qx 'red: test (failure)' "${F}"
check "and its Actions run" grep -qF 'The failed runs: https://github.com/o/r/actions/runs/99.' "${F}"
# shellcheck disable=SC2016 # the backticks are the story's own
check "and says no swarm.sh merge wrote a fix for the red" grep -qF 'no `swarm.sh merge` wrote a fix-main story for' "${F}"
check "it is the project's own repo's story, with no repo: line" bash -c "! grep -q '^repo:' '${F}'"
again; lead 0
check "the next poll's one main-red: line names the story as the exit" \
  test "$(grep '^main-red: ' "${P}/.swarm/lead/seen")" == "${built}"
check "and starts no second run" test "$(fix_runs "${B1}")" == 1
check "and logs no second main-red" test "$(main_reds "${B1}")" == 1

# One check failed and another still runs: the story and main-red name the failed one alone, so a green
# base clears the red without waiting for a passed run of a check that never went red.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"
printf '{"total_count":2,"check_runs":[%s,%s]}\n' \
  '{"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/99/job/1"}' \
  '{"name":"build","status":"in_progress","conclusion":null,"html_url":"u"}' > "${FX}/${B1}.checks"
lead 0
check "with a check still running, the run ends" fix_done "${B1}"
check "its story's red: line names only the failed check" grep -qx 'red: test (failure)' "${F}"
check "and so does its main-red" \
  test "$(awk -F'\t' -v s="${B1}" '$2 == "main-red" && $3 == s { print $5 }' "${P}/.swarm/events.tsv" | no_version)" == "o/r main test (failure)"

based; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
lead 0
check "with a swarm.sh merge into o/r running, the line waits on the story" test "$(out)|$(rc)" == "$(red_line "${B1}" main)|0"
check "and no run starts" test "$(fix_runs "${B1}")" == 0
merging o/rx; again; lead 0
check "a merge into another repo, o/rx, holds no run back" test "$(fix_runs "${B1}")" == 1
check "and that run ends" fix_done "${B1}"
check "having written the story" test -f "${F}"

# fix_main's lock is held, so a run waits on it and writes nothing before it is killed.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
mkdir -p "${P}/.swarm/fix-main.o-r-main.lock"
lead SWARM_LOCK_WAIT=60 0
check "a run starts" test "$(fix_runs "${B1}")" == 1
again; lead SWARM_LOCK_WAIT=60 0
check "a poll while it runs starts no second run" test "$(fix_runs "${B1}")" == 1
fix_kill "${B1}"
check "killed before it writes, it leaves no story" test ! -e "${F}"
again; lead SWARM_LOCK_WAIT=60 0
check "the next poll starts the run again" test "$(fix_runs "${B1}")" == 2
check "and the line, unchanged, wakes no one" test "$(out)|$(rc)" == "|1"
check "the log says the killed run failed" grep -qx 'wait --lead: run 1 of 2 ended with no main-red logged: it failed' \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
fix_kill "${B1}"
again; lead 0
check "after two failed runs the line names the lead's check" test "$(out)|$(rc)" == \
  "$(red_line "${B1}" main "read .swarm/lead/fix-main-${B1:0:7}.log, as no run wrote fix-main-${B1:0:7}, then fix main by hand")|0"
check "and no third run starts" test "$(fix_runs "${B1}")" == 2
check "the log says the second run failed too" grep -qx 'wait --lead: run 2 of 2 ended with no main-red logged: it failed' \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
rmdir "${P}/.swarm/fix-main.o-r-main.lock"

# A merge's fix_main logs the red while a run waits on the lock: once it has the lock, the run writes nothing.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"
mkdir -p "${P}/.swarm/fix-main.o-r-main.lock"
lead SWARM_LOCK_WAIT=60 0
printf '%s\tmain-red\t%s\t-\to/r main test (failure)\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "${B1}" >> "${P}/.swarm/events.tsv"
rmdir "${P}/.swarm/fix-main.o-r-main.lock"
check "a run whose red a merge logged while it waited ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "and no second main-red" test "$(main_reds "${B1}")" == 1

# The base moved after the pass read it: the run writes nothing, and the polls before the next heads pass
# start no other run and count no failure.
based; rm -f "${FX:?}/ps"; echo "${B1}" > "${FX}/base.main"; red_run "${B1}"; echo "${B2}" > "${FX}/base.main.run"
# Seen already, so the run's polls go on: its first read wakes no one.
mkdir -p "${P}/.swarm/lead"; printf '%s\n' "held: h (paused)" "$(red_line "${B1}" main)" > "${P}/.swarm/lead/seen"
start SWARM_LEAD_HEADS_EVERY=3600 120000
check "a run that finds the base moved since the pass ends" fix_done "${B1}"
check "having written no story" test ! -e "${F}"
check "its log says why" grep -qx "stale: main is at ${B2:0:7} now, not ${B1:0:7}; no fix-main story written" \
  "${P}/.swarm/lead/fix-main-${B1:0:7}.log"
s="$(seen_id)"; must "a poll read after the run" first_read "${s}"; s="$(seen_id)"; must "and another" first_read "${s}"
check "the polls before the next heads pass start no second run" test "$(fix_runs "${B1}")" == 1
check "nor name the lead's check" bash -c "! grep -q '^main-red: .*, exit: read ' '${P}/.swarm/lead/seen'"
stop
git -C "${P}" remote remove origin; rm -f "${FX}"/base.* "${FX}/default" "${FX}"/*.status

# --- a merge reads at once (#755). A merge line new in events.tsv runs the heads pass on the next poll, however
# long until the next one is due, and a story whose every PR merged since its build last started names no line,
# whatever the line, while its file waits for reconcile. ev <command> <target> [outcome] appends an events.tsv
# line now; prs_calls counts the heads pass's reads of the open PRs; unseen <slug> is true when the queue the
# last poll saved names no line for <slug>.
ev() { printf '%s\t%s\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2" "${3:-ok}" >> "${P}/.swarm/events.tsv"; }
prs_calls() { grep -c '^pr list ' "${ROOT}/gh.log" 2>/dev/null || true; }
unseen() { ! awk -v s="$1" '{ sub(/^[^:]*: /, ""); sub(/[, ].*/, "") } $0 == s { f = 1 } END { exit !f }' "${P}/.swarm/lead/seen"; }
fresh "merge = agent"
git -C "${P}" remote add origin https://github.com/o/r.git
item wlm-c "kind: code" "status: review" "prs: ${URL}"
CLINE="conflict: wlm-c ${URL}, exit: tell its builder to merge the base in"
printf '[{"url":"%s","headRefName":"story/wlm-c","headRefOid":"%s","mergeable":"CONFLICTING","createdAt":"2026-10-01T00:00:00Z","statusCheckRollup":[]}]\n' \
  "${URL}" "${H}" > "${FX}/prs.json"
lead 0
check "a story PR that conflicts with its base prints its conflict: line" test "$(out)|$(rc)" == "${CLINE}|0"
again; start SWARM_LEAD_HEADS_EVERY=300 900000   # long: stop ends it, and a loaded runner polls slowly
n=$(prs_calls); g=$(grep -c '' "${ROOT}/gh.log")
s="$(seen_id)"; must "a poll ended" first_read "${s}"; s="$(seen_id)"; must "a poll ended" first_read "${s}"
check "with no merge event, the polls after the heads pass make no gh call" test "$(grep -c '' "${ROOT}/gh.log")" == "${g}"
# GitHub lists the PR no more: it merged.
echo '[]' > "${FX}/prs.json"; ev merge "${URL}"
s="$(seen_id)"; must "a poll ended" first_read "${s}"; s="$(seen_id)"; must "a poll ended" first_read "${s}"
check "a merge <PR URL> ok event runs one heads pass on the next poll, not 300 s later" test "$(prs_calls)" == "$((n + 1))"
check "and the queue drops the PR's conflict: line" unseen wlm-c
check "a line that goes wakes no one" test ! -e "${ROOT}/rc"
stop
git -C "${P}" remote remove origin; rm -f "${FX}/prs.json"

# The #755 case: a story in review under merge = agent, its review passed, its builder and review panes gone.
U2=https://github.com/wlm-owner/wlm-repo/pull/51; U3=https://github.com/wlm-owner/wlm-repo/pull/52
fresh "merge = agent"
item wlm-r "kind: code" "status: review" "prs: ${U2}"
mkdir -p "${ROOT}/proj-wt/wlm-r" "${P}/.swarm/reviews"
printf '2026-10-01\tcode\twlm-r\tclaude\tsonnet\thigh\ts-wlm-r\n' > "${P}/.swarm/agents.tsv"
printf 'head: %s\n\n## Findings\n\nNone.\n' "${H}" > "${P}/.swarm/reviews/wlm-r.md"
ev story wlm-r; ev review-agent wlm-r; ev close review-wlm-r
RLINE="no-agent: wlm-r, exit: swarm.sh merge --head ${H} ${U2}"
lead 0
check "with no merge event, a merged story's no-agent: line still prints" test "$(out)|$(rc)" == "${RLINE}|0"
# Exact slug match: a merge of another slug that starts or contains this one is not this story's.
ev merge wlm; ev merge wlm-r-2; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a merge of a slug that only shares a prefix hides nothing" test "$(out)|$(rc)" == "${RLINE}|0"
ev merge wlm-r; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "with a merge <slug> ok event, it prints no no-agent: line" test "$(out)|$(rc)" == "|1"
check "and the queue it saves names no line for the story" unseen wlm-r
ev story wlm-r; ev close wlm-r; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a build started after the merge brings the line back" test "$(out)|$(rc)" == "${RLINE}|0"
ev merge wlm-r "merged elsewhere"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a merge <slug> merged elsewhere event drops it as ok does" test "$(out)|$(rc)" == "|1"

# Two PRs: one merged, one still open. The open one keeps the story's line, until it merges too. swarm.sh merge
# logs a story PR's merge under the slug, which does not say which PR merged; a URL names the PR.
item wlm-p "kind: code" "status: review" "prs: [${U2},${U3}]"; rm -f "${B}/wlm-r.md"
mkdir -p "${ROOT}/proj-wt/wlm-p"; printf '2026-10-01\tcode\twlm-p\tclaude\tsonnet\thigh\ts-wlm-p\n' >> "${P}/.swarm/agents.tsv"
ev story wlm-p; ev review-agent wlm-p; ev close review-wlm-p; ev merge wlm-p
PLINE="no-agent: wlm-p, exit: swarm.sh review-agent wlm-p ${U2}, then swarm.sh review-agent wlm-p ${U3}"
rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "one PR of two merged, logged under the slug: the story keeps its line for the open one" test "$(out)|$(rc)" == "${PLINE}|0"
ev merge "${U2}"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "one PR of two merged, logged under its URL: the story keeps its line too" test "$(out)|$(rc)" == "${PLINE}|0"
ev merge "${U3}" "merged elsewhere"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "the other merged elsewhere, under its URL: the story names no line" test "$(out)|$(rc)" == "|1"
rm -rf "${ROOT}/proj-wt" "${P}/.swarm/reviews" "${P}/.swarm/agents.tsv"

# A merge the user made on GitHub, with no event: the heads pass reads the PR as MERGED.
fresh "merge = human"; item wlm-h "kind: code" "status: review" "prs: ${URL}"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
lead 0
check "a story in review with a green head prints its merge: line" test "$(out)|$(rc)" == "merge: wlm-h ${URL}|0"
echo "${H} MERGED" > "${FX}/head.7"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"; again; lead 0
check "a PR the heads pass reads as MERGED, with no merge event, drops it" test "$(out)|$(rc)" == "|1"
check "and the queue it saves names no line for the story" unseen wlm-h
rm -f "${FX}/head.7"


# --- a line that says an agent is missing is read against herdr once more before it prints (line_holds).
# Each producer reads the poll's first list, and the agent can start after it: a builder working while
# idle: said it had no build, a review agent reviewing while no-review: said it was gone. Each kind gets
# a second list that shows its agent, then a later poll whose two lists both lack it; then two lists that
# both lack it from the start; then a second read that fails. lists counts herdr's agent lists in the
# run's log.
lists() { grep -c '^agent list$' "${ROOT}/herdr.log" 2>/dev/null || true; }
# firstlist — herdr's list shows conduct-e alone, with no second list queued.
firstlist() { rm -f "${FX}/agents.then"; live; }
# relist <name>... — the poll's first list shows conduct-e alone, its second also each <name> (live).
relist() { live "$@"; mv "${FX}/agents" "${FX}/agents.then"; firstagents; }
# firstagents — herdr's next list shows conduct-e alone, leaving the panes .swarm/state records.
firstagents() { echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' > "${FX}/agents"; }
# recheck_case <kind> — a fresh board whose poll makes one line of <kind> (RC_LINE), with a seen file that
# holds h, so the line prints whatever its kind: review (no-review: wl-granted), agent (no-agent:
# wl-quiet), idle (idle: wl-idle is ready with no build).
recheck_case() {
  case "$1" in
    review) fresh "merge = human"; granted "[merge]"
            RC_LINE="no-review: wl-granted ${GURL}, exit: swarm.sh review-agent wl-granted ${GURL}, or the fallback reviewer" ;;
    agent) fresh
           item wl-quiet "kind: code" "status: ready" "touches: [c.sh]"
           mkdir -p "${ROOT}/proj-wt/wl-quiet"; printf '2026-10-01\tcode\twl-quiet\tclaude\tsonnet\thigh\ts-wl-quiet\n' > "${P}/.swarm/agents.tsv"
           printf '%s\tstory\twl-quiet\t-\tok\n%s\tclose\twl-quiet\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${P}/.swarm/events.tsv"
           RC_LINE="no-agent: wl-quiet, exit: swarm.sh restart wl-quiet, or swarm.sh hold wl-quiet <reason>" ;;
    idle) fresh
          item wl-idle "kind: code" "status: ready" "touches: [wl-idle.sh]"; touch -t 202001010000 "${B}/wl-idle.md"
          RC_LINE="idle: wl-idle is ready with no build, exit: swarm.sh story --strict wl-idle" ;;
  esac
  mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
}
# recheck_end — remove what recheck_case made beyond fresh's board.
recheck_end() { rm -rf "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs" "${ROOT}/proj-wt" "${P}/.swarm/agents.tsv"; }
# saved — true when the seen file the poll wrote holds RC_LINE.
saved() { grep -qxF "${RC_LINE}" "${P}/.swarm/lead/seen"; }
# kind | the agent the second read lists | what that agent is to the line
for rc in "review review-wl-granted its-review-agent" "agent wl-quiet its-builder" "agent review-wl-quiet its-review-agent-alone" "idle wl-idle its-builder"; do
  read -r kind who what <<< "${rc}"
  recheck_case "${kind}"; relist "${who}"; lead 0
  check "${kind}: a second list that shows ${what} (${who}) prints no line" test "$(out)|$(rc)" == "|1"
  check "${kind}: and seen does not hold the line" test "$(saved && echo held || echo not)" == not
  check "${kind}: herdr's list is read twice on that poll" test "$(lists)" == 2
  firstagents; again; lead 0
  check "${kind}: a later poll whose two lists both lack ${who} prints the line then" test "$(out)|$(rc)" == "${RC_LINE}|0"
  recheck_end
done
for kind in review agent idle; do
  recheck_case "${kind}"; firstlist; lead 0
  check "${kind}: with both lists lacking the agent, the line prints as before" test "$(out)|$(rc)" == "${RC_LINE}|0"
  check "${kind}: and is saved as seen" saved
  recheck_case "${kind}"; firstagents; echo FAIL > "${FX}/agents.then"; lead 0
  check "${kind}: with a second read that fails, the line prints" test "$(out)|$(rc)" == "${RC_LINE}|0"
  check "${kind}: herdr's list was asked twice there" test "$(lists)" == 2
  recheck_end
done
# A no-review: line for a review agent this poll started again (no_review_line's restart) stays, though the
# second list shows the agent it started: wl-rs, ready, its builder listed, its review's try 1 ran nothing,
# its brief naming its PR. It has no **Done when**, so the review-agent the poll starts stops before any
# herdr call; restarted waits for that command to end.
fresh; mkdir -p "${P}/.swarm/briefs"
item wl-rs "kind: code" "status: ready" "touches: [wl-rs.sh]"
printf 'Review %s, the PR of story wl-rs, at its head x, in this worktree.\n' "$(rurl wl-rs)" > "${P}/.swarm/briefs/review-wl-rs.md"
printf '2026-10-29T00:00:00Z\tstory\twl-rs\t-\tok\n' >> "${P}/.swarm/events.tsv"
printf '2026-10-29T00:01:00Z\t%s\twl-rs\t-\t%s\n' review-agent:try "$(began 1)" review-agent "$(ran wl-rs 1)" >> "${P}/.swarm/events.tsv"
live wl-rs; cp "${FX}/agents" "${FX}/agents.first"; live wl-rs review-wl-rs; mv "${FX}/agents" "${FX}/agents.then"; mv "${FX}/agents.first" "${FX}/agents"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
lead 0; restarted wl-rs > /dev/null || true
check "restart: a second list that shows the review agent the poll started keeps its (started 2 of 3) line" \
  test "$(out)|$(rc)" == "$(again_at wl-rs 2)|0"
recheck_end
firstlist

# --- usage_warn_percent: one usage: line the first time the usage estimate (usage_estimate_test.sh) reaches
# it in a usage week, from fixture session logs under a stand-in CLAUDE_PROJECTS_DIR. A reading taken a
# minute ago, with the reset three days off, puts the estimate at the reading: 30% of the week, 20% of Fable's.
UC="${ROOT}/usage-projects"
# uturn <seconds ago> <message id> <model> [monday] — a turn of 1M input tokens, that long ago; with monday, no
# earlier than this Monday 00:00 UTC, where an uncalibrated week starts, so a run just after it keeps the turn.
uturn() {
  python3 -c 'import datetime, sys; n = datetime.datetime.now(datetime.timezone.utc); t = n - datetime.timedelta(seconds=int(sys.argv[1]))
m = (n - datetime.timedelta(days=n.weekday())).replace(hour=0, minute=0, second=0, microsecond=0)
t = max(t, m) if sys.argv[4:] else t
print("{\"timestamp\":\"%s\",\"message\":{\"id\":\"%s\",\"model\":\"%s\",\"usage\":{\"input_tokens\":1000000}}}" % (t.strftime("%Y-%m-%dT%H:%M:%S.000Z"), sys.argv[2], sys.argv[3]))' "$@"
}
usage_fixture() {
  rm -rf "${UC}"; mkdir -p "${UC}/-proj"
  { uturn 120 o1 claude-opus-5-5; uturn 110 f1 claude-fable-5-2; } > "${UC}/-proj/s.jsonl"
  python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(seconds=60)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${P}/.swarm/usage-reading"
}
ulead() { lead CLAUDE_PROJECTS_DIR="${UC}" SWARM_USAGE_EVERY=0 0; }
fresh "usage_warn_percent = 25"; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
at="$(python3 -c 'import sys; print(sys.argv[1][:16] + "+00:00")' "$(cut -d' ' -f1 "${P}/.swarm/usage-reading")")"
# The week's start, which the line names: the reset, less a week.
wk="$(python3 -c 'import datetime, sys; print((datetime.datetime.fromisoformat(sys.argv[1].replace("Z", "+00:00")) - datetime.timedelta(days=7)).date())' "$(cut -d' ' -f2 "${P}/.swarm/usage-reading")")"
check "usage: past usage_warn_percent, one usage: line prints" test "$(out)|$(rc)" == \
  "usage: estimate 30% of the week from ${wk} and 20% of Fable's own limit, at or past usage_warn_percent 25 (calibrated ${at}; /usage is the truth), exit: check /usage, as nothing stops on this|0"
# More usage since: a line that is new to the queue, which a run without the week's record would print.
uturn 30 o2 claude-opus-5-5 >> "${UC}/-proj/s.jsonl"
again; ulead
check "usage: a second poll in the same week prints none, though the estimate grew" test "$(out)|$(rc)" == "|1"
fresh; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
check "usage: with usage_warn_percent unset, no line prints" test "$(out)|$(rc)" == "|1"
check "usage: and the session logs are never read" test ! -e "${P}/.swarm/lead/usage-at"
# A line printed uncalibrated holds for the week once a reading is added, though the reading moves the week's
# start from Monday 00:00 UTC to its reset less a week: 1M tokens on Opus and on Fable are 0.7% of the guessed
# week and 1.25% of Fable's guessed limit, past 1; with the reading they are 30% and 20%.
fresh "usage_warn_percent = 1"; rm -rf "${UC}" "${P}/.swarm/usage-reading"; mkdir -p "${UC}/-proj"
{ uturn 120 o1 claude-opus-5-5 monday; uturn 110 f1 claude-fable-5-2 monday; } > "${UC}/-proj/s.jsonl"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
mon="$(python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); print((n - datetime.timedelta(days=n.weekday())).date())')"
check "usage: uncalibrated, one usage: line prints" test "$(out)|$(rc)" == \
  "usage: estimate 1% of the week from ${mon} and 1% of Fable's own limit, at or past usage_warn_percent 1 (uncalibrated, so it counts Fable low; /usage is the truth), exit: check /usage, as nothing stops on this|0"
python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(seconds=60)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${P}/.swarm/usage-reading"
again; ulead
check "usage: a reading added later that week, moving its start, prints no second line" test "$(out)|$(rc)" == "|1"
# Once the week has turned (the line printed eight days ago), the next line prints.
fresh "usage_warn_percent = 25"; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
echo $(( $(date +%s) - 8 * 86400 )) > "${P}/.swarm/lead/usage-warned"
ulead
check "usage: a line printed in an earlier week does not hold this week's" test "$(rc)|$(head -c 25 "${ROOT}/out")" == "0|usage: estimate 30% of th"
# usage-warned holds the estimate's time unrounded (a float), so the check is python's.
check "usage: and the week's print is recorded as now" test "$(python3 -c 'import sys, time; print(int(0 <= time.time() - float(sys.argv[1]) < 120))' "$(cat "${P}/.swarm/lead/usage-warned")")" == 1
rm -rf "${UC}" "${P}/.swarm/usage-reading"

# --- plan-stalled: a plan agent herdr shows working whose start mark, output and .partial have not changed for
# PLAN_STALL_MINUTES (60) gets one line, naming its epic, its name and its pane. Epic pl's plan has one agent,
# survey-pl in pane w:p1, working; its epic file is 3 hours old and its start mark 2 hours old.
# ago <minutes> <file>... — set each file's mtime <minutes> back.
ago() { perl -e 'my $t = time - 60 * shift; utime $t, $t, @ARGV' "$@"; }
# stall [partial age in minutes] — that plan, with survey's .partial that old, or no .partial at all.
stall() {
  fresh; rm -rf "${P}/.swarm/pl" "${P}/docs/epics"; mkdir -p "${P}/docs/epics" "${P}/.swarm/pl/started" "${P}/.swarm/lead"
  printf -- '---\nstatus: active\n---\n\n# pl\n' > "${P}/docs/epics/pl.md"; ago 180 "${P}/docs/epics/pl.md"
  echo 'w:p1 survey-pl' > "${P}/.swarm/state/scope-pl"
  touch "${P}/.swarm/pl/started/survey-pl"; ago 120 "${P}/.swarm/pl/started/survey-pl"
  if [[ -n "${1:-}" ]]; then echo '{"summary":"s"}' > "${P}/.swarm/pl/survey.json.partial"; ago "$1" "${P}/.swarm/pl/survey.json.partial"; fi
  echo '{"result":{"agents":[{"name":"survey-pl","agent_status":"working","pane_id":"w:p1"}]}}' > "${FX}/agents"
  echo "held: h (paused)" > "${P}/.swarm/lead/seen"
}
STALLED='plan-stalled: pl survey (output unchanged 60 min, working), exit: herdr pane close w:p1, then /swarm-dev:plan-epic pl (it starts that agent again from its .partial)'
stall 61; lead 0
check "plan-stalled: a working plan agent whose .partial is 61 minutes old gets one plan-stalled: line" test "$(out)|$(rc)" == "${STALLED}|0"
# Time passes with nothing written: every file a few minutes older. The line reads the same, so it is not new.
ago 125 "${P}/.swarm/pl/started/survey-pl"; ago 66 "${P}/.swarm/pl/survey.json.partial"
again; lead 0
check "plan-stalled: the next poll, with nothing written since, prints no second line" test "$(out)|$(rc)" == "|1"
stall 30; lead 0
check "plan-stalled: a working plan agent whose .partial is 30 minutes old gets no line" test "$(out)|$(rc)" == "|1"
stall; lead 0
check "plan-stalled: a working plan agent with no output and no .partial, marked 2 hours ago, gets the line" test "$(out)|$(rc)" == "${STALLED}|0"
rm -rf "${P}/.swarm/pl" "${P}/docs/epics" "${P}/.swarm/state/scope-pl" "${FX}/agents"

# --- /swarm's wait arm starts wait --lead and handles a held: or escalated: line at once.
arm="$(awk '/^   - `wait <agent>`/ { s = 1; print; next } s && /^   - `/ { exit } s' "$(dirname "${SWARM}")/../commands/swarm.md")"
check "the wait arm names wait --lead" grep -q 'swarm.sh wait --lead' <<< "${arm}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the wait arm does the escalated <slug> step for held: or escalated: without waiting for next" \
  grep -q 'do the `escalated <slug>` step for that slug at once, without waiting for `next`' <<< "${arm}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
