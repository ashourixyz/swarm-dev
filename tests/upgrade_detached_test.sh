#!/usr/bin/env bash
# upgrade_detached_test.sh — upgrade_test.sh's cases on a run without --foreground and on how a run
# ends. Without --foreground upgrade runs detached, outlives the shell that started it, is named by a
# second upgrade (which starts nothing) and by status, and moves a builder busy at first once it is
# idle; every run ends on one line per agent. A conductor skipped as closed after its handover stays
# skipped on a TERM, told nothing. The run ends at its end (its limit plus its stop), however long a
# herdr call takes: a start that hangs through a TERM is KILLed there, and the last line says time limit
# and names the agents not moved, its alarm killed or not; a TERM or an INT while one hangs ends every process of the run within
# a few seconds; either way the project is let go. A KILL to the worker's process group, or to the worker alone, still ends the
# rounds' group. A restart is not begun with less than a round left before the end. A failing or
# unreadable list from herdr or Claude Code waits for the next round. claude and herdr are stubs on PATH
# (upgrade_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh runs SWARM, and sets rc, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"
# These cases start where upgrade_test.sh's cases leave the project: every agent on this version, that
# first run's line in events.tsv, and b4 among the epic's builders (the one its conductor starts before
# its handover), on this version too, with no session in Claude Code's list.
printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# b4\n' > "${P}/docs/stories/b4.md"
CMD=(claude); argv b4 sonnet --session-id s4 > "${H}/argv-w:b4"
echo "b4 w:b4 s4" >> "${H}/agents"; echo "w:b4 b4" >> "${P}/.swarm/state/e"; echo "${NEW}" > "${P}/.swarm/versions/b4"
printf '2026-10-22\tcode\tb4\tclaude\tsonnet\thigh\ts4\n' >> "${P}/.swarm/agents.tsv"
upgrade e

# --- Without --foreground upgrade runs detached, its log at .swarm/upgrade-<version>.log. Killing the
# shell that started it does not stop it; a second upgrade while it runs starts nothing and names it,
# and status names it with the agents still on an old version. b1, busy at first, is moved once idle.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle; : > "${LOG}"; rm -f "${H}/claude.count"
ULOG="${P}/.swarm/upgrade-${NEW}.log"; rm -f "${ULOG}"
# A CLAUDE.md line of the lead's that names swarm-dev, for the lead-notes report.
mkdir -p "${CLAUDE_CONFIG_DIR}"; printf -- '- Run swarm.sh tidy by hand each hour.\n' > "${CLAUDE_CONFIG_DIR}/CLAUDE.md"
EV="${P}/.swarm/events.tsv"; ev0="$(awk -F'\t' '$2 == "upgrade"' "${EV}" 2>/dev/null | wc -l | tr -d ' ')"
# The starting shell is a session of its own, so the test can kill its whole process group.
# shellcheck disable=SC2016 # $@ and $0 are the inner shell's
(cd "${P}" && exec python3 -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
  bash -c '"$@" > "$0" 2>&1; sleep 60' "${H}/starter.out" env "${ENVV[@]}" SWARM_UPGRADE_WAIT_MS=120000 bash "${SWARM}" upgrade e) &
spid=$!
for _ in $(seq 150); do [[ -s "${P}/.swarm/upgrade.pid" ]] && grep -q '^will move:' "${H}/starter.out" 2>/dev/null && break; sleep 0.2; done
UPID="$(sed -n 's/.*: pid \([0-9]*\), log .*/\1/p' "${H}/starter.out")"
check "it prints the detached run's pid and log" "yes" "$(has "swarm.sh upgrade runs detached until every agent is moved: pid ${UPID}, log ${ULOG}" "$(cat "${H}/starter.out")")"
# The pid .swarm/upgrade.pid names is the worker's swarm.sh, whose child the binary replaces (EXEC_PORTED),
# so ps names it `swarm.sh upgrade`, as internal/pidlock's UpgradeHolder reads it. If the lock named a pid
# ps shows under another name (the binary's own, say), a second upgrade, status and the lead's no-agent
# lines would read no upgrade running: this goes red.
check "the pid in .swarm/upgrade.pid is the run's, and ps names it swarm.sh upgrade" "${UPID}|yes" \
  "$(cut -d' ' -f1 "${P}/.swarm/upgrade.pid")|$(has 'swarm.sh upgrade' "$(ps -p "$(cut -d' ' -f1 "${P}/.swarm/upgrade.pid")" -o command= 2>/dev/null || true)")"
# The starter prints the worker's will move: line too, as merge --release --upgrade shows it. If it
# printed only the pid and log, the agents a release moves would be named nowhere but the log.
check "and the agents its worker will move, from the worker's log" "will move: conduct-e b1 b2" "$(grep '^will move:' "${H}/starter.out")"
# The worker writes what changed before its will move: line, and the starter prints it from the log. If
# it did not, a lead that runs upgrade would see what changed only in the log. gh is off the network
# here (no answers), so the block names the release pages alone. After it comes the report on the
# lead's notes that name swarm-dev, by id alone, so the log keeps no note's text: if upgrade stops
# running it, prints a note's text into its log, or the starter stops printing it from the log, this
# goes red.
check "and what changed since 0.21.0, then the lead's notes on swarm-dev, from the worker's log, before it" \
  "What changed from 0.21.0 to ${NEW}:|Release pages: https://github.com/ashourixyz/swarm-dev/releases/tag/v${NEW}, and the rest at https://github.com/ashourixyz/swarm-dev/releases|Lead notes on swarm-dev, read on this machine against ${NEW} and the release notes since 0.21.0; no check lines, as this machine holds no install of 0.21.0 to find the docs lines that changed:|  still needed: user-claude:1|Lead notes: 0 covered, 0 unclear, 0 to check, 1 still needed, of 1 that name swarm-dev (memory notes left out, with no swarm-dev word: 0). swarm.sh _scar-review shows each one's text. Delete a covered one: swarm.sh _scar-review delete <id>. Draft an issue for a still-needed one: swarm.sh _scar-review issue <id>.|will move: conduct-e b1 b2" \
  "$(sed -n '/^What changed from /,/^will move:/p' "${H}/starter.out" | grep -v '^  not read' | paste -sd'|' -)"
rm -f "${CLAUDE_CONFIG_DIR}/CLAUDE.md"
kill -HUP -- "-${spid}" 2>/dev/null || true; kill -TERM -- "-${spid}" 2>/dev/null || true; wait "${spid}" 2>/dev/null || true
sleep 1   # time for a run that shared the starter's process group to die of it
check "the starting shell is gone, the upgrade runs on" "gone|runs" \
  "$(kill -0 "${spid}" 2>/dev/null && echo alive || echo gone)|$(kill -0 "${UPID:-0}" 2>/dev/null && echo runs || echo stopped)"
rc=0; (cd "${P}" && env "${ENVV[@]}" bash "${SWARM}" upgrade e) > "${H}/out" 2>&1 || rc=$?
check "a second upgrade starts nothing and names the running one" "0|yes|${UPID}" \
  "${rc}|$(has "swarm.sh upgrade already runs here (pid ${UPID}, log ${ULOG}); this one started nothing" "$(cat "${H}/out")")|$(cut -d' ' -f1 "${P}/.swarm/upgrade.pid")"
rc=0; (cd "${P}" && env "${ENVV[@]}" bash "${SWARM}" upgrade backlog) > "${H}/out" 2>&1 || rc=$?
check "one for another scope fails, saying its agents were not moved" "1|yes" \
  "${rc}|$(has "swarm.sh upgrade already runs here for e (pid ${UPID}, log ${ULOG}): backlog was not moved; run it again once the running one ends" "$(cat "${H}/out")")"
for _ in $(seq 150); do [[ "$(cat "${P}/.swarm/versions/b2")" == "${NEW}" ]] && break; sleep 0.2; done
(cd "${P}" && env "${ENVV[@]}" bash "${SWARM}" status) > "${H}/out" 2>&1 || true
check "status names the upgrade and its scope's agents still on an old version, not another epic's" "yes|1" \
  "$(has "Upgrade of e running (pid ${UPID}, log ${ULOG})" "$(cat "${H}/out")")|$(grep -cx '  still on an old version: conduct-e b1' "${H}/out")"
check "the paused conductor holds back tell's wake prompt while b1 is busy" "yes" "$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)"
claude_list idle idle idle
for _ in $(seq 300); do kill -0 "${UPID:-0}" 2>/dev/null || break; sleep 0.2; done
kill -0 "${UPID:-0}" 2>/dev/null && { echo "the detached upgrade never ended" >&2; kill -- "-${UPID}" 2>/dev/null || true; }
check "the detached run moved every agent, b1 in a later round, and let the project and the conductor go" \
  "b2: 0.21.0 -> ${NEW}|b1: 0.21.0 -> ${NEW}|conduct-e: 0.21.0 -> ${NEW}|no|no" \
  "$(grep -- ' -> ' "${ULOG}" | paste -sd'|' -)|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)"
check "the log ends on its tally" "upgrade done: 3 moved, 0 left (exit 0)" "$(tail -1 "${ULOG}")"
check "the run is one event, the worker's, its target the epic" "$((ev0 + 1))|e	ok" \
  "$(awk -F'\t' '$2 == "upgrade"' "${EV}" | wc -l | tr -d ' ')|$(awk -F'\t' '$2 == "upgrade" { l = $3 "\t" $5 } END { print l }' "${EV}" | no_version)"

# --- Two upgrades started together run one, and both print its pid. A TERM mid-run names b1, still
# waiting, as left, tells the conductor it paused which builders moved and to carry on, lets it go,
# and logs its stop.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle; : > "${LOG}"; rm -f "${ULOG}"
for i in 1 2; do (cd "${P}" && env "${ENVV[@]}" SWARM_UPGRADE_WAIT_MS=120000 bash "${SWARM}" upgrade e > "${H}/start${i}.out" 2>&1) & done; wait
UPID="$(cat "${H}/start1.out" "${H}/start2.out" | sed -n 's/^swarm.sh upgrade runs detached until every agent is moved: pid \([0-9]*\), log .*/\1/p')"
check "two upgrades started together: one runs, the other names it, both with the pid that holds the upgrade" "1|1|${UPID}" \
  "$(cat "${H}/start1.out" "${H}/start2.out" | grep -c '^swarm.sh upgrade runs detached')|$(cat "${H}/start1.out" "${H}/start2.out" | grep -c "already runs here (pid ${UPID:-none}, ")|$(cut -d' ' -f1 "${P}/.swarm/upgrade.pid" 2>/dev/null)"
for _ in $(seq 150); do [[ "$(cat "${P}/.swarm/versions/b2")" == "${NEW}" && -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && break; sleep 0.2; done
kill -TERM "${UPID:-0}" 2>/dev/null || true
for _ in $(seq 150); do kill -0 "${UPID:-0}" 2>/dev/null || break; sleep 0.2; done
kill -0 "${UPID:-0}" 2>/dev/null && { echo "the stopped upgrade never ended" >&2; kill -9 "${UPID}" 2>/dev/null || true; }
check "the stopped run named b1, told the conductor which builders moved, let it go, and logged its stop" \
  "yes|1|no|upgrade stopped: 1 moved, 2 left (exit 143); not moved: b1 conduct-e|no" \
  "$(has 'b1: left on 0.21.0: the upgrade was stopped' "$(cat "${ULOG}")")|$(calls 'agent prompt w:c' | grep -c "was stopped before it moved you. Builders restarted on swarm-dev ${NEW}: b2. Left on their old version: b1.")|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)|$(tail -1 "${ULOG}")|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)"

# --- A conductor whose handover is in and whose session goes by its restart's own idle check (b2's
# start takes it) is skipped as closed, and stays skipped on a TERM: told nothing, named only on the
# skipped (closed) line, not counted as left. Every agent is in scope, so x1, busy, keeps the run
# going until the TERM.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"s4","status":"idle"},{"sessionId":"sx","status":"busy"}]' > "${H}/claude.json"
ULOG="${P}/.swarm/upgrade-${NEW}.log"; rm -f "${H}/flip" "${H}/flip2" "${P}/.swarm/inbox/conduct-e.md" "${ULOG}"; : > "${LOG}"
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
sed -i.bak 's/{"sessionId":"sc","status":"idle"},//' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2"
(cd "${P}" && env "${ENVV[@]}" SWARM_UPGRADE_WAIT_MS=120000 bash "${SWARM}" upgrade) > "${H}/out" 2>&1
UPID="$(sed -n 's/.*: pid \([0-9]*\), log .*/\1/p' "${H}/out")"
# The closed check, read from outside the run: the log names conduct-e's session gone (upgrade_one's
# idle check), and then herdr's call log shows the next round's agent list, so the round that found it
# gone has skipped it as closed before the TERM.
gone_seen() { grep -qF 'swarm: conduct-e: its Claude session is gone, so it is not restarted' "${ULOG}" 2>/dev/null; }
for _ in $(seq 600); do gone_seen && break; sleep 0.2; done
n="$(grep -c '^agent list' "${LOG}" || true)"
for _ in $(seq 150); do (( $(grep -c '^agent list' "${LOG}" || true) > n )) && break; sleep 0.2; done
closed_seen="$(gone_seen && (( $(grep -c '^agent list' "${LOG}" || true) > n )) && echo yes || echo no)"
kill -TERM "${UPID:-0}" 2>/dev/null || true
for _ in $(seq 300); do kill -0 "${UPID:-0}" 2>/dev/null || break; sleep 0.2; done
kill -0 "${UPID:-0}" 2>/dev/null && { echo "the stopped upgrade never ended" >&2; kill -9 "${UPID}" 2>/dev/null || true; }
rm -f "${H}/onstart-b2"
check "a conductor skipped as closed after its handover stays skipped on a TERM: told nothing, named once, not left" "yes|1|0|no|upgrade stopped: 2 moved, 1 left (exit 143); not moved: x1" \
  "${closed_seen}|$(grep -cx 'skipped (closed): conduct-e' "${ULOG}")|$(grep -c '^conduct-e: ' "${ULOG}")|$(grep -qs 'was stopped before it moved you' "${P}/.swarm/inbox/conduct-e.md" && echo yes || echo no)|$(tail -1 "${ULOG}")"

# --- A TERM while a restart is under way names that builder as left, with how to resume it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; : > "${LOG}"; rm -f "${ULOG}"; touch "${H}/slowstart"
(cd "${P}" && env "${ENVV[@]}" SWARM_UPGRADE_WAIT_MS=120000 bash "${SWARM}" upgrade e) > "${H}/out" 2>&1
UPID="$(sed -n 's/.*: pid \([0-9]*\), log .*/\1/p' "${H}/out")"
for _ in $(seq 150); do grep -q '^agent start b1 ' "${LOG}" && break; sleep 0.2; done
sed -i.bak '/^b1 /d' "${H}/agents"   # herdr no longer lists b1: its hint file still names it
kill -TERM "${UPID:-0}" 2>/dev/null || true
for _ in $(seq 150); do kill -0 "${UPID:-0}" 2>/dev/null || break; sleep 0.2; done
kill -0 "${UPID:-0}" 2>/dev/null && { echo "the stopped upgrade never ended" >&2; kill -9 "${UPID}" 2>/dev/null || true; }
rm -f "${H}/slowstart" "${H}/exited-w:b1"; echo "b1 w:b1 s1" >> "${H}/agents"
f0="${fails}"
check "the builder cut off mid-restart is left with its resume hint, the tally counts it" "1|upgrade stopped: 0 moved, 3 left (exit 143); not moved: b1 b2 conduct-e" \
  "$(grep -cx "b1: left on 0.21.0: the upgrade was stopped; not started again; if pane w:b1 shows a shell, claude --resume s1, run in ${H}/wt w:b1, brings the session back" "${ULOG}")|$(tail -1 "${ULOG}")"
(( fails == f0 )) || { echo "--- the upgrade's log, ${ULOG}:" >&2; cat "${ULOG}" >&2 || true; echo "--- herdr's call log:" >&2; cat "${LOG}" >&2; }

# The hang cases below each start a detached run of epic e whose b1 start hangs (hangstart), a call
# a TERM does not end, and read the process groups of the worker's tree once that start is under way.
tree_pids() { local c; for c in $(pgrep -P "$1" 2>/dev/null); do tree_pids "${c}"; done; echo "$1"; }
hang_start() { # [env assignments] — start the run, with these after ENVV, and wait for b1's start: UPID,
  # started, pgids (the process groups of the worker's tree) and hung (the hung call's pid)
  for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
  claude_list idle idle idle; : > "${LOG}"; rm -f "${ULOG}"; touch "${H}/hangstart"
  (cd "${P}" && env "${ENVV[@]}" SWARM_UPGRADE_WAIT_MS=120000 "$@" bash "${SWARM}" upgrade e) > "${H}/out" 2>&1
  UPID="$(sed -n 's/.*: pid \([0-9]*\), log .*/\1/p' "${H}/out")"
  for _ in $(seq 300); do grep -q '^agent start b1 ' "${LOG}" && break; sleep 0.2; done
  started="$(grep -c '^agent start b1 ' "${LOG}")" || started=0   # none: the checks say so, set -e would not
  pgids="$(for p in $(tree_pids "${UPID:-1}"); do ps -o pgid= -p "${p}" 2>/dev/null || true; done | tr -d ' ' | sort -u | paste -sd, -)"
  hung="$(pgrep -f "${H}/bin/herdr agent start" | paste -sd' ' -)" || hung=""
}
hang_wait() { # <seconds> [<signal> <target>] — send the run's worker (<target>, its pid, or -pid for its
  # process group) <signal>, from t0, else wait from the caller's t0; then wait up to <seconds> for every
  # process of pgids to end: took, left and hung_after. It kills nothing, so a run that has not ended
  # still holds the project for what comes next.
  local polls=$(($1 * 5)) i
  if [[ -n "${2:-}" ]]; then
    t0="$(date +%s)"
    if [[ "${UPID}" =~ ^[1-9][0-9]*$ ]]; then kill "$2" -- "$3" 2>/dev/null || true; fi   # never kill 0: the test's own group
  fi
  for ((i = 0; i < polls; i++)); do [[ -z "$(pgrep -g "${pgids:-1}" 2>/dev/null)" ]] && break; sleep 0.2; done
  took=$(($(date +%s) - t0)); left="$(pgrep -g "${pgids:-1}" 2>/dev/null | paste -sd' ' -)" || left=""
  hung_after="$(pgrep -f "${H}/bin/herdr agent start" | paste -sd' ' -)" || hung_after=""
}
hang_clean() { # KILL what is left of the run, and clear the hangs
  local p
  for p in $(pgrep -g "${pgids:-1}" 2>/dev/null) $(pgrep -f "${H}/bin/herdr agent start" 2>/dev/null); do kill -KILL "${p}" 2>/dev/null || true; done
  rm -f "${H}/hangstart" "${H}/hangprompt" "${H}/exited-w:b1"
}
second_upgrade() { # <what> — before anything of the run is killed: a second upgrade, its agents already
  # on this version, starts at once, so no run holds the project; one still running would be named
  for n in conduct-e b1 b2; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
  upgrade e
  check "a second upgrade after $1 starts at once" "0|0|yes" \
    "${rc}|$(grep -c 'already runs here' "${H}/out")|$(has "swarm.sh upgrade e to ${NEW}: pid" "$(cat "${H}/out")")"
}

# --- The run ends at its end (its limit plus SWARM_UPGRADE_STOP_MS, from its start), however long a
# herdr call takes. The run stops the hung start there, KILLing what the TERM left, names the agents it
# had not moved (b1 with how to resume it), tells the conductor it paused to carry on, and lets the
# project go, so a second upgrade starts at once. Without the alarm, the run would last as long as the
# hung call; without the KILL, the call would outlive the run.
t0="$(date +%s)"
hang_start SWARM_UPGRADE_WAIT_MS=15000 SWARM_UPGRADE_STOP_MS=2000 SWARM_UPGRADE_GRACE_MS=200   # time for a slow first round to reach b1
hang_wait 60
check "a start that hangs past the run's end is cut off there: the run ends within its end and a few seconds" "1|yes|||yes" \
  "${started}|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 15 + 2 + 20)) && echo yes || echo "no, ${took}s")"
check "its last line says it reached its time limit and names the agents it had not moved" \
  "upgrade stopped (time limit): 0 moved, 3 left (exit 1); not moved: b1 b2 conduct-e" "$(tail -1 "${ULOG}")"
check "b1, cut off mid-restart, is left with how to resume it; the conductor is told to carry on; the project is let go" "1|1|no|no" \
  "$(grep -cx "b1: left on 0.21.0: the upgrade reached its time limit; not started again; if pane w:b1 shows a shell, claude --resume s1, run in ${H}/wt w:b1, brings the session back" "${ULOG}")|$(calls 'agent prompt w:c' | grep -c 'reached its time limit before it moved you')|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)"
second_upgrade "the time limit"
hang_clean

# --- The run ends at its end without its alarm's USR1 too: what waits for the rounds reads the clock
# itself. bash's alarm was a process of its own, KILLed here before it fires, which left the run as CI
# found it when its USR1 went unanswered: that shell waiting on the rounds, the start hung. The Go's halt
# is a timer in the worker (internal/upgraderun's Run), so no alarm process is found and none is killed,
# and the run must still end at its end. If only an alarm stopped the run, it would wait on the hung
# start for its two minutes.
t0="$(date +%s)"
hang_start SWARM_UPGRADE_WAIT_MS=15000 SWARM_UPGRADE_STOP_MS=2000 SWARM_UPGRADE_GRACE_MS=200
alarm="$(pgrep -g "${pgids:-1}" -f -- '-- [0-9]+ USR1 [0-9]+$' | paste -sd' ' -)" || alarm=""
for p in ${alarm}; do kill -KILL "${p}" 2>/dev/null || true; done
hang_wait 60
check "with its alarm killed, a start that hangs past the run's end is still cut off there, within a few seconds" "1|yes|||yes" \
  "${started}|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 15 + 2 + 20)) && echo yes || echo "no, ${took}s")"
check "and it logs the time limit, b1 left with how to resume it, the project let go" \
  "upgrade stopped (time limit): 0 moved, 3 left (exit 1); not moved: b1 b2 conduct-e|1|no" \
  "$(tail -1 "${ULOG}")|$(grep -cx "b1: left on 0.21.0: the upgrade reached its time limit; not started again; if pane w:b1 shows a shell, claude --resume s1, run in ${H}/wt w:b1, brings the session back" "${ULOG}")|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)"
hang_clean

# --- A TERM, or an INT, to the run's pid while a herdr call hangs stops every process of the run
# within a few seconds: those in the process groups of the worker's tree, read just before, the hung
# call's included. The run logs its stop, naming the agents it had not moved, and lets the project go,
# so a second upgrade starts at once. Without the stop of the rounds' group, the hung call would hold
# the run until it ended; an INT would not reach a worker that ignores it.
for sig in TERM INT; do
  hang_start
  hang_wait 30 "-${sig}" "${UPID}"
  check "a ${sig} while a herdr call hangs ends every process of the run within a few seconds, the hung call's too" "1|yes|||yes" \
    "${started}|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 15)) && echo yes || echo "no, ${took}s")"
  check "after the ${sig} it logs its stop, naming the agents it had not moved, and lets the project go" \
    "upgrade stopped: 0 moved, 3 left (exit 143); not moved: b1 b2 conduct-e|no" "$(tail -1 "${ULOG}")|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)"
  second_upgrade "the ${sig}"
  hang_clean
done

# --- A stop whose own prompt hangs too (the conductor's, which a TERM does not end) gives it 10 seconds:
# the run still ends within seconds, removes the conductor's pause marker, names it to tell by hand, and
# lets the project go. Without that bound the stop would wait as long as the prompt hangs.
hang_start; touch "${H}/hangprompt"
hang_wait 30 -TERM "${UPID}"
check "a stop whose prompt to the conductor hangs still ends within seconds" "1|yes|||yes|1" \
  "${started}|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 30)) && echo yes || echo "no, ${took}s")|$(calls 'agent prompt w:c' | grep -c 'was stopped before it moved you')"
check "the conductor it could not tell is named to tell by hand, its pause marker gone, the project let go" \
  "1|no|no|upgrade stopped: 0 moved, 3 left (exit 143); not moved: b1 b2 conduct-e" \
  "$(grep -cx 'conduct-e: left on 0.21.0: the upgrade was stopped, and it could not be told to carry on in time: tell it by hand' "${ULOG}")|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)|$(tail -1 "${ULOG}")"
hang_clean

# --- A KILL to the worker's process group runs no trap, yet the rounds' own group still ends within a
# few seconds, the hung call's included: its guard KILLs it once the shell that started it is gone.
# Without the guard the rounds would run on, the hung call with them.
hang_start
hang_wait 30 -KILL "-${UPID}"
check "a KILL to the worker's process group ends the rounds' group too, the hung call's included" "1|yes|||yes" \
  "${started}|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 15)) && echo yes || echo "no, ${took}s")"
hang_clean
rm -f "${P}/.swarm/upgrade.pid" "${P}/.swarm/inbox/conduct-e.upgrade"   # a KILLed run leaves both, as the docs say

# --- A KILL to the executing worker alone (the one child of the run's pid, which runs the rounds:
# bash's dispatch child) runs no trap either, yet the rounds' group ends within a few seconds, the hung
# call's included: its guard sees its parent gone. Only the rounds' groups are read: the worker's alarm
# shares the run's own group and waits out its time, which hang_clean then KILLs. Without the guard the
# rounds would run on, the hung call with them.
hang_start
worker="$(pgrep -P "${UPID:-1}" | paste -sd' ' -)" || worker=""
all="${pgids}"; pgids="$(tr , '\n' <<< "${all}" | grep -vx "${UPID:-1}" | paste -sd, -)" || pgids=""
hang_wait 30 -KILL "${worker:-none}"   # never 0: the test's own group
check "a KILL to the executing worker alone ends the rounds' group too, the hung call's included" "1|1|yes|yes|||yes" \
  "${started}|$(wc -w <<< "${worker}" | tr -d ' ')|$([[ -n "${pgids}" ]] && echo yes || echo "no rounds group seen")|$([[ -n "${hung}" ]] && echo yes || echo "no hung call seen")|${left}|${hung_after}|$( ((took <= 15)) && echo yes || echo "no, ${took}s")"
pgids="${all}"
hang_clean
rm -f "${P}/.swarm/upgrade.pid" "${P}/.swarm/inbox/conduct-e.upgrade"

# --- A restart is not begun with less than a round left before the run's end: its ctrl+c cannot be
# taken back. With nap's scale at 0.5 a round is 30 s, past this run's end, so no agent is sent a key,
# and each is named; the conductor, its restart refused before its claude exited, is told to carry on.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle
SCALE=0.5 WAIT_MS=1000 STOP_MS=20000 upgrade e
check "no restart begins too near the run's end: nothing is sent a key, each agent is named" "1||1|1|1" \
  "${rc}|$(calls 'pane send-keys')|$(grep -cx 'b1: left on 0.21.0: too near the end of the run to restart it' "${H}/out")|$(grep -cx 'b2: left on 0.21.0: too near the end of the run to restart it' "${H}/out")|$(calls 'agent prompt w:c' | grep -c 'could not restart you')"

# --- A conductor idle with its handover in that turns busy again (a watch woke it) holds its
# builders: b1, idle only once the conductor is busy, is not restarted, and is named for it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
sed -i.bak -e 's/"sc","status":"idle"/"sc","status":"busy"/' -e 's/"s1","status":"busy"/"s1","status":"idle"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2"
WAIT_MS=4000 upgrade e
check "b1 waits on its busy conductor and is named for it" "1||yes" \
  "${rc}|$(calls 'agent start b1')|$(has 'b1: left on 0.21.0: its conductor wrote its handover but stayed busy' "$(cat "${H}/out")")"
rm -f "${H}/onstart-b2"

# --- herdr's list failing mid-run is a round that waits, not one with nothing left: b1, held then,
# and its conductor are still moved once the list comes back.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
touch "${H}/listfail"; sed -i.bak 's/"s1","status":"busy"/"s1","status":"idle"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2"
upgrade e
rm -f "${H}/onstart-b2" "${H}/listfail" "${H}/listfail.count"
check "a failed list read does not end the run: b1 and the conductor are moved" "0|yes|yes" \
  "${rc}|$(has "b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")|$(has "conduct-e: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"

# --- herdr's list still failing at the end of the wait: the last round's list names b1 and the paused
# conductor as left, the conductor is told to carry on and let go, and the run fails.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle
printf '#!/bin/sh\ntouch "%s/listdown"\n' "${H}" > "${H}/onstart-b2"; chmod +x "${H}/onstart-b2"
WAIT_MS=2000 upgrade e
rm -f "${H}/onstart-b2" "${H}/listdown"
check "a list still down at the end fails the run, names b1 and the conductor, and lets the conductor go" "1|yes|yes|no" \
  "${rc}|$(has 'b1: left on 0.21.0' "$(cat "${H}/out")")|$(has 'conduct-e: left on 0.21.0' "$(cat "${H}/out")")|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)"

# --- A builder that leaves herdr's list between rounds is named as left, never forgotten.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle busy idle
printf '#!/bin/sh\nsed -i.bak "/^b1 /d" "%s/agents"\n' "${H}" > "${H}/onstart-b2"; chmod +x "${H}/onstart-b2"
WAIT_MS=20000 upgrade e   # ends once b1 is left, a round later; a limit a slow first round passes would end it on the time-limit line
rm -f "${H}/onstart-b2"; echo "b1 w:b1 s1" >> "${H}/agents"
check "b1, gone from herdr's list, is left and counted" "1|1|upgrade done: 2 moved, 1 left (exit 1)" \
  "${rc}|$(grep -cx "b1: left on 0.21.0: it left herdr's agent list before it was moved" "${H}/out")|$(tail -1 "${H}/out")"

# --- A paused conductor that leaves herdr's list before it writes its handover holds no builder:
# b1 and b2 are restarted.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; touch "${H}/nohandover"
printf '#!/bin/sh\nsed -i.bak "/^conduct-e /d" "%s/agents"\n' "${H}" > "${H}/onhandover"; chmod +x "${H}/onhandover"
upgrade e
rm -f "${H}/onhandover" "${H}/nohandover"; echo "conduct-e w:c sc" >> "${H}/agents"
check "the conductor is left for it, its marker gone, and its builders are moved" "1|yes|no|yes|yes" \
  "${rc}|$(has "conduct-e: left on 0.21.0: it left herdr's agent list while paused for its handover" "$(cat "${H}/out")")|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)|$(has "b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")|$(has "b2: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"

# --- An unknown read of Claude Code's list (a bad read) waits for the next round; nothing is left for it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo '2 s/^\[/X[/' > "${H}/flip"; echo '6 s/^X\[/[/' > "${H}/flip2"
upgrade e
check "the run, through four bad reads, moves every agent" "0|b1: 0.21.0 -> ${NEW}|b2: 0.21.0 -> ${NEW}|conduct-e: 0.21.0 -> ${NEW}" \
  "${rc}|$(grep -- ' -> ' "${H}/out" | paste -sd'|' -)"
# A bad read at the closed check skips no agent as closed, says so, and the run moves them all.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo '0 s/^\[/X[/' > "${H}/flip"; echo '1 s/^X\[/[/' > "${H}/flip2"
upgrade e
check "an unreadable Claude Code list at the check skips nobody, says so, and every agent moves" "0|0|1|3" \
  "${rc}|$(grep -c '^skipped (closed)' "${H}/out")|$(grep -cx "Claude Code's list of its sessions could not be read before the first round, so the closed check skipped no agent for a gone session" "${H}/out")|$(grep -c -- ' -> ' "${H}/out")"

# --- A run whose herdr list never reads fails, saying no agent was moved.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; touch "${H}/listdown"
WAIT_MS=500 upgrade e
rm -f "${H}/listdown"
check "it exits 1 and says so" "1|1|upgrade stopped (time limit): 0 moved, 0 left (exit 1); not moved: not known, as herdr's agent list was never read" \
  "${rc}|$(grep -cx "herdr's agent list could not be read during the run, so no agent was moved" "${H}/out")|$(tail -1 "${H}/out")"

# --- A conductor on its old version first seen at the end of the wait (the one round's read failed)
# is named as left, and the run fails.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; for n in b1 b2; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; touch "${H}/listfail1"
WAIT_MS=1 upgrade e
rm -f "${H}/listfail1"
check "it is left, never asked, and the run exits 1" "1|1|0" \
  "${rc}|$(grep -cx "conduct-e: left on 0.21.0: not reached before the end of the wait, never asked for a handover" "${H}/out")|$(calls 'agent prompt' | grep -c .)"

# --- A conductor already on this version that writes no handover is told to carry on, and kept, never
# left: only its held builder fails the run.
echo "${NEW}" > "${P}/.swarm/versions/conduct-e"; echo "${NEW}" > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"
claude_list idle idle idle; touch "${H}/nohandover"
WAIT_MS=300 upgrade e
check "it is kept on its version, its builder left, and nothing counts it as moved" "1|1|0|upgrade stopped (time limit): 0 moved, 1 left (exit 1); not moved: b2" \
  "${rc}|$(grep -cx "conduct-e: already on ${NEW}: no handover by the end of the wait, told to carry on as before" "${H}/out")|$(grep -c '^conduct-e: left on' "${H}/out")|$(tail -1 "${H}/out")"
rm -f "${H}/nohandover"

# --- status judges "old" by the running upgrade's version (its log's name), not its own.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; for n in b1 b2 b4; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
bash -c 'exec -a "swarm.sh upgrade" sleep 60' & fake=$!
echo "${fake} e ${P}/.swarm/upgrade-0.21.0.log" > "${P}/.swarm/upgrade.pid"
(cd "${P}" && env "${ENVV[@]}" bash "${SWARM}" status) > "${H}/out" 2>&1 || true
kill "${fake}" 2>/dev/null || true; rm -f "${P}/.swarm/upgrade.pid"
check "status lists the agents not on the running upgrade's version" "1" "$(grep -cx '  still on an old version: b1 b2 b4' "${H}/out")"

[[ ${fails} -eq 0 ]] || { cat "${H}/out"; exit 1; }
echo "all upgrade tests passed"
