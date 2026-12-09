# shellcheck shell=bash
# diff_fixtures_flow_test_runs.sh — tests/diff_run.sh's fixtures for flow's test_runs section, over
# one project's test-runs.tsv and events.tsv: fx_flow_test_runs runs it through swarm.sh flow, and
# fx_flow_test_runs_body alone through flow_body (diff_fixtures_flow_body.sh). Neither calls gh or
# herdr. TZ is Asia/Tokyo, so a run that starts late in the evening in UTC falls on the next local day.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The window both fixtures read: --until is a past day, so no run of the clock's today counts.
FLOW_TEST_RUNS_SINCE=2026-10-01
FLOW_TEST_RUNS_UNTIL=2026-10-03

# flow_test_runs_scene — the empty project, with a test-runs.tsv that has a run in every at_once
# bucket, more than five full runs (two tied on their seconds), a start line alone, two runs that
# start in the same second told apart by their PIDs, an end line with no start line, a load that is
# no number, an interrupted run, a filtered run, a shard, builders' runs, a run outside the window,
# one that the zone moves into it and a torn last line; and an events.tsv with test.sh's reap lines
# in and out of the window, one with a tail, one with a naive time, one with more text after its
# outcome, and codex-review's reap line, which is not counted.
flow_test_runs_scene() {
  diff_empty_project
  local log="${ROOT}/proj/.swarm/test-runs.tsv" t=$'\t'
  # flow_test_runs_line <start> <seconds> <filter> <branch> <start load> <others at start> <others at end> <status> <pid>
  flow_test_runs_line() {
    printf '%s\t\t\t4\t%s\t%s\t%s\t10\t%s\t\t%s\n' "$1" "$3" "$4" "$5" "$6" "$9" >> "${log}"
    printf '%s\t%s\t%s\t4\t%s\t%s\t99.00\t10\t%s\t%s\t%s\n' "$1" "$1" "$2" "$3" "$4" "$7" "$8" "$9" >> "${log}"
  }
  : > "${log}"
  printf '2026-10-01T01:00:00Z\t\t\t4\tall\tb-alone\t1.00\t10\t0\t\t1\n' >> "${log}"
  flow_test_runs_line 2026-10-01T02:00:00Z 100 all main 1.00 0 0 0 11
  flow_test_runs_line 2026-10-01T03:00:00Z 250 all main 2.50 0 0 1 12
  flow_test_runs_line 2026-10-01T04:00:00Z 250 all b-tie 3.25 1 0 0 13
  flow_test_runs_line 2026-10-01T05:00:00Z 400 all main 4.00 0 2 0 14
  flow_test_runs_line 2026-10-01T06:00:00Z 700 all story/full 5.00 3 1 0 15
  flow_test_runs_line 2026-10-01T07:00:00Z 900 all main - 6 2 0 16
  flow_test_runs_line 2026-10-01T08:00:00Z 1300 all main 8.75 0 0 130 17
  flow_test_runs_line 2026-10-01T09:00:00Z 60 tests/a_test.sh story/a 1.00 0 0 0 18
  flow_test_runs_line 2026-10-01T10:00:00Z 90 'all shard 1/4' story/b 1.00 0 0 0 19
  flow_test_runs_line 2026-10-02T01:00:00Z 120 '3 files' story/c 1.00 0 0 1 20
  flow_test_runs_line 2026-09-30T10:00:00Z 5000 all main 9.00 0 0 0 21
  flow_test_runs_line 2026-09-30T16:00:00Z 333 all main 1.10 0 0 0 22
  flow_test_runs_line 2026-10-03T16:00:00Z 444 all main 1.20 0 0 0 23
  printf '%s\n' "2026-10-02T03:00:00Z${t}${t}${t}4${t}all${t}b-same${t}7.00${t}10${t}4${t}${t}600" \
    "2026-10-02T03:00:00Z${t}${t}${t}4${t}all${t}b-same${t}6.00${t}10${t}0${t}${t}700" \
    "2026-10-02T03:00:00Z${t}x${t}600${t}4${t}all${t}b-same${t}99.00${t}10${t}0${t}0${t}600" \
    "2026-10-02T03:00:00Z${t}x${t}700${t}4${t}all${t}b-same${t}99.00${t}10${t}0${t}0${t}700" \
    "2026-10-02T04:00:00Z${t}x${t}650${t}4${t}all${t}b-nostart${t}5.50${t}10${t}5${t}0${t}800" >> "${log}"
  printf '2026-10-02T05:00:00Z\tx\t77\t4\ttests/b_test.sh\tstory/torn\t99.00\t10\t0\t0\t9' >> "${log}"
  printf '%s\n' "2026-10-01T10:00:00Z${t}reap${t}tests/a_test.sh${t}-${t}TIMEOUT after 600s" \
    "2026-10-02T10:00:00Z${t}reap${t}tests/b_test.sh${t}-${t}TIMEOUT after 1800s ~~ slug=s" \
    "2026-10-02T10:30:00Z${t}reap${t}tests/f_test.sh${t}-${t}TIMEOUT after 60s, then more" \
    "2026-10-02T11:00:00Z${t}reap${t}codex-review${t}-${t}timed out after 10 min" \
    "2026-10-02T12:00:00${t}reap${t}tests/c_test.sh${t}-${t}TIMEOUT after 600s" \
    "2026-09-29T10:00:00Z${t}reap${t}tests/d_test.sh${t}-${t}TIMEOUT after 600s" \
    "2026-10-03T16:30:00Z${t}reap${t}tests/e_test.sh${t}-${t}TIMEOUT after 600s" > "${ROOT}/proj/.swarm/events.tsv"
}

# swarm.sh flow with test_runs alone, over flow_test_runs_scene's project.
fx_flow_test_runs() {
  flow_test_runs_scene
  FX_ENV=(TZ=Asia/Tokyo SWARM_FLOW_SECTIONS=test_runs)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_TEST_RUNS_SINCE}" --until "${FLOW_TEST_RUNS_UNTIL}")
}

# The section alone, through flow_body, over the same project and window.
fx_flow_test_runs_body() {
  flow_test_runs_scene
  FX_ENV=(TZ=Asia/Tokyo)
  flow_body test_runs "${FLOW_TEST_RUNS_SINCE}" "${FLOW_TEST_RUNS_UNTIL}"
}
