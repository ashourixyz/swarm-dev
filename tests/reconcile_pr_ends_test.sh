#!/usr/bin/env bash
# reconcile_pr_ends_test.sh — swarm.sh reconcile records the ended PR of a board/* branch that has a
# worktree under <repo>-wt/ in .swarm/pr-ends.tsv: one row, branch, state, URL and head, when the gh stub
# answers MERGED, and none once it answers OPEN. The board has no story to read, so that answer is the
# run's one gh call. origin is a github.com URL, which git never reads here.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
P="${ROOT}/proj"; ENDS="${P}/.swarm/pr-ends.tsv"
URL="https://github.com/o/r/pull/7"
fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

mkdir -p "${P}/docs/stories" "${ROOT}/bin"
echo .swarm/ > "${P}/.gitignore"
"${GIT[@]}" -C "${P}" init -q
"${GIT[@]}" -C "${P}" add -A
"${GIT[@]}" -C "${P}" commit -qm init
git -C "${P}" remote add origin https://github.com/o/r.git
git -C "${P}" worktree add -q -b board/x "${ROOT}/proj-wt/_board-x"
git -C "${P}" worktree add -q -b story/s "${ROOT}/proj-wt/s"
HEAD_X="$(git -C "${ROOT}/proj-wt/_board-x" rev-parse HEAD)"

# gh answers the graphql call that asks of board/x with one PR in the state ${ROOT}/state holds, and fails
# any other call. Each call is a line of ${ROOT}/calls.
printf '#!/bin/sh\nR="%s" URL="%s" HEAD_X="%s"\n' "${ROOT}" "${URL}" "${HEAD_X}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "$R/calls"
case "$*" in
  "api graphql "*' e0: pullRequests(headRefName: "board/x"'*)
    printf '{"data":{"repository":{"e0":{"nodes":[{"url":"%s","state":"%s","headRefOid":"%s"}]}}}}\n' "$URL" "$(cat "$R/state")" "$HEAD_X" ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# reconcile <state> — swarm.sh reconcile with the stub answering that state; prints its exit code, and
# leaves its output in ${ROOT}/out.
reconcile() {
  local rc=0
  echo "$1" > "${ROOT}/state"; : > "${ROOT}/calls"
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" reconcile > "${ROOT}/out" 2>&1) || rc=$?
  echo "${rc}"
}

is "an open PR: reconcile passes and makes no file" "0|no" "$(reconcile OPEN)|$([[ -e "${ENDS}" ]] && echo yes || echo no)"
is "a merged PR: reconcile passes" 0 "$(reconcile MERGED)"
is "a merged PR: pr-ends.tsv holds board/x's row alone" "board/x"$'\t'"MERGED"$'\t'"${URL}"$'\t'"${HEAD_X}" "$(cat "${ENDS}" 2>&1)"
is "a merged PR: its read is the run's one gh call" 1 "$(grep -c '' "${ROOT}/calls" || true)"
is "the PR open again: reconcile passes, and no row is left" "0|" "$(reconcile OPEN)|$(cat "${ENDS}" 2>&1)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; cat "${ROOT}/out"; exit 1; }
echo "all passed"
