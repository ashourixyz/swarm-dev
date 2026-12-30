# shellcheck shell=bash
# diff_fixtures_hold.sh — tests/speed_run.sh's fixtures for swarm.sh hold <slug> <why>, a conductor's
# hold, and the usage refusal of hold --release. Each runs on bw_project's board
# (tests/diff_fixtures_board_writers.sh), so the run compares stdout, stderr, the exit and
# .swarm/events.tsv: a ready story adds one hold line, ok (<why>); a story that is not ready, one whose
# last event is reconcile's reopen, a blank why and an events.tsv that cannot be written each refuse and
# leave events.tsv as it was. fx_hold is the main case, which tests/speed_list.txt times.
# No fixture makes a gh or herdr call. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
