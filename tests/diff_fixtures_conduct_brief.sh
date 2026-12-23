# shellcheck shell=bash
# diff_fixtures_conduct_brief.sh — tests/diff_run.sh's body fixture for the conductor's brief
# (conduct_brief, bin/lib/build.sh), which the binary's `_rule conduct-brief <epic|backlog> <inbox>`
# prints (internal/brief/conduct.go). It is for tests/nopy_test.sh, which bars python3, awk, sed and
# perl for it. A tree with internal/brief/conduct.go runs its binary straight, with the frame
# bin/swarm.sh's binary_run hands it, never through swarm.sh, whose own start runs awk. An older tree
# runs its bash conduct_brief, with the libraries sourced as tests/review_handoff_gaps_test.sh's harness
# does. Both get the same settings, each at its default, and print epic e's brief on stdout; its
# FX_EXPECT is the brief's first line. It makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CONDUCT_BRIEF_SETTINGS: the settings the brief reads, each at its default, as `<key>=<value>` words.
CONDUCT_BRIEF_SETTINGS=(merge=human merge_costs=off stack_on_clash=off sign_commits=false goal=off
  escalate_after=2 escalate_ladder= step_up_findings=3 max_load=off)

# The body: epic e's brief, its inbox conduct-e's, as the conduct entry passes it.
fx_conduct_brief_body() {
  local p kv env=()
  mkdir -p "${ROOT}/proj/docs/epics"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_CALLS=()
  # As nopy_test.sh reads it: the kept stdout, where diff_run.sh writes the fixture root as <root>.
  FX_EXPECT="You are the conductor for the epic <root>/proj/docs/epics/e.md. Read AGENTS.md (and STATUS.md if there"
  if [[ -f "${TREE}/internal/brief/conduct.go" ]]; then
    for kv in "${CONDUCT_BRIEF_SETTINGS[@]}"; do env+=("SWARMDEV_CFG_${kv}"); done
    FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_CAP_ROUND=2"
      "SWARMDEV_PROJECT_BRIEF=${p}/.claude/swarm/brief.md" "SWARMDEV_CLAUDE_PROJECTS=/claude/projects" "${env[@]}")
    FX_CMD=("$(reader_plugin_bin)" _rule conduct-brief e "${p}/.swarm/inbox/conduct-e")
    return 0
  fi
  local keys=""
  for kv in "${CONDUCT_BRIEF_SETTINGS[@]}"; do env+=("CFG_${kv}"); keys+="${keys:+ }${kv%%=*}"; done
  FX_ENV=("CONFIG_KEYS=${keys}" "CLAUDE_PROJECTS_DIR=/claude/projects" "${env[@]}")
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; BOARD="$2/docs"; STATE_DIR="$2/.swarm/state"; bin="$3"
    DIE_FILE=""; DIE_LEVEL=-1; PROJECT_BRIEF="${PROJECT_DIR}/.claude/swarm/brief.md"; AGENT_NAME_MAX=32
    die() { echo "swarm: $*" >&2; exit 1; }; event_fields() { :; }; agent_name() { printf "%s" "$1"; }; board_rel() { echo docs/; }
    for f in agents reports build board merge lifecycle binary; do . "${SWARM_HOME}/bin/lib/${f}.sh"; done
    BINARY_EXE_PATH="${bin}"
    conduct_brief e' _ "${TREE}" "${p}" "$(reader_plugin_bin)")
}
