#!/usr/bin/env bash
# speed_paths_test.sh — scripts/speed-paths.sh on a fixture git repo: `code` for a PR that changes code the
# speed run times (internal/, tests/speed_list.txt, a speed fixture), `none` for a tests-only or board-only
# PR, and `code` whenever it cannot tell (a failed diff, a run that is not a pull request). Only the PR's own
# changes count: main merged into the branch does not make a tests-only PR a code PR.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GATE="${REPO}/scripts/speed-paths.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
G="${tmp}/repo"; fails=0
NO_SUCH_SHA=0123456789abcdef0123456789abcdef01234567
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# gate [<event>] [<base sha>] — the gate's stdout, run in the fixture repo on the branch checked out.
gate() {
  (cd "${G}" && GITHUB_EVENT_NAME="${1:-pull_request}" BASE_SHA="${2:-${BASE}}" bash "${GATE}" 2> /dev/null)
}

# branch <name> <command> — a branch off main with one commit made by <command>, checked out.
branch() {
  git -C "${G}" checkout -q -b "$1" main
  (cd "${G}" && bash -c "$2")
  git -C "${G}" add -A
  git -C "${G}" commit -qm "$1"
}

git init -q -b main "${G}"
mkdir -p "${G}/board/stories" "${G}/internal/x" "${G}/tests"
echo story > "${G}/board/stories/a.md"
echo 'package x' > "${G}/internal/x/x.go"
echo 'echo t' > "${G}/tests/a_test.sh"
echo usage > "${G}/tests/speed_list.txt"
echo 'fx_a() { :; }' > "${G}/tests/diff_fixtures_a.sh"
git -C "${G}" add -A
git -C "${G}" commit -qm base
BASE="$(git -C "${G}" rev-parse HEAD)"
git -C "${G}" update-ref refs/remotes/origin/main "${BASE}"

branch internal 'echo "// c" >> internal/x/x.go'
check "a change under internal/ is timed" code "$(gate)"
branch non-ascii "echo 'package x' > internal/x/na"$'\303\257'"ve.go"
check "a change to a code file with a non-ASCII name is timed" code "$(gate)"
branch tests-only 'echo "echo u" >> tests/a_test.sh'
check "a tests-only change outside the speed files is not timed" none "$(gate)"
branch speed-list 'echo next >> tests/speed_list.txt'
check "a change to tests/speed_list.txt is timed" code "$(gate)"
branch fixture 'echo "fx_b() { :; }" >> tests/diff_fixtures_a.sh'
check "a change to a speed fixture is timed" code "$(gate)"
branch board 'echo more >> board/stories/a.md'
check "a board-only change is not timed" none "$(gate)"

git -C "${G}" checkout -q tests-only
check "a failed diff is timed" code "$(gate pull_request "${NO_SUCH_SHA}")"
check "a run by hand is timed" code "$(gate workflow_dispatch)"

# main moves on with a code change and the tests-only branch merges it in: the PR's own change is still tests-only.
git -C "${G}" checkout -q main
echo '// main' >> "${G}/internal/x/x.go"
git -C "${G}" commit -qam main-code
git -C "${G}" update-ref refs/remotes/origin/main "$(git -C "${G}" rev-parse HEAD)"
git -C "${G}" checkout -q tests-only
git -C "${G}" merge -q --no-edit main
check "main's code change merged into a tests-only branch is not the PR's" none "$(gate)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "speed_paths_test: all passed"
