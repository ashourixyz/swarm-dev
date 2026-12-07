# shellcheck shell=bash
# diff_fixtures_touches_rows.sh — tests/diff_run.sh's fixture for the clash check's rows: what bash's
# touches_rows (bin/lib/build.sh) prints for story --strict's touches_overlap. A tree with the binary's
# _touches-rows entry (its marker under bin/ported/) runs the binary directly, with the frame
# bin/swarm.sh would hand it set by the fixture, so the run starts nothing but the binary. An older
# tree runs bin/lib/touches_rows.py's main mode, which its touches_rows ran, with the same folders. It
# makes no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# rows_story <slug> <front matter line>... — a story file on the fixture's board.
rows_story() {
  local slug="$1"; shift
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${P}/board/stories/${slug}.md"
}

# rows_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's.
# shellcheck disable=SC2016 # the inner bash expands $1
rows_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# Story me (epic e1, on parent) against a board with one story for each way another is or is not a
# row: its parent, its child and a story of its own epic are left out, a list-file clash is none, a
# story in another repo is none; held (held_by: in its state file) reads held, statefirst reads its
# state file's review, no epic reads none, no status reads -, rev sorts before rev-b, and an entry
# named twice is named once. Six rows, and exit 0.
fx_touches_rows_body() {
  P="${ROOT}/proj"
  local st="${P}/.swarm/board-state/stories" bin
  mkdir -p "${P}/board/stories" "${st}" "${P}/repos/r"
  rows_story me "status: ready" "epic: e1" "depends_on: [parent]" "touches: [bin/a.sh:f run, docs/port/names.tsv:row x, x.sh]"
  rows_story parent "status: review" "epic: e2" "touches: [bin/a.sh:f]"
  rows_story child "status: ready" "epic: e2" "depends_on: [me]" "touches: [bin/a.sh:f]"
  rows_story same "status: ready" "epic: e1" "touches: [bin/a.sh:f]"
  rows_story held "status: review" "epic: e2" "touches: [x.sh]"
  printf 'held_by: other\n' > "${st}/held"
  rows_story rev "status: review" "epic: e2" "touches: [bin/a.sh:f check, bin/a.sh:g]"
  rows_story rev-b "status: ready" "epic: e2" "touches: [x.sh]"
  rows_story list "status: ready" "epic: e2" "touches: [docs/port/names.tsv:row x]"
  rows_story noepic "status: ready" "touches: [bin/a.sh:f one, bin/a.sh:f two, bin/a.sh:f one]"
  rows_story nostatus "epic: e3" "touches: [x.sh]"
  rows_story statefirst "status: ready" "epic: e2" "touches: [x.sh]"
  printf 'status: review\n' > "${st}/statefirst"
  rows_story other "status: ready" "epic: e2" "touches: [r: x.sh]"
  printf '# the board\n' > "${P}/board/stories/README.md"
  if [[ -f "${TREE}/bin/ported/_touches-rows" ]]; then
    bin="$(rows_bin)"
    FX_ENV=("SWARMDEV_PROJECT=${P}" "SWARMDEV_BOARD=${P}/board" "SWARMDEV_CFG_repos_dir=${P}/repos")
    FX_CMD=("${bin}" _touches-rows me)
  else
    FX_CMD=(python3 "${TREE}/bin/lib/touches_rows.py" "${P}/board/stories" me "${P}" "${P}/repos" "${st}")
  fi
}
