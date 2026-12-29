#!/usr/bin/env bash
# nopy_test.sh — the python3-fails harness: each fixture on tests/nopy_list.txt runs with the programs
# its line names replaced by a failing stub, and the test is red when its command starts one.
#
# A fixture is one of tests/diff_run.sh's (fx_<name> in a tests/diff_fixtures_*.sh file), and
# diff_run.sh builds and runs it, with this checkout as both trees. For each line, a wrapper fixture
# runs fx_<name>, then wraps its command in a launcher that puts a stub directory of that line's own
# first on PATH. So the stubs reach the command and what it starts, never the fixture's build (which
# keeps the real python3: merge_fixture.sh's helpers use it) nor diff_run.sh's own perl launcher, and a
# program one line names is stubbed for that fixture only. Each stub appends its argv to the fixture's
# log, prints a loud line on stderr and exits 1. The test is red when that log has a line, so a command
# that swallows the failure (python3 -c 1 || true) is still caught. It is red too when diff_run.sh
# cut the command short (TIMEOUT, RUNAWAY, STUCK), since the command may have stopped first. A call
# from inside a gh or herdr stub (FX_GH, FX_HERDR), which diff_run.sh's shim marks with
# DIFF_RUN_SHIM, runs the real program and is not logged: the stub stands in for gh, not for the
# command.
#
# It catches only a program found on PATH: one started by its absolute path (/usr/bin/python3) is out
# of its reach.
#
# The list runs in PARTS parts, as one file running it all took over 20 minutes on a loaded machine: this
# file is part 1, and tests/nopy_part<k>_test.sh, which sets TEST_PART and sources this one, is part k. Part 1
# runs the lines that end in the word covers, and parts 2 to PARTS deal the rest out in turn. With TEST_PART_LIST set, a part prints its fixtures and
# runs none: tests/test_shard_test.sh checks so that the parts run each line once. scripts/select_tests.py
# picks the parts wherever it picks this file. To add a part, raise PARTS and add its file.
#
# The test's own fixtures, fx_nopy_self_*, run in part 1's diff_run.sh call and check the harness:
# a command that runs python3 -c 1 || true is red, naming the command and the program; one whose build
# runs python3 and whose command does not is green; python3 named on one fixture's line is the real one
# in another's command; a gh stub's own python3 is not counted; and a command diff_run.sh cut short
# (TIMEOUT, RUNAWAY, or STUCK past --bound) is named, since its empty log proves nothing; and a fixture
# whose command never started (its FX_CWD missing, or its program missing from PATH: the launcher finds the
# program first, and exits 127 before it writes the started mark) is not counted as run and is red, named.
# When the list is empty, they are all that runs, and the test says so.
#
# A fixture may set FX_EXPECT, one line its command's stdout must hold, so a command that exits early under
# the stubs, before its body, is not taken for one that did its work. The wrapper fixture records it in
# ${ROOT}/expect/<fixture>, beside the started mark. A listed fixture that set it is red when its kept
# stdout (on side a) holds no such whole line, or its kept exit is not 0, and the line says which. A fixture
# that sets no FX_EXPECT is checked only as above. fx_nopy_self_expect meets its line and is green;
# fx_nopy_self_expect_bad prints another line and exits 1, and both of its reds must be named.
#
# Part 1 then checks coverage: each command `swarm.sh _commands` prints whose name has no leading _, each
# command line hooks/hooks.json runs, and bin/gh-shim/gh, is run by a fixture of part 1's that set FX_EXPECT
# and was green, so its body ran to its end under the stubs. It prints an ok line for each, naming the
# fixture, and is red naming each that none runs. What a fixture runs is read from its command as nopy_wrap
# recorded it, by whole words (runs): the word after a swarm.sh, or after the tree's binary, which swarm.sh
# execs; a word that is a hooks.json line, or starts with one and a space or a newline; and a
# bin/gh-shim/gh. So a fixture whose command is a script takes the command's name as an argument, not in the
# script's text. Part 1 is red too on a line of the list, whichever part runs it, that lacks one of python3,
# awk, sed, perl and curl. fx_nopy_self_expect_bad names a command and is not credited with it. A binary is
# there (make test's, or the checkout's own), so what swarm.sh does to fetch one is out of the check's reach.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
LIST="${REPO}/tests/nopy_list.txt"
PARTS=12
COVERS=covers                          # the word that ends a line part 1 runs, for the coverage check
BARRED=(python3 awk sed perl curl)     # the programs every line of the list names
PART="${TEST_PART:-1}"
[[ ${PART} -ge 1 && ${PART} -le ${PARTS} ]] || { echo "TEST_PART=${PART} is not 1 to ${PARTS}" >&2; exit 1; }
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# A diff_run.sh still running gets a TERM and is waited on first: its own EXIT trap kills the fixture
# commands' groups, which stop_test_group, holding only this test's group, never reaches.
DR_PID=""
trap '[[ -z "${DR_PID}" ]] || { kill -TERM "${DR_PID}" 2>/dev/null; wait "${DR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}" "${ROOT}/stubs" "${ROOT}/log" "${ROOT}/cmd" "${ROOT}/roots" "${ROOT}/started" "${ROOT}/expect"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; fails=$((fails + 1)); }

# NOPY_BASH: the bash the launcher and the stubs run, by its absolute path, so neither looks bash up
# on the PATH the stubs are on.
NOPY_BASH="$(command -v bash)"
export NOPY_BASH

# nopy_wrap <stub dir> <cmd file> <roots file> <started file> — in a wrapper fixture's build, after
# fx_<name>: write the command as the fixture set it to <cmd file> and the fixture root (diff_run.sh's
# ROOT) to <roots file>, then run the command through a launcher that puts <stub dir> first on PATH and
# appends a line to <started file> just before it execs the command, once the command's program is found
# on that PATH (else it says so and exits 127, with no line). Only that line shows the command started:
# diff_run.sh can fail before it (a missing FX_CWD, an unreadable FX_STDIN) once the build is done.
nopy_wrap() {
  local q=""
  printf -v q ' %q' "${FX_CMD[@]}"; printf '%s\n' "${q# }" > "$2"
  printf '%s\n' "${ROOT}" >> "$3"
  # shellcheck disable=SC2016 # the launcher's own $1, $2, $PATH and $@
  FX_CMD=("${NOPY_BASH}" -c 'PATH="$1:${PATH}"; export PATH; s=$2; shift 2; command -v "$1" > /dev/null || { echo "nopy: $1 is not found, so the command did not start" >&2; exit 127; }; printf "started\n" >> "$s"; exec "$@"' nopy-launcher "$1" "$4" "${FX_CMD[@]}")
}
export -f nopy_wrap

# stub <fixture> <program> — write ${ROOT}/stubs/<fixture>/<program>. Called by the command (no
# DIFF_RUN_SHIM), it logs "<program> <args, each as printf %q quotes it>" to ${ROOT}/log/<fixture>, says
# so on stderr and exits 1. Called from inside a gh or herdr stub, it runs the real program, found on
# this test's PATH now, or exits 127 when there is none.
stub() {
  local real
  real="$(command -v "$2" 2>/dev/null || true)"; [[ "${real}" == /* ]] || real=""
  { printf '#!%s\nFX=%q PROG=%q REAL=%q LOG=%q\n' "${NOPY_BASH}" "$1" "$2" "${real}" "${ROOT}/log/$1"
    cat <<'STUB'
if [[ -n "${DIFF_RUN_SHIM:-}" ]]; then
  [[ -z "${REAL}" ]] || exec "${REAL}" "$@"
  echo "nopy: no real ${PROG} for ${DIFF_RUN_SHIM}'s stub" >&2; exit 127
fi
q=""
for a in "$@"; do printf -v q '%s %q' "${q}" "${a}"; done
printf '%s%s\n' "${PROG}" "${q}" >> "${LOG}"
echo "nopy: fixture ${FX}'s command started ${PROG}, which tests/nopy_list.txt bars, so it fails: ${PROG}${q}" >&2
exit 1
STUB
  } > "${ROOT}/stubs/$1/$2"
  chmod +x "${ROOT}/stubs/$1/$2"
}

# add <where> <fixture> <program>... — a wrapper fixture, fx_nopy__<fixture>, with a stub for each
# program, and its name on WRAPPERS. <where> names the line in a failure. The wrapper writes the
# fixture's FX_EXPECT, when it set one, to ${ROOT}/expect/<fixture>.
WRAPPERS=()
add() {
  local where="$1" fx="$2" p; shift 2
  [[ "${fx}" =~ ^[A-Za-z0-9_]+$ ]] || { bad "${where}" "'${fx}' is not a fixture name"; return 0; }
  [[ $# -gt 0 ]] || { bad "${where}" "${fx} names no program"; return 0; }
  mkdir -p "${ROOT}/stubs/${fx}"
  for p in "$@"; do
    [[ "${p}" =~ ^[A-Za-z0-9._+-]+$ ]] || { bad "${where}" "'${p}' is not a program name"; return 0; }
    stub "${fx}" "${p}"
  done
  eval "fx_nopy__${fx}() {
    declare -F fx_${fx} > /dev/null || { echo 'nopy: no fixture fx_${fx} in tests/diff_fixtures_*.sh' >&2; return 1; }
    FX_EXPECT=''
    fx_${fx}
    [[ -z \"\${FX_EXPECT}\" ]] || printf '%s\\n' \"\${FX_EXPECT}\" > '${ROOT}/expect/${fx}'
    nopy_wrap '${ROOT}/stubs/${fx}' '${ROOT}/cmd/${fx}' '${ROOT}/roots/${fx}' '${ROOT}/started/${fx}'
  }"
  export -f "fx_nopy__${fx}"
  WRAPPERS+=("nopy__${fx}")
}

# The test's own fixtures. Each command is a bash -c, so it starts what it names through PATH.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings
fx_nopy_self_starts() { FX_CMD=(bash -c 'python3 -c 1 || true; echo swallowed'); }
# shellcheck disable=SC2034
fx_nopy_self_quiet() { python3 -c 'open("built", "w").close()'; FX_CMD=(bash -c '[ -e built ] && echo quiet'); }
# shellcheck disable=SC2034
fx_nopy_self_other() { FX_CMD=(bash -c 'python3 -c "print(6 * 7)"'); }
# shellcheck disable=SC2034
fx_nopy_self_gh() {
  printf '#!%s\nexec python3 -c "print(\\"gh-ok\\")"\n' "${NOPY_BASH}" > "${ROOT}/gh-stub"; chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"; FX_CMD=(bash -c 'gh api x')
}
# A sleep well past --bound, which diff_run.sh counts in polls (pgrep and a 0.1 s sleep each), so on a
# slow machine the bound takes far longer than its seconds; diff_run.sh kills the sleep at the bound.
# shellcheck disable=SC2034
fx_nopy_self_stuck() { FX_CMD=(bash -c 'sleep 300 & echo left'); }
# A build that ends, then a cwd diff_run.sh cannot cd into, so no command starts.
# shellcheck disable=SC2034
fx_nopy_self_nocwd() { FX_CWD="${ROOT}/missing"; FX_CMD=(true); }
# A command that prints its FX_EXPECT line and exits 0, and one that prints another line and exits 1.
# shellcheck disable=SC2034
fx_nopy_self_expect() { FX_EXPECT="did its work"; FX_CMD=(bash -c 'echo before; echo did its work'); }
# shellcheck disable=SC2034
fx_nopy_self_expect_bad() { FX_EXPECT="did its work"; FX_CMD=(bash -c 'echo stopped early; exit 1' _ /x/bin/swarm.sh nopy-self); }
# A command whose program is on no PATH, so the launcher cannot start it.
# shellcheck disable=SC2034
fx_nopy_self_missing() { FX_CMD=(nopy-no-such-program); }
export -f fx_nopy_self_starts fx_nopy_self_quiet fx_nopy_self_other fx_nopy_self_gh fx_nopy_self_stuck fx_nopy_self_nocwd
export -f fx_nopy_self_missing
export -f fx_nopy_self_expect fx_nopy_self_expect_bad
if [[ ${PART} -eq 1 ]]; then
  add self nopy_self_starts python3
  add self nopy_self_quiet python3
  add self nopy_self_other awk
  add self nopy_self_gh python3
  add self nopy_self_stuck python3
  add self nopy_self_nocwd python3
  add self nopy_self_missing python3
  add self nopy_self_expect python3
  add self nopy_self_expect_bad python3
fi

listed=() seen=" " n=0 k=0
while IFS= read -r line || [[ -n "${line}" ]]; do
  n=$((n + 1))
  [[ -n "${line//[[:space:]]/}" && "${line}" != \#* ]] || continue
  read -r -a words <<< "${line}"
  [[ "${words[0]}" != nopy_self_* ]] || { bad "nopy_list.txt:${n}" "${words[0]} is a name of this test's own"; continue; }
  [[ "${seen}" != *" ${words[0]} "* ]] || { bad "nopy_list.txt:${n}" "${words[0]} is listed twice"; continue; }
  seen+="${words[0]} "
  part=1
  if [[ "${words[${#words[@]}-1]}" == "${COVERS}" ]]; then unset "words[${#words[@]}-1]"
  else part=$((k++ % (PARTS - 1) + 2)); fi
  if [[ ${PART} -eq 1 && -z "${TEST_PART_LIST:-}" ]]; then
    for p in "${BARRED[@]}"; do
      [[ " ${words[*]:1} " == *" ${p} "* ]] || bad "nopy_list.txt:${n}" "${words[0]}'s line does not name ${p}"
    done
  fi
  [[ ${part} -eq ${PART} ]] || continue
  [[ -z "${TEST_PART_LIST:-}" ]] || { echo "${words[0]}"; continue; }
  add "nopy_list.txt:${n}" "${words[@]}"
  listed+=("${words[0]}")
done < "${LIST}"
[[ -z "${TEST_PART_LIST:-}" ]] || exit 0
[[ ${#listed[@]} -gt 0 ]] || echo "note tests/nopy_list.txt lists no fixture for part ${PART} of ${PARTS}: only this test's own fixtures run, in part 1"
# diff_run.sh given no fixture would run them all.
[[ ${#WRAPPERS[@]} -gt 0 ]] || { [[ ${fails} -eq 0 ]] || exit 1; echo "all passed"; exit 0; }

rc=0
bash "${REPO}/tests/diff_run.sh" --keep "${ROOT}/keep" "${REPO}" "${REPO}" "${WRAPPERS[@]}" > "${ROOT}/out" 2>&1 &
DR_PID=$!; wait "${DR_PID}" || rc=$?; DR_PID=""
# Exit 1 is a difference between the two runs of this one tree, which is diff_run_test.sh's to catch,
# or a command diff_run.sh killed (cut below, by its fixture); exit 2 is a fixture that did not build,
# so its command never ran.
[[ ${rc} -ne 2 ]] || { bad diff_run "a fixture did not build"; sed 's/^/  | /' "${ROOT}/out"; }

# unroot <fixture> — stdin with each of its two fixture roots (one a side) as <root>.
unroot() {
  local c r
  while IFS= read -r c; do
    while IFS= read -r r; do [[ -z "${r}" ]] || c="${c//"${r}"/<root>}"; done < "${ROOT}/roots/$1"
    printf '%s\n' "${c}"
  done
}
# calls <fixture> — the distinct calls its stubs logged, one line each, so a call both sides made shows
# once.
calls() { [[ ! -s "${ROOT}/log/$1" ]] || unroot "$1" < "${ROOT}/log/$1" | LC_ALL=C sort -u; }
# reds <fixture> — one line a call: the command, the program it started and the call.
reds() {
  local c cmd
  cmd="$(unroot "$1" < "${ROOT}/cmd/$1")"
  calls "$1" | while IFS= read -r c; do echo "its command (${cmd}) started ${c%% *}, which its line bars: ${c}"; done
}
# stdout <fixture> — what its command printed, on side a.
stdout() { cat "${ROOT}/keep/nopy__$1/a/stdout" 2>/dev/null || true; }
# ran <fixture> — the launcher ran, on a side at least, so its command started under the stubs.
ran() { [[ -s "${ROOT}/started/$1" ]]; }
# cut <fixture> — diff_run.sh's TIMEOUT, RUNAWAY and STUCK lines for it: a command it killed, or one that
# left a process past --bound, may have stopped before the call its line bars, so its empty log proves
# nothing.
cut() { grep -E "^(TIMEOUT|RUNAWAY|STUCK) nopy__$1 " "${ROOT}/out" || true; }
# unmet <fixture> — one line for each part of its FX_EXPECT its kept run on side a missed: an exit that is
# not 0, and a stdout with no line that is its FX_EXPECT. Nothing when it set no FX_EXPECT.
unmet() {
  local keep="${ROOT}/keep/nopy__$1/a" want rc
  [[ -s "${ROOT}/expect/$1" ]] || return 0
  IFS= read -r want < "${ROOT}/expect/$1"
  rc="$(cat "${keep}/exit" 2>/dev/null || true)"
  [[ "${rc}" == 0 ]] || echo "its command exited '${rc}', not 0, so it may have stopped before its work"
  grep -qxF -- "${want}" "${keep}/stdout" 2>/dev/null || echo "its stdout holds no line '${want}', its FX_EXPECT"
}

# verdict <fixture> — one line for each way a listed fixture is red; nothing when it is green.
verdict() {
  local c
  if ! ran "$1"; then echo "its command never ran under the stubs: a program it names is missing, or its run did not reach the command"; return 0; fi
  c="$(cut "$1")"
  [[ -z "${c}" ]] || { while IFS= read -r c; do echo "diff_run.sh cut its run short, so its log proves nothing: ${c}"; done <<< "${c}"; return 0; }
  reds "$1"; unmet "$1"
}

# HOOK_LINES: each command line hooks/hooks.json runs, once.
HOOK_LINES=()
while IFS= read -r line; do HOOK_LINES+=("${line}"); done < <(python3 -I -c 'import json, sys
hooks = json.load(open(sys.argv[1]))["hooks"]
print("\n".join(sorted({h["command"] for groups in hooks.values() for g in groups for h in g["hooks"]})))' "${REPO}/hooks/hooks.json")
SHIM=bin/gh-shim/gh
# runs <fixture> — each thing its recorded command runs, one a line, as the header says: a command's name, a
# hooks.json line or SHIM.
runs() {
  local w=() i h
  eval "w=($(< "${ROOT}/cmd/$1"))"   # nopy_wrap's own %q words
  for ((i = 0; i < ${#w[@]}; i++)); do
    case "${w[i]}" in
      */swarm.sh | "${REPO}/swarm" | "${SWARMDEV_BIN:-${REPO}/swarm}") echo "${w[i + 1]:-}" ;;
      */"${SHIM}") echo "${SHIM}" ;;
    esac
    for h in "${HOOK_LINES[@]}"; do case "${w[i]}" in "${h}" | "${h} "* | "${h}"$'\n'*) echo "${h}" ;; esac; done
  done
}
# credit <fixture> — "<thing it runs><tab><fixture>" for each, when it set FX_EXPECT and is green; else nothing.
credit() {
  local r
  [[ -s "${ROOT}/expect/$1" && -z "$(verdict "$1")" ]] || return 0
  runs "$1" | while IFS= read -r r; do printf '%s\t%s\n' "${r}" "$1"; done
}

if [[ ${PART} -eq 1 ]]; then   # the harness checks, on this test's own fixtures
# (1) A swallowed python3 call is red, naming the command and the call, as a listed fixture's FAIL
# line below does.
printf -v want ' %q' bash -c 'python3 -c 1 || true; echo swallowed'
want="its command (${want# }) started python3, which its line bars: python3 -c 1"
got="$(ran nopy_self_starts && reds nopy_self_starts)" || true
if [[ "${got}" == "${want}" ]]; then ok "a command that swallows python3 -c 1 is red, by its command and the call"
else bad "self starts" "got '${got}', not '${want}'"; fi
if [[ "$(stdout nopy_self_starts)" == swallowed ]]; then ok "the command went on past the failed python3"
else bad "self starts" "stdout '$(stdout nopy_self_starts)', not swallowed"; fi
# (2, 4) A build that runs python3 and a command that does not: green, and the build's file is there.
if ran nopy_self_quiet && [[ -z "$(calls nopy_self_quiet)" ]] && [[ "$(stdout nopy_self_quiet)" == quiet ]]; then
  ok "a build's own python3 is not stubbed, and a command that starts none passes"
else bad "self quiet" "logged '$(calls nopy_self_quiet)', stdout '$(stdout nopy_self_quiet)'"; fi
# (3) python3 on another fixture's line is the real one here.
if ran nopy_self_other && [[ -z "$(calls nopy_self_other)" ]] && [[ "$(stdout nopy_self_other)" == 42 ]]; then
  ok "a program named for one fixture is stubbed for that fixture only"
else bad "self other" "logged '$(calls nopy_self_other)', stdout '$(stdout nopy_self_other)', not 42"; fi
# A gh stub's python3 is the real one, and not the command's.
if ran nopy_self_gh && [[ -z "$(calls nopy_self_gh)" ]] && [[ "$(stdout nopy_self_gh)" == gh-ok ]]; then
  ok "a gh stub's own python3 runs and is not counted"
else bad "self gh" "logged '$(calls nopy_self_gh)', stdout '$(stdout nopy_self_gh)', not gh-ok"; fi

# A command that leaves a process past --bound is cut, by its fixture.
if [[ "$(cut nopy_self_stuck)" == "STUCK nopy__nopy_self_stuck "* ]] && [[ -z "$(cut nopy_self_quiet)" ]]; then
  ok "a command diff_run.sh cuts short is named, and only that one"
else bad "self stuck" "cut '$(cut nopy_self_stuck)', quiet's '$(cut nopy_self_quiet)'"; fi

# A command that never started is told from one that did, though both builds ended.
if [[ -s "${ROOT}/cmd/nopy_self_nocwd" ]] && ! ran nopy_self_nocwd && ran nopy_self_quiet; then
  ok "a fixture whose build ended but whose command never started is not counted as run"
else bad "self nocwd" "its build wrote '$(cat "${ROOT}/cmd/nopy_self_nocwd" 2>/dev/null)', and it counts as run"; fi

# A command whose program is missing never starts: no started mark, and the fixture is red, named.
want="its command never ran under the stubs: a program it names is missing, or its run did not reach the command"
got="$(verdict nopy_self_missing)"
if [[ "${got}" == "${want}" && ! -s "${ROOT}/started/nopy_self_missing" ]] && grep -q 'nopy-no-such-program' "${ROOT}/cmd/nopy_self_missing"; then
  ok "a fixture whose command names a missing program is red, not counted as run"
else bad "self missing" "got '${got}', not '${want}'"; fi

# A fixture whose command meets its FX_EXPECT is green, and one that misses both parts is named for each.
got="$(ran nopy_self_expect && unmet nopy_self_expect)" || got="never ran"
if [[ -s "${ROOT}/expect/nopy_self_expect" && -z "${got}" ]]; then ok "a command that prints its FX_EXPECT line and exits 0 meets it"
else bad "self expect" "unmet '${got}', recorded '$(cat "${ROOT}/expect/nopy_self_expect" 2>/dev/null)'"; fi
want="its command exited '1', not 0, so it may have stopped before its work
its stdout holds no line 'did its work', its FX_EXPECT"
got="$(ran nopy_self_expect_bad && unmet nopy_self_expect_bad)" || got="never ran"
if [[ "${got}" == "${want}" ]]; then ok "a command that exits 1 without its FX_EXPECT line is red on both, each named"
else bad "self expect bad" "got '${got}', not '${want}'"; fi
if [[ "$(runs nopy_self_expect_bad)" == nopy-self && -z "$(credit nopy_self_expect_bad)" ]]; then
  ok "a command that did not meet its FX_EXPECT is not credited with the name it runs"
else bad "self credit" "runs '$(runs nopy_self_expect_bad)', not nopy-self, or credited '$(credit nopy_self_expect_bad)'"; fi
fi

# Each listed fixture: green when it ran to its end, its stubs logged nothing and it met its FX_EXPECT.
# credits: what part 1's green fixtures run, as credit prints it.
credits=""
for fx in ${listed[@]+"${listed[@]}"}; do
  got="$(verdict "${fx}")"
  if [[ -z "${got}" ]]; then
    [[ ${PART} -ne 1 ]] || credits+="$(credit "${fx}")"$'\n'
    if [[ -s "${ROOT}/expect/${fx}" ]]; then ok "${fx} starts no program its line bars, and meets its FX_EXPECT"
    else ok "${fx} starts no program its line bars"; fi
    continue
  fi
  while IFS= read -r c; do bad "${fx}" "${c}"; done <<< "${got}"
done

# covered <what> <name> — ok, naming the fixture credited with <name>, or red when none is.
covered() {
  local n fx
  while IFS=$'\t' read -r n fx; do
    [[ "${n}" != "$2" ]] || { ok "coverage: $1 $2 is covered, by ${fx}"; return 0; }
  done <<< "${credits}"
  bad coverage "no green fixture on a ${COVERS} line of tests/nopy_list.txt sets FX_EXPECT and runs $1 $2"
}
if [[ ${PART} -eq 1 ]]; then
  git init -q "${ROOT}/names"   # swarm.sh runs in a project only, and the checkout is not this test's
  names="$(cd "${ROOT}/names" && bash "${REPO}/bin/swarm.sh" _commands)" || names=""
  [[ -n "${names}" ]] || bad coverage "swarm.sh _commands printed no command"
  [[ ${#HOOK_LINES[@]} -gt 0 ]] || bad coverage "hooks/hooks.json gave no command line"
  while IFS= read -r c; do [[ -z "${c}" || "${c}" == _* ]] || covered command "${c}"; done <<< "${names}"
  for c in ${HOOK_LINES[@]+"${HOOK_LINES[@]}"}; do covered "the hook" "${c}"; done
  covered "the shim" "${SHIM}"
fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
