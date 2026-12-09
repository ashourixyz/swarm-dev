# shellcheck shell=bash
# diff_fixtures_flow_run_times.sh — tests/diff_run.sh's fixtures for flow's run_times section, which
# reads .swarm/run-times.tsv beside events.tsv and calls no gh, so FX_CALLS names none. Once the head
# has the marker bin/sections/flow/run_times, the base runs flow_run_times.py and the head the Go.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The window both fixtures pass, and the zone they read each row's local day in: New York, so a row
# just after midnight UTC falls on the day before.
FLOW_RUN_TIMES_SINCE=2026-10-02
FLOW_RUN_TIMES_UNTIL=2026-10-03
FLOW_RUN_TIMES_TZ=America/New_York

# flow_run_times_scene — diff_empty_project's project with a run-times.tsv that has a row of each kind
# the section reads or skips: next and status rows on both days of the window, one each side of it
# and one that moves into it in New York; loads under, at and over each band edge, a dash and a word;
# a CRLF line, a bad UTF-8 byte, a naive time, the wrong field counts, a command that is not counted,
# seconds that are no number, a time that does not parse, and a torn last line.
flow_run_times_scene() {
  diff_empty_project
  local log="${ROOT}/proj/.swarm/run-times.tsv"
  : > "${ROOT}/proj/.swarm/events.tsv"
  {
    for s in 7 1 10 3 5 2 9 4 8 6; do printf '2026-10-02T15:00:00Z\tnext\t%s.000\t1.50\n' "${s}"; done
    printf '2026-10-02T16:00:00Z\tstatus\t%s\t%s\n' 30.000 9.99 61.000 10 90.000 10.00 45.5 19.99 120.25 20 3.000 20.01
    printf '2026-10-03T12:00:00Z\tstatus\t%s\t-\n' 12.000 700.000
    printf '2026-10-03T12:00:00Z\tnext\t2.500\tbusy\n'
    printf '2026-10-04T02:00:00Z\tnext\t4.000\t1.00\n'   # still the 3rd in New York
    printf '2026-10-02T03:00:00Z\tnext\t400.000\t1.00\n' # the 1st in New York
    printf '2026-10-01T12:00:00Z\tstatus\t500.000\t2.00\n'
    printf '2026-10-05T12:00:00Z\tstatus\t500.000\t2.00\n'
    printf '2026-10-02T17:00:00Z\tstatus\t8.000\t3.00\r\n'
    printf '2026-10-02T17:00:00\tnext\t6.000\t3.00\n'
    printf '2026-10-02T17:00:00Z\tst\377atus\t1.000\t3.00\n'
    printf '2026-10-02T17:00:00Z\tdash\t3.000\t2.00\n'
    printf '2026-10-02T17:00:00Z\tstatus\t%s\t2.00\n' slow nan inf -5.000 1e3 .5
    printf '2026-10-02T17:00:00Z\tstatus \t1.000\t2.00\n'
    printf '2026-10-02T17:00:00Z\tstatus\t1.000\n'
    printf '2026-10-02T17:00:00Z\tstatus\t1.000\t2.00\textra\n'
    printf 'yesterday\tstatus\t1.000\t2.00\n'
    printf '2026-10-02T18:00:00Z\tstatus\t2.000\t2.00'
  } > "${log}"
}

# The section through swarm.sh flow, as a person runs it.
fx_flow_run_times() {
  flow_run_times_scene
  FX_ENV=(SWARM_FLOW_SECTIONS=run_times "TZ=${FLOW_RUN_TIMES_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_RUN_TIMES_SINCE}" --until "${FLOW_RUN_TIMES_UNTIL}")
}

# The section alone, over the same inputs: the head runs it with no python3.
fx_flow_run_times_body() {
  flow_run_times_scene
  FX_ENV=("TZ=${FLOW_RUN_TIMES_TZ}")
  flow_body run_times "${FLOW_RUN_TIMES_SINCE}" "${FLOW_RUN_TIMES_UNTIL}"
  FX_EXPECT="$(printf 'next\t13\t5.00\t9.00\t0%%')"
}
