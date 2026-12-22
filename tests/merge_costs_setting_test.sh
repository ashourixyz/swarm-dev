#!/usr/bin/env bash
# merge_costs_setting_test.sh — merge_costs. It reads off with no setting, and a value other than off or
# on fails, naming the key and its line. Under merge = agent, unset or off, swarm.sh merge holds a costs:
# money story's PR with hold=money and gh merges nothing; on, it merges that PR once, printing and logging
# the story, its costs: value and the setting, and the same goes for a child stacked on a costs: money
# parent and for --board, both a costs: money story's PR and a board PR that changes a costs: line. On
# lifts only that hold: a story it cannot read, a costs walk that fails and a protected path still hold the PR, and under
# merge = human, an HLD granting merge, the story's PR and the board PR are still held. With it on,
# status lists no row for a costs: money PR, which the swarm merges, and the conductor's brief says merge merges it. From a
# review agent's pane, a passed review's hand-off (_pr-ready, review --head, merge --head) merges a costs:
# money PR once with it on, and with it off merge holds it. On merge_fixture.sh, as
# merge_protected_setting_test.sh is.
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

LIFTED="costs: s has costs: money, merged under merge_costs = on"
# A board PR that turns story t's costs: money to none.
COSTS_DIFF='diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,3 +2,3 @@\n status: review\n-costs: money\n+costs: none\n'
BOARD_LIFTED="costs: ${URL} changes a costs: line in docs/stories/t.md, merged under merge_costs = on"
merges() { grep -c '^pr merge' "${ROOT}/gh.log" || true; }
# lacks <text> <file> — <file> has no line holding <text>.
lacks() { ! grep -qF -- "$1" "$2"; }
not_logged() { ! logged "$1"; }
# money [config line]... — fresh, with story s, in review, costs: money.
money() { fresh "$@"; item s "status: review" "prs: ${URL}" "costs: money"; }
# board_costs [config line]... — fresh with no story s, and a board PR whose diff changes a costs: line.
board_costs() { fresh "$@"; rm "${S}"; printf '%b' "${COSTS_DIFF}" > "${FX}/diff"; }
# hold_field — the hold= field of the last merge line in events.tsv, or nothing.
hold_field() { awk -F'\t' '$2 == "merge"' "${P}/.swarm/events.tsv" | tail -1 | grep -o 'hold=[a-z-]*' || true; }
# sw <command>... — swarm.sh in the project outside herdr, its output in ${ROOT}/out.
sw() { (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" > "${ROOT}/out" 2>&1) || rc=$?; }

# --- The setting: off with none, and a value other than off or on fails, naming the key and its line.
fresh; rc=0; sw config merge_costs
is "merge_costs unset: swarm.sh config merge_costs prints off" "0|off" "${rc}|$(cat "${ROOT}/out")"
money "merge_costs = maybe"; merge "${URL}"
is "merge_costs = maybe: exits non-zero" 1 "${rc}"
check "merge_costs = maybe: names the key and its line" said ".claude/swarm/config:2: merge_costs must be off or on, not 'maybe'"
check "merge_costs = maybe: no pr merge" not_merged

# --- merge = agent, unset and off: the costs: money hold stands, with hold=money, and gh merges nothing.
for name in "merge_costs unset" "merge_costs off"; do
  if [[ "${name}" == *off ]]; then money "merge_costs = off"; else money; fi
  merge "${URL}"
  refused "${name}: a costs: money story's PR" "held: s costs money; the user merges it"
  is "${name}: the held line carries hold=money" hold=money "$(hold_field)"
  check "${name}: no merge_costs line" lacks 'merged under merge_costs' "${ROOT}/out"
done

# --- merge = agent, on: gh merges it once, and the output and events.tsv name the story, its costs:
# value and the setting.
money "merge_costs = on"; merge "${URL}"
is "merge_costs on: a costs: money story's PR exits 0" 0 "${rc}"
is "merge_costs on: gh pr merge ran once" 1 "$(merges)"
check "merge_costs on: says ${LIFTED}" said "${LIFTED}"
is "merge_costs on: events.tsv names the story, its costs: and the setting, then the merge" \
  "merge s ${LIFTED}|merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
# Any value but none is lifted as money is, and the line names it.
fresh "merge_costs = on"; item s "status: review" "prs: ${URL}" "costs: maybe"; merge "${URL}"
is "merge_costs on: costs: maybe merges, naming the value" \
  "0|1|merge s costs: s has costs: maybe, merged under merge_costs = on" "${rc}|$(merges)|$(events | head -1)"
# A child stacked on a costs: money parent: the line names the parent.
fresh "merge_costs = on"; item s "status: blocked" "depends_on: [p]" "prs: ${URL}"
item p "status: review" "costs: money" "prs: https://github.com/o/r/pull/8"
mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
merge "${URL}"
is "merge_costs on: a child stacked on a costs: money parent merges" 0 "${rc}"
check "merge_costs on: the stacked child's line names the parent p" said "costs: p has costs: money, merged under merge_costs = on"
# Logged under e, the item in review that merges: a merge line under p would be p's last, and hide a
# hold p had (merge_refused).
check "merge_costs on: the stacked child's line is logged under e, the item merged" logged "^merge e costs: p has costs: money, merged under merge_costs = on"
check "merge_costs on: no merge line under the parent p" not_logged "^merge p "
rm -rf "${P}/docs/epics" "${P}/docs/stories/p.md"

# --- On lifts only the costs: hold. A story that cannot be read still holds the PR (fails closed).
money "merge_costs = on"; item a "status: ready"; chmod 000 "${P}/docs/stories/a.md"; merge "${URL}"
refused "merge_costs on: a story on the board that cannot be read" "cannot be read, so whether it costs money is unknown"
is "merge_costs on: the unreadable story's hold carries hold=money" hold=money "$(hold_field)"
chmod 644 "${P}/docs/stories/a.md"; rm -f "${P}/docs/stories/a.md"
# A costs walk that fails holds the PR too, by its URL, which merge_costs never lifts: a SWARMDEV_BIN whose
# _reader money-why exits 1 (crashed), or that takes its own execute bit away there, so binary_run dies
# (gone). If the walk's failure gave a why that starts with the story's slug, merge would lift it and merge.
REAL_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
for how in crashed gone; do
  # shellcheck disable=SC2016 # the wrapper expands $0, $1, $2 and $@ when it runs
  printf '#!/bin/sh\n[ "$1 $2" != "_reader money-why" ] || { %sexit 1; }\nexec "%s" "$@"\n' \
    "$([[ "${how}" == gone ]] && echo 'chmod -x "$0"; ')" "${REAL_BIN}" > "${ROOT}/swarm-${how}"
  chmod +x "${ROOT}/swarm-${how}"
  money "merge_costs = on"; merge "SWARMDEV_BIN=${ROOT}/swarm-${how}" "${URL}"
  # Read from events.tsv, not the output: once the binary is gone, merge_release's own binary run dies
  # after the hold is logged, before merge prints it.
  is "merge_costs on: the costs walk ${how}: exits non-zero" 1 "${rc}"
  check "merge_costs on: the costs walk ${how}: no pr merge" not_merged
  is "merge_costs on: the costs walk ${how}: its one merge line holds the PR by its URL, hold=money" \
    "merge ${URL} held: ${URL} (no answer came for its stories' costs, so whether it costs money is unknown); the user merges it|hold=money" \
    "$(events | grep '^merge ' | paste -sd'|' -)|$(hold_field)"
done
# A protected path is still held, unless merge_protected is on too.
WF=.github/workflows/x.yml
protected() { echo "[{\"filename\":\"docs/stories/s.md\",\"status\":\"modified\"},{\"filename\":\"${WF}\",\"status\":\"modified\"}]" > "${FX}/files"; echo 2 > "${FX}/nfiles"; }
money "merge_costs = on"; protected; merge "${URL}"
is "merge_costs on: a costs: money story's PR changing ${WF}: exits non-zero" 1 "${rc}"
check "merge_costs on: the costs: hold was passed first" said "${LIFTED}"
check "merge_costs on: held for the protected path" said "held: s changes ${WF}, which only the user merges"
is "merge_costs on: the protected hold carries hold=protected" hold=protected "$(hold_field)"
check "merge_costs on, a protected path: no pr merge" not_merged
money "merge_costs = on" "merge_protected = on"; protected; merge "${URL}"
is "merge_costs and merge_protected on: the same PR merges once" "0|1" "${rc}|$(merges)"

# --- --board, under merge = agent: a costs: money story's PR, and a board PR that changes a costs: line.
money "merge_costs = off"; merge --board "${URL}"
refused "merge_costs off: --board for a costs: money story's PR" "held: s costs money"
money "merge_costs = on"; merge --board "${URL}"
is "merge_costs on: --board for a costs: money story's PR merges once" "0|1" "${rc}|$(merges)"
check "merge_costs on: --board for a costs: money story's PR says ${LIFTED}" said "${LIFTED}"
check "merge_costs on: --board logs it under the URL, not the story" logged "^merge ${URL} ${LIFTED}"
board_costs "merge_costs = off"; merge --board "${URL}"
refused "merge_costs off: a board PR that changes a costs: line" "held: ${URL} changes a costs: line in docs/stories/t.md; the user merges it"
is "merge_costs off: the board PR's held line carries hold=money" hold=money "$(hold_field)"
board_costs "merge_costs = on"; merge --board "${URL}"
is "merge_costs on: a board PR that changes a costs: line merges once" "0|1" "${rc}|$(merges)"
check "merge_costs on: the board PR says ${BOARD_LIFTED}" said "${BOARD_LIFTED}"
is "merge_costs on: events.tsv has the board PR's line, then the merge" \
  "merge ${URL} ${BOARD_LIFTED}|merge ${URL} ok|main-ci ${URL} ok" "$(events | paste -sd'|' -)"

# --- merge = human, on, under an agreed HLD granting merge: both are still held.
# granted [front-matter line]... — merge = human and merge_costs = on; story s in review under epic g,
# whose hld: names agreed HLD h, which grants merge.
granted() {
  fresh "merge = human" "merge_costs = on"; mkdir -p "${P}/docs/hld" "${P}/docs/epics"
  printf -- '---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n' > "${P}/docs/hld/h.md"
  printf -- '---\nstatus: active\nhld: h\n---\n\n# g\n' > "${P}/docs/epics/g.md"; cp "${P}/docs/epics/g.md" "${FX}/wf.g.md"
  item s "status: review" "prs: ${URL}" "epic: g" "$@"
}
granted; merge "${URL}"
is "merge = human, merge_costs on, under grants: [merge]: a story PR with no costs: merges" 0 "${rc}"
granted "costs: money"; merge "${URL}"
refused "merge = human, merge_costs on, under grants: [merge]: a costs: money story's PR" "held: s costs money; the user merges it"
is "merge = human, merge_costs on: the held line carries hold=money" hold=money "$(hold_field)"
granted; rm "${S}"; echo '[{"filename":"docs/epics/g.md","status":"modified"}]' > "${FX}/files"
printf 'diff --git a/docs/epics/g.md b/docs/epics/g.md\n--- a/docs/epics/g.md\n+++ b/docs/epics/g.md\n@@ -2,3 +2,3 @@\n status: active\n-costs: money\n+costs: none\n' > "${FX}/diff"
merge --board "${URL}"
refused "merge = human, merge_costs on, under grants: [merge]: a board PR that changes a costs: line" \
  "held: ${URL} changes a costs: line in docs/epics/g.md; the user merges it"
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- merge = agent, on: status lists no costs: money PR as the user's, and the conductor's brief has
# the review agent merge it. Off, both are as before (merge_rules_who_test.sh).
money "merge_costs = on"; rc=0; sw status
check "merge_costs on: status lists no row for s's PR, which the swarm merges" lacks 'awaiting your merge' "${ROOT}/out"
check "merge_costs on: status says (costs money) nowhere" lacks '(costs money)' "${ROOT}/out"
# conduct writes the brief before it opens a workspace, which a failing herdr then refuses.
cp "${REPO}/tests/claude_stub.sh" "${ROOT}/bin/claude"; touch "${ROOT}/agents.fail"
for cfg in "merge_costs = on" "merge_costs = off"; do
  mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
  money "${cfg}"; b="${P}/.swarm/briefs/conduct-e.md"; rm -f "${b}"
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" conduct e >/dev/null 2>&1) || true
  if [[ "${cfg}" == *on ]]; then
    # shellcheck disable=SC2016 # the backticks are the brief's
    check "merge_costs on: the conductor's brief says swarm.sh merge merges a costs: money PR" \
      grep -qF 'with merge_costs = on, `swarm.sh merge` merges it and says so' "${b}"
    check "merge_costs on: the conductor's brief has no costs: money hold" lacks 'held: <slug> costs' "${b}"
    check "merge_costs on: the conductor's brief has no wait on a costs: money merge" lacks 'costs: money` one waits' "${b}"
    check "merge_costs on: the conductor's brief has no rule for a (costs money) refusal" lacks 'If the refusal ends' "${b}"
  else
    check "merge_costs off: the conductor's brief has the costs: money hold" grep -qF 'held: <slug> costs' "${b}"
    check "merge_costs off: the conductor's brief has the rule for a (costs money) refusal" grep -qF 'If the refusal ends' "${b}"
  fi
done
rm -f "${ROOT}/agents.fail"; rm -rf "${P}/docs/epics"

# --- From review-s's pane, under merge = agent: a passed review's hand-off, in the order the brief's pass
# step (internal/brief's Handoff) gives it. Story s has costs: money and is not yet in review; its PR is a green
# draft at ${H1}. The agent writes a pass of ${H1} to .swarm/reviews/s.md, runs _pr-ready, then review
# --head and merge --head. With merge_costs = on the PR merges once, at ${H1}; with it off, merge holds it.
# Every other case here starts at merge, outside herdr.
cp "${ROOT}/bin/gh" "${ROOT}/merge-gh"
# gh answers _pr-ready's read of the PR's review threads with none, at the PR's head (${FX}/head), and
# hands every other call to merge_fixture.sh's gh.
printf '#!/usr/bin/env bash\nFX="%s"; LOG="%s"; NEXT="%s"\n' "${FX}" "${ROOT}/gh.log" "${ROOT}/merge-gh" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  *reviewThreads*) echo "$*" >> "${LOG}"; IFS= read -r h < "${FX}/head"
                   printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' "${h}" ;;
  *) exec "${NEXT}" "$@" ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"
# handoff [config line]... — fresh, with story s building and costs: money, its PR a draft at ${H1}, and
# pane w:r review-s's: its tab record, herdr's agent in it and the agents.tsv line with role review, as
# merge_rules_who_test.sh's reviewer sets them. Then the agent's three steps, each one's exit and output
# kept: ready_rc and ready_out, review_rc, review_out and reviewed (in_review's answer before merge,
# whose reconcile finishes s), then merge's rc and ${ROOT}/out.
handoff() {
  fresh "$@"; item s "status: building" "costs: money"; echo true > "${FX}/draft"
  printf 'w:r review-s\n' > "${P}/.swarm/state/r"
  printf 'conduct-e w:c\nt w:b\nreview-s w:r\n' > "${ROOT}/agents"
  printf '2026-10-26\treview\treview-s\tclaude\tsonnet\thigh\t-\n' > "${P}/.swarm/agents.tsv"
  mkdir -p "${P}/.swarm/reviews"; printf 'head: %s\n\n## Findings\n\nNone.\n' "${H1}" > "${P}/.swarm/reviews/s.md"
  ready_rc=0; ready_out="$(in_pane _pr-ready s "${URL}")" || ready_rc=$?
  review_rc=0; review_out="$(in_pane review s --head "${H1}" "${URL}")" || review_rc=$?
  reviewed=no; if in_review; then reviewed=yes; fi
  merge HERDR_ENV=1 HERDR_PANE_ID=w:r --head "${H1}" "${URL}"
}
# in_pane <command>... — swarm.sh in the project from pane w:r, its output and errors on stdout.
in_pane() { (cd "${P}" && env -u SWARM_PROJECT -u SWARM_AGENT HERDR_ENV=1 HERDR_PANE_ID=w:r PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# in_review — story s's state file says status: review and prs: ${URL}.
in_review() { grep -qx 'status: review' "${P}/.swarm/board-state/stories/s" && grep -qxF "prs: ${URL}" "${P}/.swarm/board-state/stories/s"; }
for cfg in "merge_costs = on" "merge_costs = off"; do
  handoff "${cfg}"; c="review-s's pane, ${cfg}"
  is "${c}: _pr-ready exits 0, marking the draft ready at ${H1}" \
    "0|marked ready for review: ${URL} at ${H1}, a draft until s's review passed on ${H1:0:7}" "${ready_rc}|${ready_out}"
  is "${c}: gh pr ready ran once, and the PR is no draft" "1|false" "$(grep -c '^pr ready' "${ROOT}/gh.log")|$(cat "${FX}/draft")"
  is "${c}: review exits 0" "0|review: s ${URL}" "${review_rc}|$(tail -1 <<< "${review_out}")"
  is "${c}: review puts s in review on ${URL}" yes "${reviewed}"
  check "${c}: events.tsv has review's pass of s" logged '^review-finished s ok'
  if [[ "${cfg}" == *on ]]; then
    is "${c}: merge exits 0" 0 "${rc}"
    is "${c}: gh pr merge ran once, at ${H1}" "1|1" "$(merges)|$(grep -c "^pr merge .*--match-head-commit ${H1}" "${ROOT}/gh.log")"
    check "${c}: merge says ${LIFTED}" said "${LIFTED}"
  else
    refused "${c}: merge" "held: s costs money; the user merges it"
    is "${c}: the held line carries hold=money" hold=money "$(hold_field)"
  fi
done
cp "${ROOT}/merge-gh" "${ROOT}/bin/gh"

finish "merge costs setting"
