# shellcheck shell=bash
# diff_fixtures_flow_merges.sh — tests/diff_run.sh's fixtures for flow's merges section
# (internal/sections/flow_merges.go, once bin/lib/flow_merges.py). merges_scene reaches each rule of the
# section; fx_flow_merges runs it through swarm.sh flow, and fx_flow_merges_body runs it alone through
# flow_body. fx_flow_merges_fails makes the section fail and shows the runner's line for it. None makes a
# gh or herdr call, and none needs a rows file, so each runs over a project with an events.tsv alone.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The window, every day in the past, so no run reads today. TZ puts the local day four hours behind UTC
# in October, so a line just before 04:00 UTC falls on the day before.
FM_SINCE=2026-10-01
FM_UNTIL=2026-10-03
FM_TZ=America/New_York

# merges_scene — diff_fixtures_cmds.sh's empty project with an events.tsv that reaches each rule of the
# section. Each group below says what it shows.
merges_scene() {
  diff_empty_project
  local T=$'\t' E="${ROOT}/proj/.swarm/events.tsv"
  ev() { printf '%s\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" "$4" >> "${E}"; }
  # s-a finishes on two days and counts once, on the newer; s-b finishes later in the file but at an
  # earlier time, so its newest line is the first. A reconcile finish counts; a reconcile ok without
  # `(finished`, and a finish whose outcome only starts with ok, do not. A key=value tail is cut first.
  ev 2026-10-01T12:00:00Z finish s-a ok
  ev 2026-10-02T12:00:00Z finish s-a ok
  ev 2026-10-03T12:00:00Z finish s-b ok
  ev 2026-10-01T12:00:00Z finish s-b ok
  ev 2026-10-01T15:00:00Z reconcile s-c "ok (finished https://github.com/o/r/pull/3)"
  ev 2026-10-01T15:10:00Z reconcile s-d ok
  ev 2026-10-01T15:20:00Z finish s-e "ok (https://github.com/o/r/pull/5)"
  ev 2026-10-01T15:30:00Z finish s-f "ok ~~ round=1"
  # Near local midnight: 03:59:59 UTC is the day before, 04:00:00 UTC the same day. A naive time is read
  # in TZ, and one with another offset by its instant.
  ev 2026-10-03T03:59:59Z finish s-g ok
  ev 2026-10-02T04:00:00Z finish s-h ok
  ev 2026-10-01T23:30:00 finish s-i ok
  ev 2026-10-03T01:00:00+02:00 finish s-j ok
  # Outside the window: s-k's newest line is after it, so its earlier one in the window does not count.
  ev 2026-10-01T09:00:00Z finish s-k ok
  ev 2026-10-05T09:00:00Z finish s-k ok
  ev 2026-09-20T09:00:00Z finish s-l ok
  # Held merges of each kind, one of a kind the section does not know and one with no hold= field, both
  # under unmarked, one just before local midnight, and merges that held nothing.
  ev 2026-10-01T09:00:00Z merge s-p "held: s-p changes hooks/x.sh, which only the user merges ~~ hold=protected"
  ev 2026-10-01T09:10:00Z merge s-m "held: s-m costs money; the user merges it ~~ hold=money"
  ev 2026-10-01T09:20:00Z merge s-d "held: s-d (dropped base lines: 1, first f: x) ~~ hold=dropped-lines"
  ev 2026-10-01T09:30:00Z merge s-u "held: s-u for a reason with a new kind ~~ hold=surprise"
  ev 2026-10-01T09:40:00Z merge s-o "held: s-o costs money; the user merges it"
  ev 2026-10-03T03:59:00Z merge s-q "held: s-q (dropped base lines unchecked: gh: HTTP 502) ~~ hold=dropped-lines"
  ev 2026-10-03T04:01:00Z merge s-q "held: s-q costs money ~~ hold=money"
  ev 2026-09-20T09:00:00Z merge s-v "held: s-v before the window ~~ hold=money"
  ev 2026-10-01T09:50:00Z merge s-r "the head abc1234 is not green: test failed"
  ev 2026-10-01T09:55:00Z merge s-s ok
  ev 2026-10-01T09:56:00Z finish s-t "held: a finish line is never a hold"
  # Skipped: a line of four fields and one of six, and a bad time on a finished and on a held line.
  printf '%s\n' "2026-10-01T10:00:00Z${T}finish${T}s-w${T}ok" >> "${E}"
  printf '%s\n' "2026-10-01T10:00:00Z${T}finish${T}s-x${T}-${T}ok${T}x" >> "${E}"
  ev 2026-13-01T10:00:00Z finish s-y ok
  ev not-a-time merge s-y "held: s-y ~~ hold=money"
  # A CRLF ends a line, and a byte that is not UTF-8 is dropped from the slug, so s-\xffz is s-z and
  # counts once, on its newer line.
  printf '%s\r\n' "2026-10-02T10:00:00Z${T}finish${T}s-z${T}-${T}ok" >> "${E}"
  printf '2026-10-02T11:00:00Z\tfinish\ts-\xffz\t-\tok\n' >> "${E}"
}

# swarm.sh flow's merges section over merges_scene.
fx_flow_merges() {
  merges_scene
  FX_ENV=(SWARM_FLOW_SECTIONS=merges "TZ=${FM_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FM_SINCE}" --until "${FM_UNTIL}")
}

# The section alone, through flow_body, over the same scene: a head with the marker runs the Go and
# starts no python3, which tests/nopy_list.txt's flow_merges_body line checks.
fx_flow_merges_body() {
  merges_scene
  FX_ENV=("TZ=${FM_TZ}")
  FX_EXPECT=$'day\tfinished'
  flow_body merges "${FM_SINCE}" "${FM_UNTIL}"
}

# A failing section through flow's runner: the one finish line is at the first instant of year 1 in UTC,
# so its local day under TZ falls in year 0 and date.fromtimestamp raises. Both trees print
# `error: merges: <python3's ValueError text>` under `## merges` on stdout and exit 1; the Python base
# also prints a traceback on stderr. The text is the diff-run job's python3's (3.14); a python3 before
# 3.14 words it `year 0 is out of range`, so a local run on one differs on that line alone.
fx_flow_merges_fails() {
  diff_empty_project
  printf '%s\tfinish\t%s\t-\tok\n' 0001-01-01T00:00:00Z s-a > "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=("TZ=${FM_TZ}")
  flow_runner merges -- "${FM_SINCE}" "${FM_UNTIL}"
}
