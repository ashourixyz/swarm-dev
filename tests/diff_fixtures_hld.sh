# shellcheck shell=bash
# diff_fixtures_hld.sh — tests/diff_run.sh's fixtures for the board's HLD readers: item_hld, hld_grants,
# hld_due, epics_last, hld_epics and the reads of granted_merge and plannable_epics, which run the
# binary's _reader forms (cmd/swarm/reader_hld.go) in a tree that has them and bash in an older one.
# Their public commands (swarm.sh grants, status --all, next) are diff_fixtures_grants.sh's and
# diff_fixtures_graph.sh's. The body fixture runs every form on the tree's binary directly, on a small
# board it writes. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034,SC2153 # diff_run.sh reads the FX_ settings, and sets ROOT and TREE

# hld_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path builds
# from the tree. Run in the fixture's build, which keeps the real programs.
hld_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# hld_body_item <file> <front-matter line>... — a board file with that front matter and a title.
hld_body_item() {
  local f="$1"; shift
  mkdir -p "${f%/*}"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${f##*/}"; } > "${f}"
}

# The body: each of the HLD forms on the tree's binary with the frame set here, never through
# swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt
# can bar awk, sed and perl for them. The board: agreed HLD a, which grants merge and ends on its
# ## Epics, over epic e and story s; agreed HLD n, which no epic names and has no ## Epics; story t
# under no epic. Each form must print its answers, one line a file; the command exits 1 when one does
# not, and drops every stream. A tree with no cmd/swarm/reader_hld.go runs nothing, so both trees
# match and the run shows only whether a form starts a program it must not.
fx_reader_hld_body() {
  local p b
  diff_empty_project
  if [[ ! -f "${TREE}/cmd/swarm/reader_hld.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"; b="${p}/docs"
  hld_body_item "${b}/hld/a.md" "status: agreed" "grants: [merge]"
  printf '\n## Epics\n\n- [e](../epics/e.md)\n' >> "${b}/hld/a.md"
  hld_body_item "${b}/hld/n.md" "status: agreed"
  hld_body_item "${b}/epics/e.md" "status: active" "hld: a"
  hld_body_item "${b}/stories/s.md" "status: review" "epic: e"
  hld_body_item "${b}/stories/t.md" "status: review"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${b}" SWARMDEV_BOARD_IN_REPO=1)
  # Each form's stdout, then a "." so the comparison counts its last empty lines.
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" b="$2" n="$3"
    [[ "$("${x}" _reader item-hld "" "" "${b}/stories/s.md" "${b}/stories/t.md" 2> /dev/null; echo .)" == "${b}/hld/a.md${n}${n}." ]] &&
    [[ "$("${x}" _reader item-grants "${b}/stories/s.md" "${b}/stories/t.md" 2> /dev/null; echo .)" == "merge${n}${n}." ]] &&
    [[ "$("${x}" _reader hld-grants "${b}/hld/a.md" "${b}/hld/n.md" 2> /dev/null; echo .)" == "merge${n}${n}." ]] &&
    [[ "$("${x}" _reader hld-due "${b}/hld/a.md" "${b}/hld/n.md" 2> /dev/null; echo .)" == "${n}plan${n}." ]] &&
    [[ "$("${x}" _reader epics-last "${b}/hld/a.md" "${b}/hld/n.md" 2> /dev/null; echo .)" == "yes${n}no${n}." ]] &&
    [[ "$("${x}" _reader hld-epics a n 2> /dev/null; echo .)" == "e${n}${n}." ]] &&
    [[ "$("${x}" _reader hld-resuming "${b}/epics/e.md" 2> /dev/null; echo .)" == "no${n}." ]]' _ "$(hld_bin)" "${b}" $'\n')
}
