#!/usr/bin/env bash
# stage_from_test.sh — scripts/stage-from.sh, the one reader of the stage exit's stage and from tag
# (scripts/stage-from.txt, one line `<n> v<x>.<y>.<z>`). Each case names the regression it catches:
# - the repo's file reads as `3 v0.47.2`, so the diff-run dispatch with empty inputs has a tag;
# - the same line handed by --file reads the same, so a caller can hand it the base's copy;
# - typed values pass through unchanged and ignore the file, so the lead can run from prerelease's tag;
# - `3 v0.47`, an empty file and no file fail naming the file, so a bad file never starts a stage run;
# - a typed from of `main`, of `v0.47.2/x` and of `-v1` fails naming the value, so no ref, path or
#   option reaches `git worktree add` or `diff_run.sh`.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
READER="${REPO}/scripts/stage-from.sh"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; fails=$((fails + 1)); }

# prints <name> <want> <args...> — the reader's stdout must equal <want>, with exit 0.
prints() {
  local name="$1" want="$2"; shift 2
  local got rc=0
  got="$(bash "${READER}" "$@" 2> "${ROOT}/err")" || rc=$?
  if [[ "${rc}" -ne 0 ]]; then bad "${name}" "exit ${rc}: $(cat "${ROOT}/err")"
  elif [[ "${got}" != "${want}" ]]; then bad "${name}" "printed '${got}', want '${want}'"
  else ok "${name}"; fi
}
# refuses <name> <needle> <args...> — the reader must exit non-zero, print nothing and name <needle>.
refuses() {
  local name="$1" needle="$2"; shift 2
  local got rc=0
  got="$(bash "${READER}" "$@" 2> "${ROOT}/err")" || rc=$?
  if [[ "${rc}" -eq 0 ]]; then bad "${name}" "exit 0, printed '${got}'"
  elif [[ -n "${got}" ]]; then bad "${name}" "printed '${got}' on stdout"
  elif ! grep -qF -- "${needle}" "${ROOT}/err"; then bad "${name}" "stderr '$(cat "${ROOT}/err")' does not name '${needle}'"
  else ok "${name}"; fi
}

prints "the repo's scripts/stage-from.txt reads as 3 v0.47.2" "3 v0.47.2"
printf '3 v0.47.2\n' > "${ROOT}/same.txt"
prints "the same line handed by --file reads as 3 v0.47.2" "3 v0.47.2" --file "${ROOT}/same.txt"
prints "a typed 2 v0.45.0 passes through unchanged" "2 v0.45.0" 2 v0.45.0
prints "typed values win over the file" "2 v0.45.0" --file "${ROOT}/same.txt" 2 v0.45.0
prints "an empty typed from reads the file's tag" "5 v0.47.2" --file "${ROOT}/same.txt" 5 ""
prints "empty typed values read the file's both" "3 v0.47.2" --file "${ROOT}/same.txt" "" ""
prints "typed values need no file" "2 v0.45.0" --file "${ROOT}/missing.txt" 2 v0.45.0

printf '3 v0.47\n' > "${ROOT}/short.txt"
refuses "a file holding 3 v0.47 fails, naming the file" "${ROOT}/short.txt" --file "${ROOT}/short.txt"
: > "${ROOT}/empty.txt"
refuses "an empty file fails, naming the file" "${ROOT}/empty.txt is empty" --file "${ROOT}/empty.txt"
refuses "no file fails, naming the file" "no file ${ROOT}/missing.txt" --file "${ROOT}/missing.txt"
printf '0 v0.47.2\n' > "${ROOT}/zero.txt"
refuses "a stage of 0 in the file fails, naming the file" "${ROOT}/zero.txt" --file "${ROOT}/zero.txt"
printf '3 v0.47.2\n4 v0.48.0\n' > "${ROOT}/two.txt"
refuses "a file of two lines fails, naming the file" "${ROOT}/two.txt" --file "${ROOT}/two.txt"
refuses "a typed from of main fails, naming it" "'main'" 3 main
refuses "a typed from of v0.47.2/x fails, naming it" "'v0.47.2/x'" 3 v0.47.2/x
refuses "a typed from of -v1 fails, naming it" "'-v1'" 3 -v1
refuses "a typed stage of 0 fails, naming it" "'0'" 0 v0.47.2
refuses "a typed stage of x fails, naming it" "'x'" x v0.47.2

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
