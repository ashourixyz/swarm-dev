# shellcheck shell=bash
# diff_fixtures_merge_base.sh — tests/diff_run.sh's fixtures of swarm.sh merge on a story PR whose base
# moved after its head's CI ran: base_moved's compare, merge_base_update's request and its checks of
# GitHub's merge, pull_forward's pull or nudge, base_rounds' rounds, base_wait's wait on the new head
# and base_pr_now's read of the PR after it. Each runs the tree's swarm.sh merge on story s's PR, on
# diff_fixtures_merge.sh's project (diff_merge_project: merge_fixture.sh's fresh, its gh, herdr and
# claude stubs), and FX_CALLS names the calls it must make. The three that bring the builder's
# worktree along (pulled, nudged, the warning) run on real commits in the fixture's origin, as
# merge_pull_forward_test.sh's do, made with fixed dates so each SHA is the same on every run.
# diff_fixtures_merge.sh has merge_fixture.sh's six fixtures with no moved base, and its
# fx_merge_elsewhere the plain merged-elsewhere case. The ten-run step of .github/workflows/diff-run.yml
# runs this file's fixtures too.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

MB_H3=3333333333333333333333333333333333333333; MB_H4=4444444444444444444444444444444444444444
MB_H5=5555555555555555555555555555555555555555
MB_B=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb; MB_B2=dddddddddddddddddddddddddddddddddddddddd
MB_B3=eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
MB_OTHER=https://github.com/o/other/pull/7

# mb_moves <old> <new> <second> <file> — main gained <file> after <old>'s CI ran, and GitHub's merge of
# main into the PR's branch at <old> makes <new>: a merge of <old> and <second> (main's head from now
# on), as web-flow with its signature verified, that changes only <file>, as <second> has it, and
# leaves the PR's own bin/pr.sh alone. <new> has one green check run and no status; with no
# behind.<new>, it is up to date with main.
mb_moves() {
  local x="{\"filename\":\"$4\",\"status\":\"modified\",\"sha\":\"${3:0:7}\"}"
  echo "{\"ahead_by\":1,\"files\":[${x}]}" > "${FX}/behind.$1"
  echo "$2" > "${FX}/update-head.$1"; echo '{"message":"Updating pull request branch."}' > "${FX}/update"
  printf '{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "$1" "$3" > "${FX}/commit.$2"
  echo "{\"files\":[${x}]}" > "${FX}/compare.$1...$2"; echo "{\"files\":[${x}]}" > "${FX}/compare.$1...$3"
  echo '{"files":[{"filename":"bin/pr.sh","status":"modified","sha":"p1"}]}' > "${FX}/compare.$3...$1"
  printf '{"commit":{"sha":"%s"}}\n' "$3" > "${FX}/basehead"
  checks "${FX}/$2.checks" "$(run test completed success)"; statuses "${FX}/$2.status"
}
# mb_no_run <sha>... — the ci workflow, which a pull_request runs, has no run on each <sha>.
mb_no_run() {
  local h
  for h in "$@"; do wfruns "${FX}/${h}.runs"; printf 'name: ci\non:\n  pull_request:\n    types: [opened, synchronize]\n' > "${FX}/wf.ci.yml.${h}"; done
}
# mb_put <head> [repo] — the update-branch request pinned to <head>, as FX_CALLS names it.
mb_put() { echo "gh api -X PUT -f expected_head_sha=$1 repos/${2:-o/r}/pulls/7/update-branch"; }
# mb_merge_at <head> — the pinned pr merge of <head>, as FX_CALLS names it. Each FX_CALLS line here holds
# no backslash, which diff_run.sh's awk -v would read as an escape: a call whose compared line quotes a
# comma or a ? is named by a call beside it.
# mb_wait_read <head> — the wait's first GraphQL read of <head>'s checks, as FX_CALLS names it.
mb_wait_read() { echo "gh api graphql -f o=o -f r=r -F n=7 -f h=$1"; }
mb_merge_at() { echo "gh pr merge 7 --repo o/r --squash --match-head-commit $1"; }

# (1) main gained only board paths, in the board's own repo: no CI runs on them, so the head merges as it is.
fx_merge_base_board_own() {
  diff_merge_project
  echo '{"ahead_by":1,"files":[{"filename":"docs/stories/t.md","status":"modified"},{"filename":"docs/epics/e.md","status":"modified"}]}' > "${FX}/behind"
  FX_CALLS=("gh api repos/o/r/compare/${H1}...main" "gh repo view" "$(mb_merge_at "${H1}")")
  diff_merge "${URL}"
}

# (2) The same gain in another repo, where a stories/ file is code: main is merged in, and the new head merges.
fx_merge_base_board_other() {
  diff_merge_project; item s "status: review" "prs: ${MB_OTHER}"; mb_moves "${H1}" "${MB_H3}" "${MB_B}" docs/stories/t.md
  FX_CALLS=("gh api repos/o/other/compare/${H1}...main" "$(mb_put "${H1}" o/other)"
    "gh pr merge 7 --repo o/other --squash --match-head-commit ${MB_H3}")
  diff_merge "${MB_OTHER}"
}

# (3) A compare merge cannot read (a 404, which is no blip): it refuses, naming the read, and merges nothing.
fx_merge_base_compare_fails() {
  diff_merge_project; echo "Not Found" > "${FX}/behind.404"
  FX_CALLS=("gh api repos/o/r/compare/${H1}...main")
  diff_merge "${URL}"
}

# mb_real — real commits in the fixture's origin for the worktree fixtures: main's first commit, story s's
# commit on story/s (H1, the PR's head, in the builder's worktree ${ROOT}/proj-wt/s), then in another
# clone main's next commit (B) and GitHub's merge of it into story/s (H3), both pushed, so only a fetch
# brings H3 to the worktree. Fixed dates make each SHA the same on every run. Then fresh, on those
# heads, with main's gain and GitHub's merge served as mb_moves serves them: H3 green unless the caller
# says otherwise. Sets MB_RH1, MB_RH3 and MB_WT.
mb_real() {
  local g=(git -c user.name=t -c user.email=t@t -c commit.gpgSign=false) b
  MB_WT="${ROOT}/proj-wt/s"
  (
    export GIT_AUTHOR_DATE=2026-11-01T00:00:00Z GIT_COMMITTER_DATE=2026-11-01T00:00:00Z GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
    "${g[@]}" -C "${P}" commit -q --allow-empty -m base
    "${g[@]}" -C "${P}" push -q origin HEAD:refs/heads/main
    "${g[@]}" -C "${P}" branch -q story/s
    "${g[@]}" -C "${P}" worktree add -q "${MB_WT}" story/s
    echo pr > "${MB_WT}/pr.txt"; "${g[@]}" -C "${MB_WT}" add pr.txt; "${g[@]}" -C "${MB_WT}" commit -q -m pr
    "${g[@]}" -C "${MB_WT}" push -q origin story/s
    "${g[@]}" clone -q --branch main "${ROOT}/origin.git" "${ROOT}/github"
    echo x > "${ROOT}/github/x.txt"; "${g[@]}" -C "${ROOT}/github" add x.txt; "${g[@]}" -C "${ROOT}/github" commit -q -m main
    "${g[@]}" -C "${ROOT}/github" checkout -q story/s
    "${g[@]}" -C "${ROOT}/github" merge -q --no-edit main
    "${g[@]}" -C "${ROOT}/github" push -q origin main story/s
  )
  MB_RH1="$(git -C "${MB_WT}" rev-parse HEAD)"; MB_RH3="$(git -C "${ROOT}/github" rev-parse story/s)"
  b="$(git -C "${ROOT}/github" rev-parse main)"
  H1="${MB_RH1}"; fresh
  mb_moves "${MB_RH1}" "${MB_RH3}" "${b}" x.txt
}
# mb_builder — story s's builder is idle in pane w:s, and merge runs from the lead's pane inside herdr,
# so its tell to the builder is sent at once, with no queue file (whose first line holds the time).
# s.nudge.sent, where a tell sent at once records its time in nanoseconds, which no mask covers, is a
# directory, so that write fails, as tell_unqueue lets it (|| true), and a run writes no time.
mb_builder() {
  printf 'w:s s\n' >> "${P}/.swarm/state/e"; printf 'conduct-e w:c\nt w:b\ns w:s\n' > "${ROOT}/agents"
  mkdir -p "${P}/.swarm/tells/s.nudge.sent"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:lead)
}

# (4) GitHub's merge accepted (web-flow, verified, its parents the head and main's head, bringing only
# main's change), CI green on it, and the new head merged; the builder's clean worktree at the old head
# is fast-forwarded to it (the pulled: line).
fx_merge_base_pulled() {
  diff_merge_project; mb_real
  FX_CALLS=("$(mb_put "${MB_RH1}")" "gh api repos/o/r/commits/${MB_RH3}" "$(mb_merge_at "${MB_RH3}")")
  diff_merge "${URL}"
}

# (5) The builder's worktree has uncommitted changes: merge leaves it as it is and nudges the builder;
# the new head is red, so merge refuses after the nudge.
fx_merge_base_nudged() {
  diff_merge_project; mb_real; checks "${FX}/${MB_RH3}.checks" "$(run test completed failure)"
  echo edit >> "${MB_WT}/pr.txt"; mb_builder
  FX_CALLS=("$(mb_put "${MB_RH1}")" "herdr agent prompt w:s")
  diff_merge "${URL}"
}

# (6) As (5), but merge runs outside herdr, so its tell to the builder fails: merge prints the warning
# line and goes on to its refusal of the red new head.
fx_merge_base_tell_fails() {
  diff_merge_project; mb_real; checks "${FX}/${MB_RH3}.checks" "$(run test completed failure)"
  echo edit >> "${MB_WT}/pr.txt"
  FX_CALLS=("$(mb_put "${MB_RH1}")")
  diff_merge "${URL}"
}

# (7) The PR's new head has the right parents but a builder committed it, not GitHub (web-flow): it is
# refused as `base merge unchecked:`, for a review of the new head.
fx_merge_base_unchecked() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh
  printf '{"committer":{"login":"builder"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "${H1}" "${MB_B}" > "${FX}/commit.${MB_H3}"
  FX_CALLS=("$(mb_put "${H1}")" "gh api repos/o/r/commits/${MB_H3}")
  diff_merge "${URL}"
}

# (8) The update-branch request fails with a 502, no 422: merge refuses, saying it brings main in itself
# on its next run, and reads no head.
fx_merge_base_update_fails() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh; touch "${FX}/update.fail"
  FX_CALLS=("$(mb_put "${H1}")")
  diff_merge "${URL}"
}

# (9) The new head is red: merge refuses as `base merged, red:`, telling the builder to pull first.
fx_merge_base_red() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh; checks "${FX}/${MB_H3}.checks" "$(run test completed failure)"
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_wait_read "${MB_H3}")")
  diff_merge "${URL}"
}

# (10) The new head's pull_request workflow has no run when its wait ends, while main moved again (it
# gained that workflow): no refusal, a second round merges main in again, and that head merges.
fx_merge_base_second_round() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh; mb_no_run "${MB_H3}"
  mb_moves "${MB_H3}" "${MB_H4}" "${MB_B2}" .github/workflows/ci.yml
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_put "${MB_H3}")" "$(mb_merge_at "${MB_H4}")")
  diff_merge "${URL}"
}

# (11) The PR merged elsewhere while merge waited on the new head's CI, under merge_admin = on (the plain
# case is diff_fixtures_merge.sh's fx_merge_elsewhere): base_pr_now reads MERGED, and merge says so,
# makes no pr merge and no --admin check, and reconciles.
fx_merge_base_landed_admin() {
  diff_merge_project "merge_admin = on"; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh
  echo '{"ahead_by":1,"files":[{"filename":"bin/pr.sh","status":"modified"}]}' > "${FX}/behind.${MB_H3}"
  echo "echo MERGED > '${FX}/state'" > "${FX}/on-checks.${MB_H3}"
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_wait_read "${MB_H3}")" "gh pr view 7 --repo o/r --json headRefOid")
  diff_merge "${URL}"
}

# (12) The PR's head moved (a push) while merge waited on GitHub's merge: `base merged, head moved:`.
fx_merge_base_head_moved() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh; echo "${MB_H5}" > "${FX}/move-head.${MB_H3}"
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_wait_read "${MB_H3}")" "gh pr view 7 --repo o/r --json headRefOid")
  diff_merge "${URL}"
}

# (13) main moves on every round: after MERGE_BASE_ROUNDS (3) rounds merge refuses as `base merged, still
# moving:`, naming the last new head, and merges nothing.
fx_merge_base_rounds() {
  diff_merge_project; mb_moves "${H1}" "${MB_H3}" "${MB_B}" bin/x.sh; mb_moves "${MB_H3}" "${MB_H4}" "${MB_B2}" bin/y.sh
  mb_moves "${MB_H4}" "${MB_H5}" "${MB_B3}" bin/z.sh
  echo '{"ahead_by":1,"files":[{"filename":"bin/w.sh","status":"modified"}]}' > "${FX}/behind.${MB_H5}"
  FX_CALLS=("$(mb_put "${H1}")" "$(mb_put "${MB_H3}")" "$(mb_put "${MB_H4}")" "gh api repos/o/r/compare/${MB_H5}...main")
  diff_merge "${URL}"
}
