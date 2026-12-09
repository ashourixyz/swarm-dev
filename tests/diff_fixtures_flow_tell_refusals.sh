# shellcheck shell=bash
# diff_fixtures_flow_tell_refusals.sh — tests/diff_run.sh's fixtures for flow's tell_refusals section:
# fx_flow_tell_refusals runs it through swarm.sh flow, and fx_flow_tell_refusals_body alone through
# flow_body (diff_fixtures_flow_body.sh). Both read tell_refusals_scene's logs under TZ=America/New_York,
# so a time's local day differs from its UTC day. fx_flow_tell_refusals_overflow runs it through
# swarm.sh flow over a time whose local read Python fails on. None makes a gh or herdr call: agents.tsv
# holds no builder, so flow builds no outcomes rows, and FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The window both fixtures pass, which ends long before today, and the zone they run in.
TELL_REFUSALS_SINCE=2026-10-01
TELL_REFUSALS_UNTIL=2026-10-02
TELL_REFUSALS_TZ=America/New_York

# tell_refusals_scene — diff_empty_project with an agents.tsv and an events.tsv that reach each rule
# of the section:
#   - agents.tsv names b1 and a slug cut to agent_name's 32 characters, on review lines (no builder),
#     a CRLF line, and a line of two fields whose name is not read.
#   - Tells in the window by UTC time, by a naive local time and by a date alone; one whose UTC day is
#     in the window and whose New York day is not, and the reverse; and a time that does not parse.
#   - Outcomes that are tells and not refusals (ok, queued:, replaced:, and `herdr sent it the brief`
#     on tell and tell:findings) and the same text on tell:nudge, which is refused.
#   - state= fields, one of them state=all, and lines with none; could not reach refusals to three
#     targets, two of which tie; a target written in capitals; a byte that is not UTF-8.
#   - Lines that are no tell: another kind, a kind that only starts with tell, 4 and 6 fields.
tell_refusals_scene() {
  diff_empty_project
  local P="${ROOT}/proj" long=a-story-slug-well-past-the-agent-name-cut
  {
    printf '2026-10-01\treview\tb1\tclaude\topus\thigh\t-\r\n'
    printf '2026-10-01\treview\ta-story-slug-well-past-the-agent\tclaude\topus\thigh\t-\n'
    printf '2026-10-01\tghost\n'
  } > "${P}/.swarm/agents.tsv"
  tr_ev() { printf '%s\t%s\t%s\t-\t%s\n' "$@" >> "${P}/.swarm/events.tsv"; }
  tr_ev 2026-10-01T03:00:00Z tell:nudge b1 "could not reach b1: before the window in New York ~~ state=gone"
  tr_ev 2026-10-01T09:00:00Z tell:nudge b1 "could not reach b1: its Claude session has ended (gone) ~~ state=gone"
  tr_ev 2026-10-01T09:01:00Z tell:resume B1 "b1: Claude Code gives no state for its session (unknown) ~~ state=unknown"
  tr_ev 2026-10-01T09:02:00 tell:nudge b1 "tell: b1 was not told: herdr could not list its agents"
  tr_ev 2026-10-01 tell:findings b1 ok
  tr_ev 2026-10-01T09:04:00-04:00 tell:findings b1 "queued: b1 (busy); delivered when its turn ends ~~ state=busy"
  tr_ev 2026-10-01T09:05:00Z tell:findings b1 "replaced: b1's findings tell, by a newer one"
  tr_ev 2026-10-01T09:06:00Z tell:findings b1 "b1: herdr sent it the brief once; the findings count as delivered"
  tr_ev 2026-10-01T09:06:30Z tell b1 "b1: herdr sent it the brief once"
  tr_ev 2026-10-01T09:07:00Z tell:nudge b1 "b1: herdr sent it the brief once, but a nudge is no brief ~~ state=herdr:idle"
  tr_ev 2026-10-01T09:08:00Z tell:nudge "${long}" "${long:0:32} is waiting on a prompt ~~ state=herdr:blocked"
  tr_ev 2026-10-01T09:09:00Z tell:note ghost "could not reach ghost: no agent holds the name ~~ state=none"
  tr_ev 2026-10-01T09:10:00Z tell ghost "could not reach ghost: no agent holds the name ~~ state=none"
  tr_ev 2026-10-01T09:11:00Z tell:nudge ok "ok is waiting on dialog open ~~ state=waiting:dialog_open"
  tr_ev 2026-10-01T09:12:00Z tell:nudge zz "could not reach zz (status 'odd'): is its pane still open? ~~ state=all"
  tr_ev 2026-10-01T09:13:00Z tell:nudge $'y\xffy' "could not reach y: a byte that is not UTF-8"
  tr_ev 2026-10-03T02:00:00Z tell:nudge yy "could not reach yy: in the window in New York, not in UTC"
  tr_ev yesterday tell:nudge zz "could not reach zz: a time that does not parse"
  tr_ev 2026-10-01T09:14:00Z review-agent zz "could not reach zz: no tell ~~ state=none"
  tr_ev 2026-10-01T09:15:00Z telling zz "could not reach zz: a kind that only starts with tell"
  printf '2026-10-01T09:16:00Z\ttell:nudge\tzz\tcould not reach zz: 4 fields\n' >> "${P}/.swarm/events.tsv"
  printf '2026-10-01T09:17:00Z\ttell:nudge\tzz\t-\tcould not reach zz: 6 fields\textra\n' >> "${P}/.swarm/events.tsv"
  tr_ev 2026-10-03T09:00:00Z tell:nudge zz "could not reach zz: after the window"
}

# flow's tell_refusals over the scene, through flow_report.py's runner on both trees.
fx_flow_tell_refusals() {
  tell_refusals_scene
  FX_ENV=(TZ="${TELL_REFUSALS_TZ}" SWARM_FLOW_SECTIONS=tell_refusals)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${TELL_REFUSALS_SINCE}" --until "${TELL_REFUSALS_UNTIL}")
}

# The section alone over the scene: the Python on a tree with no marker, the Go on one with it.
fx_flow_tell_refusals_body() {
  tell_refusals_scene
  FX_ENV=(TZ="${TELL_REFUSALS_TZ}")
  flow_body tell_refusals "${TELL_REFUSALS_SINCE}" "${TELL_REFUSALS_UNTIL}"
}

# A tell whose local day leaves years 1..9999. A naive time there raises ValueError, which day()
# catches, so that line is no day; an aware one raises OverflowError, which it does not, so the section
# fails with Python's text under its heading and flow exits 1. Through swarm.sh flow alone, since a
# failing section prints differently outside the runner (flow_body's header). stderr is dropped: the
# Python prints its traceback there and the Go prints none, so stdout and the exit code are compared.
fx_flow_tell_refusals_overflow() {
  diff_empty_project
  local P="${ROOT}/proj"
  printf '2026-10-01\treview\tb1\tclaude\topus\thigh\t-\n' > "${P}/.swarm/agents.tsv"
  printf '%s\ttell:nudge\tb1\t-\t%s\n' 9999-12-31T23:30:00 "could not reach b1: a naive time past 9999 in New York" \
    9999-12-31T23:00:00-05:00 "could not reach b1: an aware time past 9999 in UTC" > "${P}/.swarm/events.tsv"
  FX_ENV=(TZ="${TELL_REFUSALS_TZ}" SWARM_FLOW_SECTIONS=tell_refusals)
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  FX_CMD=(bash -c 'exec bash "$1" flow --since "$2" --until "$3" 2>/dev/null' overflow
    "${TREE}/bin/swarm.sh" "${TELL_REFUSALS_SINCE}" "${TELL_REFUSALS_UNTIL}")
}
