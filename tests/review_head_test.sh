#!/usr/bin/env bash
# review_head_test.sh — swarm.sh merge --head <reviewed> on a PR whose new head only merges the base in,
# through a merge git could not make on its own (its remerge-diff is not empty). When the PR's own diff,
# git diff-tree -r from each head's merge base with the base, is the same on both heads, the review
# carries (base_merges_only, _review-carry): merge prints `review carried: <old> -> <new> (base merged
# only)` and merges the new head. A merge-in that changes one of the PR's own lines is refused for a new
# review, as before. On merge_fixture.sh, with a real origin: o/r's clone ${ROOT}/r beside the project,
# whose origin is the bare ${ROOT}/o/r.git, where W, a work repo, pushes main and each case's
# refs/pull/7/head.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null || true; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# No user or system git config, for W and for swarm.sh alike: no signing, and git's own merge settings.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

OR="${ROOT}/o/r.git"; W="${ROOT}/w"
wg() { git -c user.name=t -c user.email=t@t "$@"; }
# wput <file> <line>... — W's <file> holds the lines, committed on the branch checked out; prints the commit.
wput() { mkdir -p "$(dirname "${W}/$1")"; printf '%s\n' "${@:2}" > "${W}/$1"; wg -C "${W}" add -A; wg -C "${W}" commit -qm "$1"; wg -C "${W}" rev-parse HEAD; }
# branch <name> [<start>] — check out a new branch <name> at <start>, main by default.
branch() { wg -C "${W}" checkout -q -b "$1" "${2:-main}"; }
# conflicted <branch> — on <branch>, start a merge of main and leave it uncommitted, conflicts and all.
conflicted() { wg -C "${W}" checkout -q "$1"; wg -C "${W}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true; }
# resolved — commit the merge in progress as the work tree now has it; prints the merge.
resolved() { wg -C "${W}" add -A; wg -C "${W}" commit -q --no-edit; wg -C "${W}" rev-parse HEAD; }
# pr_head <commit> — PR 7's head is <commit>: green, pushed to o/r's refs/pull/7/head, and gh lists W's
# main..<commit> as the PR's commits, each with its parents.
pr_head() {
  local c ps sep="" json="["
  wg -C "${W}" push -q -f "${OR}" "$1:refs/pull/7/head"
  echo "$1" > "${FX}/head"; checks "${FX}/$1.checks" "$(run test completed success)"; statuses "${FX}/$1.status"
  for c in $(wg -C "${W}" rev-list --reverse "main..$1"); do
    ps="$(wg -C "${W}" rev-list --parents -n 1 "${c}" | cut -d' ' -f2- | sed -E 's/([0-9a-f]+)/{"sha":"\1"}/g; s/ /,/g')"
    json+="${sep}{\"sha\":\"${c}\",\"parents\":[${ps}]}"; sep=,
  done
  echo "${json}]" > "${FX}/prcommits"
}
# no_refs <name> — the run left no ref of its fetch in the clone.
no_refs() { is "$1: no refs/swarm/dropped-lines ref left" "" "$(git -C "${ROOT}/r" for-each-ref refs/swarm/dropped-lines)"; }
# remerged <name> <merge> — git's own merge of <merge>'s parents is not <merge>, so the clean-merge rule
# alone would refuse it: the case tests the carry, not the clean merge.
remerged() { check "$1: its remerge-diff is not empty" test -n "$(wg -C "${W}" show --remerge-diff --format= "$2")"; }

wg init -q -b main "${W}"; mkdir -p "${ROOT}/o"; wg init -q --bare "${OR}"
wput f one two three four five > /dev/null; wput d1/a a > /dev/null
wg -C "${W}" push -q "${OR}" main; wg clone -q "${OR}" "${ROOT}/r"

# r adds d1/new; main then renames d1 to d2, so git's merge stops on a conflict (file location) and
# suggests d2/new. The merge keeps d1/new where the PR put it: the PR's own diff is the same.
branch r; REV_R="$(wput d1/new n)"
wg -C "${W}" checkout -q main; wg -C "${W}" mv d1 d2; wg -C "${W}" commit -qm "d1 to d2"
# f's three becomes three-main on main, for the line case below.
wput f one two three-main four five > /dev/null; wg -C "${W}" push -q "${OR}" main
conflicted r; mkdir -p "${W}/d1"; echo n > "${W}/d1/new"; rm -f "${W}/d2/new"; R="$(resolved)"
remerged "a merge that keeps the PR's file where it was" "${R}"
fresh; pr_head "${R}"; merge --head "${REV_R}" "${URL}"
name="a merge of the base that leaves the PR's own diff as it was"
is "${name}: exits 0" 0 "${rc}"
check "${name}: gh pr merge pinned to the new head" grep -q -- "^pr merge 7 .*--match-head-commit ${R}" "${ROOT}/gh.log"
check "${name}: says the review carried, naming both heads" said "review carried: ${REV_R:0:7} -> ${R:0:7} (base merged only)"
check "${name}: says no accepted: line" bash -c "! grep -q 'accepted:' '${ROOT}/out'"
no_refs "${name}"

# l replaces f's three with three-pr; main has three-main. The merge resolves the conflict as
# three-pr2, a change to the PR's own line: a new review.
branch l "${REV_R}~1"; REV_L="$(wput f one two three-pr four five)"
conflicted l; printf '%s\n' one two three-pr2 four five > "${W}/f"; L="$(resolved)"
remerged "a merge that changes the PR's own line" "${L}"
fresh; pr_head "${L}"; merge --head "${REV_L}" "${URL}"
name="a merge of the base that changes one of the PR's own lines"
refused "${name}" "merge: the head of ${URL} is ${L:0:7}, not ${REV_L:0:7}, and merge ${L:0:7} is not git's own merge of its parents: its remerge-diff is not empty (a resolved conflict, a dropped line or an edit), and the PR's own diff is not the same: its change to f is not the same: review the new head"
check "${name}: no review carried" bash -c "! grep -q 'review carried' '${ROOT}/out'"
no_refs "${name}"

# k adds d1/k; the merge keeps it and the PR's file as they were, and also adds a file of its own: a
# path the PR's diff did not have, so a new review.
branch k "${REV_R}~1"; REV_K="$(wput d1/k k)"
conflicted k; mkdir -p "${W}/d1"; echo k > "${W}/d1/k"; rm -f "${W}/d2/k"; echo e > "${W}/extra"; K="$(resolved)"
remerged "a merge that adds a file" "${K}"
fresh; pr_head "${K}"; merge --head "${REV_K}" "${URL}"
refused "a merge of the base that adds a file of its own" "and the PR's own diff is not the same: it now changes extra: review the new head"

finish review-head
