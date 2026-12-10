#!/usr/bin/env bash
# merge_base_moved_test.sh — swarm.sh merge runs no pr merge of the head of a story PR, green on its head, whose
# base gained a commit changing a path off the board after the head's CI ran (compare <head>...<base>):
# it merges the base into the PR's branch, says base merged:, and merges the new head once it is green
# (merge_base_update_test.sh and merge_base_update_wait_test.sh have the rest of that). A board-only
# gain, an up-to-date head and a base with a merge queue merge the head as it is. A
# transient compare error is read again; any other, and a board repo it cannot read, refuse naming it.
# A conflict GitHub will not merge in that is only in append-only list files, where both sides only
# added rows, merge resolves itself, keeping both sides in a signed commit; any other conflict goes to
# the builder, as before (the cases at the end, on a real origin).
# On merge_fixture.sh, whose stub serves that compare from ${FX}/behind (nothing behind without one).
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# No user or system git config, for W and for swarm.sh alike: no signing but the stub's, and git's own
# merge settings.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"
# Merging the base in waits for the new head's CI, whose first read also reads its workflows: 60 s for it.
# shellcheck disable=SC2034 # merge_fixture.sh's merge reads it
MERGE_CI=60

# gained <n> <path>... — the base has <n> commits the head lacks, changing <path>s.
gained() {
  local n="$1" p l=""; shift
  for p in "$@"; do l+="${l:+,}{\"filename\":\"${p}\",\"status\":\"modified\"}"; done
  echo "{\"ahead_by\":${n},\"files\":[${l}]}" > "${FX}/behind"
}
compared() { grep -qxF "api repos/$1/compare/$2...main" "${ROOT}/gh.log"; }
not_compared() { ! grep -qF "/compare/${H1}...main" "${ROOT}/gh.log"; }
H3=3333333333333333333333333333333333333333; B=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
# updates [head] — GitHub merges main, at ${B}, into the PR's branch at [head] (${H1}), as web-flow with its
# signature verified: its head becomes ${H3}, which has a green check and is up to date with main.
updates() {
  echo '{"message":"Updating pull request branch."}' > "${FX}/update"; echo "${H3}" > "${FX}/update-head"
  echo '{"ahead_by":0,"files":[]}' > "${FX}/behind.${H3}"
  checks "${FX}/${H3}.checks" "$(run test completed success)"; statuses "${FX}/${H3}.status"
  printf '{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "${1:-${H1}}" "${B}" > "${FX}/commit.${H3}"
  printf '{"commit":{"sha":"%s"}}\n' "${B}" > "${FX}/basehead"
  # What the merge changes is what main brings.
  local x='{"files":[{"filename":"bin/x.sh","status":"modified","sha":"b1","patch":"@@ -1 +1 @@\n-a\n+b"}]}'
  echo "${x}" > "${FX}/compare.${1:-${H1}}...${H3}"; echo "${x}" > "${FX}/compare.${1:-${H1}}...${B}"
  # The PR's own change, which the merge leaves alone.
  echo '{"files":[{"filename":"bin/pr.sh","status":"modified","sha":"p1"}]}' > "${FX}/compare.${B}...${1:-${H1}}"
}
updated() { grep -qxF "api -X PUT -f expected_head_sha=${H1} repos/$1/pulls/7/update-branch" "${ROOT}/gh.log"; }
MOVED="base merged: ${URL} is now 3333333 (1111111 with main merged in); waiting up to 60s for its CI"
# merged_in <name> [text] — the last merge said main merged in (${MOVED}, or [text]), and merged ${H3},
# never the head it was asked to merge.
merged_in() {
  is "$1: exits 0" 0 "${rc}"
  check "$1: says ${2:-${MOVED}}" said "${2:-${MOVED}}"
  is "$1: merges the new head, not the old" "yes|no" \
    "$(grep -qF -- "--match-head-commit ${H3}" "${ROOT}/gh.log" && echo yes || echo no)|$(grep -qF -- "--match-head-commit ${H1}" "${ROOT}/gh.log" && echo yes || echo no)"
}

# --- The base gained code after the head's CI ran: merge merges the base in, and merges the new head, not the old.
fresh; gained 1 bin/x.sh; updates; merge "${URL}"
merged_in "the base gained bin/x.sh"
check "the base gained bin/x.sh: compares the head with the base" compared o/r "${H1}"
check "the base gained bin/x.sh: asks GitHub to merge main in, pinned to the head" updated o/r
check "the base gained bin/x.sh: logs base-merged" logged "^merge s base-merged ${H3} from ${H1}$"
fresh; gained 2 docs/stories/t.md bin/x.sh; updates; merge "${URL}"
merged_in "the base gained a board file and bin/x.sh"
fresh; echo '{"ahead_by":1,"files":[{"filename":"docs/stories/t.md","previous_filename":"bin/x.sh","status":"renamed"}]}' > "${FX}/behind"
updates; merge "${URL}"; merged_in "the base renamed bin/x.sh onto the board"

# --- Board-only commits run no tests: they do not count, in the board's own repo.
fresh; gained 1 docs/stories/t.md docs/epics/e.md; merge "${URL}"
is "the base gained only board files: exits 0" 0 "${rc}"
check "the base gained only board files: merges" merged
# gh's hint on stderr beside the repo's name is no part of the JSON merge parses (rent: with 2>&1 it is read
# as a repo gh could not name, and the merge is refused).
fresh; gained 1 docs/stories/t.md docs/epics/e.md; echo "hint: gh is running under an agent" > "${FX}/origin.hint"; merge "${URL}"
is "the base gained only board files, gh's hint beside the repo's name: exits 0" 0 "${rc}"
check "the base gained only board files, gh's hint beside the repo's name: merges" merged
fresh; gained 1 docs/stories/README.md; updates; merge "${URL}"
merged_in "a board README counts as code: a test may check it"
fresh; gained 1 docs/stories.md; updates; merge "${URL}"
merged_in "a file beside the board's folders is not on it"
# retros/*.md is a glob: a retro file is on the board, a script beside it is code.
fresh; gained 1 docs/retros/v1.0.0.md; merge "${URL}"
is "the base gained only a retro file: exits 0" 0 "${rc}"
check "the base gained only a retro file: merges" merged
fresh; gained 1 docs/retros/x.sh; updates; merge "${URL}"
merged_in "a script beside the retro files is code"
OTHER=https://github.com/o/other/pull/7
fresh; item s "status: review" "prs: ${OTHER}"; gained 1 docs/stories/t.md; updates; merge "${OTHER}"
merged_in "a PR in another repo: its stories/ file is code" "base merged: ${OTHER} is now 3333333 (1111111 with main merged in)"
check "a PR in another repo: compares in that repo" compared o/other "${H1}"
check "a PR in another repo: merges main in in that repo" updated o/other
# The board's repo cannot be read: the failed read is named, with gh's own line, not called code on the
# base, and the refusal says to merge the base in, and why: merge cannot go ahead without it.
NEED="merge cannot go ahead until the head has main in it, and then nothing is left to check"
NOREPO="GraphQL: Could not resolve to a Repository with the name 'o/r'. (repository)"
fresh; gained 1 docs/stories/t.md; echo "${NOREPO}" > "${FX}/origin.fail"; merge "${URL}"
refused "board files only, gh cannot read the board's repo" \
  "cannot tell whether main moved past 1111111's CI: its 1 commits change only board paths, and gh repo view failed (${NOREPO}): ${NEED}: merge origin/main in, push, and merge the new head"
fresh; gained 1 docs/stories/t.md; echo 'not json' > "${FX}/origin"; merge "${URL}"
refused "board files only, gh names no repo" "and gh repo view named no GitHub repo: ${NEED}: merge origin/main in, push, and merge the new head"
fresh; gained 1 docs/stories/t.md; git -C "${P}" remote remove origin; merge "${URL}"; git -C "${P}" remote add origin "${ROOT}/origin.git"
refused "board files only, the board's repo has no origin" \
  "its 1 commits change only board paths, and ${P}, the board's repo, has no origin: ${NEED}: merge origin/main in, push, and merge the new head"

# --- A head up to date with the base merges.
fresh; merge "${URL}"
is "up to date: exits 0" 0 "${rc}"
check "up to date: compares the head with the base, then merges" compared o/r "${H1}"
check "up to date: merges" merged

# --- A compare it cannot read, or one that may be cut short, refuses and names it.
fresh; touch "${FX}/behind.fail"; merge "${URL}"
refused "a failed compare" "cannot tell whether main moved past 1111111's CI: gh api repos/o/r/compare/${H1}...main: gh: HTTP 502"
reads() { grep -c "/compare/${H1}...main" "${ROOT}/gh.log" || true; }
is "a failed compare: a 502 is transient, so it is read three times" 3 "$(reads)"
# One blip is read again, and the second read decides.
fresh; gained 1 bin/x.sh; updates; touch "${FX}/behind.1.fail"; merge "${URL}"
merged_in "a 502 on the first compare, code on the second"
fresh; echo '{"ahead_by":0,"files":[]}' > "${FX}/behind"; touch "${FX}/behind.1.fail"; merge "${URL}"
is "a 502 on the first compare, up to date on the second: merges after two reads" "0|yes|2" "${rc}|$(merged && echo yes)|$(reads)"
# A 404 is no blip: one read, then a refusal naming it.
fresh; echo "Not Found" > "${FX}/behind.404"; merge "${URL}"
refused "a 404 on the compare" "cannot tell whether main moved past 1111111's CI: gh api repos/o/r/compare/${H1}...main: gh: Not Found (HTTP 404)"
is "a 404 on the compare: read once" 1 "$(reads)"
# A read that hangs is cut at the wait, and merge refuses naming it.
fresh; touch "${FX}/behind.hang"; merge SWARM_BASE_MOVED_WAIT=2 "${URL}"
refused "a compare that hangs" "cannot tell whether main moved past 1111111's CI: the compare took over 2s"
fresh; gained 1 docs/stories/t.md; touch "${FX}/origin.hang"; merge SWARM_BASE_MOVED_WAIT=2 "${URL}"
refused "board files only, a board repo read that hangs" "and gh did not say within 2s which GitHub repo the board's origin is: ${NEED}: merge origin/main in, push, and merge the new head"
fresh; echo '{"status":"ahead"}' > "${FX}/behind"; merge "${URL}"
refused "a compare with no ahead_by" "cannot tell whether main moved past 1111111's CI: unreadable compare"
# many <n> <prefix> — <n> paths, <prefix>1.md to <prefix><n>.md.
many() { local i; for ((i = 1; i <= $1; i++)); do echo "$2${i}.md"; done; }
# 300 board files: GitHub may have cut the list short, so a file off the board may be missing from it.
fresh; read -ra fs <<< "$(many 300 docs/stories/f | paste -sd' ' -)"; gained 1 "${fs[@]}"; merge "${URL}"
refused "a compare listing 300 board files" "lists 300 files, so it may be cut short: ${NEED}: merge origin/main in, push, and merge the new head"
fresh; gained 1; merge "${URL}"
refused "a compare listing no file for its commits" "the compare of 1111111 with main lists no file for 1 commit(s): ${NEED}: merge origin/main in, push, and merge the new head"
fresh; read -ra fs <<< "$(many 299 docs/stories/f | paste -sd' ' -)"; gained 1 "${fs[@]}"; merge "${URL}"
is "a compare listing 299 board files: exits 0" 0 "${rc}"

# --- A merge queue tests the combination: no compare is read.
fresh; gained 1 bin/x.sh; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
printf '{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"MERGED","headRefOid":"%s","isInMergeQueue":false,"autoMergeRequest":null,"mergeCommit":{"oid":"%s"},"mergeQueueEntry":null,"timelineItems":{"nodes":[]}}}}}\n' \
  "${H1}" "${M}" > "${FX}/queue"
merge "${URL}"
is "a merge queue: exits 0" 0 "${rc}"
check "a merge queue: enqueued" grep -qxF "pr merge 7 --repo o/r --auto --match-head-commit ${H1}" "${ROOT}/gh.log"
check "a merge queue: no compare read" not_compared
# --board and --release never read it.
fresh; rm "${S}"; gained 1 bin/x.sh; merge --board "${URL}"
is "--board: exits 0" 0 "${rc}"
check "--board: no compare read" not_compared

# --- v0.28.0: PR A and PR B are each green on the old base. A merges and changes bin/a.sh; B's head is
# then not merged: merge merges main into it, and that new head merges. B's PR reads open while A's reconcile runs.
URL_B=https://github.com/o/r/pull/8
fresh; item b "status: review" "prs: ${URL_B}"; echo OPEN > "${FX}/state.8"
echo "echo '{\"ahead_by\":1,\"files\":[{\"filename\":\"bin/a.sh\",\"status\":\"modified\"}]}' > '${FX}/behind'" > "${FX}/on-merge"
merge "${URL}"
is "v0.28.0: A merges" "0|yes" "${rc}|$(merged && echo yes)"
# B's PR reads open from here on, as the fixture's one PR state.
rm "${FX}/state.8"; echo OPEN > "${FX}/state"; echo null > "${FX}/mergecommit"; : > "${ROOT}/gh.log"; echo "${H2}" > "${FX}/head"
checks "${FX}/${H2}.checks" "$(run test completed success)"; statuses "${FX}/${H2}.status"
updates "${H2}"; merge "${URL_B}"
check "v0.28.0: main is merged into B" said "base merged: ${URL_B} is now 3333333 (2222222 with main merged in)"
check "v0.28.0: B compared its head with the base" compared o/r "${H2}"
check "v0.28.0: B's branch had main merged in at its head" grep -qxF "api -X PUT -f expected_head_sha=${H2} repos/o/r/pulls/8/update-branch" "${ROOT}/gh.log"
is "v0.28.0: B's new head, with main merged in, merges, and B's old head does not" "0|8 ${H3}|no" \
  "${rc}|$(sed -n 's/^pr merge \([0-9]*\) .*--match-head-commit \([0-9a-f]*\)$/\1 \2/p' "${ROOT}/gh.log")|$(grep -qF -- "--match-head-commit ${H2}" "${ROOT}/gh.log" && echo yes || echo no)"

# --- The board's paths, as merge reads them live (board_paths, board_rel saying where the board is),
# judge what the base gained: retros/*.md is a glob, so a retro file is on the board's paths and a script
# beside it is not; Board.base is that file alone, not Board.base.py; and a board folder named with a *
# stays literal. Each path is driven through swarm.sh merge on a base that gained it alone, the board at
# the root (board_dir = .) and at notes*/, story s moved there: a path on the board merges the head as it
# is, and one off it merges the base in first.
# board_gained <board_dir> <rel> <path> <True|False> — that merge, checked.
board_gained() {
  local name="board ${3} (board at '${2}')"
  fresh "board_dir = $1"; mkdir -p "${P}/$2stories"; mv "${S}" "${P}/$2stories/s.md"; gained 1 "$3"
  if [[ "$4" == True ]]; then
    merge "${URL}"
    is "${name}: on the board, exits 0" 0 "${rc}"
    check "${name}: on the board, merges the head as it is" merged
    check "${name}: on the board, merges no base in" not_said "base merged:"
  else
    updates; merge "${URL}"; merged_in "${name}: off the board"
  fi
  rm -rf "${P}/$2stories"
}
not_said() { ! said "$1"; }
for c in "retros/v1.0.0.md True" "retros/x.sh False" "Board.base.py False" "Board.base True" "stories/a.md True"; do
  read -r path want <<< "${c}"; board_gained . "" "${path}" "${want}"
done
for c in "notes*/retros/v1.0.0.md True" "notes-x/retros/v1.0.0.md False" "notes-other/Board.base False" \
  "notes*/Board.base True" "notes*/retros/x.sh False"; do
  read -r path want <<< "${c}"; board_gained 'notes*' 'notes*/' "${path}" "${want}"
done

# merge.sh's on_board_paths on the same paths, called directly.
# sh_on <board rel> <path>... — <path>=True or <path>=False for each, as on_board_paths judges it.
sh_on() {
  BOARD_IN_REPO=1 REL="$1" bash -c 'board_rel() { printf %s "${REL}"; }; . "$1/bin/lib/merge.sh"; shift; out=()
    for p in "$@"; do if on_board_paths "${p}"; then out+=("${p}=True"); else out+=("${p}=False"); fi; done; echo "${out[*]}"' _ "${REPO}" "${@:2}"
}
WANT="retros/v1.0.0.md=True retros/x.sh=False Board.base.py=False Board.base=True stories/a.md=True"
is "sh_on, a board at the root: a retro file is on the board's paths; a script beside it and Board.base.py are not" \
  "${WANT}" "$(sh_on "" retros/v1.0.0.md retros/x.sh Board.base.py Board.base stories/a.md)"
is "sh_on, a board folder named notes*: its * is literal, and only the retro glob's * matches" \
  "notes*/retros/v1.0.0.md=True notes-x/retros/v1.0.0.md=False notes-other/Board.base=False notes*/Board.base=True notes*/retros/x.sh=False" \
  "$(sh_on 'notes*/' 'notes*/retros/v1.0.0.md' notes-x/retros/v1.0.0.md notes-other/Board.base 'notes*/Board.base' 'notes*/retros/x.sh')"

# --- A conflict GitHub will not merge in (its update-branch answers 422 at the head), on a real origin:
# o/r's clone ${ROOT}/r beside the project (repos_dir is the project's parent), whose bare origin
# ${ROOT}/o/r.git takes W's pushes. Its post-receive hook does what GitHub does when story/s moves: the
# stub's PR head and refs/pull/7/head follow it, with green checks, no pull_request workflow, gh's list
# of the PR's commits, and for a merge an up-to-date compare with main. The clone signs with a stub gpg,
# which logs each call and fails while ${ROOT}/sign/fail is there.
OR="${ROOT}/o/r.git"; W="${ROOT}/w"; SIGN="${ROOT}/sign"; LIST=docs/port/swarm-names.tsv
wg() { git -c user.name=t -c user.email=t@t "$@"; }
# wput <file> <line>... — W's <file> holds the lines, committed on the branch checked out; prints the commit.
wput() { mkdir -p "$(dirname "${W}/$1")"; printf '%s\n' "${@:2}" > "${W}/$1"; wg -C "${W}" add -A; wg -C "${W}" commit -qm "$1"; wg -C "${W}" rev-parse HEAD; }
row() { printf '%s\t%s' "$1" "$2"; }
wg init -q -b main "${W}"; mkdir -p "${ROOT}/o" "${SIGN}"; wg init -q --bare "${OR}"
wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" > /dev/null
wput bin/x.sh x > /dev/null; B0="$(wput bin/y.sh y)"
# pr1 adds two rows; pr2 changes SWARM_B's row and adds one; pr3 adds a row, and a line to bin/y.sh.
wg -C "${W}" checkout -q -b pr1 "${B0}"; P1="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_P2 bin/p2.sh)")"
wg -C "${W}" checkout -q -b pr2 "${B0}"; P2="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b2.sh)" "$(row SWARM_P1 bin/p1.sh)")"
wg -C "${W}" checkout -q -b pr3 "${B0}"; wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" > /dev/null
P3="$(wput bin/y.sh y y-pr)"
# main then adds a row of its own and a line to bin/y.sh, and changes bin/x.sh.
wg -C "${W}" checkout -q main; wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_M1 bin/m1.sh)" > /dev/null
wput bin/y.sh y y-main > /dev/null; M1="$(wput bin/x.sh x-main)"; wg -C "${W}" push -q "${OR}" main
wg clone -q "${OR}" "${ROOT}/r"
git -C "${ROOT}/r" config user.name "Swarm Test"; git -C "${ROOT}/r" config user.email swarm@example.com
git -C "${ROOT}/r" config gpg.format openpgp; git -C "${ROOT}/r" config gpg.program "${SIGN}/gpg"
printf '#!/bin/sh\nD="%s"\n' "${SIGN}" > "${SIGN}/gpg"
cat >> "${SIGN}/gpg" <<'GPG'
echo "$*" >> "$D/log"; cat > /dev/null
[ ! -e "$D/fail" ] || { echo "gpg: signing failed: No secret key" >&2; exit 2; }
printf '[GNUPG:] KEY_CONSIDERED STUB 0\n[GNUPG:] SIG_CREATED D 1 8 00 1 STUB\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\nc3R1Yg==\n-----END PGP SIGNATURE-----\n'
GPG
printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${OR}/hooks/post-receive"
cat >> "${OR}/hooks/post-receive" <<'HOOK'
while read -r _ new ref; do
  [ "${ref}" = refs/heads/story/s ] || continue
  git update-ref refs/pull/7/head "${new}"; echo "${new}" > "${FX}/head"
  cp "${FX}/pushed.checks" "${FX}/${new}.checks"; cp "${FX}/pushed.status" "${FX}/${new}.status"; echo '[]' > "${FX}/workflows.${new}"
  [ "$(git rev-list --parents -n 1 "${new}" | wc -w)" -ne 3 ] || echo '{"ahead_by":0,"files":[]}' > "${FX}/behind.${new}"
  json="["; sep=""
  for c in $(git rev-list --reverse "refs/heads/main..${new}"); do
    ps="$(git rev-list --parents -n 1 "${c}" | cut -d' ' -f2- | sed -E 's/([0-9a-f]+)/{"sha":"\1"}/g; s/ /,/g')"
    json="${json}${sep}{\"sha\":\"${c}\",\"parents\":[${ps}]}"; sep=,
  done
  echo "${json}]" > "${FX}/prcommits"
done
HOOK
chmod +x "${SIGN}/gpg" "${OR}/hooks/post-receive"
TRAILER="Co-Authored-By: Test Bot <bot@example.com>"
printf '# Brief\n\nEnd every commit with %s.\n' "${TRAILER}" > "${P}/.claude/swarm/brief.md"
# pr_head <commit> — fresh, and PR 7 at <commit>: o/r's story/s is deleted first, so the push always
# moves it and the hook always runs.
pr_head() {
  fresh; checks "${FX}/pushed.checks" "$(run test completed success)"; statuses "${FX}/pushed.status"
  git -C "${OR}" update-ref -d refs/heads/story/s 2>/dev/null || true
  wg -C "${W}" push -q "${OR}" "$1:refs/heads/story/s"
}
# pr_case <head> — PR 7 at <head> (pr_head), the base gained ${LIST} since its CI, and GitHub answers the
# request to merge main in with a 422, as for a conflict.
pr_case() {
  pr_head "$1"; rm -f "${SIGN}/log" "${SIGN}/fail"
  gained 1 "${LIST}"; echo "merge conflict between base and head" > "${FX}/update.422"
}
# kept <name> <head> <why> — the conflict went to the builder as before: today's refusal, a not resolved:
# line naming <why> before it, origin's story/s still <head>, and no fetched ref left in the clone.
kept() {
  refused "$1" "the base main moved past ${2:0:7}'s CI (1 commits it lacks), and GitHub cannot merge it in, a conflict (HTTP 422: merge conflict between base and head), which only the builder can resolve: merge origin/main in, push, and merge the new head"
  check "$1: says why merge did not resolve it" said "not resolved: ${URL}'s conflict with main: $3"
  is "$1: origin's story/s is still the PR's head" "${2}" "$(git -C "${OR}" rev-parse story/s)"
  is "$1: no fetched ref left in the clone" "" "$(git -C "${ROOT}/r" for-each-ref refs/swarm)"
}

# Only ${LIST} conflicts, and both sides only added rows: merge keeps both, ours then theirs, in a signed
# merge of main with the brief's trailer, pushes it to story/s, waits for its CI and merges it.
pr_case "${P1}"; merge "${URL}"; NEW="$(git -C "${OR}" rev-parse story/s)"
is "list rows on both sides: exits 0" 0 "${rc}"
is "list rows on both sides: one request to merge main in, and the resolved head merged" "1|yes" \
  "$(grep -c '/update-branch' "${ROOT}/gh.log")|$(grep -qF -- "--match-head-commit ${NEW}" "${ROOT}/gh.log" && echo yes)"
is "list rows on both sides: the merge's parents are the PR's head, then main" "${P1} ${M1}" "$(git -C "${OR}" rev-list --parents -n 1 "${NEW}" | cut -d' ' -f2-)"
is "list rows on both sides: the list has the base's rows, then the PR's, then main's" \
  "$(printf '%s\n' "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_P2 bin/p2.sh)" "$(row SWARM_M1 bin/m1.sh)")" \
  "$(git -C "${OR}" show "${NEW}:${LIST}")"
is "list rows on both sides: main's clean change to bin/x.sh is in the merge" x-main "$(git -C "${OR}" show "${NEW}:bin/x.sh")"
check "list rows on both sides: says what it resolved" said \
  "resolved: ${URL}'s conflict with main was only in ${LIST}, where both sides only added lines: merge kept both sides (ours, then theirs) in ${NEW:0:7}, a signed commit it pushed to story/s"
check "list rows on both sides: says base merged" said "base merged: ${URL} is now ${NEW:0:7} (${P1:0:7} with main merged in)"
is "list rows on both sides: logs base-resolved, then base-merged" "merge s base-resolved ${NEW}|merge s base-merged ${NEW} from ${P1}" \
  "$(events | grep -E '^merge s base-(resolved|merged) ' | paste -sd'|' -)"
is "list rows on both sides: the merge is signed, by the clone's signer" "yes|yes" \
  "$(grep -q '^gpgsig ' <<< "$(git -C "${OR}" cat-file commit "${NEW}")" && echo yes)|$(grep -q -- '-bsau' "${SIGN}/log" && echo yes)"
is "list rows on both sides: the message ends with the brief's trailer" "${TRAILER}" "$(git -C "${OR}" log -1 --format=%B "${NEW}" | sed '/^$/d' | tail -n 1)"
is "list rows on both sides: dropped-lines read the resolved head's merges (one scan), leaving no ref" "1|" \
  "$(grep -cF -- '--jq .[].sha' "${ROOT}/gh.log")|$(git -C "${ROOT}/r" for-each-ref refs/swarm)"

# The PR's side changed a base row in the conflict hunk: the builder's, as before.
pr_case "${P2}"; merge "${URL}"
kept "the PR changed a base row" "${P2}" "${LIST}: conflict hunk 1 is not only added lines: a side changed or deleted the base line \"SWARM_B bin/b.sh\""
is "the PR changed a base row: nothing was signed" "" "$(cat "${SIGN}/log" 2>/dev/null)"
# A conflict in ${LIST} and in bin/y.sh, which is no list file, though both sides only added a line to it
# too: the builder's, as before.
pr_case "${P3}"; merge "${URL}"
kept "a list file and bin/y.sh conflict" "${P3}" "bin/y.sh conflicts too, and it is not one of the append-only list files"
is "a list file and bin/y.sh conflict: nothing was signed" "" "$(cat "${SIGN}/log" 2>/dev/null)"
# The signer fails: merge pushes no unsigned commit, and the conflict is the builder's.
pr_case "${P1}"; touch "${SIGN}/fail"; merge "${URL}"
kept "the signer fails" "${P1}" "git cannot make the signed merge commit: "
# A fork's PR, though origin has a branch of the same name at the PR's head: merge pushes nowhere.
pr_case "${P1}"; echo true > "${FX}/cross"; merge "${URL}"
kept "a fork's PR" "${P1}" "the PR's branch is in a fork, not o/r, so merge does not push to it"
is "a fork's PR: nothing was signed" "" "$(cat "${SIGN}/log" 2>/dev/null)"

# --- swarm.sh dropped-lines scans merge's own resolution (a base-resolved line) as any merge, and skips
# only GitHub's (base-merged alone). D merges main into pr1 by hand and drops main's SWARM_M1 row.
wg -C "${W}" checkout -q -b d "${P1}"; wg -C "${W}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
D="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_P2 bin/p2.sh)")"
# dropped [resolved] — swarm.sh dropped-lines --story s at D (pr_head), events.tsv saying merge made D
# (base-merged), and with [resolved] that merge made it itself (base-resolved, as merge writes it, first);
# rc its exit, ${ROOT}/out its output, where a dropped row's tab is gone.
dropped() {
  pr_head "${D}"; mkdir -p "${P}/.swarm"
  : > "${P}/.swarm/events.tsv"
  [[ -z "${1:-}" ]] || printf '2026-12-05T00:00:00Z\tmerge\ts\t-\tbase-resolved %s\n' "${D}" >> "${P}/.swarm/events.tsv"
  printf '2026-12-05T00:00:00Z\tmerge\ts\t-\tbase-merged %s from %s\n' "${D}" "${P1}" >> "${P}/.swarm/events.tsv"
  rc=0; (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" dropped-lines --story s o/r 7 "${D}" main > "${ROOT}/out" 2>&1) || rc=$?
}
dropped resolved
is "dropped-lines, merge's own resolution: scanned, and main's dropped row found" "1|yes" \
  "${rc}|$(grep -qxF "${D:0:7} ${LIST}: SWARM_M1bin/m1.sh" "${ROOT}/out" && echo yes)"
dropped ""
is "dropped-lines, GitHub's merge of the base: skipped" "0|" "${rc}|$(cat "${ROOT}/out")"

finish "merge base-moved"
