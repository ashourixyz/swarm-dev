# shellcheck shell=bash
# diff_fixtures_reconcile_body.sh — tests/diff_run.sh's body fixture for swarm.sh reconcile: the binary's
# reconcile (cmd/swarm/reconcile.go) alone, with diff_fixtures_reconcile.sh's project and gh stub. A tree with
# bin/ported/reconcile runs its binary straight, with the frame its swarm.sh hands it (oc_frame,
# diff_fixtures_outcomes_cmd.sh) and the tree's gh shim first on PATH; an older tree runs `swarm.sh reconcile`,
# the bash. The red-mains read still runs bin/swarm.sh, so tests/nopy_list.txt gets this fixture's line once
# that read is the binary's own. It has a file of its own, so a change to it runs no other reconcile fixture
# against the stage's tag (scripts/tag-run.sh). diff_run.sh sources it by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# Story c has two PRs, read in one batch: #2 merged and #1 closed unmerged, with no one named as its closer. So c
# goes back to ready and nothing merged, and the run reaches no pull, restack or waiter.
fx_reconcile_body() {
  local line
  rcn_project c
  rcn_review stories c "${RCN_URL}/1" "${RCN_URL}/2"
  rcn_graphql r '"p1":{"state":"CLOSED"},"p2":{"state":"MERGED"}'
  rcn_answer repos.o.r.issues.1 '{"closed_by":null}'
  FX_EXPECT="back to ready: c (closed without merging: ${RCN_URL}/1)"
  FX_CALLS=("gh api graphql" "gh api repos/o/r/issues/1")
  [[ -f "${TREE}/bin/ported/reconcile" ]] || return 0
  oc_frame "${ROOT}/reconcile-frame.env" reconcile
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/reconcile-frame.env"
  rm -f "${ROOT}/reconcile-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "$2" reconcile' _ "${TREE}/bin/gh-shim" "$(moved_bin)")
}
