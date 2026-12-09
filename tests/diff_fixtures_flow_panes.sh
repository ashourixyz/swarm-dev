# shellcheck shell=bash
# diff_fixtures_flow_panes.sh — tests/diff_run.sh's fixtures for flow's panes section: through swarm.sh
# flow, and alone through tests/diff_fixtures_flow_body.sh's flow_body. Each runs over flow_panes_scene's
# events.tsv with the clock pinned and TZ=America/New_York, so a start's local day differs from its UTC
# day. The section reads no gh, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_PANES_NOW: 2026-11-20T12:00:00Z in epoch seconds, as SWARM_DASH_NOW takes it, the time an open
# pane's minutes run to. The window is 2026-11-18 to 2026-11-19, days before it.
FLOW_PANES_NOW=1795176000
FLOW_PANES_SINCE=2026-11-18
FLOW_PANES_UNTIL=2026-11-19

# flow_panes_line <time> <command> <target> <pane> <outcome>: one events.tsv line, version=0.30.1 added
# to the outcome's tail unless it names a version.
flow_panes_line() {
  local o="$5"
  if [[ "${o}" != *version=* ]]; then
    if [[ "${o}" == *" ~~ "* ]]; then o+=" version=0.30.1"; else o+=" ~~ version=0.30.1"; fi
  fi
  printf '%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "${o}"
}

# flow_panes_handover <time> <slug> <pane> <pr> [<version tail>]: a review agent's handover, its
# review-finished line and then its review line naming PR <pr>.
flow_panes_handover() {
  flow_panes_line "$1" review-finished "$2" "$3" "ok ~~ verdict=pass${5:+ $5}"
  flow_panes_line "$1" review "$2" "$3" "ok (https://github.com/o/r/pull/$4)${5:+ ~~ $5}"
}

# flow_panes_scene: the empty project, with an events.tsv that gives each rule of the section a row,
# in time order. New York is UTC-5 in November.
#   s-a: handover, a red merge that does not count, then a merge 10 minutes in and its close: merge 10.
#   s-b: handover and close 45 minutes on: handover 45, past 30.
#   s-c: handover on the 19th and never closed: open, to the pinned now.
#   s-d: a retired pane; its merge names the PR URL and its close names review-s-d-done: merge 5.
#   s-e: closed by a 0.30.0 `close review-s-e`: handover 20. A 0.30.1 one for s-k closes nothing.
#   s-g: a 0.30.0 handover never closed: unlogged. s-u: a 0.30.0 handover, then a merge: merge unlogged.
#   s-m: a merge, then `merged elsewhere`, never closed: the first merge stays the start.
#   s-h: two handovers in one pane, closed 10 minutes after the second.
#   s-r: two panes of one story, the first closed; s-x and s-y close at 2.5 and 3.5 minutes, which
#   round half to even, to 2 and 4; s-z hands over with a +01:00 offset and a fraction of a second.
#   s-l hands over from pane -, and s-f has a review line with no review-finished line: no row.
#   s-w hands over at 03:00Z on the 18th, the 17th in New York: outside the window.
#   A line with a time that does not parse, a line of four columns and a line with bad UTF-8 are
#   skipped; s-t's handover has a junk byte in its review line's tail.
flow_panes_scene() {
  diff_empty_project
  local d=2026-11-18 e=2026-11-19
  {
    flow_panes_handover "${d}T03:00:00Z" s-w w1:p20 20
    flow_panes_handover "${d}T13:00:00Z" s-g w1:p1 7 version=0.30.0
    flow_panes_handover "${d}T13:30:00Z" s-u w1:p14 14 version=0.30.0
    flow_panes_line "${d}T13:40:00Z" merge s-u w1:p0 ok
    flow_panes_handover "${d}T14:00:00Z" s-m w1:p12 12
    flow_panes_line "${d}T14:20:00Z" merge s-m w1:p12 ok
    flow_panes_line "${d}T15:00:00Z" merge s-m w1:p0 "merged elsewhere"
    flow_panes_handover "${d}T15:00:00Z" s-b w1:p3 2
    flow_panes_handover "${d}T15:10:00Z" s-a w1:p2 1
    flow_panes_line "${d}T15:15:00Z" merge s-a w1:p2 "the head abc1234 is not green: test failed"
    flow_panes_line "${d}T15:20:00Z" merge s-a w1:p2 ok
    flow_panes_line "${d}T15:30:00Z" pane-closed review-s-a w1:p0 "ok ~~ pane=w1:p2 slug=s-a role=review"
    flow_panes_line "${d}T15:45:00Z" pane-closed review-s-b w1:p0 "ok ~~ pane=w1:p3 slug=s-b role=review"
    flow_panes_handover "${d}T16:00:00Z" s-h w1:p5 8
    flow_panes_handover "${d}T16:00:00Z" s-r w1:p7 9
    flow_panes_handover "${d}T16:05:00Z" s-d w1:p4 4
    flow_panes_line "${d}T16:10:00Z" merge https://github.com/o/r/pull/4 w1:p0 ok
    flow_panes_handover "${d}T16:12:00Z" s-r w1:p8 9
    flow_panes_line "${d}T16:15:00Z" pane-closed review-s-d-done w1:p0 "ok ~~ pane=w1:p4 slug=s-d role=review"
    flow_panes_handover "${d}T16:20:00Z" s-e w1:p6 5
    flow_panes_line "${d}T16:20:00Z" pane-closed review-s-r-done w1:p0 "ok ~~ pane=w1:p7 slug=s-r role=review"
    flow_panes_handover "${d}T16:25:00Z" s-k w1:p10 11
    flow_panes_line "${d}T16:30:00Z" review-agent s-f w1:p0 ok
    flow_panes_line "${d}T16:31:00Z" review s-f w1:p0 "ok (https://github.com/o/r/pull/6)"
    flow_panes_handover "${d}T16:35:00Z" s-l - 13
    flow_panes_line "${d}T16:40:00Z" close review-s-e w1:p0 "ok ~~ version=0.30.0"
    flow_panes_line "${d}T16:41:00Z" close review-s-k w1:p0 ok
    flow_panes_handover "${d}T17:00:00Z" s-h w1:p5 8
    flow_panes_line "${d}T17:10:00Z" pane-closed review-s-h w1:p0 "ok ~~ pane=w1:p5 slug=s-h role=review"
    flow_panes_handover "${d}T18:00:00Z" s-x w1:p15 15
    flow_panes_line "${d}T18:02:30Z" pane-closed review-s-x w1:p0 "ok ~~ pane=w1:p15 slug=s-x role=review"
    flow_panes_handover "${d}T18:00:00Z" s-y w1:p16 16
    flow_panes_line "${d}T18:03:30Z" pane-closed review-s-y w1:p0 "ok ~~ pane=w1:p16 slug=s-y role=review"
    flow_panes_handover "${d}T19:00:00.5+01:00" s-z w1:p17 17
    printf 'not-a-time\treview-finished\ts-q\tw1:p18\tok ~~ verdict=pass\n'
    printf '%s\treview\ts-q\tw1:p18\n' "${d}T19:00:00Z"
    printf '%s\treview-finished\ts-t\tw1:p19\tok ~~ verdict=pass\n' "${d}T19:30:00Z"
    printf '%s\treview\ts-t\tw1:p19\tok (https://github.com/o/r/pull/19) ~~ version=0.30.1 note=\xff\n' "${d}T19:30:00Z"
    flow_panes_handover "${e}T20:00:00Z" s-c w1:p9 3
    flow_panes_line "${e}T21:00:00Z" pane-closed s-c w1:p0 "ok ~~ pane=w1:p9 slug=s-c role=builder"
  } > "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=(TZ=America/New_York "SWARM_DASH_NOW=${FLOW_PANES_NOW}")
}

# flow's panes section over the scene, through swarm.sh flow's runner.
fx_flow_panes() {
  flow_panes_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=panes)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_PANES_SINCE}" --until "${FLOW_PANES_UNTIL}")
}

# The panes section alone over the scene: the base runs flow_panes.py, the head the Go.
fx_flow_panes_body() {
  flow_panes_scene
  flow_body panes "${FLOW_PANES_SINCE}" "${FLOW_PANES_UNTIL}"
}

# A naive and an aware start in one log: the section prints its header, then fails with Python's
# compare text, through swarm.sh flow so both trees go through the runner's error line. stderr is
# dropped: the Python prints a traceback there, which the Go has no copy of.
fx_flow_panes_mixed() {
  diff_empty_project
  {
    flow_panes_handover 2026-11-18T15:00:00Z s-a w1:p2 1
    flow_panes_handover 2026-11-18T16:00:00 s-b w1:p3 2
  } > "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=(TZ=America/New_York "SWARM_DASH_NOW=${FLOW_PANES_NOW}" SWARM_FLOW_SECTIONS=panes)
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  FX_CMD=(bash -c 'exec bash "$@" 2> /dev/null' flow_panes_mixed "${TREE}/bin/swarm.sh" flow
    --since "${FLOW_PANES_SINCE}" --until "${FLOW_PANES_UNTIL}")
}
