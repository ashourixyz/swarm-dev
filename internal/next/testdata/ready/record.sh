# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh and bin/lib/merge.sh, the bash the Go in
# ready.go replaces. Run it from anywhere, with no argument: `bash internal/next/testdata/ready/record.sh`.
#
# It builds two projects from this folder, as ready_test.go builds them, each a git checkout with no
# commit (repo_dir wants a .git; the board has no history to read):
#   out   BOARD_IN_REPO=0, a board outside the project's repo, where a /plan-hld rerun can resume.
#   in    BOARD_IN_REPO=1, a board inside it, where none can.
# Each gets board/ as its board, swarm/ as its .swarm/, and a folder <project>-wt/<slug> for each slug
# in worktrees: a one-off whose build has started. In each it sources board.sh as bin/swarm.sh does
# (with die, agent_kind from build.sh, board_ready from merge.sh, repo_dir and worktree_for from
# bin/swarm.sh, and a binary_run that runs a swarm binary built from this tree), and prints one row
# per call:
# <project> TAB <function> TAB <argument> TAB <output>. A true-or-false function's output is true or
# false. Both the argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as
# strconv.Unquote reads them. ready_test.go reads the rows, so it needs no bash.
#
# epic_built reads the board's git history, which neither project has a commit in, so it is replaced
# here by a test of the slugs in built: the rows record the rules that read its answer, as ReadyDeps
# takes it as a func. For unblocked_epic, which gives only the first epic, a row with the argument
# only=<epic> is its answer with every other later epic moved off the board, so each later epic gets
# its own answer.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO and BOARD_STATE_DIR are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

# make_project <dir> — one of the two projects above.
make_project() {
  local s
  mkdir -p "$1/.swarm/board-state"
  git init -q "$1"
  cp -R "${here}/board" "$1/board"
  cp -R "${here}/swarm/." "$1/.swarm/"
  while IFS= read -r s; do mkdir -p "$1-wt/${s}"; done < "${here}/worktrees"
}

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
# board.sh reads them as it loads; each project sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=0
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(sed -n '/^AGENT_KINDS=/,/^}/p' "${root}/bin/lib/build.sh")"
eval "$(sed -n '/^board_ready() {/,/^}/p' "${root}/bin/lib/merge.sh")"
eval "$(grep -E '^(repo_dir|worktree_for)\(\) ' "${root}/bin/swarm.sh")"
# epic_built <epic> — a slug listed in built (see above).
epic_built() { grep -qx -- "$1" "${here}/built"; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <project> <function> <argument> <output> — one expected row.
row() { printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$(q "$3")" "$(q "$4")"; }

# tf <command>... — true or false, by its status.
tf() { if "$@"; then echo true; else echo false; fi; }

# dep_row <project> <slug> — open-item's two lines for <slug>'s story file and epic file, then
# dep_holds on them.
dep_row() {
  local p="$1" b="$2" s e
  { read -r s; read -r e; } < <(binary_run _reader open-item "${BOARD}/stories/${b}.md" \
    "${BOARD}/epics/${b}.md")
  row "${p}" dep_holds "${b}" "$(tf dep_holds "${b}" "${s}" "${e}")"
}

for p in out in; do
  PROJECT_DIR="${tmp}/${p}"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  if [[ ${p} == in ]]; then BOARD_IN_REPO=1; else BOARD_IN_REPO=0; fi
  make_project "${PROJECT_DIR}"
  for f in "${BOARD}"/stories/*.md; do
    b="$(basename "${f}" .md)"
    row "${p}" buildable_story "stories/${b}.md" "$(tf buildable_story "${f}")"
    row "${p}" one_off_started "${b}" "$(tf one_off_started "${b}")"
    dep_row "${p}" "${b}"
  done
  epics=()
  for f in "${BOARD}"/epics/*.md; do
    b="$(basename "${f}" .md)"
    epics+=("${f}")
    row "${p}" epic_ready_story "${b}" "$(tf epic_ready_story "${b}")"
    dep_row "${p}" "${b}"
  done
  for m in "" --review --started; do
    row "${p}" board_ready "${m:--}" "$(board_ready ${m:+"${m}"})"
  done
  row "${p}" epic_holding_deps - "$(epic_holding_deps "${epics[@]}")"
  row "${p}" plannable_epics - "$(plannable_epics)"
  row "${p}" plannable_epic - "$(plannable_epic)"
  row "${p}" unblocked_epic - "$(unblocked_epic)"
  mkdir "${tmp}/aside"
  for f in "${BOARD}"/epics/later-*.md; do
    b="$(basename "${f}" .md)"
    for o in "${BOARD}"/epics/later-*.md; do [[ "${o}" == "${f}" ]] || mv "${o}" "${tmp}/aside/"; done
    row "${p}" unblocked_epic "only=${b}" "$(unblocked_epic)"
    mv "${tmp}/aside/"*.md "${BOARD}/epics/"
  done
  rmdir "${tmp}/aside"
done > "${here}/expected.tsv"
