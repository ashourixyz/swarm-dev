# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in graph.go replaces.
# Run it from anywhere, with no argument: `bash internal/graph/testdata/graph/record.sh`.
#
# It builds two projects from this folder, as graph_test.go builds them:
#   git     board/ and state/, with committed/ and uncommitted/ added to board/ in a first commit; a
#           second commit deletes committed/'s files, and then uncommitted/'s are deleted, not committed.
#   nohist  board/ and state/ alone, not in git.
# In each it sources board.sh as bin/swarm.sh does (with die, agent_kind from build.sh, and a
# binary_run that runs a swarm binary built from this tree), and prints one row per call:
# <project> TAB <function> TAB <argument> TAB <output>. A true-or-false function's output is true or
# false. The argument is an item relative to board/, a slug, or for open_deps the slugs. Both the
# argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote
# reads them. graph_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_STATE_DIR and EVENTS_LOG are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

# g <dir> <git arg>... — git in <dir>, with a fixed author and no signing or hooks.
g() {
  local d="$1"; shift
  git -C "${d}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"
}

# make_project <dir> <git|nohist> — one of the two projects above.
make_project() {
  local f
  mkdir -p "$1/.swarm/board-state"
  cp -R "${here}/board" "$1/board"
  cp -R "${here}/state/." "$1/.swarm/board-state/"
  [[ "$2" == git ]] || return 0
  cp "${here}/committed/stories/"*.md "${here}/uncommitted/stories/"*.md "$1/board/stories/"
  g "$1" init -q -b main
  g "$1" add board
  g "$1" commit -q -m "Add the board"
  for f in "${here}/committed/stories/"*.md; do g "$1" rm -q "board/stories/${f##*/}"; done
  g "$1" commit -q -m "Drop finished stories"
  for f in "${here}/uncommitted/stories/"*.md; do rm "$1/board/stories/${f##*/}"; done
}

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
# board.sh reads them as it loads; each project sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(sed -n '/^AGENT_KINDS=/,/^}/p' "${root}/bin/lib/build.sh")"
# The functions ported to Go since, whose bash is deleted: each is read from a tag that has it, over this
# tree's helpers.
for gone in "v0.43.0 lead_blocked" "v0.43.0 by_hand_blocked" "v0.49.1 epic_planned"; do
  body="$(git -C "${root}" show "${gone% *}:bin/lib/board.sh" | sed -n "/^${gone#* }() {/,/^}/p")"
  [[ "${body}" == *"}" ]] || { echo "record.sh: no ${gone#* } at tag ${gone% *}: fetch the tag" >&2; exit 1; }
  eval "${body}"
done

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

for p in git nohist; do
  PROJECT_DIR="${tmp}/${p}"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
  make_project "${PROJECT_DIR}" "${p}"
  for f in "${BOARD}"/stories/*.md "${BOARD}/stories/missing.md"; do
    rel="${f#"${BOARD}/"}"
    row "${p}" open_item "${rel}" "$(tf open_item "${f}")"
    [[ -f "${f}" ]] || continue
    row "${p}" open_parents "${rel}" "$(open_parents "${f}")"
    row "${p}" blocked_why "${rel}" "$(blocked_why "${f}")"
    row "${p}" lead_blocked "${rel}" "$(tf lead_blocked "${f}")"
    deps="$(story_deps "${f}")"
    row "${p}" open_deps "${deps}" "$(open_deps "${deps}")"
  done
  for f in "${BOARD}"/epics/*.md; do
    rel="${f#"${BOARD}/"}"; slug="${rel#epics/}"; slug="${slug%.md}"
    row "${p}" open_item "${rel}" "$(tf open_item "${f}")"
    row "${p}" epic_after_only "${rel}" "$(tf epic_after_only "${f}")"
    row "${p}" has_child_epics "${slug}" "$(tf has_child_epics "${slug}")"
    row "${p}" epic_planned "${slug}" "$(tf epic_planned "${slug}")"
    row "${p}" epic_deleted_here "${slug}" "$(tf epic_deleted_here "${slug}")"
  done
  deps=$'operator:x\tdone-story missing-story\nwip-epic'
  row "${p}" open_deps "${deps}" "$(open_deps "${deps}")"
done > "${here}/expected.tsv"
