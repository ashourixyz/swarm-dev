# shellcheck shell=bash
# diff_fixtures_pane_stop.sh — tests/speed_run.sh's fixtures for the stop a pane's last turn ended on:
# pane_check, stop_kind, pane_stop and stop_id as bin/lib/agents.sh had them, which the binary's _pane-check,
# _stop-kind, _pane-stop and _stop-id entries (cmd/swarm/pane_check.go) answer. Each is a public command,
# the same on both trees: `swarm.sh wait` with goal on, so no stop is resumed and each wait reads the
# stop once, and `swarm.sh next` over a conductor that stopped. They build on diff_fixtures_wait.sh's
# wa_project and wa_wait, which speed_run.sh
# has sourced with every other tests/diff_fixtures_*.sh before any fixture runs.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# ps_project <session> <screen line>... — wa_project's builder s with goal on.
ps_project() { wa_project "$@"; echo "goal = 7" > "${P}/.claude/swarm/config"; FX_CALLS=("herdr agent read" "herdr agent list"); }

# A busy builder whose turn ended on an API error, the input box under it and its prompt above: an
# api-error incident, the stop's id in the pane's record, and stuck: api error, exit 4.
fx_pane_stop() {
  ps_project busy '> build it' '⏺ Running the tests.' '⏺ API Error: 529 Overloaded' '────────' '❯ try again' '────────'
}

# PANE_STOP_LINES: what the body prints: _pane-stop's line (its FX_EXPECT), _stop-id's id, _stop-kind's
# word, _pane-check's line, the record it left and its incident. The numbers are cksum's, over the
# screen's three lines, the stop's line alone and the whole screen.
PANE_STOP_LINE=$'3\tapi-error\t1\tAPI Error: 529 Overloaded'
PANE_STOP_ID="1449776068-64/1854915226-25"
PANE_STOP_LINES="${PANE_STOP_LINE}"$'\n'"${PANE_STOP_ID}"$'\napi-error\napi-error\t1764547200\tAPI Error: 529 Overloaded'
PANE_STOP_LINES+=$'\n139648835 63\t1764547200\t'"${PANE_STOP_ID}"$'\nincident: api-error, slug=s role=code'

# PANE_STOP_BODY: the body's program: $1 the binary, $2 the screen's file. It prints PANE_STOP_LINES'
# lines from the four entries, then removes the record and the log the entries wrote.
# shellcheck disable=SC2016 # the inner bash expands its own names
PANE_STOP_BODY='bin="$1" screen="$2"
line="$("${bin}" _pane-stop < "${screen}")" || exit 1
printf "%s\n" "${line}"
IFS=$'"'\\t'"' read -r n _ prompt text <<< "${line}"
"${bin}" _stop-id "${n}" "${prompt}" "${text}" < "${screen}" || exit 1
"${bin}" _stop-kind s w:7 || exit 1
"${bin}" _pane-check s w:7 || exit 1
printf "%s\n" "$(< .swarm/panes/s)"
log="$(< .swarm/events.tsv)"
[[ "${log}" != *$'"'\\tincident\\ts\\t'"'*"api-error: API Error: 529 Overloaded ~~ slug=s role=code"* ]] || echo "incident: api-error, slug=s role=code"
rm -rf .swarm/panes .swarm/events.tsv'
