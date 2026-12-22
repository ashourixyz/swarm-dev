# shellcheck shell=bash
# diff_fixtures_merge_routes.sh — tests/diff_run.sh's fixtures for swarm.sh merge's refusals, its queue
# cases, the admin recheck and the --lead route. Each runs the tree's swarm.sh merge on
# diff_fixtures_merge.sh's project (diff_merge_project: merge_fixture.sh's fresh, its gh, herdr and
# claude stubs, every answer fixed), or the release on diff_fixtures_release_gates.sh's. Each says the
# contract it pins and the rule whose break makes it differ. FX_CALLS proves only that a call was made
# (diff_run.sh's header), so a held or refused fixture names its last read, and the calls stream,
# compared line for line, shows any later call, a pr merge too, as a difference. The story-route
# fixtures that get past the in-review check cross the steps merge takes as main runs them: the claim
# (_merge-waiter claim), port_unlisted (in o/r, not the plugin's own repo, it reads nothing), the draft
# check (_pr-ready --merge: the stub's PR is no draft, its review threads none) and red_base (the base's
# head ${TIP} with no check run yet reads pending). The ten-run step of .github/workflows/diff-run.yml
# runs this file's fixtures too. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# ROUTES_VIEW — merge's first read of the PR, as a step's line names it (printf %q's backslashes doubled,
# as diff_run.sh hands each name to awk -v, which reads escapes).
ROUTES_VIEW='gh pr view 7 --repo o/r --json state\\,headRefOid\\,baseRefName\\,changedFiles\\,headRefName'

# routes_lead [config line]... — diff_merge_project with the config lines and no story s: a PR the lead
# opened on lead/fix that no story or epic lists, the command swarm.sh merge --lead on it.
routes_lead() { diff_merge_project "$@"; rm "${S}"; echo lead/fix > "${FX}/headref"; diff_merge --lead "${URL}"; }

# --upgrade without --release: the usage line, before any read, so no call. Break: --upgrade taken on the
# story route (the usage check's `|| "${only}" == --release` widened), and merge goes on to read the PR.
fx_merge_usage() { diff_merge_project; FX_CALLS=(); diff_merge --upgrade "${URL}"; }

# --board with --release: `--board and --release do not go together`, before any read. Break: the clash
# check dropped, and merge goes on to read the PR as a release.
fx_merge_clash() { diff_merge_project; FX_CALLS=(); diff_merge --board --release "${URL}"; }

# Story s lists the URL and is ready: `s is ready, not review`, its last read the PR view. Break: the
# in-review check dropped, and merge goes on to the head's CI.
fx_merge_not_review() {
  diff_merge_project; item s "status: ready" "prs: ${URL}"
  FX_CALLS=("${ROUTES_VIEW}")
  diff_merge "${URL}"
}

# --board with the board at the project root (board_dir = .), and the PR changes bin/swarm.sh beside
# stories/s.md: refused, naming it and the board's paths, its last read the PR's files. Break:
# on_board_paths skipped, and merge goes on to the head's CI and merges.
fx_merge_board_root() {
  diff_merge_project "board_dir = ."; rm "${S}"; mkdir -p "${P}/stories"
  echo '[{"filename":"stories/s.md","status":"modified"},{"filename":"bin/swarm.sh","status":"modified"}]' > "${FX}/files"
  echo 2 > "${FX}/nfiles"
  FX_CALLS=('gh api --paginate repos/o/r/pulls/7/files\\?per_page=100')
  diff_merge --board "${URL}"
}

# Story s's PR into main, whose head ${TIP} is red on lint, which counts as main requires no check:
# `main is red at 7777777: lint (failure); ...` and no pr merge. FX_CALLS names the draft check's read of
# the PR, the last before the step that a tag older than the step makes too; the calls stream shows the
# step's reads of ${TIP} after it. Break: the red base step skipped, and merge goes on to merge the PR.
fx_merge_red_base() {
  diff_merge_project; checks "${FX}/${TIP}.checks" "$(run test completed success)" "$(run lint completed failure)"
  FX_CALLS=('gh pr view https://github.com/o/r/pull/7 --json state\\,isDraft\\,headRefOid')
  diff_merge "${URL}"
}

# merge = human, story s in review under no HLD: `waits on the user's merge`, its last read the one
# before the grant step. Break: the grant step skipped, and merge goes on to merge the PR.
fx_merge_grant_refused() {
  diff_merge_project "merge = human"
  FX_CALLS=('gh api -H Accept:\\ application/vnd.github.raw repos/o/r/contents/docs/stories/s.md\\?ref='"${H1}")
  diff_merge "${URL}"
}

# merge = human, story s in review under epic g, under agreed HLD h granting merge, and the PR changes
# Hooks/x.sh: the grant lookup reads the names as written and passes it, then the grant's protected
# hold, which reads them in any case of letters and under merge_protected = off lifts none, holds it
# (hold=protected). The named call is the read of the PR's files at the pin, and the command is
# diff_fixtures_merge_readers.sh's readers_merge, which masks the time in the hold's record. Break:
# story_files hands the grant's hold no read under off (protected-hold-grant's fix reverted), and merge
# goes on to merge the PR.
fx_merge_grant_case() {
  diff_merge_project "merge = human"; hld h merge g; item s "status: review" "prs: ${URL}" "epic: g"
  readers_changes Hooks/x.sh; readers_compare; readers_merge "${TREE}" "${URL}"
}

# --release on a base with a merge queue that holds #12 as well as the release: release_queue_empty
# refuses under merge's lock, naming #12 and the command to run again, and enqueues nothing. The stub
# serves both of the base's queue reads from mq: the first (ci_gate queue) finds the queue, and the
# second (the entries) is mq.2. Its last read is that one. Break: the queue-empty check skipped, and
# merge enqueues the release.
fx_merge_release_queue() {
  local own
  diff_gate_release_project; diff_gate_release minor; own="$(diff_gate_own)"
  echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
  echo '{"data":{"repository":{"mergeQueue":{"entries":{"totalCount":2,"nodes":[{"pullRequest":{"number":7}},{"pullRequest":{"number":12}}]}}}}}' > "${FX}/mq.2"
  FX_CALLS=("gh pr view 7 --repo ${own} --json state" "gh api graphql -f o=${own%/*} -f r=${own#*/} -f b=main")
}

# A merge queue on main merges another head (${H2}) than the one checked: merge says and logs it,
# reconciles, and exits 1. Break: QUEUE_BAD never set, and merge exits 0 with no such line.
fx_merge_queue_bad() {
  diff_merge_project
  echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
  printf '{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"MERGED","headRefOid":"%s","isInMergeQueue":false,"autoMergeRequest":null,"mergeCommit":{"oid":"%s"},"mergeQueueEntry":null,"timelineItems":{"nodes":[]}}}}}\n' \
    "${H2}" "${M}" > "${FX}/queue"
  FX_CALLS=("gh pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "herdr agent list")
  diff_merge "${URL}"
}

# merge_admin = on, main requires lint, green on ${H1}; main gained bin/x.sh, so merge has GitHub merge
# it in (${MB_H3}, diff_fixtures_merge_base.sh's mb_moves), whose checks have no lint run: ci_gate admin
# reads the new head again and refuses it, naming lint, and merges nothing. Break: the recheck dropped,
# and merge merges ${MB_H3} with --admin.
fx_merge_admin_recheck() {
  diff_merge_project "merge_admin = on"
  echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"lint"}]}}]' > "${FX}/rules"
  checks "${FX}/${H1}.checks" "$(run test completed success)" "$(run lint completed success)"
  mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_wait_read "${MB_H3}")")
  diff_merge "${URL}"
}

# A green PR the lead opened merges through --lead, its `lead PR:` line said and logged. Break: lead_pr's
# record_event dropped, and events.tsv has no such line.
fx_merge_lead() { routes_lead; FX_CALLS=("gh pr merge 7 --repo o/r --squash --match-head-commit ${H1}"); }

# --lead under merge = human: refused, as the PR waits on the user's merge, with no pr merge. Break: the
# human refusal skipped, and merge goes on to merge the PR.
fx_merge_lead_human() {
  routes_lead "merge = human"
  FX_CALLS=("${ROUTES_VIEW}")
}
