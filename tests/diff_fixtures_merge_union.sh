# shellcheck shell=bash
# diff_fixtures_merge_union.sh — tests/diff_run.sh's fixtures of swarm.sh merge's own merge of the base:
# GitHub answers its request to merge main in with a 422, or a merge queue will not take the PR for a
# conflict, and base_union_try merges main in itself when the conflict is only in append-only list files
# where both sides only added lines (merge_base_update, and internal/merge's queue branch).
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

# mu_read <state> <head> <fields> — one graphql read of PR 7, out of the queue or in it as <fields> say.
mu_read() {
  printf '{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"%s","headRefOid":"%s",%s}}}}\n' "$1" "$2" "$3"   # vacuous-test: ok, a printf format
}
# mu_queue <fields> — a merge queue on main, whose first read of PR 7, at MU_HEAD, has <fields>. A push to
# story/s (the rig's hook) writes the next two reads at the pushed commit: in the queue, then merged at ${M}.
mu_queue() {
  local none='"timelineItems":{"nodes":[]}'
  echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
  mu_read OPEN "${MU_HEAD}" "$1" > "${FX}/queue.1"
  mu_read OPEN PUSHED "\"isInMergeQueue\":true,\"mergeQueueEntry\":{\"state\":\"QUEUED\",\"headCommit\":null},${none}" > "${FX}/pushed.queue.2"
  mu_read MERGED PUSHED "\"isInMergeQueue\":false,\"mergeQueueEntry\":null,\"mergeCommit\":{\"oid\":\"${M}\"},${none}" > "${FX}/pushed.queue.3"
  # shellcheck disable=SC2016 # the hook's own names
  echo 'for n in 2 3; do sed "s/PUSHED/$(git rev-parse refs/heads/story/s)/" "${FX}/pushed.queue.${n}" > "${FX}/queue.${n}"; done' >> "${OR}/hooks/post-receive"
}

# MU_RUN — the queue fixtures' command, as bash -c's program: <tree> <fixture root> <PR URL>. It runs the
# tree's merge on the stub gh with no shim before it, then prints what a conflict changes: each gh call
# that writes or asks where the branch is, merge's events.tsv lines, and story/s on origin with its list
# file. It then removes the rig, so the run's streams hold that text and no git object, and none of the
# reads other stories move. It exits as merge did.
# shellcheck disable=SC2016 # the program's own names
MU_RUN='export PATH="$2/bin:${PATH}"; rc=0
bash "$1/bin/swarm.sh" merge "$3" || rc=$?
echo "-- gh"; grep -E "^pr merge|update-branch|mutation|isCrossRepository" "$2/gh.log"
echo "-- events"; cut -f2,3,5 "$2/proj/.swarm/events.tsv" | sed "s/ ~~ .*//"
echo "-- story/s"; git -C "$2/o/r.git" log -1 --format="%H%nparents %P%n%B" story/s
git -C "$2/o/r.git" show story/s:docs/port/swarm-names.tsv
cd /; rm -rf "$2/fx" "$2/o" "$2/r" "$2/w" "$2/sign" "$2/proj" "$2/gh.log" "$2/agents.log"
exit "${rc}"'
# mu_run — FX_CMD: MU_RUN on PR 7.
mu_run() { FX_CMD=(bash -c "${MU_RUN}" _ "${TREE}" "${ROOT}" "${URL}"); }

# (5) A merge queue, and GitHub reads the PR as DIRTY, out of the queue with auto-merge on; only the list
# file conflicts. merge turns auto-merge off, resolves the conflict as in (1), asking GitHub for no
# merge of main, waits for the new head's CI and enqueues that head, which the queue merges.
fx_merge_union_queue_dirty() {
  mu_case P1
  mu_queue '"isInMergeQueue":false,"autoMergeRequest":{"enabledAt":"x"},"mergeStateStatus":"DIRTY","mergeQueueEntry":null,"timelineItems":{"nodes":[]}'
  mu_run
}

# (6) The queue drops the PR for a conflict (a removal dated far ahead, so since any enqueue), and
# bin/y.sh conflicts too: `not resolved:` names it, nothing is signed or pushed, and merge refuses with
# the dequeue's line.
fx_merge_union_queue_dequeued() {
  mu_case P3
  mu_queue '"isInMergeQueue":false,"mergeStateStatus":"DIRTY","mergeQueueEntry":null,"timelineItems":{"nodes":[{"reason":"merge_conflict","createdAt":"2099-01-01T00:00:00Z"}]}'
  mu_run
}
