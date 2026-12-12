#!/usr/bin/env bash
# bg_running_test.sh — agents.sh's bg_running bounds every background task by its launch age, whoever
# calls it. A review agent's background shell hung on a read for 17.5 hours, and nothing reported a
# stall, because wait's quiet-pane check (pane_quiet) and wait --lead's stuck: lines (stuck_lines)
# called bg_running with no stall_minutes, so any task counted as life at any age (#891). Over one
# fixture transcript per case, with stall_minutes 30 in the config (TEST_RUN_STALLS 3, so 90 minutes):
#   - a non-test background task launched past the bound is no life, with no stall_minutes passed
#     (as those two callers call it) and with one; launched inside the bound it is
#   - a background test run (make test) past the same age keeps TEST_RUN_STALLS' result: no life; inside
#     it, life. A test suite still running in the pane is test_running's, at any age, and not read here
#   - the bound follows the config: stall_minutes 10 puts a 60-minute-old task past it
#   - a task whose end was logged is no life, whatever its age
#   - a swarm.sh wait (wait, watch, wait-pr, merge: each ends on its own) is life at any age, so a conductor on
#     a long background watch is not stuck: no output; one that also runs anything else, as #891's line,
#     is held to the bound, and so is a command that only names swarm.sh (grep swarm.sh watch)
#   - a background task whose launch names its output file counts only while a process holds that file:
#     its process gone (a PID killed and reaped) is no life inside the bound, a sleep the test starts on it
#     is, and so is a test run (make test) whose process still runs. On 2026-11-15 three builders sat idle
#     for 3 hours on background test runs that had ended without their notice. A file that is gone leaves
#     the task counting, as one whose launch names no file does
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
HOLDER=""   # the PID of the sleep holding a task's output file open, killed on the way out
trap '[[ -z "${HOLDER}" ]] || kill -KILL "${HOLDER}" 2>/dev/null || true; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <expected> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}

mkdir -p "${ROOT}/projects/p" "${ROOT}/proj/.swarm"
printf '2026-11-14\treview-agent\tr\tclaude\topus\thigh\tsess-r\n' > "${ROOT}/proj/.swarm/agents.tsv"
TR="${ROOT}/projects/p/sess-r.jsonl"
NOW="$(date +%s)"

# ago <minutes> — that long before NOW as a transcript timestamp (UTC, Z).
ago() { python3 -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(int(sys.argv[1]))))' $((NOW - $1 * 60)); }
# launch <minutes ago> <command> [<output file>] — a Bash tool call run in the background and its launch
# result, task b1; with <output file>, the result names it as Claude Code's does.
launch() {
  python3 -c 'import json, sys
cmd, at, out = sys.argv[1], sys.argv[2], sys.argv[3]
text = "Command running in background with ID: b1" + (". Output is being written to: %s. You will be notified when it completes" % out if out else "")
print(json.dumps({"type": "assistant", "timestamp": at, "message": {"content": [
  {"type": "tool_use", "id": "t1", "name": "Bash", "input": {"command": cmd, "run_in_background": True}}]}}))
print(json.dumps({"type": "user", "timestamp": at, "message": {"content": [
  {"type": "tool_result", "tool_use_id": "t1", "content": text}]},
  "toolUseResult": {"stdout": "", "backgroundTaskId": "b1"}}))' "$2" "$(ago "$1")" "${3:-}" > "${TR}"
}
# hold — start a sleep that writes to OUT, as a background task's shell does, its PID in HOLDER. OUT is
# opened here before the fork, so the sleep holds it from its first instant and the file exists.
hold() { exec 9> "${OUT}"; sleep 300 >&9 2>&9 & HOLDER=$!; exec 9>&-; }
# release — KILL HOLDER (the runner leaves TERM ignored in its tests) and reap it, so its PID is gone and nothing holds OUT.
release() { kill -KILL "${HOLDER}" 2>/dev/null || true; wait "${HOLDER}" 2>/dev/null || true; HOLDER=""; }
# ended — b1's end, a task-notification with a status.
ended() { printf '{"type":"user","message":{"content":"<task-notification>\\n<task-id>b1</task-id>\\n<status>completed</status>\\n</task-notification>"}}\n' >> "${TR}"; }
# alive <stall_minutes in the config> [<stall_minutes passed>] — yes when bg_running reads agent r's
# session as waiting on a live background task, else no. agents.sh sourced alone, as swarm.sh sources it,
# with binary_run's frame (die, the settings, BOARD, board_rel and BOARD_IN_REPO) as swarm.sh sets it, so a call that runs the binary
# works here. alive --frame <entry> [args] runs that binary entry in the same frame in place of bg_running.
alive() (
  SWARM_HOME="${REPO}"; PROJECT_DIR="${ROOT}/proj"; BOARD="${PROJECT_DIR}/docs"; CLAUDE_PROJECTS_DIR="${ROOT}/projects"; CFG_stall_minutes="$1"
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"   # its AGENTS_LOG and CLAUDE_PROJECTS come from the two above
  # shellcheck source=bin/lib/binary.sh
  source "${REPO}/bin/lib/binary.sh"
  die() { echo "$*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""
  board_rel() { echo "docs/"; }; BOARD_IN_REPO=1   # swarm.sh's, which binary_run reads
  if [[ "$1" == --frame ]]; then shift; binary_run "$@"; return; fi
  if bg_running r "${2:-}" "${NOW}"; then echo yes; else echo no; fi
)

HUNG='x=1; $=x 2>/dev/null'   # #891's line: zsh runs NULLCMD (cat) on it, which waits for good
launch 95 "${HUNG}"
check "a non-test background task launched past 3 x stall_minutes is no life, with no stall_minutes passed" no "$(alive 30)"
check "the same task with stall_minutes passed is no life" no "$(alive 30 30)"
launch 85 "${HUNG}"
check "a non-test background task launched inside 3 x stall_minutes is life, with no stall_minutes passed" yes "$(alive 30)"
check "the same task with stall_minutes passed is life" yes "$(alive 30 30)"

launch 95 'make test JOBS=4'
check "a background test run launched past 3 x stall_minutes is no life, as TEST_RUN_STALLS sets it" no "$(alive 30 30)"
check "the same test run with no stall_minutes passed is no life either" no "$(alive 30)"
launch 85 'make test JOBS=4'
check "a background test run launched inside 3 x stall_minutes is life" yes "$(alive 30 30)"

launch 60 "${HUNG}"
check "the bound follows the config: with stall_minutes 10, a task launched 60 minutes ago is no life" no "$(alive 10)"
check "and with stall_minutes 30 the same task is life" yes "$(alive 30)"

launch 5 "${HUNG}"; ended
check "a task whose end was logged is no life" no "$(alive 30)"

launch 200 'swarm.sh watch --epic e1'
check "a background swarm.sh watch launched past the bound is life" yes "$(alive 30)"
launch 200 'unset GITHUB_TOKEN; /x/bin/swarm.sh wait-pr --head abc https://github.com/o/r/pull/1 > /tmp/w.out 2>&1; echo "rc=$?" >> /tmp/w.out'
check "a background swarm.sh wait-pr with its glue (unset, redirections, echo) past the bound is life" yes "$(alive 30)"
launch 200 'swarm.sh wait --stall --idle s1 && swarm.sh tell s1 nudge /tmp/n.md'
check "the conductor brief's wait then tell past the bound is life" yes "$(alive 30)"
launch 200 'swarm.sh watch --epic e1; x=1; $=x 2>/dev/null'
check "a swarm.sh watch with #891's line after it, past the bound, is no life" no "$(alive 30)"
launch 200 'grep swarm.sh watch'
check "a command that only names swarm.sh watch, past the bound, is no life" no "$(alive 30)"
launch 200 'swarm.sh tell s1 nudge /tmp/n.md'
check "a swarm.sh tell alone (no wait) past the bound is no life" no "$(alive 30)"

mkdir -p "${ROOT}/tasks"; OUT="${ROOT}/tasks/b1.output"
hold; release
launch 5 "${HUNG}" "${OUT}"
check "a background task inside the bound whose process has exited (its PID gone) is no life" no "$(alive 30)"
check "the same task with stall_minutes passed is no life" no "$(alive 30 30)"
hold
check "the same task with a live process holding its output file is life" yes "$(alive 30)"
release
launch 5 'make test JOBS=4' "${OUT}"
hold
check "a background test run whose process still runs is life" yes "$(alive 30 30)"
release
check "the same test run once its process has exited is no life" no "$(alive 30 30)"
launch 5 "${HUNG}" "${ROOT}/missing/tasks/b1.output"
check "a task whose output file is gone still counts, as one that names no file does" yes "$(alive 30)"
launch 200 'swarm.sh watch --epic e1' "${OUT}"
check "a background swarm.sh watch whose process has exited is no life, at any age" no "$(alive 30)"

# alive's frame under set -u: once bg_running runs the binary, a frame missing BOARD (or board_rel, BOARD_IN_REPO, die, or CONFIG_KEYS)
# ends the call on an unbound variable in place of an answer. The report constants and log paths are left
# out: this frame sets only agents.sh's, and binary_dispatch_test.sh checks them all.
REPORT_LINES='^(claude_projects|agents_log|events_log|sessions_dir|findings_log|finding_reviewers|builder_roles|agent_kinds|no_agent_starts|agent_name_max|gh_cache) = |^backlog_conductor unset$'
check "alive's frame runs a binary entry under set -u, handing it the project, board and home" \
  "$(printf '%s\n' "project = ${ROOT}/proj" "board = ${ROOT}/proj/docs" "home = ${REPO}" "board_rel = docs/" "board_in_repo = 1" "arg = x")" \
  "$(alive --frame _wrapper-fixture x 2>&1 < /dev/null | grep -Ev "${REPORT_LINES}")"

# A _stuck-lines entry that fails is no empty list of stuck builders. Project lp's origin is o/r, gh lists no
# open PR there, so the heads pass leaves a PR list and stuck_lines runs the entry, and herdr lists no agent.
# Its seen file starts empty, so the first poll prints every line, and the drive is off.
# With a binary that runs make test's for every entry but _stuck-lines, which notes that it ran and exits 1,
# wait --lead ends non-zero, prints its wait-failed: line alone and leaves the seen file as the last good
# poll left it. That poll would print a new held: line had its queue been read, so a stuck_lines that
# swallowed the failure would end 0, print that line and write it into the seen file. The good poll after
# it prints the line.
# shellcheck disable=SC2031 # alive's subshell may set its own SWARMDEV_BIN; this is make test's
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this test through make test, which builds one"; exit 1; }
LP="${ROOT}/lp"; LBIN="${ROOT}/lp-bin"; LFAIL="${ROOT}/lp-fail"
mkdir -p "${LP}/.claude/swarm" "${LP}/docs/stories" "${LP}/docs/epics" "${LP}/.swarm/lead" "${LBIN}" "${LFAIL}"
git -C "${LP}" init -q
git -C "${LP}" remote add origin https://github.com/o/r.git
: > "${LP}/.claude/swarm/config"; : > "${LP}/.swarm/lead/seen"
# shellcheck disable=SC2016 # the stubs' own $1 and $2
printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' '  "repo view") echo o/r ;;' '  "pr list") echo "[]" ;;' '  *) exit 1 ;;' 'esac' > "${LBIN}/gh"
# shellcheck disable=SC2016 # the stubs' own $1 and $2
printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' '  "--version ") echo "herdr 0.9.5" ;;' \
  '  "agent list") echo '"'"'{"result":{"agents":[]}}'"'"' ;;' '  *) echo '"'"'{"result":{}}'"'"' ;;' 'esac' > "${LBIN}/herdr"
# shellcheck disable=SC2016,SC2031 # the stand-in's own $1 and $@; make test's SWARMDEV_BIN, as above
printf '#!/bin/sh\n[ "$1" != _stuck-lines ] || { : > %q; echo "swarm: _stuck-lines: made to fail" >&2; exit 1; }\nexec %q "$@"\n' \
  "${ROOT}/lp-stuck-ran" "${SWARMDEV_BIN}" > "${LFAIL}/swarm"
chmod +x "${LBIN}/gh" "${LBIN}/herdr" "${LFAIL}/swarm"
# lead_poll [NAME=value]... — one wait --lead 0 run in lp, its stdout, then its exit status on a line of its own.
lead_poll() {
  local rc=0 out
  out="$(cd "${LP}" && env -u SWARM_PROJECT PATH="${LBIN}:${PATH}" HERDR_ENV=1 SWARM_LEAD_DRIVE=off "$@" bash "${REPO}/bin/swarm.sh" wait --lead 0 2>/dev/null)" || rc=$?
  printf '%s\n%s\n' "${out}" "${rc}"
}
lp_held() { printf -- '---\nstatus: ready\nkind: code\nheld_for: %s\n---\n\n# %s\n' "$2" "$1" > "${LP}/docs/stories/$1.md"; }
lp_held q1 "the first question"
good="$(lead_poll)"
check "the good poll before the failing one ends 0 and prints q1's held: line" "held: q1 (the first question)|0" "$(head -1 <<< "${good}")|$(tail -1 <<< "${good}")"
cp "${LP}/.swarm/lead/seen" "${ROOT}/lp-seen.good"
lp_held q2 "the second question"
failed="$(lead_poll SWARMDEV_BIN="${LFAIL}/swarm")"
check "a _stuck-lines that fails ends wait --lead non-zero, printing its wait-failed: line alone" \
  "$(printf '%s\n%s' "wait-failed: exit 1, exit: swarm.sh wait --lead" 1)" "${failed}"
check "and the entry ran on that poll" yes "$([[ -f "${ROOT}/lp-stuck-ran" ]] && echo yes || echo no)"
check "and leaves the seen file as the last good poll left it" "$(cat "${ROOT}/lp-seen.good")" "$(cat "${LP}/.swarm/lead/seen")"
check "the good poll after it prints q2's held: line" yes "$(grep -qxF 'held: q2 (the second question)' <<< "$(lead_poll)" && echo yes || echo no)"

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all bg_running checks passed"
