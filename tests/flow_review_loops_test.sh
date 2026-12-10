#!/usr/bin/env bash
# flow_review_loops_test.sh — `swarm.sh flow`'s review_loops section against fixture events.tsv,
# findings.tsv and agents.tsv. s-loop starts on opus: three rounds of findings (10, 20 and 30 minutes
# from each review agent's start to its tell), the third a findings-3 step-up to fable in place of the
# tell, then a fourth round on fable that fixes nothing, handed over and merged: pass. Its PR comes
# from its review line. s-held has two rounds on opus, a step-up that failed in the second, then an
# escalated line: held-for-lead; its PR comes from its outcomes row. s-retry steps up sonnet -> opus
# before any review, restarts its review agent (the round times from the restart), then is built again
# by an escalate build on fable on 10-02 (its escalate line, then its story line) with its own PR: two
# loops, the second its rung's agents.tsv line after the opus one. s-part's findings tell finds its
# step-up failed partway: the round closes with a failed findings step-up. s-rb's findings step-up fails
# partway, is resumed (on the same round), and its lead holds it; an escalate build then passes on its
# own PR. Its first build's PR comes from that build's outcomes row (one row per agents.tsv line). s-two
# is built twice, and epic e6's reviews hand over each build's PR: both pass.
# Epic e4's review hands over s-epic's PR (from its outcomes row) with another: s-epic passes. A review
# hand-over alone is no merge: pass and merged-after-fixes need a merge line or the PR merged in outcomes,
# so s-retry's P3, handed over and never merged, and s-two's P7, closed, are open. s-same is built twice
# on one PR: each finding goes to the build whose rounds hold its round. s-nopr's rebuild has no PR
# yet: it takes none of its first build's findings. s-ref's step-up is refused before it changed
# anything: no failed step-up. s-nor only steps up, with no review: a row with no round and no end
# state. s-esc's escalate build starts late on 10-04 and is reviewed on 10-05: its start line puts it in
# a 10-04 window. Rounds count per PR: s-same's second build's review is its PR's round 2. s-agent's
# conductor-started builder (an agent line) is a build on sonnet, its own agents.tsv line, so the escalate
# build after it runs on fable with its own outcomes row's PR. s-mm merges, then is built again: the
# rebuild is its own loop. s-retry's fable round fixes one: the top rung's share. The totals count the
# findings declined deferred, those an escaped row on the same PR later repeats, and the PRs with four or
# more rounds, in fixtures of their own. TZ is UTC.
# Each fixture is a project that `swarm.sh flow` runs over with SWARM_FLOW_SECTIONS=review_loops. flow
# makes the section's rows itself, from outcomes over agents.tsv's builder lines, one row per line: a
# story file gives a row its epic:, and a gh stub first on PATH answers outcomes' `pr list --head
# story/<slug>` from prs/<head with / as _>, its `url<TAB>state<TAB>mergedAt` lines, newest first; any
# other call fails, as gh does with no network. Where a story has several PRs, each build's session log
# names its own, as outcomes reads it. A story the stub has no PR for gets rows with no PR. The main
# project's config sets escalate_ladder, which flow hands to the section.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
export TZ=UTC

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export SWARM_GH_CACHE=""   # every run reads the stub afresh, and writes no cache
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
mkdir -p "${dir}/bin" "${dir}/prs" "${dir}/projects/p"
# shellcheck disable=SC2016 # the stub's own shell expands these
printf '#!/bin/sh\n[ "$1 $2 $3" = "pr list --head" ] || exit 1\ncat "%s/prs/$(echo "$4" | tr / _)" 2>/dev/null\nexit 0\n' "${dir}" > "${dir}/bin/gh"
chmod +x "${dir}/bin/gh"
project() { # <dir> — a git repo with .swarm/ and docs/stories/, a project swarm.sh runs in
  mkdir -p "$1/.swarm" "$1/docs/stories"
  git -C "$1" init -q
}
prs() { # <slug> <url> <state> [<url> <state>...] — gh's PRs of story/<slug>, newest first
  local slug="$1"; shift
  : > "${dir}/prs/story_${slug}"
  while [[ $# -gt 0 ]]; do printf '%s\t%s\t\n' "$1" "$2" >> "${dir}/prs/story_${slug}"; shift 2; done
}
slog() { # <session> [<url>...] — a builder's session log, naming each PR given
  local s="$1" u; shift
  { printf '{"type":"user","timestamp":"2026-10-01T00:00:00Z"}\n'
    for u in "$@"; do printf '{"type":"user","message":{"content":"%s\\n"}}\n' "${u}"; done; } > "${dir}/projects/p/${s}.jsonl"
}
flow_of() { # <project> [flow argument...] — swarm.sh flow's review_loops section there, gh the stub
  local p="$1"; shift
  (cd "${p}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${dir}/projects" PATH="${dir}/bin:${PATH}" \
    SWARM_FLOW_SECTIONS=review_loops bash "${ROOT}/bin/swarm.sh" flow "$@") | grep -v '^## review_loops$'
}
M="${dir}/main"
project "${M}"
S="${M}/.swarm"
mkdir -p "${M}/.claude/swarm"
echo "escalate_ladder = sonnet,opus,fable" > "${M}/.claude/swarm/config"
P1=https://github.com/o/r/pull/1 P2=https://github.com/o/r/pull/2 P3=https://github.com/o/r/pull/3 P4=https://github.com/o/r/pull/4 P5=https://github.com/o/r/pull/5 P6=https://github.com/o/r/pull/6 P7=https://github.com/o/r/pull/7 P8=https://github.com/o/r/pull/8 P10=https://github.com/o/r/pull/10 P11=https://github.com/o/r/pull/11 P12=https://github.com/o/r/pull/12 P13=https://github.com/o/r/pull/13 P14=https://github.com/o/r/pull/14 P15=https://github.com/o/r/pull/15
printf '%s\n' $'2026-10-01\tcode\ts-loop\tclaude\topus\txhigh\ta1' $'2026-10-01\treview\treview-s-loop\tclaude\topus\thigh\ta2' \
  $'2026-10-01\tescalate\ts-loop\tclaude\tfable\txhigh\ta3' $'2026-10-01\tcode-risky\ts-held\tclaude\topus\txhigh\ta4' \
  $'2026-10-01\tcode\ts-retry\tclaude\tsonnet\thigh\ta5' $'2026-10-01\tescalate\ts-retry\tclaude\topus\txhigh\ta6' \
  $'2026-10-02\tescalate\ts-retry\tclaude\tfable\txhigh\ta7' $'2026-10-01\tcode\ts-epic\tclaude\topus\thigh\ta8' \
  $'2026-10-01\tcode\ts-part\tclaude\topus\thigh\ta9' $'2026-10-01\tcode\ts-rb\tclaude\topus\thigh\tb1' \
  $'2026-10-01\tescalate\ts-rb\tclaude\tfable\txhigh\tb2' $'2026-10-01\tescalate\ts-rb\tclaude\tfable\txhigh\tb3' \
  $'2026-10-01\tcode\ts-two\tclaude\topus\thigh\tc1' $'2026-10-01\tcode\ts-two\tclaude\topus\thigh\tc2' \
  $'2026-10-01\tcode\ts-same\tclaude\topus\thigh\td1' $'2026-10-02\tcode\ts-same\tclaude\topus\thigh\td2' \
  $'2026-10-01\tcode\ts-nopr\tclaude\topus\thigh\te1' $'2026-10-02\tcode\ts-nopr\tclaude\topus\thigh\te2' \
  $'2026-10-01\tcode\ts-ref\tclaude\topus\thigh\tf1' $'2026-10-01\tcode\ts-nor\tclaude\tsonnet\thigh\tg1' \
  $'2026-10-01\tescalate\ts-nor\tclaude\topus\txhigh\tg2' $'2026-10-01\tcode\ts-esc\tclaude\topus\thigh\th1' \
  $'2026-10-04\tescalate\ts-esc\tclaude\tfable\txhigh\th2' $'2026-10-01\tcode\ts-agent\tclaude\topus\thigh\ti1' \
  $'2026-10-01\tcode-sonnet\ts-agent\tclaude\tsonnet\thigh\ti2' $'2026-10-01\tescalate\ts-agent\tclaude\tfable\txhigh\ti3' \
  $'2026-10-01\tcode\ts-mm\tclaude\topus\thigh\tj1' $'2026-10-01\tcode\ts-mm\tclaude\topus\thigh\tj2' > "${S}/agents.tsv"
ev() { printf '%sT%s:00Z\t%s\t%s\t-\t%s\n' "${DAY:-2026-10-01}" "$1" "$2" "$3" "$4" >> "${S}/events.tsv"; }
ev 10:00 story s-loop ok
ev 11:00 review-agent s-loop ok
ev 11:10 tell:findings s-loop ok
ev 12:00 review-agent s-loop ok
ev 12:20 tell:findings s-loop ok
ev 13:00 review-agent s-loop ok
ev 13:30 escalate s-loop "ok (findings-3: opus -> fable)"
ev 13:30 tell:findings s-loop "tell: s-loop was not told: these were findings round 3 of its build, so it was stepped up"
ev 15:00 review-agent s-loop ok
ev 15:15 review s-loop "ok (${P1})"
ev 15:16 merge s-loop ok
ev 10:00 review-agent s-held ok
ev 10:05 tell:findings s-held ok
ev 11:00 review-agent s-held ok
ev 11:20 tell:findings s-held ok
ev 11:30 step-up:resume s-held "step-up: s-held's opus builder is closed, but the fable builder did not start (see above)"
ev 12:00 escalated s-held "ok (attempts 2, 1 PRs)"
ev 09:00 story s-retry ok
ev 09:30 escalate s-retry "ok (no-pr: sonnet -> opus)"
ev 10:00 review-agent s-retry ok
ev 10:30 review-agent s-retry ok
ev 10:40 tell:findings s-retry ok
DAY=2026-10-02 ev 11:00 escalate s-retry "ok (attempt 2)"
DAY=2026-10-02 ev 11:00 story s-retry ok
DAY=2026-10-02 ev 12:00 review-agent s-retry ok
DAY=2026-10-02 ev 12:05 review s-retry "ok (${P3})"
ev 14:00 review-agent s-part ok
ev 14:10 tell:findings s-part "tell: s-part was not told: its step-up failed partway, after its builder was closed; list it for the lead"
ev 16:00 story s-rb ok
ev 16:10 review-agent s-rb ok
ev 16:20 tell:findings s-rb "tell: s-rb was not told: its step-up failed partway, after its builder was closed; list it for the lead"
ev 16:30 escalate s-rb "ok (findings-3: opus -> fable)"
ev 16:40 escalated s-rb "ok (attempts 1, 1 PRs)"
ev 17:00 escalate s-rb "ok (attempt 2)"
ev 17:00 story s-rb ok
ev 17:10 review-agent s-rb ok
ev 17:20 review s-rb "ok (${P6})"
ev 18:00 story s-two ok
ev 18:10 review-agent s-two ok
ev 18:30 review e6 "ok (${P7})"
ev 19:00 story s-two ok
ev 19:10 review-agent s-two ok
ev 19:15 review e6 "ok (${P8})"
ev 13:00 review-agent s-epic ok
ev 13:20 review e4 "ok (${P4} https://github.com/o/r/pull/9)"
ev 08:00 story s-same ok
ev 08:10 review-agent s-same ok
ev 08:20 tell:findings s-same ok
DAY=2026-10-02 ev 08:00 story s-same ok
DAY=2026-10-02 ev 08:10 review-agent s-same ok
DAY=2026-10-02 ev 08:30 tell:findings s-same ok
ev 09:00 story s-nopr ok
ev 09:10 review-agent s-nopr ok
ev 09:15 tell:findings s-nopr ok
DAY=2026-10-02 ev 09:00 story s-nopr ok
DAY=2026-10-02 ev 09:10 review-agent s-nopr ok
ev 20:00 step-up s-ref "step-up: escalate_ladder is empty (off), so there is no next model; nothing was closed"
ev 20:10 review-agent s-ref ok
ev 20:20 tell:findings s-ref ok
ev 21:00 escalate s-nor "ok (no-pr: sonnet -> opus)"
ev 06:00 story s-esc ok
ev 06:10 review-agent s-esc ok
ev 06:20 tell:findings s-esc ok
DAY=2026-10-04 ev 23:50 escalate s-esc "ok (attempt 2)"
DAY=2026-10-04 ev 23:50 story s-esc ok
DAY=2026-10-05 ev 00:10 review-agent s-esc ok
DAY=2026-10-05 ev 00:20 tell:findings s-esc ok
ev 05:00 story s-agent ok
ev 05:10 review-agent s-agent ok
ev 05:20 tell:findings s-agent ok
ev 05:30 agent s-agent ok
ev 05:40 review-agent s-agent ok
ev 05:50 tell:findings s-agent ok
ev 06:00 escalate s-agent "ok (attempt 2)"
ev 06:00 story s-agent ok
ev 06:10 review-agent s-agent ok
ev 06:20 merge s-agent ok
ev 03:00 story s-mm ok
ev 03:10 review-agent s-mm ok
ev 03:20 merge s-mm ok
ev 04:00 story s-mm ok
ev 04:10 review-agent s-mm ok
ev 04:20 tell:findings s-mm ok
f() { printf '%s\tbug\t%s\tx\t%s\tcodex\t%s\t%s\n' "${DAY:-2026-10-01}" "$1" "$2" "$3" "$4" >> "${S}/findings.tsv"; }
f "${P1}" fixed "" 1; f "${P1}" fixed "" 1; f "${P1}" declined nit 1
f "${P1}" fixed "" 2
f "${P1}" fixed "" 3; f "${P1}" declined nit 3; f "${P1}" declined wrong 3
f "${P2}" fixed "" 1; f "${P2}" fixed "" 2
f "${P5}" fixed "" 1; f "${P5}" fixed "" 1
f "${P10}" fixed "" 1; DAY=2026-10-02 f "${P10}" fixed "" 2; DAY=2026-10-02 f "${P10}" declined nit 2
f "${P3}" fixed "" 1
f "${P11}" fixed "" 1; DAY=2026-10-02 f "${P11}" declined nit 1
# The outcomes rows: each story's epic, gh's PRs, and a session log per build where a story has two PRs
# (s-nopr's rebuild's names none, so it has no PR yet). The stories not named here have no epic, and
# gh has no PR for them.
for spec in s-loop:e1 s-held:e2 s-epic:e4 s-rb:e5 s-two:e6 s-same:e7 s-nopr:e8 s-agent:e9 s-mm:e10; do
  printf -- '---\nkind: code\nstatus: ready\nepic: %s\n---\n' "${spec#*:}" > "${M}/docs/stories/${spec%%:*}.md"
done
prs s-held "${P2}" OPEN; prs s-epic "${P4}" MERGED; prs s-rb "${P6}" MERGED "${P5}" OPEN; prs s-two "${P8}" MERGED "${P7}" CLOSED
prs s-same "${P10}" OPEN; prs s-nopr "${P11}" OPEN; prs s-agent "${P13}" MERGED "${P12}" OPEN; prs s-mm "${P15}" OPEN "${P14}" MERGED
slog b1 "${P5}"; slog b2 "${P5}"; slog b3 "${P6}"; slog c1 "${P7}"; slog c2 "${P8}"; slog e2
slog i1 "${P12}"; slog i2 "${P12}"; slog i3 "${P13}"; slog j1 "${P14}"; slog j2 "${P15}"

loops() { # [since [epic [until]]] — the review_loops section of swarm.sh flow over the main project
  local a=()
  [[ -z "${1:-}" ]] || a+=(--since "$1")
  [[ -z "${2:-}" ]] || a+=(--epic "$2")
  [[ -z "${3:-}" ]] || a+=(--until "$3")
  flow_of "${M}" ${a[@]+"${a[@]}"}
}
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
out="$(loops)"
check "each round's model, minutes, fixed and declined, and the step-up on the round that took it" "$(grep $'^s-loop\t' <<< "${out}" | head -4)" \
  "$(printf '%s\n' $'s-loop\t'"${P1}"$'\t1\topus\t10\t2\t1\t-' $'s-loop\t'"${P1}"$'\t2\topus\t20\t1\t0\t-' \
    $'s-loop\t'"${P1}"$'\t3\topus\t30\t1\t2\tfindings-3: opus -> fable ok' $'s-loop\t'"${P1}"$'\t4\tfable\t15\t0\t0\t-')"
check "a failed step-up shows on its round, and its PR comes from the outcomes row" "$(grep $'^s-held\t' <<< "${out}" | head -2)" \
  "$(printf '%s\n' $'s-held\t'"${P2}"$'\t1\topus\t5\t1\t0\t-' $'s-held\t'"${P2}"$'\t2\topus\t20\t1\t0\t?: opus -> fable failed')"
row() { awk -F'\t' -v s="$1" '$1 == s && NF == 8' <<< "${2:-${out}}"; }   # <slug> [output] — its round rows
end() { sed -n '/^story\tpr\trounds\tend$/,/^$/p' <<< "$1" | grep $'^'"$2"$'\t'; }
check "end states: pass or merged-after-fixes once merged (a merge line, or merged in outcomes); held-for-lead after an escalated line; else open" \
  "$(end "${out}" 's-[a-z]*')" "$(printf '%s\t%s\t%s\t%s\n' s-agent "${P12}" 1 open s-agent "${P12}" 2 open s-agent "${P13}" 1 pass s-epic "${P4}" 1 pass s-esc - 1 open s-esc - 1 open s-held "${P2}" 2 held-for-lead \
    s-loop "${P1}" 4 pass s-mm "${P14}" 1 pass s-mm "${P15}" 1 open s-nopr "${P11}" 1 open s-nopr - 1 open s-part - 1 open s-rb "${P5}" 1 held-for-lead s-rb "${P6}" 1 pass \
    s-ref - 1 open s-retry - 1 open s-retry "${P3}" 1 open s-same "${P10}" 1 open s-same "${P10}" 2 open s-two "${P7}" 1 open s-two "${P8}" 1 pass)"
check "a step-up before review shows on round 1; a restarted review agent times the round from the restart; an escalate build is its own loop, on its model, with its own PR" \
  "$(row s-retry)" "$(printf '%s\n' $'s-retry\t-\t1\topus\t10\t0\t0\tno-pr: sonnet -> opus ok before review' $'s-retry\t'"${P3}"$'\t1\tfable\t5\t1\t0\t-')"
check "a tell whose step-up failed partway closes its round, with a failed findings step-up" "$(row s-part)" \
  $'s-part\t-\t1\topus\t10\t0\t0\tfindings: ? -> ? failed'
check "a resumed findings step-up stays on its round; each build is its own loop, held or not, with its own outcomes row's PR" \
  "$(row s-rb)" "$(printf '%s\n' $'s-rb\t'"${P5}"$'\t1\topus\t10\t2\t0\tfindings: ? -> ? failed, findings-3: opus -> fable ok' $'s-rb\t'"${P6}"$'\t1\tfable\t10\t0\t0\t-')"
check "the window keeps a story's builds with a loop line in it" "$(end "$(loops 2026-10-02)" s-retry)" $'s-retry\t'"${P3}"$'\t1\topen'
check "an escalate build's start line puts its loop in the window" "$(row s-esc "$(loops 2026-10-04 "" 2026-10-04)")" $'s-esc\t-\t1\tfable\t10\t0\t0\t-'
check "an epic's review of an earlier build's PR closes that build's round" "$(row s-two)" \
  "$(printf '%s\n' $'s-two\t'"${P7}"$'\t1\topus\t20\t0\t0\t-' $'s-two\t'"${P8}"$'\t1\topus\t5\t0\t0\t-')"
check "an epic's review closes the round of each story whose PR it names" "$(row s-epic)" $'s-epic\t'"${P4}"$'\t1\topus\t20\t0\t0\t-'
check "rounds count per PR: a second build on a PR starts after the first's rounds, and takes the findings of its own" "$(row s-same)" \
  "$(printf '%s\n' $'s-same\t'"${P10}"$'\t1\topus\t10\t1\t0\t-' $'s-same\t'"${P10}"$'\t2\topus\t20\t1\t1\t-')"
check "an agent line starts a build on its own agents.tsv line, and the builds after it take theirs" "$(row s-agent)" \
  "$(printf '%s\n' $'s-agent\t'"${P12}"$'\t1\topus\t10\t0\t0\t-' $'s-agent\t'"${P12}"$'\t2\tsonnet\t10\t0\t0\t-' $'s-agent\t'"${P13}"$'\t1\tfable\t10\t0\t0\t-')"
check "a merge ends only its loop: a later build of the story is its own loop" "$(row s-mm)" \
  "$(printf '%s\n' $'s-mm\t'"${P14}"$'\t1\topus\t10\t0\t0\t-' $'s-mm\t'"${P15}"$'\t1\topus\t10\t0\t0\t-')"
check "a rebuild with no PR yet takes none of its first build's findings" "$(row s-nopr)" \
  "$(printf '%s\n' $'s-nopr\t'"${P11}"$'\t1\topus\t5\t1\t1\t-' $'s-nopr\t-\t1\topus\t-\t0\t0\t-')"
check "a step-up refused before it changed anything is no step-up" "$(row s-ref)" $'s-ref\t-\t1\topus\t10\t0\t0\t-'
check "a loop with no round shows its step-ups on a row with no round, and no end state" "$(row s-nor)|$(end "${out}" s-nor)" \
  $'s-nor\t-\t-\topus\t-\t0\t0\tno-pr: sonnet -> opus ok before review|'
# 14 PRs (each once, loops with no PR left out): rounds 1 (ten), 2 (three) and 4; round 3 on: 30 + 15
# minutes; 12 fixes: 8, 3 and 1 by round, one on fable (s-retry's); 6 fixes over 4 rounds up to a step-up (s-loop's rounds 1-3,
# s-rb's round 1), none over the 2 after (s-loop's round 4, s-retry's first build's round); s-held's,
# s-part's and s-rb's failed step-ups, s-ref's refused one not among them; no finding declined deferred,
# so deferred_proved_real is -; one PR of 14 (s-loop's) with four rounds.
check "the totals match the fixtures" "$(tail -2 <<< "${out}")" \
  "$(printf '%s\n' $'prs\trounds_median\trounds_p90\tmin_round3_on\tfixes\tround1\tround2\tround3_on\ttop_rung\tstepped_up\tfixes_per_round_before\tfixes_per_round_after\tfailed_step_ups\tdeferred\tdeferred_proved_real\tprs_4plus_rounds' \
    $'14\t1\t2\t45\t12\t67%\t25%\t8%\t8%\t3\t1.5\t0\t3\t0\t-\t7% (1 of 14)')"
check "prs, rounds_median and rounds_p90 count each PR once, and no loop with no PR" "$(tail -1 <<< "${out}" | cut -f1-3)" $'14\t1\t2'
check "a fixed finding on a top-rung round gives top_rung its share" "$(tail -1 <<< "${out}" | cut -f9)" "8%"
check "--epic keeps that epic's stories" "$(loops "" e2 | cut -f1 | sort -u | tr '\n' ' ')" " 1 prs s-held story "
check "--since past the loops leaves them out, in one line" "$(loops 2026-10-06)" "no review loop in the window"

# decline-only cases, in logs of their own so the totals above keep their fixtures: s-dec's builder
# declined round 1's findings and pushed nothing, so its review --head wrote a decline-only line, and
# the review and merge after it close no round 2; s-nodec has the same lines without it; s-sent's
# findings tell failed after herdr sent it (review_rounds counts it as a round, this reader does not), so
# its round is still open when its decline-only line comes, and that line closes it; s-dec2's round 2
# findings went that way too, after a review-agent:next this reader skips, so its decline-only line
# names round 2 and the build gets a second round with no minutes. s-restart's builder was restarted (an
# agent line, no story line), which starts a loop while review_rounds counts on, so its decline-only line
# names round 2 for the loop's one round. s-pad's first loop gets a round from its decline-only line, and
# the build after it on the same PR starts its rounds past that one. s-open's first loop ends with its
# round still open (its tell failed after herdr sent it) when the restart comes: that round counts
# toward the next loop's base too, so its decline-only line naming round 2 adds none.
project "${dir}/decline"; D="${dir}/decline/.swarm"; : > "${D}/findings.tsv"
printf '%s\n' $'2026-10-01\tcode\ts-dec\tclaude\topus\thigh\tk1' $'2026-10-01\tcode\ts-nodec\tclaude\topus\thigh\tk2' \
  $'2026-10-01\tcode\ts-sent\tclaude\topus\thigh\tk3' $'2026-10-01\tcode\ts-dec2\tclaude\topus\thigh\tk4' \
  $'2026-10-01\tcode\ts-restart\tclaude\topus\thigh\tk5' $'2026-10-01\tcode\ts-restart\tclaude\topus\thigh\tk6' \
  $'2026-10-01\tcode\ts-pad\tclaude\topus\thigh\tk7' $'2026-10-01\tcode\ts-pad\tclaude\topus\thigh\tk8' \
  $'2026-10-01\tcode\ts-open\tclaude\topus\thigh\tk9' $'2026-10-01\tcode\ts-open\tclaude\topus\thigh\tk10' > "${D}/agents.tsv"
P21=https://github.com/o/r/pull/21 P22=https://github.com/o/r/pull/22 P23=https://github.com/o/r/pull/23 P24=https://github.com/o/r/pull/24
P25=https://github.com/o/r/pull/25 P26=https://github.com/o/r/pull/26 P27=https://github.com/o/r/pull/27
sent='may or may not have the brief: herdr sent it the brief, but no turn started; the findings count as delivered, a findings round of its build, so do not send them again'
dev() { printf '2026-10-01T07:%s:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" "$4" >> "${D}/events.tsv"; }
for s in s-dec s-nodec s-sent s-dec2; do
  case "${s}" in s-dec) dpr="${P21}" ;; s-nodec) dpr="${P22}" ;; s-sent) dpr="${P23}" ;; *) dpr="${P24}" ;; esac
  dev 00 story "${s}" ok; dev 10 review-agent "${s}" ok
  if [[ "${s}" == s-sent ]]; then dev 20 tell:findings "${s}" "${sent}"; else dev 20 tell:findings "${s}" ok; fi
  if [[ "${s}" == s-dec2 ]]; then dev 22 review-agent:next "${s}" "ok (round 2)"; dev 25 tell:findings "${s}" "${sent}"; fi
  case "${s}" in s-nodec) ;; s-dec2) dev 30 decline-only "${s}" "ok (round 2)" ;; *) dev 30 decline-only "${s}" "ok (round 1)" ;; esac
  dev 30 review "${s}" "ok (${dpr})"; dev 31 merge "${s}" ok
done
dev 00 story s-restart ok; dev 10 review-agent s-restart ok; dev 20 tell:findings s-restart ok
dev 40 agent s-restart ok; dev 41 review-agent s-restart ok; dev 45 tell:findings s-restart "${sent}"
dev 50 decline-only s-restart "ok (round 2)"; dev 50 review s-restart "ok (${P25})"; dev 51 merge s-restart ok
dev 00 story s-pad ok; dev 10 review-agent s-pad ok; dev 20 tell:findings s-pad ok
dev 22 review-agent:next s-pad "ok (round 2)"; dev 25 tell:findings s-pad "${sent}"
dev 30 decline-only s-pad "ok (round 2)"; dev 30 review s-pad "ok (${P26})"
dev 40 agent s-pad ok; dev 41 review-agent s-pad ok; dev 45 tell:findings s-pad ok; dev 50 review s-pad "ok (${P26})"; dev 51 merge s-pad ok
dev 00 story s-open ok; dev 10 review-agent s-open ok; dev 20 tell:findings s-open "${sent}"
dev 40 agent s-open ok; dev 41 review-agent s-open ok; dev 45 tell:findings s-open ok
dev 50 decline-only s-open "ok (round 2)"; dev 50 review s-open "ok (${P27})"; dev 51 merge s-open ok
# s-restart's and s-open's first loops have no review line, so their PRs come from their outcomes rows, one per
# builder line: gh's one PR of each story, on both its rows.
prs s-restart "${P25}" OPEN; prs s-open "${P27}" OPEN
dout="$(flow_of "${dir}/decline")"
check "decline-only cases: a review after a decline-only line closes no round, and the loop ends decline-only" \
  "$(row s-dec "${dout}")|$(end "${dout}" s-dec)" $'s-dec\t'"${P21}"$'\t1\topus\t10\t0\t0\t-|s-dec\t'"${P21}"$'\t1\tdecline-only'
check "decline-only cases: the same lines with no decline-only line close round 2 and end pass" \
  "$(end "${dout}" s-nodec)" $'s-nodec\t'"${P22}"$'\t2\tpass'
check "decline-only cases: a decline-only line closes a round still open (its tell failed after herdr sent it), and the loop ends decline-only" \
  "$(row s-sent "${dout}")|$(end "${dout}" s-sent)" $'s-sent\t'"${P23}"$'\t1\topus\t20\t0\t0\t-|s-sent\t'"${P23}"$'\t1\tdecline-only'
check "decline-only cases: a decline-only line naming round 2 after a round this reader did not see gives the build two rounds, the second with no minutes, and end decline-only" \
  "$(row s-dec2 "${dout}")|$(end "${dout}" s-dec2)" $'s-dec2\t'"${P24}"$'\t1\topus\t10\t0\t0\t-\ns-dec2\t'"${P24}"$'\t2\topus\t-\t0\t0\t-|s-dec2\t'"${P24}"$'\t2\tdecline-only'
check "decline-only cases: a restarted builder's loop takes the line's round less the rounds before it since the story line, so round 2 is its one round, not a third" \
  "$(row s-restart "${dout}")|$(end "${dout}" s-restart | tr '\n' ' ')" $'s-restart\t'"${P25}"$'\t1\topus\t10\t0\t0\t-\ns-restart\t'"${P25}"$'\t2\topus\t9\t0\t0\t-|'$'s-restart\t'"${P25}"$'\t1\topen s-restart\t'"${P25}"$'\t2\tdecline-only '
check "decline-only cases: a round still open when a restart starts the next loop counts toward that loop's base, so its decline-only line naming round 2 adds none" \
  "$(row s-open "${dout}" | cut -f3,5 | tr '\n' ' ')|$(end "${dout}" s-open | tr '\n' ' ')" $'1\t- 2\t4 |s-open\t'"${P27}"$'\t1\topen s-open\t'"${P27}"$'\t2\tdecline-only '
check "decline-only cases: the round a decline-only line adds counts in the offset of the next build on the PR" \
  "$(row s-pad "${dout}" | cut -f3,5 | tr '\n' ' ')|$(end "${dout}" s-pad | tr '\n' ' ')" $'1\t10 2\t- 3\t4 4\t- |s-pad\t'"${P26}"$'\t2\topen s-pad\t'"${P26}"$'\t4\tpass '

# verdict cases, in logs of their own: review lines that carry round= and verdict= in their tails, and
# review-finished lines. A held verdict ends the loop held-for-lead until its PR merges; a decline-only one
# ends it decline-only once merged; a pass goes by the lines, so open stays open and fixes still show.
# s-vheld's only end signal is a review-finished verdict=held line (a top-rung hold writes no escalated
# line): held-for-lead, where s-vnone, the same lines without it, is open. s-vpass and s-vdec end on a pass
# and a decline-only, every round-end line with its tail, and count their rounds as untailed lines do.
# s-vagain was held, then a review agent started again: that round is open, so its verdict no longer
# stands. s-vopen passed and is not merged: open. s-vfix passed and merged after its round 1 fixed a
# finding: merged-after-fixes. s-vheldm was held, then merged with no review since: pass.
project "${dir}/verdict"; V="${dir}/verdict/.swarm"; : > "${V}/findings.tsv"
printf '%s\n' $'2026-10-01\tcode\ts-vheld\tclaude\topus\thigh\tv1' $'2026-10-01\tcode\ts-vnone\tclaude\topus\thigh\tv2' \
  $'2026-10-01\tcode\ts-vpass\tclaude\topus\thigh\tv3' $'2026-10-01\tcode\ts-vdec\tclaude\topus\thigh\tv4' \
  $'2026-10-01\tcode\ts-vagain\tclaude\topus\thigh\tv5' $'2026-10-01\tcode\ts-vopen\tclaude\topus\thigh\tv6' \
  $'2026-10-01\tcode\ts-vfix\tclaude\topus\thigh\tv7' $'2026-10-01\tcode\ts-vheldm\tclaude\topus\thigh\tv8' > "${V}/agents.tsv"
P31=https://github.com/o/r/pull/31 P32=https://github.com/o/r/pull/32
P34=https://github.com/o/r/pull/34 P35=https://github.com/o/r/pull/35
printf '2026-10-01\tbug\t%s\tx\tfixed\tcodex\t\t1\n' "${P35}" >> "${V}/findings.tsv"
vev() { printf '2026-10-01T08:%s:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" "$4" >> "${V}/events.tsv"; }
for s in s-vheld s-vnone; do
  vev 00 story "${s}" ok; vev 10 review-agent "${s}" "ok ~~ round=1"
  vev 20 tell:findings "${s}" "ok ~~ round=1 verdict=findings"; vev 22 review-agent:next "${s}" "ok (round 2) ~~ round=2"
  vev 30 held "${s}" "ok (top-rung: findings round 2 on opus)"
  [[ "${s}" == s-vnone ]] || vev 30 review-finished "${s}" "ok ~~ round=2 verdict=held"
done
vev 00 story s-vpass ok; vev 10 review-agent s-vpass "ok ~~ round=1"; vev 20 tell:findings s-vpass "ok ~~ round=1 verdict=findings"
vev 22 review-agent:next s-vpass "ok (round 2) ~~ round=2"; vev 30 review-finished s-vpass "ok ~~ round=2 verdict=pass"
vev 30 review s-vpass "ok (${P31}) ~~ round=2 verdict=pass"; vev 31 merge s-vpass ok
vev 00 story s-vdec ok; vev 10 review-agent s-vdec "ok ~~ round=1"; vev 20 tell:findings s-vdec "ok ~~ round=1 verdict=findings"
vev 30 decline-only s-vdec "ok (round 1) ~~ round=1 verdict=decline-only"; vev 30 review-finished s-vdec "ok ~~ round=1 verdict=decline-only"
vev 30 review s-vdec "ok (${P32}) ~~ round=1 verdict=decline-only"; vev 31 merge s-vdec ok
vev 00 story s-vagain ok; vev 10 review-agent s-vagain "ok ~~ round=1"; vev 20 tell:findings s-vagain "ok ~~ round=1 verdict=findings"
vev 25 held s-vagain "ok (top-rung: findings round 2 on opus)"; vev 25 review-finished s-vagain "ok ~~ round=2 verdict=held"
vev 40 review-agent s-vagain "ok ~~ round=2"
vev 00 story s-vopen ok; vev 10 review-agent s-vopen "ok ~~ round=1"; vev 20 review-finished s-vopen "ok ~~ round=1 verdict=pass"
vev 20 review s-vopen "ok (${P34}) ~~ round=1 verdict=pass"
vev 00 story s-vfix ok; vev 10 review-agent s-vfix "ok ~~ round=1"; vev 20 review-finished s-vfix "ok ~~ round=1 verdict=pass"
vev 20 review s-vfix "ok (${P35}) ~~ round=1 verdict=pass"; vev 21 merge s-vfix ok
vev 00 story s-vheldm ok; vev 10 review-agent s-vheldm "ok ~~ round=1"; vev 20 tell:findings s-vheldm "ok ~~ round=1 verdict=findings"
vev 25 held s-vheldm "ok (top-rung: findings round 2 on opus)"; vev 25 review-finished s-vheldm "ok ~~ round=2 verdict=held"
vev 40 merge s-vheldm ok
vout="$(flow_of "${dir}/verdict")"   # gh has no PR for its stories, so their rows have none
check "verdict cases: a loop whose only end signal is a review-finished verdict=held line ends held-for-lead" \
  "$(end "${vout}" s-vheld)" $'s-vheld\t-\t1\theld-for-lead'
check "verdict cases: the same lines with no review-finished line end as before, open" "$(end "${vout}" s-vnone)" $'s-vnone\t-\t1\topen'
check "verdict cases: tailed findings, review and merge lines count two rounds and end pass" \
  "$(row s-vpass "${vout}" | cut -f3,5 | tr '\n' ' ')|$(end "${vout}" s-vpass)" $'1\t10 2\t- |s-vpass\t'"${P31}"$'\t2\tpass'
check "verdict cases: a tailed decline-only line closes no round 2, and the loop ends decline-only" \
  "$(row s-vdec "${vout}" | cut -f3,5 | tr '\n' ' ')|$(end "${vout}" s-vdec)" $'1\t10 |s-vdec\t'"${P32}"$'\t1\tdecline-only'
check "verdict cases: a review agent started after a held verdict reopens the loop, so it ends open" "$(end "${vout}" s-vagain)" $'s-vagain\t-\t2\topen'
check "verdict cases: a pass whose PR is not merged ends open" "$(end "${vout}" s-vopen)" $'s-vopen\t'"${P34}"$'\t1\topen'
check "verdict cases: a merged pass whose last round fixed a finding ends merged-after-fixes" "$(end "${vout}" s-vfix)" $'s-vfix\t'"${P35}"$'\t1\tmerged-after-fixes'
check "verdict cases: a held verdict on a PR merged since ends pass, not held-for-lead" "$(end "${vout}" s-vheldm)" $'s-vheldm\t-\t2\tpass'

# deferred and four-plus cases, in logs of their own: s-r1, s-r3, s-r4 and s-r5 are merged after 1, 3, 4
# and 5 rounds (each round but the last closed by a findings tell, the last by the review). On s-r3's PR
# A, two findings were declined deferred; escaped rows on A repeat the first's text exactly and a prefix
# of the second's, and one on s-r1's PR B repeats the first's text: only the first proved real.
project "${dir}/goal1"; G="${dir}/goal1/.swarm"
PA=https://github.com/o/r/pull/41 PB=https://github.com/o/r/pull/42 PC=https://github.com/o/r/pull/43 PD=https://github.com/o/r/pull/44
gev() { printf '2026-10-01T09:%02d:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" "$4" >> "${G}/events.tsv"; }
: > "${G}/agents.tsv"
for spec in "s-r1 1 ${PB}" "s-r3 3 ${PA}" "s-r4 4 ${PC}" "s-r5 5 ${PD}"; do
  read -r s n gpr <<< "${spec}"
  printf '2026-10-01\tcode\t%s\tclaude\topus\thigh\tg-%s\n' "${s}" "${s}" >> "${G}/agents.tsv"
  gev 0 story "${s}" ok
  for ((i = 1; i < n; i++)); do gev $((2 * i)) review-agent "${s}" ok; gev $((2 * i + 1)) tell:findings "${s}" ok; done
  gev 20 review-agent "${s}" ok; gev 21 review "${s}" "ok (${gpr})"; gev 22 merge "${s}" ok
done
gf() { printf '2026-10-01\tbug\t%s\t%s\t%s\t%s\t%s\t1\n' "$1" "$2" "$3" "$4" "$5" >> "${G}/findings.tsv"; }
gf "${PA}" "the cap is never read" declined codex deferred
gf "${PA}" "the round count resets on a kept close" declined codex deferred
gf "${PA}" "the cap is never read" escaped escaped ""
gf "${PA}" "the round count resets" escaped escaped ""
gf "${PB}" "the cap is never read" escaped escaped ""
gloops() { flow_of "${dir}/goal1"; }   # gh has no PR for its stories, so their rows have none
gout="$(gloops)"
check "deferred and four-plus cases: each PR's rounds" "$(end "${gout}" 's-r[0-9]' | cut -f1,3 | tr '\n' ' ')" $'s-r1\t1 s-r3\t3 s-r4\t4 s-r5\t5 '
check "deferred and four-plus cases: deferred counts the declined-deferred rows, and only an escaped row on the same PR with the exact text proves one real" \
  "$(tail -1 <<< "${gout}" | cut -f14,15)" $'2\t1 of 2'
check "deferred and four-plus cases: of four PRs with 1, 3, 4 and 5 rounds, two have four or more" "$(tail -1 <<< "${gout}" | cut -f16)" "50% (2 of 4)"

# flow passes escalate_ladder: with none, top_rung is -.
P="${dir}/repo"
mkdir -p "${P}/.swarm" "${P}/.claude/swarm"
git -C "${P}" init -q
cp "${S}/events.tsv" "${S}/findings.tsv" "${P}/.swarm/"
top() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FLOW_SECTIONS=review_loops bash "${ROOT}/bin/swarm.sh" flow | tail -1 | cut -f9); }
check "with no escalate_ladder, top_rung is -" "$(top)" "-"
echo "escalate_ladder = sonnet,opus,fable" > "${P}/.claude/swarm/config"
check "flow passes escalate_ladder: the top rung is its last model" "$(top)" "0%"

[[ ${fails} -eq 0 ]] || { echo "${out}"; echo "${fails} failed"; exit 1; }
echo "all passed"
