#!/usr/bin/env bash
# next_test.sh — `swarm.sh next` against small throwaway boards, one per case. next_release_test.sh
# and next_agents_test.sh hold the rest of its cases. The step checks at the end read the steps this
# file's cases reach, which take in every step.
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

expect "empty board" "done"
if [[ "${out}" == *"/epic <title>"* ]]; then echo "ok   an empty board names the /epic step"
else echo "FAIL an empty board does not name /epic <title>: ${out}"; fails=$((fails + 1)); fi
expect "draft epic waits on the user, not planned" "gate" \
  "item epics/e1.md 'status: draft'"
if [[ "${out}" == *"draft epic: e1, run /epic e1"* ]]; then echo "ok   a draft epic is named as waiting on the user"
else echo "FAIL a draft epic is not named as waiting on the user: ${out}"; fails=$((fails + 1)); fi
expect "draft epic once active is planned" "plan-epic e1" \
  "item epics/e1.md 'status: active'"
# A built epic (its only story planned, then deleted by its merge on the board's history) is sent to
# conduct while its report is missing or older than that merge, and gets no step once it has a fresh
# one; a never-planned active epic in a repo with history is still planned. No line of next's output
# offers a built epic a plan: not the step, and not the no-plan idle line, as plannable_epics leaves it
# out. The fixture commits are unsigned: the repo is thrown away with the case.
# shellcheck disable=SC2034 # the steps expect evals use it
GIT_T=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
BUILT=("item epics/e1.md 'status: active'" "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"
  "\"\${GIT_T[@]}\" add -A && \"\${GIT_T[@]}\" commit -qm plan"
  "git rm -q docs/stories/s1.md && GIT_COMMITTER_DATE=2026-01-01T00:00:00Z \"\${GIT_T[@]}\" commit -qm 'Merge story/s1'")
REPORT="mkdir -p .swarm && echo report > .swarm/conduct-e1.report.md"
expect "a built epic with no report is conducted, not planned" "conduct e1" "${BUILT[@]}"
has_line "the built epic's why says it has no report" "the active epic e1 is built and has no conductor's report: its conductor reports at once"
no_text "no line offers the unreported built epic a plan" "plan-epic e1"
expect "a built epic whose report is older than its last story's merge is conducted" "conduct e1" \
  "${BUILT[@]}" "${REPORT} && touch -t 202001010000 .swarm/conduct-e1.report.md"
has_line "the built epic's why says its report is stale" \
  "the active epic e1 is built, and its conductor's report is older than its last story's merge: its conductor reports at once"
no_text "no line offers the built epic with a stale report a plan" "plan-epic e1"
expect "a built epic whose report is newer than its last story's merge gets no step" "done" "${BUILT[@]}" "${REPORT}"
if grep -qxE 'conduct e1|plan-epic e1' <<< "${out}"; then echo "FAIL a reported built epic is conducted or planned: ${out}"; fails=$((fails + 1))
else echo "ok   a reported built epic is neither conducted nor planned"; fi
# A new epic that takes a finished epic's slug: the old file deleted (its Finish PR), a new one added
# after, the old report still there and newer than the old merge. The old history is not the new epic's.
expect "a new epic that takes a finished epic's slug is planned, not read as built" "plan-epic e1" \
  "${BUILT[@]}" "git rm -q docs/epics/e1.md && \"\${GIT_T[@]}\" commit -qm 'Finish e1'" \
  "item epics/e1.md 'status: active'" "\"\${GIT_T[@]}\" add -A && \"\${GIT_T[@]}\" commit -qm 'e1 again'" "${REPORT}"
expect "a new epic file not committed yet that takes a finished epic's slug is planned too" "plan-epic e1" \
  "${BUILT[@]}" "git rm -q docs/epics/e1.md && \"\${GIT_T[@]}\" commit -qm 'Finish e1'" \
  "item epics/e1.md 'status: active'" "${REPORT}"
expect "a never-planned active epic in a repo with history is planned" "plan-epic e1" \
  "item epics/e1.md 'status: active'" "\"\${GIT_T[@]}\" add -A && \"\${GIT_T[@]}\" commit -qm plan"
expect "an escalated story comes before a draft epic" "escalated esc" \
  "item epics/e1.md 'status: draft'" \
  "item stories/esc.md 'status: ready' 'kind: lead' 'escalated_from: code'"
expect "a draft epic is in the gate beside a lead story" "gate" \
  "item epics/e1.md 'status: draft'" \
  "item stories/l.md 'status: ready' 'kind: lead'"
if [[ "${out}" == *"lead: l"* && "${out}" == *"draft epic: e1, run /epic e1"* ]]; then echo "ok   the gate lists the lead story and the draft epic"
else echo "FAIL the gate does not list both the lead story and the draft epic: ${out}"; fails=$((fails + 1)); fi
# A draft the epic guard would let go active unagreed is the lead's: a parent: naming a split epic (kid,
# itself the split's open child), an hld: naming an agreed HLD that grants epics (underh). A parent: of
# a draft (dkid), an HLD without the grant (underg) and a plain draft keep the /epic path.
expect "drafts the lead may set active are in the gate" "gate" \
  "item epics/par.md 'status: split'" "item epics/kid.md 'status: draft' 'parent: par'" \
  "item hld/h.md 'status: agreed' 'grants: [epics]'" "item epics/underh.md 'status: draft' 'hld: h'" \
  "item hld/g.md 'status: agreed' 'grants: [merge]'" "item epics/underg.md 'status: draft' 'hld: g'" \
  "item epics/plain.md 'status: draft'" "item epics/dkid.md 'status: draft' 'parent: plain'"
has_line "a draft whose parent: is split is the lead's" "  draft epic: kid, the lead sets it active (parent par is split)"
has_line "a draft under an HLD granting epics is the lead's" "  draft epic: underh, the lead sets it active (hld h grants epics)"
has_line "a draft whose parent: is a draft keeps the /epic path" "  draft epic: dkid, run /epic dkid"
has_line "a draft under an HLD without the epics grant keeps the /epic path" "  draft epic: underg, run /epic underg"
has_line "a plain draft keeps the /epic path" "  draft epic: plain, run /epic plain"
# An active parent with a story, so next reaches the gate instead of offering to plan it.
expect "a draft whose parent: is active is in the gate" "gate" \
  "item epics/par.md 'status: active'" "item stories/ps.md 'status: later' 'epic: par'" \
  "item epics/kid.md 'status: draft' 'parent: par'"
has_line "a draft whose parent: is active is the lead's" "  draft epic: kid, the lead sets it active (parent par is active)"
# A draft with a stage: next cannot open (no hld:) is never the lead's this way: it goes through /epic.
expect "with lead_epics = on any draft is the lead's" "gate" \
  "item epics/plain.md 'status: draft'" "item epics/st.md 'status: draft' 'stage: v1.4.0'" \
  "mkdir -p .claude/swarm && echo 'lead_epics = on' > .claude/swarm/config"
has_line "with lead_epics = on a plain draft is the lead's" "  draft epic: plain, the lead sets it active (lead_epics = on)"
has_line "with lead_epics = on a draft whose stage: next cannot open keeps the /epic path" "  draft epic: st, run /epic st"
# A draft HLD waits on the user, listed under waiting on you; a superseded one, and the README, are not.
expect "a draft HLD waits on the user" "gate" \
  "item hld/2026-01-01-a.md 'status: draft'"
if [[ "${out}" == *"draft hld: 2026-01-01-a, run /hld 2026-01-01-a"* ]]; then echo "ok   a draft HLD is named as waiting on the user"
else echo "FAIL a draft HLD is not named as waiting on the user: ${out}"; fails=$((fails + 1)); fi
# An agreed HLD is planned until its front matter says planned:, then finished once no epic names it.
expect "an agreed HLD with no planned: is planned, a superseded one is not" "plan-hld 2026-01-01-b" \
  "item hld/2026-01-01-b.md 'status: agreed'" \
  "item hld/2026-01-01-c.md 'status: superseded'"
# board-pr, grants and finish refuse a name outside a-z, 0-9 and -: next offers no /plan-hld that
# would fail at its end, and the gate names the rename.
for n in a_b a.b; do
  expect "an agreed HLD named ${n} gets no plan-hld step" "gate" "item hld/${n}.md 'status: agreed'"
  has_line "the gate lists the HLD named ${n} with the rename" \
    "  hld cannot be planned: ${n}, its name needs only a-z, 0-9 and -, starting with a letter or digit: rename the file and every hld: that names it"
done
expect "a blocked HLD does not hide a valid one beside it" "plan-hld b" \
  "item hld/a_b.md 'status: agreed'" "item hld/b.md 'status: agreed'"
expect "an agreed HLD whose ## Epics holds a hand-written link is still planned" "plan-hld h" \
  "item hld/h.md 'status: agreed'" "item epics/e1.md 'status: later'" \
  "printf '%s\n' '- [e1](../epics/e1.md)' >> docs/hld/h.md"
# plan_hld puts a plan PR under no grant unless ## Epics is the HLD's last section (epics_last):
# next offers no /plan-hld that ends in a PR the user must merge by hand, and the gate says why.
EPICS_LAST="end the HLD with a line that is exactly ## Epics, and after it only blank lines and lines - [<slug>](../epics/<slug>.md) naming epics on the board"
expect "an agreed HLD with no ## Epics gets no plan-hld step" "gate" \
  "item hld/h.md 'status: agreed'" "sed -i.bak '/^## Epics\$/d' docs/hld/h.md && rm docs/hld/h.md.bak"
has_line "the gate says to end the HLD with no ## Epics with one" "  hld cannot be planned: h, ${EPICS_LAST}"
expect "an agreed HLD with an appendix after ## Epics gets no plan-hld step" "gate" \
  "item hld/h.md 'status: agreed'" "printf '%s\n' '## Appendix' 'notes' >> docs/hld/h.md"
has_line "the gate says to end the HLD with an appendix with ## Epics" "  hld cannot be planned: h, ${EPICS_LAST}"
expect "an open plan PR (its worktree) lets the HLD fall through to the next arm" "escalated esc" \
  "item hld/h.md 'status: agreed'" \
  "item stories/esc.md 'status: ready' 'kind: lead' 'escalated_from: code'" \
  "mkdir -p \"\${PWD}-wt/_board-plan-h\""
expect "an open plan PR with nothing else open is a gate row, not done" "gate" \
  "item hld/h.md 'status: agreed'" \
  "mkdir -p \"\${PWD}-wt/_board-plan-h\""
if [[ "${out}" == *"plan PR awaiting merge: h"* ]]; then echo "ok   the gate lists the plan PR awaiting merge"
else echo "FAIL the gate does not list the plan PR: ${out}"; fails=$((fails + 1)); fi
expect "a planned HLD with an epic carrying its hld: plans the epic" "plan-epic e1" \
  "item hld/h.md 'status: agreed' 'planned: 2026-10-24'" \
  "item epics/e1.md 'status: active' 'hld: h'"
# An HLD decomposed through /epic before planned: existed has epics carrying its hld:: never planned again.
expect "an agreed HLD with no planned: and an epic carrying its hld: is not planned again" "gate" \
  "item hld/h.md 'status: agreed'" \
  "item epics/e1.md 'status: later' 'hld: h'"
if [[ "${out}" != *"plan-hld"* ]]; then echo "ok   an HLD with an epic carrying its hld: gets no plan-hld"
else echo "FAIL an HLD with an epic carrying its hld: gets plan-hld: ${out}"; fails=$((fails + 1)); fi
# On a board outside the repo /plan-hld writes epics in place with no PR, so an interrupted run leaves
# epics naming the HLD and no planned:. Its marker, .swarm/<hld>/writing-epics (one slug per line, there
# until planned: is set), is the evidence it wrote them: then it is planned again, unless work started.
HLDEXT="${STUB_BIN}/hld-ext-board"
OUT_HLD=("item hld/h.md 'status: agreed'" "item epics/e1.md 'status: later' 'hld: h'")
OUT_MOVE="mv docs '${HLDEXT}' && mkdir -p .claude/swarm && echo 'board_dir = ${HLDEXT}' > .claude/swarm/config"
OUT_MARK="mkdir -p .swarm/h && echo e1 > .swarm/h/writing-epics"
# The decomposition answer alone, even one newer than the HLD, is no evidence the run wrote an epic.
OUT_LEAD="mkdir -p .swarm/h && echo '{\"epics\": [{\"slug\": \"e1\"}]}' > .swarm/h/hld-lead.json && touch -t 202601010000 docs/hld/h.md"
# /plan-hld writes in place there, with no plan PR for grants to refuse: a section after ## Epics blocks nothing.
expect "outside the repo, an agreed HLD with an appendix after ## Epics is still planned" "plan-hld h" \
  "item hld/h.md 'status: agreed'" "printf '%s\n' '## Appendix' 'notes' >> docs/hld/h.md" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, epics naming the HLD, no planned: and the run's marker listing them: plan again" "plan-hld h" \
  "${OUT_HLD[@]}" "${OUT_MARK}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, epics naming the HLD and no .swarm/<hld>/ output: not planned again" "gate" \
  "${OUT_HLD[@]}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, an hld-lead answer proposing the epic but no marker: not planned again" "gate" \
  "${OUT_HLD[@]}" "${OUT_LEAD}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, an epic naming the HLD that the marker does not list: not planned again" "gate" \
  "${OUT_HLD[@]}" "${OUT_MARK}" "item epics/e2.md 'status: later' 'hld: h'" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, the run's epic agreed and built (a done story): not planned again" "done" \
  "item hld/h.md 'status: agreed'" "item epics/e1.md 'status: active' 'hld: h'" \
  "item stories/s1.md 'status: done' 'epic: e1'" "${OUT_MARK}" "${OUT_LEAD}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
# finish deletes a story's file on a board outside the repo, so the project's log is what says work started.
expect "outside the repo, the run's epic built and its only story finished (file gone): not planned again" "gate" \
  "${OUT_HLD[@]}" "${OUT_MARK}" \
  "printf '2026-10-01T00:00:00Z\tconduct\te1\t-\tok\n2026-10-02T00:00:00Z\tfinish\ts1\t-\tok\n' > .swarm/events.tsv" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, an epic the marker lists finished (file gone): not planned again" "gate" \
  "${OUT_HLD[@]}" "mkdir -p .swarm/h && printf 'e1\ne2\n' > .swarm/h/writing-epics" \
  "printf '2026-10-02T00:00:00Z\tfinish\te2\t-\tok\n' > .swarm/events.tsv" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, a story naming the run's epic in a quoted epic: with a comment: not planned again" "gate" \
  "${OUT_HLD[@]}" "item stories/s1.md 'status: done' 'epic: \"e1\" # built'" "${OUT_MARK}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, the run's epic split into a child epic: not planned again" "gate" \
  "item hld/h.md 'status: agreed'" "item epics/e1.md 'status: split' 'hld: h'" \
  "item epics/e1a.md 'status: later' 'parent: e1'" "${OUT_MARK}" "${OUT_LEAD}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, the run's epic active with no stories: the resume comes before plan-epic" "plan-hld h" \
  "item hld/h.md 'status: agreed'" "item epics/e1.md 'status: active' 'hld: h'" "${OUT_MARK}" "${OUT_LEAD}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "outside the repo, a planned: HLD with the marker still there: not planned again" "gate" \
  "item hld/h.md 'status: agreed' 'planned: 2026-10-24'" "item epics/e1.md 'status: later' 'hld: h'" "${OUT_MARK}" "${OUT_MOVE}"
rm -rf "${HLDEXT}"
expect "inside the repo, epics naming the HLD, no planned: and the marker listing them: not planned again" "gate" \
  "${OUT_HLD[@]}" "${OUT_MARK}"
# planned: with no value once quotes, brackets and a comment are gone is not planned.
expect "planned: \"\" is not planned" "plan-hld h" \
  "item hld/h.md 'status: agreed' 'planned: \"\"'"
expect "planned: with only a comment is not planned" "plan-hld h" \
  "item hld/h.md 'status: agreed' 'planned: # by /plan-hld'"
expect "an epic whose hld: only shares a prefix does not count" "hld h" \
  "item hld/h.md 'status: agreed' 'planned: 2026-10-24'" \
  "item epics/e1.md 'status: later' 'hld: h-2'"
expect "a planned HLD with no epics left is finished" "hld h" \
  "item hld/h.md 'status: agreed' 'planned: 2026-10-24'"
if [[ "${out}" == *"swarm.sh finish h"* ]]; then echo "ok   the hld step names swarm.sh finish"
else echo "FAIL the hld step does not name swarm.sh finish h: ${out}"; fails=$((fails + 1)); fi
expect "an open finish PR (its worktree) is a gate row" "gate" \
  "item hld/h.md 'status: agreed' 'planned: 2026-10-24'" \
  "mkdir -p \"\${PWD}-wt/_board-finish-h\""
if [[ "${out}" == *"finish PR awaiting merge: h"* ]]; then echo "ok   the gate lists the finish PR awaiting merge"
else echo "FAIL the gate does not list the finish PR: ${out}"; fails=$((fails + 1)); fi
expect "a superseded HLD with no planned: is not planned" "done" \
  "item hld/h.md 'status: superseded'"
expect "a superseded HLD with planned: is neither planned nor finished" "done" \
  "item hld/h.md 'status: superseded' 'planned: 2026-10-24'"
expect "a draft HLD with planned: is the gate's draft line" "gate" \
  "item hld/h.md 'status: draft' 'planned: 2026-10-24'"
if [[ "${out}" == *"draft hld: h, run /hld h"* && "${out}" != *"plan-hld"* ]]; then echo "ok   a draft HLD is only the gate's draft line"
else echo "FAIL a draft HLD is not only the gate's draft line: ${out}"; fails=$((fails + 1)); fi
expect "the HLD README is never listed" "done" \
  "item hld/README.md 'status: draft'"
expect "an agreed HLD README is never planned" "done" \
  "item hld/README.md 'status: agreed'"
expect "an epic with an hld: key and its HLD present is planned" "plan-epic e1" \
  "item hld/2026-01-01-x.md 'status: agreed'" \
  "item epics/e1.md 'status: active' 'hld: 2026-01-01-x'"
expect "active epic, no stories" "plan-epic e1" \
  "item epics/e1.md 'status: active'"
expect "epic waits on an open dependency" "plan-epic b" \
  "item epics/a.md 'status: active' 'depends_on: [b]'" \
  "item epics/b.md 'status: active'"
expect "epic planned once its dependency is deleted" "plan-epic a" \
  "item epics/a.md 'status: active' 'depends_on: [b]'"
expect "epic planned once its dependency is done" "plan-epic a" \
  "item epics/a.md 'status: active' 'depends_on: [b]'" \
  "item epics/b.md 'status: done'"
# A dependency whose stories are all in review has built its code: the next epic is planned against
# it. One ready or blocked story left holds it up.
expect "epic planned once its dependency's stories are all in review" "plan-epic a" \
  "item epics/a.md 'status: active' 'depends_on: [b]'" \
  "item epics/b.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: b'" \
  "item stories/s2.md 'status: review' 'kind: code' 'epic: b'"
# A later epic whose one dependency is done is planned before the gate: planning is read-only, and
# its stories still wait for the user's approval. One not done yet leaves the gate.
expect "a later epic whose dependency is done is planned before the gate" "plan-epic a" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "item epics/b.md 'status: done'" \
  "item stories/l.md 'status: ready' 'kind: lead'"
expect "a later epic whose dependency is not done waits in the gate" "gate" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "item epics/b.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: b'"
# shellcheck disable=SC2016 # backticks are the Markdown's, never expanded
if grep -qF 'its why says a `later` epic'"'"'s dependencies are done' "$(dirname "${SWARM}")/../commands/swarm.md" \
  && grep -qF 'unasked: planning is read-only. First run `swarm.sh plan-unasked <epic>`' "$(dirname "${SWARM}")/../commands/swarm.md" \
  && grep -qF 'run `swarm.sh plan-unasked --declined <epic>`' "$(dirname "${SWARM}")/../commands/swarm.md"; then echo "ok   swarm.md runs an unblocked epic's plan-epic unasked"
else echo "FAIL swarm.md does not say the lead plans an unblocked epic unasked"; fails=$((fails + 1)); fi
# shellcheck disable=SC2016 # backticks are the Markdown's, never expanded
if grep -qF '`status: later` when $1 is `later`' "$(dirname "${SWARM}")/../commands/plan-epic.md"; then echo "ok   plan-epic.md keeps a later epic's child epics later"
else echo "FAIL plan-epic.md's split arm makes a later epic's children active"; fails=$((fails + 1)); fi
# A later epic that has stories, or is a split epic's later child, waits for the user to start it.
expect "a later epic with done dependencies and a story is a gate" "gate" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "item stories/s.md 'status: ready' 'kind: code' 'epic: a'"
expect "a split later epic's later child is not planned unasked" "gate" \
  "item epics/p.md 'status: split' 'depends_on: [b]'" \
  "item epics/c.md 'status: later' 'parent: p' 'depends_on: [b]'"
# Once planned unasked (plan-unasked), a later epic is never offered again: the gate says what to do
# with it. With no stories yet, plan it again if that plan stopped; with stories (they reach the board
# only once approved), set it active with agreed: <today>, its ticket past the epic guard. Declined
# (--declined), the gate says that instead.
expect "a later epic planned unasked with no stories is a gate" "gate" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "bash \"\${SWARM}\" plan-unasked a >/dev/null"
if [[ "${out}" == *"later epic: a (planned unasked on $(date +%F), no stories yet; run /plan-epic a again if that plan stopped)"* ]]; then echo "ok   the gate says a later epic planned unasked with no stories can be planned again"
else echo "FAIL the gate's line for a later epic planned unasked with no stories: ${out}"; fails=$((fails + 1)); fi
expect "a later epic planned unasked with stories is a gate" "gate" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "item stories/s.md 'status: ready' 'kind: code' 'epic: a'" \
  "bash \"\${SWARM}\" plan-unasked a >/dev/null"
if [[ "${out}" == *"later epic: a (planned unasked on $(date +%F); set it active with agreed: <today> to start it)"* ]]; then echo "ok   the gate says to set a later epic planned unasked with stories active, with agreed: <today>"
else echo "FAIL the gate's line for a later epic planned unasked with stories: ${out}"; fails=$((fails + 1)); fi
expect "a later epic whose unasked plan was declined is offered no more" "gate" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" \
  "bash \"\${SWARM}\" plan-unasked --declined a >/dev/null"
if [[ "${out}" == *"later epic: a (its unasked plan was declined $(date +%F))"* ]]; then echo "ok   the gate says the later epic's unasked plan was declined"
else echo "FAIL the gate does not say a's unasked plan was declined: ${out}"; fails=$((fails + 1)); fi
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories && item epics/e.md 'status: active')
got="$(cd "${dir}" && bash "${SWARM}" plan-unasked e 2>&1; echo "exit $?")"
if [[ "${got}" == *"plan-unasked: e is not a later epic"*"exit 1" ]]; then echo "ok   plan-unasked refuses an epic that is not later"
else echo "FAIL plan-unasked on an active epic: ${got}"; fails=$((fails + 1)); fi
# --declined after the slug counts too; a second slug is refused.
(cd "${dir}" && item epics/l.md 'status: later')
got="$(cd "${dir}" && bash "${SWARM}" plan-unasked l --declined 2>&1; bash "${SWARM}" plan-unasked l e 2>&1; echo "exit $?")"
if [[ "${got}" == "plan-unasked: l, declined on $(date +%F)"*"plan-unasked: one epic only"*"exit 1" ]]; then echo "ok   plan-unasked takes --declined after the slug and refuses a second slug"
else echo "FAIL plan-unasked with the flag last or two slugs: ${got}"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# A ready lead story: no agent builds it, so next reaches the plan-epic arm instead of conduct b.
expect "a ready story of its dependency holds an epic's planning" "gate" \
  "item epics/a.md 'status: active' 'depends_on: [b]'" \
  "item epics/b.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: b'" \
  "item stories/s2.md 'status: ready' 'kind: lead' 'epic: b'"
expect "a blocked story of its dependency holds an epic's planning" "gate" \
  "item epics/a.md 'status: active' 'depends_on: [b]'" \
  "item epics/b.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: b'" \
  "item stories/s2.md 'status: blocked' 'kind: code' 'epic: b'"
expect "an open depends_on story holds an epic's planning" "gate" \
  "item epics/a.md 'status: active' 'depends_on: [s]'" \
  "item stories/s.md 'status: review' 'kind: code'"
expect "active epic before a one-off" "conduct e1" \
  "item epics/e1.md 'status: active'" \
  "item stories/a-one-off.md 'status: ready' 'kind: code'" \
  "item stories/b.md 'status: ready' 'kind: code' 'epic: e1'"
expect "one-off story" "story a" \
  "item stories/a.md 'status: ready'"
expect "blocked code story is a gate, not done" "gate" \
  "item epics/e1.md 'status: active'" \
  "item stories/a.md 'status: blocked' 'kind: code' 'epic: e1' 'depends_on: [b]'"
# shellcheck disable=SC2016 # the setup is eval'd inside the fixture, so $PWD is the fixture's
expect "started one-off resumes" "resume a" \
  "item stories/a.md 'status: ready'" \
  'mkdir -p "../$(basename "$PWD")-wt/a"'
# The same one-off with a real worktree, its builder open in a pane this project recorded: a counted
# close clears the worktree, so the next step builds it afresh. herdr and gh are stubs.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
origin="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(
  cd "${dir}" && git init -q && git init -q --bare "${origin}" && git remote add origin "${origin}"
  git -c user.name=t -c user.email=t@t commit -q --allow-empty -m init && git push -q origin HEAD
  mkdir -p docs/stories bin .swarm/state && item stories/a.md 'status: ready' 'kind: code'
  git worktree add -q -b story/a "../$(basename "${dir}")-wt/a" && echo "w:1 a" > .swarm/state/a
  # shellcheck disable=SC2016 # the stubs' own shell expands these
  printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' \
    "  \"agent list\") echo '{\"result\":{\"agents\":[{\"name\":\"a\",\"agent_status\":\"idle\",\"pane_id\":\"w:1\"}]}}' ;;" \
    "  \"tab list\") echo '{\"result\":{\"tabs\":[]}}' ;;" 'esac' > bin/herdr
  printf '%s\n' '#!/bin/sh' "[ \"\$1 \$2\" = 'pr list' ] && echo '[]'" 'exit 0' > bin/gh
  chmod +x bin/herdr bin/gh
)
nxt() { local got; got="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${got}"; echo "${got%%$'\n'*}"; }
before="$(nxt)"
(cd "${dir}" && HERDR_ENV=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" close a >/dev/null 2>&1) || true
for pair in "before:resume a:${before}" "after:story a:$(nxt)"; do
  IFS=: read -r when want got <<< "${pair}"
  if [[ "${got}" == "${want}" ]]; then echo "ok   a started one-off is '${want}' ${when} the counted close"; else
    echo "FAIL a started one-off is '${want}' ${when} the counted close: got '${got}'"; fails=$((fails + 1)); fi
done
rm -rf "${dir}" "${dir}-wt" "${origin}"
expect "blocked story is not built" "gate" \
  "item epics/e1.md 'status: active'" \
  "item stories/a.md 'status: blocked' 'kind: lead' 'epic: e1'"
expect "unknown kind is a gate, not built" "gate" \
  "item stories/a.md 'status: ready' 'kind: Lead'"
expect "old operator kind is a gate, not built" "gate" \
  "item stories/a.md 'status: ready' 'kind: operator'"
expect "lead story is a gate" "gate" \
  "item stories/a.md 'status: ready' 'kind: lead'"
# verify is no longer a kind an agent builds: a ready verify story gets no conduct or story step, and
# status --all lists it under Waiting on you, as for a typo.
expect "a verify one-off is a gate, not a story step" "gate" \
  "item stories/v.md 'status: ready' 'kind: verify'"
expect "an epic's verify story is a gate, not a conduct step" "gate" \
  "item epics/e1.md 'status: active'" \
  "item stories/v.md 'status: ready' 'kind: verify' 'epic: e1'"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories && item stories/v.md 'status: ready' 'kind: verify')
waiting="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status --all | sed -n '/^Waiting on you$/,/^$/p')"
if grep -qx '  verify: v' <<< "${waiting}"; then echo "ok   status --all lists a ready verify story under Waiting on you"
else echo "FAIL status --all lists a ready verify story under Waiting on you: got '${waiting}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# A story whose Fable build failed is the lead's to decide, so next names it instead of the gate.
expect "an escalated story is the lead's to decide, ahead of gate" "escalated b" \
  "item stories/a.md 'status: ready' 'kind: lead'" \
  "item stories/b.md 'status: ready' 'kind: lead' 'attempts: 3' 'escalated_from: code'"
# `close <slug> impossible` hands a story on with an **Impossible.** block: the lead's, like a failed
# Fable build, so escalated, never a gate; next's reason says its builder called it impossible.
IMPOSSIBLE_BLOCK="mkdir -p .swarm/escalated && echo '**Impossible.** The builder replied' > .swarm/escalated/b"
expect "an impossible story is the lead's to decide, escalated, not a gate" "escalated b" \
  "item stories/b.md 'status: ready' 'kind: lead' 'attempts: 1' 'escalated_from: code'" "${IMPOSSIBLE_BLOCK}"
# drop deletes the story in a board PR (pr_removes_story_test.sh); here that PR has landed.
expect "once the lead drops it, next no longer names it" "gate" \
  "item stories/a.md 'status: ready' 'kind: lead'" \
  "item stories/b.md 'status: ready' 'kind: lead' 'attempts: 3' 'escalated_from: code'" \
  'rm docs/stories/b.md'
# The escalated story is the lead's, so status's Waiting on you lists the plain lead story, not it.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories && item stories/a.md 'status: ready' 'kind: lead' \
  && item stories/b.md 'status: ready' 'kind: lead' 'attempts: 3' 'escalated_from: code')
waiting="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status | sed -n '/^Waiting on you$/,/^$/p')"
if grep -qx '  lead: a' <<< "${waiting}" && ! grep -q 'b$' <<< "${waiting}"; then echo "ok   status lists a plain lead story under Waiting on you, never an escalated one"
else echo "FAIL status lists a plain lead story under Waiting on you, never an escalated one: got '${waiting}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# An impossible story is never under Waiting on you, and next says why it is the lead's.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories && item stories/b.md 'status: ready' 'kind: lead' 'attempts: 1' 'escalated_from: code' \
  && eval "${IMPOSSIBLE_BLOCK}")
waiting="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" status | sed -n '/^Waiting on you$/,/^$/p')"
why="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next | sed -n 2p)"
if ! grep -q 'b$' <<< "${waiting}" && [[ "${why}" == "b's builder called its Done when impossible: re-scope it and run swarm.sh reset b <reason>, or swarm.sh drop b <reason>, then tell the user why" ]]; then
  echo "ok   an impossible story is not under Waiting on you, and next says its builder called it impossible"
else echo "FAIL an impossible story is not under Waiting on you, and next says its builder called it impossible: got '${waiting}' and '${why}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# Before its one reset, next offers reset or drop; after it (an ok reset line in events.tsv), only drop.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories .swarm && item stories/b.md 'status: ready' 'kind: lead' 'attempts: 3' 'escalated_from: code')
why1="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next | sed -n 2p)"
printf '2026-10-15T01:00:00Z\treset\tb\tw:me\tok (re-scoped)\n' > "${dir}/.swarm/events.tsv"
why2="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next | sed -n 2p)"
# An impossible story after its one reset is offered only drop too.
(cd "${dir}" && eval "${IMPOSSIBLE_BLOCK}")
why3="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next | sed -n 2p)"
if [[ "${why1}" == *"swarm.sh reset b <reason>"* && "${why2}" == *"after its one reset (2026-10-15T01:00:00Z)"* \
      && "${why2}" == *"swarm.sh drop b <reason>"* && "${why2}" != *"swarm.sh reset"* \
      && "${why3}" == *"impossible after its one reset (2026-10-15T01:00:00Z)"* && "${why3}" == *"swarm.sh drop b <reason>"* && "${why3}" != *"swarm.sh reset"* ]]; then
  echo "ok   next offers reset before a story's one reset, and only drop after it, impossible or not"
else echo "FAIL next offers reset before a story's one reset, and only drop after it, impossible or not: got '${why1}', '${why2}', '${why3}'"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# close s1 paused or cleared-on-error, with its builder open (herdr and gh stubs), holds the story on
# the board: next names it escalated, with the cause and never Fable, until reset lifts the hold.
HOLD_BIN="$(mktemp -d)"
cat > "${HOLD_BIN}/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "agent list") echo '{"result":{"agents":[{"name":"s1","agent_status":"idle","pane_id":"w:p1"}]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
esac
STUB
printf '#!/bin/sh\necho "[]"\n' > "${HOLD_BIN}/gh"
chmod +x "${HOLD_BIN}/herdr" "${HOLD_BIN}/gh"
for c in paused cleared-on-error; do
  dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
  (cd "${dir}" && git init -q && git remote add origin "${dir}/none.git" && mkdir -p docs/stories .swarm/state \
    && item stories/s1.md 'status: ready' 'kind: code' 'attempts: 1' && echo "w:p1 s1" > .swarm/state/s1)
  (cd "${dir}" && CLAUDE_CONFIG_DIR="${dir}/cc" HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${HOLD_BIN}:${PATH}" bash "${SWARM}" close s1 "${c}" >/dev/null 2>&1) || true
  held="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${held}"
  (cd "${dir}" && bash "${SWARM}" reset s1 lifted >/dev/null 2>&1) || true
  lifted="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next | sed -n 1p)"; record_step "${lifted}"
  # Its held front line first, then the escalated step and its why.
  if [[ "${held%%$'\n'*}" == "held s1 (${c}), exit: swarm.sh reset s1 <reason>" && "$(sed -n 2p <<< "${held}")" == "escalated s1" \
    && "$(sed -n 3p <<< "${held}")" =~ paused|cleared && "${held}" != *Fable* && "${lifted}" == "story s1" ]]; then
    echo "ok   after close s1 ${c}, next prints escalated s1 naming the cause, not Fable; after reset, it offers story s1"
  else echo "FAIL after close s1 ${c}, next prints escalated s1 naming the cause, not Fable; after reset, it offers story s1: got '${held}' then '${lifted}'"; fails=$((fails + 1)); fi
  rm -rf "${dir}"
done
rm -rf "${HOLD_BIN}"
# /swarm's story and resume arms hand a one-off to the backlog conductor, whose brief carries the
# review, goal and give-up rules (backlog_test.sh), and stop on a story it reported not started.
# shellcheck disable=SC2016 # the backticks are literal Markdown
arm="$(sed -n '/^   - `resume <slug>`:/,/^   - `plan-epic <epic>`:/p' "$(dirname "${SWARM}")/../commands/swarm.md")"
got=""
# Each arm on its own: the resume arm stops on a dead build, naming its worktree and the commands
# that remove it; the story arm stops on any unchanged report, reading only stories/ and epics/.
# armwords <arm heading> <phrase>... — "<arm> missing '<phrase>'" for each phrase that arm lacks.
armwords() {
  local a="$1" part w; shift
  part="$(awk -v a="${a}" 'index($0, a) == 1 { on = 1; print; next } on && /^   - `/ { exit } on' <<< "${arm}" | tr -s '[:space:]' ' ')"
  for w in "$@"; do grep -qF -- "${w}" <<< "${part}" || printf " %s missing '%s'" "${a# *- }" "${w}"; done
}
# shellcheck disable=SC2016 # the backticks are literal Markdown
got+="$(armwords '   - `resume <slug>`:' 'swarm.sh conduct --backlog' 'not started:' 'name its worktree' \
  'has commits worth keeping (`git log origin/<base>..story/<slug>`' \
  '`git worktree remove --force ../<repo>-wt/<slug>`' '`git worktree prune`' '`git branch -D story/<slug>`' \
  '`git push origin --delete story/<slug>` if it was pushed' 'then delete `.swarm/conduct-backlog.report.md`')"
# shellcheck disable=SC2016 # the backticks are literal Markdown
got+="$(armwords '   - `story <slug>`:' 'swarm.sh conduct --backlog' 'not started:' 'whatever the report says: start no' \
  "\`find <board>/stories <board>/epics \\( -name '*.md' -o -type d \\) -newer .swarm/conduct-backlog.report.md\`" \
  'deleting `.swarm/conduct-backlog.report.md` once the cause is fixed')"
if [[ -z "${got}" ]]; then echo "ok   commands/swarm.md's story and resume arms run conduct --backlog, stop on not started: or an unchanged report, and say what clears each stop"
else echo "FAIL commands/swarm.md's story and resume arms:${got}"; fails=$((fails + 1)); fi
# The stage arm sets the drafts active in a board PR; under merge = human with no merge grant the
# PR is the user's, since the epics grant covers the activation, not the merge, and leaving it
# unmerged is how the user says not yet. From the gate's row the arm probes with board-pr open,
# which tells the branch's own PR from an earlier use of the name; under merge = agent or a merge
# grant it waits for the open PR's checks and lands it.
# shellcheck disable=SC2016 # the backticks are literal Markdown
got="$(armwords '   - `stage v<S>`:' '`swarm.sh board-pr start <name>`' '`status: active`' \
  'Run `swarm.sh wait-pr --head "$(git -C <worktree> rev-parse HEAD)" <url>` in the background, with `<worktree>` the path `board-pr start` printed' \
  'Without `--head`, wait-pr waits on the head GitHub reports first, which right after your push can still be the old one' \
  '`swarm.sh merge --board <url>` when `swarm.sh config merge` prints `agent` or `swarm.sh grants <url>` lists `merge`' \
  'Otherwise hand the PR to the user: the `epics` grant lets you set the epics active, not merge the PR' \
  'If merge refuses, stop and tell the user' 'On that line, finish the edit first' 'Then run the `board-pr open` line once more' \
  'When it says the PR on the branch has merged or closed, or that the worktree changes nothing, run `swarm.sh board-pr done <name>`' \
  'On any other failure, stop and tell the user what it printed' 'whether its epics are still drafts or the merge has made them active' \
  'the user says not yet by leaving the PR unmerged: `next` names no new stage PR while it is open' \
  'An epic leaves the stage when its `stage:` or `hld:` is dropped' \
  'With a URL, under `merge = agent` or a `merge` grant, run `swarm.sh wait-pr --head "$(git -C ../<repo>-wt/_board-<name> rev-parse HEAD)" <url>` in the background, with `../<repo>-wt/_board-<name>` the worktree `board-pr start` made, wait for it, and land it with `swarm.sh merge --board <url>` when it exits 0')"
if [[ -z "${got}" ]]; then echo "ok   commands/swarm.md's stage arm opens a board PR, merges it only under merge = agent or a merge grant, else hands it to the user, who says not yet by leaving it unmerged"
else echo "FAIL commands/swarm.md's stage arm:${got}"; fails=$((fails + 1)); fi
# The release arm waits on the head the lead pushed: right after a push GitHub can still report the
# old one, whose green would let merge --release go ahead on a head CI never judged.
# shellcheck disable=SC2016 # the backticks are literal Markdown
arm="$(sed -n '/^   - `release`:/,$p' "$(dirname "${SWARM}")/../commands/swarm.md")"
# shellcheck disable=SC2016 # the backticks and $( ) are literal Markdown
got="$(armwords '   - `release`:' 'Run `swarm.sh wait-pr --head <head> <PR URL>` in the background and wait for it, with `<head>` the `git rev-parse HEAD` of the release worktree you pushed from, or, for a `release/v<new>` PR that was already open, the head it reports (`gh pr view <PR URL> --json headRefOid -q .headRefOid`)' \
  'Without `--head`, wait-pr waits on the head GitHub reports first, which right after your push can still be the old one' \
  'they never finished, or the PR'"'"'s head is not the one you named: tell the user what it printed and stop')"
if [[ -z "${got}" ]]; then echo "ok   commands/swarm.md's release arm waits on the head it pushed"
else echo "FAIL commands/swarm.md's release arm:${got}"; fails=$((fails + 1)); fi
# /swarm acts on `escalated <slug>` itself: its arm resets or drops the story and tells the user why.
# shellcheck disable=SC2016 # the backticks are literal Markdown
arm="$(sed -n '/^   - `escalated <slug>`:/,/^   - `gate`:/p' "$(dirname "${SWARM}")/../commands/swarm.md")"
got=""; for w in 'swarm.sh reset <slug> <reason>' 'swarm.sh drop <slug> <reason>' 'not a stop' 'tell the user' \
         'swarm.sh reset <slug> <reason> && git pull --ff-only' 'Waiting on you' '(its block starts **Impossible.**)' \
         'its block starts **Held (<cause>).**' 'Lifting a hold is not the story'"'"'s one reset'; do grep -qF -- "${w}" <<< "${arm}" || got+=" missing '${w}'"; done
if [[ -z "${got}" ]]; then echo "ok   commands/swarm.md's escalated arm resets then pulls, or drops, is not a stop, tells the user, and shows Waiting on you while it waits"
else echo "FAIL commands/swarm.md's escalated arm:${got}"; fails=$((fails + 1)); fi
expect "ready story in a later epic waits" "gate" \
  "item epics/e1.md 'status: later'" \
  "item stories/a.md 'status: ready' 'kind: code' 'epic: e1'"
expect "only later stories left is a gate, not done" "gate" \
  "item stories/a.md 'status: later' 'kind: code'"
# A later epic with no depends_on waits on nothing but the user: it is never planned unasked. Its
# gate line says to write agreed: <today> as it goes active, since the epic guard refuses it with no
# ticket (epic_unticketed).
expect "only later epics left is a gate" "gate" \
  "item epics/e1.md 'status: later'"
has_line "the gate's line for a later epic says to set it active with agreed: <today>" \
  "  later epic: e1 (set it active with agreed: <today> to start it)"
expect "a later epic with an empty depends_on is a gate" "gate" \
  "item epics/e1.md 'status: later' 'depends_on: []'"
# A blocked story whose dependency shares no touches part waits for nothing it uses: next names it.
# A shared part (the same file, one part the start of the other), a needs: line naming the dependency, or a hold by
# review keeps it quiet; another part of a shared file does not.
# idle_case <name> <b's touches> <named: yes|no> [b's extra front-matter line]
idle_case() {
  local got=no
  expect "idle dependency, $1" "story a" \
    "item stories/a.md 'status: ready' 'kind: code' 'touches: [x.sh:f, y.sh]'" \
    "item stories/b.md 'status: blocked' 'kind: code' 'depends_on: [a]' 'touches: [$2]' ${4:+"'$4'"}"
  grep -qxF "idle: b waits on a but shares no touches part with it and needs nothing from it" <<< "${out}" && got=yes
  if [[ "${got}" == "$3" ]]; then echo "ok   idle dependency, $1: named $3"
  else echo "FAIL idle dependency, $1: want named $3: ${out}"; fails=$((fails + 1)); fi
}
idle_case disjoint c.sh yes
idle_case "shared part" "x.sh:f check" no
idle_case "shared file, other part" x.sh:g yes
idle_case "needs names it" c.sh no "needs: a (its f)"
idle_case "needs names another" c.sh yes "needs: a.sh"
idle_case "held by review" c.sh no "held_by: review"
# A multi-word kind is no kind an agent builds: it stays with the lead.
expect "a multi-word kind stays with the lead" "gate" \
  "item stories/a.md 'status: ready' 'kind: code docs'"
# A blocked lead story's dependency must stay, whatever its touches.
expect "a blocked lead story is never named over-broad" "story a" \
  "item stories/a.md 'status: ready' 'kind: code' 'touches: [x.sh]'" \
  "item stories/b.md 'status: blocked' 'kind: lead' 'depends_on: [a]' 'touches: [c.sh]'"
if ! grep -q '^idle: b ' <<< "${out}"; then echo "ok   a blocked lead story is not named over-broad"
else echo "FAIL a blocked lead story is named over-broad: ${out}"; fails=$((fails + 1)); fi
# A dependency in review: unblock stacks the story on its PR, so it is not idle.
expect "a dependency in review is never named over-broad" "gate" \
  "item stories/a.md 'status: review' 'kind: code' 'touches: [x.sh]'" \
  "item stories/b.md 'status: blocked' 'kind: code' 'depends_on: [a]' 'touches: [c.sh]'"
if ! grep -q '^idle: b ' <<< "${out}"; then echo "ok   a dependency in review is not named over-broad"
else echo "FAIL a dependency in review is named over-broad: ${out}"; fails=$((fails + 1)); fi
# A lead story's step (credentials, a person) is no code to share: depending on it is never over-broad.
expect "idle dependency on a lead story" "gate" \
  "item stories/a.md 'status: ready' 'kind: lead' 'touches: [x.sh]'" \
  "item stories/b.md 'status: blocked' 'kind: code' 'depends_on: [a]' 'touches: [c.sh]'"
if ! grep -q '^idle: b ' <<< "${out}"; then echo "ok   a dependency on a lead story is not named over-broad"
else echo "FAIL a dependency on a lead story is named over-broad: ${out}"; fails=$((fails + 1)); fi

# findings_fixture — a findings.tsv (run inside a fixture): "cache the parse" declined out-of-scope
# twice (listed once, by its newest row), one declined as a nit, an old one, one fixed after its
# decline, one a story carries (filed), one a story carried that merged and left the board, one an
# open board PR's branch files, and one the lead logged with log-finding --filed (a paraphrased story).
findings_fixture() {
  local t; t="$(date +%F)"; mkdir -p .swarm
  {
    printf '%s\tk\to/r#1\tcache the parse\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#2\ttoo small\tdeclined\tcodex\tnit\n2020-01-01\tk\to/r#3\tancient\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#4\tcache the parse\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#5\tsplit the lexer\tdeclined\tcodex\tout-of-scope\n%s\tk\to/r#6\tsplit the lexer\tfixed\tcodex\n' "${t}" "${t}"
    printf '%s\tk\to/r#7\tfiled already\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#8\tfiled and merged\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#9\tfiled in a board PR\tdeclined\tcodex\tout-of-scope\n' "${t}"
    printf '%s\tk\to/r#10\tlogged as filed\tdeclined\tcodex\tout-of-scope\n' "${t}"
  } > .swarm/findings.tsv
  bash "${SWARM}" log-finding --filed --reviewer lead k o/r#10 'logged as filed' >/dev/null
  echo "filed already" >> docs/stories/bl.md
  item stories/gone.md 'status: ready' 'kind: code'; echo "filed and merged" >> docs/stories/gone.md
  git add docs/stories/gone.md && git -c user.name=t -c user.email=t@t commit -qm file
  git rm -q docs/stories/gone.md && git -c user.name=t -c user.email=t@t commit -qm merged
  git checkout -q -b board/file-it && item stories/pr.md 'status: ready' 'kind: code' && echo "filed in a board PR" >> docs/stories/pr.md
  git add docs/stories/pr.md && git -c user.name=t -c user.email=t@t commit -qm "board PR" && git checkout -q -
}
# idle_project <name> <want lines> — check that next named the project idle with exactly these lines.
idle_project() {
  local got; got="$(sed -n '/^idle: ".*"$/,$p' <<< "${out}")"
  if [[ "${got}" == "$2" ]]; then echo "ok   $1"
  else echo "FAIL $1: want '$2', got '${got}': ${out}"; fails=$((fails + 1)); fi
}
# A project with nothing an agent can build: next names it idle with the out-of-scope finding still
# to file, never its later story (the user's to start, which the gate lists).
expect "an idle project is a gate" "gate" \
  "item stories/l1.md 'status: later' 'kind: code'" \
  "item stories/bl.md 'status: blocked' 'kind: code' 'depends_on: [l1]'" \
  "item stories/ld.md 'status: ready' 'kind: lead'" \
  findings_fixture
p="$(grep '^idle: ".*"$' <<< "${out}" || true)"
idle_project "an idle project lists one out-of-scope finding, deduped, unfixed and unfiled, and no later story" \
  "${p:-idle: ?}"$'\n'"  out-of-scope finding: $(date +%F) k o/r#4: cache the parse"
# A ready story in a later epic: next does not build it, so nothing is buildable and the project is idle.
expect "a ready story in a later epic leaves the project idle" "gate" \
  "item epics/e1.md 'status: later'" \
  "item stories/s.md 'status: ready' 'kind: code' 'epic: e1'" \
  "item stories/bl.md 'status: blocked' 'kind: code'" \
  findings_fixture
if grep -q '^idle: ".*"$' <<< "${out}"; then echo "ok   a ready story in a later epic is no buildable story: the project is named idle"
else echo "FAIL a ready story in a later epic keeps the project from being named idle: ${out}"; fails=$((fails + 1)); fi
# With no finding to offer there is nothing for the lead to do: no idle project line.
expect "an idle project with nothing to offer" "gate" \
  "item stories/l1.md 'status: later' 'kind: code'"
if ! grep -q '^idle: ".*"$' <<< "${out}"; then echo "ok   with no finding to offer the project is not named idle"
else echo "FAIL with no finding to offer the project is named idle: ${out}"; fails=$((fails + 1)); fi
# A board in no git repo: log-finding --filed writes a filed row, and that row alone drops the finding.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && mkdir -p .claude/swarm .swarm docs/stories && : > .claude/swarm/config && item stories/l1.md 'status: later' 'kind: code' \
  && printf '%s\tk\to/r#1\tstill open\tdeclined\tcodex\tout-of-scope\n%s\tk\to/r#2\tlogged as filed\tdeclined\tcodex\tout-of-scope\n' "$(date +%F)" "$(date +%F)" > .swarm/findings.tsv \
  && bash "${SWARM}" log-finding --filed --reviewer lead k o/r#2 "logged as filed" >/dev/null)
out="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${out}"
if tail -1 "${dir}/.swarm/findings.tsv" | grep $'\tlogged as filed\tfiled\tlead$' > /dev/null; then echo "ok   log-finding --filed writes a filed row"
else echo "FAIL log-finding --filed wrote: $(tail -1 "${dir}/.swarm/findings.tsv")"; fails=$((fails + 1)); fi
idle_project "with no git, a finding logged as filed is not offered" "idle: \"$(basename "${dir}")\""$'\n'"  out-of-scope finding: $(date +%F) k o/r#1: still open"
rm -rf "${dir}"
# A deferred decline (one the round cap held back) is offered as well, labelled by its reason, newest
# first beside an out-of-scope one; log-finding --filed drops it as it drops an out-of-scope one.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && mkdir -p .claude/swarm .swarm docs/stories && : > .claude/swarm/config && item stories/l1.md 'status: later' 'kind: code' \
  && printf '%s\tk\to/r#1\tstill open\tdeclined\tcodex\tout-of-scope\n' "$(date +%F)" > .swarm/findings.tsv \
  && bash "${SWARM}" log-finding --declined deferred --reviewer codex --round 3 k o/r#2 "held back" >/dev/null \
  && bash "${SWARM}" log-finding --declined deferred --reviewer codex --round 3 k o/r#3 "deferred and filed" >/dev/null \
  && bash "${SWARM}" log-finding --filed --reviewer lead k o/r#3 "deferred and filed" >/dev/null)
out="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${out}"
idle_project "a deferred finding is offered as a deferred finding, and one logged as filed is not" \
  "idle: \"$(basename "${dir}")\""$'\n'"  deferred finding: $(date +%F) k o/r#2: held back"$'\n'"  out-of-scope finding: $(date +%F) k o/r#1: still open"
rm -rf "${dir}"
# A reader that has stopped reading (a closed stdout, as after head -1 or grep -q) leaves next
# exiting 0 with no warning: it writes its step and idle lines in one go and ignores the broken pipe.
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories && item stories/a.md 'status: ready' 'kind: code' 'touches: [x.sh]' \
  && item stories/b.md 'status: blocked' 'kind: code' 'depends_on: [a]' 'touches: [c.sh]')
got="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next 2>"${dir}/err" | true; echo "exit ${PIPESTATUS[0]}")"
if [[ "${got}" == "exit 0" && ! -s "${dir}/err" ]]; then echo "ok   next into a closed pipe exits 0 with no warning"
else echo "FAIL next into a closed pipe: ${got} $(cat "${dir}/err")"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# A read that stops next's step stops next, as errexit stopped next_step: it prints why and exits
# non-zero, never a later step the read would have ruled out. Here the plan-epic step reads the active
# epic e's status, whose board-state file cannot be read (it may hold a status the commit does not).
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(cd "${dir}" && git init -q && mkdir -p docs/stories docs/epics .swarm/board-state/epics && item epics/e.md 'status: active' \
  && echo 'status: active' > .swarm/board-state/epics/e && chmod 000 .swarm/board-state/epics/e)
got="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next 2>"${dir}/err"; echo "exit $?")"
chmod 644 "${dir}/.swarm/board-state/epics/e"
if [[ "${got}" != "exit 0" && "${got}" != *$'\n'"exit 0" ]] && grep -q 'cannot read' "${dir}/err"; then echo "ok   a read that stops the step makes next fail, saying why"
else echo "FAIL a read that stops the step does not stop next: ${got} $(cat "${dir}/err")"; fails=$((fails + 1)); fi
rm -rf "${dir}"
# A planning step is about to give the builders stories: no idle project beside it.
expect "a planning step is no idle project" "plan-epic e1" \
  "item epics/e1.md 'status: active'" \
  "item stories/bl.md 'status: blocked' 'kind: code'" \
  findings_fixture
if ! grep -q '^idle: ".*"$' <<< "${out}"; then echo "ok   beside plan-epic the project is not named idle"
else echo "FAIL beside plan-epic the project is named idle: ${out}"; fails=$((fails + 1)); fi
# The idle check is advisory: when touches_rows.py fails (a state file that is a directory), next
# still prints its step, warns, and exits 0. A project name with a space stays one quoted name.
dir="$(mktemp -d)/my proj" || { echo "mktemp -d failed" >&2; exit 1; }
mkdir -p "${dir}" && (cd "${dir}" && git init -q && mkdir -p docs/stories .swarm/board-state/stories/a && item stories/a.md 'status: ready' 'kind: code')
got="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next 2>"${dir}.err"; echo "exit $?")"
if [[ "${got}" == "story a"*"exit 0" ]] && grep -q '^warning: the idle check failed' "${dir}.err"; then echo "ok   a failed idle check warns and next still exits 0"
else echo "FAIL a failed idle check: ${got} $(cat "${dir}.err")"; fails=$((fails + 1)); fi
(cd "${dir}" && rm -rf .swarm && item stories/a.md 'status: later' 'kind: code' && mkdir .swarm \
  && printf '%s\tk\to/r#1\tone to file\tdeclined\tcodex\tout-of-scope\n' "$(date +%F)" > .swarm/findings.tsv)
got="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${got}"
if grep -qx 'idle: "my proj"' <<< "${got}"; then echo "ok   a project name with a space is one quoted name on its idle line"
else echo "FAIL a project name with a space: ${got}"; fails=$((fails + 1)); fi
rm -rf "$(dirname "${dir}")"
expect "a project with a buildable story is not idle" "story r" \
  "item stories/l1.md 'status: later' 'kind: code'" \
  "item stories/r.md 'status: ready' 'kind: code'"
if ! grep -q '^idle: ' <<< "${out}"; then echo "ok   a project with a buildable story is not named idle"
else echo "FAIL a project with a buildable story is named idle: ${out}"; fails=$((fails + 1)); fi
# The lead's half: swarm.md says what to do with each idle: line, plan-epic's critic checks for it.
cmds="$(dirname "${SWARM}")/../commands"
got=""
# shellcheck disable=SC2016 # backticks are the Markdown's, never expanded
{
grep -qF '`idle: <story> waits on <dep> but shares no touches part with it and needs nothing from it`' "${cmds}/swarm.md" || got+=" swarm.md has no idle-dependency line"
grep -qF '`idle: "<project>"`' "${cmds}/swarm.md" || got+=" swarm.md has no idle-project line"
grep -qF 'swarm.sh log-finding --filed --reviewer lead <kind> <PR>' "${cmds}/swarm.md" || got+=" swarm.md does not log a filed finding"
grep -qF 'set the story'"'"'s `status: ready` in the same edit' "${cmds}/swarm.md" || got+=" swarm.md does not ready a story whose dependency it drops"
grep -qF 'a `depends_on` story that shares no `touches` part with it' "${cmds}/plan-epic.md" || got+=" plan-epic.md's critic has no disjoint-touches check"
}
if [[ -z "${got}" ]]; then echo "ok   swarm.md handles both idle: lines and plan-epic's critic checks disjoint touches"
else echo "FAIL${got}"; fails=$((fails + 1)); fi
expect "stories before planning" "conduct e2" \
  "item epics/e0.md 'status: draft'" \
  "item epics/e1.md 'status: active'" \
  "item epics/e2.md 'status: active'" \
  "item stories/a.md 'status: ready' 'epic: e2'"

# With a conductor in herdr: `wait` until it has written its report, then `collect`. A stub herdr
# lists the agent; being idle must not count as finished. A long epic's agent name is cut at 32
# characters, and its report is still found under the full epic name. The whole output is left in out.
expect_conductor() { # <name> <want> <write the report?> [epic] [glob next's why matches] [setup...]
  local name="$1" want="$2" epic="${4:-e1}" why="${5:-*}" dir got agent step
  dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
  [ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
  # An older brief whose epic shares the cut name, as a finished long epic leaves behind.
  (cd "${dir}" && git init -q && mkdir -p docs/stories bin .swarm/briefs && touch -t 202001010000 ".swarm/briefs/conduct-${epic}-old.md" && touch ".swarm/briefs/conduct-${epic}.md")
  agent="$(cd "${dir}" && bash "${SWARM}" _name "conduct-${epic}")"; want="${want//AGENT/${agent}}"
  mkdir -p "${dir}/.swarm/state"; echo "w:7 ${agent}" > "${dir}/.swarm/state/tab"   # its pane, as next_pane records it
  # Started in this project: in a pane it recorded (herdr lists every project's agents).
  # Its pane's text is the file screen, when a setup writes one.
  # shellcheck disable=SC2016 # the stub's own shell expands these
  printf '#!/bin/sh\n[ "$1 $2" = "agent read" ] && [ -f %s/screen ] && exec cat %s/screen\necho %s\n' "${dir}" "${dir}" \
    "'{\"result\":{\"agents\":[{\"name\":\"${agent}\",\"agent_status\":\"idle\",\"pane_id\":\"w:7\"}]}}'" > "${dir}/bin/herdr"
  chmod +x "${dir}/bin/herdr"
  [[ "$3" == yes ]] && echo report > "${dir}/.swarm/conduct-${epic}.report.md"
  for step in "${@:6}"; do (cd "${dir}" && eval "${step}"); done
  got="$(cd "${dir}" && HERDR_ENV=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" next)"; out="${got}"; record_step "${out}"
  # A report on disk with no close since is a front line first, naming the agent the step collects,
  # its report and the close that collects it.
  if [[ "$3" == yes && "${got%%$'\n'*}" != "idle: conductor ${agent} has reported ("*"), exit: read "*"/.swarm/conduct-${epic}.report.md and relay it, then swarm.sh close ${agent}" ]]; then
    got="no idle line for ${agent} first: ${got}"
  fi
  got="$(past_reported "${got}")"
  # next only reads: it never writes a pane record or logs a stop (pane_check is status's and wait's).
  if [[ -e "${dir}/.swarm/panes" ]] || grep -q $'\tincident\t' "${dir}/.swarm/events.tsv" 2>/dev/null; then got="next wrote a pane record or an incident: ${got}"; fi
  # shellcheck disable=SC2053 # the why is a glob
  [[ "$(sed -n 2p <<< "${got}")" == ${why} ]] || got="${got%%$'\n'*} (why: $(sed -n 2p <<< "${got}"))"
  got="${got%%$'\n'*}"
  if [[ "${got}" == "${want}" ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: want '${want}', got '${got}'"; fails=$((fails + 1)); fi
  rm -rf "${dir}"
}
expect_conductor "idle conductor without a report is still waited on" "wait conduct-e1" no
expect_conductor "conductor with a report is collected" "collect conduct-e1" yes
# After the epic's last merge its conductor reports (the finish: note) with stories of it still on the
# board that hold no agent work: one in review, the user's to merge, and one blocked on a kind: lead
# story. The report alone is the finish sign: if next waited on those stories, the lead never collects it.
expect_conductor "a conductor that reported after its epic's last merge is collected, with a story in review and a lead-blocked one left" \
  "collect conduct-e" yes e "the conductor conduct-e has finished and written its report" \
  "mkdir -p docs/epics && printf -- '---\nstatus: active\n---\n' > docs/epics/e.md" \
  "printf -- '---\nstatus: review\nepic: e\nprs: https://github.com/o/r/pull/1\n---\n' > docs/stories/r.md" \
  "printf -- '---\nstatus: ready\nkind: lead\nepic: e\n---\n' > docs/stories/l.md" \
  "printf -- '---\nstatus: blocked\nepic: e\ndepends_on: [l]\n---\n' > docs/stories/b.md"
# A conductor whose turn stopped on an API error (herdr idle, its pane ending on the error) is named a stall.
expect_conductor "a conductor stopped on an API error: next names the stop" "wait conduct-e1" no e1 "stuck: *API error*" \
  "printf '%s\n' '⏺ Waiting on the builders.' '⏺ API Error: Connection dropped (ECONNRESET)' > screen"
# A model error (a 400 naming the model ID) is named as one: wait does not resume it, so the why says a fresh session.
expect_conductor "a conductor stopped on a model error: next names it and the fresh-session restart" "wait conduct-e1" no e1 \
  "stuck: *stopped on a model error*fresh session*" \
  "printf '%s\n' '⏺ Waiting on the builders.' '⏺ API Error (eu.anthropic.claude-x-9): 400 The provided model identifier is invalid.' > screen"
expect_conductor "a conductor stopped on a 529 is still named an API error, which wait resumes" "wait conduct-e1" no e1 \
  "stuck: *stopped on an API error; *resumes it" "printf '%s\n' '⏺ API Error: 529 Overloaded' > screen"
expect_conductor "a conductor whose pane has a later reply after an API error is still working" "wait conduct-e1" no e1 "*still working*" \
  "printf '%s\n' '⏺ API Error: Connection dropped (ECONNRESET)' '⏺ Carrying on.' > screen"
expect_conductor "a long epic's conductor is collected by its report" "collect AGENT" yes aws-layer3-claim-sweep-reap
# While a conductor works, an epic whose dependency is all in review is planned first; the why names
# the conductor to wait on in the background. With no such epic, next waits on the conductor.
expect_conductor "a plannable epic comes before a working conductor's wait" "plan-epic a" no e1 \
  "*conduct-e1*wait --until-report conduct-e1*" \
  "item epics/a.md 'status: active' 'depends_on: [e1]'" "item epics/e1.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"
expect_conductor "an unblocked later epic comes before a working conductor's wait" "plan-epic a" no e1 \
  "*later epic a*conduct-e1*wait --until-report conduct-e1*" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" "item epics/e1.md 'status: active'" \
  "item stories/s1.md 'status: ready' 'kind: code' 'epic: e1'"
expect_conductor "a later epic planned unasked does not replace a working conductor's wait" "wait conduct-e1" no e1 "*" \
  "item epics/a.md 'status: later' 'depends_on: [b]'" "item epics/e1.md 'status: active'" \
  "item stories/s1.md 'status: ready' 'kind: code' 'epic: e1'" "bash \"\${SWARM}\" plan-unasked a >/dev/null"
expect_conductor "a working conductor's dependent epic with a blocked story left: wait" "wait conduct-e1" no e1 "*" \
  "item epics/a.md 'status: active' 'depends_on: [e1]'" "item epics/e1.md 'status: active'" \
  "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'" \
  "item stories/s2.md 'status: blocked' 'kind: code' 'epic: e1'"
# A ready lead story that a blocked story depends on is named under the wait: the lead runs it
# meanwhile. One nothing blocked depends on is not, nor an escalated one (wait --lead hands it on),
# nor one with after: (it waits for its epic to finish), nor one that only a blocked lead story
# depends on, nor one in a later or draft epic or blocking only a story in one. A legacy kind no agent
# builds (operator) is lead work too.
expect_conductor "a working conductor's wait names a lead story that blocks one" "wait conduct-e1" no e1 "*" \
  "item stories/l.md 'status: ready' 'kind: lead'" "item stories/l2.md 'status: ready' 'kind: lead'" \
  "item stories/s.md 'status: blocked' 'kind: code' 'depends_on: [l]'" \
  "item stories/t.md 'status: blocked' 'kind: code' 'depends_on: [x, l]'" \
  "item stories/esc.md 'status: ready' 'kind: lead' 'escalated_from: code'" \
  "item stories/u.md 'status: blocked' 'kind: code' 'depends_on: [esc]'" \
  "item stories/aft.md 'status: ready' 'kind: lead' 'epic: e1' 'after: e1'" \
  "item stories/v.md 'status: blocked' 'kind: code' 'depends_on: [aft]'" \
  "item stories/ll.md 'status: ready' 'kind: lead'" "item stories/bl.md 'status: blocked' 'kind: lead' 'depends_on: [ll]'" \
  "item epics/el.md 'status: later'" "item epics/ed.md 'status: draft'" \
  "item stories/lat.md 'status: ready' 'kind: lead' 'epic: el'" "item stories/w.md 'status: blocked' 'kind: code' 'depends_on: [lat]'" \
  "item stories/l3.md 'status: ready' 'kind: lead'" "item stories/x2.md 'status: blocked' 'kind: code' 'epic: ed' 'depends_on: [l3]'" \
  "item stories/op.md 'status: ready' 'kind: operator'" "item stories/y.md 'status: blocked' 'kind: code' 'depends_on: [op]'"
if [[ "$(sed -n '3,$p' <<< "${out}")" == "also: lead l blocks s t"$'\n'"also: lead op blocks y" ]]; then echo "ok   the wait is followed by also: lead l blocks s t and also: lead op blocks y (kind: operator), and nothing for l2, the escalated esc, aft with after:, ll (only a lead story waits), lat or l3 (later and draft epics)"
else echo "FAIL the wait's also: lines: ${out}"; fails=$((fails + 1)); fi
# A ready lead story whose dependencies have merged holds its epic open, and every epic that waits on
# it: here c, c's split parent p, and x, which depends on p. next names it in a front line ahead of the
# conductor's wait, so the lead sees it before it waits. If someone drops the lead line, or the walk
# through a parent epic, this goes red.
expect_conductor "a working conductor's wait follows a ready lead story's line" "wait conduct-e1" no e1 "*" \
  "item epics/e1.md 'status: active'" "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'" \
  "item epics/p.md 'status: split'" "item epics/c.md 'status: active' 'parent: p'" \
  "item epics/x.md 'status: later' 'depends_on: [p]'" "item stories/l.md 'status: ready' 'kind: lead' 'epic: c'"
if [[ "$(sed -n 1,2p <<< "${out}")" == "lead l is ready and holds c p x, exit: do its steps, then swarm.sh finish l"$'\n'"wait conduct-e1" ]]; then
  echo "ok   the lead story's line, naming c, p and x, comes just before the wait"
else echo "FAIL the lead line before the wait: ${out}"; fails=$((fails + 1)); fi
expect_conductor "a working conductor's wait with no blocked dependant" "wait conduct-e1" no e1 "*" \
  "item stories/l.md 'status: ready' 'kind: lead'" \
  "item stories/s.md 'status: ready' 'kind: code' 'epic: e1' 'depends_on: [l]'"
if [[ "${out}" != *"also:"* ]]; then echo "ok   no also: line when no blocked story depends on the lead story"
else echo "FAIL an also: line with no blocked story depending on the lead story: ${out}"; fails=$((fails + 1)); fi
# An active epic whose conductor ran (an ok conduct line) and whose stories have all merged and left
# the board (the board's history shows it built) is a finish front line, first, ahead of another epic's
# working conductor's wait, which held it unseen on 2026-12-10. If someone drops the line, or prints
# it after the step, this goes red.
expect_conductor "an epic with no story left gets a finish line before a working conductor's wait" \
  "finish ef: no story left on the board" no e1 "wait conduct-e1" \
  "item epics/ef.md 'status: active'" "item stories/sf.md 'status: review' 'kind: code' 'epic: ef'" \
  "\"\${GIT_T[@]}\" add -A && \"\${GIT_T[@]}\" commit -qm plan" \
  "git rm -q docs/stories/sf.md && \"\${GIT_T[@]}\" commit -qm 'Merge story/sf'" \
  "printf '%s\tconduct\tef\t-\tok\n' 2026-12-10T09:00:00Z > .swarm/events.tsv"

expect_release "a commit outside the board since the tag, from a fix: true story PR: release" release 0 "echo x > bin/x" "${FIX}"
if [[ "${out}" != *release-held:* ]]; then echo "ok   a board with no stage: prints no release-held: line"
else echo "FAIL a board with no stage: prints a release-held: line: ${out}"; fails=$((fails + 1)); fi
expect_release "only board commits since the tag: not release" "done" 0 "echo x > docs/stories/README.md" "${COMMIT}"
# A board at the root (its config untracked, so the only commit is the setup's): its own paths are the board.
ROOT_BOARD="mkdir -p .claude/swarm && echo 'board_dir = .' > .claude/swarm/config && echo .claude/ >> .git/info/exclude"
expect_release "a board at the root, a commit outside its paths: release" release 0 "${ROOT_BOARD}" "echo x > bin/x" "${FIX} stories"
expect_release "a board at the root, only its own commits: not release" "done" 0 "${ROOT_BOARD}" "echo x > Board.base" "${COMMIT}"
expect_release "a board at the root, only a commit under its stories/: not release" "done" 0 "${ROOT_BOARD}" "mkdir -p stories && echo x > stories/README.md" "${COMMIT}"
# retros/*.md is a glob, as git's pathspecs read it: a retro file is the board's, a script beside it is not.
expect_release "a board at the root, only a retro file: not release" "done" 0 "${ROOT_BOARD}" "mkdir -p retros && echo x > retros/v1.2.0.md" "${COMMIT}"
expect_release "a board at the root, a script under retros/: release" release 0 "${ROOT_BOARD}" "mkdir -p retros && echo x > retros/x.sh" "${FIX} stories"
expect_release "no plugin.json: not release" "done" 0 "git rm -q .claude-plugin/plugin.json" "echo x > bin/x" "${COMMIT}"
expect_release "the tag missing locally: not release" "done" 0 "echo x > bin/x" "${COMMIT}" "git tag -d v1.2.0 >/dev/null"
# shellcheck disable=SC2016 # the setup is eval'd inside the fixture
expect_release "the tag on a commit off origin/main: not release" "done" 0 "echo x > bin/x" "${COMMIT}" \
  'git -c tag.gpgsign=false tag -f v1.2.0 "$(git -c user.name=t -c user.email=t@t commit-tree "HEAD^{tree}" -m side)" >/dev/null'
expect_release "a working conductor's wait comes before release" "wait conduct-e1" 1 "echo x > bin/x" "${COMMIT}"

# A minor needs a done retro file. With no stage, non_fix_change tells them apart: a change since the tag
# that no fix made (a story PR with no fix: true, or a commit no PR lists) makes the release a minor,
# and next prints retro v1.3.0 until a done docs/retros/v<V>.md above v1.2's minor is on origin/main.
release_repo "echo x > bin/x" "merged_as s1"
sha="$(git -C "${rdir}" rev-parse --short=7 origin/main)"
release_next; rm -rf "${rdir}"
if [[ "${out%%$'\n'*}" == "retro v1.3.0" ]]; then echo "ok   a story PR with no fix: line, no retros dir: retro v1.3.0"
else echo "FAIL a story PR with no fix: line, no retros dir: want 'retro v1.3.0', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "retro v1.3.0's why names the commit, the story and swarm.sh retro --since v1.2.0" \
  "origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and ${sha} #3 story/s1: docs/stories/s1.md had no fix: true before the merge is no fix, so the release is a minor, and v1.3.0 has no done retro file (no docs/retros/v1.3.0.md at origin/main): open retro-v1-3-0 (kind: lead), then swarm.sh retro --since v1.2.0"
expect_release "a non-fix change and a done docs/retros/v1.3.0.md on origin/main: release v1.3.0" "release v1.3.0" 0 \
  "echo x > bin/x" "merged_as s1" "retro_file 1.3.0 1.2.0" "${COMMIT}"
if [[ "${out}" == *"docs/retros/v1.3.0.md covers v1.2.0..v1.3.0, done 2026-11-01: cut v1.3.0"* ]]; then echo "ok   release v1.3.0's why quotes the retro file's covers line"
else echo "FAIL release v1.3.0's why does not quote the covers line: ${out}"; fails=$((fails + 1)); fi

# Staged drafts: a draft epic with stage: v<T> and an hld: naming an agreed HLD that grants epics
# waits on the tag of the minor before T (v1.2.0 here), then next's stage step sets T's drafts active.
GRANTED="item hld/h.md 'status: agreed' 'grants: [epics]'"
staged() { echo "item epics/$1.md 'status: draft' 'stage: $2' 'hld: h'"; } # <slug> <stage>
expect_release "staged drafts of v1.3.0 with v1.2.0 tagged: the stage step, before an active epic's plan" "stage v1.3.0" 0 \
  "${GRANTED}" "$(staged a v1.3.0)" "$(staged b v1.3.0)" "$(staged z v1.4.0)" "item epics/e0.md 'status: active'" "${COMMIT}"
if [[ "${out}" == *"set a b active (board PR under the epics grant)"* ]]; then echo "ok   the stage step's why names a b, not the later stage's z"
else echo "FAIL the stage step's why does not name 'set a b active (board PR under the epics grant)': ${out}"; fails=$((fails + 1)); fi
expect_release "a staged draft whose stage before it is not tagged: no stage step" "gate" 0 \
  "${GRANTED}" "$(staged c v1.4.0)" "item epics/x.md 'status: draft' 'stage: v1.3.0'" "item epics/y.md 'status: draft'" "${COMMIT}"
has_line "the gate lists the staged draft with its stage and the tag it waits on" "  staged epic: c, stage v1.4.0, after v1.3.0"
if [[ "${out}" != *"run /epic c"* ]]; then echo "ok   a staged draft is not on the /epic path"
else echo "FAIL a staged draft is on the /epic path: ${out}"; fails=$((fails + 1)); fi
has_line "a draft with stage: and no hld: keeps the /epic path" "  draft epic: x, run /epic x"
has_line "a draft with no stage: keeps the /epic path" "  draft epic: y, run /epic y"
expect_release "a staged draft under an HLD that does not grant epics: no stage step" "gate" 0 \
  "item hld/h.md 'status: agreed' 'grants: [stories, merge]'" "$(staged n v1.3.0)" "${COMMIT}"
has_line "a staged draft under an HLD without the epics grant keeps the /epic path" "  draft epic: n, run /epic n"
expect_release "a v2.0.0 stage has no minor before it: no stage step" "gate" 0 \
  "${GRANTED}" "$(staged m v2.0.0)" "${COMMIT}"
has_line "a v2.0.0 staged draft keeps the /epic path" "  draft epic: m, run /epic m"
EXT="${STUB_BIN}/ext-board"
expect "a staged draft on a board outside the repo: no stage step, board-pr cannot open its PR" "gate" \
  "${GRANTED}" "$(staged o v1.3.0)" "mv docs '${EXT}' && mkdir -p .claude/swarm && echo 'board_dir = ${EXT}' > .claude/swarm/config"
rm -rf "${EXT}"
if [[ "${out}" == *"  draft epic: o, run /epic o"* ]]; then echo "ok   a staged draft on a board outside the repo keeps the /epic path"
else echo "FAIL a staged draft on a board outside the repo is not on the /epic path: ${out}"; fails=$((fails + 1)); fi
# While the stage's board PR is open (its worktree), next goes on to the steps after it, and the gate
# lists the PR.
release_repo "${GRANTED}" "$(staged a v1.3.0)" "${COMMIT}"
mkdir -p "${rdir}-wt/_board-stage-v1-3-0"
out="$(cd "${rdir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${out}"
if [[ "${out%%$'\n'*}" == gate ]]; then echo "ok   an open stage board PR lets next fall through to the gate"
else echo "FAIL an open stage board PR: want 'gate', got '${out%%$'\n'*}'"; fails=$((fails + 1)); fi
has_line "the gate lists the open stage board PR" "  stage PR awaiting merge: v1.3.0"
rm -rf "${rdir}" "${rdir}-wt"
# Once the user merges the stage PR its epics are no longer drafts; the worktree's row stays until
# board-pr done removes it, so a later draft of the same stage is not held behind it unseen.
release_repo "${GRANTED}" "item epics/a.md 'status: done' 'stage: v1.3.0' 'hld: h'" "${COMMIT}"
mkdir -p "${rdir}-wt/_board-stage-v1-3-0"
out="$(cd "${rdir}" && env -u HERDR_ENV bash "${SWARM}" next)"; record_step "${out}"
has_line "a merged stage PR's worktree is still a gate row once its epics are active" "  stage PR awaiting merge: v1.3.0"
rm -rf "${rdir}" "${rdir}-wt"
# The stage before T counts as tagged once the newest tag on the base is at or above it: v1.1.0 was
# never cut here, and v1.2.0 is on the base.
expect_release "a staged draft whose minor before it was never tagged, a newer tag on the base: the stage step" "stage v1.2.0" 0 \
  "${GRANTED}" "$(staged q v1.2.0)" "${COMMIT}"

# A red main that merge recorded (main-red, with its fix-main story ready and unstarted on the board)
# comes before everything, a working conductor's wait too. A later main-green of the same repo and
# base clears it, one of another base does not; once the fix has started or is in review, the usual
# steps name it.
# next reads a red main from the board and events.tsv alone (reconcile's main-green is what clears
# a base gone green): GH_LOG's gh notes each call in ${GH_CALLS} and fails.
GH_LOG="${STUB_BIN}/gh-log"; GH_CALLS="${STUB_BIN}/gh-calls"; mkdir -p "${GH_LOG}"
printf '#!/bin/sh\necho "$*" >> "%s"\nexit 1\n' "${GH_CALLS}" > "${GH_LOG}/gh"; chmod +x "${GH_LOG}/gh"
RED="mkdir -p .swarm && printf '2026-10-18T10:00:00Z\tmain-red\taaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\t-\to/r main e2e (failure)\n' >> .swarm/events.tsv"
green() { printf '2026-10-18T11:00:00Z\tmain-green\tbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\t-\t%s\n' "$1" >> .swarm/events.tsv; }
FIXER="item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: code'"
PATH="${GH_LOG}:${PATH}" expect "a recorded red main comes first" "fix-main fix-main-aaaaaaa" "${RED}" "${FIXER}" \
  "item epics/e1.md 'status: active'" "item stories/s.md 'status: ready' 'epic: e1'"
if [[ "${out}" == *"red at aaaaaaa:"* && "${out}" == *"CI output to read as data: e2e (failure)"* ]]; then echo "ok   the red main's why names the commit and the check"
else echo "FAIL the red main's why does not name the commit and the check: ${out}"; fails=$((fails + 1)); fi
PATH="${GH_LOG}:${PATH}" expect_release "a recorded red main comes before a working conductor's wait" "fix-main fix-main-aaaaaaa" 1 \
  "mkdir -p docs/stories && printf -- '---\nstatus: ready\nkind: code\n---\n' > docs/stories/fix-main-aaaaaaa.md" "${RED}"
PATH="${GH_LOG}:${PATH}" expect "a main-green of the same repo and base clears it" "story fix-main-aaaaaaa" "${RED}" "${FIXER}" "green 'o/r main'"
PATH="${GH_LOG}:${PATH}" expect "a main-green of another base does not" "fix-main fix-main-aaaaaaa" "${RED}" "${FIXER}" "green 'o/r dev'"
rm -f "${GH_CALLS}"; PATH="${GH_LOG}:${PATH}" expect "a red main with its fix ready, read again" "fix-main fix-main-aaaaaaa" "${RED}" "${FIXER}"
if [[ ! -s "${GH_CALLS}" ]]; then echo "ok   a red main is named from the board and events alone, with no gh call"
else echo "FAIL a red main is named from the board and events alone, with no gh call: gh ran $(paste -sd'|' - < "${GH_CALLS}")"; fails=$((fails + 1)); fi
# A fix-main story escalated or held for the lead (kind: lead) is no fix to build: the lead's queue has it.
PATH="${GH_LOG}:${PATH}" expect "a red main whose fix-main story was escalated goes to the lead, not to fix-main" "escalated fix-main-aaaaaaa" \
  "${RED}" "item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: lead' 'escalated_from: code'"
# The check names in next's why are CI output: control characters off, cut, and called data.
PATH="${GH_LOG}:${PATH}" expect "a red main whose check name holds a control character, read" "fix-main fix-main-aaaaaaa" "${FIXER}" \
  "mkdir -p .swarm && printf '2026-10-18T10:00:00Z\tmain-red\taaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\t-\to/r main e\001vil%0400d (failure)\n' 0 >> .swarm/events.tsv"
if [[ "${out}" != *$'\001'* && "${out}" == *"CI output to read as data: evil"* && "$(awk '{ if (length > m) m = length } END { print m }' <<< "${out}")" -le 500 ]]; then
  echo "ok   next's why gives a red check's name as CI output, without control characters, cut"
else echo "FAIL next's why gives a red check's name as CI output, without control characters, cut: ${out}"; fails=$((fails + 1)); fi
PATH="${GH_LOG}:${PATH}" expect "a red main whose fix-main story has left the board is not named" "done" "${RED}"
if [[ -z "${err}" ]]; then echo "ok   a red main whose fix-main story has left the board prints nothing on stderr"
else echo "FAIL a red main whose fix-main story has left the board prints on stderr: ${err}"; fails=$((fails + 1)); fi
PATH="${GH_LOG}:${PATH}" expect "a newer red main of another base with no fix-main story leaves the older one's fix first" \
  "fix-main fix-main-aaaaaaa" "${RED}" "${FIXER}" \
  "printf '2026-10-18T12:00:00Z\tmain-red\tdddddddddddddddddddddddddddddddddddddddd\t-\to/r dev e2e (failure)\n' >> .swarm/events.tsv"
# shellcheck disable=SC2016 # expanded by expect's eval, in the board's directory
PATH="${GH_LOG}:${PATH}" expect "a red main whose fix has started is resumed, not started again" "resume fix-main-aaaaaaa" "${RED}" "${FIXER}" \
  'mkdir -p "../$(basename "${PWD}")-wt/fix-main-aaaaaaa"'
PATH="${GH_LOG}:${PATH}" expect "a red main whose fix is in review is not named" "gate" "${RED}" \
  "item stories/fix-main-aaaaaaa.md 'status: review' 'kind: code' 'prs: https://github.com/o/r/pull/9'"

# A started story whose builder's pane is gone (no_agent_lines' no-agent: line) comes before a working
# conductor's wait, which would hide it, with the line's exit as its why, once; fix-main still comes
# first. herdr lists the conductor, and the builder too while ${dir}/builder exists; its agent list
# fails while ${dir}/agents.fail exists, its pane list while ${dir}/panes.fail does. gh logs each call
# and fails; ps logs each process-list read (-A), which fails while ${dir}/ps.fail exists.
na_project() {
  dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
  [ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
  (
    cd "${dir}" && git init -q && mkdir -p docs/stories docs/epics bin .swarm/state "${dir}-wt/nxna-a"
    echo "# Stories" > docs/stories/README.md   # init's mark of a board
    item epics/e1.md 'status: active'
    item stories/nxna-a.md 'status: ready' 'kind: code' 'epic: e1'
    printf 'w:7 conduct-e1\nw:8 nxna-a\n' > .swarm/state/tab
    printf '2026-10-26T10:00:00Z\tstory\tnxna-a\t-\tok\n2026-10-26T10:30:00Z\tclose\tnxna-a\t-\tok\n' > .swarm/events.tsv
    printf '2026-10-26\tcode\tnxna-a\tclaude\tsonnet\thigh\ts-nxna-a\n' > .swarm/agents.tsv
  )
  printf '#!/bin/sh\nD="%s"\n' "${dir}" > "${dir}/bin/herdr"
  cat >> "${dir}/bin/herdr" <<'STUB'
b=""; [ ! -e "${D}/builder" ] || b=',{"name":"nxna-a","agent_status":"idle","pane_id":"w:8"}'
case "$1 $2" in
  "pane list") [ ! -e "${D}/panes.fail" ] || exit 1; echo '{"result":{"panes":[{"pane_id":"w:7"},{"pane_id":"w:8"}]}}' ;;
  *) [ ! -e "${D}/agents.fail" ] || exit 1
     echo "{\"result\":{\"agents\":[{\"name\":\"conduct-e1\",\"agent_status\":\"idle\",\"pane_id\":\"w:7\"}${b}]}}" ;;
esac
STUB
  printf '#!/bin/sh\necho "$*" >> "%s/gh.log"\nexit 1\n' "${dir}" > "${dir}/bin/gh"
  printf '#!/bin/sh\ncase " $* " in *" -A "*) echo "$*" >> "%s/ps.log"; [ ! -e "%s/ps.fail" ] || exit 1 ;; esac\nexec %s "$@"\n' \
    "${dir}" "${dir}" "$(command -v ps)" > "${dir}/bin/ps"
  chmod +x "${dir}/bin/herdr" "${dir}/bin/gh" "${dir}/bin/ps"
}
# na_run <command> [arg] — swarm.sh <command> inside herdr in ${dir}, its stdout in out.
na_run() { out="$(cd "${dir}" && HERDR_ENV=1 PATH="${dir}/bin:${PATH}" bash "${SWARM}" "$@" 2>/dev/null)" || true; }
# na_check <name> <ok?> — ok or FAIL with out.
na_check() { if [[ "$2" == 1 ]]; then echo "ok   $1"; else echo "FAIL $1: ${out}"; fails=$((fails + 1)); fi; }
# shellcheck disable=SC2053 # $2 is a glob
is() { [[ "$1" == $2 ]] && echo 1 || echo 0; }   # is <text> <glob>
NA_EXIT="swarm.sh restart nxna-a, or swarm.sh hold nxna-a <reason>"
NA_LINE="no-agent: nxna-a, exit: ${NA_EXIT}"
na_project; na_run next; record_step "${out}"
na_check "a started story with no agent comes before a working conductor's wait, its why naming the exit" \
  "$(is "${out}" "no-agent nxna-a"$'\n'"*; run its exit: ${NA_EXIT}*")"
# Named once, as wait --lead names it: next's next run goes on to the conductor's wait.
na_run next; record_step "${out}"
na_check "next names a no-agent line once, then goes on to the conductor's wait" \
  "$(is "${out%%$'\n'*}|$(cat "${dir}/.swarm/lead/next-seen")" "wait conduct-e1|${NA_LINE}")"
# next_step alone (_step), as hooks/lead-stop.sh reads it: next adds conductors_queued's gh
# calls for its lines past the why, whatever the step.
rm -f "${dir}/gh.log" "${dir}/.swarm/lead/next-seen"; na_run _step
na_check "next's no-agent arm makes no gh call" "$(is "${out%%$'\n'*}|$(cat "${dir}/gh.log" 2>/dev/null)" "no-agent nxna-a|")"
# status reads ps's process list once: next_step, for its Next, takes the lines status read.
rm -f "${dir}/ps.log"; na_run status
na_check "status prints the No agent section first, with the story and its exit" \
  "$(is "${out}" "No agent"$'\n'"  nxna-a, exit: ${NA_EXIT}"$'\n\n'"Agents*")"
na_check "status reads the process list once, and its Next names the story" \
  "$(is "$(wc -l < "${dir}/ps.log" | tr -d ' ')|${out}" "1|*"$'\n'"Next"$'\n'"  no-agent nxna-a"$'\n'"*")"
# herdr's pane list fails but its agent list answers: the No agent section needs only the agent list.
touch "${dir}/panes.fail"; na_run status; rm -f "${dir}/panes.fail"
na_check "status prints the No agent section when only herdr's pane list fails, and says the pane list failed" \
  "$(is "${out}" "No agent"$'\n'"  nxna-a, exit: ${NA_EXIT}"$'\n\n'"Agents: herdr gave no pane list, so their states are not available"$'\n'"*")"
touch "${dir}/agents.fail"; na_run status; rm -f "${dir}/agents.fail"
na_check "with herdr's agent list failing inside herdr, status says so for both" \
  "$(is "${out}" "No agent: not checked; herdr gave no agent list"$'\n'"Agents: herdr gave no agent list, so their states are not available"$'\n'"*")"
# A failed step-up (a ready story's .step-up marker) is wait --lead's: never next's step, labelled in status.
(cd "${dir}" && item stories/nxna-s.md 'status: ready' 'kind: code' 'epic: e1' && mkdir -p .swarm/briefs && : > .swarm/briefs/nxna-s.step-up)
na_run next
na_check "a failed step-up's line is never next's step: next names the no-agent story" "$(is "${out%%$'\n'*}" "no-agent nxna-a")"
rm -f "${dir}/.swarm/lead/next-seen"; na_run status
na_check "status labels a failed step-up's line in the No agent section" \
  "$(is "${out}" "No agent"$'\n'"  nxna-s (step-up failed), exit: swarm.sh step-up --resume nxna-s"$'\n'"  nxna-a, exit: ${NA_EXIT}"$'\n\n'"*")"
rm -f "${dir}/docs/stories/nxna-s.md" "${dir}/.swarm/briefs/nxna-s.step-up"
# wait --lead's seen file, kept across its runs, does not hide a line from next: only next-seen does.
rm -f "${dir}/.swarm/lead/next-seen"; echo "${NA_LINE}" > "${dir}/.swarm/lead/seen"; na_run next; rm -f "${dir}/.swarm/lead/seen"
na_check "a no-agent line in wait --lead's seen file is still next's step" "$(is "${out%%$'\n'*}" "no-agent nxna-a")"
# A run that stops at fix-main, or whose read could not check (ps fails), forgets no named line.
printf '2026-10-26T11:00:00Z\tmain-red\taaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\t-\to/r main e2e (failure)\n' >> "${dir}/.swarm/events.tsv"
(cd "${dir}" && item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: code')
na_run next; rm -f "${dir}/docs/stories/fix-main-aaaaaaa.md"; grep -v main-red "${dir}/.swarm/events.tsv" > "${dir}/ev"; mv "${dir}/ev" "${dir}/.swarm/events.tsv"; na_run next
na_check "a next that stopped at fix-main keeps the named line: the next run waits" "$(is "${out%%$'\n'*}" "wait conduct-e1")"
touch "${dir}/ps.fail"; na_run next; rm -f "${dir}/ps.fail"; na_run next
na_check "a next whose read could not check keeps the named line: the next run waits" "$(is "${out%%$'\n'*}" "wait conduct-e1")"
# A next-seen that cannot be written still leaves next printing its step.
rm -f "${dir}/.swarm/lead/next-seen"; chmod 555 "${dir}/.swarm/lead"; na_run next; chmod 755 "${dir}/.swarm/lead"
na_check "a next that cannot write next-seen still prints its step" "$(is "${out%%$'\n'*}" "no-agent nxna-a")"
# status says when its No agent check could not run, rather than showing an empty section.
touch "${dir}/ps.fail"; na_run status; rm -f "${dir}/ps.fail"
na_check "with ps failing, status says the No agent check did not run" \
  "$(is "${out}" "No agent: not checked; herdr's agent list could not be read or ps failed"$'\n'"Agents*")"
# A line that leaves (its builder is back) and comes back is named again.
rm -f "${dir}/.swarm/lead/next-seen"; na_run next; touch "${dir}/builder"; na_run next; rm -f "${dir}/builder"; na_run next
na_check "a no-agent line that left and came back is named again" "$(is "${out%%$'\n'*}" "no-agent nxna-a")"
# While a conductor works, the no-agent step starts conductors for other ready work, as its wait did:
# here e2's, whose old report nobody collected, so conduct_ready names it instead of starting one.
(cd "${dir}" && item epics/e2.md 'status: active' && item stories/nxna-b.md 'status: ready' 'kind: code' 'epic: e2' \
  && echo report > .swarm/conduct-e2.report.md)
rm -f "${dir}/.swarm/lead/next-seen"; na_run next
na_check "a no-agent step while a conductor works runs conduct_ready for other ready work" \
  "$(is "${out}" "idle: conductor conduct-e2 has reported ("*"), exit: read "*"/.swarm/conduct-e2.report.md and relay it, then swarm.sh close conduct-e2"$'\n'"no-agent nxna-a"$'\n'*"no conductor started: conduct-e2 is gone"*)"
rm -f "${dir}/docs/epics/e2.md" "${dir}/docs/stories/nxna-b.md" "${dir}/.swarm/conduct-e2.report.md"
touch "${dir}/builder"; na_run next; record_step "${out}"
na_check "with the builder listed, next waits on the conductor" "$(is "${out%%$'\n'*}" "wait conduct-e1")"
na_run status
na_check "status prints no No agent section when every started story has a live agent" "$(is "${out}" "Agents*")"
rm -f "${dir}/builder"
printf '2026-10-26T11:00:00Z\tmain-red\taaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\t-\to/r main e2e (failure)\n' >> "${dir}/.swarm/events.tsv"
(cd "${dir}" && item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: code')
na_run next; record_step "${out}"
na_check "a red main's fix-main comes before a story with no agent" "$(is "${out%%$'\n'*}" "fix-main fix-main-aaaaaaa")"
rm -rf "${dir}" "${dir}-wt"
# Outside herdr, status says the check needs it.
na_project
out="$(cd "${dir}" && env -u HERDR_ENV PATH="${dir}/bin:${PATH}" bash "${SWARM}" status 2>&1)" || true
na_check "status outside herdr says the No agent check needs herdr" "$(is "${out}" "No agent: not checked; it needs herdr's agent list*")"
rm -rf "${dir}" "${dir}-wt"

# next's front lines (the binary's _next-front) come first, from the board, its state and .swarm/state
# alone: with herdr's agent list hanging past the report's deadline, the conduct line for nf-e (active,
# no conductor's record), the held line for nf-h (held_for: in its board state) and the idle line for
# nf-r's report, which no close in events.tsv collected, are on stdout while that read still hangs, and
# after them come the lines next printed before them, in that order. herdr's log then holds that list
# alone, so the idle line made no herdr call. If someone drops the front call, moves it after the herdr
# read, or drops the idle line, this goes red.
nf_dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
(
  cd "${nf_dir}" && git init -q && mkdir -p docs/stories docs/epics bin .swarm/state .swarm/board-state/stories
  echo "# Stories" > docs/stories/README.md
  item epics/nf-e.md 'status: active'
  item stories/nf-s.md 'status: ready' 'kind: code' 'epic: nf-e'
  item stories/nf-h.md 'status: ready' 'kind: lead' 'epic: nf-e'
  item epics/nf-r.md 'status: done'
  printf 'held_for: paused\n' > .swarm/board-state/stories/nf-h
  echo report > .swarm/conduct-nf-r.report.md && TZ=UTC touch -t 202612071734.05 .swarm/conduct-nf-r.report.md
)
# shellcheck disable=SC2016 # the stub expands $D and $*
printf '#!/bin/sh\nD="%s"\necho "$*" >> "${D}/herdr.log"\n' "${nf_dir}" > "${nf_dir}/bin/herdr"
cat >> "${nf_dir}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") : > "${D}/list.started"; exec sleep 30 ;;
esac
exit 1
STUB
printf '#!/bin/sh\nexit 1\n' > "${nf_dir}/bin/gh"
chmod +x "${nf_dir}/bin/herdr" "${nf_dir}/bin/gh"
(cd "${nf_dir}" && HERDR_ENV=1 SWARM_REPORT_SECONDS=2 PATH="${nf_dir}/bin:${PATH}" bash "${SWARM}" next > "${nf_dir}/out" 2>/dev/null) &
nf_pid=$!
nf_n=0; while [[ ! -e "${nf_dir}/list.started" && ${nf_n} -lt 600 ]]; do sleep 0.1; nf_n=$((nf_n + 1)); done
nf_early="$(cat "${nf_dir}/out")"
nf_calls="$(cat "${nf_dir}/herdr.log" 2>/dev/null)"
wait "${nf_pid}" || true
out="$(cat "${nf_dir}/out")"; record_step "${out}"
NF_FRONT="conduct nf-e"$'\n'"held nf-h (paused), exit: swarm.sh reset nf-h <reason>"$'\n'"idle: conductor conduct-nf-r has reported (2026-12-07T17:34:05Z), exit: read $(cd "${nf_dir}" && pwd -P)/.swarm/conduct-nf-r.report.md and relay it, then swarm.sh close conduct-nf-r"
if [[ -e "${nf_dir}/list.started" && "${nf_early}" == "${NF_FRONT}" ]]; then echo "ok   next prints its front lines before herdr's agent list is cut"
else echo "FAIL next's front lines while herdr's list hung: want '${NF_FRONT}', got '${nf_early}'"; fails=$((fails + 1)); fi
if [[ "${nf_calls}" == "agent list" ]]; then echo "ok   next's front lines, the idle line too, make no herdr call"
else echo "FAIL herdr's calls before its list hung: want 'agent list', got '${nf_calls}'"; fails=$((fails + 1)); fi
nf_want="${NF_FRONT}"$'\n'"conduct nf-e"$'\n'"nf-s is ready in the active epic nf-e"$'\n'"skipped (over 2 s): herdr agent list"
if [[ "${out}" == "${nf_want}" ]]; then echo "ok   after the front lines, next prints its step, why and skipped line as before"
else echo "FAIL next after its front lines: want '${nf_want}', got '${out}'"; fails=$((fails + 1)); fi
# With no epic, the held line alone is next's first line.
rm -f "${nf_dir}/docs/epics/nf-e.md" "${nf_dir}/list.started"
out="$(cd "${nf_dir}" && env -u HERDR_ENV bash "${SWARM}" next 2>/dev/null)"; record_step "${out}"
if [[ "${out%%$'\n'*}" == "held nf-h (paused), exit: swarm.sh reset nf-h <reason>" ]]; then echo "ok   a held story's front line is next's first line"
else echo "FAIL a held story's front line is not next's first line: ${out}"; fails=$((fails + 1)); fi
rm -rf "${nf_dir}"
# The idle front line is its own item in docs/reference-lead.md's next entry and has its own arm in
# commands/swarm.md, so the lead knows to collect the report. If someone drops either, this goes red.
# shellcheck disable=SC2016 # the backticks are the docs'
NF_IDLE='`idle: conductor <name> has reported (<time>), exit: read <report> and relay it, then swarm.sh close <name>`: '
nf_docs="${SWARM%/bin/swarm.sh}"; got=""
grep -q "^- ${NF_IDLE}" "${nf_docs}/docs/reference-lead.md" || got+=" reference-lead.md lists no idle conductor item"
grep -q "^   - ${NF_IDLE}" "${nf_docs}/commands/swarm.md" || got+=" swarm.md has no idle conductor arm"
if [[ -z "${got}" ]]; then echo "ok   reference-lead.md and swarm.md each name the idle conductor line as its own item"
else echo "FAIL${got}"; fails=$((fails + 1)); fi

# The no-wait: line. A lead whose wait --lead is gone hears so from next once its seen file and its
# own pane's newest event are both older than the window. (a) a lost loop: stale seen, no wait --lead,
# no recent event from the caller's pane, prints the line; (b) a normal tick after a long turn: the
# same, with a recent event from the caller's pane (a merge's main-ci line), prints none; (c) a live
# process whose command is swarm.sh wait --lead, in this test's own group, prints none.
nw_dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
mkdir -p "${nw_dir}/docs/stories" "${nw_dir}/.swarm/lead" "${nw_dir}/stub"
echo "# Stories" > "${nw_dir}/docs/stories/README.md"
( cd "${nw_dir}" && git init -q )
printf '\n' > "${nw_dir}/.swarm/lead/seen"; touch -t 202001010000 "${nw_dir}/.swarm/lead/seen"
printf '2020-01-01T00:00:00Z\tmerge\ts\tw:nw\tok\n' > "${nw_dir}/.swarm/events.tsv"
NW_GLOB="no-wait: no swarm.sh wait --lead has run for * min, exit: swarm.sh wait --lead, in the background"
nw_run() { out="$(cd "${nw_dir}" && HERDR_PANE_ID=w:nw env -u HERDR_ENV bash "${SWARM}" next 2>/dev/null)" || true; }
# shellcheck disable=SC2053 # NW_GLOB is a glob
nw_line() { [[ "${out##*$'\n'}" == ${NW_GLOB} ]]; }
nw_run
if nw_line; then echo "ok   a lost loop (stale seen, no wait --lead, no recent event) prints the no-wait: line last"
else echo "FAIL a lost loop prints no no-wait: line last: ${out}"; fails=$((fails + 1)); fi
printf '%s\tmain-ci\ts\tw:nw\tgreen\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${nw_dir}/.swarm/events.tsv"
nw_run
if [[ -n "${out}" && "${out}" != *"no-wait:"* ]]; then echo "ok   a tick after a long turn (a recent event from the caller's pane) prints no no-wait: line"
else echo "FAIL a tick after a long turn: ${out}"; fails=$((fails + 1)); fi
printf '2020-01-01T00:00:00Z\tmerge\ts\tw:nw\tok\n' > "${nw_dir}/.swarm/events.tsv"
printf 'while :; do sleep 1; done\n' > "${nw_dir}/stub/swarm.sh"
bash "${nw_dir}/stub/swarm.sh" wait --lead & nw_pid=$!
echo "${nw_pid}" > "${nw_dir}/.swarm/lead/pid"
nw_run
kill "${nw_pid}" 2>/dev/null || true; wait "${nw_pid}" 2>/dev/null || true
if [[ -n "${out}" && "${out}" != *"no-wait:"* ]]; then echo "ok   a running swarm.sh wait --lead prints no no-wait: line"
else echo "FAIL a running swarm.sh wait --lead: ${out}"; fails=$((fails + 1)); fi
rm -rf "${nw_dir}"

# The took-over: line. sess-b took the lead from sess-a, whose recorded pid is a sleep this test
# starts, with its real start. sess-b's next prints the line after the held front line and before the
# step; once the sleep is stopped, the line is gone. commands/swarm.md's sentence for it is pinned.
to_dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
mkdir -p "${to_dir}/docs/stories" "${to_dir}/.swarm/lead"
echo "# Stories" > "${to_dir}/docs/stories/README.md"
printf -- '---\nkind: code\nstatus: ready\nheld_for: paused\n---\n# h\n' > "${to_dir}/docs/stories/to-h.md"
( cd "${to_dir}" && git init -q )
to_run() { out="$(cd "${to_dir}" && CLAUDE_CODE_SESSION_ID=sess-b CLAUDE_PID='' env -u HERDR_ENV bash "${SWARM}" next 2>/dev/null)" || true; }
to_run; to_base="${out}"
sleep 600 & to_pid=$!
to_start="$(ps -o lstart= -p "${to_pid}")"; to_start="${to_start#"${to_start%%[! ]*}"}"; to_start="${to_start%"${to_start##*[! ]}"}"
printf 'claim\tsess-a\t%s\t%s\t2026-12-15T10:00:00Z\nclaim\tsess-b\t0\t-\t2026-12-15T10:01:00Z\n' "${to_pid}" "${to_start}" > "${to_dir}/.swarm/lead/leads.tsv"
TO_LINE="took-over: this session took the lead at 2026-12-15T10:01:00Z from the session with pid ${to_pid}, which is still open; it ends itself at its next /swarm-dev:swarm"
to_run
to_want="${to_base%%$'\n'*}"$'\n'"${TO_LINE}"$'\n'"${to_base#*$'\n'}"
if [[ "${to_base}" == "held to-h "*$'\n'* && "${out}" == "${to_want}" ]]; then
  echo "ok   the new lead's next names the old lead's running pid after the front lines and before the step"
else echo "FAIL the took-over: line: want '${to_want}', got '${out}'"; fails=$((fails + 1)); fi
kill "${to_pid}" 2>/dev/null || true; wait "${to_pid}" 2>/dev/null || true
to_run
if [[ "${out}" == "${to_base}" ]]; then echo "ok   once the old lead's process is stopped, next prints no took-over: line"
else echo "FAIL next after the old lead's process stopped: ${out}"; fails=$((fails + 1)); fi
rm -rf "${to_dir}"
# shellcheck disable=SC2016 # the backticks are swarm.md's
TO_MD='   After the front lines may come a `took-over: this session took the lead at <time> from the session with pid <pid>, which is still open; it ends itself at its next /swarm-dev:swarm` line: tell the user the old session is still open and that ending it is theirs, and run nothing for it.'
if grep -qxF -- "${TO_MD}" "${SWARM%/bin/swarm.sh}/commands/swarm.md"; then echo "ok   commands/swarm.md tells the lead what to do on a took-over: line"
else echo "FAIL commands/swarm.md has no took-over: sentence"; fails=$((fails + 1)); fi
# A session the lead file marks superseded: next prints the superseded: line and nothing else, and the
# lead's next is as it is with no lead file. The rows are in internal/leadfile's package doc's format.
sp_dir="$(mktemp -d)"
mkdir -p "${sp_dir}/docs/stories" "${sp_dir}/.swarm/lead"
echo "# Stories" > "${sp_dir}/docs/stories/README.md"
( cd "${sp_dir}" && git init -q )
printf 'claim\tsess-a\t0\t-\t2026-12-13T10:00:00Z\nclaim\tsess-b\t0\t-\t2026-12-13T11:00:00Z\n' > "${sp_dir}/.swarm/lead/leads.tsv"
SP_LINE="superseded: another lead took over at 2026-12-13T11:00:00Z, exit: end this session"
sp_run() { out="$(cd "${sp_dir}" && env -u HERDR_ENV -u CLAUDE_PID CLAUDE_CODE_SESSION_ID="$1" bash "${SWARM}" next 2>/dev/null)" || true; }
sp_run sess-a
if [[ "${out}" == "${SP_LINE}" ]]; then echo "ok   a superseded session's next prints only the superseded: line"
else echo "FAIL a superseded session's next: want '${SP_LINE}', got '${out}'"; fails=$((fails + 1)); fi
sp_run sess-b
if [[ "${out}" == "done"* ]]; then echo "ok   the lead's next prints its step, not the superseded: line"
else echo "FAIL the lead's next: ${out}"; fails=$((fails + 1)); fi
rm -rf "${sp_dir}"
# commands/swarm.md's step 1 says what the line means, quoting it as next prints it.
sp_md="$(awk '/^1\. Run `swarm.sh reconcile`/ { on = 1 } /^2\. / { exit } on' "${SWARM%/bin/swarm.sh}/commands/swarm.md" | tr '\n' ' ' | tr -s ' ')"
# shellcheck disable=SC2016 # the backticks are swarm.md's
sp_say="$(awk '{ gsub(/\. /, ".\n"); print }' <<< "${sp_md}" | grep '^A `superseded: [^`]*` line in place of ' || true)"
# shellcheck disable=SC2016 # the backticks are swarm.md's
sp_quote="$(sed 's/^A `//; s/`.*//; s/<time>/2026-12-13T11:00:00Z/' <<< "${sp_say}")"
sp_miss=""
for want in "ScheduleWakeup with \`stop\`" "CronDelete" "start no agent" "no \`swarm.sh wait --lead\`" "run nothing else" "end the turn"; do
  [[ "${sp_say}" == *"${want}"* ]] || sp_miss="${sp_miss} '${want}'"
done
if [[ "${sp_quote}" == "${SP_LINE}" && -z "${sp_miss}" ]]; then echo "ok   commands/swarm.md step 1 says a superseded: line ends the loop and the turn"
else echo "FAIL commands/swarm.md step 1's superseded: sentence: quote '${sp_quote}', missing:${sp_miss}: '${sp_say}'"; fails=$((fails + 1)); fi

# Every step recorded above has an arm in commands/swarm.md: an arm line that starts
# '   - `<step>' followed by a space or a backtick. A step with none is one the lead's loop cannot act on.
# The one-off cases that keep only next's why line, or its stdout with its exit status, record nothing.
# shellcheck disable=SC2207 # steps are single words
seen=($(sort -u "${STEPS}"))
unrecorded=""
for step in fix-main no-agent wait collect conduct resume story stage plan-epic plan-hld hld escalated release retro gate 'done'; do
  grep -qx -- "${step}" "${STEPS}" || unrecorded="${unrecorded} ${step}"
done
if [[ -z "${unrecorded}" ]]; then echo "ok   the cases above reached every step"; else
  echo "FAIL no case above reached:${unrecorded}"; fails=$((fails + 1)); fi
SWARM_MD="${SWARM%/bin/swarm.sh}/commands/swarm.md"
missing="$(missing_arms "${SWARM_MD}" "${seen[@]+"${seen[@]}"}")"
if [[ -z "${missing}" ]]; then echo "ok   each step recorded from next has an arm in commands/swarm.md: ${seen[*]-}"; else
  echo "FAIL steps recorded from next with no arm in commands/swarm.md: ${missing//$'\n'/ }"; fails=$((fails + 1)); fi
# Self-check: on a copy without the release arm, the same check names release.
# shellcheck disable=SC2016 # the backticks are swarm.md's
grep -v '^   - `release`' "${SWARM_MD}" > "${STUB_BIN}/swarm.md"
missing="$(missing_arms "${STUB_BIN}/swarm.md" "${seen[@]+"${seen[@]}"}")"
if [[ "${missing}" == release ]]; then echo "ok   the arm check names release on a swarm.md without its arm"; else
  echo "FAIL the arm check on a swarm.md without the release arm: want 'release', got '${missing//$'\n'/ }'"; fails=$((fails + 1)); fi
# shellcheck disable=SC2016 # the backticks are swarm.md's
grep -v '^   - `stage v<S>`' "${SWARM_MD}" > "${STUB_BIN}/swarm.md"
missing="$(missing_arms "${STUB_BIN}/swarm.md" "${seen[@]+"${seen[@]}"}")"
if [[ "${missing}" == stage ]]; then echo "ok   the arm check names stage on a swarm.md without its arm"; else
  echo "FAIL the arm check on a swarm.md without the stage arm: want 'stage', got '${missing//$'\n'/ }'"; fails=$((fails + 1)); fi
# shellcheck disable=SC2016 # the backticks are swarm.md's
grep -v '^   - `retro v<x.y.z>`' "${SWARM_MD}" > "${STUB_BIN}/swarm.md"
missing="$(missing_arms "${STUB_BIN}/swarm.md" "${seen[@]+"${seen[@]}"}")"
if [[ "${missing}" == retro ]]; then echo "ok   the arm check names retro on a swarm.md without its arm"; else
  echo "FAIL the arm check on a swarm.md without the retro arm: want 'retro', got '${missing//$'\n'/ }'"; fails=$((fails + 1)); fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
