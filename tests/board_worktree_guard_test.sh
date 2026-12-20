#!/usr/bin/env bash
# board_worktree_guard_test.sh — swarm.sh story refuses a project that is a board PR's worktree
# (<repo>-wt/_board-*), as SWARM_PROJECT can name one, naming the main checkout; from the main
# checkout it reads the board and goes on (cmd/swarm/story.go's board worktree check, the rules in
# internal/story/worktree_guard.go).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

# The project: story s, blocked, so a run that reads the board stops at its status; and its board
# PR's worktree proj-wt/_board-x, holding the same files.
P="${ROOT}/proj" W="${ROOT}/proj-wt/_board-x"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics"
: > "${P}/.claude/swarm/config"
printf '%s\n' --- "status: blocked" "kind: code" "epic: e" --- "" "# s" > "${P}/docs/stories/s.md"
"${GIT[@]}" init -q "${P}"
"${GIT[@]}" -C "${P}" add -A
"${GIT[@]}" -C "${P}" commit -qm init
"${GIT[@]}" -C "${P}" worktree add -q -b board/x "${W}" 2>/dev/null

# story <dir> <SWARM_PROJECT> — story --strict s from <dir>: its stderr, then its exit.
story() {
  local rc=0 err
  err="$(cd "$1" && HERDR_ENV=1 SWARM_PROJECT="$2" bash "${SWARM}" story --strict s 2>&1 >/dev/null)" || rc=$?
  printf '%s\nexit %s\n' "${err}" "${rc}"
}

out="$(story "${ROOT}" "${W}")"
check "a SWARM_PROJECT naming a _board-* worktree is refused, naming the main checkout" yes \
  "$(has "run it from the main checkout ${P} (SWARM_PROJECT=${P})" "${out}")"
check "the refusal exits 1" yes "$(has "exit 1" "${out}")"
check "the refused run reads no story" yes "$(if grep -qF "not status: ready" <<< "${out}"; then echo "no, got: ${out}"; else echo yes; fi)"

out="$(story "${P}" "${P}")"
check "from the main checkout it reads the board" yes "$(has "s is not status: ready" "${out}")"
check "from the main checkout nothing is refused as a board worktree" yes \
  "$(if grep -qF "board PR's worktree" <<< "${out}"; then echo "no, got: ${out}"; else echo yes; fi)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all passed"
