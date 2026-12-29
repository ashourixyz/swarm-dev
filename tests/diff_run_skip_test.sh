#!/usr/bin/env bash
# diff_run_skip_test.sh — tests/diff_run.sh's missing-command skip, on two stand-in trees: tree a lacks
# b's swarm.sh command x and b's file bin/y.sh. (1) Under --stage, fx_x (bash <tree>/bin/swarm.sh x,
# with a call tree a never makes) and fx_path (<tree>/bin/y.sh) are on the skipped line, with no DIFF
# or MISSING, and the run exits 0. (2) These run and are red on a difference, and the skipped line
# ends none: fx_same, whose command both trees have; a wrapper given swarm.sh and a number
# (tests/diff_fixtures_lead_prs.sh's shape); a wrapper given swarm.sh and a path
# (tests/diff_fixtures_stacked_git.sh's); a command naming a directory both trees have; and x inside a
# bash -c string. (3) fx_broke, which tree a fails to build and whose b command is x, is a BUILD-FAIL
# (exit 2), not a skip. (4) fx_x under --base runs and is red, with no skipped line. (5) A tree a whose
# bin/swarm.sh has a dispatch() with no arm exits 2 naming it, and no fixture runs. The stand-ins have a
# dispatch(), as a release tag from before the thin bin/swarm.sh, so (1) to (5) hold tests/swarm_commands.sh's
# read of a tree's bash. (6) holds its other half: this checkout's list is its binary's,
# a git checkout with no dispatch() is read through its own binary and not SWARMDEV_BIN's, a tree's bin/binary.sh comes before
# its bin/lib/binary.sh, and a binary that
# lists nothing, or none at all, fails. (7) tree_runs, by which a body fixture picks what it runs: true for a
# name the tree's own binary lists with no marker, and for one that only a marker names in a tree with no
# binary; false for a name neither has, or that only SWARMDEV_BIN's binary lists for a git checkout. A tree
# whose source has _commands and whose binary lists nothing stops the run.
# shellcheck disable=SC2016 # the trees' scripts, expanded when a run runs them
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck source=tests/swarm_commands.sh
source "$(dirname "${BASH_SOURCE[0]}")/swarm_commands.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
# A diff_run.sh still running gets a TERM and is waited on first: its own EXIT trap kills the fixture
# commands' groups, which stop_test_group, holding only this test's group, never reaches.
DR_PID=""
trap '[[ -z "${DR_PID}" ]] || { kill -TERM "${DR_PID}" 2>/dev/null; wait "${DR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/out"; fails=$((fails + 1)); }

# swarm <tree> <word> <command>... — the tree's bin/swarm.sh, a stand-in that tests/swarm_commands.sh
# reads: an early case with version, and a dispatch arm for each <command>, which says <word> and its
# name. Arm x also makes the call gh api x.
swarm() {
  local t="$1" w="$2" c; shift 2
  mkdir -p "${t}/bin"
  { printf 'case "${1:-}" in\n  version) echo 1 ;;\nesac\ndispatch() {\n  case "${1:-}" in\n'
    for c in "$@"; do printf '    %s) echo %s %s; [ %s != x ] || gh api x || true ;;\n' "${c}" "${w}" "${c}" "${c}"; done
    printf '    *) echo "unknown command: ${1:-}" >&2; exit 1 ;;\n  esac\n}\ndispatch "$@"\n'
  } > "${t}/bin/swarm.sh"
}
# run <rc> [diff_run args...] — b's diff_run.sh, its output in ${ROOT}/out; fails unless it exits <rc>.
run() {
  local want="$1" rc=0; shift
  bash "${B}/tests/diff_run.sh" "$@" > "${ROOT}/out" 2>&1 &
  DR_PID=$!; wait "${DR_PID}" || rc=$?; DR_PID=""
  [[ ${rc} == "${want}" ]] || { echo "exit ${rc}, not ${want}"; return 1; }
}
# expect <name> <rc> <line> [diff_run args...] — the run exits <rc> and prints the whole line <line>.
expect() {
  local name="$1" want="$2" line="$3"; shift 3
  if ! run "${want}" "$@" > "${ROOT}/why"; then bad "${name}" "$(cat "${ROOT}/why")"
  elif ! grep -q -x -F -- "${line}" "${ROOT}/out"; then bad "${name}" "no line '${line}'"
  else ok "${name}"; fi
}
# lacks <name> <pattern> — the last run printed no line matching the extended regexp <pattern>.
lacks() {
  if grep -q -E -- "$2" "${ROOT}/out"; then bad "$1" "a line matching '$2'"; else ok "$1"; fi
}

A="${ROOT}/a" B="${ROOT}/b"
mkdir -p "${B}/tests"
cp "${REPO}/tests/diff_run.sh" "${REPO}/tests/swarm_commands.sh" "${REPO}/tests/diff_allow.py" "${B}/tests/"
swarm "${A}" old same
swarm "${B}" new same x
printf '#!/bin/sh\necho y\n' > "${B}/bin/y.sh"; chmod +x "${B}/bin/y.sh"
mkdir -p "${A}/bin/gh-shim" "${B}/bin/gh-shim"; : > "${A}/bin/gh-shim/one"; : > "${B}/bin/gh-shim/two"
cat > "${B}/tests/diff_fixtures_skip.sh" <<'FX'
# shellcheck shell=bash disable=SC2034
fx_x() { FX_CMD=(bash "${TREE}/bin/swarm.sh" x); FX_CALLS=("gh api x"); }
fx_path() { FX_CMD=("${TREE}/bin/y.sh"); }
fx_same() { FX_CMD=(bash "${TREE}/bin/swarm.sh" same); }
fx_number() { printf 'bash "$1" same; echo "$2"\n' > "${ROOT}/poll.sh"; FX_CMD=(bash "${ROOT}/poll.sh" "${TREE}/bin/swarm.sh" 0); }
fx_after() { printf 'bash "$1" same; echo "$3"\n' > "${ROOT}/run.sh"; FX_CMD=(bash "${ROOT}/run.sh" "${TREE}/bin/swarm.sh" "${ROOT}" count); }
fx_dir() { FX_CMD=(ls "${TREE}/bin/gh-shim"); }
fx_inline() { FX_CMD=(bash -c 'bash "$1/bin/swarm.sh" x; bash "$1/bin/swarm.sh" same' _ "${TREE}"); }
fx_gate() {
  local n said=""
  for n in tag-only this-only; do if tree_runs "${TREE}" "${n}"; then said+="${n} runs. "; else said+="${n} does not. "; fi; done
  FX_CMD=(echo "${said}")
}
fx_broke() { [[ -e "${TREE}/bin/y.sh" ]] || return 1; FX_CMD=(bash "${TREE}/bin/swarm.sh" x); }
FX

# (1) The two shapes that only tree b can run: skipped, neither compared nor red.
expect "fx_x and fx_path are on the skipped line, and the run exits 0" 0 "skipped (no such command in tree a): x path" --stage 1 "${A}" "${B}" x path
lacks "a skipped fixture adds no DIFF or MISSING line" '^(DIFF|MISSING) '

# (2) Every other shape runs and is red on a difference.
expect "with nothing skipped, the skipped line ends none" 1 "skipped (no such command in tree a): none" --stage 1 "${A}" "${B}" same number after dir inline
for fx in same number after dir inline; do
  if grep -q -x -F "DIFF ${fx} stdout" "${ROOT}/out"; then ok "fx_${fx} runs and is red on its difference"
  else bad "fx_${fx} runs and is red on its difference" "no 'DIFF ${fx} stdout' line"; fi
done

# (3) A BUILD-FAIL is never a skip.
expect "a fixture tree a fails to build is a BUILD-FAIL, whatever b's command" 2 "skipped (no such command in tree a): none" --stage 1 "${A}" "${B}" broke
if grep -q "^BUILD-FAIL broke (a: " "${ROOT}/out"; then ok "the BUILD-FAIL line names the fixture"
else bad "the BUILD-FAIL line names the fixture" "no 'BUILD-FAIL broke (a: ' line"; fi

# (4) --base compares it, as ever.
if run 1 --base "${A}" "${B}" x > "${ROOT}/why" && grep -q -x -F "DIFF x stdout" "${ROOT}/out"; then ok "fx_x under --base runs and is red"
else bad "fx_x under --base runs and is red" "$(cat "${ROOT}/why"), or no 'DIFF x stdout' line"; fi
lacks "--base prints no skipped line" '^skipped \(no such command'

# (5) A tree a whose commands cannot be read stops the run.
N="${ROOT}/no-arms"
mkdir -p "${N}/bin"; printf 'case "${1:-}" in\n  version) echo 1 ;;\nesac\ndispatch() {\n  case "${1:-}" in\n  esac\n}\n' > "${N}/bin/swarm.sh"
expect "a tree a with no dispatch arms exits 2, naming it" 2 "diff_run: the commands of tree a, $(cd "${N}" && pwd -P), cannot be read, so the stage run cannot tell which it lacks" --stage 1 "${N}" "${B}" x
lacks "with tree a unread, no fixture runs and none is skipped" '^(skipped|a: )'

# (6) The read through the binary. eq <name> <want> <got> prints the difference on a FAIL.
eq() { if diff <(echo "$2") <(echo "$3") > "${ROOT}/out"; then ok "$1"; else bad "$1" "want (<) and got (>) differ"; fi; }
# reads <tree> — swarm_commands' list of <tree>, or what it said when it failed.
reads() { swarm_commands "$1" 2>&1 || echo "failed"; }
eq "this checkout's list is its binary's, the early case's version and update among them" "_name merge update version" \
  "$(reads "${REPO}" | grep -xE '_name|merge|update|version' | paste -sd' ' -)"
# lister <file> <name> — a stand-in binary whose _commands prints <name>.
lister() { printf '#!/bin/sh\n[ "$1" = _commands ] || exit 2\necho %s\n' "$2" > "$1"; chmod +x "$1"; }
G="${ROOT}/tag"   # a git checkout of the source, whose binary_path gives a stand-in of its own
mkdir -p "${G}/.git" "${G}/bin/lib" "${G}/cmd/swarm"; : > "${G}/bin/swarm.sh"; : > "${G}/go.mod"
echo 'binary_path() { [[ -z "${SWARMDEV_BIN+set}" ]] || return 1; echo "$1/own"; }' > "${G}/bin/lib/binary.sh"
lister "${G}/own" tag-only; lister "${ROOT}/other" this-only
eq "a git checkout with no dispatch() is read through its own binary" tag-only "$(SWARMDEV_BIN="${ROOT}/other" reads "${G}")"
# The tag above has bin/lib/binary.sh alone; this tree has bin/binary.sh too, as a head does.
H="${ROOT}/head"; cp -R "${G}" "${H}"; echo 'binary_path() { echo "$1/moved"; }' > "${H}/bin/binary.sh"
lister "${H}/moved" head-only
eq "a git checkout with bin/binary.sh is read through it, not bin/lib/binary.sh" head-only "$(reads "${H}")"
C="${ROOT}/copy"; mkdir -p "${C}/bin/ported"; : > "${C}/bin/swarm.sh"
eq "SWARMDEV_BIN naming a bare file runs the one in the cwd" this-only "$(cd "${ROOT}" && SWARMDEV_BIN=other reads "${C}")"
printf '#!/bin/sh\n' > "${ROOT}/empty"; chmod +x "${ROOT}/empty"
eq "a binary whose _commands prints nothing fails" "FAIL swarm_commands: ${ROOT}/empty _commands printed no command
failed" "$(SWARMDEV_BIN="${ROOT}/empty" reads "${C}")"
eq "no binary to run fails, naming SWARMDEV_BIN" "FAIL swarm_commands: SWARMDEV_BIN names '', which is no swarm binary to run for ${C}: make test sets it
failed" "$(SWARMDEV_BIN="" reads "${C}")"

# (7) tree_runs. Tree a is a copy with no binary and the marker alone; tree b is G, whose own binary lists the name.
: > "${C}/bin/ported/tag-only"
export SWARMDEV_BIN="${ROOT}/other"
gate="tag-only runs. this-only does not. "
if run 0 --keep "${ROOT}/kept" "${C}" "${G}" gate > "${ROOT}/why"; then ok "tree_runs' run exits 0"; else bad "tree_runs' run exits 0" "$(cat "${ROOT}/why")"; fi
eq "tree_runs reads the marker of a tree with no binary" "${gate}" "$(cat "${ROOT}/kept/gate/a/stdout")"
eq "tree_runs reads a git checkout's own binary, with no marker" "${gate}" "$(cat "${ROOT}/kept/gate/b/stdout")"
: > "${G}/cmd/swarm/commands.go"; cp "${ROOT}/empty" "${G}/own"
expect "a tree whose _commands lists nothing stops the run" 2 "BUILD-FAIL tree $(cd "${G}" && pwd -P): its binary's _commands gave no name" "${C}" "${G}" gate

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
