# shellcheck shell=bash
# diff_fixtures_rung_late.sh — tests/diff_run.sh's body fixture for rung_late (bin/lib/lifecycle.sh), the
# late read of a new rung whose brief may have gone out, which the binary's _rung-late entry
# (cmd/swarm/rung_late.go, internal/rung's Late) runs for start_rung and restart_settle.
# tests/step_up_slow_start_test.sh, tests/escalate_ladder_test.sh and tests/restart_test.sh drive it
# through swarm.sh. fx_rung_late_body reads s1, whose start's stderr says herdr sent the brief and did not
# show the turn start: herdr's agent list puts s1 in pane w:p1, which the state folder's tab record holds,
# and its first agent get reads it working, so the read is taken. It prints the run's exit status and
# output, its stderr merged in (the warning), then RUNG_LATE_DONE. A tree with bin/ported/_rung-late runs
# its binary straight, with the frame set here, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl for it. An older tree runs its own bash
# rung_late, its lines out of that tree's bin/lib/lifecycle.sh after bin/swarm.sh's agent_name and json
# line (which a tree whose list_field read herdr in Python, v0.47.2, the stage's from tag, calls) and
# bin/lib/agents.sh and bin/lib/binary.sh, with deliver_prompt's body fixture's stand-ins. Once the
# entry is on main every base has the marker, so that side runs only on the PR that ported it.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RUNG_LATE_DONE: the line the body prints once the read is taken, and nopy_test.sh's FX_EXPECT.
RUNG_LATE_DONE="rung late body: taken"

# RUNG_LATE_ERR: the start's stderr, deliver_prompt's warning that herdr sent the brief.
RUNG_LATE_ERR="s1: warning: herdr sent it the brief and did not show the turn start; see herdr agent read s1"

# RUNG_LATE_RUN: the body's program, after the tree's late function (late <slug> <model> <err>).
# Builtins only around the read.
# shellcheck disable=SC2016 # the program expands its own names
RUNG_LATE_RUN='out="$(late s1 opus "${RUNG_LATE_ERR}" 2>&1)" && rc=0 || rc=$?
printf "exit=%s\n%s\n" "${rc}" "${out}"
[[ ${rc} -ne 0 ]] || printf "%s\n" "${RUNG_LATE_DONE}"'

fx_rung_late_body() {
  local p bin
  P="${ROOT}/proj"
  diff_empty_project
  mkdir -p "${P}/.swarm/state"
  p="$(cd "${P}" && pwd -P)"
  printf 'w:p1 s1\n' > "${p}/.swarm/state/tab"
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"s1","pane_id":"w:p1","agent_status":"idle"}]}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="${RUNG_LATE_DONE}"
  FX_CALLS=("herdr agent list" "herdr agent get w:p1")
  FX_ENV=(SWARM_SLEEP_SCALE=0.01 "RUNG_LATE_DONE=${RUNG_LATE_DONE}" "RUNG_LATE_ERR=${RUNG_LATE_ERR}")
  bin="$(moved_bin)"
  if [[ -f "${TREE}/bin/ported/_rung-late" ]]; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_STATE_DIR=${p}/.swarm/state"
      SWARMDEV_AGENT_NAME_MAX=32 SWARMDEV_SLOW_PROMPT_TIMEOUT_MS=300000)
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'b="$1"; late() { "${b}" _rung-late "$@"; }
'"${RUNG_LATE_RUN}" _ "${bin}")
    return 0
  fi
  { sed -n -e '/^json() {/p' -e '/^agent_name() {/,/^}/p' "${TREE}/bin/swarm.sh"; sed -n '/^rung_late() {/,/^}/p' "${TREE}/bin/lib/lifecycle.sh"; } > "${ROOT}/late.sh"
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'PROJECT_DIR="$2" BOARD="$2/docs" SWARM_HOME="$1" STATE_DIR="$2/.swarm/state" AGENT_NAME_MAX=32
source "$1/bin/lib/agents.sh"; source "$1/bin/lib/binary.sh"; source "$3"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
late() { ( rung_late "$@" ); }
'"${RUNG_LATE_RUN}" _ "${TREE}" "${p}" "${ROOT}/late.sh")
}
