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

# A protected path keeps its own hold after the grant line.
HELD="held: s changes hooks/x, which only the user merges; the user merges it"
fresh "merge = human"; echo '[{"filename":"hooks/x","status":"modified"}]' > "${FX}/files"; merge --asked-file "${TYPED}" "${URL}"
is "merge = human, --asked-file, a PR that changes hooks/x: exits non-zero" 1 "${rc}"
check "merge = human, --asked-file, a PR that changes hooks/x: no pr merge" not_merged
is "merge = human, --asked-file, a PR that changes hooks/x: the grant line, then the protected hold" "merge s ${GRANT}
merge s ${HELD}" "$(events)"
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- unlisted cases

finish merge_asked
