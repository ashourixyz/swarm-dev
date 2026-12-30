# shellcheck shell=bash
# diff_fixtures_test_running.sh — tests/speed_run.sh's fixtures for test_running (bin/lib/agents.sh) and
# the stuck: lines' test-run read (cmd/swarm/lead_stuck.go): whether a test suite runs under an agent's pane, over herdr's
# process info for the pane and one ps read. A base tree runs panes.py's test_running in an inline
# Python program; a head tree with the binary's _test-running entry (its marker under bin/ported/) runs
# that. Each fixture answers herdr's process info with a stub and ps with a stub that prints a fixed
# process tree: the pane's shell 4242 and another pane's shell 5555, with a claude under one of them, a
# bash under the claude and a make test under the bash. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# TR_SHELL and TR_OTHER: the pane's shell and another pane's, as the stub ps lists them.
TR_SHELL=4242
TR_OTHER=5555
# TR_SESSION: the session agents.tsv gives the builder, busy in the claude stub's list.
TR_SESSION=sess-test-running
# TR_INFO: herdr pane process-info's answer for the pane, its shell TR_SHELL.
TR_INFO='{"result":{"process_info":{"shell_pid":4242,"foreground_job":null}}}'
# TR_H: the head of the lead fixture's PR.
TR_H=1111111111111111111111111111111111111111

# tr_ps <shell> — the stub ps, ${ROOT}/bin/ps, and its two reads: `-A -o pid=,ppid=,etime=,command=`
# prints a tree with a make test three levels under <shell> (claude, then a bash, then the run), and
# `-A -o pid=,comm=` the same pids' names, which longest_child (internal/longestchild) reads. Any other call runs the real ps.
tr_ps() {
  mkdir -p "${ROOT}/bin"
  printf '%s\n' "    1     0 10-00:00:00 /sbin/launchd" "${TR_SHELL}     1    02:00:00 -zsh" \
    "${TR_OTHER}     1    02:00:00 -bash" " 6000  $1    01:59:00 claude" " 6001  6000    01:00:00 /bin/bash -c make test JOBS=4" \
    " 6100  6001    00:30:00 make test JOBS=4" > "${ROOT}/ps-full.txt"
  printf '%s\n' "    1 launchd" "${TR_SHELL} zsh" "${TR_OTHER} bash" " 6000 claude" " 6001 bash" " 6100 make" \
    > "${ROOT}/ps-comm.txt"
  { printf '#!/bin/sh\nR=%q; PS=%q\n' "${ROOT}" "$(command -v ps)"
    cat <<'STUB'
case "$*" in
  "-A -o pid=,ppid=,etime=,command=") cat "${R}/ps-full.txt" ;;
  "-A -o pid=,comm=") cat "${R}/ps-comm.txt" ;;
  *) exec "${PS}" "$@" ;;
esac
STUB
  } > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
}

# tr_project — a project at ${ROOT}/proj with story tr on the board and its builder tr in pane w:p1,
# busy in Claude Code's list (the claude stub, first on PATH with the stub ps; idle when given), and the
# command's cwd there.
tr_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# tr\n' > "${P}/docs/stories/tr.md"
  printf 'w:p1 tr\n' > "${P}/.swarm/state/tab"
  printf '2026-12-01\tcode\ttr\tclaude\topus\thigh\t%s\n' "${TR_SESSION}" > "${P}/.swarm/agents.tsv"
  # Its own claude stub, as tests/speed_run_test.sh runs the fixtures on a copy without tests/claude_stub.sh:
  # `agents --json` prints the session list, and any other call fails.
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\ncat %q\n' "${ROOT}/claude.json" > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/bin/claude"
  printf '[{"sessionId":"%s","status":"%s"}]\n' "${TR_SESSION}" "${1:-busy}" > "${ROOT}/claude.json"
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
}

# tr_herdr <process info> [agent status] — the herdr stub: an agent list with tr in w:p1 (working unless
# given), <process info> for any pane's process-info, an empty pane read and an empty result for the
# rest.
tr_herdr() {
  { printf '#!/bin/sh\nINFO=%q; ST=%q\n' "$1" "${2:-working}"
    cat <<'STUB'
case "$1 $2" in
  "agent list") printf '{"result":{"agents":[{"name":"tr","agent_status":"%s","pane_id":"w:p1"}]}}\n' "${ST}" ;;
  "pane process-info") printf '%s\n' "${INFO}" ;;
  "agent read") ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
}

# tr_stall <process info> <shell of the run> — `swarm.sh wait --stall tr 1` on a builder quiet for two
# hours (its story started then, and the wait too, by SWARM_WAIT_STARTED), with the make test in the
# stub ps under <shell>. A 1 ms timeout gives settle one pass, so the calls are the same on every run:
# the stall check reads the pane's process info once, and so does the quiet-pane check after it.
tr_stall() {
  local ago
  tr_project
  tr_ps "$2"
  tr_herdr "$1"
  ago="$(($(date +%s) - 7200))"
  printf '%s\tstory\ttr\tw:lead\tok\n' "$(perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(shift))' "${ago}")" \
    > "${P}/.swarm/events.tsv"
  FX_ENV+=("SWARM_WAIT_STARTED=${ago}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" wait --stall tr 1)
  FX_CALLS=("herdr pane process-info --pane w:p1")
}

# A make test under the pane's shell, three levels down: work, so no stall; the wait runs out busy.
fx_test_running_pane() { tr_stall "${TR_INFO}" "${TR_SHELL}"; }
