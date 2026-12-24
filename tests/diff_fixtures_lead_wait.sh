# shellcheck shell=bash
# diff_fixtures_lead_wait.sh — tests/diff_run.sh's fixtures for wait --lead's own loop (bin/lib/lifecycle.sh's
# wait_lead, lead_poll and lead_wake): its exits (the silent single read, the timeout: line, each wait-failed:
# line its argument and setting checks give), a run's first read with no seen file, the lines it drops (a merged
# story's, and a no-agent: line a second herdr list answers, line_holds) and what it starts (a red base head's
# fix-main run, an overdue run's stop, a review agent's restart). Each builds on tests/diff_fixtures_lead_prs.sh's
# project (lp_project: origin o/r, the gh, herdr and ps stubs, poll.sh) and runs through poll-lw.sh around
# poll.sh, which waits for what the runs started and masks its pids (lw_poll_script). So the lines each run
# prints, its exit, its stderr, the seen file it leaves and the files it writes under .swarm/ are compared
# between two trees. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets. diff_run.sh sets SWARM_LEAD_DRIVE=off before FX_ENV, so no fixture here runs
# a tick of the drive (tests/wait_lead_drive_test.sh has its rules).
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LW_OVERDUE: how long ago the overdue fixture's run started, past LEAD_FIX_SECONDS (600).
LW_OVERDUE=700

# lw_project [config line]... — lp_project's project, with the command: one wait --lead 0 run through
# poll-lw.sh (lw_runs sets others).
lw_project() {
  lp_project "$@"
  lw_poll_script
  lw_runs 0
}

# lw_runs <ms>... — as lp_runs, through poll-lw.sh.
lw_runs() { FX_CMD=(bash "${ROOT}/poll-lw.sh" "${TREE}/bin/swarm.sh" "$@"); }

# lw_poll_script — write ${ROOT}/poll-lw.sh <swarm.sh> <ms>...: lp_poll_script's poll.sh with the same
# arguments, and around it:
#   before, with ${ROOT}/standin.sh there (lw_standin), start it as `bash standin.sh swarm.sh _fix-main . main
#   <sha>` (the sha in ${ROOT}/standin.sha) in a session of its own, so its pid leads its group, and wait for
#   ps to show it as bash, past perl's exec, whose own command line names _fix-main too; then write
#   .swarm/lead/fixes from ${ROOT}/fixes.in, PID its pid and STARTED LW_OVERDUE seconds ago, and add its line,
#   as the real ps prints it, to the ps stub's answer (${FXD}/ps).
#   after, open lw_gate's gate (${ROOT}/gate); wait (up to 10 s) for the stand-in's log to hold two lines, stop
#   it with a KILL to its group and mask its pid in the ps stub's answer as <pid>; wait (up to 30 s each) for
#   each pid in the fixes file's sixth column and in each .restart.pid file to end, then mask those pids as
#   <pid> and each epoch second in the fixes file's seventh column as <epoch>. Then print the stand-in's log
#   after `stand-in:`, the fixes file after `fixes:`, each fix-main log after its name, and the events.tsv
#   lines of review-agent:restart after `restarts:`, each only when there is one.
# It exits as poll.sh did.
lw_poll_script() {
  printf '#!/usr/bin/env bash\nFXD=%s; OVERDUE=%s\n' "${FXD}" "${LW_OVERDUE}" > "${ROOT}/poll-lw.sh"
  cat >> "${ROOT}/poll-lw.sh" <<'POLL'
here="$(cd "$(dirname "$0")" && pwd)"; L=.swarm/lead; rc=0; sp=""
# gone <pid> — wait up to 30 s for <pid> to end; true once it has.
gone() { local i; for ((i = 0; i < 300; i++)); do kill -0 "$1" 2>/dev/null || return 0; sleep 0.1; done; ! kill -0 "$1" 2>/dev/null; }
if [[ -f "${here}/standin.sh" ]]; then
  perl -e 'use POSIX (); POSIX::setsid() or die "setsid: $!"; exec @ARGV' \
    bash "${here}/standin.sh" swarm.sh _fix-main . main "$(cat "${here}/standin.sha")" </dev/null >/dev/null 2>&1 & sp=$!
  for ((i = 0; i < 100; i++)); do [[ "$(ps -o command= -p "${sp}" 2>/dev/null)" != "bash "*"_fix-main "* ]] || break; sleep 0.1; done
  sed -e "s/PID/${sp}/" -e "s/STARTED/$(( $(date +%s) - OVERDUE ))/" "${here}/fixes.in" > "${L}/fixes"
  ps -o pid=,command= -p "${sp}" >> "${FXD}/ps"
fi
bash "${here}/poll.sh" "$@" || rc=$?
touch "${here}/gate"
if [[ -n "${sp}" ]]; then
  for ((i = 0; i < 100; i++)); do [[ "$(wc -l < "${here}/standin.log" 2>/dev/null || echo 0)" -lt 2 ]] || break; sleep 0.1; done
  kill -KILL -- "-${sp}" 2>/dev/null || true; wait "${sp}" 2>/dev/null || true
  perl -pi -e 's/^\s*\d+ /<pid> /' "${FXD}/ps"
fi
if [[ -f "${L}/fixes" ]]; then
  while read -r _ _ _ _ _ pid _; do [[ ! "${pid}" =~ ^[0-9]+$ ]] || gone "${pid}" || true; done < "${L}/fixes"
  perl -i -lane '$F[5] = "<pid>" if defined $F[5] && $F[5] =~ /^\d+$/; $F[6] = "<epoch>" if defined $F[6] && $F[6] =~ /^\d{10}$/; print "@F"' "${L}/fixes"
fi
for f in "${L}"/*.restart.pid; do
  [[ -f "${f}" ]] || continue
  gone "$(cat "${f}")" || true; perl -pi -e 's/^\d+$/<pid>/' "${f}"
done
[[ ! -f "${here}/standin.log" ]] || { echo "stand-in:"; cat "${here}/standin.log"; }
[[ ! -f "${L}/fixes" ]] || { echo "fixes:"; cat "${L}/fixes"; }
for f in "${L}"/fix-main-*.log; do [[ ! -f "${f}" ]] || { echo "${f##*/}:"; cat "${f}"; }; done
grep -q 'review-agent:restart' .swarm/events.tsv 2>/dev/null && { echo "restarts:"; grep 'review-agent:restart' .swarm/events.tsv; }
exit "${rc}"
POLL
}

# lw_standin <sha> — the overdue run's stand-in: ${ROOT}/standin.sh, which logs `TERM` to ${ROOT}/standin.log for
# each TERM it gets and runs until it is killed, with the sha poll-lw.sh starts it with.
lw_standin() {
  echo "$1" > "${ROOT}/standin.sha"
  cat > "${ROOT}/standin.sh" <<'STANDIN'
log="$(dirname "$0")/standin.log"
trap 'echo TERM >> "${log}"' TERM
while :; do sleep 0.2; done
STANDIN
}

# lw_gate — python3 on PATH holds a start whose argv holds ` _fix-main ` (main_red_fix's detached run) until
# poll-lw.sh opens the gate, ${ROOT}/gate, once every run has ended (up to 60 s), then execs the real python3;
# any other call execs it at once. So the run makes its first gh call after wait --lead has exited, and
# diff_run.sh places every call it makes in its own step, never on the foreground path by when the run's
# parent was last seen waiting.
lw_gate() {
  printf '#!/bin/sh\nPY=%s; GATE=%s\n' "$(command -v python3)" "${ROOT}/gate" > "${ROOT}/bin/python3"
  cat >> "${ROOT}/bin/python3" <<'STUB'
case " $* " in
  *" _fix-main "*) i=0; while [ ! -e "${GATE}" ] && [ "${i}" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done ;;
esac
exec "${PY}" "$@"
STUB
  chmod +x "${ROOT}/bin/python3"
}

# lw_herdr_later — the herdr stub over lp_herdr_stub's: `agent list` prints ${FXD}/agents (conduct-e working in w:c
# when it is missing) on its first call, and ${FXD}/agents.later on every later one when there is one.
lw_herdr_later() {
  printf '#!/bin/sh\nFX=%s\n' "${FXD}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") n=$(( $(cat "${FX}/herdr.n" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${FX}/herdr.n"
                if [ "${n}" -ge 2 ] && [ -f "${FX}/agents.later" ]; then cat "${FX}/agents.later"; exit 0; fi
                cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# lw_bad <name>=<value>... — a run whose setting check dies: those settings in FX_ENV, and no call made.
lw_bad() { lw_project; FX_ENV+=("$@"); FX_CALLS=(); }

# --- the exits.

# A single read with nothing new: no line, exit 1.
fx_lead_wait_zero() { lw_project; }
# A poll a second until a 1.1 s timeout: the timeout: line, exit 1. Outside herdr (HERDR_ENV=0), so a poll
# makes no herdr call, and the count of polls, which the timeout's rounding to whole seconds leaves at two or
# three, changes no stream.
fx_lead_wait_timeout() {
  lw_project
  lw_runs 1100
  FX_ENV+=(SWARM_LEAD_POLL=1 HERDR_ENV=0)
  FX_CALLS=("gh repo view")
}
# A timeout with a leading zero (0900, which bash would read as bad octal): 900 ms, the timeout: line, exit 1.
fx_lead_wait_timeout_zero() {
  lw_project
  lw_runs 0900
  FX_ENV+=(SWARM_LEAD_POLL=1 HERDR_ENV=0)
  FX_CALLS=("gh repo view")
}
# A timeout that is no number: its die on stderr and one wait-failed: exit 1 line.
fx_lead_wait_bad_timeout() { lw_project; lw_runs 1.5s; FX_CALLS=(); }
# A SWARM_LEAD_POLL under a second: its die and one wait-failed: exit 1 line.
fx_lead_wait_bad_poll() { lw_bad SWARM_LEAD_POLL=0; }
# A SWARM_LEAD_HEADS_EVERY that is no number: its die and one wait-failed: exit 1 line.
fx_lead_wait_bad_heads() { lw_bad SWARM_LEAD_HEADS_EVERY=often; }
# A SWARM_USAGE_EVERY that is no number: its die and one wait-failed: exit 1 line.
fx_lead_wait_bad_usage() { lw_bad SWARM_USAGE_EVERY=-1; }
# A SWARM_LEAD_DRIVE neither on nor off: its die and one wait-failed: exit 1 line.
fx_lead_wait_bad_drive() { lw_bad SWARM_LEAD_DRIVE=yes; }
# --past with --lead: the --lead form's refusal and one wait-failed: exit 1 line.
fx_lead_wait_past() { lw_project; lw_runs --past; FX_CALLS=(); }

# --- the first read, and the lines a read drops.

# No .swarm/lead/seen: the first read saves the held: and idle: lines unprinted, and prints the no-agent: line,
# an alert.
fx_lead_wait_first_read() {
  lw_project
  rm -f "${P}/.swarm/lead/seen"
  lq_held lw-h "a call the user must make"
  lp_epic e active
  na_closed lw-n
}
# Two held stories, one with a merge line in events.tsv: its held: line is dropped (lead_merged), and the
# other's printed.
fx_lead_wait_merged() {
  lw_project
  lq_held lw-md "a call the user must make"; lq_held lw-mk "a call the user must make"
  na_ev merge lw-md ok
}
# A ready story whose builder closed, with no agent in herdr's first list and its builder in a pane this project
# opened in the second (line_holds): the no-agent: line is dropped, and left out of seen.
fx_lead_wait_recheck_drops() {
  lw_project
  lw_herdr_later
  na_closed lw-rd
  na_pane lw-rd w:b1
  printf '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"lw-rd","agent_status":"working","pane_id":"w:b1"}]}}\n' \
    > "${FXD}/agents.later"
}
# The same story, its builder in neither list: the second read keeps the no-agent: line.
fx_lead_wait_recheck_keeps() {
  lw_project
  lw_herdr_later
  na_closed lw-rk
}

# --- what a read starts.

# A red base head (main's one check failed) that no main-red covers: the poll starts its fix-main run, and
# poll-lw.sh waits for it to end before it prints the fixes row and the run's log, whose first line is the run.
# The run starts once wait --lead has exited (lw_gate).
fx_lead_wait_fix_main() {
  lw_project
  lw_gate
  lp_checks failure
  FX_CALLS+=("gh api --jq .sha repos/o/r/commits/main")
}
# A run of that head started LW_OVERDUE seconds ago and still alive (lw_standin's stand-in, which ps shows with
# `swarm.sh _fix-main` and the sha), over two polls (two wait --lead 0 runs, so the count is fixed): each poll
# sends its group a TERM (two in the stand-in's log), and the fix-main log gets one stop line, as the second
# poll finds the log already ends with it.
fx_lead_wait_overdue() {
  lw_project
  lp_checks failure
  printf 'o/r main %s red %s test\n' "${LP_MAIN}" "${LP_EPOCH}" > "${P}/.swarm/lead/bases"
  printf 'o/r main %s %s 1 PID STARTED run\n' "${LP_MAIN}" "${LP_EPOCH}" > "${ROOT}/fixes.in"
  lw_standin "${LP_MAIN}"
  lw_runs 0 0
  FX_ENV+=(SWARM_LEAD_POLL=1)
}
# A review agent's start cut short with tries left: the poll starts try 2 (na_review_stub's python3 answers it)
# and logs review-agent:restart; poll-lw.sh waits for the start's pid in .restart.pid to end.
fx_lead_wait_review_restart() {
  lw_project "merge = agent"
  na_review_stub
  lp_review lw-rr "${LP_URL}"
  na_builder lw-rr; na_ev story lw-rr ok
  na_brief lw-rr "${LP_URL}"
  na_ev review-agent:try lw-rr "(try 1 of 3) started"
  na_ev review-agent lw-rr "review-agent: review-lw-rr did not start (try 1 of 3)"
  na_live lw-rr w:b1
}

# The speed case: one poll prints a held: line and a no-agent: line.
fx_lead_wait_poll() {
  lw_project
  lq_held lw-ph "a call the user must make"
  na_closed lw-pn
}
