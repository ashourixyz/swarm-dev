# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in lists.go replaces, and
# v0.43.0's for raw_status and epic_heading, which the checkout's no longer has.
# Run it from anywhere, with no argument: `bash internal/graph/testdata/lists/record.sh`.
#
# It copies board/ and state/ to a temp project, sources board.sh as bin/swarm.sh does (with die),
# and for each item prints one row: <function> TAB <item, relative to board/> TAB <key> TAB <output>
# The output is Go-quoted without its quotes (\\ \" \t \n \r), as strconv.Unquote reads it. A function
# that takes no key has "-" for it. lists_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C: a character class such as
# [:space:] then means ASCII whitespace. Run it again only to add a fixture, and read the diff.
# Since the port, board.sh's slug_list, fm_list and story_deps run the binary's _reader forms
# (cmd/swarm/reader_lists.go), which run lists.go, through a binary_run below that runs a swarm binary
# built from this tree: a rerun records the Go itself for them, and the rows here are what the bash
# printed before the port. raw_status and epic_heading are still bash, slug_list's binary aside.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR and BOARD_STATE_DIR are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

mkdir -p "${tmp}/.swarm/board-state"
cp -R "${here}/board" "${tmp}/board"
cp -R "${here}/state/." "${tmp}/.swarm/board-state/"

die() { echo "swarm: $*" >&2; exit 1; }
# binary_run <name> [args] — the binary built above, with the frame its _reader forms read.
binary_run() { SWARMDEV_HOME="${root}" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" "${tmp}/swarm" "$@"; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
# raw_status and epic_heading as v0.43.0's board.sh has them, the last release that holds them: the
# epic guard that ran them runs the binary since. Each is one line there.
eval "$(git -C "${root}" show v0.43.0:bin/lib/board.sh | grep -E '^(raw_status|epic_heading)\(\) ')"
BOARD_STATE_DIR="${tmp}/.swarm/board-state"

# row <function> <item> <key> <output> — one expected row.
row() {
  local v="$4"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "${v}"
}

{
  for f in "${BOARD}"/stories/*.md "${BOARD}"/epics/*.md; do
    rel="${f#"${BOARD}/"}"
    for key in depends_on parent after stacked_on; do
      row fm_list "${rel}" "${key}" "$(fm_list "${f}" "${key}")"
    done
    row raw_status "${rel}" - "$(raw_status < "${f}")"
    row epic_heading "${rel}" - "$(epic_heading < "${f}")"
  done
  for f in "${BOARD}"/stories/*.md; do
    row story_deps "${f#"${BOARD}/"}" - "$(story_deps "${f}")"
  done
} > "${here}/expected.tsv"
