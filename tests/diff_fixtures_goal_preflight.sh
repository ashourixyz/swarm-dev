# shellcheck shell=bash
# diff_fixtures_goal_preflight.sh — tests/diff_run.sh's body fixture for goal_preflight (bin/lib/build.sh),
# which the binary's _goal-preflight entry (cmd/swarm/goal_preflight.go, internal/goal's Preflight) runs:
# with goal = 3, story s's goal condition, printed, after Claude Code's version check against
# internal/goal's MinClaude, with diff_fixtures_start.sh's claude stub. A tree with
# bin/ported/_goal-preflight runs its binary straight, with the frame set here, never through swarm.sh,
# whose own start runs awk, so tests/nopy_list.txt can bar python3 and awk for it. An older tree runs its
# own bash goal_preflight, sourced from bin/lib/build.sh, agents.sh and binary.sh with the frame's globals
# as bin/swarm.sh sets them, and prints PREFLIGHT_GOAL. Once the entry is on main every base has the
# marker, so that side runs only on the PR that ported it. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: goal_preflight for story s, whose Done when has an item, in project ROOT/proj with its board
# outside git's reach (BOARD_IN_REPO=0), so the goal names the board's own path. Its stdout is the
# condition, whole, on one line (FX_EXPECT, with the fixture root as diff_run.sh masks it, <root>).
fx_goal_preflight_body() {
  local p bin reply
  reply="When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."
  mkdir -p "${ROOT}/proj/.claude/swarm" "${ROOT}/proj/docs/stories"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  echo "goal = 3" > "${p}/.claude/swarm/config"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# s" "" "Scope." "" "**Done when:**" "- DW-ONE holds" \
    > "${p}/docs/stories/s.md"
  start_claude_stub "${ROOT}/bin"
  FX_CWD="${p}"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}")
  FX_EXPECT="Every item under **Done when:** and **From review**, if any, in <root>/proj/docs/stories/s.md (your brief's story, already in this session) holds and is shown in this session. ${reply} If the story cannot be done, reply \`IMPOSSIBLE: <why>\` and stop; that reply meets this goal. The goal is met once all of the above holds and you have replied, or stop after 3 more turns."
  FX_CALLS=("herdr agent list")
  bin="$(moved_bin)"
  if tree_runs "${TREE}" _goal-preflight; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_IN_REPO=0
      SWARMDEV_CFG_goal=3 SWARMDEV_SRC_goal=config)
    FX_CMD=("${bin}" _goal-preflight "" s "${p}/docs/stories/s.md" "${reply}")
    return 0
  fi
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'PROJECT_DIR="$2" BOARD="$2/docs" SWARM_HOME="$1"
source "$1/bin/lib/agents.sh"; source "$3"; source "$1/bin/lib/build.sh"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; board_rel() { :; }; BOARD_IN_REPO=0
CONFIG_KEYS="goal" CFG_goal=3 SRC_goal=config
goal_preflight s "$2"; printf "%s\n" "${PREFLIGHT_GOAL}"' _ "${TREE}" "${p}" "$(tree_binary_sh "${TREE}")")
}
