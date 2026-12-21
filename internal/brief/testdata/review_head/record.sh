#!/usr/bin/env bash
# record.sh — records the slice of `swarm.sh _review-brief` that internal/brief's ReviewHead prints, from
# its first line (`Review <PR>, the PR of story ...`) to the end of the moved-head paragraph (the line
# `When --next refuses any other way, ...`), one <case>.txt file per case beside this script, for
# review_head_test.go to compare its Go with. Run it from anywhere in a checkout whose review_brief is
# still bash (before review-brief-switch): bash internal/brief/testdata/review_head/record.sh
# Each case is a project of its own with story head-story of epic e in review. The project's scratch path
# is written as /work/proj (/work/my proj for the space case) and the checkout's as /plug, so the files
# hold no path of the machine that recorded them. Its cases match review_head_test.go's, name for name.
# shellcheck disable=SC2016 # the backquotes are the story's text, not run
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${scratch}"' EXIT
head=0123456789abcdef0123456789abcdef01234567

# project <dir> <config line>... — a git project at <dir> with story head-story of epic e in review.
project() {
  local p="$1"; shift
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/docs/epics" "${p}/.swarm"
  git -C "${p}" init -q
  printf '%s\n' "$@" > "${p}/.claude/swarm/config"
  printf '%s\n' --- "status: review" "kind: code" "epic: e" 'touches: [a.sh, b.go]' --- "" "# head story" "" \
    "**Done when:**" "- a.sh prints \`ok\`" "- b.go builds" > "${p}/docs/stories/head-story.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${p}/docs/epics/e.md"
}

# rec <case> <project dir> <fixed path> — the slice of the review brief of head-story's PR in <project
# dir>, its path written as <fixed path>.
rec() {
  local p="$2"
  (cd "${p}" && env -i HOME="${scratch}" PATH="${PATH}" SWARM_PROJECT="${p}" \
    bash "${root}/bin/swarm.sh" _review-brief head-story https://github.com/o/proj/pull/7 main \
    "${p}/.swarm/reviews/head-story.md" "${head}" 1) \
    | sed -e "s|${p// /\\\\ }|${3// /\\\\ }|g" -e "s|${p}|$3|g" -e "s|${root}|/plug|g" > "${scratch}/$1.full"
  sed -n '/^Review https:/,/When --next refuses any other way, stop with what it printed, as above\.$/p' "${scratch}/$1.full" > "${here}/$1.txt"
}

for c in default ladder codex_off builder_codex_off stacked; do
  case "${c}" in
    default|stacked) project "${scratch}/${c}" ;;
    ladder) project "${scratch}/${c}" "escalate_ladder = sonnet,opus" ;;
    codex_off) project "${scratch}/${c}" "codex = off" ;;
    builder_codex_off) project "${scratch}/${c}" "builder_codex = off" ;;
  esac
  [[ "${c}" != stacked ]] \
    || printf '2026-12-01T00:00:01Z\tstacked\thead-story\tw:p\tok (on p1 p2)\n' > "${scratch}/${c}/.swarm/events.tsv"
  rec "${c}" "${scratch}/${c}" /work/proj
done
project "${scratch}/my proj"
rec space "${scratch}/my proj" "/work/my proj"

# The ladder fragment the green step's exit 1 line ends with, which ReviewHeadLadder prints: the lines
# after that line, to the fragment's last.
sed -n '/^- Exit 1 (a red check) or a conflict/,/^  `## Handled by the review agent`/p' "${scratch}/ladder.full" \
  | sed 1d > "${here}/ladder-fragment.txt"
