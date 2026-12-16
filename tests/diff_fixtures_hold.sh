# shellcheck shell=bash
# diff_fixtures_hold.sh — tests/diff_run.sh's fixtures for swarm.sh hold <slug> <why>, a conductor's
# hold, and the usage refusal of hold --release. Each runs on bw_project's board
# (tests/diff_fixtures_board_writers.sh), so the run compares stdout, stderr, the exit and
# .swarm/events.tsv: a ready story adds one hold line, ok (<why>); a story that is not ready, one whose
# last event is reconcile's reopen, a blank why and an events.tsv that cannot be written each refuse and
# leave events.tsv as it was. fx_hold is the main case, which tests/speed_list.txt times. fx_hold_body
# runs the same hold through the binary alone, so tests/nopy_list.txt can bar the programs bash ran.
# No fixture makes a gh or herdr call. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# HOLD_WHY: the why each fixture gives, with a # and words that bash would split.
HOLD_WHY='touches docs/x.md with #432'

# hold_board — bw_project with ready stories r and c, a blocked story b, and an events.tsv whose last
# line for c is reconcile's reopen, then a lead hold line on c that last_event passes over.
hold_board() {
  local s="${ROOT}/proj/docs/stories"
  bw_project
  bw_item "${s}" r "status: ready" "epic: e"
  bw_item "${s}" b "status: blocked" "epic: e"
  bw_item "${s}" c "status: ready" "epic: e"
  bw_event reconcile c "ok (reopened)"
  bw_event hold c "lead (waits for the epic)"
}

# A ready story: one hold line, ok (<why>), and `logged: hold r: <why>`. The why comes as two words, which hold joins.
fx_hold() { hold_board; bw_cmd hold r "touches docs/x.md" "with #432"; }
# A blocked story: refused, nothing logged.
fx_hold_not_ready() { hold_board; bw_cmd hold b "${HOLD_WHY}"; }
# A story not on the board: refused, nothing logged.
fx_hold_no_story() { hold_board; bw_cmd hold gone "${HOLD_WHY}"; }
# A bad slug: refused, naming the usage.
fx_hold_bad_slug() { hold_board; bw_cmd hold R "${HOLD_WHY}"; }
# c's PR was closed unmerged: refused, and reconcile's reopen stays its last event.
fx_hold_reopened() { hold_board; bw_cmd hold c "${HOLD_WHY}"; }
# A why of blanks: refused, nothing logged.
fx_hold_no_why() { hold_board; bw_cmd hold r ' 	 '; }
# An events.tsv that cannot be written: refused, nothing logged.
fx_hold_unwritable() { hold_board; chmod 444 "${ROOT}/proj/.swarm/events.tsv"; bw_cmd hold r "${HOLD_WHY}"; }
# hold --release with two slugs: refused with its usage, before any read.
fx_hold_release_two() { hold_board; bw_cmd hold --release r c; }

# fx_hold_body — fx_hold alone. A tree with bin/ported/hold runs its binary directly as `hold`, with the
# environment bash's binary_run hands it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh), never through
# swarm.sh, whose own start runs awk. An older tree runs `swarm.sh hold`, the bash. So stdout, stderr,
# the exit and events.tsv are compared. Its FX_EXPECT is the logged line.
fx_hold_body() {
  local line
  hold_board
  FX_EXPECT="logged: hold r: ${HOLD_WHY}"
  if [[ -f "${TREE}/bin/ported/hold" ]]; then
    oc_frame "${ROOT}/hold-frame.env" hold
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/hold-frame.env"
    rm -f "${ROOT}/hold-frame.env"
    FX_CMD=("$(moved_bin)" hold r "${HOLD_WHY}")
  else
    bw_cmd hold r "${HOLD_WHY}"
  fi
}
