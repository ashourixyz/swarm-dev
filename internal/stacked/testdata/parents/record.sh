#!/usr/bin/env bash
# record.sh <swarm-home> <events.tsv> — run stacked_parents from <swarm-home>'s bin/lib/merge.sh over
# <events.tsv> for each child that names a row and for one that names none (nobody), in each mode, and
# print one line per run: the child, the mode (none, on or left), and what stacked_parents printed
# on stdout in base64. It is how recorded.tsv was recorded:
#
# Run it over a tree whose bin/lib/merge.sh still has stacked_parents' awk, from before it ran the binary:
#
#   bash internal/stacked/testdata/parents/record.sh "$PWD" internal/stacked/testdata/parents/events.tsv \
#     > internal/stacked/testdata/parents/recorded.tsv
#
# It sources bin/lib's files in swarm.sh's order, as tests/events_tail_merge_test.sh's lib does.
set -uo pipefail
home="$1" log="$2"
# b64 — stdin in base64 on one line, on macOS's base64 and GNU's.
b64() { base64 | tr -d '\n'; }
# parents <child> <mode> — stacked_parents over the log, with the mode argument it takes: none gives none.
parents() {
  local mode=()
  [[ "$2" == none ]] || mode=("$2")
  ( PROJECT_DIR="$(dirname "${log}")"; SWARM_HOME="${home}"; BOARD="${PROJECT_DIR}/board"
    STATE_DIR="${PROJECT_DIR}/state"
    for l in agents build board merge; do
      # shellcheck source=/dev/null
      . "${home}/bin/lib/${l}.sh"
    done
    EVENTS_LOG="${log}"
    stacked_parents "$1" ${mode[@]+"${mode[@]}"} ) 2>/dev/null
}
for child in $(cut -f3 "${log}" | sort -u) nobody; do
  for mode in none on left; do
    printf '%s\t%s\t%s\n' "${child}" "${mode}" "$(parents "${child}" "${mode}" | b64)"
  done
done
