# shellcheck shell=bash
# diff_fixtures_run_times.sh — tests/diff_run.sh's fixtures for the row status and next each log in
# .swarm/run-times.tsv (internal/runtimes). Each prints the command column of every row and how many rows
# there are; the files stream compares the rows whole, their time, seconds and load masked.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RUN_TIMES_ROWS: the bash that defines rows <project>, which prints "row <command>" for each row of its
# log and then "rows <n>". It starts no program, so nopy_test.sh's stubs see the command's own alone.
# shellcheck disable=SC2016 # the command's own bash expands it
RUN_TIMES_ROWS='rows() {
  local n=0 at cmd rest
  if [[ -f "$1/.swarm/run-times.tsv" ]]; then
    while IFS=$'"'\\t'"' read -r at cmd rest; do n=$((n + 1)); echo "row ${cmd}"; done < "$1/.swarm/run-times.tsv"
  fi
  echo "rows ${n}"
}
'

# next, then status, each leaving a row; a next and a status under a timed run (SWARM_RUN_TIMED set), which leave none; and
# a next in a project with no .swarm/.
fx_run_times() {
  diff_empty_project
  mkdir -p "${ROOT}/bare/.claude/swarm"
  git -C "${ROOT}/bare" init -q
  : > "${ROOT}/bare/.claude/swarm/config"
  # shellcheck disable=SC2016 # the command's own bash expands it
  FX_CMD=(bash -c "${RUN_TIMES_ROWS}"'
    for c in next status; do bash "$1" "${c}"; echo "${c} exit $?"; done
    rows "$2"
    for c in next status; do SWARM_RUN_TIMED=1 bash "$1" "${c}" > /dev/null; echo "nested ${c} exit $?"; done
    rows "$2"
    cd "$3" || exit 1
    bash "$1" next; echo "bare next exit $?"
    rows "$3"' run-times "${TREE}/bin/swarm.sh" "${ROOT}/proj" "${ROOT}/bare")
}

# next's binary alone, with the frame swarm.sh hands it (nxf_body): it logs the row itself, starting no
# program to read the clock or the load. nxf_body's project has no .swarm/, without which no row is logged.
fx_run_times_body() {
  nxf_body next
  mkdir -p "${ROOT}/proj/.swarm"
  # shellcheck disable=SC2016 # the command's own bash expands it
  FX_CMD=(bash -c "${RUN_TIMES_ROWS}"'"$1" next || exit; rows "$2"' run-times "${FX_CMD[0]}" "${ROOT}/proj")
  FX_EXPECT="row next"
}
