# shellcheck shell=bash
# diff_fixtures_close_idle_start.sh — tests/diff_run.sh's fixtures for the start of the close waiter
# (idleclose.Start, once bash's close_when_idle): a command that ends the agent in its own pane, or a
# Finish PR's conductor, starts `swarm.sh _close-when-idle` detached, which looks at the agent once the
# command has exited. One fixture for each of its three callers, and one for each way the start fails:
# .swarm/closing cannot be made (a review agent, and a conductor), and the waiter's log or pid file cannot
# be opened. tests/diff_fixtures_close_idle.sh's fixtures run the waiter alone, and close panes.
# Here the agent's Claude session is busy, so the waiter leaves the pane open at its one read, says so in
# its log and events.tsv, both in the files stream, and calls no herdr: diff_run.sh cannot place a call
# of a Go process whose parent has exited, as Go starts herdr with SIGQUIT at its default. rcn_* are
# diff_fixtures_reconcile.sh's, diff_merge* diff_fixtures_merge.sh's, CI_* and close_idle_*
# diff_fixtures_close_idle.sh's, start_bin diff_fixtures_start.sh's and diff_empty_project
# diff_fixtures_cmds.sh's. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX and URL

# close_start_agent <proj> <role> <name> <pane> <tab> — herdr lists <name> in <pane>, which <proj>'s record
# of <tab> and its agents.tsv name too, and Claude Code lists its session as busy. The command runs in
# that pane, and its waiter reads the agent once.
close_start_agent() {
  local h="${ROOT}/h"
  mkdir -p "${h}" "$1/.swarm/state" "${ROOT}/bin"
  echo "$4 $3" > "$1/.swarm/state/$5"
  printf '2026-12-01\t%s\t%s\tclaude\topus\thigh\t%s\n' "$2" "$3" "${CI_SID}" > "$1/.swarm/agents.tsv"
  echo "$3 $4 idle" > "${h}/agents"; echo "$4 $1 w" > "${h}/panes"
  close_idle_herdr "${ROOT}/herdr-stub" "${h}"
  cp "${CI_CLAUDE}" "${ROOT}/bin/claude"
  close_idle_sessions busy
  start_bin
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV+=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_STUB_AGENTS=${ROOT}/sessions.json" HERDR_ENV=1 HERDR_WORKSPACE_ID=w
    "HERDR_PANE_ID=$4" SWARM_CLOSE_IDLE_SECONDS=0 SWARM_CLOSE_IDLE_POLL=1)
}

# CLOSE_START_TAIL: the end of the line that says what the waiter will do.
CLOSE_START_TAIL="; if that has not happened 0s after this command exits, it is left open, with a close-when-idle line in .swarm/events.tsv"

# reconcile from review-s's own pane, story s's PR merged: review-s is retired, and a
# waiter starts for its pane.
fx_close_start_reconcile() {
  rcn_project s
  rcn_review stories s "${RCN_URL}/1"
  rcn_answer view.o.r.pull.1 '{"state":"MERGED"}'
  close_start_agent "${ROOT}/proj" review review-s w:r s
  FX_EXPECT="review-s closes once this command has exited and its turn has ended${CLOSE_START_TAIL}"
  FX_CALLS=("herdr agent list" "herdr agent rename w:r review-s-done")
}

# review under merge = human from review-s's own pane, which hands the PR to the user: the same.
fx_close_start_review() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/docs/stories"
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# s\n' > "${ROOT}/proj/docs/stories/s.md"
  close_start_agent "${ROOT}/proj" review review-s w:r s
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review s https://github.com/o/r/pull/7)
  FX_EXPECT="review-s closes once this command has exited and its turn has ended${CLOSE_START_TAIL}"
  FX_CALLS=("herdr agent list" "herdr agent rename w:r review-s-done")
}

# merge --board of epic e's Finish PR from conduct-e's own pane. The pane's record names another agent, so
# the waiter closes nothing and says so in its log: one that read a busy conductor would call herdr.
fx_close_start_merge() {
  diff_merge_project; rm "${S}"
  echo board/finish-e > "${FX}/headref"
  diff_merge --board "${URL}"
  close_start_agent "${P}" conduct conduct-e w:c e
  echo "w:c conduct-f" > "${P}/.swarm/state/e"
  FX_EXPECT="conduct-e closes once this command has exited, its turn has ended and the lead has collected it (collect's swarm.sh close conduct-e, refused or not)${CLOSE_START_TAIL}"
  FX_CALLS=("herdr agent list")
}

# .swarm/closing is a file: nothing waits, and the line says how to close the pane by hand.
fx_close_start_no_dir() { fx_close_start_reconcile; : > "${ROOT}/proj/.swarm/closing"; close_start_left "stays open in pane w:r"; }
fx_close_start_no_dir_conductor() { fx_close_start_merge; : > "${P}/.swarm/closing"; close_start_left "stays open in pane w:c"; }

# The waiter's log is a folder: that is said, and the line and the pid file are as if it had started. Its
# pid file is a folder: the start fails and the pane is said to be left open, and the waiter runs all the same.
fx_close_start_no_log() { fx_close_start_reconcile; mkdir -p "${ROOT}/proj/.swarm/closing/review-s.log"; close_start_left "closes once"; }
fx_close_start_no_pid() { fx_close_start_reconcile; mkdir -p "${ROOT}/proj/.swarm/closing/review-s.pid"; close_start_left "left open (exit 1)"; }

# close_start_left <said> — the command's own run, when a start fails. The program that could not open a
# file is named in its own way by each shell and by Go, so that line is given as "cannot open <file>";
# a pid file left behind is given as "a pid" when it holds one. <said> is what the run must print, or it
# exits 9.
close_start_left() {
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'rc=0; root="$1"; said="$2"; shift 2
    "$@" > "${root}/said" 2> "${root}/errs" || rc=$?
    cat "${root}/said"
    sed -E "s#^.*[: ](/[^:]*/closing/[^:]*): [Ii]s a directory\$#cannot open \1#" "${root}/errs" >&2
    for f in "${root}"/proj/.swarm/closing/*.pid; do
      [[ ! -f "${f}" ]] || ! grep -Eqx "[1-9][0-9]*" "${f}" || echo "a pid" > "${f}"
    done
    grep -qF -- "${said}" "${root}/said" || rc=9
    rm -f "${root}/said" "${root}/errs"; exit "${rc}"' _ "${ROOT}" "$1" "${FX_CMD[@]}")
  FX_CALLS=("herdr agent list")
}
