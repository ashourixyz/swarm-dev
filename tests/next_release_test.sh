#!/usr/bin/env bash
# next_release_test.sh — next_test.sh's cases on the release, retro and stage steps, and on the
# unlisted: line, against small throwaway boards and release_repo's fixture repo, one per case.
# shellcheck disable=SC2153,SC2154 # next_fixture.sh sets out, STEPS and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
fails=0
# The claude stub goes first on PATH, so no run here reaches the real claude.
STUB_BIN="$(mktemp -d)"; trap 'stop_test_group; rm -rf "${STUB_BIN}"' EXIT
export CLAUDE_CONFIG_DIR="${STUB_BIN}/claude-config"   # under its own root, so parallel runs share no ~/.claude
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
export PATH="${STUB_BIN}:${PATH}"
# shellcheck source=next_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/next_fixture.sh"

release_repo "echo x > bin/x" "merged_as s1"
(cd "${rdir}" && retro_file 1.3.0 1.2.0 && eval "${COMMIT}")
release_next; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "retro v1.3.0" ]]; then echo "ok   a done retro file only in an unpushed local commit: still retro v1.3.0"
else echo "FAIL a done retro file only in an unpushed local commit: want 'retro v1.3.0', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
expect_release "a commit that no PR lists: retro v1.3.0" "retro v1.3.0" 0 "echo x > bin/x" "${COMMIT}"
if [[ "${out}" == *": no merged PR has this commit is no fix, so the release is a minor"* ]]; then echo "ok   the why of a commit no PR lists says so"
else echo "FAIL the why of a commit no PR lists: ${out}"; fails=$((fails + 1)); fi
# That answer is left out of non_fix_change's cache, but next keeps it a while (release_memo): a next
# right after, with gh failing, still names the commit with no PR, not a failed gh read.
release_repo "echo x > bin/x" "${COMMIT}"
release_next
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${GH_FAIL}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"; rm -rf "${rdir}"
if [[ "${out}" == *": no merged PR has this commit is no fix"* ]]; then echo "ok   a commit no PR lists: the next read within NON_FIX_RETRY asks gh nothing"
else echo "FAIL a commit no PR lists: the next read asked gh again: ${out}"; fails=$((fails + 1)); fi
# Only a retro above the tag's major.minor counts: a patch-version retro never selects a release.
expect_release "a done retros/v1.2.1.md and a non-fix change: not release v1.2.1, retro v1.3.0" "retro v1.3.0" 0 \
  "echo x > bin/x" "merged_as s1" "retro_file 1.2.1 1.2.0" "${COMMIT}"
expect_release "a retro file with no done: and a non-fix change: retro v1.3.0" "retro v1.3.0" 0 \
  "echo x > bin/x" "merged_as s1" "retro_file 1.3.0 1.2.0 ''" "${COMMIT}"
if [[ "${out}" == *"v1.3.0 has no done retro file (docs/retros/v1.3.0.md at origin/main has no done: in its front matter)"* ]]; then echo "ok   its why names retro_done's reason"
else echo "FAIL the why does not name retro_done's reason: ${out}"; fails=$((fails + 1)); fi
expect_release "done retros v1.10.0 and v1.3.0: the lowest, release v1.3.0" "release v1.3.0" 0 \
  "echo x > bin/x" "merged_as s1" "retro_file 1.10.0 1.2.0" "retro_file 1.3.0 1.2.0" "${COMMIT}"
expect_release "retros v1.3.0 not done and v1.4.0 done: release v1.4.0" "release v1.4.0" 0 \
  "echo x > bin/x" "merged_as s1" "retro_file 1.3.0 1.2.0 ''" "retro_file 1.4.0 1.2.0" "${COMMIT}"
expect_release "every commit from a fix: true story PR, a done retro file: still bare release" release 0 \
  "echo x > bin/x" "${FIX}" "retro_file 1.3.0 1.2.0" "${COMMIT}"
has_line "a bare release's why names the patch" \
  "origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch"
# gh failing is no answer: the release is a minor.
release_repo "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${GH_FAIL}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "retro v1.3.0" && "${out}" == *"non_fix_change cannot tell the fixes (gh repo view named no GitHub repo for "* ]]; then echo "ok   gh failing: retro v1.3.0, its why naming the failure"
else echo "FAIL gh failing: want 'retro v1.3.0' naming the failure, got: ${out}"; fails=$((fails + 1)); fi
# Once one next has read the repo's name and the fixes, a later one asks gh nothing on an unmoved base:
# with gh failing, it still prints the bare release from the two caches.
release_repo "echo x > bin/x" "${FIX}"
release_next
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${GH_FAIL}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == release ]]; then echo "ok   a second next with gh failing reads the repo's name and the fixes from their caches: release"
else echo "FAIL a second next with gh failing: want 'release' from the caches, got: ${out}"; fails=$((fails + 1)); fi
# A version that is not x.y.z names no patch or minor: next prints release as before, and does not
# stop on the arithmetic under set -u.
beta_tag() { # a setup step: plugin.json's version is 1.2.0-beta, tagged v1.2.0-beta
  echo '{"name":"x","version":"1.2.0-beta"}' > .claude-plugin/plugin.json && eval "${COMMIT}" && git -c tag.gpgsign=false tag v1.2.0-beta
}
expect_release "a version that is not x.y.z (1.2.0-beta): release, as before" release 0 "beta_tag" "echo x > bin/x" "${COMMIT}"
has_line "its why says the tag is not v<x.y.z>" \
  "origin/main has 1 commit(s) since v1.2.0-beta that change files outside the board: cut a release (v1.2.0-beta is not v<x.y.z>, so next cannot tell a patch from a minor)"
# The first next with a release due, before .swarm/origin-repo exists, writes nothing on stderr.
release_repo "echo x > bin/x" "${FIX}"
err="$(cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" next 2>&1 > /dev/null)"; rm -rf "${rdir}"
if [[ -z "${err}" ]]; then echo "ok   the first next with a release due, no origin-repo cache yet, writes nothing on stderr"
else echo "FAIL the first next with a release due wrote on stderr: ${err}"; fails=$((fails + 1)); fi
# swarm.sh _step (the Stop hook's read) runs no report, so origin_nwo's gh repo view
# has a wait of its own: a gh that hangs is cut after SWARM_NON_FIX_WAIT seconds, and the release is a minor.
REL_HANG="${STUB_BIN}/rel-hang"; mkdir -p "${REL_HANG}"
printf '#!/bin/sh
sleep 120
' > "${REL_HANG}/gh"; chmod +x "${REL_HANG}/gh"
release_repo "echo x > bin/x" "${FIX}"
t0="$(date +%s)"
out="$(cd "${rdir}" && env -u HERDR_ENV SWARM_NON_FIX_WAIT=2 PATH="${REL_HANG}:${PATH}" bash "${SWARM}" _step)"; t1="$(date +%s)"; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "retro v1.3.0" && $((t1 - t0)) -lt 60 ]]; then echo "ok   _step with a gh that hangs: cut after SWARM_NON_FIX_WAIT, retro v1.3.0 ($((t1 - t0))s)"
else echo "FAIL _step with a gh that hangs: want 'retro v1.3.0' in under 60s, got '${out%%$'\n'*}' after $((t1 - t0))s"; fails=$((fails + 1)); fi
# On a board outside the repo neither read can answer, so next prints retro, and says to merge by hand.
EXT_REL="${STUB_BIN}/ext-rel"
expect_release "a board outside the repo: retro v1.3.0" "retro v1.3.0" 0 \
  "mv docs '${EXT_REL}' && mkdir -p .claude/swarm && echo 'board_dir = ${EXT_REL}' > .claude/swarm/config && echo .claude/ >> .git/info/exclude" \
  "echo x > bin/x" "${COMMIT}"
rm -rf "${EXT_REL}"
if [[ "${out}" == *"the board is outside the repo, so merge --release cannot read a retro file there: merge the release PR yourself"* ]]; then echo "ok   a board outside the repo: the why says to merge the release PR by hand"
else echo "FAIL a board outside the repo: the why does not say to merge the release PR by hand: ${out}"; fails=$((fails + 1)); fi

# The patch gate in the plugin's own repo (plugin.json's repository, which OWN makes the stub's repo view
# name): there a change whose whole diff is under tests/, and one from a port: true story whose tests/
# files are all in its touches at the base, are fixes too. In o/r the rule is as above.
OWN_REPO="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' < "${SWARM%/bin/swarm.sh}/.claude-plugin/plugin.json")"
OWN="echo '${OWN_REPO}' > '${REL_GH}/nwo'"
BIN="echo x > bin/x"; TESTS_A="mkdir -p tests && echo x > tests/a_test.sh"; TESTS_B="mkdir -p tests && echo x > tests/b_test.sh"
FIXMAIN="${COMMIT} && echo \"\$(git rev-parse HEAD) story/fix-main-abc1234\" >> '${REL_PRS}'"
# planned <slug> [<front-matter line>]... — a setup step: write docs/stories/<slug>.md (kind: code, then
# those lines) and commit it alone, as board/plan-<slug>'s merge: the base its story PR merges onto.
planned() {
  local s="$1" g=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false); shift
  mkdir -p docs/stories
  { echo ---; echo 'kind: code'; [[ $# -eq 0 ]] || printf '%s\n' "$@"; echo ---; } > "docs/stories/${s}.md"
  "${g[@]}" add "docs/stories/${s}.md" && "${g[@]}" commit -q -m "Plan ${s}"
  echo "$(git rev-parse HEAD) board/plan-${s}" >> "${REL_PRS}"
}
# story_pr <slug> — a setup step: commit everything the setup changed since as story/<slug>'s merge.
story_pr() {
  local g=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
  "${g[@]}" add -A && "${g[@]}" commit -q -m "Merge story/$1"
  echo "$(git rev-parse HEAD) story/$1" >> "${REL_PRS}"
}
# own_patch <name> <setup>... — in the plugin's own repo, next prints a bare release whose why names the patch.
own_patch() {
  local name="$1"; shift
  expect_release "${name}" release 0 "${OWN}" "$@"
  if [[ "${out}" == *", and every one is a fix: cut v1.2.1, a patch"* ]]; then echo "ok   ${name}: its why names the patch"
  else echo "FAIL ${name}: its why names no patch: ${out}"; fails=$((fails + 1)); fi
}
# own_carried <name> <setup>... — in the plugin's own repo, a change a patch may hold but that names none
# alone: next's first line is no release or retro step and its release-held: line says no change is a fix,
# and with one fix: true story merged after it, own_patch's bare release.
NO_FIX="release-held: no patch is named, as no change since v1.2.0 is from a fix: true story or bumps a dependency that ships"
own_carried() {
  local name="$1"; shift
  release_repo "${OWN}" "$@"; release_next; rm -rf "${rdir}"
  if [[ "${out%%$'\n'*}" != release* && "${out%%$'\n'*}" != retro* ]]; then echo "ok   ${name}: alone, no release step"
  else echo "FAIL ${name}: alone, next's first line is a release step: ${out}"; fails=$((fails + 1)); fi
  has_line "${name}: alone, the release-held: line says no change is a fix" "${NO_FIX}"
  own_patch "${name}, then a fix: true story: a patch" "$@" "echo y > bin/y" "merged_as fy 'fix: true'"
}
# patch_refused <name> <why> <setup>... — next prints retro v1.3.0, its why naming origin/main's commit
# (its sha7, then <why>) as no fix.
patch_refused() {
  local name="$1" why="$2" sha; shift 2
  release_repo "$@"
  sha="$(git -C "${rdir}" rev-parse --short=7 origin/main)"
  release_next; rm -rf "${rdir}"
  if [[ "${out%%$'\n'*}" == "retro v1.3.0" && "${out}" == *", and ${sha} ${why} is no fix, so the release is a minor"* ]]; then echo "ok   ${name}"
  else echo "FAIL ${name}: want retro v1.3.0 naming '${sha} ${why}' as no fix, got: ${out}"; fails=$((fails + 1)); fi
}
own_carried "own repo: a story PR with neither field, its whole diff under tests/ and its story file deleted" \
  "planned t1" "${TESTS_A}" "rm docs/stories/t1.md" "story_pr t1"
own_carried "own repo: a port: true PR that changes bin/x and a tests/ file its touches list at the base" \
  "planned p1 'port: true' 'touches: [bin/x:f, tests/a_test.sh:case a]'" "${BIN}" "${TESTS_A}" "rm docs/stories/p1.md" "story_pr p1"
own_patch "own repo: a fix: true story: a patch" "${BIN}" "${FIX}"
own_carried "own repo: a fix-main build" "${BIN}" "${FIXMAIN}"
own_patch "own repo: fix: true and port: true, with a tests/ file its touches do not list: fix: true wins, a patch" \
  "planned p7 'fix: true' 'port: true' 'touches: [bin/x]'" "${BIN}" "${TESTS_B}" "rm docs/stories/p7.md" "story_pr p7"
patch_refused "own repo: a port: true PR that changes one tests/ file its touches do not list: no patch, naming it" \
  "#3 story/p2: port: true, but it changes tests/b_test.sh, not in docs/stories/p2.md's touches before the merge" \
  "${OWN}" "planned p2 'port: true' 'touches: [bin/x, tests/a_test.sh]'" "${BIN}" "${TESTS_A}" "${TESTS_B}" "rm docs/stories/p2.md" "story_pr p2"
patch_refused "own repo: a port: true PR that adds the tests/ file to its own story's touches: no patch, as the base's touches count" \
  "#3 story/p3: port: true, but it changes tests/b_test.sh, not in docs/stories/p3.md's touches before the merge" \
  "${OWN}" "planned p3 'port: true' 'touches: [bin/x]'" "${BIN}" "${TESTS_B}" \
  "printf -- '---\nkind: code\nport: true\ntouches: [bin/x, tests/b_test.sh]\n---\n' > docs/stories/p3.md" "story_pr p3"
patch_refused "own repo: a port: true story whose touches name the tests/ file only under another repo: no patch" \
  "#3 story/p4: port: true, but it changes tests/b_test.sh, not in docs/stories/p4.md's touches before the merge" \
  "${OWN}" "planned p4 'port: true' 'touches: [bin/x, other: tests/b_test.sh]'" "${BIN}" "${TESTS_B}" "rm docs/stories/p4.md" "story_pr p4"
patch_refused "own repo: a port: true PR whose base does not have its story (the PR adds it): no patch" \
  "#2 story/p5: no docs/stories/p5.md before the merge" \
  "${OWN}" "${BIN}" "${TESTS_B}" "printf -- '---\nkind: code\nport: true\ntouches: [bin/x, tests/b_test.sh]\n---\n' > docs/stories/p5.md" "story_pr p5"
# Both sides of a rename count: renaming tests/old_test.sh, which its touches do not list, to the listed
# tests/new_test.sh is no fix. The plan's merge adds tests/old_test.sh with the story, a tests-only fix.
patch_refused "own repo: a port: true PR that renames an unlisted tests/ file to a listed one: no patch, naming the old side" \
  "#3 story/p9: port: true, but it changes tests/old_test.sh, not in docs/stories/p9.md's touches before the merge" \
  "${OWN}" "mkdir -p tests && echo old > tests/old_test.sh && git add tests" "planned p9 'port: true' 'touches: [bin/x, tests/new_test.sh]'" \
  "${BIN}" "git mv tests/old_test.sh tests/new_test.sh" "rm docs/stories/p9.md" "story_pr p9"
patch_refused "own repo: a story with neither field that changes bin/x: no patch, its line naming both fields" \
  "#3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge" \
  "${OWN}" "planned s9" "${BIN}" "rm docs/stories/s9.md" "story_pr s9"
patch_refused "own repo: port: yes: no patch" "#3 story/p8: docs/stories/p8.md had port: yes before the merge, not true" \
  "${OWN}" "planned p8 'port: yes' 'touches: [bin/x]'" "${BIN}" "rm docs/stories/p8.md" "story_pr p8"
patch_refused "o/r: a story PR with neither field, its whole diff under tests/: no patch, as before" \
  "#3 story/t2: docs/stories/t2.md had no fix: true before the merge" \
  "planned t2" "${TESTS_A}" "rm docs/stories/t2.md" "story_pr t2"
# port: true gets fix:'s base-to-merge check: a direct push (board-only, so no change of its own) that
# edits the story file between its plan and its PR's merge makes the PR no fix.
release_repo "${OWN}" "planned p6 'port: true' 'touches: [bin/x, tests/b_test.sh]'" "echo 'More scope.' >> docs/stories/p6.md && ${COMMIT}" \
  "${BIN}" "${TESTS_B}" "rm docs/stories/p6.md" "story_pr p6"
sha="$(git -C "${rdir}" rev-parse --short=7 origin/main)"; base="$(git -C "${rdir}" rev-parse --short=7 origin/main~2)"
release_next; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "retro v1.3.0" && "${out}" == *", and ${sha} #3 story/p6: docs/stories/p6.md changed between ${base} and the merge is no fix"* ]]; then
  echo "ok   own repo: a port: true story edited between its plan and its PR's merge: no patch, naming the edit"
else echo "FAIL own repo: a port: true story edited between its plan and its PR's merge: want retro v1.3.0 naming the edit, got: ${out}"; fails=$((fails + 1)); fi
# The rule's version (NON_FIX_RULE) is in the non-fix cache file's name and the release memo's key, so
# neither serves an answer kept under rule 1. Each saying every change since the tag is a fix, for the
# same SHAs, is not read: next names s1, which is no fix.
for kept in "the rule-1 non-fix cache file" "a release memo written before the rule's bump"; do
  release_repo "${BIN}" "merged_as s1"
  from="$(git -C "${rdir}" rev-parse 'refs/tags/v1.2.0^{commit}')"; to="$(git -C "${rdir}" rev-parse origin/main)"
  if [[ "${kept}" == *cache* ]]; then
    mkdir -p "${rdir}/.swarm/gh-cache/o--r/non-fix"; echo '""' > "${rdir}/.swarm/gh-cache/o--r/non-fix/rule1-docs%2F-${from}-${to}.json"
  else printf '%s\no/r %s %s docs/\n' "$(date +%s)" "${from}" "${to}" > "${rdir}/.swarm/release-memo"; fi
  release_next; rm -rf "${rdir}"
  if [[ "${out%%$'\n'*}" == "retro v1.3.0" && "${out}" == *", and ${to:0:7} #3 story/s1: docs/stories/s1.md had no fix: true before the merge is no fix"* ]]; then
    echo "ok   ${kept}, saying every change is a fix, is not read: next names s1"
  else echo "FAIL ${kept}, saying every change is a fix, was read: want retro v1.3.0 naming s1, got: ${out}"; fails=$((fails + 1)); fi
done

# Stages: S is the lowest stage: above the tag (v1.2.0) among the board's epics and the epic files
# deleted since it. The fixtures use an active stage epic with a story in review, which no other arm
# builds or plans. While an epic of S is on the board, whatever its status, the release is held:
# next prints the release-held: line, and a patch on the tag's line when no staged epic's story was
# deleted (merged) since the tag; once every one has left, release v<S>.
STAGE="item epics/e1.md 'status: active' 'stage: v1.3.0'"
REVIEW="item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"
HELD="release-held: v1.3.0, open epics: e1, patches only"
expect_release "an open stage epic and a fix since the tag: the patch on the tag's line, not release v1.3.0" "release v1.2.1 (patch)" 0 \
  "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
has_line "an open stage epic: the release-held: line names it" "${HELD}"
no_text "the patch prints no retro" "retro v"
v="${out%%$'\n'*}"; v="${v#release v}"; v="${v% (patch)}"
# merge --release's own test of the bump (bin/lib/merge.sh, release_check): MAJOR.MINOR.PATCH.
if python3 -c 'import re, sys; sys.exit(not re.fullmatch(r"\d+\.\d+\.\d+", sys.argv[1]))' "${v}"; then echo "ok   the patch version ${v} is MAJOR.MINOR.PATCH, as merge --release takes it"
else echo "FAIL the patch version '${v}' is not MAJOR.MINOR.PATCH"; fails=$((fails + 1)); fi
# A patch carries only fixes (non_fix_change, as for a bare release): a held stage with a change since
# the tag that no fix made gives no release step, and its release-held: line names the first such change.
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "merged_as s2"
sha="$(git -C "${rdir}" rev-parse --short=7 origin/main)"
release_next; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "gate" ]]; then echo "ok   a held stage, a commit since the tag from a story PR with no fix: line: no release step"
else echo "FAIL a held stage, a story PR with no fix: line: want 'gate', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "its release-held: line names the commit that is no fix" \
  "${HELD}; no patch: ${sha} #3 story/s2: docs/stories/s2.md had no fix: true before the merge"
no_text "the held stage with a non-fix change prints no retro" "retro v"
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${COMMIT}"
sha="$(git -C "${rdir}" rev-parse --short=7 origin/main)"
release_next; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "gate" ]]; then echo "ok   a held stage, a commit no PR lists: no release step"
else echo "FAIL a held stage, a commit no PR lists: want 'gate', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "a commit no PR lists is named in the release-held: line" "${HELD}; no patch: ${sha}: no merged PR has this commit"
# A failed read is no answer: the patch is held, and the line names the failure.
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${GH_FAIL}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "gate" ]]; then echo "ok   a held stage with gh failing: no release step"
else echo "FAIL a held stage with gh failing: want 'gate', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "gh failing: the release-held: line names the failure" \
  "${HELD}; no patch: non_fix_change cannot tell the fixes (gh repo view named no GitHub repo for ${rdir}/origin.git (or gave no answer in time))"
# The repo resolves but non_fix_change's own gh pr list fails: the same hold, naming that failure.
REL_PRFAIL="${STUB_BIN}/rel-prfail"; mkdir -p "${REL_PRFAIL}"
# shellcheck disable=SC2016 # the stub script is written as it stands
printf '#!/bin/sh\ncase "$1 $2" in "repo view") echo %s; exit 0 ;; esac\nexit 1\n' "'{\"nameWithOwner\":\"o/r\"}'" > "${REL_PRFAIL}/gh"; chmod +x "${REL_PRFAIL}/gh"
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${REL_PRFAIL}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "gate" ]]; then echo "ok   a held stage, gh pr list failing: no release step"
else echo "FAIL a held stage, gh pr list failing: want 'gate', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "gh pr list failing: the release-held: line names non_fix_change's failure" \
  "${HELD}; no patch: non_fix_change cannot tell the fixes (non_fix_change: gh pr list --repo o/r --state merged failed)"
# swarm.sh _step (the Stop hook's read, inside its 45 s) runs no report, so the origin read and the
# gate's gh pr list share one wait, SWARM_NON_FIX_WAIT's 30 s, which the first call starts: a repo view
# that answers after 20 s leaves a gh pr list that hangs the 10 s left. Every other gh call answers at
# once, as REL_GH's stub does. The stub logs each call.
REL_SLOW="${STUB_BIN}/rel-slow"; mkdir -p "${REL_SLOW}"
cat > "${REL_SLOW}/gh" <<'GH'
#!/bin/sh
d="$(dirname "$0")"
echo "$*" >> "${d}/log"
case "$1 $2" in
  "repo view") sleep 20; echo '{"nameWithOwner":"o/r"}'; exit 0 ;;
  "pr list") case "$*" in *"--state merged"*) exec sleep 120 ;; esac ;;
esac
exec "${d}/../rel-gh/gh" "$@"
GH
chmod +x "${REL_SLOW}/gh"
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
: > "${REL_SLOW}/log"; t0="$(date +%s)"
out="$(cd "${rdir}" && env -u HERDR_ENV -u SWARM_NON_FIX_WAIT PATH="${REL_SLOW}:${PATH}" bash "${SWARM}" _step)"; t1="$(date +%s)"; rm -rf "${rdir}"
views="$(grep -c '^repo view ' "${REL_SLOW}/log" || true)"; lists="$(grep -c '^pr list .*--state merged' "${REL_SLOW}/log" || true)"
if [[ "${out%%$'\n'*}" == "gate" && $((t1 - t0)) -lt 45 && "${views}" == 1 && "${lists}" == 1 ]]; then
  echo "ok   _step with a 20 s repo view and a gh pr list that hangs: both run, in one 30 s wait, inside 45 s ($((t1 - t0))s)"
else echo "FAIL _step with a 20 s repo view and a gh pr list that hangs: want 'gate' in under 45s with 1 repo view and 1 gh pr list, got '${out%%$'\n'*}' after $((t1 - t0))s, ${views} and ${lists}: $(cat "${REL_SLOW}/log")"; fails=$((fails + 1)); fi
# A non-fix story merged before the tag, still on the board at done, is not a change since it.
expect_release "a held stage, a non-fix story merged before the tag, a fix story after it: the patch" "release v1.2.1 (patch)" 0 \
  "echo y > bin/y" "merged_as s2" "item stories/s2.md 'status: done' 'kind: code' 'epic: e1'" "${STAGE}" "${REVIEW}" "${COMMIT}" \
  "git -c tag.gpgsign=false tag -f v1.2.0 >/dev/null" "echo x > bin/x" "${FIX}"
expect_release "an open stage epic whose story merged since the tag: no release step" "gate" 0 \
  "${STAGE}" "${REVIEW}" "item stories/s0.md 'status: ready' 'kind: code' 'epic: e1'" "${COMMIT}" \
  "git rm -q docs/stories/s0.md" "echo x > bin/x" "${COMMIT}"
has_line "an open stage epic whose story merged: the release-held: line after the step" "${HELD}"
no_text "the held stage prints no retro" "retro v"
expect_release "a merged story of a child epic whose parent carries the stage: no release step" "gate" 0 \
  "item epics/e1.md 'status: split' 'stage: v1.3.0'" "item epics/c1.md 'status: active' 'parent: e1'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: c1'" "item stories/s0.md 'status: ready' 'kind: code' 'epic: c1'" "${COMMIT}" \
  "git rm -q docs/stories/s0.md" "echo x > bin/x" "${COMMIT}"
# A stage's release is a minor: it waits on a done docs/retros/v<S>.md on origin/main.
expect_release "the stage epic's file deleted since the tag, no retro file: retro v1.3.0" "retro v1.3.0" 0 \
  "${STAGE}" "${COMMIT}" "git rm -q docs/epics/e1.md" "echo x > bin/x" "${COMMIT}"
has_line "a stage's retro why names the stage, the story and swarm.sh retro --since v1.2.0" \
  "origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and no epic of stage v1.3.0 is left on the board, and v1.3.0 has no done retro file (no docs/retros/v1.3.0.md at origin/main): open retro-v1-3-0 (kind: lead), then swarm.sh retro --since v1.2.0"
expect_release "the stage epic's file deleted since the tag: release v1.3.0" "release v1.3.0" 0 \
  "${STAGE}" "${COMMIT}" "git rm -q docs/epics/e1.md" "retro_file 1.3.0 1.2.0" "echo x > bin/x" "${COMMIT}"
if [[ "${out}" == *"stage v1.3.0"* && "${out}" == *"(docs/retros/v1.3.0.md covers v1.2.0..v1.3.0, done 2026-11-01)"* && "${out}" != *release-held:* ]]; then echo "ok   release v1.3.0's why names the stage and its retro, and nothing is held"
else echo "FAIL release v1.3.0's why does not name the stage and its retro, or a line is held: ${out}"; fails=$((fails + 1)); fi
expect_release "the stage epic deleted, a draft epic of the next stage on the board: still release v1.3.0" "release v1.3.0" 0 \
  "${STAGE}" "${COMMIT}" "git rm -q docs/epics/e1.md" "item epics/e2.md 'status: draft' 'stage: v1.4.0'" "retro_file 1.3.0 1.2.0" "echo x > bin/x" "${COMMIT}"
expect_release "a stage epic still on the board at status: done holds it" "release v1.2.1 (patch)" 0 \
  "item epics/e1.md 'status: done' 'stage: v1.3.0'" "echo x > bin/x" "${FIX}"
has_line "a done stage epic on the board is named as open" "${HELD}"
expect_release "a malformed stage: holds the release" "release v1.2.1 (patch)" 0 \
  "item epics/e1.md 'status: active' 'stage: 1.3'" "${REVIEW}" "echo x > bin/x" "${FIX}"
has_line "a malformed stage: is named in the release-held: line" "release-held: no valid stage, open epics: e1, patches only (e1's stage: '1.3' is not v<x.y.z>)"
# A child epic with parent: and no stage: carries no stage: a board with no stage field releases as
# today, whatever other front matter its epics have.
expect_release "a child epic with parent: and no stage: releases as today" release 0 \
  "item epics/e1.md 'status: split'" "item epics/c1.md 'status: active' 'parent: e1'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: c1'" "echo x > bin/x" "${FIX}"
if [[ "${out}" != *release-held:* ]]; then echo "ok   a child epic with parent: and no stage: prints no release-held: line"
else echo "FAIL a child epic with parent: and no stage: prints a release-held: line: ${out%%$'\n'*}"; fails=$((fails + 1)); fi
# Staged work the board keeps at status: done (a merge that left the story file) counts as merged
# since the tag unless the story was done at the tag already.
expect_release "a staged epic's story kept done on the board since the tag: no release step" "gate" 0 \
  "${STAGE}" "${REVIEW}" "item stories/s0.md 'status: done' 'kind: code' 'epic: e1'" "echo x > bin/x" "${COMMIT}"
has_line "a staged story done since the tag: the release-held: line after the step" "${HELD}"
expect_release "a staged epic's story done at the tag already: still the patch" "release v1.2.1 (patch)" 0 \
  "${STAGE}" "${REVIEW}" "item stories/s0.md 'status: done' 'kind: code' 'epic: e1'" "${COMMIT}" \
  "git -c tag.gpgsign=false tag -f v1.2.0 >/dev/null" "echo x > bin/x" "${FIX}"
# A staged epic deleted here, in a commit not pushed yet, is still on origin/main: it holds the stage.
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && git rm -q docs/epics/e1.md && eval "${COMMIT}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"
if [[ "${out%%$'\n'*}" == "release v1.2.1 (patch)" ]]; then echo "ok   a staged epic deleted here but not on origin/main still holds the stage"
else echo "FAIL a staged epic deleted here but not on origin/main: want 'release v1.2.1 (patch)', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "an epic deleted here but not on origin/main is named in the release-held: line" "${HELD}"
rm -rf "${rdir}"
# An epic whose stage: an edit here removed, not committed: origin/main's copy still holds it, once.
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && grep -v '^stage:' docs/epics/e1.md > e1.tmp && mv e1.tmp docs/epics/e1.md && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" next)"; record_step "${out}"
if [[ "${out%%$'\n'*}" == "release v1.2.1 (patch)" ]]; then echo "ok   a stage: removed here but not on origin/main still holds the stage"
else echo "FAIL a stage: removed here but not on origin/main: want 'release v1.2.1 (patch)', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "an epic whose stage: was removed here is named in the release-held: line once" "${HELD}"
rm -rf "${rdir}"
# A quote with no match is not stripped: v1.2.0" is malformed, not the tag's own stage to pass over.
expect_release "a stage: with an unmatched quote is malformed and holds the release" "release v1.2.1 (patch)" 0 \
  "item epics/e1.md 'status: active' 'stage: v1.2.0\"'" "${REVIEW}" "echo x > bin/x" "${FIX}"
has_line "an unmatched quote is named in the release-held: line" "release-held: no valid stage, open epics: e1, patches only (e1's stage: 'v1.2.0\"' is not v<x.y.z>)"
# The patch goes out only below S: with the stage one patch above the tag, the patch would be the
# stage's own version, so there is no release step.
expect_release "a held stage one patch above the tag: no patch, it would be the stage's own version" "gate" 0 \
  "item epics/e1.md 'status: active' 'stage: v1.2.1'" "${REVIEW}" "echo x > bin/x" "${COMMIT}"
has_line "the stage one patch above the tag is held" "release-held: v1.2.1, open epics: e1, patches only"
# stage: is read as slug_list reads a value: a trailing # comment (the epics README template writes
# one on that line) and trailing whitespace go.
expect_release "a stage: with a trailing # comment, as the template writes it, is read as its version" "release v1.2.1 (patch)" 0 \
  "item epics/e1.md 'status: active' 'stage: v1.3.0  # the release that ships it'" "${REVIEW}" "echo x > bin/x" "${FIX}"
has_line "a commented stage: holds under its version, not as malformed" "${HELD}"
# A deleted epic's malformed stage is ignored: its merged story is not staged work, so the patch stands.
expect_release "a deleted epic's malformed stage is ignored: its merged story is not staged work" "release v1.2.1 (patch)" 0 \
  "${STAGE}" "${REVIEW}" "item epics/d1.md 'status: active' 'stage: 1.3'" "item stories/s0.md 'status: ready' 'kind: code' 'epic: d1'" "${COMMIT}" \
  "git rm -q docs/stories/s0.md docs/epics/d1.md" "echo x > bin/x" "${FIX}"
has_line "a deleted malformed stage is not named in the release-held: line" "${HELD}"
# The stages cost a git log, read only once release_due is due: status runs next_step on every call.
# GIT_LOG's git notes each call, then runs the real one.
GIT_LOG="${STUB_BIN}/git-log"; GIT_CALLS="${STUB_BIN}/git-calls"; mkdir -p "${GIT_LOG}"
printf '#!/bin/sh\necho "$*" >> "%s"\nexec "%s" "$@"\n' "${GIT_CALLS}" "$(command -v git)" > "${GIT_LOG}/git"; chmod +x "${GIT_LOG}/git"
step_git_logs() { # <setup>... — how many git log calls `swarm.sh _step` (next_step alone) makes on release_repo's fixture
  release_repo "$@"; rm -f "${GIT_CALLS}"
  (cd "${rdir}" && env -u HERDR_ENV PATH="${GIT_LOG}:${REL_GH}:${PATH}" bash "${SWARM}" _step > /dev/null)
  grep -cE '(^| )log( |$)' "${GIT_CALLS}" || true
  rm -rf "${rdir}"
}
n="$(step_git_logs "${STAGE}" "${REVIEW}" "echo x > docs/stories/README.md" "${COMMIT}")"
if [[ "${n}" == 0 ]]; then echo "ok   next_step makes no git log call when release_due is not due"
else echo "FAIL next_step makes ${n} git log call(s) when release_due is not due"; fails=$((fails + 1)); fi
n="$(step_git_logs "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}")"
if [[ "${n}" == 1 ]]; then echo "ok   next_step reads the stages with one git log call once a release is due"
else echo "FAIL next_step makes ${n} git log call(s) once a release is due, not 1"; fails=$((fails + 1)); fi
# The stages read each epic's parent: and the epic: of every story merged since the tag in next's own
# binary, however the value is written, and next starts no `_reader slug-list` for either, or its
# starts would grow with each child epic and each merge since the tag; nor any `_reader release-due`
# or `release-stage`, whose rules it runs in its own process. BIN_LOG's swarm notes each start of the
# binary, then runs make test's: next's own start is the check that it logs. CHILD's parent: is in
# brackets, a value only slug_list can read. The Stop hook's _step starts none for it either.
BIN_LOG="${STUB_BIN}/bin-log"; BIN_CALLS="${STUB_BIN}/bin-calls"; mkdir -p "${BIN_LOG}"
# shellcheck disable=SC2016 # the $1, $2 and $3 are the wrapper's own
printf '#!/bin/sh\necho "$1 $2 $3" >> "%s"\nexec "%s" "$@"\n' "${BIN_CALLS}" "${SWARMDEV_BIN:?run this test through make test, which builds the binary}" > "${BIN_LOG}/swarm"
chmod +x "${BIN_LOG}/swarm"
step_starts() { # <next|_step> <form and its first argument, a regex> <setup>... — how many such `_reader` starts that command makes on release_repo's fixture
  local cmd="$1" what="$2"; shift 2
  release_repo "$@"; rm -f "${BIN_CALLS}"
  (cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" SWARMDEV_BIN="${BIN_LOG}/swarm" bash "${SWARM}" "${cmd}" > /dev/null)
  grep -c -E "^_reader ${what}" "${BIN_CALLS}" || true
  rm -rf "${rdir}"
}
CHILD="item epics/c1.md 'status: done' 'parent: [e1]'"   # done, so no arm before the release plans or builds it
MERGED="item stories/m1.md 'status: ready' 'kind: code' 'epic: e1'"
ONE=("${STAGE}" "${CHILD}" "${REVIEW}" "${MERGED}" "${COMMIT}" "git rm -q docs/stories/m1.md" "echo x > bin/x" "${COMMIT}")
THREE=("${STAGE}" "${CHILD}" "${REVIEW}" "${MERGED}" "${MERGED//m1/m2}" "${MERGED//m1/m3}" "${COMMIT}" \
  "git rm -q docs/stories/m1.md docs/stories/m2.md docs/stories/m3.md" "echo x > bin/x" "${COMMIT}")
n="$(release_repo "${ONE[@]}"; rm -f "${BIN_CALLS}"
  (cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" SWARMDEV_BIN="${BIN_LOG}/swarm" bash "${SWARM}" next > /dev/null)
  grep -c '^next ' "${BIN_CALLS}" || true; rm -rf "${rdir}")"
if [[ "${n}" -ge 1 ]]; then echo "ok   the wrapper logs next's own start of the binary"
else echo "FAIL next's start of the binary was logged ${n} time(s), not at least once"; fails=$((fails + 1)); fi
n="$(step_starts next 'slug-list ' "${ONE[@]}")"
if [[ "${n}" == 0 ]]; then echo "ok   next starts no _reader slug-list for a bracketed parent: and one story merged since the tag"
else echo "FAIL next starts _reader slug-list ${n} time(s) with one story merged since the tag, not 0"; fails=$((fails + 1)); fi
n="$(step_starts next 'slug-list ' "${THREE[@]}")"
if [[ "${n}" == 0 ]]; then echo "ok   next starts no _reader slug-list with three stories merged since the tag either"
else echo "FAIL next starts _reader slug-list ${n} time(s) with three stories merged since the tag, not 0"; fails=$((fails + 1)); fi
n="$(step_starts _step 'slug-list ' "${THREE[@]}")"
if [[ "${n}" == 0 ]]; then echo "ok   next_step alone starts no _reader slug-list for the bracketed parent:, with three stories merged since the tag"
else echo "FAIL next_step alone starts _reader slug-list ${n} time(s) with three stories merged since the tag, not 0"; fails=$((fails + 1)); fi
n="$(step_starts next 'release-(due|stage) ' "${THREE[@]}")"
if [[ "${n}" == 0 ]]; then echo "ok   next reads the release and the stages in its own process, with three stories merged since the tag"
else echo "FAIL next starts _reader release-due and release-stage ${n} time(s) with three stories merged since the tag, not 0"; fails=$((fails + 1)); fi
# A story of the staged epic, its epic: in brackets, merged since the tag in a fix PR, is staged
# work, and next names no release: the binary reads the bracketed epic: as e1.
STAGED_FIX=("${STAGE}" "${REVIEW}" "item stories/s0.md 'status: ready' 'kind: code' 'epic: [e1]'" "${COMMIT}" \
  "git rm -q docs/stories/s0.md" "echo x > bin/x" "${FIX}")
expect_release "a merged story whose epic: is in brackets is staged work: no release step" "gate" 0 "${STAGED_FIX[@]}"
has_line "its release-held: line names the stage" "${HELD}"
# status shows the release-held: line next prints. gh is the stub that lists the fix.
release_repo "${STAGE}" "${REVIEW}" "echo x > bin/x" "${FIX}"
out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" status 2> /dev/null)"
has_line "status prints the release-held: line under Next" "  ${HELD}"
rm -rf "${rdir}"

# The patch hold: a patch with a fix in it waits while a port group it carries has an epic on the board,
# and while fewer than patch_batch other fixes merged since the tag. Either way next's first line is no release
# step, and the lead's Stop hook allows the stop. CONFIG writes the project's config (and its line
# when given); the hook needs one to find the project.
CONFIG() { echo "mkdir -p .claude/swarm && echo '${1:-}' > .claude/swarm/config && echo .claude/ >> .git/info/exclude"; }
GROUP=("$(CONFIG 'patch_batch = 3')" "item epics/g1.md 'status: active' 'group: 1'" "item stories/s1.md 'status: review' 'kind: code' 'epic: g1'" "${COMMIT}"
  "${OWN}" "planned p1 'port: true' 'epic: g1' 'touches: [bin/x]'" "${BIN}" "rm docs/stories/p1.md" "story_pr p1" "echo y > bin/y" "merged_as fy 'fix: true'")
TWO_FIXES=("$(CONFIG 'patch_batch = 3')" "${BIN}" "${FIX}" "echo y > bin/y" "merged_as fy 'fix: true'")
# hook_allows <name> — hooks/lead-stop.sh on release_repo's fixture in rdir, as Claude Code runs it on
# the lead's Stop in herdr, with the hook's own 45 s deadline (SWARM_SLEEP_SCALE=1), so it reads the
# step: it prints no block decision, and its events.tsv line names the step it read as allowed.
HOOK="${SWARM%/bin/swarm.sh}/hooks/lead-stop.sh"
hook_allows() {
  local got logged
  got="$(cd "${rdir}" && printf '{"hook_event_name": "Stop", "session_id": "s", "cwd": "%s", "stop_hook_active": false}\n' "${rdir}" \
    | HERDR_ENV=1 SWARM_SLEEP_SCALE=1 CLAUDE_PROJECT_DIR="${rdir}" PATH="${rdir}/bin:${REL_GH}:${PATH}" "${HOOK}")"
  logged="$(grep -c $'\tlead-stop\t.*\tallowed' "${rdir}/.swarm/events.tsv" 2>/dev/null || true)"
  if [[ -z "${got}" && "${logged}" == 1 ]]; then echo "ok   $1: the lead-stop hook allows the stop"
  else echo "FAIL $1: the lead-stop hook printed '${got}' and logged ${logged} allowed line(s), not 1"; fails=$((fails + 1)); fi
}
for c in group batch; do
  if [[ "${c}" == group ]]; then name="a group-1 port and a fix merged with patch_batch 3, its epic g1 open"; release_repo "${GROUP[@]}"
    held="release-held: port group 1 has open epics: g1, so its patch waits"
  else name="two fixes with patch_batch 3"; release_repo "${TWO_FIXES[@]}"
    held="release-held: 2 of 3 fixes since v1.2.0, none loop: true: the patch waits (patch_batch)"; fi
  release_next
  if [[ "${out%%$'\n'*}" != release* && "${out%%$'\n'*}" != retro* ]]; then echo "ok   ${name}: next's first line is no release step"
  else echo "FAIL ${name}: next's first line is a release step: ${out}"; fails=$((fails + 1)); fi
  has_line "${name}: the release-held: line says why the patch waits" "${held}"
  hook_allows "${name}"
  rm -rf "${rdir}"
done
# The same boards with the hold lifted name the patch, so the cases above prove the hold: g1 gone,
# and patch_batch at its default.
expect_release "a group-1 port and a fix merged with patch_batch 3, g1 gone from the board: the patch" release 0 "${GROUP[@]}" "rm docs/epics/g1.md docs/stories/s1.md"
expect_release "two fixes with patch_batch at its default: the patch" release 0 "${TWO_FIXES[@]}" "$(CONFIG)"
# patch_batch is a whole number from 1: 0 and x stop swarm.sh, naming the file and line.
for v in 0 x; do
  release_repo "$(CONFIG "patch_batch = ${v}")"
  if err="$(cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" next 2>&1)"; then
    echo "FAIL patch_batch = ${v}: next ran: ${err}"; fails=$((fails + 1))
  elif [[ "${err}" == *"${rdir}/.claude/swarm/config:1: patch_batch must be a positive whole number"* ]]; then echo "ok   patch_batch = ${v} stops swarm.sh, naming the file and line"
  else echo "FAIL patch_batch = ${v}: the error names no file and line: ${err}"; fails=$((fails + 1)); fi
  rm -rf "${rdir}"
done

# An open PR of the gh user's that no story or epic lists (#692): next names it on an unlisted: line
# after the step's lines, and only next does. UNL's gh notes each call in ${UNL_CALLS}, answers
# `pr list` with ${UNL_PRS} (failing while ${UNL_FAIL} exists) and fails any other call. Four PRs of
# @me: docs/x listed nowhere, story/s (a story branch), fix/y on story s's prs: and fix/z on epic e's.
UNL="${STUB_BIN}/unl"; UNL_CALLS="${STUB_BIN}/unl-calls"; UNL_PRS="${STUB_BIN}/unl-prs"; UNL_FAIL="${STUB_BIN}/unl-fail"
mkdir -p "${UNL}"
# shellcheck disable=SC2016 # $* and $1 are the stub's, expanded when it runs
printf '#!/bin/sh\necho "$*" >> "%s"\n[ "$1 $2" = "pr list" ] && [ ! -e "%s" ] && exec cat "%s"\nexit 1\n' \
  "${UNL_CALLS}" "${UNL_FAIL}" "${UNL_PRS}" > "${UNL}/gh"; chmod +x "${UNL}/gh"
UNL_X="https://github.com/o/r/pull/1"
# A deadline no loaded machine reaches: under the default 30 s the step's reads can use it all, and the
# last read, this one, is then cut and says not checked.
UNL_SECONDS=600
UNL_LINE="unlisted: ${UNL_X} (docs/x): no story or epic lists it; list it under the kind: lead story that covers it with swarm.sh review <slug> ${UNL_X}, then swarm.sh merge ${UNL_X}; with none, it waits on the user"
UNL_SETUP=("git remote add origin https://github.com/o/r.git" "item stories/s.md 'status: review' 'kind: code' 'prs: https://github.com/o/r/pull/3'"
  "item epics/e.md 'status: review' 'prs: https://github.com/o/r/pull/4'")
echo '[]' > "${UNL_PRS}"
SWARM_REPORT_SECONDS="${UNL_SECONDS}" PATH="${UNL}:${PATH}" expect "no open PR of yours: the review gate" "gate" "${UNL_SETUP[@]}"
unl_base="${out}"
no_text "no open PR of yours: no unlisted: line" "unlisted:"
printf '[{"url":"%s","headRefName":"docs/x"},{"url":"https://github.com/o/r/pull/2","headRefName":"story/s"},{"url":"https://github.com/o/r/pull/3","headRefName":"fix/y"},{"url":"https://github.com/o/r/pull/4","headRefName":"fix/z"}]\n' \
  "${UNL_X}" > "${UNL_PRS}"
: > "${UNL_CALLS}"
SWARM_REPORT_SECONDS="${UNL_SECONDS}" PATH="${UNL}:${PATH}" expect "four open PRs of yours: the step is unchanged" "gate" "${UNL_SETUP[@]}"
is_out() { # <name> <want> — next's whole output in out is <want>
  if [[ "${out}" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '${out}'"; fails=$((fails + 1)); fi
}
is_out "four open PRs of yours: one unlisted: line, for docs/x alone, after the step's lines" "${unl_base}"$'\n'"${UNL_LINE}"
if grep -q -- '^pr list .*--author @me' "${UNL_CALLS}"; then
  echo "ok   next lists the PRs with --author @me"
else echo "FAIL next does not list the PRs with --author @me: $(paste -sd'|' - < "${UNL_CALLS}")"; fails=$((fails + 1)); fi
touch "${UNL_FAIL}"
SWARM_REPORT_SECONDS="${UNL_SECONDS}" PATH="${UNL}:${PATH}" expect "gh pr list fails: the step is unchanged" "gate" "${UNL_SETUP[@]}"
is_out "gh pr list fails: one line says the unlisted check did not run, after the step's lines" \
  "${unl_base}"$'\n'"unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list failed, exit 1)"
rm -f "${UNL_FAIL}"
# status runs next_step every frame, never unlisted_prs: no `pr list --author` call in the stub's log
# (the cases above show the stub is on PATH).
unl_dir="$(mktemp -d)"
(cd "${unl_dir}" && git init -q && mkdir -p docs/stories docs/epics docs/hld && echo "# Stories" > docs/stories/README.md \
  && for step in "${UNL_SETUP[@]}"; do eval "${step}"; done)
: > "${UNL_CALLS}"
(cd "${unl_dir}" && env -u HERDR_ENV SWARM_REPORT_SECONDS="${UNL_SECONDS}" PATH="${UNL}:${PATH}" bash "${SWARM}" status > /dev/null 2>&1) || true
if ! grep -q -- 'pr list.*--author' "${UNL_CALLS}"; then echo "ok   status makes no pr list --author call"
else echo "FAIL status makes a pr list --author call: $(paste -sd'|' - < "${UNL_CALLS}")"; fails=$((fails + 1)); fi
rm -rf "${unl_dir}"


# next_test.sh's step checks read only its own cases' steps. A step a case here reached that has no arm
# in commands/swarm.md fails here (missing_arms), with no ok line of its own.
# shellcheck disable=SC2207 # steps are single words
seen=($(sort -u "${STEPS}"))
missing="$(missing_arms "${SWARM%/bin/swarm.sh}/commands/swarm.md" "${seen[@]+"${seen[@]}"}")"
if [[ -n "${missing}" ]]; then echo "FAIL steps recorded from next with no arm in commands/swarm.md: ${missing//$'\n'/ }"; fails=$((fails + 1)); fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
