# shellcheck shell=bash
# diff_fixtures_ladder_next.sh — tests/diff_run.sh's body fixture for ladder_next (bin/lib/lifecycle.sh),
# the escalation ladder's next rung, which the binary's _ladder-next entry (cmd/swarm/ladder_next.go,
# internal/ladder's Next) runs for step_up, step_due and top_rung. tests/escalate_ladder_test.sh and
# tests/ladder_top_rung_test.sh drive it through swarm.sh. fx_ladder_next_body asks for the next rung in
# each case: the next one up, a build below the first rung, a rung below min_model skipped, fable on
# sonnet,opus, the top rung, a model off the ladder and an empty ladder. It prints `<case>: <rung>
# exit=<status>` for each, then LADDER_NEXT_DONE. A tree with bin/ported/_ladder-next runs its binary
# straight, with the frame's escalate_ladder and min_model set for each case, never through swarm.sh,
# whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl and curl for it. An
# older tree runs its own bash ladder_next, its lines out of that tree's bin/lib/lifecycle.sh after
# bin/swarm.sh's LADDER_MODELS and model_rank. Once the entry is on main every base has the marker, so
# that side runs only on the PR that ported it. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LADDER_NEXT_DONE: the line the body prints once every case has run, and nopy_test.sh's FX_EXPECT.
LADDER_NEXT_DONE="ladder next body: done"

# LADDER_NEXT_RUN: the body's cases, after the tree's next function (next <model> <ladder> <min_model>).
# Builtins only around the reads.
# shellcheck disable=SC2016 # the program expands its own names
LADDER_NEXT_RUN='one() { local got rc=0; got="$(next "$2" "$3" "$4")" || rc=$?; printf "%s: %s exit=%s\n" "$1" "${got}" "${rc}"; }
one up sonnet sonnet,opus,fable haiku
one below-first haiku sonnet,opus,fable sonnet
one below-min haiku sonnet,opus,fable opus
one fable-on-sonnet-opus fable sonnet,opus sonnet
one top opus sonnet,opus sonnet
one off-ladder gpt sonnet,opus,fable sonnet
one empty sonnet "" sonnet
printf "%s\n" "${LADDER_NEXT_DONE}"'

fx_ladder_next_body() {
  local p="${ROOT}/proj" bin
  mkdir -p "${p}/.swarm" "${p}/docs"
  FX_CALLS=(); FX_EXPECT="${LADDER_NEXT_DONE}"
  FX_ENV=("LADDER_NEXT_DONE=${LADDER_NEXT_DONE}")
  if [[ -f "${TREE}/bin/ported/_ladder-next" ]]; then
    bin="$(moved_bin)"
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/
      SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=)
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'b="$1"; next() { SWARMDEV_CFG_escalate_ladder="$2" SWARMDEV_CFG_min_model="$3" "${b}" _ladder-next "$1"; }
'"${LADDER_NEXT_RUN}" _ "${bin}")
    return 0
  fi
  { sed -n -e '/^LADDER_MODELS=/p' -e '/^model_rank() {/,/^}/p' "${TREE}/bin/swarm.sh"; sed -n '/^ladder_next() {/,/^}/p' "${TREE}/bin/lib/lifecycle.sh"; } > "${ROOT}/next.sh"
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'source "$1"; next() { CFG_escalate_ladder="$2" CFG_min_model="$3" ladder_next "$1"; }
'"${LADDER_NEXT_RUN}" _ "${ROOT}/next.sh")
}
