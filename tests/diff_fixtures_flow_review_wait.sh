# shellcheck shell=bash
# diff_fixtures_flow_review_wait.sh — tests/diff_run.sh's fixtures for flow's review_wait section:
# fx_flow_review_wait runs it through swarm.sh flow over flow_rows_scene, and fx_flow_review_wait_body
# runs it alone through flow_body over rows, events and a gh cache of its own. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# review_wait through swarm.sh flow, over flow_rows_scene's builds and events. alpha's PR merged main
# in once, and gh cannot give its PR, so its minutes that a merge-in could hold show as unread. A
# tree from before the section makes no such call, so FX_CALLS cannot name it.
fx_flow_review_wait() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=review_wait)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# rw_line <time> <cmd> <target> <outcome> — one events.tsv line, logged by a release that logs pane
# closes.
rw_line() {
  printf '%s\t%s\t%s\tw1:p1\t%s ~~ version=0.47.3\n' "$1" "$2" "$3" "$4"
}

# review_wait alone, over three PRs of two epics, each built at 10:00:
#   #1 alpha (e1)  stacked on parent-x until 10:50, then a round from 11:00 its pane's close at 11:10
#                  stops, so stopped to the end of its review wait at 11:20
#   #2 beta (e1)   a round from 10:10 to 10:20, a merge of main at 10:30 to the next start at 10:45,
#                  then quiet to 10:50; ghcache already holds its PR and commits, so no gh call reads it
#   #3 gamma (e2)  a merge of main gh cannot give (the one gh call): its review wait is unread
# A tree from before the section makes no gh call, so FX_CALLS names none.
fx_flow_review_wait_body() {
  diff_empty_project
  local P="${ROOT}/proj" t=$'\t' rows r slug epic n wait spans merges C="${ROOT}/proj/.swarm/gh-cache/o--r" at=2026-12-01T15:00:00Z
  rows="date${t}slug${t}epic${t}pr${t}started${t}building_min${t}ci_min${t}review_wait_min${t}fixing_min${t}merge_wait_min${t}held_min${t}ready_wait_min${t}green_to_review_min${t}review_wait_spans${t}main_merges${t}merged_at"
  for r in \
    "alpha${t}e1${t}1${t}60${t}20-80${t}0" \
    "beta${t}e1${t}2${t}40${t}10-50${t}1" \
    "gamma${t}e2${t}3${t}30${t}0-30${t}1"; do
    IFS="${t}" read -r slug epic n wait spans merges <<< "${r}"
    rows+=$'\n'"2026-12-01${t}${slug}${t}${epic}${t}https://github.com/o/r/pull/${n}${t}2026-12-01T10:00:00Z${t}1${t}1${t}${wait}${t}0${t}0${t}${t}${t}${t}${spans}${t}${merges}${t}${at}"
  done
  {
    rw_line 2026-12-01T10:00:00Z stacked alpha "ok (on parent-x)"
    rw_line 2026-12-01T10:00:00Z review-agent gamma ok
    rw_line 2026-12-01T10:10:00Z review-agent beta ok
    rw_line 2026-12-01T10:20:00Z tell:findings beta ok
    rw_line 2026-12-01T10:45:00Z review-agent beta ok
    rw_line 2026-12-01T10:50:00Z merge parent-x ok
    rw_line 2026-12-01T11:00:00Z review-agent alpha ok
    rw_line 2026-12-01T11:10:00Z pane-closed review-alpha "ok ~~ pane=w1:p2 slug=alpha role=review"
  } > "${P}/.swarm/events.tsv"
  mkdir -p "${C}/pulls" "${C}/commits"
  printf '{"state": "closed", "merged_at": "%s", "updated_at": "%s", "head": {"ref": "story/beta"}, "base": {"ref": "main"}}' \
    "${at}" "${at}" > "${C}/pulls/2.json"
  printf '[[{"sha": "%s", "commit": {"message": "b", "committer": {"date": "2026-12-01T09:00:00Z"}}}, %s]]' "$(printf 'a%.0s' {1..40})" \
    "{\"sha\": \"$(printf 'b%.0s' {1..40})\", \"commit\": {\"message\": \"Merge branch 'main' into story/beta\", \"committer\": {\"date\": \"2026-12-01T10:30:00Z\"}}}" \
    > "${C}/commits/2-${at}.json"
  FX_ENV=("SWARM_ROWS=${rows}")
  flow_body review_wait 2026-12-01 2026-12-01
  # A tree from before this section has no Python form of it either, and the Python's error names the
  # machine's python3, so every tree runs the binary's form: flow_body's 12 context arguments follow
  # flow_report.py in the Python form.
  if [[ "${FX_CMD[1]}" != "${TREE}/bin/swarm.sh" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _section flow review_wait "${FX_CMD[@]:7:12}")
  fi
}
