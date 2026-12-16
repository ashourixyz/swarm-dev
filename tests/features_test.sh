#!/usr/bin/env bash
# features_test.sh — `swarm.sh flow`'s features section against a fixture features.tsv (SWARM_FEATURES) and logs:
# an event: feature used within 30 days shows its count; one whose only use is older, and one with
# no metric, show delete?; an unlogged: one with a metric does not, and role:, agent: and reviewer:
# uses count from agents.tsv and findings.tsv; an interrupted events line is no use, and an event
# counts by its local day. Landing, read in the features file's own repo: one landed 5 days ago, a #PR
# whose commit subject is 5 days old, an epic on its board, and one deleted from it 5 days ago are
# never stale; a #PR merged in 2020 (a later body naming it does not count), an epic deleted in
# 2020, one it never had, and an impossible date (with a warning) are judged by their uses. An effect: row shows
# what its feature did: effect:stall the stalls caught, nudges sent and nudged builds that moved within
# stall_minutes, effect:goal the builds that met their goal; off while goal = off, and delete? when on with no
# effect (not when landed in 30 days), with no metric, or naming no effect; a stall and its step-up count once, a
# rebuild is a build of its own, and a nudge under a cut agent name counts for its story. Then docs/features.tsv itself: every row
# has a metric, a uses entry and a baseline (a value, or unavailable:), and every role: is one policy accepts.
# Then the section check over a fixture and docs/features.tsv: a metric naming `flow <section>` names a
# section `swarm.sh flow` runs (one that raises or exits non-zero did not run), a row landed by an epic of
# the 0.30 and 0.31 HLD names a column that section prints, the two rows read by hand are exempt by name and
# fail without it, Goal 6's events have rows, and Goal 11's two rows fail when their column is renamed.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
P="${dir}/repo"; mkdir -p "${P}/.swarm" "${P}/docs" "${dir}/bin"; git -C "${P}" init -q
# gh answers nothing, as for a repo with no GitHub remote.
printf '#!/bin/sh\nexit 1\n' > "${dir}/bin/gh"; chmod +x "${dir}/bin/gh"
now="$(date -u +%Y-%m-%d)"; old=2020-01-01
fresh="$(python3 -c 'import datetime; print(datetime.date.today() - datetime.timedelta(days=5))')"
# The features file's repo, where its PRs and epics are (its board is board/): #2 merged in 2020, a
# later commit names (#2) only in its body, #7 merged five days ago; epic some-epic is on its board,
# old-gone-epic left it in 2020 and new-gone-epic five days ago. The reported project's board has none.
F="${dir}/plugin"; mkdir -p "${F}/docs" "${F}/board/epics" "${F}/.claude/swarm"; git -C "${F}" init -q
echo 'board_dir = board' > "${F}/.claude/swarm/config"
fc() { GIT_COMMITTER_DATE="$1T12:00:00" git -C "${F}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -q --allow-empty "${@:2}"; }
touch "${F}/board/epics/old-gone-epic.md" "${F}/board/epics/new-gone-epic.md"; git -C "${F}" add -A
fc "${old}" -m "Old feature (#2)"
git -C "${F}" rm -q board/epics/old-gone-epic.md; fc "${old}" -m "old-gone-epic is done"
fc "${fresh}" -m "A later fix" -m "It follows up on (#2)"
fc "${fresh}" -m "New feature (#7)"
git -C "${F}" rm -q board/epics/new-gone-epic.md; fc "${fresh}" -m "new-gone-epic is done"
mkdir -p "${F}/board/epics"; echo "# Some epic" > "${F}/board/epics/some-epic.md"
printf '%s\n' $'feature\tlanded\tmetric\tbaseline\tuses' \
  "used"$'\t'"${old}"$'\tflow: stacked\t0 (flow)\tevent:story' \
  "stale"$'\t'"${old}"$'\tflow: stacked\t0 (flow)\tevent:drop' \
  "unmeasured"$'\t'"${old}"$'\t\t0 (flow)\tevent:story' \
  "read-only"$'\t'"${old}"$'\tflow: builds\t0 (flow)\tunlogged: read-only' \
  "others"$'\t'"${old}"$'\tcost: total\t0 (cost)\trole:code agent:conduct-e reviewer:codex' \
  "fresh"$'\t'"${fresh}"$'\tflow: stacked\t0 (flow)\tevent:drop' \
  $'pending\tsome-epic\tflow: stacked\t0 (flow)\tevent:stacked' \
  "refused"$'\t'"${old}"$'\tflow: stacked\t0 (flow)\tevent:tidy' \
  $'old-pr\t#2\tflow: stacked\t0 (flow)\tevent:stacked' \
  $'new-pr\t#7\tflow: stacked\t0 (flow)\tevent:stacked' \
  $'old-gone\told-gone-epic\tflow: stacked\t0 (flow)\tevent:stacked' \
  $'new-gone\tnew-gone-epic\tflow: stacked\t0 (flow)\tevent:stacked' \
  $'never\tno-such-epic\tflow: stacked\t0 (flow)\tevent:stacked' \
  $'bad-date\t2026-02-30\tflow: stacked\t0 (flow)\tevent:stacked' > "${F}/docs/features.tsv"
printf '%s\n' "${now}T10:00:00Z"$'\tstory\ta\tw:1\tok' "${now}T11:00:00Z"$'\tstory\tb\tw:1\tok' \
  "${old}T10:00:00Z"$'\tdrop\ta\tw:1\tok (gone)' "${now}T12:00:00Z"$'\ttidy\t-\tw:1\tinterrupted' > "${P}/.swarm/events.tsv"
printf '%s\n' "${now}"$'\tcode\ta\tclaude\topus\thigh\t-' "${now}"$'\tconduct\tconduct-e\tclaude\topus\thigh\t-' > "${P}/.swarm/agents.tsv"
printf '%s\n' "${now}"$'\tnit\to/r#1\tt\tdeclined\tcodex' > "${P}/.swarm/findings.tsv"

# flow's features section, without its `## features` line; flow's stderr as it is.
run() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FEATURES="${SWARM_FEATURES:-${F}/docs/features.tsv}" PATH="${dir}/bin:${PATH}" \
  bash "${SWARM}" flow "$@") | sed -n '/^## features$/,/^## /p' | sed -e 1d -e '/^## /d' -e '/^$/d'; }
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
check "uses in 30 days, delete? for a stale or unmeasured feature, unlogged judged on its metric alone, none for one landed (a date or a #PR) in 30 days or an epic still on the board, and a refused event is no use" "$(run 2>/dev/null)" "$(printf '%s\n' \
  $'feature\tuses\tmetric\tbaseline\tverdict' \
  $'used\t2\tflow: stacked\t0 (flow)\t' \
  $'stale\t0\tflow: stacked\t0 (flow)\tdelete?' \
  $'unmeasured\t2\t\t0 (flow)\tdelete?' \
  $'read-only\t-\tflow: builds\t0 (flow)\t' \
  $'others\t3\tcost: total\t0 (cost)\t' \
  $'fresh\t0\tflow: stacked\t0 (flow)\t' \
  $'pending\t0\tflow: stacked\t0 (flow)\t' \
  $'refused\t0\tflow: stacked\t0 (flow)\tdelete?' \
  $'old-pr\t0\tflow: stacked\t0 (flow)\tdelete?' \
  $'new-pr\t0\tflow: stacked\t0 (flow)\t' \
  $'old-gone\t0\tflow: stacked\t0 (flow)\tdelete?' \
  $'new-gone\t0\tflow: stacked\t0 (flow)\t' \
  $'never\t0\tflow: stacked\t0 (flow)\tdelete?' \
  $'bad-date\t0\tflow: stacked\t0 (flow)\tdelete?')"
check "an impossible landed date is warned about, once, on stderr" "$(run 2>&1 >/dev/null)" \
  "swarm.sh flow: features: bad-date: landed '2026-02-30' is not a date, a #PR git log knows, or an epic; judged by its uses"
check "--since counts the older use, and the verdict still reads the last 30 days" \
  "$(run --since "${old}" 2>/dev/null | grep '^stale')" $'stale\t1\tflow: stacked\t0 (flow)\tdelete?'
check "--until leaves out the uses after it: used's are today's, stale's is on --until's day" \
  "$(run --since "${old}" --until "${old}" 2>/dev/null | grep -E '^(used|stale)')" "$(printf '%s\n' $'used\t0\tflow: stacked\t0 (flow)\t' $'stale\t1\tflow: stacked\t0 (flow)\tdelete?')"
check "--until alone counts the 30 days up to it: stale's use on --until's day" \
  "$(run --until "${old}" 2>/dev/null | grep '^stale')" $'stale\t1\tflow: stacked\t0 (flow)\tdelete?'
# In UTC-7, an event at 03:00Z on the first day of the 30 is the day before locally, so outside them.
edge="$(TZ=America/Los_Angeles python3 -c 'import datetime; print(datetime.date.today() - datetime.timedelta(days=30))')"
printf '%s\n' "${edge}T03:00:00Z"$'\tedgecmd\t-\tw:1\tok' >> "${P}/.swarm/events.tsv"
printf '%s\n' "edge"$'\t'"${old}"$'\tflow: stacked\t0 (flow)\tevent:edgecmd' >> "${F}/docs/features.tsv"
check "an event counts by its local day: 03:00Z in UTC-7 falls before the last 30 days" \
  "$(TZ=America/Los_Angeles run 2>/dev/null | grep '^edge')" $'edge\t0\tflow: stacked\t0 (flow)\tdelete?'
check "with no feature list, the section says so" "$(SWARM_FEATURES="${dir}/none.tsv" run 2>/dev/null)" "no feature list at ${dir}/none.tsv"
# Without SWARM_FEATURES, the project's own docs/features.tsv, never the plugin's.
own() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT -u SWARM_FEATURES PATH="${dir}/bin:${PATH}" bash "${SWARM}" flow 2>/dev/null) \
  | sed -n '/^## features$/,/^## /p' | sed -e 1d -e '/^## /d' -e '/^$/d'; }
check "without SWARM_FEATURES or a project docs/features.tsv, one line and no plugin feature" \
  "$(own | sed 's|at .*/docs/features.tsv$|at <project>/docs/features.tsv|')" "no feature list at <project>/docs/features.tsv"
cp "${F}/docs/features.tsv" "${P}/docs/features.tsv"
check "without SWARM_FEATURES, the project's docs/features.tsv is read" "$(own | head -2)" \
  "$(printf '%s\n' $'feature\tuses\tmetric\tbaseline\tverdict' $'used\t2\tflow: stacked\t0 (flow)\t')"
rm "${P}/docs/features.tsv"

# effect: rows show what the feature did. In E, seven builds. One stall, whose incident and the step-up it ran
# count once. Six nudged builds: a1 opened its PR 10 minutes later and a3 ran codex-review in the same second,
# on the next line, both inside stall_minutes (30), while a2's PR went green only 40 minutes after its nudge. a5
# was nudged, restarted in a fresh session and nudged again: two builds, and only the second moved, though its
# move is also within 30 minutes of the first nudge. The long-slugged story's nudge names its 32-character agent name, and its PR opened under the full slug.
# Two builds closed under a goal, one met and one bound. Z holds four builds and nothing else.
E="${dir}/effects"; Z="${dir}/no-effects"; L=a-story-slug-well-past-thirty-two-characters
for x in "${E}" "${Z}"; do
  mkdir -p "${x}/.swarm" "${x}/.claude/swarm"; git -C "${x}" init -q; : > "${x}/.swarm/findings.tsv"
  printf '%s\n' "${now}"$'\tcode\ta1\tclaude\topus\thigh\t-' "${now}"$'\tcode\ta2\tclaude\topus\thigh\t-' \
    "${now}"$'\tcode\ta3\tclaude\topus\thigh\t-' "${now}"$'\tcode\ta4\tclaude\topus\thigh\t-' > "${x}/.swarm/agents.tsv"
  : > "${x}/.swarm/events.tsv"
done
printf '%s\n' "${now}"$'\tcode\ta5\tclaude\topus\thigh\t-' "${now}"$'\tcode\ta5\tclaude\topus\thigh\t-' \
  "${now}"$'\tcode\t'"${L:0:32}"$'\tclaude\topus\thigh\t-' >> "${E}/.swarm/agents.tsv"
printf '%s\n' "${now}T07:00:00Z"$'\tstory\ta5\tw:1\tok' "${now}T07:00:00Z"$'\tstory\t'"${L}"$'\tw:1\tok' \
  "${now}T08:00:00Z"$'\tincident\ta4\tw:1\tstalled: working 31 min with no commit ~~ slug=a4 bg=0 test=0 sign=0' \
  "${now}T08:00:01Z"$'\tescalate\ta4\tw:1\tok (stalled: opus -> fable) ~~ bg=0 test=0 sign=0' \
  "${now}T09:00:00Z"$'\tnudge\ta1\tw:1\tok' "${now}T09:10:00Z"$'\tpr-opened\ta1\tw:1\tok ~~ url=https://github.com/o/r/pull/1' \
  "${now}T09:00:00Z"$'\ttell:nudge\ta2\tw:1\tok' "${now}T09:40:00Z"$'\tfirst-green\ta2\tw:1\tok ~~ sha=abc' \
  "${now}T09:00:00Z"$'\tnudge\ta3\tw:1\tok' "${now}T09:00:00Z"$'\tcodex-review\tmain\tw:1\tok ~~ slug=a3 codex=reviewed' \
  "${now}T09:00:00Z"$'\tnudge\ta5\tw:1\tok' "${now}T09:20:00Z"$'\trestart\ta5\tw:1\tok (fresh on opus: no session to resume)' \
  "${now}T09:22:00Z"$'\tnudge\ta5\tw:1\tok' "${now}T09:25:00Z"$'\tpr-opened\ta5\tw:1\tok' \
  "${now}T09:00:00Z"$'\tnudge\t'"${L:0:32}"$'\tw:1\tok' "${now}T09:15:00Z"$'\tpr-opened\t'"${L}"$'\tw:1\tok' \
  "${now}T11:00:00Z"$'\tclose:met\ta1\tw:1\tok' "${now}T11:00:00Z"$'\tclose:bound\ta2\tw:1\tok' > "${E}/.swarm/events.tsv"
printf '%s\n' "${now}T11:00:00Z"$'\tclose:bound\ta2\tw:1\tok' > "${Z}/.swarm/events.tsv"
printf '%s\n' $'feature\tlanded\tmetric\tbaseline\tuses' "stall"$'\t'"${old}"$'\tflow features: stalls\t0\teffect:stall' \
  "goal"$'\t'"${old}"$'\tflow features: met\t0\teffect:goal' "fresh-stall"$'\t'"${fresh}"$'\tflow features: stalls\t0\teffect:stall' \
  "no-metric"$'\t'"${old}"$'\t\t0\teffect:stall' "unknown"$'\t'"${old}"$'\tflow features: x\t0\teffect:nosuch' > "${dir}/effects.tsv"
effects() { # <project> [goal setting] — the features section over effects.tsv, cut to feature, uses and verdict
  if [[ -n "${2:-}" ]]; then echo "goal = $2" > "$1/.claude/swarm/config"; else : > "$1/.claude/swarm/config"; fi
  (cd "$1" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FEATURES="${dir}/effects.tsv" PATH="${dir}/bin:${PATH}" bash "${SWARM}" flow 2>/dev/null) \
    | sed -n '/^## features$/,/^## /p' | sed -e 1d -e '/^## /d' -e '/^$/d' | cut -f1,2,5
}
STALLS='1 stall caught, 6 nudges sent over 7 builds (14 and 86 per 100 builds); 4 of 6 nudged builds moved within 30 min'
check "effect rows: stalls caught, nudges per 100 builds and nudged builds that moved within stall_minutes, no delete?; goal off prints off" \
  "$(effects "${E}" | sed -n '2,3p')" "$(printf '%s\n' "stall"$'\t'"${STALLS}"$'\t' $'goal\t-\toff')"
check "with goal on, the builds closed under a goal that met it within its turns, no delete?" \
  "$(effects "${E}" 3 | grep '^goal')" $'goal\t1 of 2 builds closed under a goal met it (1 bound, 0 impossible)\t'
check "on with no effect: delete?, unless landed in 30 days; no metric or an unknown effect: delete?" \
  "$(effects "${Z}" 3 | tail -n +2)" "$(printf '%s\n' \
  $'stall\t0 stalls caught, 0 nudges sent over 4 builds (0 and 0 per 100 builds); no build nudged\tdelete?' \
  $'goal\t0 of 1 build closed under a goal met it (1 bound, 0 impossible)\tdelete?' \
  $'fresh-stall\t0 stalls caught, 0 nudges sent over 4 builds (0 and 0 per 100 builds); no build nudged\t' \
  $'no-metric\t0 stalls caught, 0 nudges sent over 4 builds (0 and 0 per 100 builds); no build nudged\tdelete?' \
  $'unknown\tno effect named \'nosuch\'\tdelete?')"
check "docs/features.tsv's stall_minutes and goal rows read their effects: goal is off by default" \
  "$(SWARM_FEATURES="$(dirname "${SWARM}")/../docs/features.tsv" run 2>/dev/null | awk -F'\t' '$1 == "stall_minutes" || $1 == "goal" {print $1 "\t" $2 "\t" $5}')" \
  "$(printf '%s\n' $'stall_minutes\t0 stalls caught, 0 nudges sent over 1 build (0 and 0 per 100 builds); no build nudged\tdelete?' $'goal\t-\toff')"

# docs/features.tsv: a metric, a uses entry and a baseline on every row; each role: one policy knows.
bad=""
while IFS=$'\t' read -r feature landed metric baseline uses; do
  [[ -n "${metric}" && -n "${uses}" && -n "${baseline}" ]] || bad+="${feature}: an empty field; "
  # A date or an epic, so the installed plugin, which is no git checkout, never has to look up a #PR.
  [[ "${landed}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ || "${landed}" =~ ^[a-z][a-z0-9_-]*$ ]] || bad+="${feature}: landed ${landed}; "
  [[ "${baseline}" != unavailable* || "${baseline}" == unavailable:* ]] || bad+="${feature}: baseline ${baseline}; "
  [[ "${uses}" == unlogged:* ]] && continue
  for u in ${uses}; do
    [[ "${u}" =~ ^(event|role|agent|reviewer|effect):. ]] || bad+="${feature}: use ${u}; "
    [[ "${u}" != role:* ]] || (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" policy "${u#role:}" >/dev/null 2>&1) || bad+="${feature}: ${u} unknown to policy; "
  done
done < <(tail -n +2 "$(dirname "${SWARM}")/../docs/features.tsv")
check "docs/features.tsv: a landed date or epic, a metric, uses and a baseline on every row, and roles policy accepts" "${bad}" ""
check "docs/features.tsv has its rows" "$(( $(wc -l < "$(dirname "${SWARM}")/../docs/features.tsv") > 40 ))" 1

# The section check. A metric naming `flow <section>` (not `flow:`, and not a metric without flow) names a
# section that ran under `swarm.sh flow` over the fixture project below, whether it is a .py file or Go: flow
# printed its `## <section>` line and no `error: <section>:` line in that section's block. The runner prints
# the `## ` line before it loads a section, so a missing or failing one prints it too, and one failing
# section hides none of the others. A row landed by an epic of the 0.30 and 0.31 HLD also names,
# after the colon, a column that section prints as a header (a tab-separated line of lowercase names, or one
# name alone after a blank line, as panes' over_30 and test_runs' timeouts) over the fixture logs below, which
# give each section the rows its headers need. panes and test_runs print over_30 and timeouts with no rows too;
# their rows (a review pane's handover and pane-closed line, a test file's reap line, a test-runs.tsv run)
# give each a counted row, and the run puts timeouts after a blank line, not straight after `## test_runs`.
ROOT="$(cd "$(dirname "${SWARM}")/.." && pwd)"
# The HLD's § Epics, listed here: `swarm.sh finish` deletes the HLD once its epics are built, in a board-only
# PR that runs no tests, and its rows must still have their columns checked after that.
HLD="${ROOT}/board/hld/2026-10-28-swarm-dev-0-30-and-0-31.md"
HLD_EPICS=" delivery-liveness lead-woken merge-safety telemetry-readers telemetry-writers review-rounds-end reference-split machine-usable merge-mechanics flaky-tests deferred-700 board-loose-ends review-yield review-follows-head reliable-runs stalls-and-effort doc-hotspot status-speed "
if [[ -f "${HLD}" ]]; then
  check "HLD_EPICS is the HLD's § Epics, while the HLD is on the board" \
    " $(sed -n '/^## Epics$/,/^## /s|^- \[\([a-z0-9-]*\)\](\.\./epics/.*|\1|p' "${HLD}" | tr '\n' ' ')" "${HLD_EPICS}"
fi
# Read by hand at the release (lead decision 2026-10-30), as no one flow column holds it: lead-woken
# incidents, lead-hand incidents per 100 merged story PRs, takes incidents' lead-hand lines over a count
# of merged story PRs that no section prints (epic_totals' merged_prs leaves some out).
EXEMPT='lead-woken incidents'
Q="${dir}/sections"; mkdir -p "${Q}/.swarm"; git -C "${Q}" init -q
printf '%s\n' $'2026-10-01\tcode\ts-a\tclaude\topus\thigh\tk1' > "${Q}/.swarm/agents.tsv"; : > "${Q}/.swarm/findings.tsv"
printf '%s\n' $'2026-10-01T07:00:00Z\tstory\ts-a\t-\tok' $'2026-10-01T07:10:00Z\treview-agent\ts-a\t-\tok' \
  $'2026-10-01T07:20:00Z\treview\ts-a\t-\tok (https://github.com/o/r/pull/1)' $'2026-10-01T07:21:00Z\tmerge\ts-a\t-\tok' \
  $'2026-10-01T09:00:00Z\ttell:nudge\tghost\t-\tcould not reach ghost: no agent this project started holds the name ~~ state=none' \
  $'2026-10-01T10:00:00Z\treview-agent\ts-b\t-\treview-agent: review-s-b did not start (its pane w1-3 is closed)' \
  $'2026-10-01T08:00:00Z\treview-finished\ts-c\tw1:p2\tok' $'2026-10-01T08:01:00Z\treview\ts-c\tw1:p2\tok (https://github.com/o/r/pull/2)' \
  $'2026-10-01T08:10:00Z\tpane-closed\treview-s-c\tw1:p0\tok ~~ pane=w1:p2 slug=s-c role=review' \
  $'2026-10-01T11:00:00Z\treap\ttests/a_test.sh\tw1:p0\tTIMEOUT after 600s ~~ slug=s-a role=builder version=0.30.1' > "${Q}/.swarm/events.tsv"
# One full run's end line, with the fields test_runs reads (start, seconds, filter all, branch, load, other runs,
# status, PID), so `flow test_runs` prints its blocks.
printf '%s\n' $'2026-10-01T09:00:00Z\t2026-10-01T09:10:00Z\t600\t4\tall\tmain\t1.00\t10\t0\t0\t123' > "${Q}/.swarm/test-runs.tsv"
flow_q() { # <section>... — `swarm.sh flow`'s stdout over the fixture project, those sections alone, with gh's
  # stub first on PATH failing every call, so nothing leaves the machine. FLOW_SWARM names the swarm.sh (this
  # checkout's by default), and FLOW_EPIC an --epic to pass (none by default). Its exit is 1 when a section
  # failed, which ran() reads per section instead.
  (cd "${Q}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FLOW_SECTIONS="$*" PATH="${dir}/bin:${PATH}" \
    bash "${FLOW_SWARM:-${SWARM}}" flow ${FLOW_EPIC:+--epic "${FLOW_EPIC}"} 2>/dev/null) || true
}
ran() { # flow's output on stdin — each section that ran: its `## <name>` line and no `error: <name>:` in its block
  awk '/^## /{if (s != "" && !bad) print s; s = substr($0, 4); bad = 0; next}
    index($0, "error: " s ": ") == 1 {bad = 1}
    END {if (s != "" && !bad) print s}'
}
headers() { # flow's output on stdin — `<section><TAB><word>` for each header word its sections print. A header
  # is a line of lowercase names, or a one-name line (panes' over_30, test_runs' timeouts) straight after a
  # blank line or the section's `## ` line.
  awk -F'\t' '/^## /{s = substr($0, 4); b = 1; next}
    /^$/{b = 1; next}
    NF > 1 || b {b = 0; for (i = 1; i <= NF; i++) if ($i !~ /^[a-z][a-z0-9_]*$/) next; for (i = 1; i <= NF; i++) print s "\t" $i}'
}
# The whole word after `flow ` and after its colon, so a name that only starts like a real one fails.
SECTION_RE='^flow ([^: ]+)' COLUMN_RE='^flow [^: ]+: ([^ ,;]+)'
section_check() { # <features.tsv> [exempt feature names, one per line] — one line per row that fails
  local f="$1" exempt="${2-${EXEMPT}}" bad="" named="" todo="" out ran seen feature landed metric baseline uses section col
  while IFS=$'\t' read -r feature landed metric baseline uses; do
    [[ "${metric}" =~ ${SECTION_RE} ]] || continue
    section="${BASH_REMATCH[1]}"
    col=""; [[ "${metric}" =~ ${COLUMN_RE} ]] && col="${BASH_REMATCH[1]}"
    named+="${feature}"$'\t'"${landed}"$'\t'"${section}"$'\t'"${col}"$'\n'
  done < <(tail -n +2 "${f}")
  [[ -n "${named}" ]] || return 0
  # One flow run over every section named, each once.
  # shellcheck disable=SC2046 # one section name per word
  out="$(flow_q $(cut -f3 <<< "${named%$'\n'}" | sort -u))"
  ran="$(ran <<< "${out}")"
  while IFS=$'\t' read -r feature landed section col; do
    grep -Fxq "${section}" <<< "${ran}" || { bad+="${feature}: flow ${section} did not run"$'\n'; continue; }
    [[ "${HLD_EPICS}" == *" ${landed} "* ]] || continue
    ! grep -Fxq "${feature}" <<< "${exempt}" || continue
    [[ -n "${col}" ]] || { bad+="${feature}: flow ${section} names no column"$'\n'; continue; }
    todo+="${feature}"$'\t'"${section}"$'\t'"${col}"$'\n'
  done <<< "${named%$'\n'}"
  if [[ -n "${todo}" ]]; then
    seen="$(headers <<< "${out}")"
    while IFS=$'\t' read -r feature section col; do
      grep -Fxq "${section}"$'\t'"${col}" <<< "${seen}" || bad+="${feature}: flow ${section} prints no column ${col}"$'\n'
    done <<< "${todo%$'\n'}"
  fi
  printf '%s' "${bad}"
}
printf '%s\n' $'feature\tlanded\tmetric\tbaseline\tuses' $'no-section\tlead-woken\tflow no_such_section: x\t0\tevent:story' \
  $'no-column\tlead-woken\tflow lead_queue: no_such_column\t0\tevent:story' $'bare\tlead-woken\tflow lead_queue\t0\tevent:story' \
  $'old-gone\t2020-01-01\tflow no_such_section\t0\tevent:story' $'prefix\t2020-01-01\tflow lead_queue-v2: p90_min\t0\tevent:story' \
  $'col-prefix\tlead-woken\tflow lead_queue: p90_minX\t0\tevent:story' > "${dir}/bad.tsv"
check "a missing flow section fails on any row; a column the section does not print, or none, fails on a row of the HLD's epics; a name that only starts like a real one fails" \
  "$(section_check "${dir}/bad.tsv")" "$(printf '%s\n' 'no-section: flow no_such_section did not run' \
  'bare: flow lead_queue names no column' 'old-gone: flow no_such_section did not run' 'prefix: flow lead_queue-v2 did not run' \
  'no-column: flow lead_queue prints no column no_such_column' 'col-prefix: flow lead_queue prints no column p90_minX')"
printf '%s\n' $'feature\tlanded\tmetric\tbaseline\tuses' $'flow-bare\tlead-woken\tflow: builders_mean\t0\tevent:story' \
  $'no-flow\tlead-woken\toutcomes: story_merged share\t0\tevent:story' $'column\tlead-woken\tflow lead_queue: p90_min\t0\tevent:story' \
  $'not-hld\t2020-01-01\tflow lead_queue: no_such_column\t0\tevent:story' > "${dir}/good.tsv"
check "with the HLD deleted from the board, a row of its epics still has its column checked" \
  "$(HLD="${dir}/no-such-hld.md" section_check "${dir}/bad.tsv" | grep '^no-column')" 'no-column: flow lead_queue prints no column no_such_column'
check "flow: and a metric without flow pass; a column the section prints passes; outside the HLD's epics no column is read" \
  "$(section_check "${dir}/good.tsv")" ""
# A copy of bin/ with the markers of the two fixture sections, which fail after their `## ` line under
# --epic exit-3: fail_fixture fails through Fail before it prints anything, and fixture prints its
# context and then exits 3. Each did not run, though flow printed its heading, and lead_queue, run in the
# same flow, still did.
mkdir -p "${dir}/failing"; cp -R "${ROOT}/bin" "${dir}/failing/"; copy_lists "${ROOT}" "${dir}/failing"
: > "${dir}/failing/bin/sections/flow/fail_fixture"; : > "${dir}/failing/bin/sections/flow/fixture"
printf '%s\n' $'feature\tlanded\tmetric\tbaseline\tuses' $'boom\tlead-woken\tflow fail_fixture: x\t0\tevent:story' \
  $'exits\tlead-woken\tflow fixture: x\t0\tevent:story' $'beside\tlead-woken\tflow lead_queue: p90_min\t0\tevent:story' > "${dir}/failing.tsv"
check "a section that fails, or prints its context and exits non-zero, did not run; the section beside them did" \
  "$(FLOW_SWARM="${dir}/failing/bin/swarm.sh" FLOW_EPIC=exit-3 section_check "${dir}/failing.tsv")" \
  "$(printf '%s\n' 'boom: flow fail_fixture did not run' 'exits: flow fixture did not run')"
check "docs/features.tsv passes the section check" "$(section_check "${ROOT}/docs/features.tsv")" ""
check "without its exemption, lead-woken incidents fails" "$(section_check "${ROOT}/docs/features.tsv" '')" \
  "lead-woken incidents: flow incidents prints no column lead-hand"
check "Goal 11's rows: one on flow panes' over_30 and one on flow test_runs' timeouts" \
  "$(awk -F'\t' '$1 == "review pane close" || $1 == "test-file timeouts" {print $1 ": " $3}' "${ROOT}/docs/features.tsv" | cut -d, -f1)" \
  "$(printf '%s\n' 'review pane close: flow panes: over_30' 'test-file timeouts: flow test_runs: timeouts')"
# sed with `;` between commands and no -i, which BSD and GNU sed both read the same way.
sed 's/flow panes: over_30/flow panes: over_31/; s/flow test_runs: timeouts/flow test_runs: timeout/' "${ROOT}/docs/features.tsv" > "${dir}/renamed.tsv"
check "Goal 11's rows fail the section check when either column is renamed" "$(section_check "${dir}/renamed.tsv")" \
  "$(printf '%s\n' 'review pane close: flow panes prints no column over_31' 'test-file timeouts: flow test_runs prints no column timeout')"
check "Goal 6's rows: a use of each new event" \
  "$(cut -f5 "${ROOT}/docs/features.tsv" | tr ' ' '\n' | grep -E '^event:(pr-opened|first-green|review-finished)$' | sort)" \
  "$(printf '%s\n' event:first-green event:pr-opened event:review-finished)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
