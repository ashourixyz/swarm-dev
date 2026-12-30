# shellcheck shell=bash
# diff_fixtures_resend_box.sh — tests/speed_run.sh's fixtures for resend_pass's box check
# (bin/lib/lifecycle.sh): whether an idle agent's input box holds a paste, and whether a turn started in
# its session since the prompt went out. A base tree checks with an inline python3 program over
# bin/lib/panes.py, and a head tree with the binary's _resend-box entry. Each fixture but the last is one
# `swarm.sh wait --lead 0` poll, built with diff_fixtures_resend.sh's helpers (resend_project and the
# rest), so the Enter the pass sends or holds back is compared between the two trees. speed_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# RESEND_SUBMITTED: a paste submitted above an empty box, which is no brief left unsent.
RESEND_SUBMITTED='> [Pasted text #1 +40 lines]\n\n────\n❯ \n────\n'

# resend_turn <seconds> — a prompt typed into the agents' session log, stamped that many seconds ago.
resend_turn() {
  printf '{"type":"user","timestamp":"%s","message":{"content":"a prompt"}}\n' \
    "$(python3 -I -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%S.500Z", time.gmtime(time.time() - int(sys.argv[1]))))' "$1")" \
    >> "${ROOT}/claude-config/projects/proj/${RESEND_SESSION}.jsonl"
}

# A findings tell to an idle builder, its paste still in the box, and the only turn in its session an
# hour before the tell: no turn since, so the pass sends Enter.
fx_resend_box() {
  resend_project
  resend_agent rbn w:p1 idle "${RESEND_PASTE}"
  resend_event story rbn
  resend_event tell:findings rbn
  resend_turn 3600
  resend_stub
  FX_CALLS+=("herdr agent read w:p1" "herdr pane send-keys w:p1")
}
