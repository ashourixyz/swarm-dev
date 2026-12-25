#!/usr/bin/env bash
# guard_lose_forms_test.sh — each line of tests/guard_lose_forms.txt, a command that loses work, is refused
# by hooks/merge-guard.sh as hooks.json runs it: exit 2, a first stderr line that starts
# `merge-guard: blocked (<form>).` and one new events.tsv line whose outcome is `guard-blocked: <form>`.
# An agent line runs with SWARM_AGENT=builder-x, a lead line with none. The kill lines go to the swarm
# binary's _kill-check, so the hook runs with make test's SWARMDEV_BIN. A line with an unknown session or
# place, or without four fields, fails the test, and so does a list with no line.
# Then the same lines with no binary: a plugin folder that holds only the hook, bin/lib/binary.sh and
# plugin.json, SWARMDEV_BIN unset, and a PATH that holds only what the hook runs (bash, cat), a git that logs
# its calls, and gh and go stubs that log their calls and fail. The hook refuses each by word, exit 2 and the
# one line `merge-guard: the guard cannot run (<binary_find's line>), so <what> is refused: run swarm.sh
# version, which fetches it`, with no events.tsv line, and passes each outside a swarm project. It passes what
# no word names (the lead's pkill, a gh pr checks loop, a bare make test, a cd with no ; after it), reads words
# through quotes and backslashes and parts them where the call's JSON holds \\v, \\f or \\_, finds a
# worktree's project through its main checkout on one git call, which it makes only for a command a word
# matched, and answers a 3 MB call, and a word spelled through 6,000 quotes, within 2 s of CPU time each. It
# never fetches or builds the binary: the gh and go logs stay empty.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
unset SWARM_AGENT  # the lead's session unless a line says agent

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FORMS="${REPO}/tests/guard_lose_forms.txt"
if [[ ! -x "${SWARMDEV_BIN:-}" ]]; then
  echo "FAIL SWARMDEV_BIN names no binary: run this file through make test, which builds it" >&2
  exit 1
fi
# Under /tmp, not ${TMPDIR}: no path in a call may say merge, as merge_guard_test.sh's comment says.
tmp="$(mktemp -d /tmp/loseforms.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
case "${ROOT}" in *[Mm][Ee][Rr][Gg][Ee]*) echo "the test dir ${ROOT} says merge" >&2; rm -rf "${ROOT}"; exit 1 ;; esac
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude

# The scene: a swarm project's main checkout P and a story worktree W, f changed in both, u untracked in P,
# and OUT, a folder in no swarm project and no repository.
P="${ROOT}/proj"; W="${ROOT}/wt"; OUT="${ROOT}/out"; LOG="${P}/.swarm/events.tsv"
mkdir -p "${P}/.claude/swarm" "${OUT}"
echo "merge = human" > "${P}/.claude/swarm/config"; echo .swarm/ > "${P}/.gitignore"; echo f > "${P}/f"
git -C "${P}" init -q && git -C "${P}" add . && git -C "${P}" -c user.name=t -c user.email=t@t commit -qm init
git -C "${P}" worktree add -q "${W}" -b story/x
echo changed >> "${P}/f"; echo changed >> "${W}/f"; echo u > "${P}/u"

# The command hooks.json runs on a Bash call.
HOOK_CMD="$(python3 -c 'import json, sys
h = json.load(open(sys.argv[1]))["hooks"]["PreToolUse"]
print(next(e["hooks"][0]["command"] for e in h if "Bash" in e["matcher"].split("|")))' "${REPO}/hooks/hooks.json")"

fails=0
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}
starts() { [[ "$1" == "$2"* ]]; } # <text> <prefix>
lines() { if [[ -f "${LOG}" ]]; then wc -l < "${LOG}" | tr -d ' '; else echo 0; fi; }
# outcome — the last events.tsv line's outcome: its fifth column up to the first " ~~ ".
outcome() { local col; col="$(tail -n 1 "${LOG}" | cut -f5)"; echo "${col%% ~~ *}"; }
# run_hook <agent> <cwd> <command> — the hook's stderr, then its exit code on a line of its own. The hook's
# PATH is HOOK_PATH when that is set, and its plugin root HOOK_ROOT, else this checkout.
run_hook() {
  local json err rc=0
  json="$(python3 -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": "Bash",
    "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "$2" "$3")"
  err="$(cd "$2" && printf '%s' "${json}" | PATH="${HOOK_PATH:-${PATH}}" SWARM_AGENT="$1" CLAUDE_PLUGIN_ROOT="${HOOK_ROOT:-${REPO}}" "${BASH}" -c "${HOOK_CMD}" 2>&1 >/dev/null)" || rc=$?
  printf '%s\nexit %s\n' "${err}" "${rc}"
}

# The no-binary plugin folder NB, and its PATH: the bash the hook's #! line asks env for and the cat it reads
# the call with, a git that logs each call to GITLOG and runs it, and a gh and a go that log each call to
# FETCHLOG and fail.
NB="${ROOT}/plugin"; mkdir -p "${NB}/hooks" "${NB}/bin/lib" "${NB}/.claude-plugin"
cp "${REPO}/hooks/merge-guard.sh" "${NB}/hooks/"; cp "${REPO}/bin/lib/binary.sh" "${NB}/bin/lib/"; cp "${REPO}/.claude-plugin/plugin.json" "${NB}/.claude-plugin/"
NOBIN="${ROOT}/nobin"; GITLOG="${ROOT}/git-calls"; FETCHLOG="${ROOT}/fetch-calls"; : > "${GITLOG}"; : > "${FETCHLOG}"
mkdir -p "${NOBIN}" && for b in bash cat; do printf '#!/bin/sh\nexec %s "$@"\n' "$(command -v "${b}")" > "${NOBIN}/${b}"; done
printf '#!/bin/sh\necho "$*" >> "%s"\nexec %s "$@"\n' "${GITLOG}" "$(command -v git)" > "${NOBIN}/git"
for b in gh go; do printf '#!/bin/sh\necho "%s $*" >> "%s"\nexit 1\n' "${b}" "${FETCHLOG}" > "${NOBIN}/${b}"; done
chmod +x "${NOBIN}"/*
NOBIN_LINE="merge-guard: the guard cannot run (no swarm binary: SWARMDEV_BIN is unset and ${NB} is not a git checkout), so"
NOBIN_FIX="run swarm.sh version, which fetches it"
# nobin <agent> <cwd> <command> — run_hook with NB's hook, SWARMDEV_BIN unset and NOBIN's PATH.
nobin() { (unset SWARMDEV_BIN; HOOK_PATH="${NOBIN}" HOOK_ROOT="${NB}" run_hook "$@"); }
refused() { [[ "$(nobin "$1" "$2" "$3")" == "${NOBIN_LINE} $4 is refused: ${NOBIN_FIX}"$'\n'"exit 2" ]]; } # <agent> <cwd> <command> <what>
passed() { [[ "$(nobin "$1" "$2" "$3")" == $'\n'"exit 0" ]]; } # <agent> <cwd> <command>
# nobin_what <command> — what the no-binary refusal names for a list line's command: the word it matched.
# shellcheck disable=SC2016 # the $( is the list's text
nobin_what() {
  local sub
  case "$1" in
    "cd "*) echo "a cd before ;" ;;
    "git reset --hard"*) echo "git reset --hard" ;;
    "git "*) read -r _ sub _ <<< "$1"; echo "git ${sub}" ;;
    "pkill "*|"killall "*) echo "an agent's ${1%% *}" ;;
    'kill $(pgrep '*) echo "an agent's kill by pgrep" ;;
    *) return 1 ;;
  esac
}

n=0
while IFS= read -r -u 3 line || [[ -n "${line}" ]]; do
  [[ -z "${line}" || "${line}" == "#"* ]] && continue
  IFS=$'\t' read -r form session place cmd extra <<< "${line}"
  if [[ -z "${cmd:-}" || -n "${extra:-}" ]]; then check "line '${line}' has four tab-separated fields" false; continue; fi
  case "${session}" in lead) agent="" ;; agent) agent=builder-x ;; *) check "${cmd}: session ${session} is lead or agent" false; continue ;; esac
  case "${place}" in main) cwd="${P}" ;; worktree) cwd="${W}" ;; *) check "${cmd}: place ${place} is main or worktree" false; continue ;; esac
  n=$((n + 1)); was="$(lines)"
  out="$(run_hook "${agent}" "${cwd}" "${cmd}")"
  check "the ${session}'s ${cmd} in the ${place} checkout exits 2" test "$(tail -n 1 <<< "${out}")" == "exit 2"
  check "  ... its first stderr line starts merge-guard: blocked (${form})." starts "${out}" "merge-guard: blocked (${form})."
  check "  ... and it logs one guard-blocked: ${form} line" test "$(lines)|$(outcome 2>/dev/null)" == "$((was + 1))|guard-blocked: ${form}"
  # With no binary the hook refuses the line by word, in a swarm project alone, and logs nothing.
  if ! what="$(nobin_what "${cmd}")"; then check "${cmd}: the no-binary pass knows the word it is refused by" false; continue; fi
  was="$(lines)"
  check "with no binary, the ${session}'s ${cmd} in the ${place} checkout is refused in one line, as ${what}" refused "${agent}" "${cwd}" "${cmd}" "${what}"
  check "  ... and it logs no line" test "$(lines)" == "${was}"
  check "  ... and outside a swarm project it passes" passed "${agent}" "${OUT}" "${cmd}"
done 3< "${FORMS}"
check "the list has a line" test "${n}" -gt 0

# What no word names passes with no binary, in the project too.
check "with no binary, the lead's pkill -f x passes" passed "" "${P}" "pkill -f x"
check "with no binary, the lead's cd sub && ls, a cd with no ; after it, passes" passed "" "${P}" "cd sub && ls"
# shellcheck disable=SC2016 # $! is the hook's to see
for c in "gh pr checks 1 --watch" "until gh pr checks 1; do sleep 30; done" "make test" "kill 1234" 'kill $!' \
         "git status" "git reset --soft HEAD~1" "git log --format=cleanup" "git log; abcd x; ls" "git log --hard reset x"; do
  check "with no binary, an agent's ${c} passes" passed builder-x "${P}" "${c}"
done
# A word is read through quotes and backslashes, as the shell reads it.
while IFS='|' read -r c what; do
  check "with no binary, an agent's ${c} is refused as ${what}" refused builder-x "${P}" "${c}" "${what}"
done <<'CASES'   # data: a command and the word it is refused by
git "sta"sh|git stash
git st''ash|git stash
git \restore f|git restore
"git" 'reset' -q "--hard"|git reset --hard
/usr/bin/pkill -f x|an agent's pkill
kill -9 `pidof x`|an agent's kill by pidof
kill $( pgrep x )|an agent's kill by pgrep
env -S 'pkill\cx' -f x|an agent's pkill
env -Skillall x|an agent's killall
env -S 'kill\cx' $(pgrep x)|an agent's kill by pgrep
env -S 'git\_stash\cx'|git stash
kill ` "pidof" x`|an agent's kill by pidof
CASES
# shellcheck disable=SC2016 # the $( is the hook's to see
check "with no binary, an agent's kill by a pgrep on the line after the substitution opens is refused" refused builder-x "${P}" $'kill $(\n\tpgrep x\n)' "an agent's kill by pgrep"
# Words part where the call's JSON holds \\v, \\f or \\_, as the fast path's sed parts them: git\_stash is git,
# then stash.
for c in 'git\_stash' 'git\vstash' 'git\fstash'; do
  check "with no binary, an agent's ${c} in the main checkout is refused as git stash" refused builder-x "${P}" "${c}" "git stash"
done

# A project found at or above the call's cwd needs no git. A story worktree beside a project whose .claude/swarm/
# is untracked has no .claude of its own: the hook asks git for its main checkout, once, and only for a command a
# word matched, since nothing bounds that git.
: > "${GITLOG}"; nobin builder-x "${P}" "git stash" > /dev/null
check "with no binary, a refusal in a checkout with .claude/swarm/ at its top runs no git" test ! -s "${GITLOG}"
Q="${ROOT}/plain"; QW="${ROOT}/plain-wt"; mkdir -p "${Q}/.claude/swarm"
git -C "${Q}" init -q && git -C "${Q}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
git -C "${Q}" worktree add -q "${QW}" -b story/s
check "with no binary, git checkout -- f in a worktree with no .claude of its own is refused, through its main checkout" refused "" "${QW}" "git checkout -- f" "git checkout"
check "  ... on one git call, for the worktree's top and its repository" test "$(cat "${GITLOG}")" == "-C ${QW} rev-parse --path-format=absolute --show-toplevel --git-common-dir"
: > "${GITLOG}"
for c in "ls" "git status" "pkill -f x" "make test"; do nobin "" "${QW}" "${c}" > /dev/null; done
check "  ... and ls, git status, the lead's pkill and make test there, which no word matches, run no git" test ! -s "${GITLOG}"

# A 3 MB call, and a word spelled through 6,000 quotes: bash 3.2's ${x//...} takes minutes over the first and
# seconds over the second, so the word match reads a command, and names the word it matched, with =~ alone. The
# time is the CPU time of the hook and its children, since wall time on a loaded machine measures the machine.
python3 -c 'import json, sys
for name, command in (("tail", "git reset --hard # " + "x" * 3000000), ("quotes", "git st" + chr(39) * 6000 + "ash")):
    with open(sys.argv[2] + "/big-" + name + ".json", "w") as f:
        json.dump({"cwd": sys.argv[1], "tool_input": {"command": command}}, f)' "${P}" "${ROOT}"
# timed <name> — the hook's exit code and CPU time in ms on big-<name>.json, with no binary; its stderr goes to big.err.
timed() {
  (cd "${P}" && unset SWARMDEV_BIN && PATH="${NOBIN}" CLAUDE_PLUGIN_ROOT="${NB}" "$(command -v perl)" -e 'system(@ARGV); printf "%d %d\n", $? >> 8, 1000 * ((times)[2] + (times)[3])' \
    "${BASH}" -c "${HOOK_CMD} > /dev/null" < "${ROOT}/big-$1.json" 2> "${ROOT}/big.err")
}
big="$(timed tail)"; echo "     the 3 MB call: exit ${big% *}, ${big#* } ms of CPU"
check "with no binary, a 3 MB git reset --hard is refused" test "${big% *}|$(cat "${ROOT}/big.err")" == "2|${NOBIN_LINE} git reset --hard is refused: ${NOBIN_FIX}"
check "  ... within 2 s of CPU time" test "${big#* }" -le 2000
big="$(timed quotes)"; echo "     the stash through 6,000 quotes: exit ${big% *}, ${big#* } ms of CPU"
check "with no binary, a git stash spelled through 6,000 quotes is refused as git stash" test "${big% *}|$(cat "${ROOT}/big.err")" == "2|${NOBIN_LINE} git stash is refused: ${NOBIN_FIX}"
check "  ... within 2 s of CPU time, too" test "${big#* }" -le 2000
check "the no-binary pass never fetched or built the binary: no gh or go call" test "$(cat "${FETCHLOG}")" == ""

if [[ "${fails}" -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
