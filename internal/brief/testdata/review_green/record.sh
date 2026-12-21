#!/usr/bin/env bash
# record.sh — records the slice of bash's review brief (`swarm.sh _review-brief`, bin/lib/build.sh's
# review_brief) that internal/brief's ReviewGreen prints: from the green step's first line ("Before you
# review, wait for the PR's checks to go green.") to the end-of-review check's last ("... then stop."),
# one <case>.txt per case beside this script, for review_green_test.go to compare its Go with. Each case
# also records the two texts ReviewGreen is given: <case>.gate.txt, the lines between the dropped-lines
# check and the end-of-review check (the round's gate and its round line), and <case>.follow.txt,
# follow_moved's text for the case's story. Run it from anywhere in a checkout from before
# review-brief-switch, which moves the brief to Go and deletes its bash:
# bash internal/brief/testdata/review_green/record.sh
# Its cases match review_green_test.go's reviewGreenCases, name for name.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT
scratch="$(cd "${scratch}" && pwd -P)"
PR=https://github.com/o/r/pull/7
HEAD_SHA=0123456789abcdef0123456789abcdef01234567

# fixed <project> — stdin with the scratch project and this checkout swapped for the paths the Go test
# gives, /proj/p r and /plug, so the files stay the same from run to run: the quoted form first.
fixed() {
  P="$1" ROOT="${root}" python3 -c 'import os, sys
p, s = os.environ["P"], sys.stdin.read()
s = s.replace(p.replace(" ", "\\ "), "/proj/p\\ r").replace(p, "/proj/p r")
sys.stdout.write(s.replace(os.environ["ROOT"], "/plug"))'
}

# rec <case> <slug> <repo or -> <config line>... — a project "p r" (a space, so the quoting shows) with one
# story <slug>, its repo: line set unless -, the config holding the lines given; then its brief, sliced.
rec() {
  local name="$1" slug="$2" repo="$3" p="${scratch}/$1/p r" out
  shift 3
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"
  git -c init.defaultBranch=main init -q "${p}"
  { printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]"
    [[ "${repo}" == - ]] || printf 'repo: %s\n' "${repo}"
    printf '%s\n' --- "" "# ${slug}" "" "**Done when:**" "- it holds"; } > "${p}/docs/stories/${slug}.md"
  printf '%s\n' "$@" > "${p}/.claude/swarm/config"
  out="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV bash "${root}/bin/swarm.sh" _review-brief "${slug}" "${PR}" main \
    "${p}/.swarm/reviews/${slug}.md" "${HEAD_SHA}" 1)"
  awk '/^Before you review, wait for the PR.s checks to go green/ { on = 1 } on { print }
    on && /^`head: .*` and `head moved: <what changed>`, then stop\.$/ { exit }' <<< "${out}" | fixed "${p}" > "${here}/${name}.txt"
  # The gate: after the dropped-lines check's last line and its blank, up to the blank before the end check.
  awk '/^`stopped: dropped-lines could not check <the round.s head>`\.$/ { on = 1; getline; next }
    on && /^$/ { exit } on { print }' <<< "${out}" | fixed "${p}" > "${here}/${name}.gate.txt"
  # follow_moved's text for the story, which ReviewGreen ends two sentences with.
  (source "${root}/bin/lib/build.sh"
    follow_moved "${slug}" "${PR}" "$(printf 'SWARM_PROJECT=%q %q' "${p}" "${root}/bin/swarm.sh")") | fixed "${p}" > "${here}/${name}.follow.txt"
}

rec default s1 -
rec repo s1 other-repo
rec codex-off s1 - "codex = off"
rec builder-off s1 - "builder_codex = off"
rec ladder s1 - "escalate_ladder = sonnet,opus"
