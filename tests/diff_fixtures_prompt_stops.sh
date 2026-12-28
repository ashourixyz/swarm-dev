# shellcheck shell=bash
# diff_fixtures_prompt_stops.sh — tests/diff_run.sh's fixtures for the prompt: stops of prompt_lines
# (bin/lib/lifecycle.sh) that tests/diff_fixtures_prompt_lines.sh does not cover: a sleep stop resumed
# this poll, one already resumed and each other answer lead_sleep_exit gives, an outage stop, a ready story's builder in manual mode marked and then dropped, the
# login exits with Bedrock off and on (a ready story's builder, a builder whose story is not ready, an
# agent that is no builder), a prompt waiting two periods of question_minutes, an agent left unread and
# an upgrade running. Each runs one `swarm.sh wait --lead 0` poll, or two with a change between them,
# through pst_polls_script's polls.sh around poll.sh. So the lines each poll prints, its exit status,
# its stderr, the files it leaves under .swarm/ and the herdr calls it makes are compared between two
# trees, which pins each exit before prompt_lines moves to Go. The project, agent and stub helpers are
# diff_fixtures_prompt_lines.sh's (pl_project) and diff_fixtures_resend.sh's (resend_agent,
# resend_stub), which diff_run.sh sources by the same glob as this file; its header says what a fixture
# sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PST_SLEEP: a turn that ended on Claude Code's "Your computer went to sleep mid-response" error.
PST_SLEEP='⏺ Earlier output.\n❯ Read the brief and follow it.\n⏺ Running the tests.\n⏺ API Error: Your computer went to sleep mid-response. The response above may be incomplete.\n\n────\n❯ Resend your message to try again\n────\n'
# PST_MANUAL: an empty input box over the manual-mode footer, with no prompt.
PST_MANUAL='⏺ Pushed the fix.\n\n────\n❯ \n────\n  ⏸ manual mode on · ? for shortcuts\n'
# PST_UPGRADE_PID: the pid the upgrade fixture's .swarm/upgrade.pid names, which its ps stub reports as
# a running swarm.sh upgrade.
PST_UPGRADE_PID=4242

# pst_project [between] — pl_project's project, with a claude stub on PATH that answers nothing (the
# resume tell asks claude, and the real one writes a new machine id under claude-config on each run) and
# the command polls.sh: one poll, or with [between] (shell text, run in the project between them) two.
pst_project() {
  pl_project
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  pst_polls_script
  FX_CMD=(bash "${ROOT}/polls.sh" "${TREE}/bin/swarm.sh" "${RESEND_BACKLOG}")
  if [[ -n "${1:-}" ]]; then
    printf '%s\n' "$1" > "${ROOT}/between.sh"
    FX_CMD+=("${ROOT}/between.sh")
  fi
}

# pst_polls_script — write ${ROOT}/polls.sh <swarm.sh> <backlog> [between]: one `<swarm.sh> wait --lead 0`
# poll in the cwd, and with [between] that script run, `-- poll 2` printed on stdout and stderr, and a
# second poll, then the first poll's exit printed; it exits as the last poll did. After each poll it
# waits up to 60 s for each resume tell wait --lead started (the pid in .swarm/lead/resume/<agent>.pid)
# to end, so the next poll reads its outcome, but for a record that names its own parent (pst_live). It then prints the poll's stdout and stderr, then
# .swarm/lead/seen under `-- seen` and each manual mark as `-- manual <agent>: <session>`, so a line a
# poll keeps without printing it again (it is already seen) and a mark a later poll drops both show.
# poll.sh's masks come once the last poll and its tells are done, since a tell still writing its .out
# would lose its output to perl -pi's new file, and a masked record would break the next poll: the
# backlog name becomes <backlog> in what the polls printed and wrote; .swarm/lead/events-at goes; each
# ten-digit epoch field of .swarm/lead/stuck becomes <epoch>, each resume tell's pid <pid> and each
# tell's send time in nanoseconds (.swarm/tells/<agent>.<kind>.sent) <ns>, which differ between two
# runs. diff_run.sh masks only a file named pid.
pst_polls_script() {
  cat > "${ROOT}/polls.sh" <<'POLLS'
#!/usr/bin/env bash
mask() { B="$1" perl -pe 's/\Q$ENV{B}\E/<backlog>/g'; }
settle() {
  local f pid i
  for f in .swarm/lead/resume/*.pid; do
    [[ -f "${f}" ]] && read -r pid _ < "${f}" && [[ "${pid}" =~ ^[0-9]+$ && "${pid}" != "${PPID}" ]] || continue
    for ((i = 0; i < 600; i++)); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.1; done
  done
}
# poll <swarm.sh> <backlog> — one poll, its tells waited for, then what it printed and what it left.
poll() {
  local out err rc=0 f
  out="$(mktemp)"; err="$(mktemp)"
  bash "$1" wait --lead 0 > "${out}" 2> "${err}" || rc=$?
  settle
  mask "$2" < "${out}"; mask "$2" < "${err}" >&2
  rm -f "${out}" "${err}"
  echo "-- seen"; mask "$2" < .swarm/lead/seen 2>/dev/null
  for f in .swarm/lead/manual/*; do [[ ! -f "${f}" ]] || echo "-- manual ${f##*/}: $(cat "${f}")"; done
  return "${rc}"
}
rc=0; poll "$1" "$2" || rc=$?
if [[ -n "${3:-}" ]]; then
  bash "$3"
  echo "-- poll 2"; echo "-- poll 2" >&2
  first="${rc}"; rc=0; poll "$1" "$2" || rc=$?
  echo "poll 1 exit ${first}"
fi
rm -f .swarm/lead/events-at
[[ ! -f .swarm/lead/stuck ]] || perl -pi -e 's/\t\d{10}(?=\t|$)/\t<epoch>/g' .swarm/lead/stuck
for f in .swarm/lead/resume/*.pid; do [[ ! -f "${f}" ]] || perl -pi -e 's/^\d+(?= )/<pid>/' "${f}"; done
for f in .swarm/tells/*.sent; do [[ ! -f "${f}" ]] || perl -pi -e 's/^\d{19}$/<ns>/' "${f}"; done
find .swarm -type f -exec env B="$2" perl -pi -e 's/\Q$ENV{B}\E/<backlog>/g' {} +
exit "${rc}"
POLLS
}

# pst_story <slug> <status> — a code story on the board with that status.
pst_story() { printf -- '---\nkind: code\nstatus: %s\ntouches: [a.sh]\n---\n\n# %s\n' "$2" "$1" > "${P}/docs/stories/$1.md"; }

# pst_field <name> <column> <value> — set column <column> of <name>'s agents.tsv line to <value>: 2 is
# its role (resend_agent gives code), 7 its session (resend_agent gives RESEND_SESSION).
pst_field() {
  awk -F'\t' -v OFS='\t' -v n="$1" -v c="$2" -v v="$3" '$3 == n { $c = v } { print }' "${P}/.swarm/agents.tsv" > "${P}/.swarm/agents.tsv.tmp"
  mv "${P}/.swarm/agents.tsv.tmp" "${P}/.swarm/agents.tsv"
}

# pst_stub — resend_stub's herdr stub, which also answers the resume tell: `agent get` reads the agent
# idle, and `agent prompt` takes the prompt, the agent then working.
pst_stub() {
  { printf '#!/bin/sh\nR=%q; LIST=%q\n' "${ROOT}/panes" "{\"result\":{\"agents\":[${RESEND_LIST}]}}"
    cat <<'STUB'
case "$1 $2" in
  "agent list") printf '%s\n' "${LIST}" ;;
  "agent read") cat "${R}/${3#w:}.txt" ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# pst_login <name> <bedrock> — an idle agent <name> in pane w:p1 whose turn ended on the login stop, the
# poll run with CLAUDE_CODE_USE_BEDROCK=<bedrock>.
pst_login() {
  pst_project
  resend_agent "$1" w:p1 idle "${PL_LOGIN}"
  FX_ENV+=("CLAUDE_CODE_USE_BEDROCK=$2")
}

# --- sleep: a turn the machine's sleep cut off, which wait --lead resumes itself.

# A new sleep stop: the poll starts one `swarm.sh tell <agent> resume` (its herdr calls answered by the
# stub) and its line says it resumed it. .swarm/lead/resume/ keeps the tell's text, output and pid.
fx_prompt_stops_sleep_resume() {
  pst_project
  resend_agent pss w:p1 idle "${PST_SLEEP}"
  pst_field pss 7 ""
  pst_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# The same stop on a second poll, once that tell has sent: its resume is on record for this stop (the same
# own-work time and pane read), so the line still says it resumed it and no second tell starts.
fx_prompt_stops_sleep_resumed() {
  pst_project :
  resend_agent pss w:p1 idle "${PST_SLEEP}"
  pst_field pss 7 ""
  pst_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# pst_sleep [between] — pst_project's project with idle agent pss in pane w:p1 on the sleep stop, no session on
# record (so its newest own work is -), and the stub that answers the resume's tell. The tell's calls go in one
# step (FX_STEPS=one), as a label read while it execs has no argv; fx_prompt_stops_sleep_resume compares that.
pst_sleep() {
  pst_project "$@"
  FX_STEPS=one
  resend_agent pss w:p1 idle "${PST_SLEEP}"
  pst_field pss 7 ""
  pst_stub
  FX_CALLS+=("herdr agent read w:p1")
  mkdir -p "${P}/.swarm/lead"
}

# pst_live <stop> — polls.sh run by a bash that first records itself as the resume tell of pss for <stop>: a
# tell still running, which outlives every poll.
pst_live() {
  # shellcheck disable=SC2016 # the inner bash expands its own names
  FX_CMD=(bash -c 'mkdir -p .swarm/lead/resume; echo "$$ $1" > .swarm/lead/resume/pss.pid; bash "${@:2}"; exit $?' _ "$1" "${FX_CMD[@]:1}")
}

# pst_no_stderr — the polls' stderr dropped: where a file cannot be written, bash printed the redirect's own
# error, with its script's line number, which no Go line can match.
pst_no_stderr() {
  # shellcheck disable=SC2016 # the inner bash expands $@
  FX_CMD=(bash -c 'exec bash "$@" 2>/dev/null' _ "${FX_CMD[@]:1}")
}

# A resume whose tell ended without sending it: the second poll's line names the tell to run.
fx_prompt_stops_sleep_failed() {
  pst_sleep 'echo "tell: pss was not told: herdr could not list its agents" > .swarm/lead/resume/pss.out'
}

# A resume that failed after herdr may have sent it: the second poll's line has the lead read the pane first.
fx_prompt_stops_sleep_unsure() {
  pst_sleep 'echo "pss: it may or may not have the brief" > .swarm/lead/resume/pss.out'
}

# The resumed turn hit the sleep error again before any work of its own: the same own-work time, another
# stop, so the second poll resumes it again and its line wakes the lead again.
fx_prompt_stops_sleep_again() {
  pst_sleep "$(printf 'cp %q %q' "${ROOT}/panes/p2.txt" "${ROOT}/panes/p1.txt")"
  # shellcheck disable=SC2059 # the screen is printf text
  printf "${PST_SLEEP/Read the brief and follow it./wait --lead: carry on (2026-12-01T00:00:00Z)}" > "${ROOT}/panes/p2.txt"
}

# A poll that overlapped the one that resumed the stop: the lead's record of it is gone, so it reads as
# new, and the resume on record for the same stop starts no second tell.
fx_prompt_stops_sleep_overlap() { pst_sleep 'rm -f .swarm/lead/stuck'; }

# A tell still running for the same stop counts as its resume; one for an earlier stop holds this one back.
fx_prompt_stops_sleep_live() { pst_sleep; pst_live -; }
fx_prompt_stops_sleep_live_earlier() { pst_sleep; pst_live 1999; }

# No resume starts while another poll holds the agent's lock, which is left as it is, nor when the resume
# folder cannot be made or the text cannot be written: the line names the tell to run.
fx_prompt_stops_sleep_locked() { pst_sleep; mkdir -p "${P}/.swarm/lead/resume/pss.lock"; }
fx_prompt_stops_sleep_no_folder() { pst_sleep; : > "${P}/.swarm/lead/resume"; }
fx_prompt_stops_sleep_no_text() { pst_sleep; mkdir -p "${P}/.swarm/lead/resume/pss.md"; pst_no_stderr; }

# A tell whose output file cannot be opened never runs: the first poll's line says resumed, as its record is
# written, and the second finds that it did not go.
fx_prompt_stops_sleep_no_output() { pst_sleep :; mkdir -p "${P}/.swarm/lead/resume/pss.out"; pst_no_stderr; }

# --- outage: a turn that ended on a network error, once the network answers.

# PST_LISTEN: a program that listens on a port of 127.0.0.1 it names in ANTHROPIC_BASE_URL, so the network
# answers, while it runs its arguments, and exits as they did.
PST_LISTEN='import os, socket, subprocess, sys
s = socket.socket(); s.bind(("127.0.0.1", 0)); s.listen(16)
os.environ["ANTHROPIC_BASE_URL"] = "http://127.0.0.1:%d" % s.getsockname()[1]
sys.exit(subprocess.call(sys.argv[1:]))'

# A new outage stop: the poll resumes it as it does a sleep stop, with the network error's text.
fx_prompt_stops_outage() {
  pst_sleep
  # shellcheck disable=SC2059 # the screen is printf text
  printf "⏺ Running the tests.\n⏺ API Error: Can't reach the API server (ENOTFOUND)\n\n────\n❯ \n────\n" > "${ROOT}/panes/p1.txt"
  FX_CMD=(python3 -I -c "${PST_LISTEN}" "${FX_CMD[@]}")
}

# --- manual: a ready story's builder in manual mode.

# The first poll finds it in manual mode: its line closes its pane then names no_agent_exit's route, and
# .swarm/lead/manual/psm marks it in its session. The second poll reads its pane clear and drops the mark.
fx_prompt_stops_manual_ready() {
  pst_project "$(printf 'cp %q %q' "${ROOT}/panes/p2.txt" "${ROOT}/panes/p1.txt")"
  pst_story psm ready
  resend_agent psm w:p1 idle "${PST_MANUAL}"
  # shellcheck disable=SC2059 # the screen is printf text
  printf "${PL_CLEAR}" > "${ROOT}/panes/p2.txt"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# --- login: the exits with Bedrock off and on.

# Bedrock off (CLAUDE_CODE_USE_BEDROCK=0, neither 1 nor true) for a ready story's builder: the user runs
# /login, then the resume tell.
fx_prompt_stops_login_no_bedrock() {
  pst_login psl 0
  pst_story psl ready
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# Bedrock on (1) for a ready story's builder: its pane is closed, then no_agent_exit's route for the story.
fx_prompt_stops_bedrock_ready() {
  pst_login psb 1
  pst_story psb ready
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# Bedrock on (true) for a builder whose story is in review, which restart refuses: it goes to the user.
fx_prompt_stops_bedrock_not_ready() {
  pst_login psn true
  pst_story psn review
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# Bedrock on (1) for an agent whose role (review) is no builder's: the lead's restart rule starts it again.
fx_prompt_stops_bedrock_no_builder() {
  pst_login psv 1
  pst_field psv 2 review
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# --- prompt: one that has waited.

# A prompt first found 2 h and 100 s ago, read again with no turn since: its line says it has waited two
# whole periods of question_minutes (60), 120 min, and its record keeps when it was first found.
fx_prompt_stops_question_wait() {
  pst_project
  resend_agent psq w:p1 idle "${PL_PROMPT}"
  pl_seen "prompt: psq (prompt), exit: the user answers it in pane w:p1"
  printf 'psq\tw:p1\tidle:-\tprompt\t%s\t%s\n' "$(( $(date +%s) - 60 ))" "$(( $(date +%s) - 7300 ))" > "${P}/.swarm/lead/stuck"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# --- unread and upgrade: no read, the lines in seen kept.

# An agent on a prompt while a swarm.sh tell to it runs (resend_busy, in the ps stub's list): its pane is
# not read, its prompt: line from seen is printed again, and its record kept as it was.
fx_prompt_stops_unread() {
  PL_PS="bash /x/bin/swarm.sh tell psu resume /x/r.md"
  pst_project
  resend_agent psu w:p1 blocked "${PL_PROMPT}"
  pl_seen "prompt: psu (prompt), exit: the user answers it in pane w:p1"
  printf 'psu\tw:p1\tblocked:-\tprompt\t%s\t%s\n' "$(( $(date +%s) - 60 ))" "$(( $(date +%s) - 120 ))" > "${P}/.swarm/lead/stuck"
  resend_stub
}

# An upgrade running in the project (.swarm/upgrade.pid names a pid the ps stub shows as swarm.sh
# upgrade, to bash's `ps -p` holder read and to the binary's process list): the poll reads no pane, and
# prints the prompt: line seen keeps.
fx_prompt_stops_upgrade() {
  pst_project
  resend_agent psg w:p1 blocked "${PL_PROMPT}"
  pl_seen "prompt: psg (prompt), exit: the user answers it in pane w:p1"
  printf '%s - %s\n' "${PST_UPGRADE_PID}" "${ROOT}/upgrade.log" > "${P}/.swarm/upgrade.pid"
  { printf '#!/usr/bin/env bash\nPS=%q; PID=%q\n' "$(command -v ps)" "${PST_UPGRADE_PID}"
    # shellcheck disable=SC2016 # the stub expands its own variables
    printf '%s\n' '[ "$*" != "-p ${PID} -o command=" ] || { echo "bash /x/bin/swarm.sh upgrade"; exit 0; }' \
      '[ "$*" != "-A -ww -o pid=,command=" ] || { echo "${PID} bash /x/bin/swarm.sh upgrade"; exit 0; }' \
      '[ "$*" = "-A -ww -o command=" ] || exec "${PS}" "$@"'
  } > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
  resend_stub
}
