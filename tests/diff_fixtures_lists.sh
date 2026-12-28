# shellcheck shell=bash
# diff_fixtures_lists.sh — tests/diff_run.sh's fixture for the binary's _reader slug-list, fm-list and
# story-deps, which bash's slug_list, fm_list, fm_list_each and story_deps (bin/lib/board.sh) run. The
# commands that read the lists through them (status and next on a populated board) are graph-fixtures'
# (diff_fixtures_graph.sh). fx_reader_lists_body runs the three forms alone, for tests/nopy_list.txt:
# the tree's binary, straight, with the frame set here and never through swarm.sh, whose own start runs
# awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so the list can bar awk, sed and perl for it.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# reader_lists_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from
# the tree. Run in the fixture's build, which keeps the real programs.
reader_lists_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# The body: on a board with a story stacked through its state file and an epic, each form once, run as
# the tree's binary with the frame set here. Its stdout, stderr and exit status are dropped, and it
# exits 1 when a form fails or prints other than the lines it must. A tree with no
# cmd/swarm/reader_lists.go (one from before the port) runs nothing, so both trees match and the run
# shows only whether a form starts a program it must not.
# shellcheck disable=SC2016 # the inner bash expands $1 and the rest
fx_reader_lists_body() {
  local p s e bin
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"; s="${p}/docs/stories"; e="${p}/docs/epics"
  mkdir -p "${s}" "${e}" "${p}/.swarm/board-state/stories"
  printf -- '---\nstatus: blocked\ndepends_on: [a, "b"] # why\n---\n' > "${s}/x.md"
  printf 'stacked_on: c\n' > "${p}/.swarm/board-state/stories/x"
  printf -- '---\nstatus: active\nparent: [p]\n---\n' > "${e}/y.md"
  if [[ ! -f "${TREE}/cmd/swarm/reader_lists.go" ]]; then FX_CMD=(true); return 0; fi
  bin="$(reader_lists_bin)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=(bash -c '[ "$("$1" _reader slug-list "[q, r]" 2> /dev/null)" = "q  r" ] &&
    [ "$("$1" _reader fm-list parent "$2" "$3" 2> /dev/null)" = "$(printf "\np")" ] &&
    [ "$("$1" _reader story-deps "$2" "$3" 2> /dev/null)" = "$(printf "a  b c\n")" ]' _ "${bin}" "${s}/x.md" "${e}/y.md")
}
