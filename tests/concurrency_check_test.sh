#!/usr/bin/env bash
# concurrency_check_test.sh — next's idle dependency line (internal/touchesrows' Idle): a blocked story's
# dependency is named over-broad only when they share no touches part (clash-by-part's rule) and the
# story's needs: does not name it; and commands/swarm.md quotes the line the check prints. Then the
# clash check story --strict reads (the binary's _touches-rows <slug>): two stories whose only shared touches are
# list files both start, and two that also share a code part still clash.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# idle <b's touches> [b's extra front-matter line] — the stories' idle: lines next prints for a board
# of two stories: a, ready, touching x.sh:f run and y.sh; b, blocked on a. The binary's
# `_next-form idle-warned`, run as make test's binary with the frame swarm.sh would hand it, the case
# folder as project and board and queue_minutes 30, its default; the epics' idle lines are left out.
idle() {
  local dir
  dir="$(mktemp -d "${ROOT}/case.XXXXXX")"
  mkdir -p "${dir}/stories" "${dir}/repos"
  printf -- '---\nstatus: ready\nkind: code\ntouches: [x.sh:f run, y.sh]\n---\n\n# a\n' > "${dir}/stories/a.md"
  { printf -- '---\nstatus: blocked\nkind: code\ndepends_on: [a]\ntouches: [%s]\n' "$1"
    if [[ -n "${2:-}" ]]; then echo "$2"; fi
    printf -- '---\n\n# b\n'; } > "${dir}/stories/b.md"
  SWARMDEV_PROJECT="${dir}" SWARMDEV_BOARD="${dir}" SWARMDEV_CFG_repos_dir="${dir}/repos" \
    SWARMDEV_CFG_queue_minutes=30 SWARMDEV_AGENT_KINDS="code docs chore" SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog \
    "${SWARMDEV_BIN}" _next-form idle-warned | grep -v '^idle: epic ' || true
}
LINE="idle: b waits on a but shares no touches part with it and needs nothing from it"

check "a dependency sharing a part (same file, one part the start of the other) gives no line" "" "$(idle "x.sh:f run now")"
check "a dependency whose part shares only its first word gives the line" "${LINE}" "$(idle "x.sh:f check")"
check "a dependency sharing the file with other parts gives the line" "${LINE}" "$(idle "x.sh:g")"
check "a dependency that shares nothing but is named in needs gives no line" "" "$(idle "c.sh" "needs: a (its run flag)")"
check "a needs: line that names another story leaves the line" "${LINE}" "$(idle "c.sh" "needs: z (its run flag)")"

# rows <a's touches> <b's touches> — what the clash check (the binary's _touches-rows <slug>, which
# story --strict reads) prints for a, a ready story of epic e1, against b, a ready story of epic e2:
# one row for b when they clash, naming the shared entries, and nothing when both may start. The
# binary is make test's (SWARMDEV_BIN), run with the frame swarm.sh would hand it: the case folder as
# project and board.
rows() {
  local dir
  dir="$(mktemp -d "${ROOT}/case.XXXXXX")"
  mkdir -p "${dir}/stories" "${dir}/repos"
  printf -- '---\nstatus: ready\nkind: code\nepic: e1\ntouches: [%s]\n---\n\n# a\n' "$1" > "${dir}/stories/a.md"
  printf -- '---\nstatus: ready\nkind: code\nepic: e2\ntouches: [%s]\n---\n\n# b\n' "$2" > "${dir}/stories/b.md"
  SWARMDEV_PROJECT="${dir}" SWARMDEV_BOARD="${dir}" SWARMDEV_CFG_repos_dir="${dir}/repos" "${SWARMDEV_BIN}" _touches-rows a
}
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this through make test, which builds one"; exit 1; }
# Every list file merge keeps both sides of (internal/listfile), each named with the same part.
LISTS="docs/port/names.tsv:row x, tests/nopy_list.txt:fx_x line, tests/speed_list.txt:fx_x line, scripts/test-map.tsv:x row"

check "two ready stories whose only shared touches are list files both start" "" "$(rows "${LISTS}, bin/a.sh:f" "${LISTS}, bin/b.sh:f")"
check "two ready stories that share only bare list files both start" "" "$(rows "docs/port/tests.tsv, tests/speed_list.txt" "docs/port/tests.tsv, tests/speed_list.txt")"
check "two that share list files and a code part still clash, on the code part alone" \
  "$(printf 'b\te2\tready\tbin/x.sh:f check')" "$(rows "${LISTS}, bin/x.sh:f" "${LISTS}, bin/x.sh:f check")"
check "a .tsv below docs/port/ is no list file, so it still clashes" \
  "$(printf 'b\te2\tready\tdocs/port/x/a.tsv')" "$(rows "docs/port/x/a.tsv" "docs/port/x/a.tsv")"

# swarm.md's next idle list quotes the line next prints, with <story> and <dep> for the slugs:
# compared with the line itself, as printed for a disjoint pair, not with LINE above.
# shellcheck disable=SC2016 # backticks are the Markdown's, never expanded
# `|| true`: with no such quote, grep's exit 1 under pipefail would end the script with no FAIL line.
quoted="$(grep -o '`idle: <story> waits on <dep>[^`]*`' "${REPO}/commands/swarm.md" | head -1 | tr -d '`' || true)"
if [[ -z "${quoted}" ]]; then echo "FAIL commands/swarm.md quotes the line next prints: no \`idle: <story> waits on <dep> ...\` quote in it"; fails=$((fails + 1))
else check "commands/swarm.md quotes the line next prints" "$(idle "c.sh")" "$(sed 's/<story>/b/; s/<dep>/a/' <<< "${quoted}")"; fi

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
