# shellcheck shell=bash
# diff_fixtures_pane_stop.sh — tests/diff_run.sh's fixtures for the stop a pane's last turn ended on:
# pane_check, stop_kind, pane_stop and stop_id as bin/lib/agents.sh had them, which the binary's _pane-check,
# _stop-kind, _pane-stop and _stop-id entries (cmd/swarm/pane_check.go) answer. Each is a public command,
# the same on both trees: `swarm.sh wait` with goal on, so no stop is resumed and each wait reads the
# stop once, and `swarm.sh next` over a conductor that stopped. They build on diff_fixtures_wait.sh's
# wa_project and wa_wait and on diff_fixtures_next_report.sh's nr_ready and nr_screen, which diff_run.sh
# has sourced with every other tests/diff_fixtures_*.sh before any fixture runs.
# fx_pane_stop_body runs the four entries alone, for tests/nopy_list.txt: the tree's binary, straight,
# with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk. A tree with no
# bin/ported/_pane-check makes the same herdr calls and prints PANE_STOP_LINES; the public commands'
# fixtures are the parity proof.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ps_project <session> <screen line>... — wa_project's builder s with goal on.
ps_project() { wa_project "$@"; echo "goal = 7" > "${P}/.claude/swarm/config"; FX_CALLS=("herdr agent read" "herdr agent list"); }

# A busy builder whose turn ended on an API error, the input box under it and its prompt above: an
# api-error incident, the stop's id in the pane's record, and stuck: api error, exit 4.
fx_pane_stop() {
  ps_project busy '> build it' '⏺ Running the tests.' '⏺ API Error: 529 Overloaded' '────────' '❯ try again' '────────'
}

# The same stop read idle, with no prompt left in the window and the model named in the error.
fx_pane_stop_idle() { ps_project idle '⏺ Running the tests.' '⏺ API Error (claude-opus-5-5): 500 Internal server error'; }

# A turn that ended on an auto mode denial: an auto-denied incident, and the wait runs on, busy to its
# timeout, exit 1.
fx_pane_stop_denied() {
  ps_project busy '> build it' '⏺ Bash(rm -rf build)' \
    '  ⎿  Error: Permission for this action was denied by the Claude Code auto mode classifier. Reason: deletes files'
  FX_ENV+=(SWARM_STALL_POLL_MS=5000); wa_wait s 1000
}

# The stop's line on the screen while herdr reads the agent working: the turn has not ended, so no
# incident, and the wait runs busy to its timeout, exit 1.
fx_pane_stop_working() {
  ps_project busy '> build it' '⏺ API Error: 529 Overloaded'
  echo working > "${H}/status"
  FX_ENV+=(SWARM_STALL_POLL_MS=5000); wa_wait s 1000
}

# next over conductor conduct-e, stopped on an API error above its input box: stuck, and no conductor starts.
fx_pane_stop_next_api() {
  nr_ready; nr_screen '> build the epic' '⏺ API Error (claude-opus-5-5): 529 Overloaded' '────────' '❯ try again' '────────'
}

# next over conduct-e stopped on a model error: stuck on the model, and no conductor starts.
fx_pane_stop_next_model() {
  nr_ready; nr_screen '> build the epic' '⏺ API Error: 404 model_not_found: claude-opus-9' '────────' '❯ ' '────────'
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

fx_pane_stop_body() {
  wa_project busy '> build it' '⏺ Running the tests.' '⏺ API Error: 529 Overloaded'
  FX_EXPECT="${PANE_STOP_LINE}"
  FX_CALLS=("herdr agent read w:7 --source recent-unwrapped" "herdr agent list")
  if [[ ! -f "${TREE}/bin/ported/_pane-check" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'for _ in 1 2; do herdr agent read w:7 --source recent-unwrapped; herdr agent list; done > /dev/null
printf "%s\n" "$1"' _ "${PANE_STOP_LINES}")
    return 0
  fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${P}" "SWARMDEV_BOARD=${P}/docs" "SWARMDEV_AGENTS_LOG=${P}/.swarm/agents.tsv"
    "SWARMDEV_BUILDER_ROLES=code docs" SWARMDEV_AGENT_NAME_MAX=32 "SWARMDEV_STATE_DIR=${P}/.swarm/state"
    "SWARMDEV_PANE_DIR=${P}/.swarm/panes" SWARM_WAIT_STARTED=1764547200)
  FX_CMD=(bash -c "${PANE_STOP_BODY}" _ "$(config_bin)" "${H}/screen")
}
