# shellcheck shell=bash
# diff_fixtures_next_pane.sh — tests/diff_run.sh's body fixture for next_pane (bin/lib/agents.sh), which
# the binary's _next-pane entry (cmd/swarm/next_pane.go, internal/nextpane) runs. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with bin/ported/_next-pane runs
# its binary straight, with the arguments next_pane hands it, never through swarm.sh, whose own start runs
# awk; an older tree runs `swarm.sh _pane`, the hook that calls the bash. Each case is a project of its
# own under ${ROOT}/<case>, with a herdr stub (start_herdr_stub, tests/diff_fixtures_start.sh) keeping its
# state in ${ROOT}/<case>/h, picked by the NP_CASE the command sets. The command prints each case's exit
# code and pane, then NP_DONE, which its FX_EXPECT names. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# NP_DONE: the line the body prints once every case has run.
NP_DONE="next pane body: done"

# np_case <case> — the project ${ROOT}/<case>/proj, a git repo with an empty config and a tab record
# folder, and its herdr stub's state folder ${ROOT}/<case>/h, whose stub is ${ROOT}/stubs/<case>.
np_case() {
  local p="${ROOT}/$1/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${ROOT}/$1/h" "${ROOT}/stubs"
  git -C "${p}" init -q
  : > "${p}/.claude/swarm/config"
  start_herdr_stub "${ROOT}/stubs/$1" "${ROOT}/$1/h"
}

# NP_CHECK: the body's program, after np_pane <project> <tab> <cwd> <name>, the tree's way of opening a
# pane. Its words are NP_DONE, then one <case>|<lead>|<cwd> word a case: <lead> 1 runs it as the lead's
# own start (HERDR_SOCKET_PATH set, and no HERDR_WORKSPACE_ID, so the older tree's lead_rename sends
# herdr nothing), and <cwd> is the pane's folder, the project's when empty. Each case runs from its
# project, as tab t and agent a.
# shellcheck disable=SC2016 # the program's own $1 and names
NP_CHECK='done_line="$1"; shift
for c in "$@"; do
  IFS="|" read -r name lead cwd <<< "${c}"
  p="$(cd "${NP_ROOT}/${name}/proj" && pwd -P)"
  rc=0
  if [[ "${lead}" == 1 ]]; then
    out="$(cd "${p}" && NP_CASE="${name}" HERDR_SOCKET_PATH="${NP_ROOT}/sock" HERDR_WORKSPACE_ID= np_pane "${p}" t "${cwd:-${p}}" a)" || rc=$?
  else
    out="$(cd "${p}" && NP_CASE="${name}" np_pane "${p}" t "${cwd:-${p}}" a)" || rc=$?
  fi
  printf "%s %s %s\n" "${name}" "${rc}" "${out}"
done
printf "%s\n" "${done_line}"'

# The four cases, then NP_DONE: (stale) tab t's record holds a pane of workspace x, still live, so t has
# no room and the pane opens as t-2 in w; (dead) t's record holds w:8, which herdr no longer lists, and
# w:9, so w:8 is pruned and w:9 split right; (outside) the lead's start of a pane outside the
# project makes `proj · lead-agents`, records it and keeps its placeholder, relabelled lead-agents,
# ahead of the pane; (lock) the lead's start finds .swarm/lead/agents-workspace.lock two minutes old,
# clears it, makes the workspace and closes its placeholder. Each project's tab records, the lead-agents
# record and the lock are files the run compares.
fx_next_pane_body() {
  local cases=("stale||" "dead||" "outside|1|${ROOT}/elsewhere" "lock|1|")
  np_case stale; printf '%s\n' "x:1 old" > "${ROOT}/stale/proj/.swarm/state/t"
  echo "x:1 /else x" > "${ROOT}/stale/h/panes"
  np_case dead
  printf '%s\n' "w:8 gone" "w:9 kept" > "${ROOT}/dead/proj/.swarm/state/t"
  printf '%s\n' "w:9 ${ROOT}/dead/proj w" > "${ROOT}/dead/h/panes"; echo 9 > "${ROOT}/dead/h/n"
  np_case outside; mkdir -p "${ROOT}/elsewhere"
  np_case lock; mkdir -p "${ROOT}/lock/proj/.swarm/lead/agents-workspace.lock"
  touch -t "$(date -r "$(( $(date +%s) - 120 ))" +%Y%m%d%H%M.%S 2>/dev/null || date -d "@$(( $(date +%s) - 120 ))" +%Y%m%d%H%M.%S)" \
    "${ROOT}/lock/proj/.swarm/lead/agents-workspace.lock"
  ( cd "${ROOT}" && python3 -c 'import socket; socket.socket(socket.AF_UNIX).bind("sock")' )
  printf '%s\n' '#!/bin/sh' "exec \"${ROOT}/stubs/\${NP_CASE}\" \"\$@\"" > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="${NP_DONE}"
  FX_ENV=(HERDR_ENV=1 HERDR_WORKSPACE_ID=w "NP_ROOT=${ROOT}")
  FX_CALLS=("herdr tab create --workspace w --cwd <root>/stale/proj --label t-2" "herdr pane split w:9 --direction right"
    "herdr workspace create" "herdr tab rename L:t lead-agents" "herdr tab close L:t")
  if [[ -f "${TREE}/bin/ported/_next-pane" ]]; then
    FX_ENV+=("NP_BIN=$(moved_bin)" "SWARMDEV_HOME=${TREE}")
    # shellcheck disable=SC2016 # the program expands NP_BIN
    FX_CMD=(bash -c 'np_pane() { "${NP_BIN}" _next-pane "$1" "$1/.swarm/state" "$1/.swarm/lead" " · " 4 "" "${@:2}"; }
'"${NP_CHECK}" _ "${NP_DONE}" "${cases[@]}")
  else
    FX_ENV+=("NP_TREE=${TREE}")
    # shellcheck disable=SC2016 # the program expands NP_TREE
    FX_CMD=(bash -c 'np_pane() { bash "${NP_TREE}/bin/swarm.sh" _pane "${@:2}"; }
'"${NP_CHECK}" _ "${NP_DONE}" "${cases[@]}")
  fi
}
