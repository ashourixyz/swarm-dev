# shellcheck shell=bash
# diff_fixtures_swarms.sh — tests/speed_run.sh's fixtures for `swarm.sh swarms`: swarms (bin/lib/agents.sh)
# reads herdr's workspace, pane and agent lists, each cut at REPORT_SECONDS, and prints each
# `swarm-lead · <label>` workspace as a project with the workspaces it owns and their agents. A base
# that runs swarms in bash and Python and a head that runs it in the binary must print the same, exit
# the same way and make the same herdr calls. Each fixture lays out projects under the fixture root,
# each a folder with .claude/swarm/config, and a herdr stub (sh, no python3) that answers each list
# from a file. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# sw_start — the fixture root as pwd -P prints it in R, as herdr gives a pane cwd and swarms compares a
# board made real, then the project a/app, empty lists and the stub.
sw_start() {
  R="$(cd "${ROOT}" && pwd -P)"
  SW_WS="" SW_PANES="" SW_AGENTS=""
  mkdir -p "${R}/lists"
  sw_project "${R}/a/app"
  sw_stub
}

# sw_stub — write ${R}/herdr-stub: `<kind> list` prints ${R}/lists/<kind>, after sleeping far past
# the cut when ${R}/lists/<kind>.sleep is there; a list with no file, and every other call, fails.
sw_stub() {
  printf '#!/bin/sh\nL="%s"\n' "${R}/lists" > "${R}/herdr-stub"
  cat >> "${R}/herdr-stub" <<'STUB'
{ [ "$2" = list ] && [ -f "$L/$1" ]; } || exit 1
[ ! -e "$L/$1.sleep" ] || sleep 60
cat "$L/$1"
STUB
  chmod +x "${R}/herdr-stub"
}

# sw_project <dir> [config line...] — a swarm project at <dir>: its .claude/swarm/config holds the
# lines given, and is empty with none.
sw_project() {
  local d="$1"; shift
  mkdir -p "${d}/.claude/swarm"
  : > "${d}/.claude/swarm/config"
  [[ $# -eq 0 ]] || printf '%s\n' "$@" > "${d}/.claude/swarm/config"
}

# sw_ws <id> <label> [pane cwd...] — a workspace, and one pane in it per cwd, <id>:p1 first.
sw_ws() {
  local id="$1" label="$2" n=0 c; shift 2
  SW_WS+="${SW_WS:+,}{\"workspace_id\":\"${id}\",\"label\":\"${label}\"}"
  for c in "$@"; do
    n=$((n + 1))
    SW_PANES+="${SW_PANES:+,}{\"pane_id\":\"${id}:p${n}\",\"workspace_id\":\"${id}\",\"cwd\":\"${c}\"}"
  done
}

# sw_agent <pane> [name] — an agent in <pane>, its workspace named; with no name, the entry has none.
sw_agent() {
  local name=""
  [[ -z "${2-}" ]] || name="\"name\":\"$2\","
  SW_AGENTS+="${SW_AGENTS:+,}{${name}\"pane_id\":\"$1\",\"workspace_id\":\"${1%%:*}\",\"agent_status\":\"idle\"}"
}

# sw_run — write the three lists and set the command: `swarm.sh swarms` from ${R}/a/app, which reads
# each list once. A fixture that runs from elsewhere sets FX_CWD after it. A tree with a swarms marker
# builds its binary here, in the build, so a run times swarms and not the build.
sw_run() {
  printf '{"result":{"workspaces":[%s]}}\n' "${SW_WS}" > "${R}/lists/workspace"
  printf '{"result":{"panes":[%s]}}\n' "${SW_PANES}" > "${R}/lists/pane"
  printf '{"result":{"agents":[%s]}}\n' "${SW_AGENTS}" > "${R}/lists/agent"
  ! tree_runs "${TREE}" swarms || sw_bin > /dev/null 2>&1 || true
  FX_CWD="${R}/a/app"; FX_HERDR="${R}/herdr-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" swarms)
  FX_CALLS=("herdr workspace list" "herdr pane list" "herdr agent list")
}

# sw_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as speed_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
sw_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# Owned by dir, and the speed row: a/app's lead runs in a/app/docs, so its dir is a/app. app · e1's
# one pane is in a folder of a story worktree (a/app-wt/s1/src, which has no config of its own), and
# app · e2's in a/app: both are a/app's, the lead's workspace first. Exit 0.
fx_swarms() {
  sw_start
  mkdir -p "${R}/a/app/docs" "${R}/a/app-wt/s1/src"
  sw_ws w1 "app · e1" "${R}/a/app-wt/s1/src"
  sw_ws L1 "swarm-lead · app" "${R}/a/app/docs"
  sw_ws w2 "app · e2" "${R}/a/app"
  sw_agent w1:p1 conduct-e1; sw_agent w1:p2 s1; sw_agent w2:p1 conduct-e2
  sw_run
}
