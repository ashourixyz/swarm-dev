# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in costs.go replaces.
# Run it from anywhere, with no argument: `bash internal/graph/testdata/costs/record.sh`.
#
# It copies board/ and state/ to a temp project, makes board/stories/unreadable.md unreadable (mode
# 000, which git cannot keep), sources board.sh as bin/swarm.sh does (with die), and prints one row a
# call: <function> TAB <argument> TAB <merge> TAB <merge_costs> TAB <exit status> TAB <stdout>
# costs_value and costs_money take an item, relative to board/, and read no setting ("-" for both).
# money_walk takes slugs, and the two settings costs_lifted reads. The argument and stdout are
# Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them, and stdout is kept
# whole, its trailing newline too. stderr is dropped. costs_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C: a character class such as
# [:space:] then means ASCII whitespace. The fixtures are ASCII: for a byte outside it, bash's answer
# turns on the awk and the locale, and costs_test.go's TestCostsOutsideASCII holds the Go's answer for
# those. Run it again only to add a fixture, and read the diff. Run it
# as a user that is not root: root reads a file with mode 000, and its unreadable rows would be wrong.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD_STATE_DIR and the CFG_ settings are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

mkdir -p "${tmp}/.swarm/board-state"
cp -R "${here}/board" "${tmp}/board"
cp -R "${here}/state/." "${tmp}/.swarm/board-state/"
chmod 000 "${tmp}/board/stories/unreadable.md"

die() { echo "swarm: $*" >&2; exit 1; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
BOARD_STATE_DIR="${tmp}/.swarm/board-state"
CFG_merge=human
CFG_merge_costs=off

# quote <text> — <text> Go-quoted without its quotes.
quote() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <function> <argument> <merge> <merge_costs> — run <function> <argument> with the two settings
# and print its row. A sentinel keeps the trailing newlines $( ) would drop.
row() {
  local out rc
  CFG_merge="$3"; CFG_merge_costs="$4"
  if [[ "$1" == money_walk ]]; then
    out="$("$1" "$2" 2>/dev/null && rc=0 || rc=$?; printf 'x%s' "${rc}")"
  else
    out="$("$1" "${BOARD}/$2" 2>/dev/null && rc=0 || rc=$?; printf 'x%s' "${rc}")"
  fi
  rc="${out##*x}"; out="${out%x*}"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$(quote "$2")" "${3:--}" "${4:--}" "${rc}" "$(quote "${out}")"
}

{
  for f in "${BOARD}"/stories/*.md "${BOARD}"/epics/*.md; do
    row costs_value "${f#"${BOARD}/"}" - -
    row costs_money "${f#"${BOARD}/"}" - -
  done
  row costs_value stories/gone.md - -
  row costs_money stories/gone.md - -
  for f in "${BOARD}"/stories/*.md "${BOARD}"/epics/*.md; do
    s="${f##*/}"
    row money_walk "${s%.md}" human off
  done
  for a in "" no-such-story "none money" "unknown money" $'none\nmoney' $'none\tmoney' "  none   stack-child  " "money money"; do
    row money_walk "${a}" human off
  done
  for a in stack-child unknown unreadable; do
    row money_walk "${a}" agent on
    row money_walk "${a}" agent off
    row money_walk "${a}" human on
  done
} > "${here}/expected.tsv"
