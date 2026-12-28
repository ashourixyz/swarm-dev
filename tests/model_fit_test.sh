#!/usr/bin/env bash
# model_fit_test.sh — flow's model_fit section. Cell opus/high code <=300 bin/ holds five stories:
# s1 ($2.00 and $0.50 of subagents, PR #1, 120 min, 2 findings), s2 ($1.00, #2, 60 min), s3 (opus
# $1.00, then escalated to fable $3.00 on #3, 1440 min, 1 finding; it stays under opus), s4 ($1.00,
# #4 still open, 1 finding) and s5 ($0.50, #5, 60 min): $9.00 over 4 merged is 2.25, 3 of 4 on the
# first attempt (s4 is still in flight, so it is left out), 6 builds over 5, 4 findings over 5 PRs, 420 minutes on average. Rework
# is outcomes' column: #1 is fixed by a later merged PR and #3 has an escaped finding 3 days after its
# merge, so 2 stories; the escaped findings on #3 and #5 count as escaped (#5's, 8 days after its
# merge, is too late to be rework).
# Cell sonnet/medium docs none root holds two stories, so it prints its count alone. The by_risk block
# has a header of its own and a row per model, effort, kind and risk over every size and area: with the
# s stories at risk: high and split over two sizes, each cell is a count alone and the by_risk row has
# the five-story figures; with s5 left out, the row of 4 is a count alone; four neighbour groups, each
# differing from it in one field (effort, risk, kind or model), get rows of their own. Then the same
# through swarm.sh flow: a story deleted in a git commit keeps its class. The s stories' touches hold
# a parenthesised note and functions after a file (`bin/y.sh:f, g, h, i`), which are no files; t1's
# and t2's name a bare Makefile and LICENSE the project has, which are files at the root (root), and t2's docs file
# counts once whatever functions follow it. Also, a cell
# whose merges gh could not read prints no rate, a story closed unmerged counts against the rate, a
# build with 0.00 of subagents adds to no subagent row, and:
# which PR texts fix a PR (a fix phrase; never a Merge after, Depends on, Stacked on or Merged
# origin/main clause, a negated fix or a release PR, while a negation about the bug leaves the fix
# standing; a bare #N in its own repo only), a merged story with no merged_at adds no wait, and a build
# with no cost is named.
#
# How the rows are made: each check runs `swarm.sh flow` with SWARM_FLOW_SECTIONS=model_fit over a
# fixture project of its own (scene), so outcomes builds the rows model_fit reads. The project holds
# the board's story files (kind, risk, estimate_lines and touches), a builder line per build in
# agents.tsv with its model and effort, a session log per build written here (its input tokens at
# the list price give cost_usd; s1's subagents/ log gives subagent_cost_usd; the PR URL it prints
# names the build's PR), findings.tsv (the fixed rows give findings_fixed, the escaped ones escaped
# and #3's rework), and a gh stub answering outcomes' calls: each story's PRs with their state and
# mergedAt, and the merged PRs whose texts give the rework column. No log is a copy of a real session.
# fixes() reads outcomes' rework column over a project of its own. That a mergedAt that does not parse is
# skipped and counted is internal/report/moved_checks_test.go's.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
export TZ=UTC

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
U=https://github.com/o/r/pull
# NOW: today for outcomes' rework column, 2026-11-01T00:00:00Z in epoch seconds, as SWARM_DASH_NOW
# takes it: every merge here is more than 7 days before it, so no rework waits on today.
NOW=1793491200
# Each model's list price per million input tokens (internal/report/logs.go's prices), which turns a
# build's cost into the input tokens its session log holds.
price() { case "$1" in fable) echo 10 ;; opus) echo 4 ;; sonnet) echo 2 ;; haiku) echo 1 ;; esac; }
# The s stories' touches, as a story's touches: line lists them.
S_TOUCHES='bin/lib/x.py (new, renamed), bin/y.sh:f, g, h, i, docs/z.md'

# story <slug> <kind> <risk> <estimate_lines> <touches> — a story file on the scene's board; an empty
# field writes no line.
story() {
  {
    printf '%s\n' '---' "kind: $2" 'status: ready'
    [[ -z "$3" ]] || printf 'risk: %s\n' "$3"
    [[ -z "$4" ]] || printf 'estimate_lines: %s\n' "$4"
    [[ -z "$5" ]] || printf 'touches: [%s]\n' "$5"
    printf '%s\n' '---' '' "# $1"
  } > "${P}/docs/stories/$1.md"
}

# session <file> <slug> <start> <model> <usd> [pull URL] — a session log: a first line with the
# builder's worktree cwd and its start, one turn whose input tokens cost <usd> at <model>'s list
# price, then a tool result naming the PR, as gh pr create prints it.
session() {
  local cwd="${P}-wt/$2" id tokens
  id="m-$(basename "$1" .jsonl)"
  tokens="$(awk -v u="$5" -v p="$(price "$4")" 'BEGIN { printf "%.0f", u * 1000000 / p }')"
  mkdir -p "$(dirname "$1")"
  {
    printf '{"type":"user","cwd":"%s","timestamp":"%s"}\n' "${cwd}" "$3"
    printf '{"cwd":"%s","timestamp":"%s","message":{"id":"%s","model":"claude-%s-5","usage":{"input_tokens":%s,"output_tokens":0}}}\n' \
      "${cwd}" "$3" "${id}" "$4" "${tokens}"
    [[ -z "${6:-}" ]] || printf '{"type":"user","message":{"content":[{"type":"tool_result","content":"%s\\n"}]}}\n' "$6"
  } > "$1"
}

# build <date> <role> <slug> <model> <effort> <usd> <PR number> <start> — one build: its agents.tsv
# line, and its session log (named after the slug and attempt) unless <usd> is -, for a build with no
# log. An empty <PR number> is a log that names no PR.
build() {
  local id="$3-$(($(grep -c $'\t'"$3"$'\t' "${P}/.swarm/agents.tsv" || true) + 1))"
  [[ "$6" != - ]] || id=-
  printf '%s\t%s\t%s\tclaude\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "$5" "${id}" >> "${P}/.swarm/agents.tsv"
  [[ "${id}" == - ]] || session "${LOGS}/${id}.jsonl" "$3" "$8" "$4" "$6" "${7:+${U}/$7}"
}

# pr <slug> <number> <state> <createdAt> [mergedAt] — one PR of story/<slug> as gh pr list's --jq
# prints it for outcomes: url, state, mergedAt, createdAt, main_merges, checks, commits, closedAt and
# checks still running.
pr() {
  local closed=""
  [[ "$3" == OPEN ]] || closed="${5:-$4}"
  printf '%s/%s\t%s\t%s\t%s\t0\t\t\t%s\t0\n' "${U}" "$2" "$3" "${5:-}" "$4" "${closed}" >> "${P}-gh/$1"
}

# scene <name> [option...] — the fixture project ${dir}/<name>/proj, as the header describes, with
# its session logs in ${dir}/<name>/projects and gh's answers in ${dir}/<name>/proj-gh. Each option
# changes it as one check needs:
#   closed  s4's PR is closed unmerged, not open
#   gh-down every gh call fails, so outcomes cannot tell which stories merged
#   high    the s stories are risk: high
#   split   s1 and s2 are planned at 50 lines, not 150
#   no-s5   s5 is never built
#   near    four neighbours of the s stories, each differing in one field: x1 to x5 at opus xhigh
#           (each $1.00, merged on its one build in 60 minutes), m1 at risk medium, k1 of kind docs
#           and n1 on sonnet (one story each, $1.00 merged in 60 minutes)
#   late    s5 merged on a PR its build's log does not name, and s4's build has no session log
scene() {
  local name="$1" o s risk="" lines=150 s4="OPEN" i
  P="${dir}/${name}/proj"; LOGS="${dir}/${name}/projects/p"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm" "${P}/docs/stories" "${P}-gh" "${dir}/${name}/bin" "${LOGS}"
  : > "${P}/.claude/swarm/config"; : > "${P}/.swarm/agents.tsv"
  touch "${P}/Makefile" "${P}/LICENSE"
  git -C "${P}" init -q
  shift
  for o in "$@"; do
    case "${o}" in
      closed) s4=CLOSED ;; high) risk=high ;; split) lines=50 ;;
      gh-down) touch "${P}-gh/down" ;; no-s5|near|late) ;;
      *) echo "scene: no option ${o}" >&2; exit 1 ;;
    esac
  done
  for s in s1 s2 s3 s4 s5; do
    [[ "${s}" == s3 ]] && lines=150
    story "${s}" code "${risk}" "${lines}" "${S_TOUCHES}"
  done
  story t1 docs "" "" "docs/b.md, Makefile, LICENSE"
  story t2 docs "" "" "docs/a.md:f, g, h, Makefile, LICENSE"

  build 2026-10-02 code s1 opus high 2.00 1 2026-10-02T10:00:00Z
  session "${LOGS}/s1-1/subagents/agent-1.jsonl" s1 2026-10-02T10:30:00Z haiku 0.50
  build 2026-10-02 code s2 opus high 1.00 2 2026-10-02T10:00:00Z
  build 2026-10-02 code s3 opus high 1.00 3 2026-10-02T10:00:00Z
  build 2026-10-03 escalate s3 fable xhigh 3.00 3 2026-10-03T08:00:00Z
  if [[ " $* " == *" late "* ]]; then
    build 2026-10-02 code s4 opus high - 4 2026-10-02T10:00:00Z
  else
    build 2026-10-02 code s4 opus high 1.00 4 2026-10-02T10:00:00Z
  fi
  if [[ " $* " == *" late "* ]]; then
    build 2026-10-10 code s5 opus high 0.50 "" 2026-10-10T09:00:00Z
  elif [[ " $* " != *" no-s5 "* ]]; then
    build 2026-10-10 code s5 opus high 0.50 5 2026-10-10T09:00:00Z
  fi
  build 2026-10-02 code t1 sonnet medium 0.20 6 2026-10-02T10:00:00Z
  build 2026-10-02 code t2 sonnet medium 0.20 "" 2026-10-02T10:00:00Z
  pr s1 1 MERGED 2026-10-02T11:00:00Z 2026-10-02T12:00:00Z
  pr s2 2 MERGED 2026-10-02T10:30:00Z 2026-10-02T11:00:00Z
  pr s3 3 MERGED 2026-10-02T11:00:00Z 2026-10-03T10:00:00Z
  pr s4 4 "${s4}" 2026-10-02T11:00:00Z
  pr s5 5 MERGED 2026-10-10T09:30:00Z 2026-10-10T10:00:00Z
  pr t1 6 MERGED 2026-10-02T11:00:00Z 2026-10-02T12:00:00Z
  if [[ " $* " == *" near "* ]]; then
    for i in 1 2 3 4 5; do
      story "x${i}" code high "" ""
      build 2026-10-02 code "x${i}" opus xhigh 1.00 "2${i}" 2026-10-02T10:00:00Z
      pr "x${i}" "2${i}" MERGED 2026-10-02T10:30:00Z 2026-10-02T11:00:00Z
    done
    story m1 code medium "" ""; build 2026-10-02 code m1 opus high 1.00 31 2026-10-02T10:00:00Z
    story k1 docs high "" ""; build 2026-10-02 code k1 opus high 1.00 32 2026-10-02T10:00:00Z
    story n1 code high "" ""; build 2026-10-02 code n1 sonnet high 1.00 33 2026-10-02T10:00:00Z
    for i in m1:31 k1:32 n1:33; do pr "${i%:*}" "${i#*:}" MERGED 2026-10-02T10:30:00Z 2026-10-02T11:00:00Z; done
  fi

  # findings_fixed: 2 on s1's #1, 1 on #3 (s3's fable build, the latest on #3 by its day) and 1 on
  # s4's #4. Escaped: #3 three days after its merge, #5 eight days after. A declined nit counts nowhere.
  printf '%s\n' \
    "2026-10-02"$'\t'"missing-case"$'\t'"${U}/1"$'\t'"x"$'\t'"fixed"$'\t'"codex" \
    "2026-10-02"$'\t'"missing-case"$'\t'"${U}/1"$'\t'"y"$'\t'"fixed"$'\t'"codex" \
    "2026-10-03"$'\t'"missing-case"$'\t'"${U}/3"$'\t'"x"$'\t'"fixed"$'\t'"codex" \
    "2026-10-02"$'\t'"missing-case"$'\t'"${U}/4"$'\t'"x"$'\t'"fixed"$'\t'"codex" \
    "2026-10-06"$'\t'"missed"$'\t'"${U}/3"$'\t'"x"$'\t'"escaped"$'\t'"escaped" \
    "2026-10-18"$'\t'"missed"$'\t'"${U}/5"$'\t'"x"$'\t'"escaped"$'\t'"escaped" \
    "2026-10-06"$'\t'"nit"$'\t'"${U}/1"$'\t'"x"$'\t'"declined"$'\t'"codex"$'\t'"nit" > "${P}/.swarm/findings.tsv"
  # rework's merged search of o/r: #7 fixes #1 two days after #1 merged.
  printf '[{"url":"%s/7","mergedAt":"2026-10-04T10:00:00Z","title":"Fix the retry","body":"Fixes %s/1","files":[{"path":"bin/a.sh"}]}]\n' \
    "${U}" "${U}" > "${P}-gh/merged.json"
  # shellcheck disable=SC2016 # the stub's own shell expands $1 to $4
  printf '%s\n' '#!/bin/sh' "d='${P}-gh'" '[ ! -f "$d/down" ] || exit 1' 'case "$1 $2 $3" in' \
    '  "pr list --head") f="$d/${4#story/}"; [ ! -f "$f" ] || cat "$f" ;;' \
    '  "pr list -R") cat "$d/merged.json" ;;' \
    '  *) exit 1 ;;' 'esac' > "${dir}/${name}/bin/gh"
  chmod +x "${dir}/${name}/bin/gh"
}

# section <name> — flow's model_fit section alone over scene <name>'s project, from its ## model_fit
# line on; flow's stderr goes to ${dir}/<name>/err.
section() {
  (cd "${dir}/$1/proj" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${dir}/$1/projects" \
    SWARM_DASH_NOW="${NOW}" SWARM_FLOW_SECTIONS=model_fit PATH="${dir}/$1/bin:${PATH}" \
    bash "${REPO}/bin/swarm.sh" flow --since 2026-10-01 2> "${dir}/$1/err") | awk '/^## / { f = $0 == "## model_fit" } f'
}
table() { sed '/^$/,$d'; }               # the main table, up to the first blank line
by_risk() { sed -n '/^by_risk\t/,/^$/p' | sed '/^$/d'; }   # the by_risk block, header included
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
scene rows
out="$(section rows)"
check "the five-story cell: every column, the escalation to fable under opus, rework from outcomes' column" \
  "$(table <<< "${out}" | grep $'^opus\thigh\tcode')" $'opus\thigh\tcode\t-\t<=300\tbin/\t5\t2.25\t75%\t1.2\t0.8\t2\t2\t420'
check "no cell for the fable build" "$(grep -c '^fable' <<< "${out}" || true)" 0
check "the two-story cell prints its count and no verdict" \
  "$(table <<< "${out}" | grep $'^sonnet\tmedium')" $'sonnet\tmedium\tdocs\t-\tnone\troot\t2\t-\t-\t-\t-\t-\t-\t-'
scene closed closed
check "a story closed unmerged on its first build counts against the first-attempt rate: 3 of 5" \
  "$(section closed | table | grep $'^opus\thigh\tcode' | cut -f9)" 60%
scene unknown gh-down
check "a cell whose merges gh could not read prints no first-attempt rate" \
  "$(section unknown | table | grep $'^opus\thigh\tcode' | cut -f9)" -
# by_risk: a row per model, effort, kind and risk over every size and area, through the same cell().
check "the by_risk block: its own header, one row per model, effort, kind and risk, the two-story row a count alone" \
  "$(by_risk <<< "${out}")" "$(printf '%s\n' \
  $'by_risk\teffort\tkind\trisk\tstories\tcost_per_merged_usd\tfirst_attempt_merge_rate\tmean_attempts\tfindings_per_pr\trework\tescaped\tstart_to_merge_min' \
  $'opus\thigh\tcode\t-\t5\t2.25\t75%\t1.2\t0.8\t2\t2\t420' $'sonnet\tmedium\tdocs\t-\t2\t-\t-\t-\t-\t-\t-\t-')"
check "the by_risk header is not the main table's (the line after ## model_fit)" \
  "$(by_risk <<< "${out}" | head -1 | cut -f1-4)/$(sed -n 2p <<< "${out}" | cut -f1-4)" $'by_risk\teffort\tkind\trisk/model\teffort\tkind\trisk'
# The five s stories as risk: high, s1 and s2 at 50 lines, the rest at 150: two cells under 5, so
# each prints its count alone, and one by_risk row of 5.
scene high high split
high="$(section high)"
check "five risk: high stories over two sizes: each cell a count alone" \
  "$(table <<< "${high}" | grep $'^opus\thigh\tcode')" "$(printf '%s\n' \
  $'opus\thigh\tcode\thigh\t<=100\tbin/\t2\t-\t-\t-\t-\t-\t-\t-' $'opus\thigh\tcode\thigh\t<=300\tbin/\t3\t-\t-\t-\t-\t-\t-\t-')"
check "five risk: high stories over two sizes: one by_risk row of 5, \$9.00 over 4 merged and 3 of 4 on the first attempt" \
  "$(by_risk <<< "${high}" | grep $'^opus\thigh\tcode\thigh\t')" $'opus\thigh\tcode\thigh\t5\t2.25\t75%\t1.2\t0.8\t2\t2\t420'
scene four high split no-s5
check "a by_risk row of 4 stories (s5 left out) prints its count alone" \
  "$(section four | by_risk | grep $'^opus\thigh\tcode\thigh\t')" \
  $'opus\thigh\tcode\thigh\t4\t-\t-\t-\t-\t-\t-\t-'
# Four neighbours of the risk: high group, each differing in one field: opus xhigh (five stories at $1.00,
# each merged on its one build in 60 minutes), risk medium, kind docs and model sonnet (one story each).
scene near high split near
check "groups that differ only in effort, risk, kind or model each get their own by_risk row; opus high code high keeps its figures" \
  "$(section near | by_risk | tail -n +2)" "$(printf '%s\n' \
  $'opus\thigh\tcode\thigh\t5\t2.25\t75%\t1.2\t0.8\t2\t2\t420' $'opus\thigh\tcode\tmedium\t1\t-\t-\t-\t-\t-\t-\t-' \
  $'opus\thigh\tdocs\thigh\t1\t-\t-\t-\t-\t-\t-\t-' $'opus\txhigh\tcode\thigh\t5\t1.00\t100%\t1.0\t0.0\t0\t0\t60' \
  $'sonnet\thigh\tcode\thigh\t1\t-\t-\t-\t-\t-\t-\t-' $'sonnet\tmedium\tdocs\t-\t2\t-\t-\t-\t-\t-\t-\t-')"
check "a subagent row for opus alone, as no other model's builds ran subagents: 0.50 of 2.50 is 20%" \
  "$(sed -n '/^subagents/,/^$/p' <<< "${out}")" $'subagents\teffort\tsubagent_cost_usd\tbuild_cost_usd\tsubagent_share\nopus\thigh\t0.50\t2.50\t20%'
# fixes <text>... — for each later PR's text, 1 when outcomes' rework column counts the PR it is about as
# fixed by it, 0 when not, and ? when the column says neither. Each text gets a pair of PRs of its own in
# one outcomes run: o/r#101 (#102, ...), a story's, merged on 2026-10-01, and #201 (#202, ...), merged a
# day later with the text, its #1 and pull/1 written as the first PR's number. BY is the later PRs' repo
# (default o/r); a story of its own there has outcomes list that repo's merged PRs. FILES is the JSON
# list of the files they changed (default none).
fixes() {
  local by="${BY:-o/r}" files="${FILES:-[]}" root p t n=0 list="" out
  root="$(mktemp -d "${dir}/fixes.XXXXXX")"; p="${root}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm" "${p}/docs/stories" "${root}/bin" "${root}/prs"
  : > "${p}/.claude/swarm/config"; git -C "${p}" init -q
  judged() { # <slug> <repo> <number> — a merged story: its file, its agents.tsv line and its PR
    printf '%s\n' '---' 'kind: code' 'status: ready' '---' > "${p}/docs/stories/$1.md"
    printf '2026-10-01\tcode\t%s\tclaude\topus\thigh\t-\n' "$1" >> "${p}/.swarm/agents.tsv"
    printf 'https://github.com/%s/pull/%s\tMERGED\t2026-10-01T00:00:00Z\t2026-10-01T00:00:00Z\t0\n' "$2" "$3" > "${root}/prs/$1"
  }
  for t in "$@"; do
    n=$((n + 1)); judged "f${n}" o/r "$((100 + n))"
    t="${t//\#1/#$((100 + n))}"; t="${t//pull\/1/pull/$((100 + n))}"; t="${t//$'\n'/\\n}"
    list="${list:+${list},}$(printf '{"url":"https://github.com/%s/pull/%s","mergedAt":"2026-10-02T00:00:00Z","title":"%s","body":"","files":%s}' \
      "${by}" "$((200 + n))" "${t}" "${files}")"
  done
  [[ "${by}" == o/r ]] || judged other "${by}" 999
  printf '[%s]\n' "${list}" > "${root}/merged.json"
  # shellcheck disable=SC2016 # the stub's own shell expands $1 to $4
  printf '%s\n' '#!/bin/sh' "d='${root}'" 'case "$1 $2 $3" in' \
    '  "pr list --head") cat "$d/prs/${4#story/}" ;;' '  "pr list -R") cat "$d/merged.json" ;;' \
    '  *) exit 1 ;;' 'esac' > "${root}/bin/gh"
  chmod +x "${root}/bin/gh"
  out="$(cd "${p}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${root}/projects" SWARM_DASH_NOW="${NOW}" \
    PATH="${root}/bin:${PATH}" bash "${REPO}/bin/swarm.sh" outcomes 2> "${root}/err")" || { echo "outcomes failed: $(cat "${root}/err")"; return; }
  awk -F'\t' -v n="${n}" '/^$/ { exit } NR == 1 { for (i = 1; i <= NF; i++) at[$i] = i; next }
    { v[$at["slug"]] = $at["rework"] }
    END { for (i = 1; i <= n; i++) printf "%s", (v["f" i] == "" ? "?" : v["f" i]) }' <<< "${out}"
}
check "a fix, rework of or regression from phrase fixes a PR, in a clause of its own" \
  "$(fixes 'Fix #1' $'Docs\nThis is a rework of #1.' "Regression from ${U}/1" 'Merge after #3. Fixes #1')" 1111
check "fixing, hotfix, bugfix and quickfix are fix verbs" \
  "$(fixes 'Fixing #1' 'Hotfix for #1' 'bugfix: #1 dropped rows' 'Quick-fix #1')" 1111
check "a negation elsewhere in the clause, or before another reference's fix verb, leaves the fix standing" \
  "$(fixes 'Fixes #1, which was not a regression' 'Fixes #1: retries did not fix the flake' "Fixes #1 and doesn't fix #4")" 111
check "a negation directly before the fix verb governing a reference cancels that reference alone" \
  "$(fixes "Fixes #4 and doesn't fix #1" 'Fixes #4, not yet fixing #1')" 00
check "a PR named on a Merge after, Depends on, Stacked on or Merged origin/main line, or with no fix phrase, is not fixed" \
  "$(fixes "Merge after the fix in ${U}/1" 'Depends on the fix in #1' $'Docs\n- Stacked on the fix in #1' 'Merged origin/main at abc, which fixed #1' 'Refactors #1')" 00000
check "a fix phrase in another clause, or a negated one, does not fix a PR" \
  "$(fixes 'Fixes review findings; merge after #1' 'Fix the typo. Stacked on #1' "Doesn't fix #1 yet" 'Not fixing #1 here')" 0000
check "a negation that describes the bug leaves the fix standing" \
  "$(fixes 'Fixes #1, where the guard was not applied' "Fixes #1: the parser didn't escape quotes")" 11
check "a release PR, which changes only plugin.json, fixes nothing" \
  "$(FILES='[{"path":".claude-plugin/plugin.json"}]' fixes 'Release: fixes #1')$(FILES='[{"path":"bin/x.sh"}]' fixes 'Fixes #1')" 01
check "a bare #N fixes a PR in its own repo alone; owner/repo#N one in another, with a left boundary" \
  "$(BY=b/two fixes 'Fix #1' 'Fix o/r#1' 'Fix foo/r#1')" 010
# A story merged on a PR no build of it named (story_merged true, no merged_at) adds no wait and no
# crash; s4's build with no session log has no cost, and is named, not counted as free: $8.00 over 4.
scene late late
check "a merged story with no merged_at adds no wait; a build with no cost is named" \
  "$(section late | table | grep $'^opus\thigh\tcode' | cut -f7,8,14)" $'5\t2.00 (1 not in the logs)\t540'

# Through swarm.sh flow: gone was planned at 400 lines in skills/ and templates/ (a tie, so skills/, the
# first named: any folder is an area), then deleted by a commit.
P="${dir}/repo"
mkdir -p "${P}/.swarm" "${P}/docs/stories" "${dir}/bin"
printf '#!/bin/sh\nexit 1\n' > "${dir}/bin/gh"
chmod +x "${dir}/bin/gh"
git -C "${P}" init -q
printf -- '---\nkind: code\nstatus: ready\nestimate_lines: 400\ntouches: [skills/x/SKILL.md, templates/a.md]\n---\n' > "${P}/docs/stories/gone.md"
git -C "${P}" add -A && git -C "${P}" -c user.name=t -c user.email=t@t commit -qm add
git -C "${P}" rm -q docs/stories/gone.md && git -C "${P}" -c user.name=t -c user.email=t@t commit -qm merged
mkdir -p "${P}/docs/stories"   # the board is still there, without the story
printf '%s\n' $'2026-10-02\tcode\tgone\tclaude\topus\thigh\t-' > "${P}/.swarm/agents.tsv"
out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${dir}/projects" PATH="${dir}/bin:${PATH}" \
  bash "${REPO}/bin/swarm.sh" flow 2>/dev/null | awk '/^## / { f = $0 == "## model_fit"; next } f')" || true
check "a story deleted in a git commit still lands in its class" \
  "$(sed -n 2p <<< "${out}")" $'opus\thigh\tcode\t-\t>300\tskills/\t1\t-\t-\t-\t-\t-\t-\t-'

[[ ${fails} -eq 0 ]] || { echo "${out}"; echo "${fails} failed"; exit 1; }
echo "all passed"
