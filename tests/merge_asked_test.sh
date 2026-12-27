#!/usr/bin/env bash
# merge_asked_test.sh — swarm.sh merge --asked-file: the user's own words, read from a file or stdin and
# never from the command line, on the run's merge lines in events.tsv, and the panes it refuses. On
# merge_fixture.sh, as merge_test.sh is. Each block below is one story's, so their cases never meet.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# The words as the user typed them, with what a shell or events.tsv would act on, and as merge cleans them.
MARKER="${ROOT}/marker"; TYPED="${ROOT}/typed"; BLANK="${ROOT}/blank"; CLAIMS="${P}/.swarm/merge-waiters"
# shellcheck disable=SC2016 # the backtick and the $( ) are the words
printf 'merge it:\tthe user merges it\nit waits on the user'\''s merge ~~ `touch %s` $(touch %s) "now"\n' "${MARKER}" "${MARKER}" > "${TYPED}"
WORDS="merge it: the user merges it it waits on the user's merge \`touch ${MARKER}\` \$(touch ${MARKER}) \"now\""
printf ' ~~ \n ~~ \n\n' > "${BLANK}"
# asked_lines — each events.tsv line with an asked= field, as `<command> <target> <outcome>|<the words, query-unescaped>`.
asked_lines() {
  python3 - "${P}/.swarm/events.tsv" <<'PY'
import sys, urllib.parse
for line in open(sys.argv[1], encoding="utf-8"):
    _, command, target, _, last = line.rstrip("\n").split("\t")
    outcome, _, tail = last.partition(" ~~ ")
    for field in tail.split(" "):
        if field.startswith("asked="):
            print(f"{command} {target} {outcome}|{urllib.parse.unquote_plus(field[len('asked='):])}")
PY
}
# no_gh — the last merge made no gh call.
no_gh() { [[ ! -s "${ROOT}/gh.log" ]]; }

# --- flag cases
fresh; merge --asked-file "${TYPED}" "${URL}"
is "--asked-file <file>: exits 0" 0 "${rc}"
check "--asked-file <file>: gh pr merge ran" merged
is "--asked-file <file>: the words are on the merge ok line, its outcome ok, and on no other" "merge s ok|${WORDS}" "$(asked_lines)"
check "--asked-file <file>: a main-ci line follows, with no asked=" logged '^main-ci '
check "--asked-file <file>: no shell ran the words" test ! -e "${MARKER}"

fresh; merge --asked-file - "${URL}" < "${TYPED}"
is "--asked-file -: exits 0" 0 "${rc}"
check "--asked-file -: gh pr merge ran" merged
is "--asked-file -: the same line from stdin" "merge s ok|${WORDS}" "$(asked_lines)"
check "--asked-file -: no shell ran the words" test ! -e "${MARKER}"

fresh; merge --asked-file "${BLANK}" "${URL}"
refused "--asked-file with only separators and newlines" "--asked-file: ${BLANK} holds no words once tabs, newlines and the field separator are taken out"
check "--asked-file with only separators and newlines: no gh call" no_gh
fresh; merge --asked-file "${ROOT}/gone" "${URL}"
refused "--asked-file with no such file" "--asked-file: cannot read ${ROOT}/gone: no such file or directory"
check "--asked-file with no such file: no gh call" no_gh
for o in --board --lead --release; do
  fresh; merge --asked-file "${TYPED}" "${o}" "${URL}"
  refused "--asked-file with ${o}" "--asked-file does not go with ${o}"
  check "--asked-file with ${o}: no gh call" no_gh
done

# From inside herdr: the lead's own pane, one this project did not start, merges; an agent's does not.
fresh; merge HERDR_ENV=1 HERDR_PANE_ID=w:lead --asked-file "${TYPED}" "${URL}"
is "--asked-file from the lead's own pane: exits 0" 0 "${rc}"
check "--asked-file from the lead's own pane: gh pr merge ran" merged

fresh; rm -rf "${CLAIMS}"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c --asked-file "${TYPED}" "${URL}"
WHY="pane w:c is a conductor's, and --asked-file merges only from the lead's own pane"
refused "--asked-file from a conductor's pane" "${WHY}"
check "--asked-file from a conductor's pane: no gh call" no_gh
check "--asked-file from a conductor's pane: no claim" test ! -e "${CLAIMS}"
is "--asked-file from a conductor's pane: the refusal carries the words" "merge ${URL} ${WHY}|${WORDS}" "$(asked_lines)"
fresh; merge HERDR_ENV=1 HERDR_PANE_ID=w:c "${URL}"
is "a conductor's pane without --asked-file: exits 0" 0 "${rc}"
check "a conductor's pane without --asked-file: gh pr merge ran" merged
check "a conductor's pane without --asked-file: a claim was made" test -e "${CLAIMS}"
is "a merge without --asked-file: no asked= field" "" "$(asked_lines)"

# reviewer — review-s's pane w:r: its tab record, herdr's agent in it and the newest agents.tsv line all name
# it. Each case sets it up anew, since a merge from it retires the agent.
reviewer() {
  printf 'w:r review-s\n' > "${P}/.swarm/state/r"; printf 'conduct-e w:c\nt w:b\nreview-s w:r\n' > "${ROOT}/agents"
  printf '2026-10-26\treview\treview-s\tclaude\tsonnet\thigh\t-\n' > "${P}/.swarm/agents.tsv"
}
fresh; reviewer; merge HERDR_ENV=1 HERDR_PANE_ID=w:r --asked-file "${TYPED}" "${URL}"
refused "--asked-file from review-s's pane" "review-s merges only story s's PR, never with --asked-file"
check "--asked-file from review-s's pane: no gh call" no_gh
fresh; reviewer; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
is "review-s's pane without --asked-file: exits 0" 0 "${rc}"
check "review-s's pane without --asked-file: gh pr merge ran" merged
rm -f "${P}/.swarm/state/r" "${P}/.swarm/agents.tsv"; printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"

# --- plugin cases
# o/r is not the plugin's own repo, so no protected hold is what refuses these.
BUMP="--asked-file: ${URL} changes .claude-plugin/plugin.json; a version bump merges with swarm.sh merge --release"
# plugin_case <what the PR does> <its one file, as gh lists it> — refused with --asked-file, merged without it.
plugin_case() {
  fresh; echo "[$2]" > "${FX}/files"; merge --asked-file "${TYPED}" "${URL}"
  refused "--asked-file, a PR that $1" "${BUMP}"
  is "--asked-file, a PR that $1: the refusal carries the words" "merge s ${BUMP}|${WORDS}" "$(asked_lines)"
  fresh; echo "[$2]" > "${FX}/files"; merge "${URL}"
  is "no --asked-file, a PR that $1: exits 0" 0 "${rc}"
  check "no --asked-file, a PR that $1: gh pr merge ran" merged
}
plugin_case "changes plugin.json" '{"filename":".claude-plugin/plugin.json","status":"modified"}'
plugin_case "renames Plugin.json away" '{"filename":"docs/old.json","previous_filename":".CLAUDE-PLUGIN/Plugin.json","status":"renamed"}'

UNREAD="(its files at ${H1:0:7} could not be read: "
fresh; : > "${FX}/compare.fail"; merge --asked-file "${TYPED}" "${URL}"
refused "--asked-file, a files read that fails" "--asked-file: cannot tell whether ${URL} changes .claude-plugin/plugin.json ${UNREAD}"
check "--asked-file, a files read that fails: names --release" said "); a version bump merges with swarm.sh merge --release"
fresh; : > "${FX}/compare.fail"; merge "${URL}"
refused "no --asked-file, a files read that fails" "held: s ${UNREAD}"

# --- lift cases
MONEY="asked: s costs money, lifted on the user's words"
# money [config line]... — fresh, with story s in review and costs: money.
money() { fresh "$@"; item s "status: review" "prs: ${URL}" "costs: money"; }
# changes <path> — the PR changes story s's file and <path>.
changes() {
  echo "[{\"filename\":\"docs/stories/s.md\",\"status\":\"modified\"},{\"filename\":\"$1\",\"status\":\"modified\"}]" > "${FX}/files"; echo 2 > "${FX}/nfiles"
}
protected() { fresh; changes "$1"; }
granted_changes() { granted merge; changes "$1"; }
# merges_once <case> <line> — the last merge merged the PR once, and said <line>, logged just before merge s ok.
merges_once() {
  is "$1: exits 0, gh pr merge once" "0|1" "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log" || true)"
  check "$1: says ${2}" said "$2"
  is "$1: logs that line, then the merge" "merge s $2|merge s ok" "$(events | grep '^merge ' | paste -sd'|' -)"
}
# lift_case <case> <its asked: line> <today's hold> <setup>... — past the hold with --asked-file, held without it.
lift_case() {
  "${@:4}"; merge --asked-file "${TYPED}" "${URL}"; merges_once "$1, asked" "$2"
  "${@:4}"; merge "${URL}"; refused "$1, not asked" "$3"
}
lift_case "costs: money" "${MONEY}" "held: s costs money; the user merges it" money
lift_case "hooks/x.sh" "asked: s changes hooks/x.sh, a protected path, lifted on the user's words" \
  "held: s changes hooks/x.sh, which only the user merges; the user merges it" protected hooks/x.sh
lift_case "costs: money, merge = human, granted" "${MONEY}" "held: s costs money; the user merges it" granted merge "costs: money"
# The grant reads a path as written, so Hooks/x.sh passes it and meets the protected hold.
lift_case "Hooks/x.sh, merge = human, granted" "asked: s changes Hooks/x.sh, a protected path, lifted on the user's words" \
  "held: s changes Hooks/x.sh, which only the user merges; the user merges it" granted_changes Hooks/x.sh
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# merge_costs = on lifts the hold for any run, and an asked one says its own line alone.
money "merge_costs = on"; merge --asked-file "${TYPED}" "${URL}"
merges_once "costs: money, merge_costs on, asked" "${MONEY}"
is "costs: money, merge_costs on, asked: both lines carry the words" "merge s ${MONEY}|${WORDS}"$'\n'"merge s ok|${WORDS}" "$(asked_lines)"
money "merge_costs = on"; merge "${URL}"
merges_once "costs: money, merge_costs on, not asked" "costs: s has costs: money, merged under merge_costs = on"

# A builder's PR deletes its own story file, so its diff takes that file's costs: line away.
# deletes <slug> <costs> — add to the PR's diff the deletion of story <slug>'s file, whose costs: is <costs>.
deletes() {
  printf '%s\n' "diff --git a/docs/stories/$1.md b/docs/stories/$1.md" 'deleted file mode 100644' 'index 1111111..0000000' \
    "--- a/docs/stories/$1.md" '+++ /dev/null' '@@ -1,4 +0,0 @@' '----' '-status: review' "-costs: $2" '----' >> "${FX}/diff"
}
# edits <slug> — add to the PR's diff an edit of story <slug>'s costs: line, from money to none.
edits() {
  printf '%s\n' "diff --git a/docs/stories/$1.md b/docs/stories/$1.md" 'index 1111111..2222222 100644' \
    "--- a/docs/stories/$1.md" "+++ b/docs/stories/$1.md" '@@ -2,2 +2,2 @@' ' status: review' '-costs: money' '+costs: none' >> "${FX}/diff"
}
money_deleted() { money "$@"; deletes s money; }
protected_deleted() { protected hooks/x.sh; item s "status: review" "prs: ${URL}" "costs: none"; deletes s none; }
lift_case "costs: money, its story file deleted" "${MONEY}" "held: s costs money; the user merges it" money_deleted
lift_case "hooks/x.sh, its costs: none story file deleted" "asked: s changes hooks/x.sh, a protected path, lifted on the user's words" \
  "held: s changes hooks/x.sh, which only the user merges; the user merges it" protected_deleted
money_deleted "merge_costs = on"; merge --asked-file "${TYPED}" "${URL}"
merges_once "costs: money, its story file deleted, merge_costs on, asked" "${MONEY}"
# diff_held <case> <why> — asked, the PR goes past the money hold, then <why> stops it before any gh pr merge.
diff_held() {
  merge --asked-file "${TYPED}" "${URL}"
  is "asked, $1: the lifted line, then the refusal, and no gh pr merge" "1|0|merge s ${MONEY}|merge s $2" \
    "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log" || true)|$(events | grep '^merge ' | paste -sd'|' -)"
}
diff_costs() { echo "held: ${URL} changes a costs: line in docs/stories/$1.md; the user merges it"; }
money_deleted; edits t; diff_held "its story file deleted, then another story's costs: edited" "$(diff_costs t)"
money_deleted; deletes t money; diff_held "its story file deleted, then another story's" "$(diff_costs t)"
money; edits s; diff_held "its own costs: edited" "$(diff_costs s)"
# With the board in o/board, docs/stories/s.md in o/r is no story of the board's.
money_deleted; echo '{"nameWithOwner":"o/board"}' > "${FX}/origin"; diff_held "a file at its story's path deleted in another repo" "$(diff_costs s)"
money; rm "${FX}/diff"; diff_held "a diff gh cannot read" "--asked-file: gh cannot read the diff of ${URL}, so whether it changes a costs: line is unknown"

# What merge cannot read, --asked-file does not lift.
money; item a "status: ready"; chmod 000 "${P}/docs/stories/a.md"; merge --asked-file "${TYPED}" "${URL}"; rm -f "${P}/docs/stories/a.md"
refused "asked, a story that cannot be read" "held: ${URL} (a story on the board cannot be read, so whether it costs money is unknown); the user merges it"
money; printf -- '---\nstatus: review\nprs: %s\nnote: \xff\ncosts: none\n---\n' "${URL}" > "${S}"; merge --asked-file "${TYPED}" "${URL}"
refused "asked, a costs: that cannot be read" "held: s has costs: unreadable, not money or none; the user merges it"
# The first read of the files is the plugin.json check's; the protected hold's own, tried three times, fails.
protected hooks/x.sh; echo "{\"files\":$(cat "${FX}/files")}" > "${FX}/compare.main"; touch "${FX}"/compare.main.{2,3,4}.fail
merge --asked-file "${TYPED}" "${URL}"
refused "asked, files that cannot be read" "held: s (its files at ${H1:0:7} could not be read: "
# A plugin.json that names no repository leaves unknown whether o/r is the plugin's own.
NOREPO="${ROOT}/norepo"; mkdir -p "${NOREPO}/.claude-plugin"; cp -R "${REPO}/bin" "${NOREPO}/"; copy_lists "${REPO}" "${NOREPO}"
echo '{"name":"swarm-dev","version":"1.2.0"}' > "${NOREPO}/.claude-plugin/plugin.json"
# shellcheck disable=SC2034 # merge_fixture.sh's merge runs ${SWARM}
norepo_merge() { local SWARM="${NOREPO}/bin/swarm.sh"; merge "$@"; }
protected internal/merge/x.go; norepo_merge --asked-file "${TYPED}" "${URL}"
refused "asked, an own-repo read with no answer" \
  "held: s changes internal/merge/x.go, which only the user merges (plugin_repo could not answer whether o/r is this plugin's own repo"

# --- kept cases
# Each row is a costs: money story's PR and one more fault: the lift goes past the money hold, and the
# fault still refuses the merge with its own line.
head_ci() { if [[ $# -eq 0 ]]; then checks "${FX}/${H1}.checks"; else checks "${FX}/${H1}.checks" "$(run test "$@")"; fi; }
head_unread() { local i; for i in 1 2 3; do echo "$*" > "${FX}/${H1}.checks.${i}.fail"; done; }
base_moved() { gained 1 bin/x.sh; echo "merge conflict between base and head" > "${FX}/update.422"; }
base_red() { checks "${FX}/${TIP}.checks" "$(run lint completed failure)"; }
epic_active() { changes docs/epics/e1.md; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active"; }
no_method() { echo '{"squashMergeAllowed":false,"mergeCommitAllowed":false,"rebaseMergeAllowed":false}' > "${FX}/repo"; }
dequeued() { echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"; qread "${FX}/queue" OPEN false null - - MERGE_CONFLICT; }
# DROP is a branch that merged main on a real origin (union_rig) and dropped main's line of bin/y.sh.
union_rig
wg -C "${W}" checkout -q pr3; wg -C "${W}" merge -q --no-commit main > /dev/null 2>&1 || true
printf '%s\n' y y-pr > "${W}/bin/y.sh"
DROP="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_M1 bin/m1.sh)")"
drops_line() { pr_head "${DROP}"; item s "status: review" "prs: ${URL}" "costs: money"; }
# The start_ rows are refused as merge starts, before the money hold, so they log no asked: line.
start_head() { args=(--head "${H2}"); }
start_closed() { echo CLOSED > "${FX}/state"; }
start_claimed() {
  (cd "${P}" && env -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" _merge-waiter claim o/r 7 "$$" "merge ${URL}") > /dev/null
}
NET='Get "https://api.github.com/x": read tcp 10.0.0.2:50001->140.82.112.6:443: read: operation timed out'
KEPT=(
  "a red head" "head_ci completed failure" "the head ${H1:0:7} is not green: test (failure)"
  "a pending head" "head_ci in_progress" "the head ${H1:0:7} is not green: test (in_progress)"
  "a head with no checks" "head_ci" "no check runs"
  "a head whose CI read fails on the network" "head_unread ${NET}" "cannot tell whether the head ${H1:0:7} is green: the read failed on the network after 3 tries"
  "a head whose CI read fails" "head_unread gh: Not Found (HTTP 404)" "the head ${H1:0:7} is not green: error gh api "
  "a head other than --head's" "start_head" "is ${H1:0:7}, not ${H2:0:7}"
  "dropped base lines" "drops_line" "held: s (dropped base lines: 1, first bin/y.sh: y-main)"
  "a base that moved" "base_moved" "the base main moved past ${H1:0:7}'s CI (1 commits it lacks)"
  "a red base" "base_red" "main is red at ${TIP:0:7}: lint (failure)"
  "a base that cannot be read" "touch ${FX}/commit.main.1.fail" "cannot tell whether main is green: its head cannot be read"
  "an epic set active with no ticket" "epic_active" "${URL} sets e1 active with no ticket"
  "a closed PR" "start_closed" "is CLOSED, not open"
  "a PR another merge waits on" "start_claimed" "another swarm.sh merge already waits on ${URL}"
  "a merge queue that cannot be read" "touch ${FX}/mq.fail" "could not read whether main has a merge queue"
  "a repo with no merge method" "no_method" "o/r allows no merge method"
)
for ((i = 0; i < ${#KEPT[@]}; i += 3)); do
  name="asked, ${KEPT[i]}"; want="${KEPT[i + 2]}"; before="merge s ${MONEY}"; args=()
  money; read -ra setup <<< "${KEPT[i + 1]}"; "${setup[@]}"
  [[ "${setup[0]}" != start_* ]] || before=""
  merge --asked-file "${TYPED}" ${args[@]+"${args[@]}"} "${URL}"
  is "${name}: exits non-zero" 1 "${rc}"
  check "${name}: says ${want}" said "${want}"
  check "${name}: no gh pr merge" not_merged
  is "${name}: before the refusal, the lifted line and no other" "${before}" "$(events | grep '^merge ' | sed '$d')"
  check "${name}: the refusal is the last merge line" grep -qF -- "${want}" <<< "$(events | grep '^merge ' | tail -1)"
  rm -rf "${CLAIMS}"
done
rm -rf "${W}" "${ROOT}/o" "${ROOT}/r" "${SIGN}" # the rig, so that a later section can make its own
# The queue's own refusal comes after the enqueue, which is a gh pr merge --auto.
money; dequeued; merge --asked-file "${TYPED}" "${URL}"
is "asked, a PR the merge queue drops: exits non-zero, merging nothing" "1|merge s ${MONEY}|merge s dequeued (MERGE_CONFLICT): no red check on the head ${H1:0:7}" \
  "${rc}|$(events | paste -sd'|' -)"

# A draft: the first run marks it ready, the second meets the CI that started, the third merges.
money; echo true > "${FX}/draft"; merge --asked-file "${TYPED}" "${URL}"
is "asked, a draft: marked ready, not merged" "1|pr ready ${URL}" "${rc}|$(grep -E '^pr (ready|merge)' "${ROOT}/gh.log")"
head_ci in_progress; merge --asked-file "${TYPED}" "${URL}"
is "asked, a draft marked ready, its head pending: not merged" "1|pr ready ${URL}" "${rc}|$(grep -E '^pr (ready|merge)' "${ROOT}/gh.log")"
head_ci completed success; merge --asked-file "${TYPED}" "${URL}"
is "asked, a draft marked ready, its head green: merged once" "0|1" "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log")"

# --- human lift cases
# merge = human, and no HLD over story s's PR grants merge, so a plain merge waits on the user.
GRANT="asked: s has no merge grant it could read under merge = human, lifted on the user's words"
WAITS="${URL} waits on the user's merge (merge = human, and no HLD grants merge for it)"
# human_merges <what> — the last merge exited 0 and ran gh pr merge once, and its merge lines, each with the
# words, are the grant line and then ok.
human_merges() {
  is "$1: exits 0" 0 "${rc}"
  is "$1: gh pr merge ran once" 1 "$(grep -c '^pr merge' "${ROOT}/gh.log" || true)"
  check "$1: says the grant line" said "${GRANT}"
  is "$1: the grant line, then ok, each with the words" "merge s ${GRANT}|${WORDS}
merge s ok|${WORDS}" "$(asked_lines)"
}
fresh "merge = human"; merge --asked-file "${TYPED}" "${URL}"
human_merges "merge = human, no HLD, --asked-file"
fresh "merge = human"; merge "${URL}"
refused "merge = human, no HLD, no --asked-file" "${WAITS}"
granted "merge, deploy"; merge --asked-file "${TYPED}" "${URL}"
human_merges "merge = human, an HLD whose grants: cannot be read, --asked-file"
granted stories; merge --asked-file "${TYPED}" "${URL}"
human_merges "merge = human, an HLD that grants no merge, --asked-file"
granted stories; merge "${URL}"
refused "merge = human, an HLD that grants no merge, no --asked-file" "${WAITS}"

# The PR moves once the head's checks are read, after merge pinned it.
fresh "merge = human"; echo "${H2}" > "${FX}/move-head"; merge --asked-file "${TYPED}" "${URL}"
refused "merge = human, --asked-file, the head moved" "the head of ${URL} is ${H2:0:7}, not ${H1:0:7}, so no grant covers it: review the new head"
fresh "merge = human"; echo "echo dev > '${FX}/base'" > "${FX}/on-checks"; merge --asked-file "${TYPED}" "${URL}"
refused "merge = human, --asked-file, the base moved" "the base of ${URL} is dev, not main, so no grant covers it: review it against dev"

# With no grant, the words lift the grant's hold and then a protected path's and a costs: money story's.
# human_run <what> <exit> <gh pr merge calls> <merge line>... — the merge exits so, and logs the grant line, then each line.
human_run() {
  merge --asked-file "${TYPED}" "${URL}"
  is "merge = human, --asked-file, $1: its exit, its gh pr merge calls and its lines" "$2|$3$(printf '|merge s %s' "${GRANT}" "${@:4}")" \
    "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log" || true)|$(events | grep '^merge ' | paste -sd'|' -)"
}
PATH_LINE="asked: s changes hooks/x, a protected path, lifted on the user's words"
human_path() { echo '[{"filename":"hooks/x","status":"modified"}]' > "${FX}/files"; }
fresh "merge = human"; human_path; human_run "a PR that changes hooks/x" 0 1 "${PATH_LINE}" ok
money "merge = human"; human_run "a costs: money story" 0 1 "${MONEY}" ok
money "merge = human"; human_path; deletes s money; human_run "a costs: money story that changes hooks/x, its file deleted" 0 1 "${PATH_LINE}" "${MONEY}" ok
# A hold neither lifts still stands after the grant line. lead_epics = on, so that no epic check reads the files first.
fresh "merge = human" "lead_epics = on"; human_path; echo "{\"files\":$(cat "${FX}/files")}" > "${FX}/compare.main"; touch "${FX}"/compare.main.{2,3,4}.fail
merge --asked-file "${TYPED}" "${URL}"
is "merge = human, --asked-file, files that cannot be read: exits non-zero, after the grant line" "1|merge s ${GRANT}" "${rc}|$(events | grep '^merge ' | sed '$d')"
check "merge = human, --asked-file, files that cannot be read: held" said "held: s (its files at ${H1:0:7} could not be read: "
check "merge = human, --asked-file, files that cannot be read: no gh pr merge" not_merged
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- unlisted cases
# A PR no story or epic lists, on a branch that is no builder's.
LINE="asked: no story or epic lists ${URL}, lifted on the user's words"
LISTS="lists ${URL} on its prs: line, so it does not merge as unlisted"
NOTE="is in no story, so it has no fix: true or port: true, and the next release after it is a minor"
# unlisted [config line]... — fresh, with no story s, and the PR on lead/fix.
unlisted() { fresh "$@"; rm -f "${S}"; echo lead/fix > "${FX}/headref"; }
# ask [url] — merge the PR on the user's words.
ask() { merge --asked-file "${TYPED}" "${1:-${URL}}"; }
# lacks <text> — the last merge printed no line holding <text>.
lacks() { ! said "$1"; }
# merge_log — each merge line of events.tsv, joined by |.
merge_log() { events | grep '^merge ' | paste -sd'|' - || true; }
# hold_of — the last merge line's hold= field, or nothing.
hold_of() { awk -F'\t' '$2 == "merge"' "${P}/.swarm/events.tsv" | tail -1 | grep -o 'hold=[a-z-]*' || true; }
# stopped <name> <text> — the PR passed as unlisted, and a later check refused it, naming <text>: the
# unlisted line and the refusal are both under the URL, and no pr merge ran.
stopped() {
  is "$1: exits non-zero" 1 "${rc}"
  check "$1: says ${2}" said "$2"
  check "$1: no pr merge" not_merged
  is "$1: two merge lines, the unlisted line first" "2|merge ${URL} ${LINE}" "$(merge_lines)|$(events | awk '/^merge / && !n++')"
}

# other — story t, whose own PR has merged: any reconcile would finish it.
other() { item t "status: review" "prs: ${URL%/*}/8"; echo MERGED > "${FX}/state.8"; }
# no_reconcile — the last merge reconciled nothing: no line says so, and story t is as it was.
no_reconcile() { ! logged '^reconcile' && lacks reconcile: && [[ -e "${P}/docs/stories/t.md" && ! -e "${P}/.swarm/board-state/stories/t" ]]; }

# The last run before it merged the base in, as events.tsv has it: with no item there is no worktree to pull.
unlisted; other; printf '2026-12-05T00:00:00Z\tmerge\t%s\t-\tbase-merged %s from %s\n' "${URL}" "${H1}" "${H2}" > "${P}/.swarm/events.tsv"; ask
is "unlisted: exits 0" 0 "${rc}"
check "unlisted: gh pr merge ran" merged
check "unlisted: says so" said "${LINE}"
is "unlisted: the unlisted line, then merge ok, under the URL" \
  "merge ${URL} base-merged ${H1} from ${H2}|merge ${URL} ${LINE}|merge ${URL} ok" "$(merge_log)"
is "unlisted: both lines carry the words" "merge ${URL} ${LINE}|${WORDS}
merge ${URL} ok|${WORDS}" "$(asked_lines)"
is "unlisted: a main-ci line follows, and nothing after it" main-ci "$(events | tail -1 | cut -d' ' -f1)"
check "unlisted: no reconcile" no_reconcile
check "unlisted: pulls no worktree forward" lacks worktree
check "unlisted: no money hold, and no field for one" lacks costs
is "unlisted: no line has a hold= field" "" "$(grep -o 'hold=[a-z-]*' "${P}/.swarm/events.tsv" || true)"
check "unlisted: no note in a repo that is not the plugin's" lacks "${NOTE}"

# Another run merges it while this one waits for CI on ${H2}, GitHub's own merge of main (at ${TIP}) into ${H1}.
unlisted; other; gained 1 bin/x.sh; echo '{}' > "${FX}/update"; echo "${H2}" > "${FX}/update-head"
printf '{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "${H1}" "${TIP}" > "${FX}/commit.${H2}"
printf '{"commit":{"sha":"%s"}}\n' "${TIP}" > "${FX}/basehead"; XF='{"files":[{"filename":"bin/x.sh","status":"modified","sha":"x1"}]}'
echo "${XF}" > "${FX}/compare.${H1}...${H2}"; echo "${XF}" > "${FX}/compare.${H1}...${TIP}"
echo '{"files":[{"filename":"bin/pr.sh","status":"modified","sha":"p1"}]}' > "${FX}/compare.${TIP}...${H1}"
echo '{"ahead_by":0,"files":[]}' > "${FX}/behind.${H2}"
checks "${FX}/${H2}.checks" "$(run test completed success)"; statuses "${FX}/${H2}.status"
echo "echo MERGED > '${FX}/state'" > "${FX}/on-checks.${H2}"; ask
is "unlisted, merged elsewhere: exits 0, its last line under the URL" "0|merge ${URL} merged elsewhere" "${rc}|$(events | tail -1)"
check "unlisted, merged elsewhere: no pr merge" not_merged
check "unlisted, merged elsewhere: no reconcile" no_reconcile
rm -f "${P}/docs/stories/t.md"

unlisted; merge "${URL}"
refused "unlisted, no --asked-file" "no story or epic lists ${URL} on its prs: line"

# A listing, however the prs: line writes it. The lookup itself refuses a bare URL whose item is not in review.
unlisted; item s "status: ready" "prs: ${URL}"; ask
refused "listed by a story in ready" "s is ready, not review"
unlisted; item s "status: ready" "prs: [${URL}]"; ask
refused "listed as [<url>]" "--asked-file: story s ${LISTS}"
unlisted; item s "status: ready" "prs: $(tr '[:lower:]' '[:upper:]' <<< "${URL}"),"; ask
refused "listed in upper case with a comma" "--asked-file: story s ${LISTS}"
mkdir -p "${P}/docs/epics"
printf -- '---\nstatus: active\nprs: %s\n---\n\n# e1\n' "${URL}" > "${P}/docs/epics/e1.md"
unlisted; ask
refused "listed by an epic in active" "e1 is active, not review"
printf -- '---\nstatus: active\nprs: [%s]\n---\n\n# e1\n' "${URL}" > "${P}/docs/epics/e1.md"
unlisted; ask
refused "listed by an epic as [<url>]" "--asked-file: epic e1 ${LISTS}"

# A board that cannot all be read says nothing for certain. Under merge = agent the money hold already
# refuses a story file it cannot read, so that case is the epic's, and the story's is under merge = human.
printf -- '---\nstatus: active\n---\n\n# e1\n' > "${P}/docs/epics/e1.md"
unlisted; chmod 000 "${P}/docs/epics/e1.md"; ask; chmod 644 "${P}/docs/epics/e1.md"
refused "an epic that cannot be read" "--asked-file: cannot read ${P}/docs/epics/e1.md ("
rm -r "${P}/docs/epics"
unlisted; item s "status: ready" "prs: ${URL}"; chmod 000 "${P}/docs/stories"; ask; chmod 755 "${P}/docs/stories"
refused "stories/ at mode 000" "--asked-file: cannot read ${P}/docs/stories, so whether a story or epic lists ${URL} is unknown"
unlisted; item s "status: ready"; chmod 000 "${S}"; ask; chmod 644 "${S}"
refused "a story that cannot be read" "held: ${URL} (a story on the board cannot be read, so whether it costs money is unknown); the user merges it"
unlisted "merge = human"; item s "status: ready"; chmod 000 "${S}"; ask; chmod 644 "${S}"
refused "a story that cannot be read, merge = human" "--asked-file: cannot read ${S} ("

unlisted; item s "status: ready"; echo story/s > "${FX}/headref"; ask
refused "on story/s, whose story has no prs: line" "--asked-file: ${URL} is on story/s, a builder's branch: run swarm.sh review s ${URL} first"

# The costs: check reads the diff of every --asked-file run, as a PR may lift a hold before it merges.
costs_diff() {
  printf '%s\n' 'diff --git a/docs/stories/t.md b/docs/stories/t.md' '--- a/docs/stories/t.md' '+++ b/docs/stories/t.md' \
    '@@ -2,3 +2,3 @@' ' status: review' '-costs: money' '+costs: none' > "${FX}/diff"
}
COSTS="held: ${URL} changes a costs: line in docs/stories/t.md; the user merges it"
unlisted; costs_diff; ask
stopped "unlisted, a diff that changes a costs: line" "${COSTS}"
is "unlisted, a diff that changes a costs: line: hold=money" hold=money "$(hold_of)"
fresh; costs_diff; ask
refused "a listed story PR whose diff changes a costs: line" "${COSTS}"
is "a listed story PR whose diff changes a costs: line: hold=money" hold=money "$(hold_of)"
fresh; costs_diff; merge "${URL}"
is "the same story PR, no --asked-file: exits 0" 0 "${rc}"
unlisted; rm "${FX}/diff"; ask
stopped "unlisted, a diff gh cannot read" "--asked-file: gh cannot read the diff"

# Every other check of the story route holds an unlisted PR too, each with its own line.
unlisted; echo '[{"filename":"docs/epics/e1.md","status":"modified"}]' > "${FX}/files"
fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active"; ask
stopped "unlisted, sets an epic active with no ticket" "sets e1 active with no ticket"
unlisted; checks "${FX}/${H1}.checks" "$(run test completed failure)"; ask
stopped "unlisted, a red head" "the head ${H1:0:7} is not green: "
unlisted; echo '[{"filename":".claude-plugin/plugin.json","status":"modified"}]' > "${FX}/files"; ask
stopped "unlisted, changes plugin.json" "${BUMP}"
unlisted; echo true > "${FX}/draft"; ask
stopped "unlisted, a draft" "${URL} was a draft"
# D merges main into the PR by hand and drops the row main added to ${LIST}.
union_rig
wg -C "${W}" checkout -q -b d "${P1}"; wg -C "${W}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
D="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_P2 bin/p2.sh)")"
pr_head "${D}"; rm "${S}"; echo lead/fix > "${FX}/headref"; ask
stopped "unlisted, a merge that dropped a base line" "(dropped base lines: 1, first ${LIST}: SWARM_M1"

# The minor note, in the plugin's own repo.
# own_unlisted <file> — unlisted, in the plugin's own repo, a PR that changes only <file>.
own_unlisted() {
  unlisted; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"
  echo "[{\"filename\":\"$1\",\"status\":\"modified\"}]" > "${FX}/files"; ask "${OWN}"
  is "unlisted, own repo, $1: exits 0" 0 "${rc}"
  check "unlisted, own repo, $1: gh pr merge ran" merged
}
own_unlisted cmd/swarm/x.go
check "unlisted, own repo, a file under cmd/: the minor note" said "note: ${OWN} ${NOTE}"
own_unlisted tests/x_test.sh
check "unlisted, own repo, only a file under tests/: no note" lacks "${NOTE}"

# Under merge = human no HLD covers it either, so the words lift that hold too, and the grant line names the
# PR by its URL. A hold after the grant still stands.
URL_GRANT="${GRANT/asked: s /asked: ${URL} }"
unlisted "merge = human"; ask
is "unlisted, merge = human: exits 0" 0 "${rc}"
is "unlisted, merge = human: gh pr merge ran once" 1 "$(grep -c '^pr merge' "${ROOT}/gh.log" || true)"
check "unlisted, merge = human: says the unlisted line" said "${LINE}"
check "unlisted, merge = human: says the grant line" said "${URL_GRANT}"
is "unlisted, merge = human: the unlisted line, the grant line, then ok, each with the words" "merge ${URL} ${LINE}|${WORDS}
merge ${URL} ${URL_GRANT}|${WORDS}
merge ${URL} ok|${WORDS}" "$(asked_lines)"
unlisted "merge = human"; costs_diff; ask
is "unlisted, merge = human, a diff that changes a costs: line: exits non-zero" 1 "${rc}"
check "unlisted, merge = human, a diff that changes a costs: line: no pr merge" not_merged
is "unlisted, merge = human, a diff that changes a costs: line: both lines, then the money hold" \
  "merge ${URL} ${LINE}|merge ${URL} ${URL_GRANT}|merge ${URL} ${COSTS}" "$(merge_log)"

# --- unlisted lift cases
# A PR no story lists goes past the protected hold too, and its lines are under the URL.
unlisted; changes hooks/x.sh; ask
is "unlisted, hooks/x.sh: exits 0, gh pr merge once" "0|1" "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log" || true)"
is "unlisted, hooks/x.sh: both lifted lines, then merge ok, under the URL" \
  "merge ${URL} ${LINE}|merge ${URL} asked: ${URL} changes hooks/x.sh, a protected path, lifted on the user's words|merge ${URL} ok" "$(merge_log)"
unlisted "merge = human"; changes hooks/x.sh; ask
is "unlisted, merge = human, hooks/x.sh: merged once, its three lifted lines and merge ok under the URL" \
  "0|1|merge ${URL} ${LINE}|merge ${URL} ${URL_GRANT}|merge ${URL} asked: ${URL} changes hooks/x.sh, a protected path, lifted on the user's words|merge ${URL} ok" \
  "${rc}|$(grep -c '^pr merge' "${ROOT}/gh.log" || true)|$(merge_log)"
unlisted; changes hooks/x.sh; echo "{\"files\":$(cat "${FX}/files")}" > "${FX}/compare.main"; touch "${FX}"/compare.main.{2,3,4}.fail; ask
stopped "unlisted, files that cannot be read" "held: ${URL} (its files at ${H1:0:7} could not be read: "
unlisted; deletes t money; ask
stopped "unlisted, a story file deleted" "${COSTS}"

finish merge_asked
