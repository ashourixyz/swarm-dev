#!/usr/bin/env bash
# step_up_signal_test.sh — what an interrupted step-up, resume and restart leave behind. The step-up and
# its resume run in the binary (cmd/swarm/step_up.go), the restart in bash.
# A by-hand step-up, a _step-up (ladder_step's), a step-up --resume and a restart each run on a stand-in
# project with herdr's agent start stalled on a FIFO, as the leader of a process group of its own, and
# each gets TERM, INT and HUP in turn, sent to that group as Ctrl-C or a pane's close sends them. Once
# the group is empty it checks: the exit (128 + the signal's number, but STEP_UP_PARTWAY, 4, with its
# text through _step-up); one step-up:failed line, ok (exit <n>), for each step-up form; the .step-up
# marker kept with closed; one note to the listed conductor, but none on a resume; no temp file left
# under TMPDIR (the rung's and restart_run's copy of its start's stderr among them); and the step
# lock gone after a resume or a restart. One more case TERMs a step-up while the old builder's pane
# close is stalled, and checks the same records for what the step-up does there.
# The by-hand step-up, the resume and the restart are logged commands: main runs them in a background
# subshell, exits 128+N at once on the signal (main_signal), and TERMs that subshell too (kill_tree),
# which the group's signal has already reached. The binary ignores every signal after its first
# (cmd/swarm/signals.go's stopContext), as restart's exit_on_signals does, so that second TERM cuts
# neither one's failure short. Under an INT, what ends the logged form first depends on timing and the
# bash: its own INT catch (exit 130: the binary's, or restart_run's trap as bash 5 runs it), main's TERM
# (exit 143, as on bash 3.2), or neither before the TERM to the start's herdr ends the start (start
# failed). Each is one failed line. _step-up is not logged: dispatch execs the binary in swarm.sh's place,
# so the group's signal reaches the binary alone, and its exit, STEP_UP_PARTWAY, is the run's.
# herdr, gh and claude (tests/claude_stub.sh) are stubs on PATH. herdr logs each call and lists the
# agents in ${ROOT}/agents ("<name> <pane>" lines, all idle); a pane or tab close leaves only the
# conductor, conduct-e1 in w:c1. While ${ROOT}/stall names start (agent start) or close (pane or tab
# close), that call leaves ${ROOT}/under-way and blocks on the FIFO ${ROOT}/fifo, which nothing writes.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group || true; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TZ=UTC
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"; echo '[]' > "${CLAUDE_STUB_AGENTS}"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/projects"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
mkfifo "${ROOT}/fifo"

printf '#!/bin/sh\nH="%s"\n' "${ROOT}" | tee "${STUB_BIN}/gh" > "${STUB_BIN}/herdr"
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 10) + 1)); echo "$n" > "$H/n"; }
stall() { if [ "$(cat "$H/stall" 2>/dev/null)" = "$1" ]; then : > "$H/under-way"; read -r _ < "$H/fifo"; fi; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane run"|"pane wait-output") [ -n "$3" ] || exit 1 ;;
  "tab list")     echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"e1"}]}}' ;;
  "tab close"|"pane close") stall close; echo "conduct-e1 w:c1" > "$H/agents" ;;
  "agent start")  stall start; echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get")    awk -v p="$3" '$2 == p { f = 1 } END { exit !f }' "$H/agents" || exit 1
                  echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" ;;
esac
EOF
cat >> "${STUB_BIN}/gh" <<'EOF'
case "$1 $2 $*" in
  "pr list "*"--state all"*) echo '[{"state":"OPEN","url":"https://github.com/o/proj/pull/5","autoMergeRequest":null}]' ;;
  "pr list "*) echo "https://github.com/o/proj/pull/5" ;;
esac
EOF
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"

# A project whose board is in its repo: story s1, in epic e1, building in its worktree, with conduct-e1
# this project's conductor (its tab recorded).
P="${ROOT}/proj"; WT="${ROOT}/proj-wt/s1"; T="${ROOT}/tmp"
"${GIT[@]}" init -q --bare "${ROOT}/origin.git"
"${GIT[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
mkdir -p "${P}/docs/stories" "${P}/.claude/swarm" "${P}/.swarm/state"
printf '%s\n' --- "status: ready" "kind: code" "epic: e1" --- "" "# s1" "" "**Done when:**" "- it holds" > "${P}/docs/stories/s1.md"
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init && "${GIT[@]}" -C "${P}" push -q origin main
"${GIT[@]}" -C "${P}" worktree add -q -b story/s1 "${WT}" origin/main
echo "escalate_ladder = sonnet,opus,fable" > "${P}/.claude/swarm/config"
printf '%s\n' "w:c1 conduct-e1" "w:1 s1" > "${P}/.swarm/state/e1"

# build_on [listed] — s1's builder is a sonnet build in pane w:1 (listed, or gone with listed=no), with
# no step-up, lock, events or notes left from the case before.
build_on() {
  printf '2026-10-01\tcode\ts1\tclaude\tsonnet\thigh\tsess-1\n' > "${P}/.swarm/agents.tsv"
  if [[ "${1:-yes}" == yes ]]; then printf '%s\n' "conduct-e1 w:c1" "s1 w:1" > "${ROOT}/agents"; else echo "conduct-e1 w:c1" > "${ROOT}/agents"; fi
  rm -rf "${P}/.swarm/events.tsv" "${P}/.swarm/briefs/s1".* "${P}/.swarm/locks" "${P}/.swarm/inbox"; : > "${ROOT}/herdr.log"
}

until_ok() { local end=$((SECONDS + $1)); shift; until "$@"; do (( SECONDS < end )) || return 1; sleep 0.1; done; }
ended() { local s; s="$(ps -o stat= -p "$1" 2>/dev/null || true)"; [[ -z "${s}" || "${s}" == Z* ]]; }
group_gone() { ! pgrep -g "$1" >/dev/null; }
no_later() { ! compgen -G "${P}/.swarm/inbox/*.later" >/dev/null; }

# signal_run <SIG> <stall> <args>... — run swarm.sh <args> from the lead's pane as the leader of a
# process group of its own, INT and QUIT at their defaults (a script's background job starts with both
# ignored, and bash cannot trap a signal ignored at its start), with TMPDIR an empty folder of its own and
# herdr's <stall> call stalled; send <SIG> to the group once that call is under way, then wait for the
# group to empty and the note's later wake check to end; a stall never reached, or a group still there
# 60 s after the run ended, is a FAIL. Sets RC (the exit) and OUT (its output).
signal_run() {
  local sig="$1" pid
  echo "$2" > "${ROOT}/stall"; shift 2
  rm -f "${ROOT}/under-way"; rm -rf "${T}"; mkdir "${T}"
  # shellcheck disable=SC2016 # perl expands these
  (cd "${P}" || exit 1
   exec env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead TMPDIR="${T}" SWARM_NOTE_WAKE_SECS=1 \
     PATH="${STUB_BIN}:${PATH}" perl -e '$SIG{INT} = $SIG{QUIT} = "DEFAULT"; setpgrp(0, 0) or exit 126; exec { $ARGV[0] } @ARGV or exit 127' \
     -- bash "${SWARM}" "$@" > "${ROOT}/out" 2>&1) &
  pid=$!; group_record "${pid}" "${ROOT}/groups"
  until_ok 60 test -e "${ROOT}/under-way" || { echo "FAIL swarm.sh $*: herdr's stalled $(cat "${ROOT}/stall") call was never reached"; fails=$((fails + 1)); }
  rm -f "${ROOT}/stall"
  kill -"${sig}" -- "-${pid}" 2>/dev/null || true
  # A run the signal did not end is KILLed, so a broken trap fails here (137) and never hangs the test.
  until_ok 60 ended "${pid}" || stop_group "${pid}" "${ROOT}/groups" || true
  RC=0; wait "${pid}" 2>/dev/null || RC=$?
  until_ok 60 group_gone "${pid}" || { echo "FAIL swarm.sh $* (${sig}): its group outlived it by 60 s: $(pgrep -lg "${pid}" | paste -sd, -)"; fails=$((fails + 1)); }
  until_ok 20 no_later || true
  stop_group "${pid}" "${ROOT}/groups" || true
  OUT="$(cat "${ROOT}/out")"
}

# logged_int <sig> <lines> — a logged form's failed lines, with each of its two outcomes under INT (the
# header above) read as one; as they are under any other <sig>.
logged_int() {
  [[ "$1" == INT ]] || { echo "$2"; return; }
  sed -E 's/ok \((exit 130|exit 143|start failed)\)/ok (exit 130, exit 143 or start failed)/g' <<< "$2"
}
failed_lines() { awk -F'\t' '$2 == "step-up:failed" && $3 == "s1" { print $5 }' "${P}/.swarm/events.tsv" 2>/dev/null | no_version | paste -sd, -; }
notes() { awk -F'\t' '$2 == "tell:note" && $3 == "conduct-e1" { n++ } END { print n + 0 }' "${P}/.swarm/events.tsv" 2>/dev/null; }
marker() {
  local m="${P}/.swarm/briefs/s1.step-up"
  if [[ ! -e "${m}" ]]; then echo gone; elif grep -qx closed "${m}"; then echo "kept, closed"; else echo "kept, not closed"; fi
}
temps() { local l; l="$(ls -A "${T}")"; echo "${l:-none}"; }
lock() { if [[ -e "${P}/.swarm/locks/step-up-s1" ]]; then echo held; else echo gone; fi; }
PARTWAY="step-up failed: s1 stopped after its builder was closed"

for sig in TERM INT HUP; do
  case "${sig}" in TERM) n=143 ;; INT) n=130 ;; HUP) n=129 ;; esac
  line="ok (exit ${n})"; [[ "${sig}" != INT ]] || line="ok (exit 130, exit 143 or start failed)"

  build_on
  signal_run "${sig}" start step-up s1 stalled
  check "a by-hand step-up ${sig}ed in its rung's start exits ${n}, logs one failed line, keeps its closed marker, notes conduct-e1 once and leaves no temp file" \
    "${n}|${line}|kept, closed|1|none" "${RC}|$(logged_int "${sig}" "$(failed_lines)")|$(marker)|$(notes)|$(temps)"

  # The marker that step-up kept: the lead's resume of it.
  signal_run "${sig}" start step-up --resume s1
  check "a step-up --resume ${sig}ed in its rung's start exits ${n}, logs one more failed line, keeps the marker, notes no one, frees its lock and leaves no temp file" \
    "${n}|${line},${line}|kept, closed|1|gone|none" "${RC}|$(logged_int "${sig}" "$(failed_lines)")|$(marker)|$(notes)|$(lock)|$(temps)"

  build_on
  signal_run "${sig}" start _step-up s1 stalled
  check "a _step-up ${sig}ed in its rung's start exits STEP_UP_PARTWAY (4), says so, logs one failed line, keeps its closed marker, notes conduct-e1 once and leaves no temp file" \
    "4|yes|ok (exit ${n})|kept, closed|1|none" "${RC}|$(has "${PARTWAY}" "${OUT}")|$(failed_lines)|$(marker)|$(notes)|$(temps)"

  build_on no
  signal_run "${sig}" start restart s1
  check "a restart ${sig}ed in its fresh builder's start exits ${n}, logs no failed line, leaves no marker, frees its lock and leaves no temp file" \
    "${n}||gone|gone|none" "${RC}|$(failed_lines)|$(marker)|$(lock)|$(temps)"
done

# Inside the close: the old builder's pane close stalls, so the TERM lands before close_end has run
# (STEP_UP_CLOSED and CLOSE_PANE_KEPT both unset). step_up_failed reads that as a failure partway, not a
# refusal: one failed line, the marker kept (not closed, as the close never ended), the note sent, and
# no rung started.
build_on
signal_run TERM close step-up s1 stalled
check "a by-hand step-up TERMed inside the old builder's close exits 143, logs one failed line, keeps its marker unclosed, notes conduct-e1 once, starts no rung and leaves no temp file" \
  "143|ok (exit 143)|kept, not closed|1|0|none" \
  "${RC}|$(failed_lines)|$(marker)|$(notes)|$(grep -c '^agent start' "${ROOT}/herdr.log" || true)|$(temps)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
