#!/usr/bin/env bash
# merge_rules_gates_test.sh — merge_rules_test.sh's cases on merge's stage gate, its hold on a PR whose
# merge of the base dropped a base line, the hold= field of a hold, the pull_request workflows merge
# waits on at the head (as wait-pr does), reads that fail on the network, the minor note, and the tests/
# files a port: true story's PR changes and its touches do not list. On merge_fixture.sh, as merge_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# origin's default branch is main, tagged v1.2.0, with the retro file a 1.2.0 to 1.3.0 release needs,
# as merge_rules_test.sh's cases have it from --release on (release_origin).
release_origin

# --- The stage gate (stage_gate, after epic_guard's ticket check): merge refuses a board or story PR
# that sets an epic active above the stage the base allows, whatever lead_epics says. gh reads each
# epic at main and the head (fx_at), as for the ticket (merge_rules_who_test.sh); the newest tag and
# the epics active on main are read in the project's clone after one fetch of main, here from stage.git,
# a base of its own whose history holds none of v1.2.0's tags. Each epic has a ticket (hld: hs,
# granting epics, or agreed: today), so only its stage can refuse it.
SGO="${ROOT}/stage.git"; SGC="${ROOT}/stage"
git init -q --bare "${SGO}"; git -C "${SGO}" symbolic-ref HEAD refs/heads/main
git init -q "${SGC}"; git -C "${SGC}" remote add origin "${SGO}"
# sg_main <epic file> <front-matter line>... — docs/epics/<epic file> on stage.git's main.
sg_main() {
  mkdir -p "${SGC}/docs/epics"; { echo ---; printf '%s\n' "${@:2}"; echo ---; } > "${SGC}/docs/epics/$1"
  git -C "${SGC}" add -A; git -C "${SGC}" -c user.name=t -c user.email=t@t commit -q -m "$1"; git -C "${SGC}" push -q origin HEAD:refs/heads/main
}
sg_tag() { git -C "${SGO}" -c tag.gpgsign=false tag "$1" main; }
sg_main s30a.md "status: active" "stage: v0.30.0" "hld: hs"
sg_main s31a.md "status: draft" "stage: v0.31.0" "hld: hs"
sg_main s31n.md "status: draft" "stage: v0.31.0"
git -C "${P}" remote set-url origin "${SGO}"
# sg <epics> [config line]... — epr, with HLD hs agreed and granting epics at main and the head.
sg() { epr "$@"; fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"; }
# sl <epic> <S> <tag part> <P> — the refusal up to its exit.
sl() { echo "--board: $1 goes active at stage v$2, above what main allows ($3, below v$4, and no v$2 epic active there); "; }
SSTEP="commit it as status: draft: next's stage step sets it active once"
# both <case> <text> <setup> — run <setup> and merge --board, refused saying <text>; then the same with
# lead_epics = on, which <setup> passes on to sg as a config line.
both() {
  local le
  for le in "" "lead_epics = on"; do "$3" ${le:+"${le}"}; merge --board "${URL}"; refused "$1${le:+, ${le}}" "$2"; done
}
v020() { sg e1 "$@"; fx_at e1.md "${H1}" "status: active" "stage: v0.2.0" "hld: hs"; }
sg e1; fx_at e1.md "${H1}" "status: active" "stage: v0.1.0" "hld: hs"; merge --board "${URL}"
board_merged "--board, stage v0.1.0 on a base with no v-tag"
both "--board, stage v0.2.0 on a base with no v-tag" "$(sl e1 0.2.0 "no v<x.y.z> tag found" 0.1.0)${SSTEP} v0.1.0 is tagged" v020
sg_tag v0.29.1
MISREAD="$(sl s31a 0.31.0 "newest tag v0.29.1" 0.30.0)${SSTEP} v0.30.0 is tagged"
# shellcheck disable=SC2120 # both passes it lead_epics = on
misread() { sg s31a "$@"; fx_at s31a.md main "status: draft" "stage: v0.31.0" "hld: hs"; fx_at s31a.md "${H1}" "status: active" "stage: v0.31.0" "hld: hs"; }
both "--board, the misread: a v0.31.0 draft set active beside an active v0.30.0 epic, tag v0.29.1" "${MISREAD}" misread
check "--board, the misread: the whole line" grep -qxF "swarm: merge: ${MISREAD}" "${ROOT}/out"
sg s30a; fx_at s30a.md main "status: active" "stage: v0.30.0" "hld: hs"; fx_at s30a.md "${H1}" "status: active" "stage: v0.31.0" "hld: hs"
merge --board "${URL}"; refused "--board, an active v0.30.0 epic moved to stage v0.31.0, tag v0.29.1" \
  "$(sl s30a 0.31.0 "newest tag v0.29.1" 0.30.0)${SSTEP} v0.30.0 is tagged"
epr "p30a p30b p31a"; fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"
fx_at p30a.md "${H1}" "status: active" "stage: v0.30.0" "hld: hs"; fx_at p30b.md "${H1}" "status: active" "stage: v0.30.0" "hld: hs"
fx_at p31a.md "${H1}" "status: draft" "stage: v0.31.0" "hld: hs"; merge --board "${URL}"
board_merged "--board, the plan shape: v0.30.0 epics active beside a v0.31.0 draft, tag v0.29.1"
sg s31n; fx_at s31n.md main "status: draft" "stage: v0.31.0"; fx_at s31n.md "${H1}" "status: active" "stage: v0.31.0" "agreed: $(day 0)"
merge --board "${URL}"; refused "--board, an agree PR for a v0.31.0 epic under no HLD, tag v0.29.1" \
  "$(sl s31n 0.31.0 "newest tag v0.29.1" 0.30.0)commit it as status: draft, then run /swarm-dev:epic s31n again once v0.30.0 is tagged"
malformed() { sg e1 "$@"; fx_at e1.md "${H1}" "status: active" "stage: v0.31" "hld: hs"; }
both "--board, a malformed stage:" "--board: e1 goes active with stage: v0.31, which is not v<x.y.z>; fix the line, or commit it as status: draft" malformed
v100() { sg e1 "$@"; fx_at e1.md "${H1}" "status: active" "stage: v1.0.0" "agreed: $(day 0)"; }
both "--board, stage v1.0.0 against tag v0.29.1" \
  "$(sl e1 1.0.0 "newest tag v0.29.1" 0.31.0)commit it as status: draft, then run /swarm-dev:epic e1 again once v0.31.0 is tagged" v100
sg e1; fx_at e1.md "${H1}" "status: active" "hld: hs"; merge --board "${URL}"; board_merged "--board, an epic with no stage: set active"
# A story PR's line has no --board: prefix.
fresh; fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"; echo 2 > "${FX}/nfiles"
echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/s31a.md","status":"modified"}]' > "${FX}/files"
fx_at s31a.md main "status: draft" "stage: v0.31.0" "hld: hs"; fx_at s31a.md "${H1}" "status: active" "stage: v0.31.0" "hld: hs"; merge "${URL}"
refused "a story PR that sets a v0.31.0 epic active, tag v0.29.1" "${MISREAD#--board: }"
check "a story PR that sets a v0.31.0 epic active: the line has no --board: prefix" grep -qxF "swarm: merge: ${MISREAD#--board: }" "${ROOT}/out"
# codex's interval: the v0.30.0 epic is done and v0.30.0 is not tagged yet.
sg_main s30a.md "status: done" "stage: v0.30.0" "hld: hs"
both "--board, codex's interval: no v0.30.0 epic left, tag v0.29.1, a v0.31.0 epic set active" "${MISREAD}" misread
# A v0.31.0 epic already active on main lets a second one go active.
sg_main s31x.md "status: active" "stage: v0.31.0" "hld: hs"
# shellcheck disable=SC2119 # no config line
misread; merge --board "${URL}"; board_merged "--board, a second v0.31.0 epic set active beside one active on main"
# The fetch is made only for an epic going active with a stage:, and a failed one refuses with git's reason.
git -C "${P}" remote set-url origin "${ROOT}/none.git"
sg e1; fx_at e1.md "${H1}" "status: active" "hld: hs"; merge --board "${URL}"; board_merged "--board, an epic with no stage: set active, origin unreachable"
# shellcheck disable=SC2119 # no config line
misread; merge --board "${URL}"
refused "--board, a staged epic set active, origin unreachable" "--board: cannot fetch origin/main (fatal: "
check "--board, a staged epic set active, origin unreachable: says what is unknown" \
  said "), so whether ${URL} sets an epic active above the stage main allows is unknown"
# The fetch stops after BASE_MOVED_WAIT: an origin that never answers (ssh here, its command a sleep)
# refuses within it, saying the fetch timed out. GIT_SSH_VARIANT skips git's ssh -G probe, which would
# be the sleep itself; git starts the real ssh in the moment the KILL takes to reach it, and that one
# would outlive the test.
git -C "${P}" remote set-url origin "ssh://stall.invalid/x.git"
# shellcheck disable=SC2119 # no config line
misread; t0=${SECONDS}; merge GIT_SSH_VARIANT=simple "GIT_SSH_COMMAND=sleep 60; :" SWARM_BASE_MOVED_WAIT=5 --board "${URL}"
refused "--board, a staged epic set active, origin's fetch hanging" "--board: cannot fetch origin/main (the fetch timed out after 5s)"
check "--board, a staged epic set active, origin's fetch hanging: stops within 40 s" test $((SECONDS - t0)) -lt 40
git -C "${P}" remote set-url origin "${ROOT}/origin.git"; git -C "${P}" fetch -q origin "+refs/heads/main:refs/remotes/origin/main"
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"
(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" status > "${ROOT}/out" 2>&1) || true
check "status lists it as awaiting your merge (costs money) under merge = agent" said "awaiting your merge (costs money): s ${URL}"
# conduct writes the brief before it opens a workspace, which a failing herdr then refuses.
cp "${REPO}/tests/claude_stub.sh" "${ROOT}/bin/claude"; touch "${ROOT}/agents.fail"
mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
for c in e --backlog; do
  b="${P}/.swarm/briefs/conduct-${c#--}.md"; rm -f "${b}"
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" conduct "${c}" >/dev/null 2>&1) || true
  check "the ${c#--} conductor's brief (merge = agent) names costs: money" grep -qF 'costs: money' "${b}"
  check "the ${c#--} conductor's brief (merge = agent) has the review agent leave such a PR for the user" grep -qF 'and its review agent leaves the PR there' "${b}"
  # The review agent hands such a PR over: a brief that again has the conductor run review and close
  # the builder itself drives the PR beside its review agent.
  # shellcheck disable=SC2016 # the backticks are the brief's
  check "the ${c#--} conductor's brief (merge = agent) never hands such a PR over or closes its builder itself" \
    bash -c '! grep -qF "and \`swarm.sh close <slug>\`, never \`swarm.sh merge\`" "$1"' _ "${b}"
  # shellcheck disable=SC2016 # the backticks are the brief's
  check "the ${c#--} conductor's brief (merge = agent) reports, not waits, on a strict refusal ending (costs money)" \
    grep -qF 'If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it' "${b}"
  check "the ${c#--} conductor's brief (merge = agent) treats every PR merge holds as the user's" \
    grep -qF 'as it does every PR merge holds' "${b}"
done
check "the epic conductor's brief (merge = agent) never finishes the epic under a story still in review" \
  grep -qF 'Never finish the epic while a story' "${P}/.swarm/briefs/conduct-e.md"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the epic conductor's brief (merge = agent) puts such an epic in review, so reconcile finishes it after the user's merge" \
  grep -qF 'run `swarm.sh review <epic> <every PR URL still waiting>`' "${P}/.swarm/briefs/conduct-e.md"
rm -rf "${P}/docs/epics" "${ROOT}/agents.fail"
# step <from> <to> — plan-epic.md from the line holding <from> up to the one holding <to>.
step() { awk -v from="$1" -v to="$2" 'index($0, to) { on = 0 } index($0, from) { on = 1 } on' "${REPO}/commands/plan-epic.md"; }
check "plan-epic's small path names costs: money" grep -qF 'costs: money' <<< "$(step '**0. Size**' '**1. Survey**')"
check "plan-epic's decompose brief names costs: money" grep -qF 'costs: money' <<< "$(step '**2. Decompose**' '**3. Verify**')"
# shellcheck disable=SC2016 # the backticks are plan-epic's
check "plan-epic's critic brief names costs: money" grep -qF 'costs: money' <<< "$(step 'one `critic`' '**Then report**')"

# --- Dropped base lines (#693): merge holds a PR whose own merge of the base dropped a base line, at the
# pinned head, and records the hold on the item in review. dropped-lines reads ${ROOT}/r, the clone of o/r
# beside the project (repos_dir is the project's parent), whose origin is the bare ${ROOT}/o/r.git. W, a
# work repo, pushes main there. From main0, main replaces f's three with three-main and main-added, and
# 'x | y.md''s b with b-main and main-row. DROP, a branch that replaced three with three-pr, merges main
# and drops main-added; CLEAN does the same and keeps every line; PIPE replaced b with b-pr and drops
# main-row.
OR="${ROOT}/o/r.git"; W="${ROOT}/w"; PIPEF='x | y.md'; U8="${URL%/*}/8"; ST="${P}/.swarm/board-state/stories/s"
HELD_TAIL="the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"
wg() { GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -c user.name=t -c user.email=t@t "$@"; }
# wput <file> <line>... — W's <file> holds the lines, committed on the branch checked out.
wput() { printf '%s\n' "${@:2}" > "${W}/$1"; wg -C "${W}" add -A; wg -C "${W}" commit -qm "$1"; }
# remerge <branch> <file> <line>... — on <branch>, merge main with <file> resolved to the lines; prints its SHA.
remerge() {
  wg -C "${W}" checkout -q "$1"; wg -C "${W}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
  printf '%s\n' "${@:3}" > "${W}/$2"; wg -C "${W}" add -A; wg -C "${W}" commit -q --no-edit; wg -C "${W}" rev-parse HEAD
}
wg init -q -b main "${W}"; mkdir -p "${ROOT}/o"; wg init -q --bare "${OR}"
wput f one two three four five; wput "${PIPEF}" a b c
for b in drop clean pipe; do wg -C "${W}" branch "${b}"; done
wput f one two three-main main-added four five; wput "${PIPEF}" a b-main main-row c
wg -C "${W}" push -q "${OR}" main; wg clone -q "${OR}" "${ROOT}/r"
wg -C "${W}" checkout -q drop; wput f one two three-pr four five
DROP="$(remerge drop f one two three-pr three-main four five)"
wg -C "${W}" checkout -q clean; wput f one two three-pr four five
CLEAN="$(remerge clean f one two three-pr three-main main-added four five)"
wg -C "${W}" checkout -q pipe; wput "${PIPEF}" a b-pr c
PIPE="$(remerge pipe "${PIPEF}" a b-pr b-main c)"
# A git that says it is 2.35.0 and is the real git for anything else.
mkdir -p "${ROOT}/oldgit"
# shellcheck disable=SC2016 # the stub's own arguments
printf '#!/bin/sh\ncase "$1" in version|--version) echo "git version 2.35.0" ;; *) exec "%s" "$@" ;; esac\n' "$(command -v git)" > "${ROOT}/oldgit/git"
chmod +x "${ROOT}/oldgit/git"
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
# prot [file] — the protected: entries in s's board state (or [file]), one a line, each entry's time taken out.
prot() {
  { awk 'index($0, "protected: ") == 1 { n = split(substr($0, 12), e, / \| /); for (i = 1; i <= n; i++) print e[i] }' "${1:-${ST}}" 2>/dev/null || true; } \
    | sed -E 's/^([^ ]+ [^ ]+) [0-9]+ /\1 /'
}
commits_read() { grep -q 'pulls/7/commits' "${ROOT}/gh.log"; }

fresh; pr_head "${DROP}"; merge "${URL}"
refused "dropped lines: a story PR whose builder merge dropped a base line" \
  "merge: held: s (dropped base lines: 1, first f: main-added); ${HELD_TAIL}"
is "dropped lines: the hold is recorded on the item's protected: state at that head" \
  "${URL} ${DROP} dropped base lines: 1, first f: main-added" "$(prot)"
# The same story, its builder's merge redone to keep every line: it merges, and the record is gone by
# the merge (read as gh pr merge runs, before reconcile clears the story's state).
printf 'cp "%s" "%s" 2>/dev/null || :\n' "${ST}" "${ROOT}/st.at-merge" > "${FX}/on-merge"; rm -f "${ROOT}/st.at-merge"
: > "${ROOT}/gh.log"; pr_head "${CLEAN}"; merge "${URL}"
is "dropped lines: the same story at a head whose merge drops nothing: exits 0" 0 "${rc}"
check "dropped lines: the same story at a head whose merge drops nothing: merged" merged
check "dropped lines: the same story at a head whose merge drops nothing: its commits were read" commits_read
is "dropped lines: the same story at a head whose merge drops nothing: no protected: entry at the merge" "" "$(prot "${ROOT}/st.at-merge")"
# Under an HLD granting merge (merge = human) the hold is the same, and only dropped_hold's pass drops
# the record: protected_hold runs under merge = agent alone.
granted merge; pr_head "${DROP}"; merge "${URL}"
refused "dropped lines under an HLD granting merge" "merge: held: s (dropped base lines: 1, first f: main-added); ${HELD_TAIL}"
printf 'cp "%s" "%s" 2>/dev/null || :\n' "${ST}" "${ROOT}/st.at-merge" > "${FX}/on-merge"; rm -f "${ROOT}/st.at-merge"
pr_head "${CLEAN}"; merge "${URL}"
is "dropped lines under an HLD granting merge, the head redone: merges, its record dropped by the merge" "0|" "${rc}|$(prot "${ROOT}/st.at-merge")"
check "dropped lines under an HLD granting merge, the head redone: merged" merged
rm -rf "${P}/docs/hld" "${P}/docs/epics"
# dropped-lines cannot check (git below 2.36): held, saying why, and recorded.
fresh; pr_head "${DROP}"; merge PATH="${ROOT}/oldgit:${ROOT}/bin:${PATH}" "${URL}"
refused "dropped lines unchecked: git 2.35" \
  "merge: held: s (dropped base lines unchecked: git 2.35.0 is below 2.36, the first with git show --remerge-diff, which the scan of ${URL}'s merges reads: update git); the user checks the merge by hand and merges it, or runs swarm.sh merge again"
is "dropped lines unchecked: git 2.35: recorded" \
  "${URL} ${DROP} dropped base lines unchecked: git 2.35.0 is below 2.36, the first with git show --remerge-diff, which the scan of ${URL}'s merges reads: update git" "$(prot)"
# gh failing on the PR's commits: held unchecked, saying so, with no fetch.
fresh; pr_head "${DROP}"; echo '[' > "${FX}/prcommits.fail"; merge "${URL}"
refused "dropped lines unchecked: gh cannot list the PR's commits" "merge: held: s (dropped base lines unchecked: gh cannot list ${URL}'s commits: gh: HTTP 502); "
# gh printing a hint on stderr beside a good commit list is no part of the list: the hold reads stdout
# alone (rent: with 2>&1 the hint line fails the sha check and the PR is held as unchecked), and with
# a failure the hint is above gh's error, which the hold still names.
HINT="hint: gh is running under an agent"
fresh; pr_head "${CLEAN}"; echo "${HINT}" > "${FX}/prcommits.hint"; merge "${URL}"
is "dropped lines: gh's hint on stderr beside the PR's commits: exits 0" 0 "${rc}"
check "dropped lines: gh's hint on stderr beside the PR's commits: merged" merged
fresh; pr_head "${DROP}"; echo "${HINT}" > "${FX}/prcommits.hint"; echo '[' > "${FX}/prcommits.fail"; merge "${URL}"
refused "dropped lines unchecked: gh cannot list the PR's commits, a hint beside its error"   "merge: held: s (dropped base lines unchecked: gh cannot list ${URL}'s commits: gh: HTTP 502); "
# gh lists the PR's commits without the pinned head while gh pr view still reads it: a stale list, as it
# was before the builder's merge, with no merge in it. Held unchecked, since the list cannot vouch for
# that head. (A head that moved passes this read: merge's --match-head-commit stops it, merge_test's
# changed head.)
fresh; pr_head "$(wg -C "${W}" rev-parse "${DROP}^1")"; cp "${FX}/prcommits" "${ROOT}/stale.commits"
pr_head "${DROP}"; cp "${ROOT}/stale.commits" "${FX}/prcommits"
merge "${URL}"
refused "dropped lines unchecked: gh's list of the PR's commits lacks the pinned head" \
  "merge: held: s (dropped base lines unchecked: gh's list of ${URL}'s commits does not hold its head ${DROP:0:7} yet); "
# A moved head: refs/pull/7/head is another commit than the pinned head. Refused for a new review, not
# held, and nothing recorded.
fresh; pr_head "${DROP}"; wg -C "${W}" push -q -f "${OR}" "${CLEAN}:refs/pull/7/head"; merge "${URL}"
refused "dropped lines: a head that moved on GitHub" \
  "merge: the head of ${URL} on GitHub (refs/pull/7/head) is ${CLEAN:0:7}, not ${DROP:0:7}, the head merge checked for dropped base lines: review the new head"
check "dropped lines: a head that moved on GitHub: not held" bash -c "! grep -q 'held:' '${ROOT}/out'"
is "dropped lines: a head that moved on GitHub: nothing recorded" "" "$(prot)"
# A dropped line in a file whose name holds ' | ': the held: line shows it as it is, and the record keeps
# it whole, every | made ¦, beside the item's other PR's entry.
fresh; item s "status: review" "prs: ${URL} ${U8}"; mkdir -p "${ST%/*}"
printf 'protected: %s %s 1 changes hooks/x.sh\n' "${U8}" "${H1}" > "${ST}"
pr_head "${PIPE}"; merge "${URL}"
refused "dropped lines in a file named 'x | y.md'" "merge: held: s (dropped base lines: 1, first x | y.md: main-row); ${HELD_TAIL}"
is "dropped lines in a file named 'x | y.md': recorded whole, beside the other PR's entry" \
  "${U8} ${H1} changes hooks/x.sh"$'\n'"${URL} ${PIPE} dropped base lines: 1, first x ¦ y.md: main-row" "$(prot)"
# --board: the same check and line, under the URL, and no board state.
fresh; rm "${S}"; pr_head "${DROP}"; merge --board "${URL}"
refused "dropped lines: a --board PR" "merge: held: ${URL} (dropped base lines: 1, first f: main-added); ${HELD_TAIL}"
check "dropped lines: a --board PR: no board state written" bash -c "! grep -rqs 'dropped base lines' '${P}/.swarm/board-state'"
# A story PR deletes its own story file: main gains docs/stories/s.md, main adds `fix: true` to it (as board
# PR #1002 did), and OWNS's merge of main deletes it, which no commit of the PR's own did. merge passes
# --story s, so that line is no drop and it merges. In a repo gh does not name the project's, or as a
# --board PR, with no story, the line holds it.
wg -C "${W}" checkout -q main; mkdir -p "${W}/docs/stories"; wput docs/stories/s.md 'status: ready' x
wg -C "${W}" checkout -q -b ownstory; wput ownwork w
wg -C "${W}" checkout -q main; wput docs/stories/s.md 'status: ready' 'fix: true' x; wg -C "${W}" push -q "${OR}" main
wg -C "${W}" checkout -q ownstory; wg -C "${W}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
rm -f "${W}/docs/stories/s.md"; wg -C "${W}" add -A; wg -C "${W}" commit -q --no-edit; OWNS="$(wg -C "${W}" rev-parse HEAD)"
fresh; pr_head "${OWNS}"; merge "${URL}"
is "dropped lines: a story PR whose head deletes its own story file, a base line of it gone with it: exits 0" 0 "${rc}"
check "dropped lines: a story PR whose head deletes its own story file: merged" merged
fresh; echo '{"nameWithOwner":"o/board"}' > "${FX}/origin"; pr_head "${OWNS}"; merge "${URL}"
refused "dropped lines: the same story PR in a repo that is not the board's (gh names the project's o/board)" \
  "merge: held: s (dropped base lines: 1, first docs/stories/s.md: fix: true); ${HELD_TAIL}"
fresh; rm "${S}"; pr_head "${OWNS}"; merge --board "${URL}"
refused "dropped lines: the same head as a --board PR" \
  "merge: held: ${URL} (dropped base lines: 1, first docs/stories/s.md: fix: true); ${HELD_TAIL}"

# --- Hold fields: each hold for the user writes its kind as the merge line's hold= field, which flow's
# merges section counts by; a refusal that is no hold has no field. fields() is events_outcome.py's reader.
# hold_fields — the key=value fields of the last merge line in events.tsv, space-separated, sorted.
hold_fields() {
  awk -F'\t' '$2 == "merge"' "${P}/.swarm/events.tsv" | tail -1 | python3 -c 'import sys; sys.path.insert(0, sys.argv[1])
from events_outcome import fields
print(" ".join(sorted(k + "=" + v for k, v in fields(sys.stdin.readline().rstrip("\n").split("\t")).items())))' "${SWARM%/*}/lib" | no_version
}
fresh; echo '[{"filename":"hooks/x.sh","status":"modified"}]' > "${FX}/files"; merge "${URL}"
refused "hold field: a protected path" "held: s changes hooks/x.sh, which only the user merges"
is "hold field: a protected path writes hold=protected" hold=protected "$(hold_fields)"
fresh; item s "status: review" "prs: ${URL}" "costs: money"; merge "${URL}"
refused "hold field: a costs: line" "held: s costs money"
is "hold field: a costs: line writes hold=money" hold=money "$(hold_fields)"
fresh; pr_head "${DROP}"; merge "${URL}"
refused "hold field: dropped base lines" "merge: held: s (dropped base lines: 1, first f: main-added)"
is "hold field: dropped base lines writes hold=dropped-lines" hold=dropped-lines "$(hold_fields)"
fresh; item s "status: ready" "prs: ${URL}"; merge "${URL}"
refused "hold field: a refusal that is no hold" "s is ready, not review"
is "hold field: a refusal that is no hold has no field" "" "$(hold_fields)"

# --- The head's expected workflows: merge reads the head as wait-pr does, with the PR's base, number and
# changed file count, so a workflow that a pull_request into main runs, with no run on the head, is pending,
# though every check run there is green. If merge_pr's ci_gate head call drops those three, the refusals
# below go green and merge reaches pr merge.
# pr_wf — at ${H1} .github/workflows lists pr.yml, which every pull_request into main runs, beside ci.yml
# (types [closed] alone, so not waited on). pr_run <status> [conclusion] — pr.yml's pull_request run on ${H1}.
pr_wf() {
  echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"},{"name":"pr.yml","path":".github/workflows/pr.yml","type":"file"}]' > "${FX}/workflows.${H1}"
  printf 'name: pr\non:\n  pull_request:\n    branches: [main]\n' > "${FX}/wf.pr.yml"
}
pr_run() {
  local c=null; [[ -z "${2:-}" ]] || c="\"$2\""
  printf '{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"%s","conclusion":%s,"html_url":"u"}' "${H1}" "$1" "${c}"
}
fresh; pr_wf; wfruns "${FX}/${H1}.runs"; merge "${URL}"
refused "a green head with no run of a pull_request workflow" "the head 1111111 is not green: .github/workflows/pr.yml (no run on 1111111)"
fresh; pr_wf; wfruns "${FX}/${H1}.runs" "$(pr_run in_progress)"; merge "${URL}"
refused "a green head whose pull_request workflow is still running" "the head 1111111 is not green: .github/workflows/pr.yml (in_progress)"
fresh; pr_wf; wfruns "${FX}/${H1}.runs" "$(pr_run completed success)"; merge "${URL}"
is "a head whose every expected workflow ran green merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "a head whose every expected workflow ran green: merge read its workflow runs" grep -qF "actions/runs?head_sha=${H1}" "${ROOT}/gh.log"
fresh; rm "${S}"; pr_wf; wfruns "${FX}/${H1}.runs"; merge --board "${URL}"
refused "--board, a green head with no run of a pull_request workflow" "the head 1111111 is not green: .github/workflows/pr.yml (no run on 1111111)"
# A workflow whose triggers ci_gate cannot read is not waited on: the merge goes ahead and prints wait-pr's
# line for it. If merge drops ci_gate's second line, the check on it goes red.
fresh; echo '[{"name":"bad.yml","path":".github/workflows/bad.yml","type":"file"}]' > "${FX}/workflows.${H1}"
printf 'on: {pull_request: {branches: [main]}}\n' > "${FX}/wf.bad.yml"; merge "${URL}"
is "a head workflow whose triggers are not read: it merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "a head workflow whose triggers are not read: merge prints wait-pr's not waited on: line" \
  grep -q '^not waited on: .github/workflows/bad.yml (triggers not read: ' "${ROOT}/out"

# --- Reads that fail on the network: when gh fails with no HTTP status (here a read timeout, as on
# 2026-12-05), merge reads the head's CI again (ci_green), and the PR's commits for the dropped-lines
# check (merge_gh), 3 tries in all. If either stops retrying, the cases that time out once refuse; if
# the last try's refusal goes back to "is not green", the every-try cases go red. An HTTP error, and a
# red check whose name holds a network word, are read once: if net_read retries them, they merge or
# refuse as unread.
NET='Get "https://api.github.com/repos/o/r/x": read tcp 10.0.0.2:50001->140.82.112.6:443: read: operation timed out'
reads() { local n=0; [[ ! -e "${FX}/$1.n" ]] || n="$(cat "${FX}/$1.n")"; echo "${n}"; } # <fixture> — gh's reads of it
net_fails() { local i; for i in 1 2 3 4; do echo "${NET}" > "${FX}/$1.${i}.fail"; done; } # <fixture> — every read times out
fresh; echo "${NET}" > "${FX}/${H1}.checks.1.fail"; merge "${URL}"
is "the head's check runs time out once, then answer green: it merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
is "the head's check runs time out once: read twice" 2 "$(reads "${H1}.checks")"
fresh; net_fails "${H1}.checks"; merge "${URL}"
refused "the head's check runs time out every try" \
  "merge: cannot tell whether the head 1111111 is green: the read failed on the network after 3 tries: error gh api "
check "the head's check runs time out every try: names gh's timeout and says to run it again" said "read: operation timed out; run swarm.sh merge again"
check "the head's check runs time out every try: never calls the head red" bash -c "! grep -q 'is not green' '${ROOT}/out'"
is "the head's check runs time out every try: read 3 times" 3 "$(reads "${H1}.checks")"
for e in "Not Found (HTTP 404)" "Validation Failed (HTTP 422)" "API rate limit exceeded for user ID 1. (HTTP 403)" "Gateway Timeout (HTTP 504)"; do
  fresh; echo "gh: ${e}" > "${FX}/${H1}.checks.1.fail"; merge "${URL}"
  refused "the head's check runs fail with ${e}" "merge: the head 1111111 is not green: error gh api "
  check "the head's check runs fail with ${e}: says so" said "gh: ${e}"
  is "the head's check runs fail with ${e}: read once" 1 "$(reads "${H1}.checks")"
done
fresh; checks "${FX}/${H1}.checks" "$(run timeout-check completed failure)"; merge "${URL}"
refused "a red check named timeout-check" "merge: the head 1111111 is not green: timeout-check (failure)"
is "a red check named timeout-check: read once" 1 "$(reads "${H1}.checks")"
# head_green reads the head by GraphQL first (${FX}/gq): its REST read of the head's workflows times out
# once, so the poll answers ci_gate's error with gh's network line, and merge reads the head again by
# ci_green, which reads the workflows a second time, green. If head_green stops reading that line as one
# on the network (net_error), merge refuses the head as not green on the poll's error.
fresh; : > "${FX}/gq"; echo "${NET}" > "${FX}/workflows.${H1}.1.fail"; merge "${URL}"
is "head_green's GraphQL read fails on the network: it merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "head_green's GraphQL read fails on the network: merge read the head by GraphQL" grep -qF statusCheckRollup "${ROOT}/gh.log"
is "head_green's GraphQL read fails on the network: the head's workflows read twice" 2 "$(reads "workflows.${H1}")"
# The PR's commits: the hold's own list (read 1), then dropped-lines' list (read 2) for a head with a merge.
fresh; pr_head "${CLEAN}"; echo "${NET}" > "${FX}/prcommits.1.fail"; merge "${URL}"
is "the hold's read of the PR's commits times out once: it merges" 0 "${rc}"
is "the hold's read of the PR's commits times out once: read 3 times in all" 3 "$(reads prcommits)"
fresh; pr_head "${CLEAN}"; echo "${NET}" > "${FX}/prcommits.2.fail"; merge "${URL}"
is "dropped-lines' read of the PR's commits times out once: it merges" 0 "${rc}"
is "dropped-lines' read of the PR's commits times out once: read 3 times in all" 3 "$(reads prcommits)"
fresh; pr_head "${CLEAN}"; net_fails prcommits; merge "${URL}"
refused "the PR's commits time out every try" \
  "merge: held: s (dropped base lines unchecked: gh cannot list ${URL}'s commits: the read failed on the network after 3 tries: ${NET}); "
is "the PR's commits time out every try: read 3 times" 3 "$(reads prcommits)"

# --- The minor note: in the plugin's own repo, a story PR whose story has neither fix: true nor
# port: true merges with a note, printed before the merge, that the next release after it is a minor,
# as the retro gate would refuse a patch. If merge_pr stops calling minor_note, the first case goes red;
# if minor_note stops reading either key, or the tests-only rule, a case after it does.
# own_story [front-matter line]... — fresh, in the plugin's own repo, story s in review listing ${OWN}.
own_story() { fresh; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"; item s "status: review" "prs: ${OWN}" "$@"; }
NOTE="note: s has no fix: true or port: true, so the next release after it is a minor"
own_story; merge "${OWN}"
is "the minor note, a story with neither flag: exits 0" 0 "${rc}"
check "the minor note, a story with neither flag: merged" merged
check "the minor note, a story with neither flag: prints the note naming the slug" said "${NOTE}"
is "the minor note, a story with neither flag: the note comes before the merge" "note:|merged:" "$(grep -oE '^(note|merged):' "${ROOT}/out" | paste -sd'|' -)"
for flag in "port: true" "fix: true # a fix, with a comment"; do
  own_story "${flag}"; merge "${OWN}"
  is "the minor note, a story with ${flag}: exits 0" 0 "${rc}"
  check "the minor note, a story with ${flag}: merged" merged
  check "the minor note, a story with ${flag}: no note" bash -c "! grep -qF 'note: s has' '${ROOT}/out'"
done
own_story "port: yes"; merge "${OWN}"
check "the minor note, a story with port: yes, not true: prints the note" said "${NOTE}"
# A change only under tests/ and the board ships as a patch in the plugin's own repo: no note.
own_story; echo '[{"filename":"tests/a_test.sh","status":"modified"},{"filename":"docs/stories/s.md","status":"removed"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge "${OWN}"
check "the minor note, a tests-only change: merged" merged
check "the minor note, a tests-only change: no note" bash -c "! grep -qF 'note: s has' '${ROOT}/out'"
# Another repo's release has no port: true and no tests-only rule, and this note is the plugin's own.
fresh; merge "${URL}"
check "the minor note, a story with neither flag in another repo: merged" merged
check "the minor note, a story with neither flag in another repo: no note" bash -c "! grep -qF 'note: s has' '${ROOT}/out'"

# --- Unlisted test files: in the plugin's own repo, the PR of a port: true story that changes a tests/
# file the story's touches on the base do not list is refused before it merges, as the patch gate would
# refuse the next patch over it (port_unlisted). ${OWNO} is the origin of the plugin's own repo, the
# project's from here on, and ${OWNW} the work repo that pushes to it. If merge_pr stops calling port_unlisted the
# refusals go red; if the rule stops passing a fix: true story or a tests-only PR, or a failed read starts
# to refuse, a case after them does.
OWNO="${ROOT}/${OWN_REPO}.git"; OWNW="${ROOT}/ownw"
mkdir -p "${OWNO%/*}"; wg init -q --bare "${OWNO}"; wg init -q -b main "${OWNW}"; git -C "${P}" remote set-url origin "${OWNO}"
# own_main <front-matter line>... — origin's main holds story s with those lines, as a board PR leaves it.
own_main() {
  wg -C "${OWNW}" checkout -q main 2>/dev/null || true; mkdir -p "${OWNW}/docs/stories"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# s"; } > "${OWNW}/docs/stories/s.md"
  wg -C "${OWNW}" add -A; wg -C "${OWNW}" commit -q --allow-empty -m board; wg -C "${OWNW}" push -q -f "${OWNO}" main
}
# own_pr <file>... — PR 7 is a branch off main that changes the files and deletes story s; sets PRH, its head.
own_pr() {
  local p
  wg -C "${OWNW}" checkout -q -B story/s main; rm "${OWNW}/docs/stories/s.md"
  mkdir -p "${OWNW}/bin" "${OWNW}/tests"; for p in "$@"; do echo pr >> "${OWNW}/${p}"; done
  wg -C "${OWNW}" add -A; wg -C "${OWNW}" commit -q -m pr; own_head
}
# own_head — the work repo's HEAD is PR 7's head on origin.
own_head() { PRH="$(wg -C "${OWNW}" rev-parse HEAD)"; wg -C "${OWNW}" push -q -f "${OWNO}" "HEAD:refs/pull/7/head"; }
# own_green [front-matter line]... — own_story, with PR 7 at ${PRH}, green, on branch story/s.
own_green() {
  own_story "$@"; echo story/s > "${FX}/headref"; echo "${PRH}" > "${FX}/head"; echo '[]' > "${FX}/workflows.${PRH}"
  checks "${FX}/${PRH}.checks" "$(run test completed success)"; statuses "${FX}/${PRH}.status"
}
quiet() { ! grep -qE "touches|^warning:" "${ROOT}/out"; }
# merged_quiet <case> — the last merge went through and said nothing of the touches.
merged_quiet() {
  is "unlisted test files, $1: exits 0" 0 "${rc}"; check "unlisted test files, $1: merged" merged
  check "unlisted test files, $1: no line on the touches" quiet
}
PORT=("kind: code" "port: true")
UNLISTED="merge: #7 changes tests/b_test.sh, tests/c_test.sh, not in docs/stories/s.md's touches on main, so merge --release would refuse the next patch: add each to the story's touches in a board PR, merge main into the PR's branch, and run swarm.sh merge again"
own_main "${PORT[@]}" "touches: [bin/x, tests/a_test.sh]"; own_pr bin/x tests/a_test.sh tests/b_test.sh tests/c_test.sh
own_green "port: true"; merge "${OWN}"
refused "unlisted test files, a port story's PR with two" "${UNLISTED}"
is "unlisted test files: the fetched refs are dropped" "" "$(wg -C "${P}" for-each-ref refs/swarm)"
own_green "port: true"; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ"}}}}' > "${FX}/mq"; merge "${OWN}"
refused "unlisted test files, a port story's PR with two, on a base with a merge queue" "${UNLISTED}"
# The board PR that lists them lands, and the base is merged into the PR: the same PR merges.
own_main "${PORT[@]}" "touches: [bin/x, tests/a_test.sh, tests/b_test.sh, tests/c_test.sh:case c]"
wg -C "${OWNW}" checkout -q story/s; wg -C "${OWNW}" merge -q main >/dev/null 2>&1 || wg -C "${OWNW}" rm -q docs/stories/s.md; wg -C "${OWNW}" commit -q -m "merge main"; own_head
own_green "port: true"; merge "${OWN}"; merged_quiet "the same PR once the base's touches name both"
own_main "${PORT[@]}" "touches: [bin/x]"; own_pr tests/b_test.sh
own_green "port: true"; merge "${OWN}"; merged_quiet "a port story's PR that changes only tests/ and the board"
own_main "kind: code" "fix: true" "touches: [bin/x]"; own_pr bin/x tests/b_test.sh
own_green "fix: true"; merge "${OWN}"; merged_quiet "a fix: true story's PR"
# A fix-main build: its branch is story/fix-main-<sha7>, and no such story is on origin's main.
own_main "${PORT[@]}" "touches: [bin/x]"; own_pr bin/x tests/b_test.sh
own_green; fix_pr "${OWN}" "${OWN_REPO} main"; echo "story/fix-main-${FIXSHA:0:7}" > "${FX}/headref"; merge "${OWN}"
merged_quiet "a fix-main build"; rm -f "${P}/docs/stories/fix-main-${FIXSHA:0:7}.md"
own_green "port: true"; rm "${S}"; merge --board "${OWN}"; merged_quiet "a --board PR"
fresh; item s "status: review" "prs: ${URL}" "port: true"; merge "${URL}"; merged_quiet "a port story's PR in another repo"
# A read that fails warns once and merges: the PR's head origin does not have (the diff), and a base with
# no story file (the touches).
WARN="warning: merge: cannot tell whether the story's touches list each tests/ file ${OWN} changes ("
warned() { # <case> <why>
  is "unlisted test files, $1: exits 0" 0 "${rc}"; check "unlisted test files, $1: merged" merged
  is "unlisted test files, $1: one warning" 1 "$(grep -c '^warning:' "${ROOT}/out" || true)"
  check "unlisted test files, $1: the warning says why" said "${WARN}$2"
}
PRH="${H1}"; own_green "port: true"; merge "${OWN}"; warned "the PR's diff cannot be read" "${OWN}'s head on "
wg -C "${OWNW}" checkout -q main; wg -C "${OWNW}" rm -q docs/stories/s.md; wg -C "${OWNW}" commit -q -m gone; wg -C "${OWNW}" push -q -f "${OWNO}" main
wg -C "${OWNW}" checkout -q story/s; own_head
own_green "port: true"; merge "${OWN}"; warned "the story's touches cannot be read" "git cannot read docs/stories/s.md at "

# A PR that conflicts with the base in a file merge does not resolve: git's tree for it is no answer.
own_main "${PORT[@]}" "touches: [bin/x]"; own_pr bin/x tests/b_test.sh
wg -C "${OWNW}" checkout -q main; mkdir -p "${OWNW}/bin"; echo main > "${OWNW}/bin/x"; own_main "${PORT[@]}" "touches: [bin/x]"
own_green "port: true"; merge "${OWN}"; warned "the PR conflicts with the base" "it conflicts with the base in bin/x)"
# A project whose origin is another repo: the release gate reads no story of this one there.
git -C "${P}" remote set-url origin "${OR}"
own_green "port: true"; merge "${OWN}"; warned "the project is another repo's clone" "${P}'s origin is ${OR} (o/r), not ${OWN_REPO})"

finish merge-rules
