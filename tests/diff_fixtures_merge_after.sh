# shellcheck shell=bash
# diff_fixtures_merge_after.sh — tests/diff_run.sh's fixtures for a swarm.sh merge whose reconcile fails
# once the PR has merged: a story's merge (merge_pr), a board PR's (--board, ready_tell) and one merged
# elsewhere while merge waited (merge_landed). Each runs on diff_fixtures_merge.sh's project with
# .swarm/reconcile.lock held, so reconcile dies after SWARM_RECONCILE_WAIT. The run compares the
# reconcile line in events.tsv, the note in each conductor's inbox, what merge prints and its exit.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2153,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, S, URL and the rest

# merge_after_held <epic>... — after a diff_merge_project: each <epic> active, its conductor in pane
# w:<epic>, and reconcile's lock held by a live pid, diff_run.sh's own. A lock with no holder file, or a
# dead one's, would be broken, and reconcile pass. Each conductor was woken just now and its next wake
# check is pending (.woke and .later), so a note goes to its inbox and starts no prompt and no
# background check, which the tell fixtures compare.
merge_after_held() {
  local e now; now="$(date +%s)"
  mkdir -p "${P}/docs/epics" "${P}/.swarm/inbox"; : > "${ROOT}/agents"
  for e in "$@"; do
    printf '%s\n' --- "status: active" --- "" "# ${e}" > "${P}/docs/epics/${e}.md"
    echo "w:${e} conduct-${e}" > "${P}/.swarm/state/${e}"; echo "conduct-${e} w:${e}" >> "${ROOT}/agents"
    echo "${now}" > "${P}/.swarm/inbox/conduct-${e}.woke"; echo "${now}.1" > "${P}/.swarm/inbox/conduct-${e}.later"
  done
  mkdir "${P}/.swarm/reconcile.lock"; echo "$$ 2026-12-08T09:08:00Z reconcile" > "${P}/.swarm/reconcile.lock/holder"
  FX_ENV+=(SWARM_RECONCILE_WAIT=1 SWARM_NOTE_WAKE_SECS=3600)
}

# merge_after_story — story s, the PR's, in review in epic e, and s2 blocked on it, which a reconcile
# that passed would let the note name as ready.
merge_after_story() {
  item s "status: review" "prs: ${URL}" "epic: e"
  item s2 "status: blocked" "kind: code" "depends_on: [s]" "epic: e"
}

# A story's merge: reconcile's die line logged, the caveat in the note to conduct-e, and merge's die.
fx_merge_reconcile_fail() {
  diff_merge_project; merge_after_held e; merge_after_story
  diff_merge "${URL}"
  FX_CALLS=("gh pr merge 7" "herdr agent list")
}

# A board PR's merge, its checkout with an upstream to pull: ready_tell logs reconcile's die line from a
# die file of its own, warns, notes both running conductors (conduct-e and conduct-f), and merge exits 0.
fx_merge_board_reconcile_fail() {
  diff_merge_project; merge_after_held e f; rm "${S}"
  git -C "${P}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
  git -C "${P}" push -q origin HEAD:refs/heads/main; git -C "${P}" fetch -q origin
  git -C "${P}" branch -q -u origin/main
  diff_merge --board "${URL}"
  FX_CALLS=("gh pr merge 7" "herdr agent list")
}

# A story's PR merged elsewhere while this run waited (fx_merge_elsewhere's project and command): no pr
# merge, and merge_landed's own reconcile line, caveat and die.
fx_merge_elsewhere_reconcile_fail() {
  fx_merge_elsewhere; merge_after_held e; merge_after_story
  FX_CALLS=("herdr agent list")
}
