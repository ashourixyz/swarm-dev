# shellcheck shell=bash
# harness.sh <prelude> <binary.sh> <board.sh> <spec> <progress> — bash_compare_test.go's one bash
# process. It sources <prelude> (die and board_rel, as bin/swarm.sh has them), <binary.sh> (binary_run,
# which board.sh's readers of lists start the binary with: board_snapshot's index reads after: so) and
# <board.sh>, then runs <spec>'s lines in order,
# each tab-separated, and writes "<op> <first field> <SECONDS>" to <progress> as each line but a pair
# starts, and "end - <SECONDS>" once all have run, so the test can say how long each pass took:
#   project <dir> <board>   PROJECT_DIR, BOARD and BOARD_STATE_DIR for the lines after it, with no
#                           snapshot standing
#   pass <dir>              the folder the pairs after it write to: <i>.<call>.o and <i>.<call>.e,
#                           and a line "<i> <call> <status>" in <dir>/rc
#   pair <i> <file> <key>   fm, get_fm, get_fm_or_gone and `get_fm - <key> < <file>`, each in a
#                           subshell of its own, so a die ends only that call, BATCH pairs at once (pair)
#   snapshot <mark>         board_snapshot <mark>, failing unless it took a snapshot
#   state <file> <line>     <file> now holds <line>
#   written                 board_snap_written, in a subshell, as a write in a $( ) makes it
# It runs under set -euo pipefail, as swarm.sh does: without pipefail, fm never reaches item_gone.
set -euo pipefail

# shellcheck source=/dev/null
source "$1"
# shellcheck source=/dev/null
source "$2"
PROJECT_DIR=""
# shellcheck source=/dev/null
source "$3"

# stdin_get_fm <file> <key> — get_fm - <key>, with <file> on stdin; a <file> that cannot be opened
# fails here, with bash's error on the call's stderr.
stdin_get_fm() { get_fm - "$2" < "$1"; }

# BATCH: how many pairs' reads run at once. A pair's four reads take as long as the slowest, so one
# pair at a time left most of each wait idle: the board corpus's two passes took most of go test's
# 10 minutes on macOS.
BATCH=4
PIDS=(); NAMES=()

# start <name> <i> <command>... — start <command> in the background, so set -e stays on inside it,
# with its output in OUT; PIDS and NAMES gain it.
start() {
  local c="$1" i="$2"
  shift 2
  "$@" 2> "${OUT}/${i}.${c}.e" > "${OUT}/${i}.${c}.o" &
  PIDS+=("$!"); NAMES+=("${i} ${c}")
}

# flush — wait for every read started, and write each one's status in OUT/rc.
flush() {
  local n=0 rc
  while [[ ${n} -lt ${#PIDS[@]} ]]; do
    wait "${PIDS[n]}" && rc=0 || rc=$?
    printf '%s %s\n' "${NAMES[n]}" "${rc}" >&9
    n=$((n + 1))
  done
  PIDS=(); NAMES=()
}

# pair <i> <file> <key> — start the four reads of one pair, and flush once BATCH pairs' reads run
# (4 * BATCH processes, at most).
pair() {
  start fm "$1" fm "$2" "$3"
  start get_fm "$1" get_fm "$2" "$3"
  start get_fm_or_gone "$1" get_fm_or_gone "$2" "$3"
  start stdin "$1" stdin_get_fm "$2" "$3"
  [[ ${#PIDS[@]} -lt $((4 * BATCH)) ]] || flush
}

OUT=""
exec 8> "$5"
# shellcheck disable=SC2034 # board.sh reads BOARD and BOARD_STATE_DIR
while IFS=$'\t' read -r op a b c; do
  # Every read finishes before any other line runs: a snapshot, a state write or the next pass.
  [[ "${op}" == pair ]] || { flush; printf '%s %s %s\n' "${op}" "${a}" "${SECONDS}" >&8; }
  case "${op}" in
    # board_snap_drop: the last project's snapshot goes here, once. Left standing, each read of this
    # project's plain pass dropped it in its own subshell, one compgen and an unset per variable.
    project) board_snap_drop; PROJECT_DIR="${a}"; BOARD="${b}"; BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state" ;;
    pass) OUT="${a}"; exec 9>> "${OUT}/rc" ;;
    pair) pair "${a}" "${b}" "${c}" ;;
    snapshot) board_snapshot "${a}"; [[ -n "${BOARD_SNAP}" ]] || die "harness: board_snapshot took no snapshot" ;;
    state) printf '%s\n' "${b}" > "${a}" ;;
    written) ( board_snap_written ) ;;
    *) die "harness: unknown line: ${op}" ;;
  esac
done < "$4"
flush
printf 'end - %s\n' "${SECONDS}" >&8
