# shellcheck shell=bash
# diff_fixtures_flow_start_failures.sh — tests/diff_run.sh's fixtures for flow's start_failures section
# (internal/sections/flow_start_failures.go, once bin/lib/flow_start_failures.py). start_failures_scene
# reaches each rule of the section; fx_flow_start_failures runs it through swarm.sh flow, and
# fx_flow_start_failures_body runs it alone through flow_body. fx_flow_start_failures_fails makes the
# section fail and shows flow's line for it, and fx_flow_start_failures_unreadable gives it an events.tsv
# it cannot read. None makes a gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The window, both days in the past, so no run reads today. TZ puts the local day five hours behind UTC
# in October, so a line after midnight UTC falls on the day before.
SF_SINCE=2026-10-01
SF_UNTIL=2026-10-02
SF_TZ=America/New_York

# start_failures_scene — diff_fixtures_cmds.sh's empty project with an events.tsv that reaches each rule
# of the section. Each line below says what it shows.
start_failures_scene() {
  diff_empty_project
  local T=$'\t' E="${ROOT}/proj/.swarm/events.tsv"
  ev() { printf '%s\treview-agent\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${E}"; }
  retry() { printf '%s\tstart-retry\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${E}"; }
  # start-retry lines: saved (ok and ok <text>), not saved (ok-b's outcome only starts with ok), one
  # after midnight UTC that is the day before locally, one outside the window, one with a bad time.
  retry 2026-10-01T09:00:00Z conduct-a "ok (conduct-a: the pane's shell did not take the agent's environment)"
  retry 2026-10-01T09:30:00Z ok-b "ok-b: the pane's shell did not take the agent's environment"
  retry 2026-10-02T15:00:00Z conduct-c ok
  retry 2026-10-03T02:00:00Z conduct-d "ok ~~ round=1"
  retry 2026-10-04T12:00:00Z conduct-z ok
  retry not-a-time conduct-y ok
  # s-a did not start and an ok start came 9 minutes later: restarted. s-b's start was unclear and its
  # ok start came 10 minutes and 1 second later: not restarted. s-c's ok start came exactly 10 minutes
  # later, given in another offset: restarted.
  ev 2026-10-01T10:00:00Z s-a "review-agent: review-s-a did not start (its pane w1-3 is closed)"
  ev 2026-10-01T10:09:00Z s-a "ok (https://github.com/o/r/pull/1)"
  ev 2026-10-01T10:00:00Z s-b "review-agent: review-s-b's start was unclear: it reads idle"
  ev 2026-10-01T10:10:01Z s-b ok
  ev 2026-10-01T11:00:00+00:00 s-c "review-agent: review-s-c did not start"
  ev 2026-10-01T13:10:00+02:00 s-c "okay, an outcome that only starts with ok"
  # s-d's ok start came before its failure: not restarted. s-e's only later ok start is s-x's.
  ev 2026-10-01T12:00:00Z s-d ok
  ev 2026-10-01T12:05:00Z s-d "review-agent: review-s-d did not start; it ran nothing: no-pane"
  ev 2026-10-01T12:10:00Z s-e "review-agent: review-s-e did not start"
  ev 2026-10-01T12:11:00Z s-x ok
  # s-f took its brief and stopped on an expired login, and two ok starts follow: the second, in reach.
  ev 2026-10-01T13:00:00Z s-f "review-agent: review-s-f took its brief and stopped on an expired login"
  ev 2026-10-01T14:00:00Z s-f ok
  ev 2026-10-01T13:05:00Z s-f ok
  # Naive times on both sides subtract, by their clock fields: s-g is restarted, s-h is not.
  ev 2026-10-01T15:00:00 s-g "review-agent: review-s-g did not start"
  ev 2026-10-01T15:04:00 s-g ok
  ev 2026-10-01T15:00:00 s-h "review-agent: review-s-h did not start"
  ev 2026-10-01T15:20:00 s-h ok
  # A failure after midnight UTC is the day before locally, so s-j's UTC day after the window is in it;
  # s-k's is before the window and is left out.
  ev 2026-10-02T03:00:00Z s-i "review-agent: review-s-i did not start"
  ev 2026-10-03T03:00:00Z s-j "review-agent: review-s-j did not start"
  ev 2026-09-30T12:00:00Z s-k "review-agent: review-s-k did not start"
  # Not failed starts: another slug's text, a refusal, a line of four columns and one of six, a bad time.
  ev 2026-10-01T16:00:00Z s-l "review-agent: review-s-m did not start"
  ev 2026-10-01T16:01:00Z s-l "review-agent: x is not a PR URL"
  printf '%s\n' "2026-10-01T16:02:00Z${T}review-agent${T}s-n${T}review-agent: review-s-n did not start" >> "${E}"
  printf '%s\n' "2026-10-01T16:03:00Z${T}review-agent${T}s-n${T}-${T}review-agent: review-s-n did not start${T}x" >> "${E}"
  ev 2026-13-01T10:00:00Z s-n "review-agent: review-s-n did not start"
  # A key=value tail is cut from the outcome, a CRLF ends a line, and a byte that is not UTF-8 is dropped.
  ev 2026-10-01T17:00:00Z s-o "review-agent: review-s-o did not start ~~ round=2 by=lead"
  printf '%s\r\n' "2026-10-01T17:03:00Z${T}review-agent${T}s-o${T}-${T}ok" >> "${E}"
  printf '2026-10-01T18:00:00Z\treview-agent\ts-\xffp\t-\treview-agent: review-s-p did not start\n' >> "${E}"
  # A failed start with no ok start at all, on the window's last day.
  ev 2026-10-02T20:00:00Z s-q "review-agent: review-s-q's start was unclear"
}

# swarm.sh flow's start_failures section over start_failures_scene.
fx_flow_start_failures() {
  start_failures_scene
  FX_ENV=(SWARM_FLOW_SECTIONS=start_failures "TZ=${SF_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${SF_SINCE}" --until "${SF_UNTIL}")
}

# The section alone, through flow_body, over the same scene: a head with the marker runs the Go and
# starts no python3, which tests/nopy_list.txt's flow_start_failures_body line checks.
fx_flow_start_failures_body() {
  start_failures_scene
  FX_ENV=("TZ=${SF_TZ}")
  FX_EXPECT=$'day\tretried\tsaved'
  flow_body start_failures "${SF_SINCE}" "${SF_UNTIL}"
}

# A failing section through flow's runner: a failed start's time is aware and its restart's is naive, so
# the section fails on the subtraction, and merges, a section this epic does not port, still prints.
# Both trees print `error: start_failures: can't subtract offset-naive and offset-aware datetimes` on
# stdout and exit 1; the Python base also prints a traceback on stderr.
fx_flow_start_failures_fails() {
  diff_empty_project
  local E="${ROOT}/proj/.swarm/events.tsv"
  printf '%s\treview-agent\t%s\t-\t%s\n' 2026-10-01T10:00:00Z s-a "review-agent: review-s-a did not start" \
    2026-10-01T10:05:00 s-a ok >> "${E}"
  FX_ENV=(SWARM_FLOW_SECTIONS="start_failures merges" "TZ=${SF_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${SF_SINCE}" --until "${SF_UNTIL}")
}

# events.tsv is a folder, so the section cannot read it: both trees print an error line under the
# heading and exit 1, the Python base with its OSError's text and a traceback, the Go with Go's os error.
fx_flow_start_failures_unreadable() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=(SWARM_FLOW_SECTIONS=start_failures "TZ=${SF_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${SF_SINCE}" --until "${SF_UNTIL}")
}
