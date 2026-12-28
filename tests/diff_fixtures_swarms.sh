# shellcheck shell=bash
# diff_fixtures_swarms.sh — tests/diff_run.sh's fixtures for `swarm.sh swarms`: swarms (bin/lib/agents.sh)
# reads herdr's workspace, pane and agent lists, each cut at REPORT_SECONDS, and prints each
# `swarm-lead · <label>` workspace as a project with the workspaces it owns and their agents. A base
# that runs swarms in bash and Python and a head that runs it in the binary must print the same, exit
# the same way and make the same herdr calls. Each fixture lays out projects under the fixture root,
# each a folder with .claude/swarm/config, and a herdr stub (sh, no python3) that answers each list
# from a file. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# sw_hash <dir> — <dir>'s path hash, as path_hash in bin/lib/build.sh makes it.
sw_hash() {
  local crc
  crc="$(printf '%s' "$1" | cksum)"
  printf '%06x' $((${crc%% *} % 16777216))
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

# sw_masked <hash> — run swarms through ${R}/masked.sh, which prints <hash> in its stdout as <hash>: the
# hash is of a path under the fixture root, which differs between the two runs. Its exit and stderr
# are swarms' own.
sw_masked() {
  cat > "${R}/masked.sh" <<'MASKED'
out="$(bash "$1" swarms)" && rc=0 || rc=$?
printf '%s\n' "${out//$2/<hash>}"
exit "${rc}"
MASKED
  FX_CMD=(bash "${R}/masked.sh" "${TREE}/bin/swarm.sh" "$1")
}

# sw_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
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

# No swarm-lead workspace: swarms says no swarm runs here, after reading all three lists. Exit 0.
fx_swarms_no_lead() {
  sw_start
  sw_ws w1 "app · e1" "${R}/a/app"
  sw_agent w1:p1 conduct-e1
  sw_run
}

# A board kept outside the repo: e/web keeps board_dir = ~/web-board (after a board_dir = docs line,
# which the last one overrides), with HOME at ${R}/home, and its lead runs in that board. web · e10's
# pane is in e/web, whose board holds the lead's dir, so it is the web lead's. Exit 0.
fx_swarms_board_home() {
  sw_start
  sw_project "${R}/e/web" "board_dir = docs" "board_dir = ~/web-board   # outside the repo"
  mkdir -p "${R}/home/web-board"
  sw_ws L5 "swarm-lead · web" "${R}/home/web-board"
  sw_ws w10 "web · e10" "${R}/e/web"
  sw_agent w10:p1 conduct-e10
  sw_run
  FX_CWD="${R}/e/web"; FX_ENV=("HOME=${R}/home")
}

# The lead-agents record: app · lead-agents has its one pane in a worktree of a repo with no swarm
# config (x/other-wt/s9, skipped), so only a/app's record (.swarm/lead/agents-workspace) makes it
# a/app's. The record's second row names w6 with another label than herdr gives it, so w6 is no one's.
# Exit 0.
fx_swarms_record() {
  sw_start
  mkdir -p "${R}/a/app/.swarm/lead"
  printf 'w5\tapp · lead-agents\nw6\tapp · lead-agents\n' > "${R}/a/app/.swarm/lead/agents-workspace"
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_ws w5 "app · lead-agents" "${R}/x/other-wt/s9"
  sw_ws w6 "app · old" "${R}/x/other-wt/s9"
  sw_agent w5:p1 planner; sw_agent w6:p1 x6
  sw_run
}

# A label part that is the dir's name and its path hash: b/app's lead is `swarm-lead · app`, as
# project_label names it while no other app project runs, and app-<hash> · e3 kept the label it got
# while one did. Its pane is in a folder of a story worktree that has the config itself (b/app-wt/s3),
# which is b/app's. So the workspace is b/app's by its dir's name and hash alone, not the lead's label.
# The hash shows as <hash>. Exit 0.
fx_swarms_hash() {
  local h
  sw_start
  sw_project "${R}/b/app"; sw_project "${R}/b/app-wt/s3"
  mkdir -p "${R}/b/app-wt/s3/src"
  h="$(sw_hash "${R}/b/app")"
  sw_ws L3 "swarm-lead · app" "${R}/b/app"
  sw_ws w3 "app-${h} · e3" "${R}/b/app-wt/s3/src"
  sw_agent w3:p1 conduct-e3; sw_agent w3:p2 s3
  sw_run
  sw_masked "${h}"
}

# Two projects whose dirs share the name app: a/app's lead is `app`, b/app's `app-<hash>`. app · e1 in
# a/app is a/app's and app · e4 in b/app is b/app's, each by its dir's name, never by the label alone.
# Left out: app-000000 · e11 in b/app (a hash that is not b/app's), app-2 · e8 in a/app (a label that
# a/app's only starts), and app · e6 in c/app, where no lead runs. The hash shows as <hash>. Exit 0.
fx_swarms_shared_name() {
  local h
  sw_start
  sw_project "${R}/b/app"
  mkdir -p "${R}/c/app"
  h="$(sw_hash "${R}/b/app")"
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_ws L3 "swarm-lead · app-${h}" "${R}/b/app"
  sw_ws w1 "app · e1" "${R}/a/app"
  sw_ws w4 "app · e4" "${R}/b/app"
  sw_ws w11 "app-000000 · e11" "${R}/b/app"
  sw_ws w8 "app-2 · e8" "${R}/a/app"
  sw_ws w6 "app · e6" "${R}/c/app"
  sw_agent w1:p1 conduct-e1; sw_agent w4:p1 conduct-e4; sw_agent w11:p1 x11; sw_agent w8:p1 x8
  sw_agent w6:p1 x6
  sw_run
  sw_masked "${h}"
}

# Older labels with no ` · ` (notes, and a bare app) in a/app are left out; app · e1 there is a/app's.
# Exit 0.
fx_swarms_old_label() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_ws w7 "notes" "${R}/a/app"
  sw_ws w9 "app" "${R}/a/app"
  sw_ws w1 "app · e1" "${R}/a/app"
  sw_agent w7:p1 x7; sw_agent w9:p1 x9; sw_agent w1:p1 conduct-e1
  sw_run
}

# A pane in a worktree of a repo with no swarm config (x/other-wt/s9) is skipped: app · e5's first
# pane is there, so its dir is its second pane's, a/app, and it is a/app's. app · e9 has only that pane,
# so no dir, and is left out. Exit 0.
fx_swarms_unconfigured_worktree() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_ws w5 "app · e5" "${R}/x/other-wt/s9" "${R}/a/app"
  sw_ws w9 "app · e9" "${R}/x/other-wt/s9"
  sw_agent w5:p1 conduct-e5; sw_agent w9:p1 conduct-e9
  sw_run
}

# Agents with no name: the lead's own shows as `L1:p1 (no name)`, and so does app · e1's, beside a
# named one. An agent with neither a name nor a pane is skipped. Exit 0.
fx_swarms_no_name() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_ws w1 "app · e1" "${R}/a/app"
  sw_agent L1:p1; sw_agent w1:p1 conduct-e1; sw_agent w1:p2
  SW_AGENTS+=',{"agent_status":"idle"}'
  sw_run
}

# An agent list that is not JSON: swarms fails, naming the agent list, once it has read all three.
fx_swarms_not_json() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_run
  echo 'not json' > "${R}/lists/agent"
}

# No pane list (herdr fails it): swarms fails, naming the pane list, and reads no agent list.
fx_swarms_no_list() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_run
  rm "${R}/lists/pane"
  FX_CALLS=("herdr workspace list" "herdr pane list")
}

# The workspace list stalls far past SWARM_REPORT_SECONDS=1: swarms fails, saying it was cut after 1 s,
# and reads no other list. The cut list is the first, so no read before it can use up the second on a
# loaded machine. No call is named: a shim cut before it logs its call leaves none on both trees.
fx_swarms_cut() {
  sw_start
  sw_ws L1 "swarm-lead · app" "${R}/a/app"
  sw_run
  : > "${R}/lists/workspace.sleep"
  FX_ENV=(SWARM_REPORT_SECONDS=1); FX_CALLS=()
}
