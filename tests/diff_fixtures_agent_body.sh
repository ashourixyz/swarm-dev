# shellcheck shell=bash
# diff_fixtures_agent_body.sh — tests/diff_run.sh's body fixture for start_agent (bin/lib/agents.sh), which
# the binary's _start-agent entry (cmd/swarm/agent.go, internal/start's Start) runs: one Claude builder
# started in a fresh pane with a clean environment, reported to herdr with the command that resumes it,
# recorded, and sent its brief, with diff_fixtures_start.sh's herdr and claude stubs. A tree with
# bin/ported/_start-agent runs its binary straight, with the frame set here, never through swarm.sh, whose
# own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed and perl for it; the stubs run
# under diff_run.sh's shim, which the bar leaves alone. An older tree runs its own bash start_agent,
# sourced from bin/lib/agents.sh and its binary.sh, with bin/swarm.sh's agent_name, json and
# plugin_version, bin/lib/board.sh's state lock, and the frame's globals as bin/swarm.sh sets them. Once the entry is on main every base has the marker, so that side
# runs only on the PR that ported it. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# AGENT_BODY_ROLES: bin/swarm.sh's BUILDER_ROLES, which both sides hand the binary.
AGENT_BODY_ROLES="code code-risky code-sonnet docs chore escalate verify"

# The body: `start_agent t s <project> code <brief>` in project ROOT/proj, a git repo, with no caller's
# checks passed, so the start checks Claude Code's and herdr's versions itself, and the two settings the
# role's policy reads at their defaults. Its stdout ends with `s w:1 claude:opus:high`.
fx_agent_body() {
  local p bin c="${ROOT}/claude-config"
  P="${ROOT}/proj" H="${ROOT}/h"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${H}"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  p="$(cd "${P}" && pwd -P)"
  printf '%s\n' "Build story s." > "${ROOT}/brief.md"
  start_herdr_stub "${ROOT}/herdr-stub" "${H}"
  start_claude_stub "${ROOT}/bin"
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="s w:1 claude:opus:high"
  # The gh shim's variables as swarm.sh's run has them, the shim ahead of diff_run.sh's own: the start writes them
  # into the agent's files, and a binary from before internal/ghenv takes them from its caller.
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_WORKSPACE_ID=w SWARM_SLEEP_SCALE=0.01
    "SWARM_GH_LOG=${p}/.swarm/gh-calls.tsv" "SWARM_GH_VIA=swarm.sh start-agent")
  FX_CALLS=("herdr pane run w:1" "herdr agent start s --kind claude --pane w:1" "herdr pane report-agent w:1" "herdr agent prompt w:1")
  bin="$(moved_bin)"
  if tree_runs "${TREE}" _start-agent; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
      "SWARMDEV_STATE_DIR=${p}/.swarm/state" "SWARMDEV_PANE_DIR=${p}/.swarm/panes" "SWARMDEV_LEAD_DIR=${p}/.swarm/lead"
      "SWARMDEV_RESUME_DIR=${c}/swarm-dev/resume" "SWARMDEV_VERSIONS_DIR=${p}/.swarm/versions"
      "SWARMDEV_RETIRED_LOG=${p}/.swarm/retired.tsv" "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv"
      "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv" "SWARMDEV_CLAUDE_PROJECTS=${c}/projects" "SWARMDEV_CLAUDE_JSON=${c}/.claude.json"
      SWARMDEV_PANES_PER_TAB=4 SWARMDEV_HERDR_START_MS=60000 SWARMDEV_ENV_READY_MS=60000 SWARMDEV_PROMPT_TIMEOUT_MS=60000
      SWARMDEV_SLOW_PROMPT_TIMEOUT_MS=300000 SWARMDEV_SETTLE_READS=12 SWARMDEV_PROMPT_TIMEOUT_SET=0 SWARMDEV_AGENT_NAME_MAX=32
      "SWARMDEV_AGENT_SHELL=/bin/zsh -f" "SWARMDEV_BUILDER_ROLES=${AGENT_BODY_ROLES}"
      SWARMDEV_CFG_min_model=sonnet SWARMDEV_CFG_risky_effort=xhigh)
    # shellcheck disable=SC2016 # the inner bash expands $1, $@ and PATH
    FX_CMD=(bash -c 'PATH="$1:${PATH}"; shift; exec "$@"' _ "${TREE}/bin/gh-shim" "${bin}" _start-agent "" "" "" "" t s "${p}" code "${ROOT}/brief.md")
    return 0
  fi
  # bin/swarm.sh's agent_name, and the helpers an older start_agent called that bin/lib/agents.sh does not
  # define: swarm.sh's json and plugin_version, and board.sh's state lock with its two settings (v0.47.2,
# the stage's from tag).
  { sed -n -e '/^agent_name() {/,/^}/p' -e '/^json() {/p' -e '/^plugin_version() {/,/^}/p' "${TREE}/bin/swarm.sh"
    sed -n -e '/^STATE_LOCK_WAIT=/p' -e '/^BOARD_LOCK_HELD_EXIT=/p' -e '/^state_lock() {/,/^}/p' -e '/^state_unlock() {/,/^}/p' \
      "${TREE}/bin/lib/board.sh"; } > "${ROOT}/name.sh"
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'PATH="$1/bin/gh-shim:${PATH}"
PROJECT_DIR="$2" BOARD="$2/docs" SWARM_HOME="$1"
source "$1/bin/lib/agents.sh"; source "$6"; source "$3"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; board_rel() { :; }; BOARD_IN_REPO=0
CONFIG_KEYS="min_model risky_effort" CFG_min_model=sonnet CFG_risky_effort=xhigh SRC_min_model=default SRC_risky_effort=default
STATE_DIR="$2/.swarm/state" LEAD_DIR="$2/.swarm/lead" PANES_PER_TAB=4 WORKSPACE_SEP=" · " AGENT_NAME_MAX=32 BUILDER_ROLES="$5"
start_agent t s "$2" code "$4"' _ "${TREE}" "${p}" "${ROOT}/name.sh" "${ROOT}/brief.md" "${AGENT_BODY_ROLES}" \
    "$(tree_binary_sh "${TREE}")")
}
