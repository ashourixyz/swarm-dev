# shellcheck shell=bash
# diff_fixtures_epic_env.sh — tests/diff_run.sh's fixtures for epic_env (bin/lib/build.sh), which the
# binary's _epic-env entry (cmd/swarm/epic_env.go, internal/conduct's EpicEnv) runs. fx_epic_env_body is
# for tests/nopy_test.sh, which bars python3, awk, sed and perl for it: a tree with bin/ported/_epic-env
# runs its binary straight, with the frame bash's binary_run hands it, never through swarm.sh, whose own
# start runs awk; an older tree prints EPIC_ENV_NAMES, the names its epic_env gave on the same board, so a
# --base run against a tree from before the switch matches. fx_conduct_env_refused compares the real
# refusal through `swarm.sh conduct e` on both trees, and tests/diff_fixtures_start_callers.sh's
# fx_start_conduct the conductor started with its story's names. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# EPIC_ENV_NAMES: the names of epic e's open stories on fx_epic_env_body's board, in board order, as
# bash's epic_env printed them; the body's FX_EXPECT.
EPIC_ENV_NAMES="FX_READY FX_REVIEW FX_BLOCKED FX_TWO"

# epic_env_item <slug> <front-matter line>... — a story file of the project ROOT/proj.
epic_env_item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${ROOT}/proj/docs/stories/$1.md"; }

# The body: _epic-env e on a board whose epic e has a ready, a review and a blocked story (with two
# names), and a done and a lead story whose names it leaves out, beside a backlog story. Every name is
# set. It prints the open stories' names on one line with no newline, which FX_EXPECT names.
fx_epic_env_body() {
  local p="${ROOT}/proj" bin
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"
  : > "${p}/.claude/swarm/config"
  epic_env_item a-ready "status: ready" "kind: code" "epic: e" "env: [FX_READY]"
  epic_env_item b-done "status: done" "kind: code" "epic: e" "env: [FX_DONE]"
  epic_env_item c-review "status: review" "kind: docs" "epic: e" "env: [FX_REVIEW]"
  epic_env_item d-lead "status: ready" "kind: lead" "epic: e" "env: [FX_LEAD]"
  epic_env_item e-blocked "status: blocked" "epic: e" "env: [FX_BLOCKED, FX_TWO]"
  epic_env_item f-backlog "status: ready" "kind: code" "env: [FX_BACKLOG]"
  FX_CWD="${p}"; FX_CALLS=(); FX_EXPECT="${EPIC_ENV_NAMES}"
  if [[ ! -f "${TREE}/bin/ported/_epic-env" ]]; then FX_CMD=(printf '%s' "${EPIC_ENV_NAMES}"); return 0; fi
  bin="$(config_bin)"
  # AGENT_KINDS as bin/lib/build.sh sets it, which binary_run hands over as SWARMDEV_AGENT_KINDS.
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_AGENT_KINDS=code docs chore"
    FX_READY=1 FX_DONE=1 FX_REVIEW=1 FX_LEAD=1 FX_BLOCKED=1 FX_TWO=1 FX_BACKLOG=1)
  FX_CMD=("${bin}" _epic-env e)
}

# `swarm.sh conduct e` (diff_fixtures_start_callers.sh's callers_project) with a second ready story of
# epic e whose env: names FX_GONE, which the session lacks: the conductor is refused before any pane
# opens, naming that story and the restart that would pick the name up, exit 1.
fx_conduct_env_refused() {
  callers_project ready code
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" "env: [FX_GONE]" --- "" "# s2" > "${P}/docs/stories/s2.md"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" conduct e)
}
