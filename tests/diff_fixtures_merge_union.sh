# shellcheck shell=bash
# diff_fixtures_merge_union.sh — tests/diff_run.sh's fixtures of swarm.sh merge's own merge of the base:
# GitHub answers its request to merge main in with a 422, and base_union_try merges main in itself when
# the conflict is only in append-only list files where both sides only added lines (merge_base_update).
# Each runs the tree's swarm.sh merge on story s's PR, on diff_fixtures_merge.sh's project
# (diff_merge_project), with merge_fixture.sh's union_rig: a real bare origin whose story/s is the PR's
# branch, its clone beside the project, and a stub gpg that signs. The rig's commits and merge's own have
# fixed dates, so each SHA is the same on every run. Each fixture's streams hold merge's stdout, stderr
# and exit, events.tsv, the gh calls, and, in the files stream, the stub gpg's log and the pushed
# commit's object (${FX}/pushed.commit: its parents, signature and trailers), which the rig's hook
# keeps. The ten-run step of .github/workflows/diff-run.yml runs this file's fixtures too.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

MU_DATE=2026-11-01T00:00:00Z

# mu_case <P1|P2|P3> — diff_merge_project with no user or system git config, union_rig, and PR 7 at the
# rig's head of that name, with main's gain of the list file and GitHub's 422 (pr_case). merge's own
# commit gets MU_DATE too, and git reads no config of the caller's. MU_HEAD is the head.
mu_case() {
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
  diff_merge_project; union_rig; MU_HEAD="${!1}"; pr_case "${MU_HEAD}"
  FX_ENV+=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 "GIT_AUTHOR_DATE=${MU_DATE}" "GIT_COMMITTER_DATE=${MU_DATE}")
}
# mu_calls — FX_CALLS: the request to merge main in, pinned to MU_HEAD, then base_union's read of
# whether the PR's branch is in a fork.
mu_calls() {
  FX_CALLS=("gh api -X PUT -f expected_head_sha=${MU_HEAD} repos/o/r/pulls/7/update-branch"
    "gh pr view 7 --repo o/r --json isCrossRepository")
}

# (1) Only the list file conflicts, and both sides only added rows: merge keeps both in a signed merge of
# the PR's head and main, with the brief's trailer, pushes it to story/s (resolved:, then base merged:),
# logs base-resolved before base-merged, waits for its CI and merges it.
fx_merge_union_resolved() {
  mu_case P1; mu_calls
  FX_CALLS+=("gh pr merge 7 --repo o/r --squash --match-head-commit")
  diff_merge "${URL}"
}

# (2) The list file and bin/y.sh conflict, and bin/y.sh is no list file: `not resolved:` names it,
# nothing is signed or pushed, and merge refuses, the conflict the builder's.
fx_merge_union_other_file() { mu_case P3; mu_calls; diff_merge "${URL}"; }

# (3) Only the list file conflicts, but the PR changed a base row in the hunk, and the PR's head is
# GitHub's merge from an earlier merge run (events.tsv's base-merged line): `not resolved:` names the
# changed row, and the refusal says to pull the branch first.
fx_merge_union_pull_first() {
  mu_case P2; mu_calls
  printf '2026-11-01T00:00:00Z\tmerge\ts\t-\tbase-merged %s from %s\n' "${P2}" "${B0}" > "${P}/.swarm/events.tsv"
  diff_merge "${URL}"
}

# (4) As (1), but origin refuses the push (a pre-receive hook): merge has signed its merge, says it
# cannot push it, naming the commit, and refuses.
fx_merge_union_push_refused() {
  mu_case P1; mu_calls
  printf '#!/bin/sh\necho "story/s is protected" >&2\nexit 1\n' > "${OR}/hooks/pre-receive"; chmod +x "${OR}/hooks/pre-receive"
  diff_merge "${URL}"
}
