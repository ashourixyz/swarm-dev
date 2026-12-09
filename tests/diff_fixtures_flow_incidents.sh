# shellcheck shell=bash
# diff_fixtures_flow_incidents.sh — tests/diff_run.sh's fixtures for flow's incidents section:
# fx_flow_incidents runs it through swarm.sh flow, over flow_rows_scene's rows, and
# fx_flow_incidents_body runs it alone through flow_body, with --epic and rows of its own. Both read
# the events flow_incidents_scene adds. fx_flow_incidents_overflow runs it through swarm.sh flow over a
# time whose local read Python fails on. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_INCIDENTS_TZ: a POSIX rule 9 hours east of UTC, so a line late in a UTC day falls on the next
# local day, and the Go must read the rule as the C library does.
FLOW_INCIDENTS_TZ=JST-9

# flow_incidents_scene — flow_rows_scene's project, with events.tsv lines the incidents section reads
# added after outcomes_scene's: stops by builders, review agents and conductors under their names and
# retire_agent's renames, conduct lines that name an epic and ones that do not, stalled incidents and
# step-ups with their inputs or without, intervene lines with causes, and lines it leaves out.
flow_incidents_scene() {
  local P="${ROOT}/proj" T=$'\t' review
  flow_rows_scene
  review="review-${OUTCOMES_LONG}"
  review="${review:0:32}"
  {
    # Per local day: 15:30Z is the next day at JST, 14:59:59Z still the same one.
    echo "2026-11-03T15:30:00Z${T}incident${T}alpha${T}w:1${T}api-error: API Error: 500"
    echo "2026-11-03T14:59:59Z${T}incident${T}alpha${T}w:1${T}wait-timeout: blocked"
    # Stops: a review agent, a conductor of a rows epic, a cut review name retired to -done, a cut
    # builder name retired to -done3, a -done2 builder of the all epic, and an agent with no epic.
    echo "2026-11-05T10:00:00Z${T}incident${T}review-alpha${T}w:1${T}model-error: overloaded"
    echo "2026-11-05T10:01:00Z${T}incident${T}conduct-e1${T}w:1${T}auto-denied: Error: denied"
    echo "2026-11-05T10:02:00Z${T}incident${T}${review:0:27}-done${T}w:1${T}api-error: API Error: 529"
    echo "2026-11-05T10:03:00Z${T}incident${T}${OUTCOMES_CUT:0:26}-done3${T}w:1${T}auto-denied: Error: x"
    echo "2026-11-05T10:04:00Z${T}incident${T}omega-done2${T}w:1${T}api-error: API Error: 500"
    echo "2026-11-05T10:05:00Z${T}incident${T}lost${T}w:1${T}api-error: API Error: 500"
    # conduct-e3 stops before its conduct line and after it; the backlog's and a failed conduct name none.
    echo "2026-11-06T08:00:00Z${T}incident${T}conduct-e3${T}w:1${T}api-error: API Error: 500"
    echo "2026-11-06T09:00:00Z${T}conduct${T}e3${T}w:1${T}ok"
    echo "2026-11-06T10:00:00Z${T}incident${T}conduct-e3${T}w:1${T}model-error: x ~~ cause=load"
    echo "2026-11-06T10:01:00Z${T}conduct${T}--backlog${T}w:1${T}ok"
    echo "2026-11-06T10:02:00Z${T}incident${T}conduct---backlog${T}w:1${T}api-error: API Error: 500"
    echo "2026-11-06T10:03:00Z${T}conduct${T}e4${T}w:1${T}failed: no stories"
    echo "2026-11-06T10:04:00Z${T}incident${T}conduct-e4${T}w:1${T}api-error: API Error: 500"
    # Stalls: inputs at 1, all 0 with a cause, one measured, none; step-ups with and without inputs.
    echo "2026-11-07T01:00:00Z${T}incident${T}gamma${T}w:1${T}stalled: working 40 min ~~ bg=1 test=0 sign=0"
    echo "2026-11-07T02:00:00Z${T}incident${T}gamma${T}w:1${T}stalled: working 40 min ~~ bg=0 test=0 sign=0 cause=load"
    echo "2026-11-07T03:00:00Z${T}incident${T}delta${T}w:1${T}stalled: working 40 min ~~ test=1"
    echo "2026-11-07T04:00:00Z${T}incident${T}delta${T}w:1${T}stalled: working 40 min"
    echo "2026-11-07T05:00:00Z${T}escalate${T}delta${T}w:1${T}ok (stalled: opus -> fable) ~~ bg=0 test=1 sign=0"
    echo "2026-11-07T06:00:00Z${T}escalate${T}omega${T}w:1${T}ok (stalled: sonnet -> opus) ~~ bg=0 test=0 sign=0"
    # Escalate lines that are no stalled step-up.
    echo "2026-11-07T07:00:00Z${T}escalate${T}omega${T}w:1${T}ok (findings-3: sonnet -> opus)"
    echo "2026-11-07T07:01:00Z${T}escalate${T}omega${T}w:1${T}failed (stalled: sonnet -> opus)"
    echo "2026-11-07T07:02:00Z${T}escalate${T}omega${T}w:1${T}ok (stalled: sonnet -> opus) again"
    echo "2026-11-07T07:03:00Z${T}escalate${T}omega${T}w:1${T}ok (attempt 2) ~~ bg=1"
    # Interventions, two of them false stalls, and a false-stall cause on a kind that is no intervention.
    echo "2026-11-08T09:00:00Z${T}incident${T}-${T}!${T}lead-hand: a builder was stepped up while its tests ran ~~ cause=false-stall"
    echo "2026-11-08T09:01:00Z${T}incident${T}-${T}!${T}user-caught: the user saw it working ~~ cause=false-stall"
    echo "2026-11-08T09:02:00Z${T}incident${T}-${T}!${T}user-caught: a fifth review round ~~ cause=review-rounds"
    echo "2026-11-08T09:03:00Z${T}incident${T}beta${T}w:1${T}wait-timeout: busy ~~ cause=false-stall"
    # Kinds: padded, with no detail, empty, capitalised and not ASCII.
    echo "2026-11-09T09:00:00Z${T}incident${T}beta${T}w:1${T}  login  : Login expired"
    echo "2026-11-09T09:01:00Z${T}incident${T}beta${T}w:1${T}sign-clear"
    echo "2026-11-09T09:02:00Z${T}incident${T}beta${T}w:1${T}: no kind"
    echo "2026-11-09T09:03:00Z${T}incident${T}beta${T}w:1${T}Zeta: x"
    echo "2026-11-09T09:04:00Z${T}incident${T}beta${T}w:1${T}été: x"
    # Times: naive (local), an offset, a date alone, the window's ends, and ones that do not parse.
    echo "2026-11-10T23:30:00${T}incident${T}beta${T}w:1${T}login: naive"
    echo "2026-11-10T23:30:00-05:00${T}incident${T}beta${T}w:1${T}login: offset"
    echo "2026-11-11${T}incident${T}beta${T}w:1${T}login: date alone"
    echo "2026-10-31T15:00:00Z${T}incident${T}beta${T}w:1${T}login: first day"
    echo "2026-10-31T14:59:59Z${T}incident${T}beta${T}w:1${T}login: before the window"
    echo "2026-11-19T14:59:59Z${T}incident${T}beta${T}w:1${T}login: last day"
    echo "2026-11-19T15:00:00Z${T}incident${T}beta${T}w:1${T}login: after the window"
    echo "0001-01-01T00:00:00${T}incident${T}beta${T}w:1${T}login: year 1"
    echo "bad${T}incident${T}beta${T}w:1${T}login: bad time"
    echo "2026-11-12T25:00:00Z${T}incident${T}beta${T}w:1${T}login: hour 25"
    # Lines of the wrong width.
    echo "2026-11-12T09:00:00Z${T}incident${T}beta${T}w:1${T}login: x${T}extra"
    echo "2026-11-12T09:00:00Z${T}incident${T}beta${T}login: four"
    # A byte that is not UTF-8, dropped, and a CRLF ending.
    printf '2026-11-12T09:01:00Z\tincident\tbeta\tw:1\tlo\377gin: dropped byte\n'
    printf '2026-11-12T09:02:00Z\tincident\tbeta\tw:1\tlogin: crlf\r\n'
  } >> "${P}/.swarm/events.tsv"
}

# flow's incidents section through swarm.sh flow, over flow_rows_scene's rows and the scene's events.
fx_flow_incidents() {
  flow_incidents_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=incidents "TZ=${FLOW_INCIDENTS_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The section alone over the same events, with --epic e1 and rows of its own: e1's builder, a row with
# no epic, a slug with capitals and one past the name cut, and a row of the wrong width.
fx_flow_incidents_body() {
  flow_incidents_scene
  FX_CALLS=()   # the section alone calls no gh; outcomes is what calls it in flow
  local t=$'\t'
  FX_ENV=("TZ=${FLOW_INCIDENTS_TZ}" "SWARM_ROWS=date${t}slug${t}epic
2026-11-02${t}alpha${t}e1
2026-11-04${t}beta${t}
2026-11-06${t}Gamma${t}e2
2026-11-11${t}${OUTCOMES_LONG}${t}e2
2026-11-12${t}omega${t}all
2026-11-13${t}psi")
  FX_EXPECT="day${t}kind${t}incidents"   # nopy_test.sh: the section ran to its first table
  flow_body incidents "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}" e1
}

# An incident whose local day leaves years 1..9999. A naive time there raises ValueError, which the
# section skips, so that line is no day; an aware one raises OverflowError, which it does not catch,
# so the section fails with Python's text under its heading and flow exits 1. Through swarm.sh flow
# alone, since a failing section prints differently outside the runner (flow_body's header). stderr is
# dropped: the Python prints its traceback there and the Go prints none, so stdout and the exit code
# are compared.
fx_flow_incidents_overflow() {
  diff_empty_project
  local P="${ROOT}/proj"
  printf '%s\tincident\tb1\tw:1\t%s\n' 9999-12-31T23:30:00 "login: a naive time past 9999 at JST" \
    9999-12-31T23:00:00-05:00 "login: an aware time past 9999 at JST" > "${P}/.swarm/events.tsv"
  FX_ENV=("TZ=${FLOW_INCIDENTS_TZ}" SWARM_FLOW_SECTIONS=incidents)
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  FX_CMD=(bash -c 'exec bash "$1" flow --since "$2" --until "$3" 2>/dev/null' overflow
    "${TREE}/bin/swarm.sh" "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}")
}
