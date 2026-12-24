# shellcheck shell=bash
# diff_fixtures_review_unread.sh — tests/diff_run.sh's fixtures for wait --lead's unread: line: a review item
# whose head the heads pass cannot read on its first read. They use diff_fixtures_lead_prs.sh's project,
# stubs and poll script (lp_*), which diff_run.sh sources by the same glob.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# A story in review whose gh pr view fails on the first run's heads pass: its unread: line. The second run
# reads the head green: its merge: line, and no unread: line.
fx_review_unread() {
  lp_project
  lp_review lp-ur "${LP_URL}"
  touch "${FXD}/view.fail"
  lp_between "rm -f ${FXD}/view.fail"
  lp_runs 0 0
  FX_CALLS+=("gh pr view 7")
}
# The same story, its gh pr view failing on both runs: the second run prints the unread: line again, which
# the seen file holds, so it wakes no one and prints nothing.
fx_review_unread_again() {
  lp_project
  lp_review lp-ua "${LP_URL}"
  touch "${FXD}/view.fail"
  lp_runs 0 0
  FX_CALLS+=("gh pr view 7")
}
