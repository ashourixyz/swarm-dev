# shellcheck shell=bash
# harness.sh <prelude> <board.sh> <spec> — bash_compare_test.go's one bash process. It sources
# <prelude> (die, as bin/swarm.sh has it) and <board.sh>, then runs <spec>'s lines in order, each
# tab-separated:
#   project <dir> <board>   PROJECT_DIR, BOARD and BOARD_STATE_DIR for the lines after it
#   pass <dir>              the folder the pairs after it write to: <i>.<call>.o and <i>.<call>.e,
#                           and a line "<i> <call> <status>" in <dir>/rc
#   pair <i> <file> <key>   fm, get_fm, get_fm_or_gone and `get_fm - <key> < <file>`, each in a
#                           subshell of its own, so a die ends only that call (pair)
#   snapshot <mark>         board_snapshot <mark>, failing unless it took a snapshot
#   state <file> <line>     <file> now holds <line>
#   written                 board_snap_written, in a subshell, as a write in a $( ) makes it
# It runs under set -euo pipefail, as swarm.sh does: without pipefail, fm never reaches item_gone.
set -euo pipefail

# shellcheck source=/dev/null
source "$1"
PROJECT_DIR=""
# shellcheck source=/dev/null
source "$2"

# stdin_get_fm <file> <key> — get_fm - <key>, with <file> on stdin; a <file> that cannot be opened
# fails here, with bash's error on the call's stderr.
stdin_get_fm() { get_fm - "$2" < "$1"; }

# start <name> <i> <command>... — start <command> in the background, so set -e stays on inside it,
# with its output in OUT; PIDS and NAMES gain it.
start() {
  local c="$1" i="$2"
  shift 2
  "$@" 2> "${OUT}/${i}.${c}.e" > "${OUT}/${i}.${c}.o" &
  PIDS+=("$!"); NAMES+=("${i} ${c}")
}

# pair <i> <file> <key> — the four reads of one pair, at once (four processes, at most, so the run
# takes a quarter of the time), then each one's status in OUT/rc.
pair() {
  local n rc
  PIDS=(); NAMES=()
  start fm "$1" fm "$2" "$3"
  start get_fm "$1" get_fm "$2" "$3"
  start get_fm_or_gone "$1" get_fm_or_gone "$2" "$3"
  start stdin "$1" stdin_get_fm "$2" "$3"
  for n in 0 1 2 3; do
    wait "${PIDS[n]}" && rc=0 || rc=$?
    printf '%s %s\n' "${NAMES[n]}" "${rc}" >&9
  done
}

OUT=""
# shellcheck disable=SC2034 # board.sh reads BOARD and BOARD_STATE_DIR
while IFS=$'\t' read -r op a b c; do
  case "${op}" in
    project) PROJECT_DIR="${a}"; BOARD="${b}"; BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state" ;;
    pass) OUT="${a}"; exec 9>> "${OUT}/rc" ;;
    pair) pair "${a}" "${b}" "${c}" ;;
    snapshot) board_snapshot "${a}"; [[ -n "${BOARD_SNAP}" ]] || die "harness: board_snapshot took no snapshot" ;;
    state) printf '%s\n' "${b}" > "${a}" ;;
    written) ( board_snap_written ) ;;
    *) die "harness: unknown line: ${op}" ;;
  esac
done < "$3"
