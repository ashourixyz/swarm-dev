# shellcheck shell=bash
# diff_fixtures_costs_diff.sh — tests/diff_run.sh's fixtures for the binary's _costs-diff entry
# (cmd/swarm/costs_diff.go), which bash's costs_diff (bin/lib/board.sh) runs for merge's costs: hold on a
# --board or --lead PR. fx_costs_diff_body runs the rule alone, on the diffs costs_diff_case records, for
# tests/nopy_test.sh. A tree with the entry's marker (bin/ported/_costs-diff) runs its binary straight,
# never through swarm.sh, whose own start runs awk; the entry needs no frame. An older tree runs its own
# costs_diff, the awk function's lines out of that tree's bin/lib/board.sh, so the two are compared on
# each diff. fx_costs_diff_board and fx_costs_diff_fails run merge --board on diff_fixtures_merge.sh's
# project: the hold itself, and a run whose _costs-diff fails.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# COSTS_DIFF_DONE: the line the body prints once every path is the recorded one, its FX_EXPECT.
COSTS_DIFF_DONE="costs diff body: done"

# costs_diff_case <name> <path> <line>... — record a diff, its lines given, as ${ROOT}/diffs/<name>.diff,
# and the path costs_diff's awk printed for it, empty for none, as <name>.want.
costs_diff_case() {
  printf '%s\n' "${@:3}" > "${ROOT}/diffs/$1.diff"
  printf '%s\n' "$2" > "${ROOT}/diffs/$1.want"
}

# costs_diff_cases — a case for each rule costs_diff reads a diff by.
costs_diff_cases() {
  local s=docs/stories/s.md t=docs/stories/t.md head
  head=("diff --git a/${s} b/${s}" "--- a/${s}" "+++ b/${s}")
  mkdir -p "${ROOT}/diffs"
  costs_diff_case added "${s}" "${head[@]}" "@@ -1,2 +1,3 @@" " ---" " kind: code" "+costs: money"
  costs_diff_case removed "${s}" "${head[@]}" "@@ -1,3 +1,2 @@" " ---" " kind: code" "-costs: money"
  costs_diff_case capitals "${s}" "${head[@]}" "@@ -1,1 +1,2 @@" " ---" "+Costs: Money"
  costs_diff_case list-item "${s}" "${head[@]}" "@@ -1,3 +1,4 @@" " ---" " costs:" "   - aws" "+  - gcp"
  costs_diff_case hunk-header "${s}" "${head[@]}" "@@ -8,2 +8,3 @@ costs:" "   - aws" "   - gcp" "+  - azure"
  costs_diff_case comment "${s}" "${head[@]}" "@@ -1,2 +1,3 @@" " costs:" " # who pays" " " "+  - aws"
  costs_diff_case comment-only "" "${head[@]}" "@@ -1,2 +1,3 @@" " costs:" "+  # who pays" "   - aws"
  costs_diff_case new-file "${s}" "${head[0]}" "new file mode 100644" "--- /dev/null" "+++ b/${s}" "@@ -0,0 +1,2 @@" "+---" "+costs: money"
  costs_diff_case deleted-file "${s}" "${head[0]}" "deleted file mode 100644" "--- a/${s}" "+++ /dev/null" "@@ -1,2 +0,0 @@" "----" "-costs: money"
  costs_diff_case second-file "${t}" "${head[@]}" "@@ -1,2 +1,2 @@" " costs: none" "-title: a" "+title: b" \
    "diff --git a/${t} b/${t}" "--- a/${t}" "+++ b/${t}" "@@ -1,2 +1,2 @@" " ---" "-costs: none" "+costs: money"
  costs_diff_case no-match "" "${head[@]}" "@@ -1,3 +1,3 @@" " ---" " costs: money" "-title: a" "+title: b"
}

# COSTS_DIFF_CHECK: the body's check, as bash -c's program after a costs_diff_path function that reads a
# diff on stdin. Its words are COSTS_DIFF_DONE and the folder of the cases. It prints `<case>: <path>` for
# each whose path is the recorded one, from a run that exits 0, then COSTS_DIFF_DONE; else it says which
# case failed on stderr and exits 1.
# shellcheck disable=SC2016 # the program's own $1, $2 and names
COSTS_DIFF_CHECK='for f in "$2"/*.diff; do
  name="${f##*/}"; name="${name%.diff}"
  got="$(costs_diff_path < "${f}")" || { echo "${name}: the run failed" >&2; exit 1; }
  want="$(< "${f%.diff}.want")"
  [[ "${got}" == "${want}" ]] || { echo "${name}: got ${got:-no path}, not ${want:-no path}" >&2; exit 1; }
  echo "${name}: ${got:-no path}"
done
echo "$1"'

# Each recorded diff, through the tree's binary, or its awk costs_diff on an older tree.
fx_costs_diff_body() {
  local fn
  costs_diff_cases
  FX_CALLS=(); FX_EXPECT="${COSTS_DIFF_DONE}"
  if [[ -f "${TREE}/bin/ported/_costs-diff" ]]; then
    FX_ENV=("COSTS_DIFF_BIN=$(config_bin)")
    # shellcheck disable=SC2016 # the program expands COSTS_DIFF_BIN
    fn='costs_diff_path() { "${COSTS_DIFF_BIN}" _costs-diff; }'
  else
    fn="$(sed -n '/^costs_diff() {$/,/^}/p' "${TREE}/bin/lib/board.sh")"
    [[ -n "${fn}" ]] || { echo "costs diff body: no awk costs_diff() in ${TREE}/bin/lib/board.sh" >&2; return 1; }
    fn="${fn/#costs_diff/costs_diff_path}"
  fi
  FX_CMD=(bash -c "${fn}"$'\n'"${COSTS_DIFF_CHECK}" _ "${COSTS_DIFF_DONE}" "${ROOT}/diffs")
}

# costs_diff_board — diff_fixtures_merge.sh's project with no story s, and a board PR whose diff turns
# story t's costs: money to none.
costs_diff_board() {
  diff_merge_project; rm "${S}"
  printf '%s\n' "diff --git a/docs/stories/t.md b/docs/stories/t.md" "--- a/docs/stories/t.md" "+++ b/docs/stories/t.md" \
    "@@ -2,2 +2,2 @@" " status: review" "-costs: money" "+costs: none" > "${FX}/diff"
}

# The hold: merge --board refuses that PR for the user, naming t's file, with no pr merge.
fx_costs_diff_board() { costs_diff_board; diff_merge --board "${URL}"; }

# The same PR with a binary whose _costs-diff fails, as a crash would: merge must stop, not read no path as
# no costs: change and merge it. The command prints its line only when merge failed and made no pr merge. It
# hides merge's own output and drops its events.tsv and its claim on the PR (merge-waiters), as a tree
# whose costs_diff is awk never runs the entry: there merge holds the PR as above, logs it and frees the claim.
fx_costs_diff_fails() {
  local bin
  costs_diff_board
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" != _costs-diff ] || exit 1\nexec "%s" "$@"\n' "${bin}" > "${ROOT}/costs-diff-fails"
  chmod +x "${ROOT}/costs-diff-fails"
  FX_ENV+=("SWARMDEV_BIN=${ROOT}/costs-diff-fails")
  # shellcheck disable=SC2016 # the inner bash expands $1 to $3
  FX_CMD=(bash -c 'rc=0; bash "$1" merge --board "$2" > /dev/null 2>&1 || rc=$?
    rm -rf .swarm/events.tsv .swarm/merge-waiters
    [[ ${rc} -ne 0 ]] || { echo "merge exited 0" >&2; exit 1; }
    ! grep "^pr merge" "$3" >&2 || exit 1
    echo "costs diff fails: merge stopped, and merged nothing"' _ "${TREE}/bin/swarm.sh" "${URL}" "${ROOT}/gh.log")
}
