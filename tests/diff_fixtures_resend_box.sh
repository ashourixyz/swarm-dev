# shellcheck shell=bash
# diff_fixtures_resend_box.sh — tests/diff_run.sh's fixtures for resend_pass's box check
# (bin/lib/lifecycle.sh): whether an idle agent's input box holds a paste, and whether a turn started in
# its session since the prompt went out. A base tree checks with an inline python3 program over
# bin/lib/panes.py, and a head tree with the binary's _resend-box entry. Each fixture but the last is one
# `swarm.sh wait --lead 0` poll, built with diff_fixtures_resend.sh's helpers (resend_project and the
# rest), so the Enter the pass sends or holds back is compared between the two trees. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# The same tell with a turn ten seconds ago, after it: the tell was taken up, so no Enter goes, and the
# delivery is done.
fx_resend_box_turn() {
  resend_project
  resend_agent rbt w:p1 idle "${RESEND_PASTE}"
  resend_event story rbt
  resend_event tell:findings rbt
  resend_turn 10
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# A paste in the box and no session log to say whether a turn ran: no Enter, and the delivery is left
# for the next poll.
fx_resend_box_no_log() {
  resend_project
  rm -f "${ROOT}/claude-config/projects/proj/${RESEND_SESSION}.jsonl"
  resend_agent rbl w:p1 idle "${RESEND_PASTE}"
  resend_event story rbl
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# The paste was submitted, above an empty box: a clear box, so no Enter, and the delivery is done.
fx_resend_box_submitted() {
  resend_project
  resend_agent rbs w:p1 idle "${RESEND_SUBMITTED}"
  resend_event story rbs
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# The body: swarm.sh _resend-box on a pane with a paste and no turn since, which a head tree runs in the
# binary, with its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar python3 for it.
# A tree with no bin/ported/_resend-box runs nothing, so both trees match.
fx_resend_box_body() {
  resend_project
  resend_agent rbb w:p1 idle "${RESEND_PASTE}"
  FX_CALLS=()
  if [[ -f "${TREE}/bin/ported/_resend-box" ]]; then
    FX_STDIN="${ROOT}/panes/p1.txt"
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _resend-box \
      "${P}/.swarm/agents.tsv" rbb "${ROOT}/claude-config/projects" - 420)
  else
    FX_CMD=(true)
  fi
}
