# shellcheck shell=bash
# wait_lead_fixture.sh — sourced by wait_lead_test.sh and the four files split from it (wait_lead_review,
# wait_lead_agents, wait_lead_heads, wait_lead_lines), so that no one of them runs long: a project, the
# stubs, and the helpers their cases use. A file that sources it first sets SWARM and ROOT, its own
# mktemp root, and exports CLAUDE_CONFIG_DIR under it (sleep_scale_test reads each test file for that),
# and sets lpid and tpid for its EXIT trap.
# gh is a stub on PATH answering the PR's head and its check runs from ${FX}; herdr is a stub listing a
# running conductor, or the agents in ${FX}/agents, read once per poll for its agent list (no-agent:
# lines, no_agent_test.sh), and once more before a poll prints a line that says an agent is missing.
# Both log each call.
# ln is a stub that fails while ${FX}/ln.fail exists and waits as many seconds as ${FX}/ln.slow holds.
# ps is the real one, but for the ps.hang levers below. A read of every process (-A) drops the real swarm.sh
# merge lines, which other tests on the machine make, and adds the lines of ${FX}/ps: a fixture process list.
# shellcheck disable=SC2034,SC2153 # the files that source it set ROOT and SWARM, and use these variables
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
          # A PR's review threads (the heads pass's read): ${FX}/threads.<n>, else ${FX}/threads, else none
          # open, at the PR's head.
          *reviewThreads*) n=""; for a in "$@"; do case "${a}" in number=*) n="${a#number=}" ;; esac; done
                           cat "${FX}/threads.${n}" 2>/dev/null || cat "${FX}/threads" 2>/dev/null \
                             || printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' \
                                  "$(cat "${FX}/head.${n}" 2>/dev/null || cat "${FX}/head")" ;;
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
# Three levers hang one read form each for 60 s, logging the read to ${ROOT}/ps.cut first: ${FX}/ps.hang.cmd
# (-A -ww -o command=), ${FX}/ps.hang.pidcmd (-A -ww -o pid=,command=) and ${FX}/ps.hang.p (-p). fresh leaves
# them alone: lead_ps_bounds_test.sh sets each for one case and removes it when the case ends.
printf '#!/bin/sh\nFX="%s"; PS="%s"; CUT="%s"\n' "${FX}" "$(command -v ps)" "${ROOT}/ps.cut" > "${ROOT}/bin/ps"
cat >> "${ROOT}/bin/ps" <<'STUB'
case " $* " in
  *" -A -ww -o command= "*) [ ! -e "${FX}/ps.hang.cmd" ] || { echo "$*" >> "${CUT}"; exec sleep 60; } ;;
  *" -A -ww -o pid=,command= "*) [ ! -e "${FX}/ps.hang.pidcmd" ] || { echo "$*" >> "${CUT}"; exec sleep 60; } ;;
  *" -p "*) [ ! -e "${FX}/ps.hang.p" ] || { echo "$*" >> "${CUT}"; exec sleep 60; } ;;
esac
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
# live <name>... — herdr lists conduct-e and each <name>, working in pane w:<name> of this project's.
live() {
  local n a='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'
  printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"
  for n in "$@"; do a+=",{\"name\":\"${n}\",\"agent_status\":\"working\",\"pane_id\":\"w:${n//-/}\"}"; printf 'w:%s %s\n' "${n//-/}" "${n}" >> "${P}/.swarm/state/e"; done
  printf '{"result":{"agents":[%s]}}\n' "${a}" > "${FX}/agents"
}
rurl() { echo "https://github.com/wl-owner/$1/pull/7"; }
began() { echo "(try $1 of 3) started"; }
ran() { echo "review-agent: review-$1 did not start; it ran nothing: pane not found (try $2 of 3)"; }
again_at() { echo "no-review: $1 $(rurl "$1") (started $2 of 3), exit: swarm.sh review-agent $1 $(rurl "$1"), or the fallback reviewer"; }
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
# failed_nonzero — failed_with, for whatever non-zero status the run exited with: the failed read's own
# (state_value's die is 1, awk's open error 2), never a timeout's 1 with its line.
failed_nonzero() { [[ "$(rc)" =~ ^[1-9][0-9]*$ ]] && failed_with "$(rc)"; }
