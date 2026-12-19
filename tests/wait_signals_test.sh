#!/usr/bin/env bash
# wait_signals_test.sh — three things `swarm.sh wait` does on the bash, which its port must keep.
# (a) Signals: TERM, HUP and INT, sent to the pid of a running `wait <agent>` whose herdr agent wait
#     hangs, or to its whole process group, end it at once with 143, 129 and 130, and leave nothing of
#     the run going (wait_stoppable's traps end the herdr wait it started), an INT to the group aside.
# (b) The herdr refusal: outside a herdr pane (HERDR_ENV unset, or 0) every wait form but --lead prints
#     require_herdr's line and exits 1 before it calls herdr. `wait --past <sha> <slug> --until-report`
#     prints its own refusal first, as wait_command checks it before wait_body runs require_herdr.
# (c) The resume a wait sends on an API-error stop goes out once (resume_agent's deliver_prompt once),
#     with no settle after it, so no scaled 5 s nap: with SWARM_SLEEP_SCALE=1 a wait through its three
#     resumes still ends in under 15 s, which a settle per resume would nap alone. A tell, whose
#     deliver_prompt does settle, naps a scaled 5 s: under 5 s at SWARM_SLEEP_SCALE=0.01, 5 s or more at 1.
# herdr and gh are stubs on PATH; claude is tests/claude_stub.sh, which gives a session's state.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group || true; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# The project: agent a in pane w:1, which it recorded. With no agents.tsv line it has no Claude
# session, so wait takes herdr's agent wait (herdr_wait).
P="${ROOT}/proj"
mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${ROOT}/bin"; : > "${P}/.claude/swarm/config"
echo "w:1 a" > "${P}/.swarm/state/wait-a"
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/gh"
# herdr logs each call. Its agent wait waits for its parent, within's perl, to sleep, leaves ${UNDER_WAY}, then
# hangs on a sleep whose argument carries this run's pid, so the pgrep below never sees another copy of this test.
# The perl forks herdr before it sets its signal handlers, and sleeps only in the waitpid after them: a signal sent
# to the group before that ends the perl by default, and leaves herdr, in a group of its own, running.
UNDER_WAY="${ROOT}/under-way"
cat > "${ROOT}/bin/herdr" <<EOF
#!/bin/sh
echo "\$*" >> "${ROOT}/herdr.log"
case "\$1 \$2" in
  "agent list") echo '{"result":{"agents":[{"name":"a","agent_status":"working","pane_id":"w:1"}]}}' ;;
  "pane list")  echo '{"result":{"panes":[{"pane_id":"w:1"}]}}' ;;
  "agent wait") [ "\$HERDR_ENV" = 1 ] || { echo '{"result":{"agent":{"agent_status":"idle"}}}'; exit 0; }
                i=0
                while [ \$i -lt 200 ]; do case "\$(ps -o stat= -p \$PPID)" in [SI]*) break ;; esac; i=\$((i + 1)); sleep 0.1; done
                : > "${UNDER_WAY}"; exec sleep 39.$$ ;;
esac
EOF
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"

# (a) Signals. AT_ONCE: the most seconds from the signal to the exit that still count as at once; a wait
# that ran its hang out takes 39 s or more.
AT_ONCE=10
until_ok() { local end=$((SECONDS + $1)); shift; until "$@"; do (( SECONDS < end )) || return 1; sleep 0.1; done; }
left() { pgrep -f "sleep 39[.]$$\$" >/dev/null; }
gone() { ! left; }
# ended <pid> — <pid> has exited (a zombie, not yet reaped, has too).
ended() { local s; s="$(ps -o stat= -p "$1" 2>/dev/null || true)"; [[ -z "${s}" || "${s}" == Z* ]]; }
# signal_wait <SIG> <pid|group> — start `wait a` as the leader of a process group of its own, with INT
# and QUIT at their defaults (a script's background job starts with both ignored, and bash cannot trap
# a signal ignored at its start), send <SIG> to its pid or to its group once herdr's wait hangs, and
# print "<exit> <seconds> <hang left after 10 s: yes|no>".
signal_wait() {
  local pid code=0 t0 to took
  rm -f "${UNDER_WAY}"
  # shellcheck disable=SC2016 # perl expands these
  (cd "${P}" || exit 1
   exec env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" \
     perl -e '$SIG{INT} = $SIG{QUIT} = "DEFAULT"; setpgrp(0, 0) or exit 126; exec { $ARGV[0] } @ARGV or exit 127' \
     -- bash "${SWARM}" wait a 600000 >/dev/null 2>&1) &
  pid=$!; group_record "${pid}" "${ROOT}/groups"
  until_ok 30 test -e "${UNDER_WAY}" || true
  to="${pid}"; [[ "$2" != group ]] || to="-${pid}"
  t0=${SECONDS}; kill -"$1" -- "${to}" || true
  # A wait the signal did not end is KILLed past AT_ONCE, so a broken trap fails here (137) and never hangs the test.
  until_ok $((AT_ONCE + 5)) ended "${pid}" || stop_group "${pid}" "${ROOT}/groups" || true
  { wait "${pid}"; } 2>/dev/null || code=$?
  took=$((SECONDS - t0))   # before the poll below, which is no part of the wait's end
  # 10 s, far under the 39 s the hang lasts: a sleep the signal left running is still there.
  until_ok 10 gone || true
  echo "${code} ${took} $(left && echo yes || echo no)"
  stop_group "${pid}" "${ROOT}/groups" || true
  # A hang left running leads a group of within's making, outside the run's: end it by its pid.
  local p; for p in $(pgrep -f "sleep 39[.]$$\$" || true); do kill "${p}" 2>/dev/null || true; done
}
for to in pid group; do
  for s in TERM:143 HUP:129 INT:130; do
    read -r code took hang <<< "$(signal_wait "${s%:*}" "${to}")"
    check "a ${s%:*} to the ${to} of a hanging wait ends it with ${s#*:}" "${s#*:}" "${code}"
    check "a ${s%:*} to the ${to} of a hanging wait ends it at once (${took} s, at most ${AT_ONCE})" yes "$([[ ${took} -le ${AT_ONCE} ]] && echo yes || echo no)"
    # Not an INT to the group: within's perl takes that INT too, KILLs the herdr wait and exits 130, and
    # the wait's subshell, which ignores INT (bash starts each & job so), starts its next herdr wait
    # while wait_signal's kill_tree is still walking the tree, so that one is left to run out its step.
    # Ending it is a behaviour change, for a fix story of its own.
    [[ "${s}${to}" == INT:130group ]] || check "a ${s%:*} to the ${to} of a hanging wait leaves its herdr wait no longer running" no "${hang}"
  done
done

# (b) The herdr refusal, with HERDR_ENV unset and with HERDR_ENV=0. refused <env> <wait args...> —
# "<stderr>|exit <rc>|<herdr calls>".
refused() {
  local e="$1" out rc=0; shift
  : > "${ROOT}/herdr.log"
  if [[ "${e}" == unset ]]; then
    out="$(cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" wait "$@" 2>&1 >/dev/null)" || rc=$?
  else
    out="$(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV="${e}" PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" wait "$@" 2>&1 >/dev/null)" || rc=$?
  fi
  echo "${out}|exit ${rc}|$(wc -l < "${ROOT}/herdr.log" | tr -d ' ')"
}
NOT_HERDR="swarm: not running inside a herdr pane (HERDR_ENV != 1)"
for e in unset 0; do
  check "wait a, HERDR_ENV ${e}: require_herdr's line, exit 1, no herdr call" "${NOT_HERDR}|exit 1|0" "$(refused "${e}" a)"
  check "wait --stall a, HERDR_ENV ${e}: require_herdr's line, exit 1, no herdr call" "${NOT_HERDR}|exit 1|0" "$(refused "${e}" --stall a)"
  check "wait --idle a, HERDR_ENV ${e}: require_herdr's line, exit 1, no herdr call" "${NOT_HERDR}|exit 1|0" "$(refused "${e}" --idle a)"
  check "wait --until-report conduct-e, HERDR_ENV ${e}: require_herdr's line, exit 1, no herdr call" \
    "${NOT_HERDR}|exit 1|0" "$(refused "${e}" --until-report conduct-e)"
  check "wait --past <sha> a --until-report, HERDR_ENV ${e}: its own refusal first, exit 1, no herdr call" \
    "swarm: wait [--stall] --past <sha> <slug> waits on a builder; it takes no --until-report|exit 1|0" \
    "$(refused "${e}" --past abc123 a --until-report)"
done

# (c) The resume. Agent r, a conductor-role Claude agent (no goal rule on it) in pane w:2, whose session
# reads busy and whose pane shows a 529: each resume herdr takes (a reply with no status, which a settle
# would read the agent after) puts the same error back on the screen, so wait resumes it three times,
# then prints `stuck: api error` and exits 4. herdr's agent get reads it working, which ends a settle's
# first read: one scaled 5 s nap per resume.
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
echo '[{"sessionId":"sess-r","status":"busy"}]' > "${ROOT}/claude.json"
R="${ROOT}/resume"; mkdir -p "${R}/.claude/swarm" "${R}/.swarm/state" "${ROOT}/rbin"; : > "${R}/.claude/swarm/config"
echo "w:2 r" > "${R}/.swarm/state/wait-r"
printf '2026-12-16\tconduct\tr\tclaude\topus\thigh\tsess-r\n' > "${R}/.swarm/agents.tsv"
ERR='⏺ API Error: 529 Overloaded'
cat > "${ROOT}/rbin/herdr" <<EOF
#!/bin/sh
echo "\$*" >> "${ROOT}/rherdr.log"
case "\$1 \$2" in
  "agent list")   echo '{"result":{"agents":[{"name":"r","agent_status":"done","pane_id":"w:2"}]}}' ;;
  "pane list")    echo '{"result":{"panes":[]}}' ;;
  "agent wait")   echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent get")    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent read")   cat "${ROOT}/screen" ;;
  "agent prompt") printf '> %s\n%s\n\n> \n' "\$4" "${ERR}" >> "${ROOT}/screen"; echo '{"result":{}}' ;;
esac
EOF
cp "${ROOT}/bin/gh" "${ROOT}/rbin/gh"; chmod +x "${ROOT}/rbin/herdr"
# resumed <scale> — wait on r with SWARM_SLEEP_SCALE=<scale>: "<stdout>|exit <rc>|<resumes sent>|<seconds>".
resumed() {
  local out rc=0 t0
  : > "${ROOT}/rherdr.log"; printf '%s\n' '⏺ Running the tests.' "${ERR}" '' '> ' > "${ROOT}/screen"
  t0=${SECONDS}
  out="$(cd "${R}" && env -u SWARM_PROJECT HERDR_ENV=1 SWARM_SLEEP_SCALE="$1" SWARM_STALL_POLL_MS=200 \
    CLAUDE_STUB_AGENTS="${ROOT}/claude.json" PATH="${STUB_BIN}:${ROOT}/rbin:${PATH}" bash "${SWARM}" wait r 60000 2>/dev/null)" || rc=$?
  echo "${out}|exit ${rc}|$(grep -c '^agent prompt w:2 ' "${ROOT}/rherdr.log" || true)|$((SECONDS - t0))"
}
IFS='|' read -r out code sent took <<< "$(resumed 1)"
check "an API-error stop, SWARM_SLEEP_SCALE=1: three resumes, then stuck: api error, exit 4" "stuck: api error|exit 4|3" "${out}|${code}|${sent}"
check "an API-error stop, SWARM_SLEEP_SCALE=1: the resumes nap no settle, so the wait ends in under 15 s (${took} s)" \
  yes "$([[ ${took} -lt 15 ]] && echo yes || echo no)"

# The settle that a prompt without `once` goes through (tell's deliver_prompt, as the stub's reply
# carries no status) naps a scaled 5 s before its first read: under 5 s with SWARM_SLEEP_SCALE=0.01,
# 5 s or more with SWARM_SLEEP_SCALE=1. told <scale> — "exit <rc>|<prompts sent>|<seconds>".
echo '[{"sessionId":"sess-r","status":"idle"}]' > "${ROOT}/claude.json"
echo "Carry on." > "${ROOT}/nudge.md"
told() {
  local rc=0 t0
  : > "${ROOT}/rherdr.log"; printf '%s\n' '⏺ Done.' '' '> ' > "${ROOT}/screen"
  t0=${SECONDS}
  (cd "${R}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_SLEEP_SCALE="$1" \
    CLAUDE_STUB_AGENTS="${ROOT}/claude.json" PATH="${STUB_BIN}:${ROOT}/rbin:${PATH}" bash "${SWARM}" tell r nudge "${ROOT}/nudge.md" >/dev/null 2>&1) || rc=$?
  echo "exit ${rc}|$(grep -c '^agent prompt w:2 ' "${ROOT}/rherdr.log" || true)|$((SECONDS - t0))"
}
IFS='|' read -r code sent took <<< "$(told 0.01)"
check "a tell settled, SWARM_SLEEP_SCALE=0.01: sent once, exit 0" "exit 0|1" "${code}|${sent}"
check "a tell settled, SWARM_SLEEP_SCALE=0.01: the scaled nap ends it in under 5 s (${took} s)" yes "$([[ ${took} -lt 5 ]] && echo yes || echo no)"
IFS='|' read -r code sent took <<< "$(told 1)"
check "a tell settled, SWARM_SLEEP_SCALE=1: sent once, exit 0" "exit 0|1" "${code}|${sent}"
check "a tell settled, SWARM_SLEEP_SCALE=1: the nap takes 5 s or more (${took} s)" yes "$([[ ${took} -ge 5 ]] && echo yes || echo no)"

if [[ ${fails} -ne 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
