#!/usr/bin/env bash
# flow_totals_test.sh — `swarm.sh flow` with SWARM_FLOW_SECTIONS=epic_totals over a two-epic fixture
# project. Its rows are what outcomes reads: a builder line per build in .swarm/agents.tsv, each
# story's epic on its story file, a session log written here per build (start, opus token counts
# whose list prices make its cost, the PR gh pr create printed) and a gh stub answering outcomes'
# `gh pr list --head story/<slug>` with each PR's state, mergedAt, createdAt and main_merges. e1 has
# a ($1.50, 10 min to its PR #1, 30 to merge, 1 main merge), a's retry on the same PR #1 ($0.50; no
# start_to_pr_min, as it started after #1 was created; #1 counts once), b ($2.00, 20 min, PR #2 60
# to merge, 0 main merges) and g, whose PR #6 is still open with 0 main merges ($0.25, 8 min), and h,
# with no cost, PR or minutes (no session log, and gh lists no PR): $4.25 with 1 not in the logs, 38
# (empty minutes are skipped with no note), 90, and 1 of 2 merged PRs, 50%, as #6 is left out. e2
# has c (#3, 2 main merges) and d ($1.00; gh cannot read its PR #4, so it has no PR or minutes and is
# not in the share) and e, dated before --since. The window: 2 of 3 merged, readable PRs, 67%. f has
# no epic. No fixture copies a real session log.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
U=https://github.com/o/r/pull
P="${iso}/proj"
# build <date> <slug> <session> [<start> <input tokens> <output tokens> [pull URL]] — a builder line in
# agents.tsv and, with a start, the session's log: its worktree cwd and start, one opus turn with those
# counts (list price: $4 per million input, $20 per million output), then the PR URL as gh pr create
# prints it. A session of - has no log.
build() {
  printf '%s\tcode\t%s\tclaude\topus\thigh\t%s\n' "$1" "$2" "$3" >> "${P}/.swarm/agents.tsv"
  [[ $# -gt 3 ]] || return 0
  local cwd="${iso}/proj-wt/$2" log="${CLAUDE_CONFIG_DIR}/projects/p/$3.jsonl"
  printf '{"type":"user","cwd":"%s","timestamp":"%s"}\n' "${cwd}" "$4" > "${log}"
  printf '{"cwd":"%s","timestamp":"%s","message":{"id":"m-%s","model":"claude-opus-5-5","usage":{"input_tokens":%s,"output_tokens":%s}}}\n' \
    "${cwd}" "$4" "$3" "$5" "$6" >> "${log}"
  [[ -z "${7:-}" ]] || printf '{"type":"user","message":{"content":[{"type":"tool_result","content":"%s\\n"}]}}\n' "$7" >> "${log}"
}
# The project: a story per slug, its epic on it (f has none), committed with no user config; then the
# builds. gh answers each slug's PRs as outcomes' --jq prints them (url, state, mergedAt, createdAt,
# main_merges, checks, commits, closedAt, checks still running); rework's merged search finds none, and it fails for d and for any other call.
mkdir -p "${P}/.claude/swarm" "${P}/.swarm" "${P}/docs/stories" "${CLAUDE_CONFIG_DIR}/projects/p" "${iso}/bin" "${iso}/tmp"
: > "${P}/.claude/swarm/config"
for s in a:e1 b:e1 g:e1 h:e1 c:e2 d:e2 e:e2 f:; do
  slug="${s%%:*}" epic="${s#*:}"
  printf '%s\n' '---' 'kind: code' 'status: ready' ${epic:+"epic: ${epic}"} '---' '' "# ${slug}" > "${P}/docs/stories/${slug}.md"
done
export TZ=UTC GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
git -C "${P}" init -q
git -C "${P}" add -A
git -C "${P}" commit -qm "Add the stories"
build 2026-10-02 a sa1 2026-10-02T10:00:00Z 125000 50000 "${U}/1"
build 2026-10-02 a sa2 2026-10-02T10:20:00Z 25000 20000 "${U}/1"
build 2026-10-02 b sb 2026-10-02T12:00:00Z 250000 50000 "${U}/2"
build 2026-10-03 g sg 2026-10-03T09:00:00Z 12500 10000 "${U}/6"
build 2026-10-03 h -
build 2026-10-03 c sc 2026-10-03T10:00:00Z 312500 100000 "${U}/3"
build 2026-10-03 d sd 2026-10-03T11:00:00Z 50000 40000 "${U}/4"
build 2026-09-30 e se 2026-09-30T09:00:00Z 250000 400000 "${U}/5"
build 2026-10-03 f sf 2026-10-03T12:00:00Z 62500 25000
pr() { # <slug> <url> <state> <mergedAt> <createdAt> <main_merges> — one line of the stub's answer
  printf "  '--head story/%s') printf '%s\\\\t%s\\\\t%s\\\\t%s\\\\t%s\\\\t\\\\t\\\\t%s\\\\t0\\\\n' ;;\n" "$1" "$2" "$3" "$4" "$5" "$6" "$4"
}
# shellcheck disable=SC2016 # the stub's own shell expands $3 and $4
{
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "pr list" ] || exit 1' 'case "$3 $4" in'
  pr a "${U}/1" MERGED 2026-10-02T10:40:00Z 2026-10-02T10:10:00Z 1
  pr b "${U}/2" MERGED 2026-10-02T13:20:00Z 2026-10-02T12:20:00Z 0
  pr g "${U}/6" OPEN "" 2026-10-03T09:08:00Z 0
  pr c "${U}/3" MERGED 2026-10-03T10:55:00Z 2026-10-03T10:40:00Z 2
  pr e "${U}/5" MERGED 2026-09-30T12:18:00Z 2026-09-30T10:39:00Z 0
  printf '%s\n' "  '--head story/h'|'--head story/f') ;;" "  '-R o/r') echo '[]' ;;" '  *) exit 1 ;;' 'esac'
} > "${iso}/bin/gh"
chmod +x "${iso}/bin/gh"
export PATH="${iso}/bin:${PATH}" TMPDIR="${iso}/tmp"
unset HERDR_ENV HERDR_PANE_ID
flow() { # <since> <epic> — the epic_totals section alone, as flow runs it
  (cd "${P}" && env -u SWARM_PROJECT SWARM_FLOW_SECTIONS=epic_totals bash "${SWARM}" flow --since "$1" ${2:+--epic "$2"})
}
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
H=$'## epic_totals\nepic\tbuilds\tcost_usd\tstart_to_pr_min\tpr_to_merge_min\tmerged_prs\tmain_merged\tmain_merged_share'
B=$'\nmain_merged_share against leaner-faster-swarm\'s baseline: 55% of story PRs needed main merged in.'
check "each epic's cost and minutes, its merged PRs' merged-in-main share and the window's, beside the 55% baseline" \
  "$(flow 2026-10-01 "")" "${H}"$'
e1\t5\t4.25 (1 not in the logs)\t38\t90\t2\t1\t50%
e2\t2\t4.25\t40\t15\t1\t1\t100%
all\t8\t9.25 (1 not in the logs)\t78\t105\t3\t2\t67%\n'"${B}"
check "cost_usd says how many builds have no cost; the minutes skip empty cells with no note" \
  "$(flow 2026-10-01 "" | awk -F'\t' '$1 == "e1" || $1 == "all" { print $1, $3, $4, $5 }')" \
  "$(printf '%s\n' "e1 4.25 (1 not in the logs) 38 90" \
    "all 9.25 (1 not in the logs) 78 105")"
check "--epic prints that epic's row alone" "$(flow 2026-10-01 e1)" "${H}"$'\ne1\t5\t4.25 (1 not in the logs)\t38\t90\t2\t1\t50%\n'"${B}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
