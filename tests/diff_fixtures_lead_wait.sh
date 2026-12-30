# shellcheck shell=bash
# diff_fixtures_lead_wait.sh — tests/speed_run.sh's fixtures for wait --lead's own loop (bin/lib/lifecycle.sh's
# wait_lead, lead_poll and lead_wake): its exits (the silent single read, the timeout: line, each wait-failed:
# line its argument and setting checks give), a run's first read with no seen file, the lines it drops (a merged
# story's, and a no-agent: line a second herdr list answers, line_holds) and what it starts (a red base head's
# fix-main run, an overdue run's stop, a review agent's restart). Each builds on tests/diff_fixtures_lead_prs.sh's
# project (lp_project: origin o/r, the gh, herdr and ps stubs, poll.sh) and runs through poll-lw.sh around
# poll.sh, which waits for what the runs started and masks its pids (lw_poll_script). So the lines each run
# prints, its exit, its stderr, the seen file it leaves and the files it writes under .swarm/ are compared
# between two trees. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets. speed_run.sh sets SWARM_LEAD_DRIVE=off before FX_ENV, so no fixture here runs
# a tick of the drive (tests/wait_lead_drive_test.sh has its rules).
# shellcheck disable=SC2119,SC2120 # a helper's optional argument that no fixture passes now
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LW_OVERDUE: how long ago the overdue fixture's run started, past LEAD_FIX_SECONDS (600).
LW_OVERDUE=700

# lw_project [config line]... — lp_project's project, with the command: one wait --lead 0 run through
# poll-lw.sh (lw_runs sets others).
lw_project() {
  lp_project "$@"
  lw_poll_script
  lw_runs 0
}

# lw_runs <ms>... — as the lead_prs run, through poll-lw.sh.
lw_runs() { FX_CMD=(bash "${ROOT}/poll-lw.sh" "${TREE}/bin/swarm.sh" "$@"); }

# lw_poll_script — write ${ROOT}/poll-lw.sh <swarm.sh> <ms>...: lp_poll_script's poll.sh with the same
# arguments, and around it:
#   before, with ${ROOT}/standin.sh there, start it as `bash standin.sh swarm.sh _fix-main . main
#   <sha>` (the sha in ${ROOT}/standin.sha) in a session of its own, so its pid leads its group, and wait for
#   ps to show it as bash, past perl's exec, whose own command line names _fix-main too; then write
#   .swarm/lead/fixes from ${ROOT}/fixes.in, PID its pid and STARTED LW_OVERDUE seconds ago, and add its line,
#   as the real ps prints it, to the ps stub's answer (${FXD}/ps).
#   after, open the gate (${ROOT}/gate); wait (up to 10 s) for the stand-in's log to hold two lines, stop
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



# --- what a read starts.

# The speed case: one poll prints a held: line and a no-agent: line.
fx_lead_wait_poll() {
  lw_project
  lq_held lw-ph "a call the user must make"
  na_closed lw-pn
}
