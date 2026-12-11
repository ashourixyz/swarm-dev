# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh's board_snapshot, the bash the Go in
# snapshot.go replaces. Run it from anywhere, with no argument: `bash internal/boardsnap/testdata/record.sh`.
#
# It copies start/board to a temp project's board and start/state to its .swarm/board-state, sources
# board.sh as bin/swarm.sh does (with die), takes the snapshot, and records three phases, as
# snapshot_test.go replays them:
#   start    right after the snapshot.
#   changed  after another process changed the board: changed/board copied over the board (an edited
#            file and a new one), each path in changed/gone.txt removed, and changed/state copied into
#            the board state by a separate bash that sources board.sh and calls board_snap_written, as
#            another swarm.sh's state_set would, which holds no snapshot and so makes no mark.
#   own      after this shell's own board-state write: own/state copied into the board state, then
#            board_snap_written, as state_set calls it.
# In each phase, for every item path and key below, it prints one row each for board_snap_read F and
# G (the snapshot's own answer, or a miss) and for fm and get_fm (that answer, or the file's), and one
# row for board_snap_records over the keys:
# <phase> TAB <function> TAB <item, relative to board/, or -> TAB <key, or the keys> TAB <exit status> TAB <output>
# The output is exact, trailing newlines kept, and Go-quoted without its quotes (\\ \" \t \n \r), as
# strconv.Unquote reads it. snapshot_test.go reads the rows, so it needs no bash.
#
# board_snap_index and board_snap_lists, which board_snapshot calls last, are replaced by no-ops: they
# fill the story-to-epic index and the lists from the binary's list readers, which this package does
# not hold, and fm and get_fm never read them.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR and BOARD are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

mkdir -p "${tmp}/.swarm/board-state"
cp -R "${here}/start/board" "${tmp}/board"
cp -R "${here}/start/state/." "${tmp}/.swarm/board-state/"

die() { echo "swarm: $*" >&2; exit 1; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
board_snap_index() { :; }
board_snap_lists() { :; }

# The keys each item is read for: front-matter and state keys, a body-only key, one no file has, and
# one that is not a plain name, which the snapshot never answers.
keys=(status prs epic kind held_by note missing bad-key)
# Every item path the fixtures hold, in any phase, and one that is never there.
items=()
while IFS= read -r f; do items+=("${f}"); done < <(
  { (cd "${here}/start/board" && find . -type f); (cd "${here}/changed/board" && find . -type f); } \
    | sed 's|^\./||' | sort -u
  echo stories/no-such.md
)

# quote <text> — <text> Go-quoted without its quotes.
quote() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <phase> <function> <item> <key> <command>... — run <command>, and print its row: the exit status
# and the exact output. The status follows the output after a space, so no trailing newline is lost.
row() {
  local out rc
  out="$(rc=0; "${@:5}" 2>/dev/null || rc=$?; printf ' %s' "${rc}")"
  rc="${out##* }"; out="${out% *}"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "${rc}" "$(quote "${out}")"
}

# phase <name> — every row of one phase.
phase() {
  local f k
  for f in "${items[@]}"; do
    for k in "${keys[@]}"; do
      row "$1" snap_F "${f}" "${k}" board_snap_read F "${BOARD}/${f}" "${k}"
      row "$1" snap_G "${f}" "${k}" board_snap_read G "${BOARD}/${f}" "${k}"
      row "$1" fm "${f}" "${k}" fm "${BOARD}/${f}" "${k}"
      row "$1" get_fm "${f}" "${k}" get_fm "${BOARD}/${f}" "${k}"
    done
  done
  row "$1" records - "${keys[*]}" board_snap_records "${keys[@]}"
}

{
  board_snapshot "${tmp}/mark"
  phase start

  cp -R "${here}/changed/board/." "${BOARD}/"
  while IFS= read -r f; do rm "${BOARD}/${f}"; done < "${here}/changed/gone.txt"
  # shellcheck disable=SC2016 # the script's $1..$3 are its own
  bash -c 'set -euo pipefail; die() { exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; PROJECT_DIR="$1"; BOARD="$1/board"
    source "$2/bin/lib/board.sh"; cp -R "$3/." "${BOARD_STATE_DIR}/"; board_snap_written' \
    bash "${tmp}" "${root}" "${here}/changed/state"
  phase changed

  cp -R "${here}/own/state/." "${BOARD_STATE_DIR}/"
  board_snap_written
  phase own
} > "${here}/expected.tsv"
