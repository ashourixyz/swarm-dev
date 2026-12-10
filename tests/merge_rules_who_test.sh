#!/usr/bin/env bash
# merge_rules_who_test.sh — merge_rules_test.sh's cases on who may run swarm.sh merge, a story marked
# costs, a story file another merge deleted, merge = human's HLD grant, and merge's epic guard, on a board
# PR and a story PR. On merge_fixture.sh, as merge_test.sh is.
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

# --- Who may merge: outside herdr (merge_rules_test.sh), the lead's own pane, and with merge = agent a conductor.
fresh; merge HERDR_ENV=1 HERDR_PANE_ID=w:b "${URL}"; refused "a builder's pane" "pane w:b is one this project started"
fresh "merge = human"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c "${URL}"; refused "a conductor's pane with merge = human" "pane w:c"
fresh "merge = agent"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c "${URL}"
is "a conductor's pane with merge = agent: exits 0" 0 "${rc}"
fresh "merge = agent"; merge HERDR_ENV=1 HERDR_PANE_ID=w:b "${URL}"; refused "a builder's pane with merge = agent" "pane w:b"
fresh; mkdir -p "${P}/.swarm/state/a-directory"; merge HERDR_ENV=1 HERDR_PANE_ID=w:b "${URL}"
refused "a builder's pane beside a directory in .swarm/state" "pane w:b"
fresh; merge HERDR_ENV=1 HERDR_PANE_ID=w:lead "${URL}"
is "the lead's own pane beside a directory in .swarm/state: exits 0" 0 "${rc}"; rmdir "${P}/.swarm/state/a-directory"
fresh "merge = agent"; printf 'conduct-e-done w:c\nt w:b\n' > "${ROOT}/agents"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c "${URL}"
refused "a retired conductor's pane" "pane w:c"; printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"
fresh; merge HERDR_ENV=1 HERDR_PANE_ID=w:lead "${URL}"
is "the lead's own pane: exits 0" 0 "${rc}"
fresh; merge HERDR_ENV=1 "${URL}"; refused "herdr with no HERDR_PANE_ID" "no HERDR_PANE_ID"
fresh; touch "${ROOT}/agents.fail"; merge HERDR_ENV=1 HERDR_PANE_ID=w:lead "${URL}"; refused "herdr that cannot list its agents" "herdr cannot list"
rm "${ROOT}/agents.fail"
fresh; chmod 000 "${P}/.swarm/state/e"; merge HERDR_ENV=1 HERDR_PANE_ID=w:lead "${URL}"; refused "an unreadable tab record" "cannot read"
chmod 644 "${P}/.swarm/state/e"
fresh; rm "${S}"; merge HERDR_ENV=1 HERDR_PANE_ID=w:b --board "${URL}"; refused "--board from a builder's pane" "pane w:b"
fresh "merge = agent"; rm "${S}"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"
is "--board from a conductor's pane with merge = agent: exits 0" 0 "${rc}"
# A review agent's pane: its tab record names review-<slug>, the newest agents.tsv line for that name
# has role review, and herdr's agent in the pane holds that name. It merges its own story's PR only,
# never with --board or --release, under merge = human only where an HLD grants merge.
# reviewer <name> [role] — pane w:r is <name>'s: a tab record of its own, herdr's agent, and the one
# agents.tsv line, with <role> (default review).
reviewer() {
  printf 'w:r %s\n' "$1" > "${P}/.swarm/state/r"
  printf 'conduct-e w:c\nt w:b\n%s w:r\n' "$1" > "${ROOT}/agents"
  printf '2026-10-26\t%s\t%s\tclaude\tsonnet\thigh\t-\n' "${2:-review}" "$1" > "${P}/.swarm/agents.tsv"
}
# own_pr <slug> [config line]... — fresh, with story <slug> in review listing the PR in place of s, and
# none of these cases' other stories.
own_pr() { fresh "${@:2}"; rm -f "${S}" "${P}"/docs/stories/{a,b,t,x,a-done}.md; item "$1" "status: review" "prs: ${URL}"; }
# human_pr <grants> — own_pr a with merge = human, story a under epic g, g under agreed HLD h granting
# <grants>, and a.md the file the PR changes, so pr_hld finds h.
human_pr() {
  own_pr a "merge = human"; mkdir -p "${P}/docs/hld" "${P}/docs/epics"
  printf -- '---\nstatus: agreed\ngrants: [%s]\n---\n\n# h\n' "$1" > "${P}/docs/hld/h.md"
  printf -- '---\nstatus: active\nhld: h\n---\n\n# g\n' > "${P}/docs/epics/g.md"
  item a "status: review" "prs: ${URL}" "epic: g"; echo '[{"filename":"docs/stories/a.md","status":"modified"}]' > "${FX}/files"
}
own_pr a; reviewer review-a; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
is "review-a's pane, story a's PR, merge = agent: exits 0" 0 "${rc}"
check "review-a's pane, story a's PR, merge = agent: gh pr merge ran" merged
own_pr b; item a "status: review" "prs: https://github.com/o/r/pull/8"; reviewer review-a; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "review-a's pane, story b's PR" "review-a merges only a PR on story a's prs: line, and ${URL} is not on it"
for o in --board --release; do
  own_pr a; reviewer review-a; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${o}" "${URL}"
  refused "review-a's pane with ${o}" "review-a merges only story a's PR, never with ${o}"
done
human_pr merge; reviewer review-a; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
is "merge = human, review-a's pane, story a's PR under grants: [merge]: exits 0" 0 "${rc}"
check "merge = human, review-a's pane, story a's PR under grants: [merge]: gh pr merge ran" merged
human_pr stories; reviewer review-a; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "merge = human, review-a's pane, story a's PR under no merge grant" "${URL} waits on the user's merge (merge = human, and no HLD grants merge for it)"
rm -rf "${P}/docs/hld" "${P}/docs/epics"
# A builder's pane, for its own story's PR too.
own_pr t; merge HERDR_ENV=1 HERDR_PANE_ID=w:b "${URL}"; refused "a builder's pane, its story's PR, merge = agent" "pane w:b is one this project started"
own_pr t "merge = human"; merge HERDR_ENV=1 HERDR_PANE_ID=w:b "${URL}"; refused "a builder's pane, its story's PR, merge = human" "pane w:b is one this project started"
# A pane named review-<slug> whose record is not a review agent's.
own_pr x; reviewer review-x code; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a pane named review-x whose agents.tsv role is code (story review-x's builder), story x's PR" "pane w:r is one this project started"
own_pr a; reviewer review-a; rm "${P}/.swarm/agents.tsv"; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a pane named review-a with no agents.tsv line" "pane w:r is one this project started"
own_pr a-done; reviewer review-a-done; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a review-a-done pane, though its agents.tsv role is review and story a-done lists the PR" "pane w:r is one this project started"
# A record left stale: herdr's agent in the pane has exited, or retire_agent renamed it there but
# could not rewrite the record.
own_pr a; reviewer review-a; printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a review-a record whose pane herdr lists no agent in" "pane w:r is one this project started"
own_pr a; reviewer review-a; printf 'conduct-e w:c\nt w:b\nreview-a-done w:r\n' > "${ROOT}/agents"; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a review-a record whose pane herdr names review-a-done" "pane w:r is one this project started"
own_pr a; reviewer review-a; echo 'w:r t' >> "${P}/.swarm/state/e"; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "a review-a pane that another tab record names t" "pane w:r is one this project started"
# Back to fresh's board, tab records and agents.
own_pr s; rm -f "${P}/.swarm/state/r" "${P}/.swarm/agents.tsv"
printf 'w:c conduct-e\nw:b t\n' > "${P}/.swarm/state/e"; printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"

# --- A story marked costs: money is the user's to merge: with merge = agent, merge holds it whoever
# calls, status lists it for the user, and the conductor's and plan-epic's briefs say so.
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: money with merge = agent" "held: s costs money"
check "costs: money: s stays in review" grep -qx 'status: review' "${S}"
# The value in any case, quoted, or with a comment holds it; another value whose comment names money does not.
for v in "Money" "'money'" "money  # a CI job on real cloud" "[money]"; do
  fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: ${v}"
  merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: ${v} with merge = agent" "held: s costs money"
done
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: none # no money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; is "costs: none # no money merges" 0 "${rc}"
# A block list, as Obsidian's Properties saves one, is read as its items.
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs:" "  - money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: as a block list (  - money) with merge = agent" "held: s costs money"
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs:" "# why it costs" "" "  - money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: as a block list with a comment and a blank line in it" "held: s costs money"
# prs: entries glued by a comma with no space are two entries.
fresh "merge = agent"; item s "status: review" "prs: [https://github.com/o/r/pull/8,${URL}]" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "a costs: money story whose prs: glues its URLs with a comma" "held: s costs money"
# A story it cannot read fails closed: whether it costs money is unknown.
fresh "merge = agent"; item a "status: ready"; chmod 000 "${P}/docs/stories/a.md"; item s "status: review" "prs: ${URL}" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "a story on the board that cannot be read" "cannot be read, so whether it costs money is unknown"
chmod 644 "${P}/docs/stories/a.md"; rm -f "${P}/docs/stories/a.md"
# --- Gone story cases (#691): a story file another merge deleted between the board's list and its read.
# pr_stories lists the board again, once, so merge_caller and pr_held read on with no sed: or awk: line;
# a second file gone, or one there but unreadable, still fails closed. The race happens every time:
# first on GONE_PATH, ${ROOT}/gone's awk and sed are the real ones, except that a call naming a file in
# ${ROOT}/gone/victims deletes that file first.
mkdir -p "${ROOT}/gone"; GONE_PATH="${ROOT}/gone:${ROOT}/bin:${PATH}"
for t in awk sed; do
  printf '#!/bin/sh\nREAL="%s"; V="%s"\n' "$(command -v "${t}")" "${ROOT}/gone/victims" > "${ROOT}/gone/${t}"
  cat >> "${ROOT}/gone/${t}" <<'STUB'
for a in "$@"; do
  while IFS= read -r v; do [ "${a}" != "${v}" ] || rm -f "${v}"; done < "${V}"
done
exec "${REAL}" "$@"
STUB
  chmod +x "${ROOT}/gone/${t}"
done
# gone <slug>... — ready stories that go at the first read that names them.
gone() { local s; : > "${ROOT}/gone/victims"; for s in "$@"; do item "${s}" "status: ready"; echo "${P}/docs/stories/${s}.md" >> "${ROOT}/gone/victims"; done; }
went() { test ! -e "${P}/docs/stories/$1.md"; }
quiet() { ! grep -qE '(sed|awk):' "${ROOT}/out" && ! said 'cannot be read'; }
# unreadable <slug> — a ready story that is there but cannot be read. read_error — the last merge
# printed the read's own error naming u.md, as before: u was read as unreadable, never as gone.
unreadable() { item "$1" "status: ready"; chmod 000 "${P}/docs/stories/$1.md"; }
read_error() { said "${P}/docs/stories/u.md"; }
own_pr a; reviewer review-a; gone v; merge PATH="${GONE_PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
is "review-a's pane, story a's PR, story v gone after the list: exits 0" 0 "${rc}"
check "review-a's pane, story a's PR, story v gone after the list: gh pr merge ran" merged
check "review-a's pane, story a's PR, story v gone after the list: v went during the merge" went v
check "review-a's pane, story a's PR, story v gone after the list: no 'cannot be read', sed: or awk: line" quiet
own_pr a; reviewer review-a; gone ga gb; merge PATH="${GONE_PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "review-a's pane, a story gone after each of two lists" "a story on the board cannot be read, so whether ${URL} is story a's is unknown"
check "review-a's pane, a story gone after each of two lists: the second list was read (gb went)" went gb
own_pr a; reviewer review-a; gone g; unreadable u; merge PATH="${GONE_PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "review-a's pane, a story gone, then one there but unreadable" "a story on the board cannot be read, so whether ${URL} is story a's is unknown"
check "review-a's pane, a story gone, then one there but unreadable: g went" went g
check "review-a's pane, a story gone, then one there but unreadable: the read's error names u.md" read_error
chmod 644 "${P}/docs/stories/u.md"; rm -f "${P}/docs/stories/u.md"
own_pr a; reviewer review-a; unreadable u; merge HERDR_ENV=1 HERDR_PANE_ID=w:r "${URL}"
refused "review-a's pane, a story there but unreadable" "a story on the board cannot be read, so whether ${URL} is story a's is unknown"
check "review-a's pane, a story there but unreadable: the read's error names u.md" read_error
# Back to fresh's board (no story a), tab records and agents.
chmod 644 "${P}/docs/stories/u.md"; rm -f "${P}"/docs/stories/{a,u}.md "${P}/.swarm/state/r" "${P}/.swarm/agents.tsv"
printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"; gone v
merge PATH="${GONE_PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: money, story v gone after the list: still held" "held: s costs money"
check "costs: money, story v gone after the list: v went during the merge" went v
check "costs: money, story v gone after the list: no 'cannot be read', sed: or awk: line" quiet
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"; gone g; unreadable u
merge PATH="${GONE_PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"
refused "costs: money, a story gone, then one there but unreadable" "cannot be read, so whether it costs money is unknown"
check "costs: money, a story gone, then one there but unreadable: the read's error names u.md" read_error
chmod 644 "${P}/docs/stories/u.md"; rm -f "${P}"/docs/stories/{v,ga,gb,g,u}.md
# A value it does not know fails closed, naming it.
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: maybe"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "costs: maybe with merge = agent" "held: s has costs: maybe, not money or none"
fresh "merge = agent"; printf 'costs: money\n' >> "${S}"; merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"
is "the same story without costs: (only its body says costs: money) merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
# Any story listing the PR holds it, whichever item is in review; an epic's costs: is ignored.
fresh "merge = agent"; rm "${S}"; item a "status: done" "prs: ${URL}" "costs: money"; mkdir -p "${P}/docs/epics"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "an epic in review listing a costs: money story's PR" "held: a costs money"
fresh "merge = agent"; rm "${S}" "${P}/docs/stories/a.md"
printf -- '---\nstatus: review\ncosts: money\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"
is "an epic's costs: money is ignored: it merges" "merge e ok|main-ci e ok|reconcile e ok (finished)" "$(events | paste -sd'|' -)"
# A stacked child's PR carries its open parent's commits: a costs: money parent holds it.
fresh "merge = agent"; item s "status: blocked" "depends_on: [p]" "prs: ${URL}"
item p "status: review" "costs: money" "prs: https://github.com/o/r/pull/8"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "a child stacked on a costs: money parent" "held: p costs money"
# status tags any review line whose PR is held, an epic's too.
(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" status > "${ROOT}/out" 2>&1) || true
check "status tags an epic in review whose PR is held: awaiting your merge (costs money): epic e" said "awaiting your merge (costs money): epic e ${URL}"
rm -rf "${P}/docs/epics" "${P}/docs/stories/p.md"
# --board (or --release) is no way round it, nor another spelling of the URL.
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"; refused "--board for a costs: money story's PR" "held: s costs money"
fresh "merge = agent"; item s "status: review" "prs: ${URL}" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board https://github.com/O/R/pull/07; refused "--board for a costs: money story's PR spelt /O/R/pull/07" "held: s costs money"
# Nor a board PR that lifts a hold: one changing a costs: line, or a block-list line under one.
fresh "merge = agent"; rm "${S}"
printf 'diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,3 +2,3 @@\n status: review\n-costs: money\n+costs: none\n' > "${FX}/diff"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"; refused "--board whose diff changes a costs: line" "changes a costs: line in docs/stories/t.md"
fresh "merge = agent"; rm "${S}"
printf 'diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,4 +2,4 @@\n status: review\n costs:\n-  - money\n+  - none\n' > "${FX}/diff"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"; refused "--board whose diff changes a costs: block-list line" "changes a costs: line in docs/stories/t.md"
fresh "merge = agent"; rm "${S}"
printf 'diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -5,6 +5,6 @@ costs:\n   # two\n   # three\n   # four\n-  - money\n+  - none\n status: review\n' > "${FX}/diff"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"; refused "--board whose diff changes a block-list line past the context, named by the hunk header" "changes a costs: line in docs/stories/t.md"
fresh "merge = agent"; rm "${S}"
printf 'diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,6 +2,6 @@\n status: review\n costs:\n # why it costs\n \n-  - money\n+  - none\n' > "${FX}/diff"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --board "${URL}"; refused "--board whose diff changes a block-list line below a comment and a blank line" "changes a costs: line in docs/stories/t.md"
# review's held line names a parent that costs money.
fresh "merge = agent"; item s "status: blocked" "depends_on: [p]"; item p "status: ready" "costs: money"
(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" review s "${URL}" > "${ROOT}/out" 2>&1) || true
check "review's held line says (costs money) when a parent costs money" said "held: s waits for p (costs money) to merge"
fresh "merge = agent"; item s "status: blocked" "depends_on: [p]"; item p "status: ready"; chmod 000 "${P}/docs/stories/p.md"
(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" review s "${URL}" > "${ROOT}/out" 2>&1) || true
check "review's held line says (costs money) when a parent cannot be read" said "held: s waits for p (costs money) to merge"
chmod 644 "${P}/docs/stories/p.md"; rm -f "${P}/docs/stories/p.md"
# --- With merge = human the lead merges a story or board PR only under an agreed HLD that grants
# merge, and then under merge = agent's holds; a pane this project started is refused all the same.
WAIT="waits on the user's merge (merge = human, and no HLD grants merge for it)"
fresh "merge = human"; item s "status: review" "prs: ${URL}" "costs: money"; merge "${URL}"
refused "with merge = human, the lead's swarm.sh merge of a story under no HLD" "${URL} ${WAIT}"
# no_grant_read — pr_hld never ran: merge read the PR once (its own pr view) and read no board file at
# a head (pr_hld reads each epic or story the PR touches through contents/, as grant_read shows).
no_grant_read() { [[ "$(grep -c '^pr view' "${ROOT}/gh.log")" == 1 ]] && ! grep -q '/contents/docs/' "${ROOT}/gh.log"; }
grant_read() { grep -q "repos/o/r/contents/docs/stories/s.md?ref=${H1}" "${ROOT}/gh.log"; }
granted stories; merge "${URL}"; refused "merge = human, a story PR under an HLD with no merge grant" "${URL} ${WAIT}"
granted merge; merge "${URL}"
is "merge = human, the same story PR under grants: [merge] merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
check "merge = human, the same story PR under grants: [merge]: the grant read s.md at the head" grant_read
granted merge; checks "${FX}/${H1}.checks" "$(run test completed failure)"; merge "${URL}"
refused "merge = human, a red head under grants: [merge]" "the head 1111111 is not green: test (failure)"
check "merge = human, a red head under grants: [merge]: no HLD read" no_grant_read
# The epic guard lists the files first (read 1, read again on a 502); pr_hld's own list is read 2.
granted merge; echo '[]' > "${FX}/files.fail"; merge "${URL}"
refused "merge = human, a PR whose files cannot be listed" "cannot tell whether ${URL} sets an epic active with no ticket (its files at 1111111 could not be read: "
check "merge = human, a PR whose files cannot be listed: it waits on the user's merge" said "), so it waits on the user's merge"
granted merge; : > "${FX}/files.2.fail"; merge "${URL}"
refused "merge = human, a PR whose files cannot be listed by pr_hld" "cannot tell which HLD ${URL} is under, so it waits on the user's merge"
check "merge = human, a PR whose files cannot be listed by pr_hld: pr_hld says why" said "grants: cannot list every file ${URL} changes"
# The guard's read is bounded and read again on a transient error, as protected_hold's is.
granted merge; touch "${FX}/compare.hang"; merge SWARM_BASE_MOVED_WAIT=2 "${URL}"
refused "merge = human, a story PR whose pinned file read hangs" "cannot tell whether ${URL} sets an epic active with no ticket (its files at 1111111 could not be read: the compare took over 2s), so it waits on the user's merge"
granted merge; : > "${FX}/files.1.fail"; merge "${URL}"
is "merge = human, a 502 on the guard's first file read: read again, it merges" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
# Under merge = human the files are read for the guard only when it can act: with lead_epics = on the
# one pinned compare read is the grant's.
pinned_reads() { grep -cF "repos/o/r/compare/main...${H1}" "${ROOT}/gh.log" || true; }
granted merge; echo "lead_epics = on" >> "${P}/.claude/swarm/config"; merge "${URL}"
is "merge = human, lead_epics = on: one pinned compare read, the grant's, and it merges" "1|merge s ok" "$(pinned_reads)|$(events | head -1)"
granted merge "costs: money"; merge "${URL}"; refused "merge = human, a costs: money story under grants: [merge]" "held: s costs money"
granted merge; merge HERDR_ENV=1 HERDR_PANE_ID=w:c "${URL}"; refused "merge = human, a conductor's pane under grants: [merge]" "pane w:c"
granted "merge, deploy"; merge "${URL}"; refused "merge = human, an HLD with a grant swarm.sh does not know" "hld/h.md cannot be read, so ${URL} waits on the user's merge"
check "merge = human, an HLD with a grant swarm.sh does not know: hld_grants says why" said "grants must be epics, stories, merge or release"
granted merge; printf -- '---\nstatus: agreed\ngrants:\n  - merge\n---\n\n# h\n' > "${P}/docs/hld/h.md"; merge "${URL}"
refused "merge = human, an HLD whose grants: is a block list" "hld/h.md cannot be read, so ${URL} waits on the user's merge"
check "merge = human, an HLD whose grants: is a block list: hld_grants says why" said "grants must be a one-line [..] list"
# merge's own refusals come first, before any HLD is read.
fresh "merge = human"; item s "status: ready" "prs: ${URL}"; merge "${URL}"
refused "merge = human, a story PR not in review" "s is ready, not review"
check "merge = human, a story PR not in review: no HLD read" no_grant_read
granted merge; rm "${S}"; echo '[{"filename":"docs/epics/g.md"},{"filename":"bin/swarm.sh"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge --board "${URL}"; refused "merge = human, a granted board PR with a file off the board" "changes bin/swarm.sh, outside docs/"
check "merge = human, a granted board PR with a file off the board: no HLD read" no_grant_read
# Board PRs: through the epics they touch.
granted merge; rm "${S}"; hld h2 merge g2
echo '[{"filename":"docs/epics/g.md","status":"modified"},{"filename":"docs/epics/g2.md","status":"modified"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge --board "${URL}"; refused "merge = human, a board PR touching epics under two HLDs" "${URL} ${WAIT}"
granted merge; rm "${S}"; echo '[{"filename":"docs/epics/g.md","status":"modified"}]' > "${FX}/files"; merge --board "${URL}"
is "merge = human, a board PR under one HLD granting merge merges" "merge ${URL} ok|main-ci ${URL} ok" "$(events | paste -sd'|' -)"
granted merge; rm "${S}"; echo '[{"filename":"docs/epics/g.md","status":"modified"}]' > "${FX}/files"
printf 'diff --git a/docs/epics/g.md b/docs/epics/g.md\n--- a/docs/epics/g.md\n+++ b/docs/epics/g.md\n@@ -2,3 +2,3 @@\n status: active\n-costs: money\n+costs: none\n' > "${FX}/diff"
merge --board "${URL}"; refused "merge = human, a board PR under grants: [merge] that changes a costs: line" \
  "changes a costs: line in docs/epics/g.md"
check "merge = human, a board PR under grants: [merge] that changes a costs: line: the whole line, with no mode in it" \
  grep -qxF "swarm: merge: held: ${URL} changes a costs: line in docs/epics/g.md; the user merges it" "${ROOT}/out"
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- merge --board refuses a PR that sets an epic active with no ticket (epic_unticketed), under
# either merge mode. gh reads each epic and hld: HLD at the base branch (main) and at the head SHA
# from wf.<file>.<ref>; the stub keys them by basename, so no HLD shares an epic's name.
NT="active with no ticket (agreed: within the last 7 days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on); commit it as status: draft first, then run /swarm-dev:epic"
# A refusal it cannot decide still names the epic: "<why>, so whether <url> sets <epic> ${UK} <epic>".
UK="active with no ticket is unknown; commit it as status: draft first, then run /swarm-dev:epic"
# guarded <case> <epic> — refused naming <epic> and /swarm-dev:epic <epic>.
guarded() { refused "$1" "${URL} sets $2 ${NT} $2"; }
hld_read() { grep -qF "repos/o/r/contents/docs/hld/$1.md?ref=main" "${ROOT}/gh.log"; }
epr e1; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"; guarded "--board, a new active epic with no ticket" e1
epr e1; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"
guarded "--board, a draft-to-active flip with no ticket" e1
# hld_guarded <case> <HLD> — e1 active under hld: <HLD>, absent at the base: refused, the HLD read at main.
hld_guarded() {
  fx_at e1.md "${H1}" "status: active" "hld: $2"; merge --board "${URL}"; guarded "$1" e1
  check "$1: reads the HLD at the base branch" hld_read "$2"
}
epr e1; fx_at hd.md main "status: draft" "grants: [epics]"; fx_at hd.md "${H1}" "status: agreed" "grants: [epics]"
hld_guarded "--board, hld: an HLD draft at the base, agreed at the head" hd
epr e1; fx_at hx.md main "status: agreed" "grants: [epics]"; echo 2 > "${FX}/nfiles"
echo '[{"filename":"docs/epics/e1.md","status":"modified"},{"filename":"docs/hld/hx.md","status":"removed"}]' > "${FX}/files"
hld_guarded "--board, hld: an agreed HLD the head deletes" hx
epr e1; fx_at hx.md main "status: agreed" "grants: [epics]"; fx_at hx.md "${H1}" "status: superseded" "grants: [epics]"
hld_guarded "--board, hld: an agreed HLD the head supersedes" hx
epr e1; fx_at hx.md main "status: agreed" "grants: [epics]"; fx_at hx.md "${H1}" "status: agreed" "grants: [merge]"
hld_guarded "--board, hld: an agreed HLD whose epics grant the head removes" hx
epr e1; fx_at hb.md main "status: agreed" "grants: [bogus]"; fx_at e1.md "${H1}" "status: active" "hld: hb"; merge --board "${URL}"
refused "--board, hld: an HLD with a bad grant value" "--board: docs/hld/hb.md at the base, line 3: grants must be epics, stories, merge or release, so whether ${URL} sets e1 ${UK} e1"
check "--board, hld: an HLD with a bad grant value: reads the HLD at the base branch" hld_read hb
epr "a-ok b-no"; fx_at a-ok.md "${H1}" "status: active" "agreed: $(day 0)"; fx_at b-no.md "${H1}" "status: active"
merge --board "${URL}"; guarded "--board, a ticketed and an unticketed active epic" b-no
check "--board, a ticketed and an unticketed active epic: does not name the ticketed one" bash -c "! grep -qF a-ok '${ROOT}/out'"
epr "a-no b-ok"; fx_at a-no.md "${H1}" "status: active"; fx_at b-ok.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"
merge --board "${URL}"; guarded "--board, an unticketed and a ticketed active epic" a-no
check "--board, an unticketed and a ticketed active epic: does not name the ticketed one" bash -c "! grep -qF b-ok '${ROOT}/out'"
epr e1; fx_at e1.md "${H1}" "status: active"; : > "${FX}/wf.e1.md.${H1}.fail"; merge --board "${URL}"
refused "--board, a 502 on the epic's read at the head" "--board: gh cannot read docs/epics/e1.md at 1111111, so whether ${URL} sets e1 ${UK} e1"
epr e1; fx_at e1.md "${H1}" "status: active"; : > "${FX}/wf.e1.md.main"; : > "${FX}/wf.e1.md.main.fail"; merge --board "${URL}"
refused "--board, a 502 on the epic's read at the base" "--board: gh cannot read docs/epics/e1.md at main, so whether ${URL} sets e1 ${UK} e1"
epr e1; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active" "agreed: $(day 0)"; merge --board "${URL}"
board_merged "--board, an epic set active with agreed: today"
# agreed: counts from today back AGREED_MAX_AGE (7) days: 6 days ago, and 7 at the limit, merge; 8 days
# ago, or tomorrow, is refused.
for n in 6 7; do
  epr e1; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active" "agreed: $(day "${n}")"; merge --board "${URL}"
  board_merged "--board, agreed: ${n} days ago"
done
epr e1; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active" "agreed: $(day 8)"; merge --board "${URL}"
guarded "--board, agreed: 8 days ago, a day past AGREED_MAX_AGE" e1
epr e1; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active" "agreed: $(day -1)"; merge --board "${URL}"
guarded "--board, agreed: tomorrow" e1
# A parent: is a ticket only when it names another epic, active or split at the base
# (wf.<parent>.md.main), and at the head (wf.<parent>.md.<head SHA>) too when the PR changes it.
parent_read() { grep -qF "repos/o/r/contents/docs/epics/$1.md?ref=main" "${ROOT}/gh.log"; }
epr "e1 old"; fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; fx_at old.md "${H1}" "status: active"
merge --board "${URL}"; board_merged "--board, parent: an epic active at the base, and at the head, which changes it"
check "--board, parent: an epic active at the base, and at the head, which changes it: reads it at the base branch" parent_read old
# A parent the PR leaves alone is read at the base only: the merge keeps main's copy, not a stale head's.
epr e1; fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; fx_at old.md "${H1}" "status: draft"
merge --board "${URL}"; board_merged "--board, parent: active on main, a draft at a stale head that leaves it alone"
epr "e1 old"; fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; fx_at old.md "${H1}" "status: draft"
merge --board "${URL}"; guarded "--board, parent: an active epic the head sets back to a draft" e1
epr "e1 old"; fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; : > "${FX}/wf.old.md.${H1}"; : > "${FX}/wf.old.md.${H1}.fail"
merge --board "${URL}"; refused "--board, parent: a 502 on the parent's read at the head" "--board: gh cannot read docs/epics/old.md at 1111111, so whether ${URL} sets e1 ${UK} e1"
# A head 404 on the parent: one the PR removes is absent, so no ticket; one it keeps is a read error.
epr e1; echo '[{"filename":"docs/epics/e1.md","status":"modified"},{"filename":"docs/epics/old.md","status":"removed"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; merge --board "${URL}"
guarded "--board, parent: an active epic the PR removes" e1
epr "e1 old"; fx_at e1.md "${H1}" "status: active" "parent: old"; fx_at old.md main "status: active"; merge --board "${URL}"
refused "--board, parent: a head 404 on a parent the PR keeps" "--board: gh cannot read docs/epics/old.md at 1111111, so whether ${URL} sets e1 ${UK} e1"
epr e1; fx_at e1.md "${H1}" "status: active" "parent: bogus"; merge --board "${URL}"; guarded "--board, parent: an epic on no branch" e1
check "--board, parent: an epic on no branch: reads it at the base branch" parent_read bogus
epr "e1 kid"; fx_at e1.md "${H1}" "status: active" "parent: kid"; fx_at kid.md "${H1}" "status: draft"; merge --board "${URL}"
guarded "--board, parent: an epic the same PR adds" e1
check "--board, parent: an epic the same PR adds: reads it at the base branch" parent_read kid
epr e1; fx_at e1.md "${H1}" "status: active" "parent: old"; : > "${FX}/wf.old.md.main"; : > "${FX}/wf.old.md.main.fail"; merge --board "${URL}"
refused "--board, parent: a 502 on the parent's read at the base" "--board: gh cannot read docs/epics/old.md at main, so whether ${URL} sets e1 ${UK} e1"
epr e1; fx_at e1.md "${H1}" "status: active" "parent: dr"; fx_at dr.md main "status: draft"; merge --board "${URL}"
guarded "--board, parent: a draft epic on the base" e1
# A base status other than active needs a ticket, as a draft does: later, split, review and done too.
epr e1; fx_at e1.md main "depends_on: []"; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"
guarded "--board, a base epic with no status: line set active" e1
for st in later split review "done"; do
  epr e1; fx_at e1.md main "status: ${st}"; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"
  guarded "--board, ${st} to active with no ticket" e1
done
# A 404 at the head is absent only for a path the PR removes or renames away (its file list, read
# --slurp): one it keeps there means gh cannot read the head, as for a fork's.
gone_read() { grep -qF -- "--paginate --slurp repos/o/r/pulls/7/files" "${ROOT}/gh.log"; }
epr e1; fx_at e1.md main "status: draft"; merge --board "${URL}"
refused "--board, a head 404 on an epic the PR keeps" "--board: gh cannot read docs/epics/e1.md at 1111111, so whether ${URL} sets e1 ${UK} e1"
check "--board, a head 404 on an epic the PR keeps: reads the PR's removed files" gone_read
epr e1; echo '[{"filename":"docs/epics/e1.md","status":"removed"}]' > "${FX}/files"; fx_at e1.md main "status: active"; merge --board "${URL}"
board_merged "--board, an epic the PR removes"
epr e2; echo '[{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"renamed"}]' > "${FX}/files"
fx_at e2.md "${H1}" "status: draft"; fx_at e1.md main "status: draft"; merge --board "${URL}"; board_merged "--board, an epic the PR renames away"
# A renamed epic's base copy is at its old path: GitHub's previous_filename, on a renamed file only,
# and only while the heading is the same.
# ren [status] — a board PR moving docs/epics/e1.md to e2.md, GitHub's status for it [status] (renamed).
ren() { epr e2; printf '[{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"%s"}]\n' "${1:-renamed}" > "${FX}/files"; }
# hat <file> <ref> <heading> <fm lines...> — fx_at, then a "# <heading>" line after the front matter.
hat() { fx_at "$1" "$2" "${@:4}"; printf '\n# %s\n' "$3" >> "${FX}/wf.$1.$2"; }
ren; hat e1.md main e "status: active"; hat e2.md "${H1}" e "status: active"; merge --board "${URL}"
board_merged "--board, an active epic renamed with nothing else changed"
ren; hat e1.md main e "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e "status: active" "agreed: $(day 0)"; merge --board "${URL}"
guarded "--board, a draft renamed and set active, the agreed: its base copy had kept" e2
ren copied; hat e1.md main e "status: active"; hat e2.md "${H1}" e "status: active"; merge --board "${URL}"
guarded "--board, an active epic copied to a new active one" e2
ren; hat e1.md main e1 "status: active"; hat e2.md "${H1}" e2 "status: active"; merge --board "${URL}"
guarded "--board, a deleted active epic GitHub pairs with an unrelated new active one, by its heading" e2
ren; hat e1.md main e1 "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e2 "status: active" "agreed: $(day 0)"; merge --board "${URL}"
guarded "--board, a draft renamed with another heading and set active, the agreed: its base copy had kept" e2
# An agreed: date that an epic the PR deletes had at the base is no ticket, for an epic GitHub does not
# pair with it as a rename (rewritten past the half-alike bar: added and removed, not renamed). The
# refusal names the deleted epic.
# dl <old status> <e2's agreed:> — a board PR removing docs/epics/old.md, at <old status> with agreed:
# today on main, and adding e2, active with <e2's agreed:>.
dl() {
  epr e2; echo 2 > "${FX}/nfiles"
  echo '[{"filename":"docs/epics/e2.md","status":"added"},{"filename":"docs/epics/old.md","status":"removed"}]' > "${FX}/files"
  hat old.md main old "status: $1" "agreed: $(day 0)"; hat e2.md "${H1}" e2 "status: active" "agreed: $2"
}
REUSED="active with no ticket (agreed: within the last 7 days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on): the agreed: date it carries is old's, an epic this PR deletes; commit it as status: draft first, then run /swarm-dev:epic"
dl draft "$(day 0)"; merge --board "${URL}"
refused "--board, a draft deleted and an unpaired active epic added with its agreed:" "--board: ${URL} sets e2 ${REUSED} e2"
dl draft "$(day 2)"; merge --board "${URL}"; board_merged "--board, a draft deleted and an unpaired active epic added with a fresh agreed:"
dl active "$(day 0)"; merge --board "${URL}"
refused "--board, an active epic deleted and an unpaired active one added with its agreed:" "--board: ${URL} sets e2 ${REUSED} e2"
dl draft "$(day 0)"; : > "${FX}/wf.old.md.main.fail"; merge --board "${URL}"
refused "--board, a 502 on the deleted epic's read at the base" "--board: gh cannot read docs/epics/old.md at main, so whether ${URL} sets e2 ${UK} e2"
# Read 1 is merge --board's file list; reads 2 to 4 the one asking what e2 was renamed from, which is
# read again after a 502, up to GONE_READS (3) times, then kept for the merge.
ren; hat e1.md main e "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e "status: active" "agreed: $(day 0)"; : > "${FX}/files.2.fail"
merge --board "${URL}"; guarded "--board, a renamed epic, a 502 on the first read of its old path: read again" e2
is "--board, a renamed epic, a 502 on the first read of its old path: one list for the merge, two reads of it" 3 "$(grep -c 'pulls/7/files' "${ROOT}/gh.log")"
ren; hat e1.md main e "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e "status: active" "agreed: $(day 0)"; for i in 2 3 4; do : > "${FX}/files.${i}.fail"; done
merge --board "${URL}"; refused "--board, a renamed epic whose old path gh cannot list" "--board: cannot tell what docs/epics/e2.md was renamed from, so whether ${URL} sets e2 ${UK} e2"
# The guard runs after the head's CI check: a red head costs no contents read.
epr e1; fx_at e1.md "${H1}" "status: active"; checks "${FX}/${H1}.checks" "$(run test completed failure)"; merge --board "${URL}"
refused "--board, a red head that sets an epic active" "the head 1111111 is not green: test (failure)"
check "--board, a red head that sets an epic active: no contents read" bash -c "! grep -q '/contents/' '${ROOT}/gh.log'"
epr e1; fx_at hok.md main "status: agreed" "grants: [epics]"; fx_at hok.md "${H1}" "status: agreed" "grants: [epics]"
fx_at e1.md "${H1}" "status: active" "hld: hok"; merge --board "${URL}"
board_merged "--board, hld: an HLD agreed with grants: [epics] at both ends"
check "--board, hld: an HLD agreed with grants: [epics] at both ends: reads the HLD at the base branch" hld_read hok
epr e1 "lead_epics = on"; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"; board_merged "--board, lead_epics = on, with no ticket"
# A later epic with no agreed:, parent: or hld: starts on the user's go: the lead writes agreed: <today>
# in the edit that sets it active, as /epic does.
epr e1; fx_at e1.md main "status: later"; fx_at e1.md "${H1}" "status: active" "agreed: $(date +%F)"; merge --board "${URL}"
board_merged "--board, later to active with agreed: <today>"
# The stage arm's flip (commands/swarm.md): a draft epic with stage: and hld:, under an HLD that grants
# epics, set active with nothing else changed. Refusing it would strand every staged epic.
epr e1; fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"
fx_at e1.md main "status: draft" "stage: v0.30.0" "hld: hs"; fx_at e1.md "${H1}" "status: active" "stage: v0.30.0" "hld: hs"
merge --board "${URL}"; board_merged "--board, a staged draft set active under an HLD granting epics"
check "--board, a staged draft set active under an HLD granting epics: reads the HLD at the base branch" hld_read hs
epr e1; fx_at e1.md main "status: active"; fx_at e1.md "${H1}" "status: active" "depends_on: []"; merge --board "${URL}"
board_merged "--board, a PR that changes no epic's status"
# Under merge = human the HLD grants merge, not epics: merge_grant lets the lead through (the active
# epic's PR merges), so the flip's refusal is the guard's own.
epr g "merge = human"; hld hm merge g; fx_at hm.md main "status: agreed" "grants: [merge]"; fx_at hm.md "${H1}" "status: agreed" "grants: [merge]"
fx_at g.md main "status: active" "hld: hm"; fx_at g.md "${H1}" "status: active" "hld: hm"; merge --board "${URL}"
board_merged "--board, merge = human, an active epic's PR under grants: [merge]"
epr g "merge = human"; fx_at hm.md main "status: agreed" "grants: [merge]"; fx_at hm.md "${H1}" "status: agreed" "grants: [merge]"
fx_at g.md main "status: draft" "hld: hm"; fx_at g.md "${H1}" "status: active" "hld: hm"; merge --board "${URL}"
guarded "--board, merge = human, a draft-to-active flip under grants: [merge]" g
check "--board, merge = human, a draft-to-active flip under grants: [merge]: reads the HLD at the base branch" hld_read hm
rm -rf "${P}/docs/hld" "${P}/docs/epics"
# Under no HLD merge_grant refuses too, but the guard runs first: its line is the one said.
epr e1 "merge = human"; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active"; merge --board "${URL}"
guarded "--board, merge = human, a draft-to-active flip under no HLD" e1
check "--board, merge = human, a draft-to-active flip under no HLD: not merge_grant's refusal" bash -c "! grep -qF 'waits on the user' '${ROOT}/out'"
# A plain merge of a story PR runs the same guard, its line with no --board: prefix.
# spr — fresh: story s's PR changes s.md and docs/epics/e1.md, a draft at the base.
spr() {
  fresh; fx_at e1.md main "status: draft"; echo 2 > "${FX}/nfiles"
  echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e1.md","status":"modified"}]' > "${FX}/files"
}
story_merged() { is "$1" "merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"; }
spr; fx_at e1.md "${H1}" "status: active"; merge "${URL}"; guarded "a story PR that sets a draft epic active with no ticket" e1
check "a story PR that sets a draft epic active with no ticket: the line has no --board: prefix" \
  grep -qxF "swarm: merge: ${URL} sets e1 ${NT} e1" "${ROOT}/out"
spr; fx_at hs.md main "status: agreed" "grants: [epics]"; fx_at hs.md "${H1}" "status: agreed" "grants: [epics]"
fx_at e1.md "${H1}" "status: active" "hld: hs"; merge "${URL}"
story_merged "a story PR that sets a draft epic active under an HLD granting epics merges"
check "a story PR that sets a draft epic active under an HLD granting epics: reads the HLD at the base branch" hld_read hs
spr; fx_at e1.md "${H1}" "status: draft" "depends_on: []"; merge "${URL}"; story_merged "a story PR that leaves the epic draft merges"
# The PR's files API lists a later head's harmless files; the pinned head (compare main...${H1}) flips e1.
spr; fx_at e1.md "${H1}" "status: active"; cp "${FX}/files" "${FX}/pinned"; { printf '{"files":'; cat "${FX}/pinned"; echo '}'; } > "${FX}/compare.main"
echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/x.md","status":"added"}]' > "${FX}/files"
merge "${URL}"; guarded "a story PR whose pinned head sets a draft epic active behind a harmless later file list" e1
# A story PR whose story names repo: other, in another repo than o/r (the board's), changes that repo's
# docs/epics/, not the board's. When gh cannot name the board's repo, merge refuses and says so. A
# story naming no repo: is the board's repo's, whatever repo its PR is in (an origin that is a fork).
OTHER=https://github.com/other/repo/pull/7
spr; fx_at e1.md "${H1}" "status: active"; item s "status: review" "prs: ${OTHER}" "repo: other"; merge "${OTHER}"
story_merged "a story PR in another repo that sets its own docs/epics/e1.md active merges"
# gh's hint on stderr beside the board's repo name is no part of the JSON merge parses (rent: with 2>&1 it
# is read as a repo gh could not name, and merge refuses).
spr; fx_at e1.md "${H1}" "status: active"; item s "status: review" "prs: ${OTHER}" "repo: other"; echo "hint: gh is running under an agent" > "${FX}/origin.hint"
merge "${OTHER}"; story_merged "a story PR in another repo, gh's hint on stderr beside the board's repo name, merges"
spr; fx_at e1.md "${H1}" "status: active"; item s "status: review" "prs: ${OTHER}" "repo: other"; echo 'gh: HTTP 502' > "${FX}/origin.fail"
merge "${OTHER}"; refused "a story PR in another repo, gh cannot name the board's repo" \
  "cannot tell whether ${OTHER}, whose story names repo other, is in the board's repo: gh repo view failed (gh: HTTP 502); run swarm.sh merge again"
spr; fx_at e1.md "${H1}" "status: active"; item s "status: review" "prs: ${OTHER}"; merge "${OTHER}"
refused "a story naming no repo:, its PR in another repo than the origin's" "${OTHER} sets e1 ${NT} e1"
# With no origin remote a second run fails the same way: the line names the fix.
spr; fx_at e1.md "${H1}" "status: active"; item s "status: review" "prs: ${OTHER}" "repo: other"
git -C "${P}" remote remove origin; merge "${OTHER}"; git -C "${P}" remote add origin "${ROOT}/origin.git"
refused "a story PR in another repo, the board's repo with no origin remote" \
  "is in the board's repo: ${P}, the board's repo, has no origin remote: add one (git remote add origin <its URL>) and run swarm.sh merge again, or merge it by hand"
# An epics/ file the guard never reads (its README.md) asks gh nothing, so a gh failure cannot refuse it.
spr; item s "status: review" "prs: ${OTHER}" "repo: other"; echo 'gh: HTTP 502' > "${FX}/origin.fail"
echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/README.md","status":"modified"}]' > "${FX}/files"
merge "${OTHER}"; story_merged "a story PR in another repo changing only docs/epics/README.md merges"
check "a story PR in another repo changing only docs/epics/README.md: no repo lookup" bash -c "! grep -q nameWithOwner '${ROOT}/gh.log'"
spr; item s "status: review" "prs: ${OTHER}" "repo: other"; echo 'gh: HTTP 502' > "${FX}/origin.fail"
echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/notes/e1.md","status":"modified"}]' > "${FX}/files"
merge "${OTHER}"; story_merged "a story PR in another repo changing only docs/epics/notes/e1.md, in a subfolder, merges"
check "a story PR in another repo changing only docs/epics/notes/e1.md, in a subfolder: no repo lookup" bash -c "! grep -q nameWithOwner '${ROOT}/gh.log'"
# The pinned head renames e1 to e2, a draft; a later push restores e1, so the PR's files API lists e1
# as modified. Its 404 at the pin is the rename's, read from the pinned compare, not gh failing.
spr; fx_at e2.md "${H1}" "status: draft"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"renamed"}]}' > "${FX}/compare.main"
merge "${URL}"; story_merged "a story PR whose pinned head renames an epic a later push restores merges"
# A story PR's rename is read from the pinned compare too: e1, active, becomes e2 with its heading.
spr; hat e1.md main e "status: active"; hat e2.md "${H1}" e "status: active"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"renamed"}]}' > "${FX}/compare.main"
merge "${URL}"; story_merged "a story PR whose pinned head renames an active epic, heading kept, merges"
spr; hat e1.md main e "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e "status: active" "agreed: $(day 0)"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"renamed"}]}' > "${FX}/compare.main"
merge "${URL}"; guarded "a story PR whose pinned head renames a draft and sets it active, the agreed: its base copy had kept" e2
# The deleted epic is read from the pinned compare too: removed there, not renamed.
spr; hat old.md main old "status: draft" "agreed: $(day 0)"; hat e2.md "${H1}" e2 "status: active" "agreed: $(day 0)"; echo 3 > "${FX}/nfiles"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e2.md","status":"added"},{"filename":"docs/epics/old.md","status":"removed"}]}' > "${FX}/compare.main"
merge "${URL}"; refused "a story PR whose pinned head deletes a draft and adds an unpaired active epic with its agreed:" "merge: ${URL} sets e2 ${REUSED} e2"
# The base branch is URL-quoted whole in that compare, as pinned_files quotes it: a / in its name.
spr; echo release/x > "${FX}/base"; hat e1.md 'release%2Fx' e "status: active"; hat e2.md "${H1}" e "status: active"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e2.md","previous_filename":"docs/epics/e1.md","status":"renamed"}]}' > "${FX}/compare.release%2Fx"
merge "${URL}"; story_merged "a story PR into release/x whose pinned head renames an active epic merges"
check "a story PR into release/x: the compare names the base quoted whole" grep -q "compare/release%2Fx\.\.\.${H1}" "${ROOT}/gh.log"
# A base holding # or % never reaches a compare: the name gh gave is refused first.
spr; echo 'rel#1%2' > "${FX}/base"; merge "${URL}"
refused "a story PR whose base branch holds # and %" "gh gave no head SHA, base branch or file count for ${URL}"
# That read is bounded as the pinned list is: here the epic's first contents read makes the compares hang.
# The bound is 8 s, room for the pinned list's own read on a loaded machine; its 3 reads stop well
# before the 60 s one unbounded hung read takes.
spr; echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e1.md","status":"removed"}]}' > "${FX}/compare.main"
echo "touch '${FX}/compare.hang'" > "${FX}/on-contents"; t0=${SECONDS}; merge SWARM_BASE_MOVED_WAIT=8 "${URL}"
refused "a story PR removing an epic, its pinned compare read hanging" "gh cannot read docs/epics/e1.md at 1111111"
check "a story PR removing an epic, its pinned compare read hanging: stops within 55 s" test $((SECONDS - t0)) -lt 55
is "a story PR removing an epic, its pinned compare read hanging: one bound over the gone reads, so one of them" 2 "$(pinned_reads)"
# A 404 there is not read again: only a transient gh error is.
spr; echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e1.md","status":"removed"}]}' > "${FX}/compare.main"
echo "mv '${FX}/compare.main' '${FX}/compare.main.was'; echo 'Not Found' > '${FX}/compare.main.404'" > "${FX}/on-contents"; merge "${URL}"
refused "a story PR removing an epic, a 404 on its gone read" "gh cannot read docs/epics/e1.md at 1111111"
is "a story PR removing an epic, a 404 on its gone read: read once" 2 "$(pinned_reads)"
# And read again after a 502, as the pinned list's read is: read 1 is that list's, read 2 merge_gone's first.
spr; echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e1.md","status":"removed"}]}' > "${FX}/compare.main"
: > "${FX}/compare.main.2.fail"; merge "${URL}"; story_merged "a story PR removing an epic, a 502 on its gone read: read again, it merges"
# The epic's own contents reads are bounded the same way: here the first, e1 at the head, hangs. Read
# through, e1 is a draft there and the PR merges, so the refusal is the bound's, not the fixture's.
spr; fx_at e1.md "${H1}" "status: draft"; touch "${FX}/contents.hang"; t0=${SECONDS}; merge SWARM_BASE_MOVED_WAIT=2 "${URL}"
refused "a story PR changing an epic, its contents read hanging" "merge: gh cannot read docs/epics/e1.md at 1111111, so whether ${URL} sets e1 ${UK} e1"
check "a story PR changing an epic, its contents read hanging: stops within 55 s" test $((SECONDS - t0)) -lt 55
# A file read that dies saying nothing (it crashed, or within could not start it) names the exit. A gh
# before the fixture's on PATH kills the process that asked for the PR's files at its head (compare
# main...<head>): the first ancestor that is not a gh run with those arguments, past swarm.sh's gh shim.
granted merge; mkdir -p "${ROOT}/kill"
printf '#!/usr/bin/env bash\nreal="%s"; want="%s"\n' "${ROOT}/bin/gh" "api repos/o/r/compare/main...${H1}" > "${ROOT}/kill/gh"
cat >> "${ROOT}/kill/gh" <<'STUB'
[ "$*" = "${want}" ] || exec "${real}" "$@"
g=${PPID}
for _ in 1 2 3 4 5; do
  case "$(ps -o command= -p "${g}")" in *"${want}"*) g=$(ps -o ppid= -p "${g}" | tr -d ' ') ;; *) break ;; esac
done
kill -9 "${g}"; exit 1
STUB
chmod +x "${ROOT}/kill/gh"; merge PATH="${ROOT}/kill:${ROOT}/bin:${PATH}" "${URL}"
refused "merge = human, a story PR whose file read dies saying nothing" "exited 137 and said nothing), so it waits on the user's merge"
# --board reads the board's repo through the same bounded lookup, and names gh's reason.
epr e1; echo 'gh: HTTP 502' > "${FX}/origin.fail"; merge --board "${URL}"
refused "--board, gh cannot name the board's repo" "--board: gh repo view failed (gh: HTTP 502)"
# The board in a project that is not a git repo: no PR changes it, so a story PR's docs/epics/ is its
# own repo's, never read.
spr; fx_at e1.md "${H1}" "status: active"; mv "${P}/.git" "${P}/.git.off"; merge "${URL}"; mv "${P}/.git.off" "${P}/.git"
check "a story PR in a project that is not a git repo: no epic refusal" bash -c "! grep -qF 'sets e1' '${ROOT}/out'"
check "a story PR in a project that is not a git repo: no epic read" bash -c "! grep -qF '/contents/docs/epics/' '${ROOT}/gh.log'"
spr; fx_at e1.md "${H1}" "status: active"; : > "${FX}/wf.e1.md.main.fail"; merge "${URL}"
refused "a story PR, a 502 on the epic's read at the base" "merge: gh cannot read docs/epics/e1.md at main, so whether ${URL} sets e1 ${UK} e1"
# Under merge = human the guard runs before merge_grant, which lets s's PR through under grants: [merge].
granted merge; fx_at e1.md main "status: draft"; fx_at e1.md "${H1}" "status: active"; echo 2 > "${FX}/nfiles"
echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"docs/epics/e1.md","status":"modified"}]' > "${FX}/files"
merge "${URL}"; guarded "merge = human, a story PR under grants: [merge] that sets a draft epic active with no ticket" e1
rm -rf "${P}/docs/hld" "${P}/docs/epics"

finish "merge-rules who"
