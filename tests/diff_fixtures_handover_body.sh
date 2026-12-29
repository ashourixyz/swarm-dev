# shellcheck shell=bash
# diff_fixtures_handover_body.sh — tests/diff_run.sh's fixture fx_handover_body: swarm.sh handover's body run
# without swarm.sh, over tests/diff_fixtures_handover.sh's handover_fx. It is a file of its own because its
# older tree's branch sources bin/lib and reads bin/swarm.sh as text, and tests/handover_test.sh sources
# diff_fixtures_handover.sh, which would make that test one that reaches inside the code. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: fx_handover's run without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every program the bash handover started. A
# tree with bin/ported/handover runs its binary's handover entry directly, with the frame binary_run
# hands it (the board's paths as board_paths gives them for docs/); an older tree runs bash's
# handover_report, sourced with merge.sh's within and board_paths, binary.sh's binary_run and swarm.sh's
# main_checkout and board_rel. Neither logs an events.tsv line, as a run through swarm.sh does. Its FX_EXPECT
# is fx_handover's.
fx_handover_body() {
  local p
  handover_fx up
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 63 paths skipped"
  if ! tree_runs "${TREE}" handover; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; BOARD="$2/docs"; BOARD_IN_REPO=1
      die() { echo "swarm: $*" >&2; exit 1; }
      eval "$(sed -n -e "/^main_checkout()/,/^}/p" -e "/^board_rel()/p" "$1/bin/swarm.sh")"
      . "$5" && . "$1/bin/lib/merge.sh" && . "$1/bin/lib/handover.sh" &&
      handover_report "$3" --memory "$4"' _ "${TREE}" "${p}" "${ROOT}/h" "${ROOT}/mem" "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_BOARD_PATHS=$(printf '%s\n' docs/stories/ docs/epics/ docs/hld/ docs/Board.base docs/.obsidian/ 'docs/retros/*.md')")
  FX_CMD=("$(reader_plugin_bin)" handover "${ROOT}/h" --memory "${ROOT}/mem")
}
