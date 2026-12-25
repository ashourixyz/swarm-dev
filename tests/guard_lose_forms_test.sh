#!/usr/bin/env bash
# guard_lose_forms_test.sh — each line of tests/guard_lose_forms.txt, a command that loses work, is refused
# by hooks/merge-guard.sh as hooks.json runs it: exit 2, a first stderr line that starts
# `merge-guard: blocked (<form>).` and one new events.tsv line whose outcome is `guard-blocked: <form>`.
# An agent line runs with SWARM_AGENT=builder-x, a lead line with none. The kill lines go to the swarm
# binary's _kill-check, so the hook runs with make test's SWARMDEV_BIN. A line with an unknown session or
# place, or without four fields, fails the test, and so does a list with no line.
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
# Under /tmp, not ${TMPDIR}: the fast path skips a call that never says merge, so no path in a call
# may say it, as merge_guard_test.sh's comment says.
tmp="$(mktemp -d /tmp/loseforms.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
case "${ROOT}" in *[Mm][Ee][Rr][Gg][Ee]*) echo "the test dir ${ROOT} says merge" >&2; rm -rf "${ROOT}"; exit 1 ;; esac
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude

# The scene: a swarm project's main checkout P and a story worktree W, f changed in both, u untracked in P.
P="${ROOT}/proj"; W="${ROOT}/wt"; LOG="${P}/.swarm/events.tsv"
mkdir -p "${P}/.claude/swarm"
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
# run_hook <agent> <cwd> <command> — the hook's first stderr line, then its exit code on a line of its own.
run_hook() {
  local json err rc=0
  json="$(python3 -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": "Bash",
    "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "$2" "$3")"
  err="$(cd "$2" && printf '%s' "${json}" | SWARM_AGENT="$1" CLAUDE_PLUGIN_ROOT="${REPO}" bash -c "${HOOK_CMD}" 2>&1 >/dev/null)" || rc=$?
  printf '%s\nexit %s\n' "$(head -n 1 <<< "${err}")" "${rc}"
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
done 3< "${FORMS}"
check "the list has a line" test "${n}" -gt 0

if [[ "${fails}" -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
